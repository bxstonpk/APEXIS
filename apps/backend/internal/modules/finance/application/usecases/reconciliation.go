package usecases

import (
	"context"
	"sort"
	"time"

	"apexis/backend/internal/modules/finance/application/dto"
	"apexis/backend/internal/modules/finance/application/ports"
	"apexis/backend/internal/modules/finance/application/ports/repositories"
	"apexis/backend/internal/modules/finance/domain/entities"
	domain "apexis/backend/internal/modules/finance/domain/errors"
	vo "apexis/backend/internal/modules/finance/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// ReconcileUseCases: กระทบยอดธนาคาร
//
//   - ทุกการเขียนล็อกแถวทะเบียนธนาคาร (FOR UPDATE) — การนำเข้า / จับคู่ / ปิดเดือนของบัญชีเดียวกันจึงเรียงกัน
//   - เดือนที่ปิดแล้วล็อก: บรรทัด statement ที่ลงวันที่ถึงสิ้นเดือนนั้น และการจับคู่ที่ลงวันที่ถึงสิ้นเดือนนั้นแก้ไม่ได้
//   - ฝั่งบัญชีอ่านจาก ledger (query เดียว) แล้วตัดบรรทัดที่จับคู่แล้วออก
//   - ยอดยกมาสำหรับกระทบยอด (ถ้ามี): บรรทัดสองฝั่งที่ลงวันที่ถึงวันที่ยกมาไม่อยู่ในการกระทบยอด (ยกเว้นบรรทัดบัญชีที่ลงย้อนหลัง
//     หลังบันทึกยอดยกมา), ยอดตาม statement เริ่มจากยอดยกมา, รายการค้างของยอดยกมาเป็นบรรทัดฝั่งบัญชีที่จับคู่ได้
//     และเดือนที่ปิดก่อนวันที่ยกมาไม่นับเป็นเดือนล่าสุด (เดือนแรกที่ปิดได้ = เดือนของวันถัดจากวันที่ยกมา)
type ReconcileUseCases struct {
	base
	bank repositories.BankRepository
}

// autoMatchDays: การจับคู่อัตโนมัติ 1:1 — วันที่สองฝั่งห่างกันไม่เกิน
const autoMatchDays = 7

func accountRef(a *entities.CashAccount) dto.AccountRef {
	d := a.Data()
	return dto.AccountRef{ID: a.ID().String(), Code: d.Code, Name: d.Name, BankName: d.BankName, AccountNo: d.AccountNo}
}

// bankAccount: ทะเบียนต้องเป็นบัญชีธนาคาร — lock = ล็อกแถวใน transaction ปัจจุบัน
func (u *ReconcileUseCases) bankAccount(ctx context.Context, companyID vo.CompanyID, id vo.CashAccountID, lock bool) (*entities.CashAccount, error) {
	var a *entities.CashAccount
	var err error
	if lock {
		a, err = u.bank.LockAccount(ctx, companyID, id)
	} else {
		a, err = u.accounts.FindByID(ctx, companyID, id)
	}
	if err != nil {
		return nil, err
	}
	if a.Data().Type != vo.TypeBank {
		return nil, domain.ErrNotBankAccount
	}
	return a, nil
}

// lockedEnd: สิ้นเดือนล่าสุดที่ปิดแล้ว (ยังไม่เคยปิด = nil)
func (u *ReconcileUseCases) lockedEnd(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID) (*time.Time, error) {
	r, err := u.bank.LatestClosed(ctx, companyID, account)
	if err != nil || r == nil {
		return nil, err
	}
	end := r.Period.End()
	return &end, nil
}

// reconState: เดือนล่าสุดที่ปิด (ไม่นับเดือนที่สิ้นสุดถึงวันที่ยกมา) + ยอดยกมาและการจับคู่ของรายการค้าง
// locked = สิ้นเดือนล่าสุดที่ปิด (นับทุกเดือน — เหมือน lockedEnd)
type reconState struct {
	locked         *time.Time
	latest         *entities.Reconciliation
	opening        *entities.BankOpening
	openingMatches map[vo.OpeningItemID]dto.MatchRef
}

func (u *ReconcileUseCases) state(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID) (reconState, error) {
	latest, err := u.bank.LatestClosed(ctx, companyID, account)
	if err != nil {
		return reconState{}, err
	}
	opening, matched, err := u.bank.Opening(ctx, companyID, account)
	if err != nil {
		return reconState{}, err
	}
	st := reconState{latest: latest, opening: opening, openingMatches: matched}
	if latest != nil {
		end := latest.Period.End()
		st.locked = &end
		if opening != nil && opening.Covers(end) {
			st.latest = nil
		}
	}
	return st, nil
}

// beforeOpening: วันที่อยู่ในช่วงที่ยอดยกมาสรุปไว้แล้ว
func (st reconState) beforeOpening(t time.Time) bool {
	return st.opening != nil && st.opening.Covers(t)
}

func checkOpen(locked *time.Time, dates ...time.Time) error {
	for _, d := range dates {
		if locked != nil && !d.After(*locked) {
			return wrapf(domain.ErrMonthReconciled, "%s", d.Format(time.DateOnly))
		}
	}
	return nil
}

func reconSummary(r *entities.Reconciliation, acct dto.AccountRef) dto.ReconSummary {
	return dto.ReconSummary{ID: r.ID.String(), Account: acct, Period: r.Period, EndDate: r.Period.End(), Totals: r.Totals, Status: r.Status,
		ItemCount: len(r.Items), ClosedBy: r.ClosedBy, ClosedAt: r.ClosedAt, ReopenedAt: r.ReopenedAt}
}

// ---------- หน้ากระทบยอด ----------

// workspace คำนวณเดือนที่ยังไม่ปิด: บรรทัดค้างสองฝั่ง ณ สิ้นเดือน + ยอดสองฝั่ง + การจับคู่ในเดือน
//
// ฝั่งบัญชี = บรรทัดถึงสิ้นเดือนที่ลงวันที่หลังเดือนที่ปิดล่าสุด + บรรทัดที่ผ่านหลังเวลาปิด (ย้อนวันที่)
// + บรรทัดค้างของเอกสารที่ปิดล่าสุด แล้วตัดบรรทัดที่จับคู่เสร็จถึงสิ้นเดือนออก
//
// มียอดยกมา: บรรทัดบัญชีหลังวันที่ยกมา + บรรทัดที่ผ่านหลังบันทึกยอดยกมา (ลงย้อนหลัง) + รายการค้างของยอดยกมาที่ยังไม่จับคู่ถึงสิ้นเดือน;
// บรรทัด statement / ยอดตาม statement นับเฉพาะหลังวันที่ยกมา (+ ยอด statement ยกมา)
func (u *ReconcileUseCases) workspace(ctx context.Context, companyID vo.CompanyID, acct *entities.CashAccount, p vo.Period,
	st reconState) (dto.Workspace, error) {
	latest, opening := st.latest, st.opening
	if latest != nil && !latest.Period.Before(p) {
		return dto.Workspace{}, domain.ErrMonthReconciled
	}
	if st.beforeOpening(p.End()) {
		return dto.Workspace{}, domain.ErrMonthBeforeOpening
	}
	end := p.End()
	gl := acct.Data().GLAccountID
	q := ports.BankLineQuery{GLAccountID: gl, To: end}
	var from, stmtAfter *time.Time
	if opening != nil {
		f, at, d := opening.Date.AddDate(0, 0, 1), opening.UpdatedAt, opening.Date
		q.From, q.PostedAfter, from, stmtAfter = &f, &at, &f, &d
	}
	if latest != nil {
		f := latest.Period.End().AddDate(0, 0, 1)
		at := latest.ClosedAt
		q.From, q.PostedAfter, from = &f, &at, &f
		for _, it := range latest.Items {
			if it.Book != nil && !it.Book.IsOpening() {
				q.Keys = append(q.Keys, *it.Book)
			}
		}
	}
	lines, err := u.ledger.BankLines(ctx, companyID, q)
	if err != nil {
		return dto.Workspace{}, err
	}
	keys := make([]vo.BookKey, len(lines))
	for i, l := range lines {
		keys[i] = l.Key
	}
	matched, err := u.bank.BookMatches(ctx, companyID, keys)
	if err != nil {
		return dto.Workspace{}, err
	}
	w := dto.Workspace{Account: accountRef(acct), Period: p, Book: []dto.BookRow{}}
	if opening != nil {
		w.Opening = &dto.OpeningRef{ID: opening.ID.String(), Date: opening.Date, StatementBalance: opening.StatementBalance}
		for _, it := range opening.Items {
			m, ok := st.openingMatches[it.ID]
			if ok && !m.Date.After(end) {
				continue
			}
			row := dto.BookRow{Key: vo.OpeningKey(it.ID), Date: it.Data.Date, Reference: it.Data.Reference, Description: it.Data.Description,
				Amount: it.Data.Amount}
			if ok {
				row.Match = &m
			}
			w.Book = append(w.Book, row)
		}
	}
	for _, l := range lines {
		m, ok := matched[l.Key]
		if ok && !m.Date.After(end) {
			continue
		}
		row := dto.BookRow{Key: l.Key, EntryNo: l.EntryNo, Date: l.Date, Reference: l.Reference, Description: l.Description, Amount: l.Amount,
			ReversalOf: l.ReversalOf}
		if ok {
			row.Match = &m
		}
		w.Book = append(w.Book, row)
	}
	if w.Statement, err = u.bank.OutstandingStatement(ctx, companyID, acct.ID(), stmtAfter, end); err != nil {
		return dto.Workspace{}, err
	}
	if w.Matches, err = u.bank.Matches(ctx, companyID, acct.ID(), from, end); err != nil {
		return dto.Workspace{}, err
	}
	balances, err := u.ledger.Balances(ctx, companyID, []vo.GLAccountID{gl}, end)
	if err != nil {
		return dto.Workspace{}, err
	}
	stmt, last, err := u.bank.StatementBalance(ctx, companyID, acct.ID(), stmtAfter, end)
	if err != nil {
		return dto.Workspace{}, err
	}
	if opening != nil {
		stmt = stmt.Add(opening.StatementBalance)
	}
	w.LastImportedBalance = last
	w.Totals = entities.Summarize(stmt, balances[gl], reconItems(w))
	if latest != nil {
		s := reconSummary(latest, w.Account)
		w.Latest = &s
	}
	return w, nil
}

func reconItems(w dto.Workspace) []entities.ReconItem {
	items := make([]entities.ReconItem, 0, len(w.Book)+len(w.Statement))
	for _, b := range w.Book {
		k := b.Key
		items = append(items, entities.ReconItem{Side: entities.SideBook, Book: &k, Date: b.Date, EntryNo: b.EntryNo, Description: b.Description,
			Reference: b.Reference, Amount: b.Amount})
	}
	for _, s := range w.Statement {
		id := s.ID
		items = append(items, entities.ReconItem{Side: entities.SideStatement, StatementID: &id, Date: s.Date, Description: s.Description,
			Reference: s.Reference, Amount: s.Amount})
	}
	return items
}

// Workspace: period nil = เดือนถัดจากเดือนที่ปิดล่าสุด (ยังไม่เคยปิด = เดือนแรกหลังวันที่ยกมา / ไม่มียอดยกมา = เดือนปัจจุบัน)
func (u *ReconcileUseCases) Workspace(ctx context.Context, a dto.Actor, account vo.CashAccountID, p *vo.Period) (dto.Workspace, error) {
	return read(ctx, u.base, a, vo.PermReconciliationRead, func() (dto.Workspace, error) {
		acct, err := u.bankAccount(ctx, a.CompanyID, account, false)
		if err != nil {
			return dto.Workspace{}, err
		}
		st, err := u.state(ctx, a.CompanyID, account)
		if err != nil {
			return dto.Workspace{}, err
		}
		period := vo.PeriodOf(u.now())
		switch {
		case p != nil:
			period = *p
		case st.latest != nil:
			period = st.latest.Period.Next()
		case st.opening != nil:
			period = st.opening.FirstPeriod()
		}
		return u.workspace(ctx, a.CompanyID, acct, period, st)
	})
}

// ---------- บรรทัด statement ----------

func (u *ReconcileUseCases) AddStatementLine(ctx context.Context, in dto.StatementInput) (vo.StatementLineID, error) {
	var id vo.StatementLineID
	err := u.writeWith(ctx, in.Actor, vo.PermReconciliationManage, func(ctx context.Context, s ports.CompanySettings) error {
		if _, err := u.bankAccount(ctx, in.CompanyID, in.CashAccountID, true); err != nil {
			return err
		}
		locked, err := u.lockedEnd(ctx, in.CompanyID, in.CashAccountID)
		if err != nil {
			return err
		}
		l, err := entities.NewStatementLine(in.CompanyID, in.CashAccountID, nil, in.Data, s.AmountDecimals, in.UserID, u.now())
		if err != nil {
			return err
		}
		if err := checkOpen(locked, l.Data.Date); err != nil {
			return err
		}
		id = l.ID
		return u.bank.CreateStatementLines(ctx, []*entities.StatementLine{l})
	})
	return id, err
}

// editableLine: บรรทัดที่ยังไม่จับคู่และไม่อยู่ในเดือนที่ปิด (ล็อกทะเบียนก่อน)
func (u *ReconcileUseCases) editableLine(ctx context.Context, companyID vo.CompanyID, id vo.StatementLineID) (*entities.StatementLine, *time.Time, error) {
	l, matched, err := u.bank.FindStatementLine(ctx, companyID, id)
	if err != nil {
		return nil, nil, err
	}
	if _, err := u.bankAccount(ctx, companyID, l.CashAccountID, true); err != nil {
		return nil, nil, err
	}
	if matched {
		return nil, nil, domain.ErrLineMatched
	}
	locked, err := u.lockedEnd(ctx, companyID, l.CashAccountID)
	if err != nil {
		return nil, nil, err
	}
	return l, locked, checkOpen(locked, l.Data.Date)
}

func (u *ReconcileUseCases) UpdateStatementLine(ctx context.Context, in dto.StatementUpdate) error {
	return u.writeWith(ctx, in.Actor, vo.PermReconciliationManage, func(ctx context.Context, s ports.CompanySettings) error {
		l, locked, err := u.editableLine(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if err := l.Update(in.Data, s.AmountDecimals); err != nil {
			return err
		}
		if err := checkOpen(locked, l.Data.Date); err != nil {
			return err
		}
		return u.bank.UpdateStatementLine(ctx, l)
	})
}

func (u *ReconcileUseCases) DeleteStatementLine(ctx context.Context, a dto.Actor, id vo.StatementLineID) error {
	return u.write(ctx, a, vo.PermReconciliationManage, func(ctx context.Context) error {
		if _, _, err := u.editableLine(ctx, a.CompanyID, id); err != nil {
			return err
		}
		return u.bank.DeleteStatementLine(ctx, a.CompanyID, id)
	})
}

// ---------- นำเข้าไฟล์ ----------

// Import: บรรทัดที่ตรงกับบรรทัดเดิมทุกช่องถูกข้าม (นับตามจำนวน — ไฟล์เดิมนำเข้าซ้ำได้โดยไม่เกิดบรรทัดซ้ำ)
// บันทึกรูปแบบไฟล์ของทะเบียนไว้ใช้ครั้งถัดไปด้วย
func (u *ReconcileUseCases) Import(ctx context.Context, in dto.ImportInput) (dto.ImportResult, error) {
	var res dto.ImportResult
	err := u.writeWith(ctx, in.Actor, vo.PermReconciliationManage, func(ctx context.Context, s ports.CompanySettings) error {
		if len(in.Lines) == 0 {
			return wrapf(domain.ErrInvalidStatement, "file has no lines")
		}
		if _, err := u.bankAccount(ctx, in.CompanyID, in.CashAccountID, true); err != nil {
			return err
		}
		locked, err := u.lockedEnd(ctx, in.CompanyID, in.CashAccountID)
		if err != nil {
			return err
		}
		importID := vo.NewID[vo.StatementImportID]()
		at := u.now()
		lines := make([]*entities.StatementLine, 0, len(in.Lines))
		for i, d := range in.Lines {
			l, err := entities.NewStatementLine(in.CompanyID, in.CashAccountID, &importID, d, s.AmountDecimals, in.UserID, at)
			if err != nil {
				return wrapf(err, "line %d", i+1)
			}
			if err := checkOpen(locked, l.Data.Date); err != nil {
				return wrapf(err, "line %d", i+1)
			}
			lines = append(lines, l)
		}
		first, last := lines[0].Data.Date, lines[0].Data.Date
		for _, l := range lines {
			if l.Data.Date.Before(first) {
				first = l.Data.Date
			}
			if l.Data.Date.After(last) {
				last = l.Data.Date
			}
		}
		existing, err := u.bank.StatementData(ctx, in.CompanyID, in.CashAccountID, first, last)
		if err != nil {
			return err
		}
		used := make([]bool, len(existing))
		fresh := lines[:0]
		for _, l := range lines {
			dup := false
			for j, e := range existing {
				if !used[j] && entities.SameStatement(e, l.Data) {
					used[j], dup = true, true
					break
				}
			}
			if !dup {
				fresh = append(fresh, l)
			}
		}
		res.Imported, res.Skipped = len(fresh), len(in.Lines)-len(fresh)
		if in.Format != nil {
			if err := u.bank.SaveFormat(ctx, in.CompanyID, in.CashAccountID, *in.Format); err != nil {
				return err
			}
		}
		if len(fresh) == 0 {
			return nil
		}
		if err := u.bank.CreateImport(ctx, in.CompanyID, in.CashAccountID, importID, in.FileName, len(fresh), res.Skipped, in.UserID, at); err != nil {
			return err
		}
		res.Import = dto.StatementImport{ID: importID.String(), FileName: in.FileName, Lines: len(fresh), Skipped: res.Skipped, FirstDate: &first,
			LastDate: &last, CreatedAt: at, CreatedByID: in.UserID}
		return u.bank.CreateStatementLines(ctx, fresh)
	})
	return res, err
}

// DeleteImport ลบไฟล์ที่นำเข้าทั้งไฟล์ — ต้องยังไม่มีบรรทัดที่จับคู่และไม่อยู่ในเดือนที่ปิด
func (u *ReconcileUseCases) DeleteImport(ctx context.Context, a dto.Actor, id vo.StatementImportID) error {
	return u.write(ctx, a, vo.PermReconciliationManage, func(ctx context.Context) error {
		account, first, matched, err := u.bank.ImportInfo(ctx, a.CompanyID, id)
		if err != nil {
			return err
		}
		if _, err := u.bankAccount(ctx, a.CompanyID, account, true); err != nil {
			return err
		}
		if matched {
			return domain.ErrImportHasMatches
		}
		locked, err := u.lockedEnd(ctx, a.CompanyID, account)
		if err != nil {
			return err
		}
		if first != nil && locked != nil && !first.After(*locked) {
			return domain.ErrImportHasMatches
		}
		return u.bank.DeleteImport(ctx, a.CompanyID, id)
	})
}

func (u *ReconcileUseCases) Imports(ctx context.Context, a dto.Actor, account vo.CashAccountID) ([]dto.StatementImport, error) {
	return read(ctx, u.base, a, vo.PermReconciliationRead, func() ([]dto.StatementImport, error) {
		if _, err := u.bankAccount(ctx, a.CompanyID, account, false); err != nil {
			return nil, err
		}
		return u.bank.Imports(ctx, a.CompanyID, account)
	})
}

// Format: ยังไม่เคยบันทึก = found false
func (u *ReconcileUseCases) Format(ctx context.Context, a dto.Actor, account vo.CashAccountID) (dto.ImportFormat, bool, error) {
	type result struct {
		f     dto.ImportFormat
		found bool
	}
	r, err := read(ctx, u.base, a, vo.PermReconciliationRead, func() (result, error) {
		if _, err := u.bankAccount(ctx, a.CompanyID, account, false); err != nil {
			return result{}, err
		}
		f, found, err := u.bank.Format(ctx, a.CompanyID, account)
		return result{f, found}, err
	})
	return r.f, r.found, err
}

// ---------- จับคู่ ----------

func (u *ReconcileUseCases) CreateMatch(ctx context.Context, in dto.MatchInput) (vo.BankMatchID, error) {
	var id vo.BankMatchID
	err := u.write(ctx, in.Actor, vo.PermReconciliationManage, func(ctx context.Context) error {
		acct, err := u.bankAccount(ctx, in.CompanyID, in.CashAccountID, true)
		if err != nil {
			return err
		}
		st, err := u.state(ctx, in.CompanyID, in.CashAccountID)
		if err != nil {
			return err
		}
		m, book, err := u.buildMatch(ctx, in, acct, st)
		if err != nil {
			return err
		}
		if err := checkOpen(st.locked, m.Date); err != nil {
			return err
		}
		if st.beforeOpening(m.Date) {
			return domain.ErrLineBeforeOpening
		}
		id = m.ID
		return u.bank.CreateMatch(ctx, m, book)
	})
	return id, err
}

// buildMatch โหลดบรรทัดที่เลือกทั้งสองฝั่ง (ต้องมีจริงในทะเบียนนี้และยังไม่จับคู่) แล้วสร้างการจับคู่
// มียอดยกมา: บรรทัด statement ต้องลงวันที่หลังวันที่ยกมา, บรรทัดบัญชีที่ลงวันที่ถึงวันที่ยกมาต้องเป็นรายการลงย้อนหลัง
// (ผ่านหลังบันทึกยอดยกมา), รายการค้างของยอดยกมาต้องยังไม่จับคู่
func (u *ReconcileUseCases) buildMatch(ctx context.Context, in dto.MatchInput, acct *entities.CashAccount, st reconState) (*entities.Match,
	[]dto.BookRow, error) {
	var stmt []entities.MatchStatement
	if len(in.StatementIDs) > 0 {
		rows, err := u.bank.StatementLines(ctx, in.CompanyID, in.CashAccountID, in.StatementIDs)
		if err != nil {
			return nil, nil, err
		}
		byID := make(map[vo.StatementLineID]dto.StatementRow, len(rows))
		for _, r := range rows {
			byID[r.ID] = r
		}
		for _, id := range in.StatementIDs {
			r, ok := byID[id]
			if !ok {
				return nil, nil, wrapf(domain.ErrStatementNotFound, "%s", id)
			}
			if r.Match != nil {
				return nil, nil, domain.ErrLineMatched
			}
			if st.beforeOpening(r.Date) {
				return nil, nil, domain.ErrLineBeforeOpening
			}
			stmt = append(stmt, entities.MatchStatement{ID: r.ID, Date: r.Date, Amount: r.Amount})
		}
	}
	var ledgerKeys []vo.BookKey
	for _, k := range in.Book {
		if !k.IsOpening() {
			ledgerKeys = append(ledgerKeys, k)
		}
	}
	byKey, matched, backdated, err := u.ledgerLines(ctx, in.CompanyID, acct, ledgerKeys, st)
	if err != nil {
		return nil, nil, err
	}
	items := map[vo.OpeningItemID]entities.OpeningItem{}
	if st.opening != nil {
		for _, it := range st.opening.Items {
			items[it.ID] = it
		}
	}
	var book []entities.MatchBook
	var bookRows []dto.BookRow
	for _, k := range in.Book {
		if k.IsOpening() {
			it, ok := items[k.OpeningItem]
			if !ok {
				return nil, nil, wrapf(domain.ErrOpeningItemNotFound, "%s", k.OpeningItem)
			}
			if _, ok := st.openingMatches[it.ID]; ok {
				return nil, nil, domain.ErrLineMatched
			}
			book = append(book, entities.MatchBook{Key: k, Date: it.Data.Date, Amount: it.Data.Amount})
			bookRows = append(bookRows, dto.BookRow{Key: k, Date: it.Data.Date, Reference: it.Data.Reference, Description: it.Data.Description,
				Amount: it.Data.Amount})
			continue
		}
		l, ok := byKey[k]
		if !ok {
			return nil, nil, domain.ErrBookLineNotFound
		}
		if _, ok := matched[k]; ok {
			return nil, nil, domain.ErrLineMatched
		}
		if st.beforeOpening(l.Date) && !backdated[k] {
			return nil, nil, domain.ErrLineBeforeOpening
		}
		book = append(book, entities.MatchBook{Key: k, Date: l.Date, Amount: l.Amount})
		bookRows = append(bookRows, dto.BookRow{Key: k, EntryNo: l.EntryNo, Date: l.Date, Reference: l.Reference, Description: l.Description,
			Amount: l.Amount})
	}
	m, err := entities.NewMatch(in.CompanyID, in.CashAccountID, stmt, book, false, in.UserID, u.now())
	return m, bookRows, err
}

// ledgerLines: บรรทัดบัญชีตาม key + การจับคู่ + (มียอดยกมาและมีบรรทัดถึงวันที่ยกมา) บรรทัดที่ลงย้อนหลังหลังบันทึกยอดยกมา
func (u *ReconcileUseCases) ledgerLines(ctx context.Context, companyID vo.CompanyID, acct *entities.CashAccount, keys []vo.BookKey,
	st reconState) (map[vo.BookKey]ports.LedgerLine, map[vo.BookKey]dto.MatchRef, map[vo.BookKey]bool, error) {
	if len(keys) == 0 {
		return nil, nil, nil, nil
	}
	gl := acct.Data().GLAccountID
	lines, err := u.ledger.BankLines(ctx, companyID, ports.BankLineQuery{GLAccountID: gl, To: farFuture, Keys: keys, KeysOnly: true})
	if err != nil {
		return nil, nil, nil, err
	}
	byKey := make(map[vo.BookKey]ports.LedgerLine, len(lines))
	covered := false
	for _, l := range lines {
		byKey[l.Key] = l
		covered = covered || st.beforeOpening(l.Date)
	}
	matched, err := u.bank.BookMatches(ctx, companyID, keys)
	if err != nil {
		return nil, nil, nil, err
	}
	backdated := map[vo.BookKey]bool{}
	if covered {
		// วันที่ <= วันที่ยกมา และ (วันที่ >= วันถัดไป [ไม่มี] หรือผ่านหลังบันทึกยอดยกมา) = รายการลงย้อนหลัง
		after, at := st.opening.Date.AddDate(0, 0, 1), st.opening.UpdatedAt
		late, err := u.ledger.BankLines(ctx, companyID, ports.BankLineQuery{GLAccountID: gl, From: &after, To: st.opening.Date, PostedAfter: &at})
		if err != nil {
			return nil, nil, nil, err
		}
		for _, l := range late {
			backdated[l.Key] = true
		}
	}
	return byKey, matched, backdated, nil
}

// farFuture: เพดานวันที่เมื่อค้นบรรทัดบัญชีตาม key
var farFuture = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)

func (u *ReconcileUseCases) DeleteMatch(ctx context.Context, a dto.Actor, id vo.BankMatchID) error {
	return u.write(ctx, a, vo.PermReconciliationManage, func(ctx context.Context) error {
		account, date, entry, err := u.bank.FindMatch(ctx, a.CompanyID, id)
		if err != nil {
			return err
		}
		if _, err := u.bankAccount(ctx, a.CompanyID, account, true); err != nil {
			return err
		}
		locked, err := u.lockedEnd(ctx, a.CompanyID, account)
		if err != nil {
			return err
		}
		if err := checkOpen(locked, date); err != nil {
			return err
		}
		if err := u.bank.DeleteMatch(ctx, a.CompanyID, id); err != nil {
			return err
		}
		if entry == nil {
			return nil
		}
		// รายการที่สร้างจากบรรทัด statement: กลับรายการ ณ วันที่เดิม (งวดต้องเปิด) แล้วจับคู่รายการกับรายการกลับ (หักล้างเป็น 0)
		if _, err := u.openPeriod(ctx, a.CompanyID, date); err != nil {
			return err
		}
		if err := u.ledger.Reverse(ctx, a.CompanyID, a.UserID, *entry, date, "Cancel bank statement entry"); err != nil {
			return err
		}
		return u.matchReversal(ctx, a, account, *entry, date)
	})
}

// matchReversal จับคู่บรรทัดธนาคารของรายการที่ถูกกลับกับรายการกลับ — ไม่ค้างเป็นรายการกระทบยอด
func (u *ReconcileUseCases) matchReversal(ctx context.Context, a dto.Actor, account vo.CashAccountID, entry vo.EntryID, date time.Time) error {
	acct, err := u.accounts.FindByID(ctx, a.CompanyID, account)
	if err != nil {
		return err
	}
	lines, err := u.ledger.BankLines(ctx, a.CompanyID, ports.BankLineQuery{GLAccountID: acct.Data().GLAccountID, From: &date, To: date})
	if err != nil {
		return err
	}
	var book []entities.MatchBook
	var rows []dto.BookRow
	for _, l := range lines {
		if l.Key.EntryID == entry || (l.ReversalOf != nil && *l.ReversalOf == entry) {
			book = append(book, entities.MatchBook{Key: l.Key, Date: l.Date, Amount: l.Amount})
			rows = append(rows, dto.BookRow{Key: l.Key, EntryNo: l.EntryNo, Date: l.Date, Reference: l.Reference, Description: l.Description, Amount: l.Amount})
		}
	}
	if len(book) != 2 {
		return nil
	}
	m, err := entities.NewMatch(a.CompanyID, account, nil, book, true, a.UserID, u.now())
	if err != nil {
		return err
	}
	return u.bank.CreateMatch(ctx, m, rows)
}

// CreateStatementEntry สร้างรายการบัญชีจากบรรทัด statement ที่ยังไม่จับคู่ (ค่าธรรมเนียม / ดอกเบี้ย / ภาษีถูกหัก ณ ที่จ่าย ฯลฯ)
// ลงวันที่ของบรรทัด สมุดรายวันรับ (เงินเข้า) / จ่าย (เงินออก) ตามค่าตั้ง แล้วจับคู่บรรทัดกับบรรทัดธนาคารของรายการใน transaction เดียว
func (u *ReconcileUseCases) CreateStatementEntry(ctx context.Context, in dto.StatementEntryInput) (dto.StatementEntryResult, error) {
	var res dto.StatementEntryResult
	err := u.writeWith(ctx, in.Actor, vo.PermReconciliationManage, func(ctx context.Context, cs ports.CompanySettings) error {
		l, matched, err := u.bank.FindStatementLine(ctx, in.CompanyID, in.LineID)
		if err != nil {
			return err
		}
		acct, err := u.bankAccount(ctx, in.CompanyID, l.CashAccountID, true)
		if err != nil {
			return err
		}
		if matched {
			return domain.ErrLineMatched
		}
		locked, err := u.lockedEnd(ctx, in.CompanyID, l.CashAccountID)
		if err != nil {
			return err
		}
		if err := checkOpen(locked, l.Data.Date); err != nil {
			return err
		}
		opening, _, err := u.bank.Opening(ctx, in.CompanyID, l.CashAccountID)
		if err != nil {
			return err
		}
		if opening != nil && opening.Covers(l.Data.Date) {
			return domain.ErrLineBeforeOpening
		}
		settings, err := u.settings.Get(ctx, in.CompanyID)
		if err != nil {
			return err
		}
		key, journal := "receipt_journal_id", settings.ReceiptJournalID
		if l.Data.Amount.IsNegative() {
			key, journal = "payment_journal_id", settings.PaymentJournalID
		}
		if err := settings.Require(key); err != nil {
			return err
		}
		gl := acct.Data().GLAccountID
		lines, err := entities.StatementEntry(l.Data.Amount, gl, in.Lines, cs.AmountDecimals)
		if err != nil {
			return err
		}
		ids := make([]vo.GLAccountID, len(in.Lines))
		for i, x := range in.Lines {
			ids[i] = x.AccountID
		}
		if err := u.checkAccounts(ctx, in.CompanyID, ids); err != nil {
			return err
		}
		if _, err := u.openPeriod(ctx, in.CompanyID, l.Data.Date); err != nil {
			return err
		}
		desc := in.Description
		if desc == "" {
			desc = l.Data.Description
		}
		if desc == "" {
			desc = "Bank statement"
		}
		entryID, entryNo, err := u.post(ctx, in.Actor, *journal, l.Data.Date, desc, l.Data.Reference, ports.LedgerEntry{Lines: lines})
		if err != nil {
			return err
		}
		// บัญชีธนาคารเป็นบรรทัดแรกของรายการ (StatementEntry)
		bookKey := vo.BookKey{EntryID: *entryID, LineNo: 1}
		m, err := entities.NewMatch(in.CompanyID, l.CashAccountID, []entities.MatchStatement{{ID: l.ID, Date: l.Data.Date, Amount: l.Data.Amount}},
			[]entities.MatchBook{{Key: bookKey, Date: l.Data.Date, Amount: l.Data.Amount}}, false, in.UserID, u.now())
		if err != nil {
			return err
		}
		m.EntryID = entryID
		res = dto.StatementEntryResult{MatchID: m.ID, EntryID: *entryID, EntryNo: entryNo}
		return u.bank.CreateMatch(ctx, m, []dto.BookRow{{Key: bookKey, EntryNo: entryNo, Date: l.Data.Date, Reference: l.Data.Reference,
			Description: desc, Amount: l.Data.Amount}})
	})
	return res, err
}

// AutoMatch จับคู่บรรทัดค้างของเดือนอัตโนมัติ (คืนจำนวนการจับคู่ที่สร้าง):
//   - ฝั่งบัญชี: รายการกับรายการกลับของมัน (ยอดหักล้างเป็น 0)
//   - บรรทัด statement 1 ต่อบรรทัดบัญชี 1 ที่ยอดเท่ากัน วันที่ห่างไม่เกิน 7 วัน และเป็นคู่เดียวที่เป็นไปได้ของทั้งสองฝั่ง
//     (รายการค้างของยอดยกมาไม่จำกัดระยะวันที่ — เช็คที่ออกก่อนวันที่ยกมาขึ้นเงินเมื่อใดก็ได้)
func (u *ReconcileUseCases) AutoMatch(ctx context.Context, in dto.PeriodInput) (int, error) {
	count := 0
	err := u.write(ctx, in.Actor, vo.PermReconciliationManage, func(ctx context.Context) error {
		acct, err := u.bankAccount(ctx, in.CompanyID, in.CashAccountID, true)
		if err != nil {
			return err
		}
		st, err := u.state(ctx, in.CompanyID, in.CashAccountID)
		if err != nil {
			return err
		}
		w, err := u.workspace(ctx, in.CompanyID, acct, in.Period, st)
		if err != nil {
			return err
		}
		create := func(stmt []entities.MatchStatement, book []entities.MatchBook, rows []dto.BookRow) error {
			m, err := entities.NewMatch(in.CompanyID, in.CashAccountID, stmt, book, true, in.UserID, u.now())
			if err != nil {
				return err
			}
			if checkOpen(st.locked, m.Date) != nil || st.beforeOpening(m.Date) {
				return nil
			}
			count++
			return u.bank.CreateMatch(ctx, m, rows)
		}
		for _, p := range autoPairs(w) {
			var stmt []entities.MatchStatement
			var book []entities.MatchBook
			var rows []dto.BookRow
			if p.stmt != nil {
				stmt = append(stmt, entities.MatchStatement{ID: p.stmt.ID, Date: p.stmt.Date, Amount: p.stmt.Amount})
			}
			for _, b := range p.book {
				book = append(book, entities.MatchBook{Key: b.Key, Date: b.Date, Amount: b.Amount})
				rows = append(rows, b)
			}
			if err := create(stmt, book, rows); err != nil {
				return err
			}
		}
		return nil
	})
	return count, err
}

type autoPair struct {
	stmt *dto.StatementRow
	book []dto.BookRow
}

func daysApart(a, b time.Time) int {
	d := a.Sub(b).Hours() / 24
	if d < 0 {
		d = -d
	}
	return int(d)
}

// autoPairs เลือกคู่จากบรรทัดค้างที่ยังไม่จับคู่เลย (บรรทัดที่จับคู่ในเดือนหลังแล้วไม่ใช้)
func autoPairs(w dto.Workspace) []autoPair {
	var out []autoPair
	usedBook := map[vo.BookKey]bool{}
	free := make([]dto.BookRow, 0, len(w.Book))
	for _, b := range w.Book {
		if b.Match == nil {
			free = append(free, b)
		}
	}
	// รายการกับรายการกลับ
	byEntry := map[vo.EntryID][]int{}
	for i, b := range free {
		byEntry[b.Key.EntryID] = append(byEntry[b.Key.EntryID], i)
	}
	for _, r := range free {
		if r.ReversalOf == nil || usedBook[r.Key] {
			continue
		}
		for _, i := range byEntry[*r.ReversalOf] {
			o := free[i]
			if !usedBook[o.Key] && o.Amount.Equal(r.Amount.Neg()) {
				usedBook[o.Key], usedBook[r.Key] = true, true
				out = append(out, autoPair{book: []dto.BookRow{o, r}})
				break
			}
		}
	}
	// 1:1 ยอดเท่ากัน — ต้องเป็นคู่เดียวทั้งสองทาง
	stmtCands := map[vo.StatementLineID][]int{}
	bookCands := map[vo.BookKey]int{}
	for _, s := range w.Statement {
		if s.Match != nil {
			continue
		}
		for bi, b := range free {
			if !usedBook[b.Key] && b.Amount.Equal(s.Amount) && (b.Key.IsOpening() || daysApart(b.Date, s.Date) <= autoMatchDays) {
				stmtCands[s.ID] = append(stmtCands[s.ID], bi)
				bookCands[b.Key]++
			}
		}
	}
	for i := range w.Statement {
		s := w.Statement[i]
		c := stmtCands[s.ID]
		if len(c) != 1 || bookCands[free[c[0]].Key] != 1 {
			continue
		}
		out = append(out, autoPair{stmt: &w.Statement[i], book: []dto.BookRow{free[c[0]]}})
	}
	return out
}

// ---------- ปิด / เปิดเดือน ----------

// Close ปิดกระทบยอดของเดือน: คำนวณใหม่ใน transaction (ล็อกทะเบียน) แล้วเก็บยอดและรายการค้างไว้เป็นเอกสาร
func (u *ReconcileUseCases) Close(ctx context.Context, in dto.CloseInput) (vo.ReconciliationID, error) {
	var id vo.ReconciliationID
	err := u.write(ctx, in.Actor, vo.PermReconciliationManage, func(ctx context.Context) error {
		acct, err := u.bankAccount(ctx, in.CompanyID, in.CashAccountID, true)
		if err != nil {
			return err
		}
		st, err := u.state(ctx, in.CompanyID, in.CashAccountID)
		if err != nil {
			return err
		}
		w, err := u.workspace(ctx, in.CompanyID, acct, in.Period, st)
		if err != nil {
			return err
		}
		if st.latest == nil && st.opening != nil {
			if first := st.opening.FirstPeriod(); first != in.Period {
				return wrapf(domain.ErrMonthNotNext, "next month is %04d-%02d", first.Year, first.Month)
			}
		}
		items := reconItems(w)
		sort.SliceStable(items, func(i, j int) bool { return items[i].Date.Before(items[j].Date) })
		r, err := entities.CloseReconciliation(in.CompanyID, in.CashAccountID, in.Period, st.latest, in.StatementBalance, w.Totals, items,
			in.UserID, u.now())
		if err != nil {
			return err
		}
		id = r.ID
		return u.bank.CreateReconciliation(ctx, r)
	})
	return id, err
}

// Reopen เปิดเดือนล่าสุดที่ปิดใหม่ (เอกสารเดิมเก็บไว้เป็นประวัติ สถานะ reopened)
func (u *ReconcileUseCases) Reopen(ctx context.Context, a dto.Actor, id vo.ReconciliationID) error {
	return u.write(ctx, a, vo.PermReconciliationManage, func(ctx context.Context) error {
		r, err := u.bank.FindReconciliation(ctx, a.CompanyID, id)
		if err != nil {
			return err
		}
		if _, err := u.bankAccount(ctx, a.CompanyID, r.CashAccountID, true); err != nil {
			return err
		}
		latest, err := u.bank.LatestClosed(ctx, a.CompanyID, r.CashAccountID)
		if err != nil {
			return err
		}
		if err := r.Reopen(latest != nil && latest.ID == r.ID, a.UserID, u.now()); err != nil {
			return err
		}
		return u.bank.UpdateReconStatus(ctx, r)
	})
}

func (u *ReconcileUseCases) Get(ctx context.Context, a dto.Actor, id vo.ReconciliationID) (dto.Reconciliation, error) {
	return read(ctx, u.base, a, vo.PermReconciliationRead, func() (dto.Reconciliation, error) {
		return u.bank.GetReconciliation(ctx, a.CompanyID, id)
	})
}

func (u *ReconcileUseCases) List(ctx context.Context, a dto.Actor, f dto.ReconFilter) (listing.Result[dto.ReconSummary], error) {
	return read(ctx, u.base, a, vo.PermReconciliationRead, func() (listing.Result[dto.ReconSummary], error) {
		return u.bank.ListReconciliations(ctx, a.CompanyID, f)
	})
}

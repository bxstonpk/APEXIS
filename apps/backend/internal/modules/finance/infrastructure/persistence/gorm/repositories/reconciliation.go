package repositories

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"apexis/backend/internal/modules/finance/application/dto"
	ports "apexis/backend/internal/modules/finance/application/ports/repositories"
	"apexis/backend/internal/modules/finance/domain/entities"
	domain "apexis/backend/internal/modules/finance/domain/errors"
	vo "apexis/backend/internal/modules/finance/domain/value_objects"
	gp "apexis/backend/internal/modules/finance/infrastructure/persistence/gorm"
	"apexis/backend/internal/modules/finance/infrastructure/persistence/gorm/models"
	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/listing"
)

var _ ports.BankRepository = (*BankRepository)(nil)

type BankRepository struct{ db *gorm.DB }

func NewBankRepository(db *gorm.DB) *BankRepository { return &BankRepository{db: db} }

func (r *BankRepository) conn(ctx context.Context) *gorm.DB { return database.Conn(ctx, r.db) }

func (r *BankRepository) LockAccount(ctx context.Context, companyID vo.CompanyID, id vo.CashAccountID) (*entities.CashAccount, error) {
	var m models.CashAccountModel
	err := r.conn(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("company_id = ? AND id = ?", uuid.UUID(companyID), uuid.UUID(id)).Take(&m).Error
	if database.IsNotFound(err) {
		return nil, domain.ErrCashAccountNotFound
	}
	if err != nil {
		return nil, err
	}
	return gp.ToEntity(m), nil
}

// ---------- รูปแบบไฟล์ ----------

func (r *BankRepository) Format(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID) (dto.ImportFormat, bool, error) {
	var ms []models.BankFormatModel
	err := r.conn(ctx).Where("company_id = ? AND cash_account_id = ?", uuid.UUID(companyID), uuid.UUID(account)).Limit(1).Find(&ms).Error
	if err != nil || len(ms) == 0 {
		return dto.ImportFormat{}, false, err
	}
	m := ms[0]
	return dto.ImportFormat{Encoding: m.Encoding, Delimiter: m.Delimiter, SkipRows: m.SkipRows, DateColumn: m.DateColumn, DateFormat: m.DateFormat,
		DescriptionColumn: m.DescriptionColumn, ReferenceColumn: m.ReferenceColumn, AmountMode: m.AmountMode, WithdrawalColumn: m.WithdrawalColumn,
		DepositColumn: m.DepositColumn, AmountColumn: m.AmountColumn, BalanceColumn: m.BalanceColumn}, true, nil
}

func (r *BankRepository) SaveFormat(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, f dto.ImportFormat) error {
	m := models.BankFormatModel{CompanyID: uuid.UUID(companyID), CashAccountID: uuid.UUID(account), Encoding: f.Encoding, Delimiter: f.Delimiter,
		SkipRows: f.SkipRows, DateColumn: f.DateColumn, DateFormat: f.DateFormat, DescriptionColumn: f.DescriptionColumn,
		ReferenceColumn: f.ReferenceColumn, AmountMode: f.AmountMode, WithdrawalColumn: f.WithdrawalColumn, DepositColumn: f.DepositColumn,
		AmountColumn: f.AmountColumn, BalanceColumn: f.BalanceColumn, UpdatedAt: time.Now().UTC()}
	return r.conn(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "company_id"}, {Name: "cash_account_id"}},
		UpdateAll: true,
	}).Omit(clause.Associations).Create(&m).Error
}

// ---------- การนำเข้า ----------

func (r *BankRepository) CreateImport(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, id vo.StatementImportID, fileName string,
	lines, skipped int, by vo.UserID, at time.Time) error {
	m := models.BankImportModel{ID: uuid.UUID(id), CompanyID: uuid.UUID(companyID), CashAccountID: uuid.UUID(account), FileName: fileName,
		Lines: lines, Skipped: skipped, CreatedBy: uuid.UUID(by), CreatedAt: at}
	return r.conn(ctx).Omit(clause.Associations).Create(&m).Error
}

// ImportInfo — 1 query: ทะเบียน + วันที่แรกสุด + มีบรรทัดที่จับคู่แล้วหรือไม่
func (r *BankRepository) ImportInfo(ctx context.Context, companyID vo.CompanyID, id vo.StatementImportID) (vo.CashAccountID, *time.Time, bool, error) {
	var rows []struct {
		CashAccountID uuid.UUID
		First         *time.Time
		Matched       bool
	}
	err := r.conn(ctx).Table("finance_bank_statement_imports AS i").
		Select("i.cash_account_id, MIN(s.date) AS first, COALESCE(BOOL_OR(ms.statement_line_id IS NOT NULL), false) AS matched").
		Joins("LEFT JOIN finance_bank_statement_lines s ON s.import_id = i.id").
		Joins("LEFT JOIN finance_bank_match_statement_lines ms ON ms.statement_line_id = s.id").
		Where("i.company_id = ? AND i.id = ?", uuid.UUID(companyID), uuid.UUID(id)).
		Group("i.cash_account_id").Scan(&rows).Error
	if err != nil {
		return vo.CashAccountID{}, nil, false, err
	}
	if len(rows) == 0 {
		return vo.CashAccountID{}, nil, false, domain.ErrImportNotFound
	}
	return vo.CashAccountID(rows[0].CashAccountID), rows[0].First, rows[0].Matched, nil
}

// DeleteImport: บรรทัดของไฟล์ถูกลบตาม (FK CASCADE) — บรรทัดที่จับคู่แล้วกันไว้ด้วย FK RESTRICT
func (r *BankRepository) DeleteImport(ctx context.Context, companyID vo.CompanyID, id vo.StatementImportID) error {
	res := r.conn(ctx).Where("company_id = ? AND id = ?", uuid.UUID(companyID), uuid.UUID(id)).Delete(&models.BankImportModel{})
	if res.Error != nil {
		if database.IsForeignKeyViolation(res.Error) {
			return domain.ErrImportHasMatches
		}
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrImportNotFound
	}
	return nil
}

// Imports — 1 query: ไฟล์ของทะเบียน (ล่าสุดก่อน) พร้อมช่วงวันที่ของบรรทัด
func (r *BankRepository) Imports(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID) ([]dto.StatementImport, error) {
	var rows []struct {
		ID        uuid.UUID
		FileName  string
		Lines     int
		Skipped   int
		FirstDate *time.Time
		LastDate  *time.Time
		CreatedAt time.Time
		CreatedBy uuid.UUID
	}
	err := r.conn(ctx).Table("finance_bank_statement_imports AS i").
		Select("i.id, i.file_name, i.lines, i.skipped, MIN(s.date) AS first_date, MAX(s.date) AS last_date, i.created_at, i.created_by").
		Joins("LEFT JOIN finance_bank_statement_lines s ON s.import_id = i.id").
		Where("i.company_id = ? AND i.cash_account_id = ?", uuid.UUID(companyID), uuid.UUID(account)).
		Group("i.id").Order("i.created_at DESC, i.id").Limit(200).Scan(&rows).Error
	out := make([]dto.StatementImport, len(rows))
	for i, x := range rows {
		out[i] = dto.StatementImport{ID: x.ID.String(), FileName: x.FileName, Lines: x.Lines, Skipped: x.Skipped, FirstDate: x.FirstDate,
			LastDate: x.LastDate, CreatedAt: x.CreatedAt, CreatedByID: vo.UserID(x.CreatedBy)}
	}
	return out, err
}

// ---------- บรรทัด statement ----------

func (r *BankRepository) CreateStatementLines(ctx context.Context, lines []*entities.StatementLine) error {
	if len(lines) == 0 {
		return nil
	}
	ms := make([]models.BankStatementModel, len(lines))
	for i, l := range lines {
		ms[i] = gp.StatementToModel(l, i+1)
	}
	return r.conn(ctx).Omit(clause.Associations).CreateInBatches(&ms, 500).Error
}

func (r *BankRepository) FindStatementLine(ctx context.Context, companyID vo.CompanyID, id vo.StatementLineID) (*entities.StatementLine, bool, error) {
	var rows []struct {
		models.BankStatementModel
		Matched bool
	}
	err := r.conn(ctx).Table("finance_bank_statement_lines AS s").
		Select("s.*, EXISTS (SELECT 1 FROM finance_bank_match_statement_lines ms WHERE ms.statement_line_id = s.id) AS matched").
		Where("s.company_id = ? AND s.id = ?", uuid.UUID(companyID), uuid.UUID(id)).Limit(1).Scan(&rows).Error
	if err != nil {
		return nil, false, err
	}
	if len(rows) == 0 {
		return nil, false, domain.ErrStatementNotFound
	}
	return gp.StatementToEntity(rows[0].BankStatementModel), rows[0].Matched, nil
}

func (r *BankRepository) UpdateStatementLine(ctx context.Context, l *entities.StatementLine) error {
	m := gp.StatementToModel(l, 0)
	res := r.conn(ctx).Model(&models.BankStatementModel{}).Where("company_id = ? AND id = ?", m.CompanyID, m.ID).
		Updates(map[string]any{"date": m.Date, "description": m.Description, "reference": m.Reference, "amount": m.Amount, "balance": m.Balance})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrStatementNotFound
	}
	return nil
}

func (r *BankRepository) DeleteStatementLine(ctx context.Context, companyID vo.CompanyID, id vo.StatementLineID) error {
	res := r.conn(ctx).Where("company_id = ? AND id = ?", uuid.UUID(companyID), uuid.UUID(id)).Delete(&models.BankStatementModel{})
	if res.Error != nil {
		if database.IsForeignKeyViolation(res.Error) {
			return domain.ErrLineMatched
		}
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrStatementNotFound
	}
	return nil
}

type StmtRow struct {
	ID          uuid.UUID
	Date        time.Time
	Description string
	Reference   string
	Amount      decimal.Decimal
	Balance     *decimal.Decimal
	ImportID    *uuid.UUID
	MatchID     *uuid.UUID
	MatchDate   *time.Time
}

func (x StmtRow) dto() dto.StatementRow {
	out := dto.StatementRow{ID: vo.StatementLineID(x.ID), Date: x.Date, Description: x.Description, Reference: x.Reference, Amount: x.Amount,
		Balance: x.Balance, Imported: x.ImportID != nil}
	if x.MatchID != nil && x.MatchDate != nil {
		out.Match = &dto.MatchRef{ID: x.MatchID.String(), Date: *x.MatchDate}
	}
	return out
}

const stmtColumns = "s.id, s.date, s.description, s.reference, s.amount, s.balance, s.import_id, m.id AS match_id, m.date AS match_date"

// stmtBase: บรรทัดของทะเบียน + การจับคู่ (ถ้ามี) — บรรทัดหนึ่งอยู่ได้ในการจับคู่เดียว (PK) จึงไม่ซ้ำแถว
func (r *BankRepository) stmtBase(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID) *gorm.DB {
	return r.conn(ctx).Table("finance_bank_statement_lines AS s").
		Joins("LEFT JOIN finance_bank_match_statement_lines ms ON ms.statement_line_id = s.id").
		Joins("LEFT JOIN finance_bank_matches m ON m.id = ms.match_id").
		Where("s.company_id = ? AND s.cash_account_id = ?", uuid.UUID(companyID), uuid.UUID(account))
}

func scanStatement(q *gorm.DB) ([]dto.StatementRow, error) {
	var rows []StmtRow
	if err := q.Select(stmtColumns).Order("s.date, s.created_at, s.row_no, s.id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.StatementRow, len(rows))
	for i, x := range rows {
		out[i] = x.dto()
	}
	return out, nil
}

func (r *BankRepository) StatementLines(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, ids []vo.StatementLineID) ([]dto.StatementRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	raw := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		raw[i] = uuid.UUID(id)
	}
	return scanStatement(r.stmtBase(ctx, companyID, account).Where("s.id IN ?", raw))
}

func (r *BankRepository) StatementData(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, from, to time.Time) ([]entities.StatementLineData, error) {
	var ms []models.BankStatementModel
	err := r.conn(ctx).Select("date", "description", "reference", "amount", "balance").
		Where("company_id = ? AND cash_account_id = ? AND date BETWEEN ? AND ?", uuid.UUID(companyID), uuid.UUID(account), from, to).Find(&ms).Error
	out := make([]entities.StatementLineData, len(ms))
	for i, m := range ms {
		out[i] = entities.StatementLineData{Date: m.Date.UTC(), Description: m.Description, Reference: m.Reference, Amount: m.Amount, Balance: m.Balance}
		out[i].Date = time.Date(out[i].Date.Year(), out[i].Date.Month(), out[i].Date.Day(), 0, 0, 0, 0, time.UTC)
	}
	return out, err
}

func (r *BankRepository) OutstandingStatement(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, after *time.Time,
	end time.Time) ([]dto.StatementRow, error) {
	q := r.stmtBase(ctx, companyID, account).Where("s.date <= ? AND (m.id IS NULL OR m.date > ?)", end, end)
	if after != nil {
		q = q.Where("s.date > ?", *after)
	}
	rows, err := scanStatement(q)
	if rows == nil {
		rows = []dto.StatementRow{}
	}
	return rows, err
}

// StatementBalance — 1 query: ผลรวมบรรทัดถึง end (หลัง after ถ้าระบุ) + ยอดคงเหลือตามไฟล์ของบรรทัดล่าสุดที่มี
func (r *BankRepository) StatementBalance(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, after *time.Time,
	end time.Time) (vo.Money, *vo.Money, error) {
	var row struct {
		Total decimal.Decimal
		Last  *decimal.Decimal
	}
	c, a := uuid.UUID(companyID), uuid.UUID(account)
	err := r.conn(ctx).Raw(`SELECT
		COALESCE((SELECT SUM(amount) FROM finance_bank_statement_lines WHERE company_id = ? AND cash_account_id = ? AND date <= ?
			AND (?::date IS NULL OR date > ?::date)), 0) AS total,
		(SELECT balance FROM finance_bank_statement_lines WHERE company_id = ? AND cash_account_id = ? AND date <= ? AND balance IS NOT NULL
			ORDER BY date DESC, created_at DESC, row_no DESC LIMIT 1) AS last`, c, a, end, after, after, c, a, end).Scan(&row).Error
	return row.Total, row.Last, err
}

// ---------- การจับคู่ ----------

func (r *BankRepository) CreateMatch(ctx context.Context, m *entities.Match, book []dto.BookRow) error {
	db := r.conn(ctx)
	mm := gp.MatchToModel(m)
	if err := db.Omit(clause.Associations).Create(&mm).Error; err != nil {
		return err
	}
	if len(m.Statement) > 0 {
		ss := make([]models.BankMatchStmtModel, len(m.Statement))
		for i, s := range m.Statement {
			ss[i] = models.BankMatchStmtModel{StatementLineID: uuid.UUID(s.ID), MatchID: mm.ID}
		}
		if err := db.Omit(clause.Associations).Create(&ss).Error; err != nil {
			return matchErr(err)
		}
	}
	var bs []models.BankMatchBookModel
	var ops []models.BankMatchOpeningModel
	for _, b := range book {
		if b.Key.IsOpening() {
			ops = append(ops, models.BankMatchOpeningModel{OpeningItemID: uuid.UUID(b.Key.OpeningItem), MatchID: mm.ID})
			continue
		}
		bs = append(bs, models.BankMatchBookModel{CompanyID: mm.CompanyID, EntryID: uuid.UUID(b.Key.EntryID), LineNo: b.Key.LineNo, MatchID: mm.ID,
			EntryNo: b.EntryNo, Date: b.Date, Reference: trim(b.Reference, 100), Description: trim(b.Description, 500), Amount: b.Amount})
	}
	if len(bs) > 0 {
		if err := db.Create(&bs).Error; err != nil {
			return matchErr(err)
		}
	}
	if len(ops) > 0 {
		if err := db.Omit(clause.Associations).Create(&ops).Error; err != nil {
			if database.IsForeignKeyViolation(err) {
				return domain.ErrOpeningItemNotFound
			}
			return matchErr(err)
		}
	}
	return nil
}

func trim(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func matchErr(err error) error {
	if database.IsUniqueViolation(err) {
		return domain.ErrLineMatched
	}
	if database.IsForeignKeyViolation(err) {
		return domain.ErrStatementNotFound
	}
	return err
}

func (r *BankRepository) FindMatch(ctx context.Context, companyID vo.CompanyID, id vo.BankMatchID) (vo.CashAccountID, time.Time, *vo.EntryID, error) {
	var ms []models.BankMatchModel
	err := r.conn(ctx).Select("cash_account_id", "date", "entry_id").Where("company_id = ? AND id = ?", uuid.UUID(companyID), uuid.UUID(id)).
		Limit(1).Find(&ms).Error
	if err != nil {
		return vo.CashAccountID{}, time.Time{}, nil, err
	}
	if len(ms) == 0 {
		return vo.CashAccountID{}, time.Time{}, nil, domain.ErrMatchNotFound
	}
	var entry *vo.EntryID
	if ms[0].EntryID != nil {
		e := vo.EntryID(*ms[0].EntryID)
		entry = &e
	}
	return vo.CashAccountID(ms[0].CashAccountID), ms[0].Date, entry, nil
}

func (r *BankRepository) DeleteMatch(ctx context.Context, companyID vo.CompanyID, id vo.BankMatchID) error {
	res := r.conn(ctx).Where("company_id = ? AND id = ?", uuid.UUID(companyID), uuid.UUID(id)).Delete(&models.BankMatchModel{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrMatchNotFound
	}
	return nil
}

// keyChunk: จำนวน key ต่อ query (2 parameter ต่อ key — ต่ำกว่าเพดาน 65535 ของ postgres)
const keyChunk = 5000

// BookMatches — 1 query ต่อ 5,000 บรรทัด (key ของยอดยกมาไม่ query — การจับคู่ของรายการค้างอ่านพร้อมยอดยกมา)
func (r *BankRepository) BookMatches(ctx context.Context, companyID vo.CompanyID, all []vo.BookKey) (map[vo.BookKey]dto.MatchRef, error) {
	out := map[vo.BookKey]dto.MatchRef{}
	keys := make([]vo.BookKey, 0, len(all))
	for _, k := range all {
		if !k.IsOpening() {
			keys = append(keys, k)
		}
	}
	for start := 0; start < len(keys); start += keyChunk {
		part := keys[start:min(start+keyChunk, len(keys))]
		tuples := make([]string, len(part))
		args := []any{uuid.UUID(companyID)}
		for i, k := range part {
			tuples[i] = "(?::uuid, ?::int)"
			args = append(args, uuid.UUID(k.EntryID), k.LineNo)
		}
		var rows []struct {
			EntryID uuid.UUID
			LineNo  int
			MatchID uuid.UUID
			Date    time.Time
		}
		err := r.conn(ctx).Table("finance_bank_match_book_lines AS b").Select("b.entry_id, b.line_no, m.id AS match_id, m.date").
			Joins("JOIN finance_bank_matches m ON m.id = b.match_id").
			Where("b.company_id = ? AND (b.entry_id, b.line_no) IN ("+strings.Join(tuples, ", ")+")", args...).Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		for _, x := range rows {
			out[vo.BookKey{EntryID: vo.EntryID(x.EntryID), LineNo: x.LineNo}] = dto.MatchRef{ID: x.MatchID.String(), Date: x.Date}
		}
	}
	return out, nil
}

// Matches — 2 query (one-to-many สองฝั่ง): บรรทัด statement ของการจับคู่ในช่วง + บรรทัดฝั่งบัญชีของการจับคู่ในช่วง
// (บรรทัดบัญชี UNION ALL รายการค้างของยอดยกมา — การจับคู่ฝั่งเดียวอยู่ใน query เดียว — รวมตาม id)
func (r *BankRepository) Matches(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, from *time.Time, to time.Time) ([]dto.MatchView, error) {
	scope := func(q *gorm.DB) *gorm.DB {
		q = q.Where("m.company_id = ? AND m.cash_account_id = ? AND m.date <= ?", uuid.UUID(companyID), uuid.UUID(account), to)
		if from != nil {
			q = q.Where("m.date >= ?", *from)
		}
		return q
	}
	type Head struct {
		MID      uuid.UUID
		MDate    time.Time
		MAuto    bool
		MEntry   bool
		MCreated time.Time
	}
	const headCols = "m.id AS m_id, m.date AS m_date, m.auto AS m_auto, m.entry_id IS NOT NULL AS m_entry, m.created_at AS m_created"
	var srows []struct {
		Head
		StmtRow
	}
	err := scope(r.conn(ctx).Table("finance_bank_matches AS m").
		Joins("JOIN finance_bank_match_statement_lines ms ON ms.match_id = m.id").
		Joins("JOIN finance_bank_statement_lines s ON s.id = ms.statement_line_id")).
		Select(headCols + ", s.id, s.date, s.description, s.reference, s.amount, s.balance, s.import_id").
		Order("s.date, s.row_no").Scan(&srows).Error
	if err != nil {
		return nil, err
	}
	var brows []struct {
		Head
		EntryID       *uuid.UUID
		LineNo        *int
		OpeningItemID *uuid.UUID
		EntryNo       string
		Date          time.Time
		Reference     string
		Description   string
		Amount        decimal.Decimal
	}
	where := "m.company_id = ? AND m.cash_account_id = ? AND m.date <= ?"
	args := []any{uuid.UUID(companyID), uuid.UUID(account), to}
	if from != nil {
		where += " AND m.date >= ?"
		args = append(args, *from)
	}
	err = r.conn(ctx).Raw(`SELECT `+headCols+`, b.entry_id, b.line_no, NULL::uuid AS opening_item_id, b.entry_no, b.date, b.reference,
			b.description, b.amount
		FROM finance_bank_matches m JOIN finance_bank_match_book_lines b ON b.match_id = m.id WHERE `+where+`
		UNION ALL
		SELECT `+headCols+`, NULL::uuid, NULL::int, i.id, '', i.date, i.reference, i.description, i.amount
		FROM finance_bank_matches m JOIN finance_bank_match_opening_items mo ON mo.match_id = m.id
			JOIN finance_bank_opening_items i ON i.id = mo.opening_item_id WHERE `+where+`
		ORDER BY date, entry_no, line_no`, append(append([]any{}, args...), args...)...).Scan(&brows).Error
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]*dto.MatchView{}
	get := func(h Head) *dto.MatchView {
		v, ok := byID[h.MID]
		if !ok {
			v = &dto.MatchView{ID: h.MID.String(), Date: h.MDate, Auto: h.MAuto, Entry: h.MEntry, CreatedAt: h.MCreated, Statement: []dto.StatementRow{}, Book: []dto.BookRow{}}
			byID[h.MID] = v
		}
		return v
	}
	for _, x := range srows {
		v := get(x.Head)
		v.Statement = append(v.Statement, x.StmtRow.dto())
	}
	for _, x := range brows {
		v := get(x.Head)
		var key vo.BookKey
		switch {
		case x.OpeningItemID != nil:
			key = vo.OpeningKey(vo.OpeningItemID(*x.OpeningItemID))
		case x.EntryID != nil && x.LineNo != nil:
			key = vo.BookKey{EntryID: vo.EntryID(*x.EntryID), LineNo: *x.LineNo}
		}
		v.Book = append(v.Book, dto.BookRow{Key: key, EntryNo: x.EntryNo, Date: x.Date, Reference: x.Reference, Description: x.Description,
			Amount: x.Amount})
	}
	out := make([]dto.MatchView, 0, len(byID))
	for _, v := range byID {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Date.Equal(out[j].Date) {
			return out[i].Date.After(out[j].Date)
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

// ---------- เอกสารกระทบยอด ----------

func (r *BankRepository) items(ctx context.Context, id uuid.UUID) ([]models.BankReconItemModel, error) {
	var items []models.BankReconItemModel
	err := r.conn(ctx).Where("reconciliation_id = ?", id).Order("seq").Find(&items).Error
	return items, err
}

// LatestClosed — 2 query: หัวเอกสาร + รายการค้าง
func (r *BankRepository) LatestClosed(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID) (*entities.Reconciliation, error) {
	var ms []models.BankReconModel
	err := r.conn(ctx).Where("company_id = ? AND cash_account_id = ? AND status = ?", uuid.UUID(companyID), uuid.UUID(account), string(vo.ReconClosed)).
		Order("year DESC, month DESC").Limit(1).Find(&ms).Error
	if err != nil || len(ms) == 0 {
		return nil, err
	}
	items, err := r.items(ctx, ms[0].ID)
	if err != nil {
		return nil, err
	}
	return gp.ReconToEntity(ms[0], items), nil
}

func (r *BankRepository) CreateReconciliation(ctx context.Context, rec *entities.Reconciliation) error {
	db := r.conn(ctx)
	m := gp.ReconToModel(rec)
	if err := db.Omit(clause.Associations).Create(&m).Error; err != nil {
		if database.IsUniqueViolation(err) {
			return domain.ErrMonthReconciled
		}
		return err
	}
	if items := gp.ReconItemsToModel(rec); len(items) > 0 {
		return db.CreateInBatches(&items, 500).Error
	}
	return nil
}

func (r *BankRepository) UpdateReconStatus(ctx context.Context, rec *entities.Reconciliation) error {
	m := gp.ReconToModel(rec)
	res := r.conn(ctx).Model(&models.BankReconModel{}).Where("company_id = ? AND id = ?", m.CompanyID, m.ID).
		Updates(map[string]any{"status": m.Status, "reopened_by": m.ReopenedBy, "reopened_at": m.ReopenedAt})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrReconcileNotFound
	}
	return nil
}

func (r *BankRepository) FindReconciliation(ctx context.Context, companyID vo.CompanyID, id vo.ReconciliationID) (*entities.Reconciliation, error) {
	var ms []models.BankReconModel
	if err := r.conn(ctx).Where("company_id = ? AND id = ?", uuid.UUID(companyID), uuid.UUID(id)).Limit(1).Find(&ms).Error; err != nil {
		return nil, err
	}
	if len(ms) == 0 {
		return nil, domain.ErrReconcileNotFound
	}
	return gp.ReconToEntity(ms[0], nil), nil
}

type reconRow struct {
	models.BankReconModel
	AccountCode string
	AccountName string
	BankName    string
	AccountNo   string
	ItemCount   int
	Total       int64
}

func (x reconRow) summary() dto.ReconSummary {
	e := gp.ReconToEntity(x.BankReconModel, nil)
	return dto.ReconSummary{ID: x.ID.String(), Account: dto.AccountRef{ID: x.CashAccountID.String(), Code: x.AccountCode, Name: x.AccountName,
		BankName: x.BankName, AccountNo: x.AccountNo}, Period: e.Period, EndDate: e.Period.End(), Totals: e.Totals, Status: e.Status,
		ItemCount: x.ItemCount, ClosedBy: e.ClosedBy, ClosedAt: e.ClosedAt, ReopenedAt: e.ReopenedAt}
}

const reconColumns = `r.*, a.code AS account_code, a.name AS account_name, a.bank_name, a.account_no,
	(SELECT COUNT(*) FROM finance_bank_reconciliation_items it WHERE it.reconciliation_id = r.id) AS item_count`

func (r *BankRepository) reconBase(ctx context.Context, companyID vo.CompanyID) *gorm.DB {
	return r.conn(ctx).Table("finance_bank_reconciliations AS r").
		Joins("JOIN finance_cash_accounts a ON a.id = r.cash_account_id").
		Where("r.company_id = ?", uuid.UUID(companyID))
}

// GetReconciliation — 2 query: หัวเอกสาร (JOIN ทะเบียน) + รายการค้าง
func (r *BankRepository) GetReconciliation(ctx context.Context, companyID vo.CompanyID, id vo.ReconciliationID) (dto.Reconciliation, error) {
	var rows []reconRow
	if err := r.reconBase(ctx, companyID).Select(reconColumns).Where("r.id = ?", uuid.UUID(id)).Limit(1).Scan(&rows).Error; err != nil {
		return dto.Reconciliation{}, err
	}
	if len(rows) == 0 {
		return dto.Reconciliation{}, domain.ErrReconcileNotFound
	}
	items, err := r.items(ctx, rows[0].ID)
	if err != nil {
		return dto.Reconciliation{}, err
	}
	out := dto.Reconciliation{ReconSummary: rows[0].summary(), Items: make([]entities.ReconItem, len(items))}
	for i, it := range items {
		out.Items[i] = gp.ReconItemToEntity(it)
	}
	return out, nil
}

func (r *BankRepository) ListReconciliations(ctx context.Context, companyID vo.CompanyID, f dto.ReconFilter) (listing.Result[dto.ReconSummary], error) {
	order, err := database.OrderBy(f.Sort, map[string]string{"period": "(r.year * 100 + r.month)", "closed_at": "r.closed_at"}, "r.id")
	if err != nil {
		return listing.Result[dto.ReconSummary]{}, err
	}
	base := func() *gorm.DB {
		q := r.reconBase(ctx, companyID)
		if f.CashAccountID != nil {
			q = q.Where("r.cash_account_id = ?", uuid.UUID(*f.CashAccountID))
		}
		if f.Year != nil {
			q = q.Where("r.year = ?", *f.Year)
		}
		if len(f.Statuses) > 0 {
			st := make([]string, len(f.Statuses))
			for i, s := range f.Statuses {
				st[i] = string(s)
			}
			q = q.Where("r.status IN ?", st)
		}
		return q
	}
	rows, total, err := database.FetchPage(base, reconColumns, order, f.Page, func(x reconRow) int64 { return x.Total })
	items := make([]dto.ReconSummary, len(rows))
	for i, x := range rows {
		items[i] = x.summary()
	}
	return listing.Result[dto.ReconSummary]{Items: items, Total: total, Page: f.Page}, err
}

// ---------- ยอดยกมาสำหรับกระทบยอด ----------

// Opening — 1 query: หัว + รายการค้าง + การจับคู่ของรายการ (LEFT JOIN — รายการหนึ่งอยู่ได้ในการจับคู่เดียวจึงไม่ซ้ำแถว)
func (r *BankRepository) Opening(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID) (*entities.BankOpening,
	map[vo.OpeningItemID]dto.MatchRef, error) {
	var rows []struct {
		models.BankOpeningModel
		ItemID          *uuid.UUID
		ItemSeq         *int
		ItemDate        *time.Time
		ItemDescription *string
		ItemReference   *string
		ItemAmount      *decimal.Decimal
		MatchID         *uuid.UUID
		MatchDate       *time.Time
	}
	err := r.conn(ctx).Table("finance_bank_openings AS o").
		Select(`o.id, o.company_id, o.cash_account_id, o.date, o.statement_balance, o.created_by, o.created_at, o.updated_by, o.updated_at,
			i.id AS item_id, i.seq AS item_seq, i.date AS item_date, i.description AS item_description, i.reference AS item_reference,
			i.amount AS item_amount, m.id AS match_id, m.date AS match_date`).
		Joins("LEFT JOIN finance_bank_opening_items i ON i.opening_id = o.id").
		Joins("LEFT JOIN finance_bank_match_opening_items mo ON mo.opening_item_id = i.id").
		Joins("LEFT JOIN finance_bank_matches m ON m.id = mo.match_id").
		Where("o.company_id = ? AND o.cash_account_id = ?", uuid.UUID(companyID), uuid.UUID(account)).
		Order("i.seq").Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, nil, err
	}
	items := make([]models.BankOpeningItemModel, 0, len(rows))
	matched := map[vo.OpeningItemID]dto.MatchRef{}
	for _, x := range rows {
		if x.ItemID == nil {
			continue
		}
		items = append(items, models.BankOpeningItemModel{ID: *x.ItemID, OpeningID: x.ID, Seq: *x.ItemSeq, Date: *x.ItemDate,
			Description: *x.ItemDescription, Reference: *x.ItemReference, Amount: *x.ItemAmount})
		if x.MatchID != nil && x.MatchDate != nil {
			matched[vo.OpeningItemID(*x.ItemID)] = dto.MatchRef{ID: x.MatchID.String(), Date: *x.MatchDate}
		}
	}
	return gp.OpeningToEntity(rows[0].BankOpeningModel, items), matched, nil
}

func (r *BankRepository) createOpeningItems(ctx context.Context, o *entities.BankOpening) error {
	if items := gp.OpeningItemsToModel(o); len(items) > 0 {
		return r.conn(ctx).Omit(clause.Associations).CreateInBatches(&items, 500).Error
	}
	return nil
}

func (r *BankRepository) CreateOpening(ctx context.Context, o *entities.BankOpening) error {
	m := gp.OpeningToModel(o)
	if err := r.conn(ctx).Omit(clause.Associations).Create(&m).Error; err != nil {
		return err
	}
	return r.createOpeningItems(ctx, o)
}

func (r *BankRepository) ReplaceOpening(ctx context.Context, o *entities.BankOpening) error {
	db := r.conn(ctx)
	m := gp.OpeningToModel(o)
	res := db.Model(&models.BankOpeningModel{}).Where("company_id = ? AND id = ?", m.CompanyID, m.ID).
		Updates(map[string]any{"date": m.Date, "statement_balance": m.StatementBalance, "updated_by": m.UpdatedBy, "updated_at": m.UpdatedAt})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrOpeningNotFound
	}
	if err := db.Where("opening_id = ?", m.ID).Delete(&models.BankOpeningItemModel{}).Error; err != nil {
		if database.IsForeignKeyViolation(err) {
			return domain.ErrOpeningMatched
		}
		return err
	}
	return r.createOpeningItems(ctx, o)
}

// DeleteOpening: รายการค้างถูกลบตาม (CASCADE) — รายการที่จับคู่แล้วกันไว้ด้วย FK RESTRICT
func (r *BankRepository) DeleteOpening(ctx context.Context, companyID vo.CompanyID, id vo.BankOpeningID) error {
	res := r.conn(ctx).Where("company_id = ? AND id = ?", uuid.UUID(companyID), uuid.UUID(id)).Delete(&models.BankOpeningModel{})
	if res.Error != nil {
		if database.IsForeignKeyViolation(res.Error) {
			return domain.ErrOpeningMatched
		}
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrOpeningNotFound
	}
	return nil
}

// MatchSplits — 1 query (EXISTS ใช้ index วันที่ของการจับคู่ + PK / index ของตารางบรรทัด)
func (r *BankRepository) MatchSplits(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, date time.Time) (bool, error) {
	var found bool
	err := r.conn(ctx).Raw(`SELECT EXISTS (
		SELECT 1 FROM finance_bank_matches m
		WHERE m.company_id = ? AND m.cash_account_id = ? AND m.date > ? AND (
			EXISTS (SELECT 1 FROM finance_bank_match_statement_lines ms JOIN finance_bank_statement_lines s ON s.id = ms.statement_line_id
				WHERE ms.match_id = m.id AND s.date <= ?)
			OR EXISTS (SELECT 1 FROM finance_bank_match_book_lines b WHERE b.match_id = m.id AND b.date <= ?)))`,
		uuid.UUID(companyID), uuid.UUID(account), date, date, date).Scan(&found).Error
	return found, err
}

package entities

import (
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/finance/domain/errors"
	"apexis/backend/internal/modules/finance/domain/services"
	vo "apexis/backend/internal/modules/finance/domain/value_objects"
)

// กระทบยอดธนาคาร
//
//   - บรรทัด statement: จำนวนเงินมีเครื่องหมาย (+ เงินเข้า / − เงินออก) — บรรทัดแรกของบัญชีคือยอดยกมา
//   - ฝั่งบัญชี: บรรทัดรายการบัญชีที่ผ่านแล้วของบัญชีแยกประเภทที่ผูกกับทะเบียนธนาคาร (เดบิต − เครดิต)
//   - การจับคู่: บรรทัด statement กับบรรทัดบัญชี (หลายต่อหลาย) ยอดรวมสองฝั่งต้องเท่ากัน
//     ฝั่งเดียวได้เมื่อหักล้างกันเป็น 0 (เช่นรายการกับรายการกลับ)
//   - ณ สิ้นเดือน: การจับคู่นับว่าเสร็จเมื่อทุกบรรทัดลงวันที่ไม่เกินสิ้นเดือน (วันที่ของการจับคู่ = วันที่ล่าสุดของบรรทัด)
//     บรรทัดที่เหลือคือรายการกระทบยอด: ยอดตามบัญชี − รายการบัญชีค้าง = ยอดตาม statement − รายการ statement ค้าง

// ---------- บรรทัด statement ----------

type StatementLineData struct {
	Date        time.Time
	Description string
	Reference   string
	Amount      vo.Money  // + เงินเข้า / − เงินออก
	Balance     *vo.Money // ยอดคงเหลือตาม statement (ถ้ามีในไฟล์)
}

type StatementLine struct {
	ID            vo.StatementLineID
	CompanyID     vo.CompanyID
	CashAccountID vo.CashAccountID
	ImportID      *vo.StatementImportID
	Data          StatementLineData
	CreatedBy     vo.UserID
	CreatedAt     time.Time
}

func NewStatementLine(companyID vo.CompanyID, account vo.CashAccountID, importID *vo.StatementImportID, d StatementLineData, decimals int,
	by vo.UserID, at time.Time) (*StatementLine, error) {
	n, err := normalizeStatement(d, decimals)
	if err != nil {
		return nil, err
	}
	return &StatementLine{ID: vo.NewID[vo.StatementLineID](), CompanyID: companyID, CashAccountID: account, ImportID: importID, Data: n,
		CreatedBy: by, CreatedAt: at}, nil
}

func (l *StatementLine) Update(d StatementLineData, decimals int) error {
	n, err := normalizeStatement(d, decimals)
	if err != nil {
		return err
	}
	l.Data = n
	return nil
}

func invalidStatement(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{domain.ErrInvalidStatement}, args...)...)
}

func normalizeStatement(d StatementLineData, decimals int) (StatementLineData, error) {
	if !vo.IsDateOnly(d.Date) {
		return d, invalidStatement("date is required")
	}
	if d.Amount.IsZero() {
		return d, invalidStatement("amount must not be 0")
	}
	if !d.Amount.Equal(d.Amount.Round(int32(decimals))) {
		return d, invalidStatement("amount has more than %d decimal places", decimals)
	}
	if d.Balance != nil && !d.Balance.Equal(d.Balance.Round(int32(decimals))) {
		return d, invalidStatement("balance has more than %d decimal places", decimals)
	}
	var err error
	if d.Description, err = vo.OptionalText(d.Description, 500); err != nil {
		return d, err
	}
	if d.Reference, err = vo.OptionalText(d.Reference, 100); err != nil {
		return d, err
	}
	return d, nil
}

// SameStatement: บรรทัดเดียวกับที่นำเข้าไว้แล้ว (ใช้ข้ามบรรทัดซ้ำตอนนำเข้าไฟล์เดิมอีกครั้ง)
func SameStatement(a, b StatementLineData) bool {
	sameBalance := (a.Balance == nil) == (b.Balance == nil) && (a.Balance == nil || a.Balance.Equal(*b.Balance))
	return a.Date.Equal(b.Date) && a.Amount.Equal(b.Amount) && a.Description == b.Description && a.Reference == b.Reference && sameBalance
}

// ---------- การจับคู่ ----------

type MatchStatement struct {
	ID     vo.StatementLineID
	Date   time.Time
	Amount vo.Money
}

type MatchBook struct {
	Key    vo.BookKey
	Date   time.Time
	Amount vo.Money
}

type Match struct {
	ID            vo.BankMatchID
	CompanyID     vo.CompanyID
	CashAccountID vo.CashAccountID
	Statement     []MatchStatement
	Book          []MatchBook
	Date          time.Time // วันที่ล่าสุดของบรรทัดในการจับคู่
	Auto          bool
	EntryID       *vo.EntryID // รายการบัญชีที่สร้างจากบรรทัด statement (ลบการจับคู่ = กลับรายการ)
	CreatedBy     vo.UserID
	CreatedAt     time.Time
}

func invalidMatch(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{domain.ErrInvalidMatch}, args...)...)
}

func NewMatch(companyID vo.CompanyID, account vo.CashAccountID, stmt []MatchStatement, book []MatchBook, auto bool, by vo.UserID, at time.Time) (*Match, error) {
	if len(stmt)+len(book) < 2 {
		return nil, invalidMatch("select at least 2 lines")
	}
	seenS := map[vo.StatementLineID]bool{}
	seenB := map[vo.BookKey]bool{}
	var sumS, sumB decimal.Decimal
	var date time.Time
	for _, s := range stmt {
		if seenS[s.ID] {
			return nil, invalidMatch("statement line %s is repeated", s.ID)
		}
		seenS[s.ID] = true
		sumS = sumS.Add(s.Amount)
		if s.Date.After(date) {
			date = s.Date
		}
	}
	for _, b := range book {
		if seenB[b.Key] {
			return nil, invalidMatch("ledger line is repeated")
		}
		seenB[b.Key] = true
		sumB = sumB.Add(b.Amount)
		if b.Date.After(date) {
			date = b.Date
		}
	}
	if !sumS.Equal(sumB) {
		return nil, domain.ErrMatchUnbalanced
	}
	return &Match{ID: vo.NewID[vo.BankMatchID](), CompanyID: companyID, CashAccountID: account, Statement: stmt, Book: book, Date: date,
		Auto: auto, CreatedBy: by, CreatedAt: at}, nil
}

// ---------- รายการบัญชีจากบรรทัด statement ----------

// EntryLine: บรรทัดฝั่งตรงข้ามบัญชีธนาคาร (ค่าธรรมเนียม / ดอกเบี้ยรับ / ภาษีถูกหัก ณ ที่จ่าย ฯลฯ) — ด้านเดียวต่อบรรทัด
type EntryLine struct {
	AccountID vo.GLAccountID
	Debit     vo.Money
	Credit    vo.Money
}

// maxEntryLines: จำนวนบรรทัดที่กรอกได้ต่อรายการ
const maxEntryLines = 20

func invalidEntry(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{domain.ErrInvalidStatementEntry}, args...)...)
}

// StatementEntry สร้างบรรทัดรายการบัญชีของบรรทัด statement: บัญชีธนาคารเป็นบรรทัดแรก (เงินเข้า = เดบิต, เงินออก = เครดิต)
// ตามด้วยบรรทัดที่กรอก — ผลรวมบรรทัดที่กรอกต้องหักล้างยอดธนาคารพอดี และห้ามใช้บัญชีธนาคารเอง
func StatementEntry(amount vo.Money, bankGL vo.GLAccountID, lines []EntryLine, decimals int) ([]services.JournalLine, error) {
	if len(lines) == 0 {
		return nil, invalidEntry("at least one line is required")
	}
	if len(lines) > maxEntryLines {
		return nil, invalidEntry("at most %d lines", maxEntryLines)
	}
	j := services.NewJournal()
	j.Debit(bankGL, amount)
	var net decimal.Decimal
	for i, l := range lines {
		if l.AccountID == bankGL {
			return nil, invalidEntry("line %d: use another account than the bank account", i+1)
		}
		if l.Debit.IsNegative() || l.Credit.IsNegative() || l.Debit.IsPositive() == l.Credit.IsPositive() {
			return nil, invalidEntry("line %d: enter either a debit or a credit greater than 0", i+1)
		}
		if !l.Debit.Equal(l.Debit.Round(int32(decimals))) || !l.Credit.Equal(l.Credit.Round(int32(decimals))) {
			return nil, invalidEntry("line %d: amount has more than %d decimal places", i+1, decimals)
		}
		j.Debit(l.AccountID, l.Debit)
		j.Credit(l.AccountID, l.Credit)
		net = net.Add(l.Debit).Sub(l.Credit)
	}
	if !net.Add(amount).IsZero() {
		return nil, fmt.Errorf("%w: debit and credit differ by %s", domain.ErrStatementEntryUnbalanced, net.Add(amount).Abs().StringFixed(int32(decimals)))
	}
	return j.Lines(), nil
}

// ---------- กระทบยอดรายเดือน ----------

type ReconSide string

const (
	SideBook      ReconSide = "book"
	SideStatement ReconSide = "statement"
)

// ReconItem คือรายการกระทบยอด (บรรทัดที่ยังไม่จับคู่ ณ สิ้นเดือน)
type ReconItem struct {
	Side        ReconSide
	Book        *vo.BookKey
	StatementID *vo.StatementLineID
	Date        time.Time
	EntryNo     string
	Description string
	Reference   string
	Amount      vo.Money
}

// ReconTotals: เงินฝากระหว่างทาง / รายการจ่ายค้าง = บรรทัดบัญชีค้าง (+ / −);
// เงินเข้า / เงินออกที่ยังไม่บันทึกบัญชี = บรรทัด statement ค้าง (+ / −) — เก็บเป็นยอดบวกทั้งหมด
type ReconTotals struct {
	StatementBalance    vo.Money
	BookBalance         vo.Money
	DepositsInTransit   vo.Money
	PaymentsOutstanding vo.Money
	BankCredits         vo.Money
	BankDebits          vo.Money
}

func Summarize(statementBalance, bookBalance vo.Money, items []ReconItem) ReconTotals {
	t := ReconTotals{StatementBalance: statementBalance, BookBalance: bookBalance}
	for _, it := range items {
		pos := it.Amount.IsPositive()
		switch {
		case it.Side == SideBook && pos:
			t.DepositsInTransit = t.DepositsInTransit.Add(it.Amount)
		case it.Side == SideBook:
			t.PaymentsOutstanding = t.PaymentsOutstanding.Sub(it.Amount)
		case pos:
			t.BankCredits = t.BankCredits.Add(it.Amount)
		default:
			t.BankDebits = t.BankDebits.Sub(it.Amount)
		}
	}
	return t
}

// AdjustedStatement = ยอดตาม statement + เงินฝากระหว่างทาง − รายการจ่ายค้าง
func (t ReconTotals) AdjustedStatement() vo.Money {
	return t.StatementBalance.Add(t.DepositsInTransit).Sub(t.PaymentsOutstanding)
}

// AdjustedBook = ยอดตามบัญชี + เงินเข้าที่ยังไม่บันทึก − เงินออกที่ยังไม่บันทึก
func (t ReconTotals) AdjustedBook() vo.Money {
	return t.BookBalance.Add(t.BankCredits).Sub(t.BankDebits)
}

func (t ReconTotals) Difference() vo.Money { return t.AdjustedStatement().Sub(t.AdjustedBook()) }

type Reconciliation struct {
	ID            vo.ReconciliationID
	CompanyID     vo.CompanyID
	CashAccountID vo.CashAccountID
	Period        vo.Period
	Totals        ReconTotals
	Items         []ReconItem
	Status        vo.ReconStatus
	ClosedBy      vo.UserID
	ClosedAt      time.Time
	ReopenedBy    *vo.UserID
	ReopenedAt    *time.Time
}

// CloseReconciliation ปิดกระทบยอดของเดือน — ต้องเป็นเดือนถัดจากเดือนล่าสุดที่ปิด (ครั้งแรกเลือกเดือนใดก็ได้),
// ยอดตาม statement ที่กรอกต้องเท่ากับผลรวมบรรทัด statement ถึงสิ้นเดือน และสองฝั่งต้องปรับแล้วเท่ากัน
func CloseReconciliation(companyID vo.CompanyID, account vo.CashAccountID, p vo.Period, latest *Reconciliation, statementBalance vo.Money,
	totals ReconTotals, items []ReconItem, by vo.UserID, at time.Time) (*Reconciliation, error) {
	if latest != nil {
		if !latest.Period.Before(p) {
			return nil, domain.ErrMonthReconciled
		}
		if next := latest.Period.Next(); next != p {
			return nil, fmt.Errorf("%w: next month is %04d-%02d", domain.ErrMonthNotNext, next.Year, next.Month)
		}
	}
	if !statementBalance.Equal(totals.StatementBalance) {
		return nil, fmt.Errorf("%w: statement lines total %s", domain.ErrStatementBalance, totals.StatementBalance.StringFixed(2))
	}
	if !totals.Difference().IsZero() {
		return nil, domain.ErrReconcileUnbalanced
	}
	return &Reconciliation{ID: vo.NewID[vo.ReconciliationID](), CompanyID: companyID, CashAccountID: account, Period: p, Totals: totals,
		Items: items, Status: vo.ReconClosed, ClosedBy: by, ClosedAt: at}, nil
}

// Reopen เปิดกระทบยอดใหม่ — เฉพาะเดือนล่าสุดที่ปิด (latest = เอกสารนี้คือเดือนล่าสุด)
func (r *Reconciliation) Reopen(latest bool, by vo.UserID, at time.Time) error {
	if r.Status != vo.ReconClosed {
		return domain.ErrReconcileNotLatest
	}
	if !latest {
		return domain.ErrReconcileNotLatest
	}
	r.Status, r.ReopenedBy, r.ReopenedAt = vo.ReconReopened, &by, &at
	return nil
}

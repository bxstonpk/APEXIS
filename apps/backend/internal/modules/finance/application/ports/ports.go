// Package ports คือ interface ที่ application ของ finance ต้องการจากภายนอก
// (ทุกตัวเข้าร่วม transaction ใน ctx — รับ / จ่ายเงินทั้งก้อนอยู่ใน transaction เดียว)
package ports

import (
	"context"
	"time"

	"github.com/google/uuid"

	"apexis/backend/internal/modules/finance/domain/services"
	vo "apexis/backend/internal/modules/finance/domain/value_objects"
	"apexis/backend/internal/platform/numbering"
)

type TransactionManager interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error
}

// Authorizer คืน domain.ErrForbidden เมื่อไม่มีสิทธิ์
type Authorizer interface {
	Authorize(ctx context.Context, userID vo.UserID, companyID vo.CompanyID, perm vo.Permission) error
}

type CompanySettings struct {
	Active         bool
	AmountDecimals int
}

type Period struct {
	ID         vo.FiscalPeriodID
	FiscalYear int
	Open       bool
}

// Organization: PeriodAt คืน domain.ErrNoFiscalPeriod ถ้าไม่มีงวด
type Organization interface {
	CompanySettings(ctx context.Context, companyID vo.CompanyID) (CompanySettings, error)
	PeriodAt(ctx context.Context, companyID vo.CompanyID, date time.Time) (Period, error)
	DocumentFormat(ctx context.Context, companyID vo.CompanyID, docType vo.DocType) (numbering.Format, error)
}

type LedgerEntry struct {
	CompanyID   vo.CompanyID
	UserID      vo.UserID
	JournalID   vo.JournalID
	Date        time.Time
	Description string
	Reference   string
	Lines       []services.JournalLine
}

// Ledger: error กฎบัญชีถูกห่อเป็น integration.ErrRejected
type Ledger interface {
	InvalidAccounts(ctx context.Context, companyID vo.CompanyID, ids []vo.GLAccountID) ([]vo.GLAccountID, error)
	JournalUsable(ctx context.Context, companyID vo.CompanyID, id vo.JournalID) (bool, error)
	// AccountsByCode / JournalsByCode: id ตามรหัสในผังบัญชีมาตรฐาน (ตั้งค่าเริ่มต้นตอนสร้างบริษัท) — รหัสที่ไม่พบ / ลงรายการไม่ได้ไม่อยู่ในผล
	AccountsByCode(ctx context.Context, companyID vo.CompanyID, codes []string) (map[string]vo.GLAccountID, error)
	JournalsByCode(ctx context.Context, companyID vo.CompanyID, codes []string) (map[string]vo.JournalID, error)
	Post(ctx context.Context, e LedgerEntry) (vo.EntryID, string, error)
	Reverse(ctx context.Context, companyID vo.CompanyID, userID vo.UserID, id vo.EntryID, date time.Time, description string) error
	// Balances: ยอด (เดบิต - เครดิต) สะสมถึง asOf ของบัญชีแยกประเภท — เรียกครั้งเดียวทุกบัญชี
	Balances(ctx context.Context, companyID vo.CompanyID, ids []vo.GLAccountID, asOf time.Time) (map[vo.GLAccountID]vo.Money, error)
	// BankLines: บรรทัดรายการที่ผ่านแล้วของบัญชีธนาคาร (กระทบยอด) เรียงวันที่ — query เดียว
	BankLines(ctx context.Context, companyID vo.CompanyID, q BankLineQuery) ([]LedgerLine, error)
}

// BankLineQuery: บรรทัดที่วันที่ <= To และ (วันที่ >= From หรือผ่านหลัง PostedAfter หรืออยู่ใน Keys); From nil = ทุกวันที่
// KeysOnly = เฉพาะ Keys
type BankLineQuery struct {
	GLAccountID vo.GLAccountID
	From        *time.Time
	To          time.Time
	PostedAfter *time.Time
	Keys        []vo.BookKey
	KeysOnly    bool
}

// LedgerLine: Amount = เดบิต − เครดิต; ReversalOf = รายการนี้กลับรายการใด
type LedgerLine struct {
	Key         vo.BookKey
	EntryNo     string
	Date        time.Time
	Reference   string
	Description string
	Amount      vo.Money
	ReversalOf  *vo.EntryID
}

// ---------- ลูกหนี้ / เจ้าหนี้ (sales / purchasing) ----------

// SettlementDoc คือเอกสารของ finance ที่ตัดยอดใบแจ้งหนี้
// SettlementDoc: Excess = รับ / จ่ายเกินยอด (module ปลายทางเก็บเป็นเครดิตของคู่ค้า)
type SettlementDoc struct {
	ID     uuid.UUID
	No     string
	Date   time.Time
	Excess vo.Money
}

// Settlement: Credit = InvoiceID คือ id เครดิตของคู่ค้าที่ใช้ (หักกลบ / คืนเงิน)
type Settlement struct {
	InvoiceID vo.InvoiceID
	Credit    bool
	Amount    vo.Money
}

// Counterparty คือลูกค้า / ผู้ขาย ณ วันเอกสาร
type Counterparty struct {
	ID       uuid.UUID
	Code     string
	Name     string
	TaxID    string
	BranchNo string
	Address  string
	TaxType  vo.TaxType // ผู้ขายเท่านั้น
}

// SettledInvoice: Kind / VatBase / Vat — เอกสารขาย (ขายบริการ: ภาษีขายที่ถึงกำหนดจากการรับเงินครั้งนี้)
type SettledInvoice struct {
	ID         vo.InvoiceID
	DocumentNo string
	PartnerRef string
	Kind       string
	Net        vo.Money
	Gross      vo.Money
	VatBase    vo.Money
	Vat        vo.Money
}

// SettlementResult: คู่ค้า + บัญชีคุม (ลูกหนี้ / เจ้าหนี้) + ใบแจ้งหนี้ตามลำดับที่ส่ง
type SettlementResult struct {
	Party            Counterparty
	ControlAccountID vo.GLAccountID
	Invoices         []SettledInvoice
	// ExtraJournal: บรรทัดที่ต้องลงเพิ่มในรายการเดียวกัน (ขาย: Dr ภาษีขายยังไม่ถึงกำหนด / Cr ภาษีขาย)
	ExtraJournal []services.JournalLine
}

type OpenInvoice struct {
	ID          vo.InvoiceID
	DocumentNo  string
	PartnerRef  string
	Date        time.Time
	DueDate     time.Time
	Net         vo.Money
	Gross       vo.Money
	Outstanding vo.Money
	Kind        string   // ขาย: invoice | service_invoice | deposit
	VatUndue    vo.Money // ขายบริการ: ภาษีขายยังไม่ถึงกำหนด
	TaxInvoice  bool     // ขายบริการที่ออกใบกำกับภาษีแล้ว
	WhtRate     vo.Money // ค่าแรงผู้รับเหมา: อัตราภาษีหัก ณ ที่จ่ายที่แนะนำ (%)
}

// Settlements: ตัดยอด / คืนยอดใบแจ้งหนี้ของ sales (ลูกหนี้) หรือ purchasing (เจ้าหนี้)
// error กฎของ module ปลายทางถูกห่อเป็น integration.ErrRejected
type Settlements interface {
	Settle(ctx context.Context, companyID vo.CompanyID, partyID uuid.UUID, doc SettlementDoc, lines []Settlement) (SettlementResult, error)
	Unsettle(ctx context.Context, companyID vo.CompanyID, documentID uuid.UUID) error
	// Open: billingNoteID = เฉพาะใบในใบวางบิล (ขายเท่านั้น; จัดซื้อไม่ใช้)
	Open(ctx context.Context, companyID vo.CompanyID, partyID uuid.UUID, billingNoteID *uuid.UUID) ([]OpenInvoice, error)
}

// ---------- เงินสดย่อย (pettycash) ----------

// PettyCashDebit คือบรรทัดเดบิตของการจ่ายคำขอเงินสดย่อย (เครดิต = ช่องทางจ่ายของการเงิน)
type PettyCashDebit struct {
	AccountID   vo.GLAccountID
	Description string
	Amount      vo.Money
}

type PettyCashPayment struct {
	DocumentNo string
	FundCode   string
	FundName   string
	Amount     vo.Money
	Debits     []PettyCashDebit
}

type PettyCashRequest struct {
	ID         uuid.UUID
	DocumentNo string
	FundCode   string
	FundName   string
	Kind       string
	Date       time.Time
	Amount     vo.Money
}

// PettyCash: คำขอตั้งวงเงิน / เพิ่มวงเงิน / เบิกชดเชยของเงินสดย่อยที่การเงินจ่าย (อยู่ใน transaction ของใบจ่าย)
// error กฎของเงินสดย่อยถูกห่อเป็น integration.ErrRejected
type PettyCash interface {
	Open(ctx context.Context, companyID vo.CompanyID) ([]PettyCashRequest, error)
	Pay(ctx context.Context, companyID vo.CompanyID, requestID uuid.UUID, doc SettlementDoc) (PettyCashPayment, error)
	Unpay(ctx context.Context, companyID vo.CompanyID, documentID uuid.UUID) error
}

// ---------- ภาษีมูลค่าเพิ่ม (ภ.พ.30) ----------

// VatTotals: ยอดรวมเอกสารภาษีของช่วงวันที่ (ใบกำกับหักใบลดหนี้แล้ว)
type VatTotals struct {
	Base      vo.Money
	Tax       vo.Money
	Documents int
}

// Vat: ยอดภาษีขาย (sales) / ภาษีซื้อ (purchasing) ของช่วงวันที่ — ใช้ทำสรุป ภ.พ.30
type Vat interface {
	OutputVat(ctx context.Context, companyID vo.CompanyID, start, end time.Time) (VatTotals, error)
	InputVat(ctx context.Context, companyID vo.CompanyID, start, end time.Time) (VatTotals, error)
	// OutputRows / InputRows: แถวรายงานภาษีขาย / ภาษีซื้อ (ภาษีซื้อ = จัดซื้อ + เงินสดย่อย) เรียงวันที่ / เลขที่
	OutputRows(ctx context.Context, companyID vo.CompanyID, start, end time.Time) ([]VatRow, error)
	InputRows(ctx context.Context, companyID vo.CompanyID, start, end time.Time) ([]VatRow, error)
}

// VatRow: แถวรายงานภาษีตามแบบกรมสรรพากร (ใบลดหนี้ = ยอดติดลบ)
type VatRow struct {
	Date       time.Time
	DocumentNo string
	PartyName  string
	TaxID      string
	BranchNo   string
	Base       vo.Money
	Tax        vo.Money
}

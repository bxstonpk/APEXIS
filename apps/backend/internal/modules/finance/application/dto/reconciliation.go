package dto

import (
	"time"

	"apexis/backend/internal/modules/finance/domain/entities"
	vo "apexis/backend/internal/modules/finance/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// ---------- กระทบยอดธนาคาร ----------

// ImportFormat: การอ่านไฟล์ CSV ของทะเบียนธนาคาร (หน้าเว็บอ่านไฟล์เอง — backend เก็บค่าไว้ใช้ครั้งถัดไป)
// คอลัมน์นับจาก 0, -1 = ไม่มี; AmountMode split = ถอน / ฝากแยกคอลัมน์, signed = คอลัมน์เดียวมีเครื่องหมาย
type ImportFormat struct {
	Encoding          string
	Delimiter         string
	SkipRows          int
	DateColumn        int
	DateFormat        string
	DescriptionColumn int
	ReferenceColumn   int
	AmountMode        string
	WithdrawalColumn  int
	DepositColumn     int
	AmountColumn      int
	BalanceColumn     int
}

type StatementImport struct {
	ID          string
	FileName    string
	Lines       int
	Skipped     int
	FirstDate   *time.Time
	LastDate    *time.Time
	CreatedAt   time.Time
	CreatedByID vo.UserID
}

type ImportResult struct {
	Import   StatementImport
	Imported int
	Skipped  int
}

// MatchRef: บรรทัดนี้อยู่ในการจับคู่ใด (วันที่ของการจับคู่หลังสิ้นเดือน = จับคู่ในเดือนถัดไป)
type MatchRef struct {
	ID   string
	Date time.Time
}

type StatementRow struct {
	ID          vo.StatementLineID
	Date        time.Time
	Description string
	Reference   string
	Amount      vo.Money
	Balance     *vo.Money
	Imported    bool
	Match       *MatchRef
}

// BookRow: บรรทัดฝั่งบัญชี — Key.IsOpening() = รายการค้างของยอดยกมา (ไม่มี EntryNo / ReversalOf)
type BookRow struct {
	Key         vo.BookKey
	EntryNo     string
	Date        time.Time
	Reference   string
	Description string
	Amount      vo.Money
	ReversalOf  *vo.EntryID
	Match       *MatchRef
}

type MatchView struct {
	ID        string
	Date      time.Time
	Auto      bool
	Entry     bool // รายการบัญชีสร้างจากบรรทัด statement — ลบการจับคู่ = กลับรายการ
	Statement []StatementRow
	Book      []BookRow
	CreatedAt time.Time
}

type AccountRef struct {
	ID        string
	Code      string
	Name      string
	BankName  string
	AccountNo string
}

// ReconSummary คือเอกสารกระทบยอดที่ปิดแล้ว (หรือเปิดใหม่)
type ReconSummary struct {
	ID         string
	Account    AccountRef
	Period     vo.Period
	EndDate    time.Time
	Totals     entities.ReconTotals
	Status     vo.ReconStatus
	ItemCount  int
	ClosedBy   vo.UserID
	ClosedAt   time.Time
	ReopenedAt *time.Time
}

type Reconciliation struct {
	ReconSummary
	Items []entities.ReconItem
}

// OpeningRef: ยอดยกมาสำหรับกระทบยอดของทะเบียน (แสดงในหน้ากระทบยอด)
type OpeningRef struct {
	ID               string
	Date             time.Time
	StatementBalance vo.Money
}

// Workspace คือหน้ากระทบยอดของเดือนที่ยังไม่ปิด
// Statement / Book = บรรทัดที่ยังไม่จับคู่ ณ สิ้นเดือน (Match != nil = จับคู่ในเดือนหลัง — นับเป็นรายการค้างของเดือนนี้)
// มียอดยกมา: ยอดตาม statement = ยอดยกมา + บรรทัดหลังวันที่ยกมา; Book รวมรายการค้างของยอดยกมาที่ยังไม่จับคู่
type Workspace struct {
	Account             AccountRef
	Period              vo.Period
	Latest              *ReconSummary
	Opening             *OpeningRef
	LastImportedBalance *vo.Money
	Totals              entities.ReconTotals
	Statement           []StatementRow
	Book                []BookRow
	Matches             []MatchView
}

// ---------- input ----------

type StatementInput struct {
	Actor
	CashAccountID vo.CashAccountID
	Data          entities.StatementLineData
}

type StatementUpdate struct {
	Actor
	ID   vo.StatementLineID
	Data entities.StatementLineData
}

type ImportInput struct {
	Actor
	CashAccountID vo.CashAccountID
	FileName      string
	Format        *ImportFormat
	Lines         []entities.StatementLineData
}

// MatchInput: Book = บรรทัดบัญชี และ / หรือรายการค้างของยอดยกมา (vo.OpeningKey)
type MatchInput struct {
	Actor
	CashAccountID vo.CashAccountID
	StatementIDs  []vo.StatementLineID
	Book          []vo.BookKey
}

// ---------- ยอดยกมาสำหรับกระทบยอด ----------

type OpeningInput struct {
	Actor
	CashAccountID vo.CashAccountID
	Data          entities.OpeningData
}

// OpeningItemRow: รายการค้างของยอดยกมา + การจับคู่ (ถ้ามี)
type OpeningItemRow struct {
	ID          vo.OpeningItemID
	Date        time.Time
	Description string
	Reference   string
	Amount      vo.Money
	Match       *MatchRef
}

// BankOpening: BookBalance = ยอดบัญชีแยกประเภท ณ วันที่ยกมา (คำนวณ ณ เวลาที่อ่าน — รายการลงย้อนหลังทำให้ต่าง)
// Difference = BookBalance − (StatementBalance + ItemsTotal); Editable = ยังไม่มีเดือนที่ปิดหลังวันที่ยกมาและรายการค้างยังไม่ถูกจับคู่
type BankOpening struct {
	ID               string
	Account          AccountRef
	Date             time.Time
	StatementBalance vo.Money
	Items            []OpeningItemRow
	ItemsTotal       vo.Money
	BookBalance      vo.Money
	Difference       vo.Money
	Editable         bool
	CreatedBy        vo.UserID
	CreatedAt        time.Time
	UpdatedBy        vo.UserID
	UpdatedAt        time.Time
}

// BookBalance: ยอดบัญชีแยกประเภทของทะเบียน ณ วันที่ (ช่วยกรอกยอดยกมา)
type BookBalance struct {
	Date    time.Time
	Balance vo.Money
}

// StatementEntryInput: สร้างรายการบัญชีจากบรรทัด statement (วันที่ = วันที่ของบรรทัด) แล้วจับคู่ทันที
type StatementEntryInput struct {
	Actor
	LineID      vo.StatementLineID
	Description string
	Lines       []entities.EntryLine
}

type StatementEntryResult struct {
	MatchID vo.BankMatchID
	EntryID vo.EntryID
	EntryNo string
}

type PeriodInput struct {
	Actor
	CashAccountID vo.CashAccountID
	Period        vo.Period
}

type CloseInput struct {
	PeriodInput
	StatementBalance vo.Money
}

var (
	ReconSortKeys    = []string{"period", "closed_at"}
	DefaultReconSort = []listing.Sort{{Key: "period", Desc: true}}
)

// ReconFilter: GET /bank-reconciliations?cash_account_id=&year=&status=&sort=&page=&page_size=
type ReconFilter struct {
	CashAccountID *vo.CashAccountID
	Year          *int
	Statuses      []vo.ReconStatus
	Sort          []listing.Sort
	Page          listing.Page
}

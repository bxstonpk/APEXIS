// Package dto คือ input / output ของ use case ของ hr (read model ไม่ใช่ gorm model)
package dto

import (
	"time"

	"apexis/backend/internal/modules/hr/domain/entities"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

type Actor struct {
	UserID    vo.UserID
	CompanyID vo.CompanyID
}

// Ref คือรหัส / ชื่อของข้อมูลอ้างอิง (ผู้รับเหมา / โครงการ / บัญชี / ผู้ใช้ / เอกสาร) — Code ว่างได้
type Ref struct {
	ID   string
	Code string
	Name string
}

// ---------- ค่าตั้ง ----------

type Settings struct {
	Journal        *Ref
	LaborAccount   *Ref
	PayableAccount *Ref
}

type SettingsInput struct {
	Actor
	Settings entities.Settings
}

// ---------- ผู้รับเหมา ----------

type Contractor struct {
	ID        string
	Code      string
	Name      string
	TaxType   vo.TaxType
	TaxID     string
	BranchNo  string
	Address   string
	Phone     string
	Bank      entities.BankAccount
	WhtRate   vo.Money
	Note      string
	Status    vo.Status
	CreatedAt time.Time
	UpdatedAt time.Time
}

var (
	ContractorSortKeys     = []string{"code", "name", "updated_at"}
	DefaultContractorSort  = []listing.Sort{{Key: "code"}}
	JobSortKeys            = []string{"date", "amount", "created_at"}
	DefaultJobSort         = []listing.Sort{{Key: "date", Desc: true}}
	AdjustmentTypeSortKeys = []string{"code", "name"}
	DefaultAdjustmentSort  = []listing.Sort{{Key: "code"}}
	PayRunSortKeys         = []string{"period", "document_no", "created_at"}
	DefaultPayRunSort      = []listing.Sort{{Key: "period", Desc: true}}
)

type ContractorFilter struct {
	Search  string
	Status  []vo.Status
	TaxType []vo.TaxType
	Sort    []listing.Sort
	Page    listing.Page
}

type ContractorInput struct {
	Actor
	Data entities.ContractorData
}

type Rate struct {
	ID            string
	Project       *Ref // nil = อัตราทั่วไป
	EffectiveFrom time.Time
	DailyRate     vo.Money
	OtHourlyRate  vo.Money
	Note          string
}

type RateInput struct {
	Actor
	ContractorID vo.ContractorID
	Data         entities.RateData
}

// ---------- ลงงาน ----------

// TimesheetEntry คือการลงงาน 1 วันของผู้รับเหมา 1 คน
type TimesheetEntry struct {
	Contractor Ref
	Project    Ref
	Date       time.Time
	Days       vo.Money
	OtHours    vo.Money
	Note       string
}

// LockedPeriod คือรอบที่อนุมัติใบสรุปค่าแรงแล้ว (แก้ลงงาน / งานเหมาในรอบนี้ไม่ได้)
type LockedPeriod struct {
	Start      time.Time
	End        time.Time
	DocumentNo string
}

// Timesheet: Entries = ลงงานของโครงการในช่วง, Elsewhere = วันที่ผู้รับเหมา (ที่ระบุ / ที่มีในช่วง) ลงโครงการอื่นไว้แล้ว
type Timesheet struct {
	Project   Ref
	From, To  time.Time
	Entries   []TimesheetEntry
	Elsewhere []TimesheetEntry
	Locked    []LockedPeriod
}

type TimesheetQuery struct {
	ProjectSiteID vo.ProjectSiteID
	From, To      time.Time
	ContractorIDs []vo.ContractorID // ผู้รับเหมาที่จะแสดงวันที่ลงโครงการอื่นเพิ่ม (นอกจากคนที่มีในโครงการนี้)
}

type TimesheetInput struct {
	Actor
	ProjectSiteID vo.ProjectSiteID
	From, To      time.Time
	Entries       []entities.WorkLog
}

// ---------- งานเหมา ----------

type Job struct {
	ID          string
	Contractor  Ref
	Project     Ref
	Date        time.Time
	Description string
	Quantity    vo.Money
	Unit        string
	UnitPrice   vo.Money
	Amount      vo.Money
	Locked      bool // รอบของวันที่อนุมัติแล้ว
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type JobFilter struct {
	Search        string
	ContractorID  *vo.ContractorID
	ProjectSiteID *vo.ProjectSiteID
	From, To      *time.Time
	Sort          []listing.Sort
	Page          listing.Page
}

type JobInput struct {
	Actor
	Data entities.JobData
}

// ---------- ประเภทเงินบวก / หัก ----------

type AdjustmentType struct {
	ID      string
	Code    string
	Name    string
	Kind    vo.AdjustmentKind
	Account Ref
	Status  vo.Status
}

type AdjustmentTypeFilter struct {
	Search string
	Kind   []vo.AdjustmentKind
	Status []vo.Status
	Sort   []listing.Sort
	Page   listing.Page
}

type AdjustmentTypeInput struct {
	Actor
	Data entities.AdjustmentTypeData
}

// ---------- ใบสรุปค่าแรง ----------

type SlipProject struct {
	Project Ref
	Days    vo.Money
	OtHours vo.Money
	Labor   vo.Money
	Ot      vo.Money
	LumpSum vo.Money
	Total   vo.Money
}

type MissingRate struct {
	Project Ref
	Date    time.Time
}

type SlipAdjustment struct {
	Type   Ref
	Kind   vo.AdjustmentKind
	Amount vo.Money
	Note   string
}

// Slip คือค่าแรงรายคน (ร่าง = คำนวณสด ID ว่าง; อนุมัติแล้ว = ยอดที่แช่ไว้)
type Slip struct {
	ID          string
	Contractor  Ref
	TaxType     vo.TaxType
	TaxID       string
	BranchNo    string
	Address     string
	Days        vo.Money
	OtHours     vo.Money
	Labor       vo.Money
	Ot          vo.Money
	LumpSum     vo.Money
	Additions   vo.Money
	Deductions  vo.Money
	Net         vo.Money
	WhtRate     vo.Money
	WhtEstimate vo.Money
	Paid        vo.Money
	Outstanding vo.Money
	Projects    []SlipProject
	Adjustments []SlipAdjustment
	Missing     []MissingRate
}

type PayRun struct {
	ID          string
	DocumentNo  string
	PeriodStart time.Time
	PeriodEnd   time.Time
	Description string
	Status      vo.PayRunStatus
	Totals      entities.Totals
	Paid        vo.Money
	Slips       []Slip
	Adjustments []entities.Adjustment // ร่าง: เงินบวก / หักที่กรอก (use case คำนวณใบรายคนจากนี้)
	Journal     *Ref
	Entry       *Ref // รายการบัญชีตั้งค้างจ่าย (Code = เลขที่)
	CreatedBy   Ref
	CreatedAt   time.Time
	ApprovedBy  *Ref
	ApprovedAt  *time.Time
	CancelledBy *Ref
	CancelledAt *time.Time
}

type PayRunSummary struct {
	ID          string
	DocumentNo  string
	PeriodStart time.Time
	PeriodEnd   time.Time
	Description string
	Status      vo.PayRunStatus
	Contractors int
	Net         *vo.Money // ร่าง = nil (ยังไม่แช่ยอด)
	Paid        vo.Money
	CreatedAt   time.Time
}

type PayRunFilter struct {
	Search string
	Status []vo.PayRunStatus
	From   *time.Time // วันเริ่มรอบ ตั้งแต่
	To     *time.Time
	Sort   []listing.Sort
	Page   listing.Page
}

type PayRunInput struct {
	Actor
	PeriodStart time.Time
	Description string
}

type PayRunUpdate struct {
	Actor
	ID          vo.PayRunID
	Description string
	Adjustments []entities.Adjustment
}

type ByPayRun struct {
	Actor
	ID vo.PayRunID
}

// ---------- การเงิน (ตัดยอดใบรายคน) ----------

type SettlementLine struct {
	SlipID vo.PaySlipID
	Amount vo.Money
}

type SettlementDoc struct {
	ID   [16]byte
	No   string
	Date time.Time
}

type SettledSlip struct {
	ID         vo.PaySlipID
	DocumentNo string
	Net        vo.Money
}

type SettlementResult struct {
	ContractorID     vo.ContractorID
	Payee            entities.Payee
	PayableAccountID vo.AccountID
	Slips            []SettledSlip
}

// OpenSlip คือใบรายคนที่ยังค้างจ่าย (การเงินเลือกในหน้าจ่ายเงิน)
type OpenSlip struct {
	ID          vo.PaySlipID
	DocumentNo  string
	PeriodStart time.Time
	PeriodEnd   time.Time
	Net         vo.Money
	Outstanding vo.Money
	WhtRate     vo.Money
}

// ---------- รายงาน ----------

type ReportFilter struct {
	From          time.Time
	To            time.Time
	ProjectSiteID *vo.ProjectSiteID
	ContractorID  *vo.ContractorID
}

type AttendanceRow struct {
	Contractor Ref
	Project    Ref
	WorkDays   int // จำนวนวันที่ลง
	Days       vo.Money
	OtHours    vo.Money
}

type AttendanceReport struct {
	Rows    []AttendanceRow
	Days    vo.Money
	OtHours vo.Money
}

type ProjectLaborRow struct {
	Project    Ref
	Contractor Ref
	Days       vo.Money
	OtHours    vo.Money
	Labor      vo.Money
	Ot         vo.Money
	LumpSum    vo.Money
	Total      vo.Money
}

type ProjectLaborReport struct {
	Rows   []ProjectLaborRow
	Totals ProjectLaborRow
}

type ContractorSummaryRow struct {
	Contractor  Ref
	TaxType     vo.TaxType
	TaxID       string
	Slips       int
	Days        vo.Money
	OtHours     vo.Money
	Gross       vo.Money
	Additions   vo.Money
	Deductions  vo.Money
	Net         vo.Money
	WhtEstimate vo.Money
	Paid        vo.Money
	Outstanding vo.Money
}

type ContractorSummaryReport struct {
	Rows   []ContractorSummaryRow
	Totals ContractorSummaryRow
}

type OutstandingRow struct {
	PayRun      Ref // Code = เลขที่
	SlipID      string
	PeriodStart time.Time
	PeriodEnd   time.Time
	Contractor  Ref
	Net         vo.Money
	Paid        vo.Money
	Outstanding vo.Money
}

type OutstandingReport struct {
	Rows        []OutstandingRow
	Net         vo.Money
	Paid        vo.Money
	Outstanding vo.Money
}

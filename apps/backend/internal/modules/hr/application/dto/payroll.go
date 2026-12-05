package dto

import (
	"time"

	"apexis/backend/internal/modules/hr/domain/entities"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// ---------- ค่าตั้งเงินเดือน ----------

type PayrollSettings struct {
	SalaryAccount, OtAccount, SSOExpenseAccount, SSOPayableAccount, TaxPayableAccount *Ref
	PFExpenseAccount, PFPayableAccount, LoanAccount, SalaryPayableAccount             *Ref
	SSORate, SSOFloor, SSOCeiling                                                     vo.Money
	SSOAccountNo, SSOBranchNo, WorkStart                                              string
	LateDeduction                                                                     bool
}

type PayrollSettingsInput struct {
	Actor
	Settings entities.PayrollSettings
}

// ---------- พนักงาน ----------

type Employee struct {
	ID          string
	Code        string
	Title       string
	FirstName   string
	LastName    string
	NationalID  string
	Address     string
	Phone       string
	Department  *Ref
	Position    string
	StartDate   time.Time
	EndDate     *time.Time
	Schedule    vo.PaySchedule
	SSOEnrolled bool
	PFRate      vo.Money
	PFEmployer  vo.Money
	Bank        entities.BankAccount
	Status      vo.Status
	Salary      *vo.Money // เงินเดือนปัจจุบัน (ณ วันนี้)
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

var (
	EmployeeSortKeys    = []string{"code", "name", "start_date"}
	DefaultEmployeeSort = []listing.Sort{{Key: "code"}}
)

type EmployeeFilter struct {
	Search       string
	Status       []vo.Status
	Schedule     []vo.PaySchedule
	DepartmentID *vo.DepartmentID
	Sort         []listing.Sort
	Page         listing.Page
}

type EmployeeInput struct {
	Actor
	Data entities.EmployeeData
}

type Salary struct {
	ID            string
	EffectiveFrom time.Time
	Amount        vo.Money
	Note          string
}

type SalaryInput struct {
	Actor
	EmployeeID    vo.EmployeeID
	EffectiveFrom time.Time
	Amount        vo.Money
	Note          string
}

type AllowanceInput struct {
	Actor
	EmployeeID vo.EmployeeID
	Allowance  entities.TaxAllowance
}

// ---------- ลา / ลงเวลา ----------

type LeaveType struct {
	ID     string
	Code   string
	Name   string
	Paid   bool
	Quota  vo.Money
	Status vo.Status
}

type LeaveTypeInput struct {
	Actor
	Data entities.LeaveTypeState
}

type Leave struct {
	ID        string
	Employee  Ref
	Type      Ref
	Paid      bool
	From, To  time.Time
	Days      vo.Money
	Note      string
	Status    vo.AdvanceStatus // active / cancelled
	Locked    bool
	CreatedAt time.Time
}

var (
	LeaveSortKeys    = []string{"from", "created_at"}
	DefaultLeaveSort = []listing.Sort{{Key: "from", Desc: true}}
)

type LeaveFilter struct {
	Search     string
	EmployeeID *vo.EmployeeID
	TypeID     *vo.LeaveTypeID
	From, To   *time.Time
	Status     []vo.AdvanceStatus
	Sort       []listing.Sort
	Page       listing.Page
}

type LeaveInput struct {
	Actor
	Data entities.LeaveState
}

// LeaveBalance: สิทธิ์ / ใช้แล้ว / คงเหลือของปี รายพนักงาน × ประเภท
type LeaveBalance struct {
	Employee Ref
	Type     Ref
	Paid     bool
	Quota    vo.Money
	Used     vo.Money
	Remain   vo.Money
}

type TimeEntry struct {
	CheckIn      string
	CheckOut     string
	LateMinutes  int
	OtHours      vo.Money
	OtMultiplier vo.Money
	Note         string
}

type TimeRow struct {
	Employee Ref
	Status   vo.Status
	Entry    *TimeEntry
	Leave    *Ref // ประเภทลาของวันนั้น (ถ้ามี)
}

type TimeSheet struct {
	Date      time.Time
	WorkStart string
	Locked    bool
	Rows      []TimeRow
}

type TimeSheetInput struct {
	Actor
	Date    time.Time
	Entries []entities.TimeRecord
}

// ---------- ประเภทเงินได้ / เงินหัก ----------

type IncomeType struct {
	ID        string
	Code      string
	Name      string
	Kind      vo.IncomeKind
	Taxable   bool
	SSO       bool
	Irregular bool
	Account   Ref
	Status    vo.Status
}

type IncomeTypeInput struct {
	Actor
	Data entities.IncomeTypeState
}

// ---------- เงินกู้ ----------

type Loan struct {
	ID          string
	DocumentNo  string
	Employee    Ref
	Date        time.Time
	Amount      vo.Money
	Installment vo.Money
	Deducted    vo.Money
	Outstanding vo.Money
	Voucher     Ref
	Note        string
	Status      vo.AdvanceStatus
	Deductions  []AdvanceDeduction // PayRun.Code = เลขที่งวดเงินเดือน
	CreatedAt   time.Time
}

var (
	LoanSortKeys    = []string{"date", "document_no", "amount"}
	DefaultLoanSort = []listing.Sort{{Key: "date", Desc: true}}
)

type LoanFilter struct {
	Search      string
	EmployeeID  *vo.EmployeeID
	Status      []vo.AdvanceStatus
	Outstanding bool
	Sort        []listing.Sort
	Page        listing.Page
}

type LoanInput struct {
	Actor
	Data entities.LoanState
}

// ---------- งวดเงินเดือน ----------

type PayrollLineView struct {
	Type   Ref
	Kind   vo.IncomeKind
	Amount vo.Money
	Note   string
}

// PayrollSlip: ร่าง = คำนวณสด (ID ว่าง); อนุมัติแล้ว = ยอดที่แช่ไว้
type PayrollSlip struct {
	ID                                                                 string
	Employee                                                           Ref
	NationalID                                                         string
	Department                                                         *Ref
	Bank                                                               entities.BankAccount
	MonthSalary                                                        vo.Money
	UnpaidDays                                                         vo.Money
	LateMinutes                                                        int
	Salary, Unpaid, Late, OtHours, Ot, Earnings, Deductions, Gross     vo.Money
	Taxable, Irregular, SSOWage, SSO, SSOEmployer, PF, PFEmployer, Tax vo.Money
	Loan, Net                                                          vo.Money
	Lines                                                              []PayrollLineView
	Loans                                                              []SlipAdvance
	Missing                                                            string // "salary" = ไม่มีเงินเดือนที่มีผลในงวด
}

type PayrollRun struct {
	ID          string
	DocumentNo  string
	Schedule    vo.PaySchedule
	Part        vo.PayrollPart
	From, To    time.Time
	Description string
	Status      vo.PayRunStatus
	Totals      entities.PayrollTotals
	Slips       []PayrollSlip
	Lines       []entities.PayrollLine // ร่าง: เงินได้ / เงินหักที่กรอก
	Entry       *Ref
	Payment     *Ref // Code = เลขที่ใบจ่ายของการเงิน, Name = วันที่จ่าย (YYYY-MM-DD)
	CreatedBy   Ref
	CreatedAt   time.Time
	ApprovedBy  *Ref
	ApprovedAt  *time.Time
}

type PayrollRunSummary struct {
	ID          string
	DocumentNo  string
	Schedule    vo.PaySchedule
	Part        vo.PayrollPart
	From, To    time.Time
	Description string
	Status      vo.PayRunStatus
	Employees   int
	Net         *vo.Money
	Paid        bool
	CreatedAt   time.Time
}

var (
	PayrollSortKeys    = []string{"period", "document_no", "created_at"}
	DefaultPayrollSort = []listing.Sort{{Key: "period", Desc: true}}
)

type PayrollFilter struct {
	Search   string
	Schedule []vo.PaySchedule
	Status   []vo.PayRunStatus
	Sort     []listing.Sort
	Page     listing.Page
}

type PayrollInput struct {
	Actor
	Schedule    vo.PaySchedule
	PeriodStart time.Time
	Description string
}

type PayrollUpdate struct {
	Actor
	ID          vo.PayrollRunID
	Description string
	Lines       []entities.PayrollLine
}

type ByPayroll struct {
	Actor
	ID vo.PayrollRunID
}

// OpenPayroll คืองวดเงินเดือนที่อนุมัติแล้วรอการเงินจ่าย
type OpenPayroll struct {
	ID          vo.PayrollRunID
	DocumentNo  string
	Description string
	PeriodEnd   time.Time
	Employees   int
	Amount      vo.Money
}

type PaidPayroll struct {
	DocumentNo string
	Name       string
	AccountID  vo.AccountID
	Amount     vo.Money
}

// ---------- รายงานเงินเดือน ----------

// TaxRow: แถวของ ภ.ง.ด.1 (เดือน) / ภ.ง.ด.1ก และ 50 ทวิ (ปี) — ต่อพนักงาน
type TaxRow struct {
	Seq        int
	Employee   Ref
	Title      string
	FirstName  string
	LastName   string
	NationalID string
	Address    string
	PaidDate   *time.Time // วันที่จ่ายล่าสุด (เดือน)
	Income     vo.Money
	Tax        vo.Money
	SSO        vo.Money
	PF         vo.Money
}

type TaxReport struct {
	Rows   []TaxRow
	Income vo.Money
	Tax    vo.Money
	SSO    vo.Money
	PF     vo.Money
}

type SSORow struct {
	Seq         int
	Employee    Ref
	Title       string
	FirstName   string
	LastName    string
	NationalID  string
	Wage        vo.Money // ค่าจ้างที่คิดเงินสมทบ (หลังเพดาน)
	Employee5   vo.Money
	EmployerAmt vo.Money
}

type SSOReport struct {
	Month     time.Time
	Rate      vo.Money
	AccountNo string
	BranchNo  string
	Rows      []SSORow
	Wage      vo.Money
	Employee  vo.Money
	Employer  vo.Money
}

type PayrollRegisterRow struct {
	Run                                        Ref
	From, To                                   time.Time
	Employee                                   Ref
	Department                                 *Ref
	Gross, SSO, PF, Tax, Loan, Deductions, Net vo.Money
}

type PayrollRegister struct {
	Rows   []PayrollRegisterRow
	Totals PayrollRegisterRow
}

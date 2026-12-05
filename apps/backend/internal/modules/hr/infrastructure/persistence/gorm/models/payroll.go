package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ---------- เงินเดือนพนักงาน ----------

type PayrollSettingsModel struct {
	CompanyID            uuid.UUID       `gorm:"type:uuid;primaryKey"`
	SalaryAccountID      *uuid.UUID      `gorm:"type:uuid"`
	OtAccountID          *uuid.UUID      `gorm:"type:uuid"`
	SSOExpenseAccountID  *uuid.UUID      `gorm:"type:uuid"`
	SSOPayableAccountID  *uuid.UUID      `gorm:"type:uuid"`
	TaxPayableAccountID  *uuid.UUID      `gorm:"type:uuid"`
	PFExpenseAccountID   *uuid.UUID      `gorm:"type:uuid"`
	PFPayableAccountID   *uuid.UUID      `gorm:"type:uuid"`
	LoanAccountID        *uuid.UUID      `gorm:"type:uuid"`
	SalaryPayableAccount *uuid.UUID      `gorm:"type:uuid;column:salary_payable_account_id"`
	SSORate              decimal.Decimal `gorm:"type:numeric(5,2);not null"`
	SSOFloor             decimal.Decimal `gorm:"type:numeric(24,6);not null"`
	SSOCeiling           decimal.Decimal `gorm:"type:numeric(24,6);not null;check:chk_hr_payroll_settings_sso,sso_ceiling >= sso_floor"`
	SSOAccountNo         string          `gorm:"size:10;not null;default:''"`
	SSOBranchNo          string          `gorm:"size:6;not null;default:''"`
	WorkStart            string          `gorm:"size:5;not null;default:'08:30'"`
	LateDeduction        bool            `gorm:"not null;default:false"`
	UpdatedAt            time.Time       `gorm:"not null"`
}

func (PayrollSettingsModel) TableName() string { return "hr_payroll_settings" }

type EmployeeModel struct {
	ID              uuid.UUID       `gorm:"type:uuid;primaryKey"`
	CompanyID       uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:uq_hr_employees_code,priority:1;uniqueIndex:uq_hr_employees_nid,priority:1"`
	Code            string          `gorm:"size:20;not null;uniqueIndex:uq_hr_employees_code,priority:2"`
	Title           string          `gorm:"size:20;not null;default:''"`
	FirstName       string          `gorm:"size:100;not null"`
	LastName        string          `gorm:"size:100;not null"`
	NationalID      string          `gorm:"size:13;not null;uniqueIndex:uq_hr_employees_nid,priority:2"`
	Address         string          `gorm:"size:500;not null;default:''"`
	Phone           string          `gorm:"size:50;not null;default:''"`
	DepartmentID    *uuid.UUID      `gorm:"type:uuid;index"`
	Position        string          `gorm:"size:100;not null;default:''"`
	StartDate       time.Time       `gorm:"type:date;not null"`
	EndDate         *time.Time      `gorm:"type:date;check:chk_hr_employees_dates,end_date IS NULL OR end_date >= start_date"`
	Schedule        string          `gorm:"size:20;not null;check:chk_hr_employees_schedule,schedule IN ('monthly','semimonthly')"`
	SSOEnrolled     bool            `gorm:"not null;default:true"`
	PFRate          decimal.Decimal `gorm:"type:numeric(5,2);not null;default:0;check:chk_hr_employees_pf,pf_rate >= 0 AND pf_rate <= 15 AND pf_employer >= 0 AND pf_employer <= 15"`
	PFEmployer      decimal.Decimal `gorm:"type:numeric(5,2);not null;default:0"`
	BankName        string          `gorm:"size:100;not null;default:''"`
	BankAccountNo   string          `gorm:"size:50;not null;default:''"`
	BankAccountName string          `gorm:"size:200;not null;default:''"`
	Status          string          `gorm:"size:20;not null;check:chk_hr_employees_status,status IN ('active','inactive')"`
	CreatedAt       time.Time       `gorm:"not null"`
	UpdatedAt       time.Time       `gorm:"not null"`
}

func (EmployeeModel) TableName() string { return "hr_employees" }

type SalaryModel struct {
	ID            uuid.UUID       `gorm:"type:uuid;primaryKey"`
	CompanyID     uuid.UUID       `gorm:"type:uuid;not null;index"`
	EmployeeID    uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:uq_hr_salaries_date,priority:1"`
	Employee      *EmployeeModel  `gorm:"foreignKey:EmployeeID;constraint:OnDelete:RESTRICT"`
	EffectiveFrom time.Time       `gorm:"type:date;not null;uniqueIndex:uq_hr_salaries_date,priority:2"`
	Amount        decimal.Decimal `gorm:"type:numeric(24,6);not null;check:chk_hr_salaries_amount,amount > 0"`
	Note          string          `gorm:"size:300;not null;default:''"`
	CreatedAt     time.Time       `gorm:"not null"`
	UpdatedAt     time.Time       `gorm:"not null"`
}

func (SalaryModel) TableName() string { return "hr_employee_salaries" }

type AllowanceModel struct {
	EmployeeID       uuid.UUID       `gorm:"type:uuid;primaryKey"`
	Employee         *EmployeeModel  `gorm:"foreignKey:EmployeeID;constraint:OnDelete:RESTRICT"`
	Year             int             `gorm:"primaryKey"`
	CompanyID        uuid.UUID       `gorm:"type:uuid;not null;index"`
	Spouse           bool            `gorm:"not null;default:false"`
	Children         int             `gorm:"not null;default:0;check:chk_hr_allowances_counts,children >= 0 AND parents >= 0 AND parents <= 4"`
	Parents          int             `gorm:"not null;default:0"`
	LifeInsurance    decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	HealthInsurance  decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	HomeLoanInterest decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	Other            decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	// ยอดยกมาก่อนเริ่มใช้ระบบ (ม.ค. ถึง opening_month; 0 = ไม่มี)
	OpeningMonth  int             `gorm:"not null;default:0;check:chk_hr_allowances_opening,opening_month >= 0 AND opening_month <= 11"`
	OpeningIncome decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	OpeningTax    decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	OpeningSSO    decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0;column:opening_sso"`
	OpeningPF     decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0;column:opening_pf"`
	UpdatedAt     time.Time       `gorm:"not null"`
}

func (AllowanceModel) TableName() string { return "hr_tax_allowances" }

type LeaveTypeModel struct {
	ID        uuid.UUID       `gorm:"type:uuid;primaryKey"`
	CompanyID uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:uq_hr_leave_types_code,priority:1"`
	Code      string          `gorm:"size:20;not null;uniqueIndex:uq_hr_leave_types_code,priority:2"`
	Name      string          `gorm:"size:100;not null"`
	Paid      bool            `gorm:"not null"`
	Quota     decimal.Decimal `gorm:"type:numeric(6,1);not null;default:0"`
	Status    string          `gorm:"size:20;not null;check:chk_hr_leave_types_status,status IN ('active','inactive')"`
}

func (LeaveTypeModel) TableName() string { return "hr_leave_types" }

type LeaveModel struct {
	ID          uuid.UUID       `gorm:"type:uuid;primaryKey"`
	CompanyID   uuid.UUID       `gorm:"type:uuid;not null;index:idx_hr_leaves_employee,priority:1"`
	EmployeeID  uuid.UUID       `gorm:"type:uuid;not null;index:idx_hr_leaves_employee,priority:2"`
	Employee    *EmployeeModel  `gorm:"foreignKey:EmployeeID;constraint:OnDelete:RESTRICT"`
	TypeID      uuid.UUID       `gorm:"type:uuid;not null;index"`
	Type        *LeaveTypeModel `gorm:"foreignKey:TypeID;constraint:OnDelete:RESTRICT"`
	FromDate    time.Time       `gorm:"type:date;not null;index:idx_hr_leaves_employee,priority:3"`
	ToDate      time.Time       `gorm:"type:date;not null;check:chk_hr_leaves_dates,to_date >= from_date"`
	Days        decimal.Decimal `gorm:"type:numeric(6,1);not null;check:chk_hr_leaves_days,days > 0"`
	Note        string          `gorm:"size:300;not null;default:''"`
	CreatedBy   uuid.UUID       `gorm:"type:uuid;not null"`
	CreatedAt   time.Time       `gorm:"not null"`
	CancelledAt *time.Time
}

func (LeaveModel) TableName() string { return "hr_leaves" }

type TimeRecordModel struct {
	ID           uuid.UUID       `gorm:"type:uuid;primaryKey"`
	CompanyID    uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:uq_hr_time_day,priority:1;index:idx_hr_time_date,priority:1"`
	EmployeeID   uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:uq_hr_time_day,priority:2"`
	Employee     *EmployeeModel  `gorm:"foreignKey:EmployeeID;constraint:OnDelete:RESTRICT"`
	WorkDate     time.Time       `gorm:"type:date;not null;uniqueIndex:uq_hr_time_day,priority:3;index:idx_hr_time_date,priority:2"`
	CheckIn      string          `gorm:"size:5;not null;default:''"`
	CheckOut     string          `gorm:"size:5;not null;default:''"`
	LateMinutes  int             `gorm:"not null;default:0;check:chk_hr_time_late,late_minutes >= 0"`
	OtHours      decimal.Decimal `gorm:"type:numeric(5,2);not null;default:0;check:chk_hr_time_ot,ot_hours >= 0 AND ot_hours <= 24"`
	OtMultiplier decimal.Decimal `gorm:"type:numeric(3,1);not null;default:1.5"`
	Note         string          `gorm:"size:200;not null;default:''"`
	CreatedBy    uuid.UUID       `gorm:"type:uuid;not null"`
	CreatedAt    time.Time       `gorm:"not null"`
}

func (TimeRecordModel) TableName() string { return "hr_time_records" }

type IncomeTypeModel struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	CompanyID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:uq_hr_income_types_code,priority:1"`
	Code      string    `gorm:"size:20;not null;uniqueIndex:uq_hr_income_types_code,priority:2"`
	Name      string    `gorm:"size:100;not null"`
	Kind      string    `gorm:"size:20;not null;check:chk_hr_income_types_kind,kind IN ('earning','deduction')"`
	Taxable   bool      `gorm:"not null"`
	SSO       bool      `gorm:"not null;column:sso"`
	Irregular bool      `gorm:"not null"`
	AccountID uuid.UUID `gorm:"type:uuid;not null"`
	Status    string    `gorm:"size:20;not null;check:chk_hr_income_types_status,status IN ('active','inactive')"`
}

func (IncomeTypeModel) TableName() string { return "hr_income_types" }

type LoanModel struct {
	ID          uuid.UUID       `gorm:"type:uuid;primaryKey"`
	CompanyID   uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:uq_hr_loans_no,priority:1;index:idx_hr_loans_employee,priority:1"`
	DocumentNo  string          `gorm:"size:30;not null;uniqueIndex:uq_hr_loans_no,priority:2"`
	EmployeeID  uuid.UUID       `gorm:"type:uuid;not null;index:idx_hr_loans_employee,priority:2"`
	Employee    *EmployeeModel  `gorm:"foreignKey:EmployeeID;constraint:OnDelete:RESTRICT"`
	DocDate     time.Time       `gorm:"type:date;not null"`
	Amount      decimal.Decimal `gorm:"type:numeric(24,6);not null;check:chk_hr_loans_amount,amount > 0 AND installment > 0 AND installment <= amount"`
	Installment decimal.Decimal `gorm:"type:numeric(24,6);not null"`
	FundID      uuid.UUID       `gorm:"type:uuid;not null"`
	VoucherID   uuid.UUID       `gorm:"type:uuid;not null"`
	VoucherNo   string          `gorm:"size:30;not null"`
	Note        string          `gorm:"size:300;not null;default:''"`
	Status      string          `gorm:"size:20;not null;check:chk_hr_loans_status,status IN ('active','cancelled')"`
	CreatedBy   uuid.UUID       `gorm:"type:uuid;not null"`
	CreatedAt   time.Time       `gorm:"not null"`
	CancelledAt *time.Time
}

func (LoanModel) TableName() string { return "hr_employee_loans" }

// PayrollRunModel: 1 งวด (รอบจ่าย + วันเริ่ม) มีใบที่ไม่ยกเลิกได้ใบเดียว; payment_* = ใบจ่ายของการเงิน (ทั้งงวด)
type PayrollRunModel struct {
	ID                uuid.UUID       `gorm:"type:uuid;primaryKey"`
	CompanyID         uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:uq_hr_payroll_no,priority:1;uniqueIndex:uq_hr_payroll_period,priority:1,where:status <> 'cancelled';index:idx_hr_payroll_period,priority:1"`
	DocumentNo        string          `gorm:"size:30;not null;uniqueIndex:uq_hr_payroll_no,priority:2"`
	Schedule          string          `gorm:"size:20;not null;uniqueIndex:uq_hr_payroll_period,priority:2,where:status <> 'cancelled';check:chk_hr_payroll_schedule,schedule IN ('monthly','semimonthly')"`
	Part              string          `gorm:"size:10;not null;check:chk_hr_payroll_part,part IN ('full','first','second')"`
	PeriodStart       time.Time       `gorm:"type:date;not null;uniqueIndex:uq_hr_payroll_period,priority:3,where:status <> 'cancelled';index:idx_hr_payroll_period,priority:2"`
	PeriodEnd         time.Time       `gorm:"type:date;not null;check:chk_hr_payroll_dates,period_end >= period_start"`
	Description       string          `gorm:"size:500;not null;default:''"`
	Status            string          `gorm:"size:20;not null;check:chk_hr_payroll_status,status IN ('draft','approved','cancelled')"`
	PayableAccountID  *uuid.UUID      `gorm:"type:uuid"`
	EntryID           *uuid.UUID      `gorm:"type:uuid"`
	EntryNo           string          `gorm:"size:30;not null;default:''"`
	Gross             decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	Net               decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	PaymentDocumentID *uuid.UUID      `gorm:"type:uuid;index"`
	PaymentDocumentNo string          `gorm:"size:30;not null;default:''"`
	PaymentDate       *time.Time      `gorm:"type:date;check:chk_hr_payroll_paid,(payment_document_id IS NULL) = (payment_date IS NULL)"`
	CreatedBy         uuid.UUID       `gorm:"type:uuid;not null"`
	ApprovedBy        *uuid.UUID      `gorm:"type:uuid"`
	ApprovedAt        *time.Time
	CancelledBy       *uuid.UUID `gorm:"type:uuid"`
	CancelledAt       *time.Time
	CreatedAt         time.Time `gorm:"not null"`
	UpdatedAt         time.Time `gorm:"not null"`
}

func (PayrollRunModel) TableName() string { return "hr_payroll_runs" }

type PayrollLineModel struct {
	RunID      uuid.UUID        `gorm:"type:uuid;primaryKey"`
	Run        *PayrollRunModel `gorm:"foreignKey:RunID;constraint:OnDelete:CASCADE"`
	LineNo     int              `gorm:"primaryKey"`
	EmployeeID uuid.UUID        `gorm:"type:uuid;not null;index"`
	Employee   *EmployeeModel   `gorm:"foreignKey:EmployeeID;constraint:OnDelete:RESTRICT"`
	TypeID     uuid.UUID        `gorm:"type:uuid;not null;index"`
	Type       *IncomeTypeModel `gorm:"foreignKey:TypeID;constraint:OnDelete:RESTRICT"`
	Amount     decimal.Decimal  `gorm:"type:numeric(24,6);not null;check:chk_hr_payroll_lines_amount,amount > 0"`
	Note       string           `gorm:"size:200;not null;default:''"`
}

func (PayrollLineModel) TableName() string { return "hr_payroll_lines" }

// PayrollSlipModel: เงินเดือนรายคนที่แช่ยอดตอนอนุมัติ (net = gross - deductions - sso - pf - tax - loan ≥ 0)
type PayrollSlipModel struct {
	ID           uuid.UUID        `gorm:"type:uuid;primaryKey"`
	RunID        uuid.UUID        `gorm:"type:uuid;not null;uniqueIndex:uq_hr_payroll_slips_employee,priority:1"`
	Run          *PayrollRunModel `gorm:"foreignKey:RunID;constraint:OnDelete:CASCADE"`
	CompanyID    uuid.UUID        `gorm:"type:uuid;not null;index:idx_hr_payroll_slips_employee,priority:1"`
	EmployeeID   uuid.UUID        `gorm:"type:uuid;not null;uniqueIndex:uq_hr_payroll_slips_employee,priority:2;index:idx_hr_payroll_slips_employee,priority:2"`
	Employee     *EmployeeModel   `gorm:"foreignKey:EmployeeID;constraint:OnDelete:RESTRICT"`
	LineNo       int              `gorm:"not null"`
	Code         string           `gorm:"size:20;not null"`
	Name         string           `gorm:"size:220;not null"`
	NationalID   string           `gorm:"size:13;not null"`
	DepartmentID *uuid.UUID       `gorm:"type:uuid"`
	MonthSalary  decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	UnpaidDays   decimal.Decimal  `gorm:"type:numeric(6,1);not null;default:0"`
	LateMinutes  int              `gorm:"not null;default:0"`
	Salary       decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	Unpaid       decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	Late         decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	OtHours      decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	Ot           decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	Earnings     decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	Deductions   decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	Gross        decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	Taxable      decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	Irregular    decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	SSOWage      decimal.Decimal  `gorm:"type:numeric(24,6);not null;column:sso_wage"`
	PFWage       decimal.Decimal  `gorm:"type:numeric(24,6);not null;column:pf_wage"`
	SSO          decimal.Decimal  `gorm:"type:numeric(24,6);not null;column:sso"`
	SSOEmployer  decimal.Decimal  `gorm:"type:numeric(24,6);not null;column:sso_employer"`
	PF           decimal.Decimal  `gorm:"type:numeric(24,6);not null;column:pf"`
	PFEmployer   decimal.Decimal  `gorm:"type:numeric(24,6);not null;column:pf_employer"`
	Tax          decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	Loan         decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	Net          decimal.Decimal  `gorm:"type:numeric(24,6);not null;check:chk_hr_payroll_slips_net,net >= 0 AND net = gross - deductions - sso - pf - tax - loan"`
}

func (PayrollSlipModel) TableName() string { return "hr_payroll_slips" }

// PayrollSlipLineModel: เงินได้ / เงินหักของใบรายคน ณ วันอนุมัติ (ชนิด / ภาษี / บัญชีแช่ไว้)
type PayrollSlipLineModel struct {
	SlipID    uuid.UUID         `gorm:"type:uuid;primaryKey"`
	Slip      *PayrollSlipModel `gorm:"foreignKey:SlipID;constraint:OnDelete:CASCADE"`
	LineNo    int               `gorm:"primaryKey"`
	TypeID    uuid.UUID         `gorm:"type:uuid;not null;index"`
	Type      *IncomeTypeModel  `gorm:"foreignKey:TypeID;constraint:OnDelete:RESTRICT"`
	Kind      string            `gorm:"size:20;not null"`
	Taxable   bool              `gorm:"not null"`
	SSO       bool              `gorm:"not null;column:sso"`
	Irregular bool              `gorm:"not null"`
	AccountID uuid.UUID         `gorm:"type:uuid;not null"`
	Amount    decimal.Decimal   `gorm:"type:numeric(24,6);not null"`
	Note      string            `gorm:"size:200;not null;default:''"`
}

func (PayrollSlipLineModel) TableName() string { return "hr_payroll_slip_lines" }

// LoanDeductionModel: ยอดเงินกู้ที่หักในงวดที่อนุมัติ (ยกเลิกงวด = ลบแถว)
type LoanDeductionModel struct {
	RunID  uuid.UUID        `gorm:"type:uuid;primaryKey"`
	Run    *PayrollRunModel `gorm:"foreignKey:RunID;constraint:OnDelete:CASCADE"`
	LoanID uuid.UUID        `gorm:"type:uuid;primaryKey;index"`
	Loan   *LoanModel       `gorm:"foreignKey:LoanID;constraint:OnDelete:RESTRICT"`
	SlipID uuid.UUID        `gorm:"type:uuid;not null"`
	Amount decimal.Decimal  `gorm:"type:numeric(24,6);not null;check:chk_hr_loan_deductions_amount,amount > 0"`
}

func (LoanDeductionModel) TableName() string { return "hr_loan_deductions" }

// PayrollModels: ตารางเงินเดือนเรียงตาม FK (AutoMigrate ต่อจากตาราง hr เดิม)
func PayrollModels() []any {
	return []any{&PayrollSettingsModel{}, &EmployeeModel{}, &SalaryModel{}, &AllowanceModel{}, &LeaveTypeModel{}, &LeaveModel{},
		&TimeRecordModel{}, &IncomeTypeModel{}, &LoanModel{}, &PayrollRunModel{}, &PayrollLineModel{}, &PayrollSlipModel{},
		&PayrollSlipLineModel{}, &LoanDeductionModel{}}
}

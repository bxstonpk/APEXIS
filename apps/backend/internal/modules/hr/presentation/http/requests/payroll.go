package requests

import (
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/domain/entities"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// ---------- ค่าตั้งเงินเดือน ----------

// PayrollSettings: PUT /hr-payroll-settings — แทนที่ทั้งก้อน (บัญชีไม่ส่ง = ไม่ตั้ง)
type PayrollSettings struct {
	SalaryAccountID        *string  `json:"salary_account_id"`
	OtAccountID            *string  `json:"ot_account_id"`
	SSOExpenseAccountID    *string  `json:"sso_expense_account_id"`
	SSOPayableAccountID    *string  `json:"sso_payable_account_id"`
	TaxPayableAccountID    *string  `json:"tax_payable_account_id"`
	PFExpenseAccountID     *string  `json:"pf_expense_account_id"`
	PFPayableAccountID     *string  `json:"pf_payable_account_id"`
	LoanAccountID          *string  `json:"loan_account_id"`
	SalaryPayableAccountID *string  `json:"salary_payable_account_id"`
	SSORate                *Decimal `json:"sso_rate"`
	SSOFloor               *Decimal `json:"sso_floor"`
	SSOCeiling             *Decimal `json:"sso_ceiling"`
	SSOAccountNo           string   `json:"sso_account_no"`
	SSOBranchNo            string   `json:"sso_branch_no"`
	WorkStart              string   `json:"work_start"`
	LateDeduction          bool     `json:"late_deduction"`
}

func (r PayrollSettings) ToInput(a dto.Actor) (dto.PayrollSettingsInput, error) {
	out := dto.PayrollSettingsInput{Actor: a}
	s := &out.Settings
	def := entities.DefaultPayrollSettings()
	var err error
	for _, f := range []struct {
		name string
		raw  *string
		dst  **vo.AccountID
	}{{"salary_account_id", r.SalaryAccountID, &s.SalaryAccountID}, {"ot_account_id", r.OtAccountID, &s.OtAccountID},
		{"sso_expense_account_id", r.SSOExpenseAccountID, &s.SSOExpenseAccountID}, {"sso_payable_account_id", r.SSOPayableAccountID, &s.SSOPayableAccountID},
		{"tax_payable_account_id", r.TaxPayableAccountID, &s.TaxPayableAccountID}, {"pf_expense_account_id", r.PFExpenseAccountID, &s.PFExpenseAccountID},
		{"pf_payable_account_id", r.PFPayableAccountID, &s.PFPayableAccountID}, {"loan_account_id", r.LoanAccountID, &s.LoanAccountID},
		{"salary_payable_account_id", r.SalaryPayableAccountID, &s.SalaryPayableAccount}} {
		if *f.dst, err = optionalID[vo.AccountID](f.name, f.raw); err != nil {
			return out, err
		}
	}
	if s.SSORate, err = r.SSORate.optional("sso_rate", def.SSORate); err != nil {
		return out, err
	}
	if s.SSOFloor, err = r.SSOFloor.optional("sso_floor", def.SSOFloor); err != nil {
		return out, err
	}
	if s.SSOCeiling, err = r.SSOCeiling.optional("sso_ceiling", def.SSOCeiling); err != nil {
		return out, err
	}
	s.SSOAccountNo, s.SSOBranchNo, s.WorkStart, s.LateDeduction = r.SSOAccountNo, r.SSOBranchNo, r.WorkStart, r.LateDeduction
	if s.WorkStart == "" {
		s.WorkStart = def.WorkStart
	}
	return out, nil
}

// ---------- พนักงาน ----------

// Employee: POST / PUT /hr-employees — schedule: monthly / semimonthly; status ไม่ส่ง = active; sso_enrolled ไม่ส่ง = true
type Employee struct {
	Code         string   `json:"code"`
	Title        string   `json:"title"`
	FirstName    string   `json:"first_name"`
	LastName     string   `json:"last_name"`
	NationalID   string   `json:"national_id"`
	Address      string   `json:"address"`
	Phone        string   `json:"phone"`
	DepartmentID *string  `json:"department_id"`
	Position     string   `json:"position"`
	StartDate    string   `json:"start_date"`
	EndDate      *string  `json:"end_date"`
	Schedule     string   `json:"schedule"`
	SSOEnrolled  *bool    `json:"sso_enrolled"`
	PFRate       *Decimal `json:"pf_rate"`
	PFEmployer   *Decimal `json:"pf_employer"`
	Bank         *Bank    `json:"bank"`
	Status       string   `json:"status"`
}

func (r Employee) ToInput(a dto.Actor) (dto.EmployeeInput, error) {
	out := dto.EmployeeInput{Actor: a}
	if err := required(map[string]string{"code": r.Code, "first_name": r.FirstName, "last_name": r.LastName, "national_id": r.NationalID,
		"start_date": r.StartDate, "schedule": r.Schedule}); err != nil {
		return out, err
	}
	d := &out.Data
	var err error
	d.Code, d.Title, d.FirstName, d.LastName, d.NationalID = r.Code, r.Title, r.FirstName, r.LastName, r.NationalID
	d.Address, d.Phone, d.Position = r.Address, r.Phone, r.Position
	if d.DepartmentID, err = optionalID[vo.DepartmentID]("department_id", r.DepartmentID); err != nil {
		return out, err
	}
	if d.StartDate, err = date("start_date", r.StartDate); err != nil {
		return out, err
	}
	if r.EndDate != nil && *r.EndDate != "" {
		end, err := date("end_date", *r.EndDate)
		if err != nil {
			return out, err
		}
		d.EndDate = &end
	}
	if d.Schedule, err = vo.ParsePaySchedule(r.Schedule); err != nil {
		return out, invalid("schedule must be monthly or semimonthly")
	}
	d.SSOEnrolled = r.SSOEnrolled == nil || *r.SSOEnrolled
	if d.PFRate, err = r.PFRate.optional("pf_rate", decimal.Zero); err != nil {
		return out, err
	}
	if d.PFEmployer, err = r.PFEmployer.optional("pf_employer", decimal.Zero); err != nil {
		return out, err
	}
	if r.Bank != nil {
		d.Bank = entities.BankAccount{BankName: r.Bank.BankName, AccountNo: r.Bank.AccountNo, AccountName: r.Bank.AccountName}
	}
	d.Status = vo.Status(r.Status)
	return out, nil
}

// Salary: POST / PUT /hr-employees/{id}/salaries
type Salary struct {
	EffectiveFrom string   `json:"effective_from"`
	Amount        *Decimal `json:"amount"`
	Note          string   `json:"note"`
}

func (r Salary) ToInput(a dto.Actor, employeeID vo.EmployeeID) (dto.SalaryInput, error) {
	out := dto.SalaryInput{Actor: a, EmployeeID: employeeID, Note: r.Note}
	var err error
	if out.EffectiveFrom, err = date("effective_from", r.EffectiveFrom); err != nil {
		return out, err
	}
	out.Amount, err = r.Amount.required("amount")
	return out, err
}

// Allowance: PUT /hr-employees/{id}/allowances/{year}
type Allowance struct {
	Spouse           bool     `json:"spouse"`
	Children         int      `json:"children"`
	Parents          int      `json:"parents"`
	LifeInsurance    *Decimal `json:"life_insurance"`
	HealthInsurance  *Decimal `json:"health_insurance"`
	HomeLoanInterest *Decimal `json:"home_loan_interest"`
	Other            *Decimal `json:"other"`
	Opening          *Opening `json:"opening"`
}

// Opening: ยอดยกมาก่อนเริ่มใช้ระบบ — month = ม.ค. ถึงเดือนนี้ (1–11; ไม่ส่ง / 0 = ไม่มี)
type Opening struct {
	Month  int      `json:"month"`
	Income *Decimal `json:"income"`
	Tax    *Decimal `json:"tax"`
	SSO    *Decimal `json:"sso"`
	PF     *Decimal `json:"pf"`
}

func (r Allowance) ToInput(a dto.Actor, employeeID vo.EmployeeID, year int) (dto.AllowanceInput, error) {
	out := dto.AllowanceInput{Actor: a, EmployeeID: employeeID}
	x := &out.Allowance
	x.Year, x.Spouse, x.Children, x.Parents = year, r.Spouse, r.Children, r.Parents
	var err error
	for _, f := range []struct {
		name string
		raw  *Decimal
		dst  *vo.Money
	}{{"life_insurance", r.LifeInsurance, &x.LifeInsurance}, {"health_insurance", r.HealthInsurance, &x.HealthInsurance},
		{"home_loan_interest", r.HomeLoanInterest, &x.HomeLoanInterest}, {"other", r.Other, &x.Other}} {
		if *f.dst, err = f.raw.optional(f.name, decimal.Zero); err != nil {
			return out, err
		}
	}
	o := r.Opening
	if o == nil {
		o = &Opening{}
	}
	x.Opening.Month = o.Month
	for _, f := range []struct {
		name string
		raw  *Decimal
		dst  *vo.Money
	}{{"opening.income", o.Income, &x.Opening.Income}, {"opening.tax", o.Tax, &x.Opening.Tax}, {"opening.sso", o.SSO, &x.Opening.SSO},
		{"opening.pf", o.PF, &x.Opening.PF}} {
		if *f.dst, err = f.raw.optional(f.name, decimal.Zero); err != nil {
			return out, err
		}
	}
	return out, nil
}

// ParseYear: path {year} (ค.ศ.)
func ParseYear(raw string) (int, error) {
	y, err := strconv.Atoi(raw)
	if err != nil || y < 2000 || y > 2200 {
		return 0, invalid("year must be a 4-digit year (A.D.)")
	}
	return y, nil
}

// GET /hr-employees?q=&status=&schedule=&department_id=&sort=code|name|start_date&page=&page_size=
func ParseEmployeeFilter(v url.Values) (dto.EmployeeFilter, error) {
	q := &query{v: v}
	f := dto.EmployeeFilter{Search: q.search(),
		Status:       parse(q, func() ([]vo.Status, error) { return listing.ParseList(v, "status", vo.ParseStatus) }),
		Schedule:     parse(q, func() ([]vo.PaySchedule, error) { return listing.ParseList(v, "schedule", vo.ParsePaySchedule) }),
		DepartmentID: optional[vo.DepartmentID](q, "department_id"),
		Sort:         q.sort(dto.EmployeeSortKeys, dto.DefaultEmployeeSort), Page: q.page()}
	return f, q.err
}

// ---------- ลา / ลงเวลา ----------

// LeaveType: POST / PUT /hr-leave-types
type LeaveType struct {
	Code   string   `json:"code"`
	Name   string   `json:"name"`
	Paid   bool     `json:"paid"`
	Quota  *Decimal `json:"quota"`
	Status string   `json:"status"`
}

func (r LeaveType) ToInput(a dto.Actor) (dto.LeaveTypeInput, error) {
	out := dto.LeaveTypeInput{Actor: a, Data: entities.LeaveTypeState{Code: r.Code, Name: r.Name, Paid: r.Paid, Status: vo.Status(r.Status)}}
	var err error
	out.Data.Quota, err = r.Quota.optional("quota", decimal.Zero)
	return out, err
}

// Leave: POST / PUT /hr-leaves — days ไม่ส่ง = จำนวนวันในช่วง
type Leave struct {
	EmployeeID string   `json:"employee_id"`
	TypeID     string   `json:"type_id"`
	From       string   `json:"from"`
	To         string   `json:"to"`
	Days       *Decimal `json:"days"`
	Note       string   `json:"note"`
}

func (r Leave) ToInput(a dto.Actor) (dto.LeaveInput, error) {
	out := dto.LeaveInput{Actor: a}
	d := &out.Data
	var err error
	if d.EmployeeID, err = id[vo.EmployeeID]("employee_id", r.EmployeeID); err != nil {
		return out, err
	}
	if d.TypeID, err = id[vo.LeaveTypeID]("type_id", r.TypeID); err != nil {
		return out, err
	}
	if d.From, err = date("from", r.From); err != nil {
		return out, err
	}
	if d.To, err = date("to", r.To); err != nil {
		return out, err
	}
	span := decimal.NewFromInt(int64(d.To.Sub(d.From).Hours()/24) + 1)
	if d.Days, err = r.Days.optional("days", span); err != nil {
		return out, err
	}
	d.Note = r.Note
	return out, nil
}

// GET /hr-leaves?q=&employee_id=&type_id=&from=&to=&status=active|cancelled&sort=from|created_at&page=&page_size=
func ParseLeaveFilter(v url.Values) (dto.LeaveFilter, error) {
	q := &query{v: v}
	f := dto.LeaveFilter{Search: q.search(), EmployeeID: optional[vo.EmployeeID](q, "employee_id"), TypeID: optional[vo.LeaveTypeID](q, "type_id"),
		Status: parse(q, func() ([]vo.AdvanceStatus, error) { return listing.ParseList(v, "status", vo.ParseAdvanceStatus) }),
		Sort:   q.sort(dto.LeaveSortKeys, dto.DefaultLeaveSort), Page: q.page()}
	f.From, f.To = q.dates("from", "to")
	return f, q.err
}

type TimeEntry struct {
	EmployeeID   string   `json:"employee_id"`
	CheckIn      string   `json:"check_in"`
	CheckOut     string   `json:"check_out"`
	OtHours      *Decimal `json:"ot_hours"`
	OtMultiplier *Decimal `json:"ot_multiplier"`
	Note         string   `json:"note"`
}

// TimeSheet: PUT /hr-time-sheets — แทนที่การลงเวลาทั้งวัน
type TimeSheet struct {
	Date    string      `json:"date"`
	Entries []TimeEntry `json:"entries"`
}

func (r TimeSheet) ToInput(a dto.Actor) (dto.TimeSheetInput, error) {
	out := dto.TimeSheetInput{Actor: a, Entries: make([]entities.TimeRecord, len(r.Entries))}
	var err error
	if out.Date, err = date("date", r.Date); err != nil {
		return out, err
	}
	for i, e := range r.Entries {
		n := i + 1
		rec := entities.TimeRecord{CheckIn: e.CheckIn, CheckOut: e.CheckOut, Note: e.Note}
		if rec.EmployeeID, err = id[vo.EmployeeID](fmt.Sprintf("entries[%d].employee_id", n), e.EmployeeID); err != nil {
			return out, err
		}
		if rec.OtHours, err = e.OtHours.optional(fmt.Sprintf("entries[%d].ot_hours", n), decimal.Zero); err != nil {
			return out, err
		}
		if rec.OtMultiplier, err = e.OtMultiplier.optional(fmt.Sprintf("entries[%d].ot_multiplier", n), decimal.Zero); err != nil {
			return out, err
		}
		out.Entries[i] = rec
	}
	return out, nil
}

// ---------- ประเภทเงินได้ / เงินหัก ----------

// IncomeType: POST / PUT /hr-income-types — kind: earning / deduction
type IncomeType struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Taxable   bool   `json:"taxable"`
	SSO       bool   `json:"sso"`
	Irregular bool   `json:"irregular"`
	AccountID string `json:"account_id"`
	Status    string `json:"status"`
}

func (r IncomeType) ToInput(a dto.Actor) (dto.IncomeTypeInput, error) {
	out := dto.IncomeTypeInput{Actor: a, Data: entities.IncomeTypeState{Code: r.Code, Name: r.Name, Kind: vo.IncomeKind(r.Kind), Taxable: r.Taxable,
		SSO: r.SSO, Irregular: r.Irregular, Status: vo.Status(r.Status)}}
	var err error
	out.Data.AccountID, err = id[vo.AccountID]("account_id", r.AccountID)
	return out, err
}

// ---------- เงินกู้ ----------

// Loan: POST /hr-loans — installment ไม่ส่ง = หักครั้งเดียว
type Loan struct {
	EmployeeID  string   `json:"employee_id"`
	Date        string   `json:"date"`
	Amount      *Decimal `json:"amount"`
	Installment *Decimal `json:"installment"`
	FundID      string   `json:"fund_id"`
	Note        string   `json:"note"`
}

func (r Loan) ToInput(a dto.Actor) (dto.LoanInput, error) {
	out := dto.LoanInput{Actor: a}
	d := &out.Data
	var err error
	if d.EmployeeID, err = id[vo.EmployeeID]("employee_id", r.EmployeeID); err != nil {
		return out, err
	}
	if d.FundID, err = id[vo.FundID]("fund_id", r.FundID); err != nil {
		return out, err
	}
	if d.Date, err = date("date", r.Date); err != nil {
		return out, err
	}
	if d.Amount, err = r.Amount.required("amount"); err != nil {
		return out, err
	}
	if d.Installment, err = r.Installment.optional("installment", decimal.Zero); err != nil {
		return out, err
	}
	d.Note = r.Note
	return out, nil
}

// GET /hr-loans?q=&employee_id=&status=&outstanding=true&sort=date|document_no|amount&page=&page_size=
func ParseLoanFilter(v url.Values) (dto.LoanFilter, error) {
	q := &query{v: v}
	f := dto.LoanFilter{Search: q.search(), EmployeeID: optional[vo.EmployeeID](q, "employee_id"),
		Status: parse(q, func() ([]vo.AdvanceStatus, error) { return listing.ParseList(v, "status", vo.ParseAdvanceStatus) }),
		Sort:   q.sort(dto.LoanSortKeys, dto.DefaultLoanSort), Page: q.page()}
	if raw := v.Get("outstanding"); raw != "" && q.err == nil {
		f.Outstanding, q.err = listing.ParseBool(raw)
	}
	return f, q.err
}

// ---------- งวดเงินเดือน ----------

// Payroll: POST /hr-payrolls — period_start = วันที่ 1 (หรือ 16 สำหรับรอบสองของเดือนละ 2 รอบ)
type Payroll struct {
	Schedule    string `json:"schedule"`
	PeriodStart string `json:"period_start"`
	Description string `json:"description"`
}

func (r Payroll) ToInput(a dto.Actor) (dto.PayrollInput, error) {
	out := dto.PayrollInput{Actor: a, Description: r.Description}
	var err error
	if out.Schedule, err = vo.ParsePaySchedule(r.Schedule); err != nil {
		return out, invalid("schedule must be monthly or semimonthly")
	}
	out.PeriodStart, err = date("period_start", r.PeriodStart)
	return out, err
}

type PayrollLine struct {
	EmployeeID string   `json:"employee_id"`
	TypeID     string   `json:"type_id"`
	Amount     *Decimal `json:"amount"`
	Note       string   `json:"note"`
}

// PayrollUpdate: PUT /hr-payrolls/{id} — แก้ร่าง (แทนที่เงินได้ / เงินหักทั้งชุด)
type PayrollUpdate struct {
	Description string        `json:"description"`
	Lines       []PayrollLine `json:"lines"`
}

func (r PayrollUpdate) ToInput(a dto.Actor, runID vo.PayrollRunID) (dto.PayrollUpdate, error) {
	out := dto.PayrollUpdate{Actor: a, ID: runID, Description: r.Description, Lines: make([]entities.PayrollLine, len(r.Lines))}
	var err error
	for i, x := range r.Lines {
		n := i + 1
		l := entities.PayrollLine{Note: x.Note}
		if l.EmployeeID, err = id[vo.EmployeeID](fmt.Sprintf("lines[%d].employee_id", n), x.EmployeeID); err != nil {
			return out, err
		}
		if l.TypeID, err = id[vo.IncomeTypeID](fmt.Sprintf("lines[%d].type_id", n), x.TypeID); err != nil {
			return out, err
		}
		if l.Amount, err = x.Amount.required(fmt.Sprintf("lines[%d].amount", n)); err != nil {
			return out, err
		}
		out.Lines[i] = l
	}
	return out, nil
}

// GET /hr-payrolls?q=&schedule=&status=&sort=period|document_no|created_at&page=&page_size=
func ParsePayrollFilter(v url.Values) (dto.PayrollFilter, error) {
	q := &query{v: v}
	f := dto.PayrollFilter{Search: q.search(),
		Schedule: parse(q, func() ([]vo.PaySchedule, error) { return listing.ParseList(v, "schedule", vo.ParsePaySchedule) }),
		Status:   parse(q, func() ([]vo.PayRunStatus, error) { return listing.ParseList(v, "status", vo.ParsePayRunStatus) }),
		Sort:     q.sort(dto.PayrollSortKeys, dto.DefaultPayrollSort), Page: q.page()}
	return f, q.err
}

// ---------- รายงานเงินเดือน ----------

// ParseMonth: ?month=YYYY-MM -> วันที่ 1 ของเดือน
func ParseMonth(v url.Values) (time.Time, error) {
	t, err := time.Parse("2006-01", v.Get("month"))
	if err != nil {
		return time.Time{}, invalid("month must be YYYY-MM")
	}
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC), nil
}

// ParseYearQuery: ?year=YYYY (+ employee_id)
func ParseYearQuery(v url.Values) (int, *vo.EmployeeID, error) {
	y, err := ParseYear(v.Get("year"))
	if err != nil {
		return 0, nil, err
	}
	q := &query{v: v}
	e := optional[vo.EmployeeID](q, "employee_id")
	return y, e, q.err
}

// ParseRange: ?start_date=&end_date= (บังคับ)
func ParseRange(v url.Values) (time.Time, time.Time, error) {
	f, err := ParseReportFilter(v, true)
	return f.From, f.To, err
}

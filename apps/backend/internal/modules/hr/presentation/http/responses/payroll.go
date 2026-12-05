package responses

import (
	"time"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/domain/entities"
)

func optDate(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := date(*t)
	return &s
}

// ---------- ค่าตั้งเงินเดือน ----------

type PayrollSettings struct {
	SalaryAccount        *Ref   `json:"salary_account"`
	OtAccount            *Ref   `json:"ot_account"`
	SSOExpenseAccount    *Ref   `json:"sso_expense_account"`
	SSOPayableAccount    *Ref   `json:"sso_payable_account"`
	TaxPayableAccount    *Ref   `json:"tax_payable_account"`
	PFExpenseAccount     *Ref   `json:"pf_expense_account"`
	PFPayableAccount     *Ref   `json:"pf_payable_account"`
	LoanAccount          *Ref   `json:"loan_account"`
	SalaryPayableAccount *Ref   `json:"salary_payable_account"`
	SSORate              string `json:"sso_rate"`
	SSOFloor             string `json:"sso_floor"`
	SSOCeiling           string `json:"sso_ceiling"`
	SSOAccountNo         string `json:"sso_account_no"`
	SSOBranchNo          string `json:"sso_branch_no"`
	WorkStart            string `json:"work_start"`
	LateDeduction        bool   `json:"late_deduction"`
}

func FromPayrollSettings(s dto.PayrollSettings) PayrollSettings {
	return PayrollSettings{SalaryAccount: optRef(s.SalaryAccount), OtAccount: optRef(s.OtAccount), SSOExpenseAccount: optRef(s.SSOExpenseAccount),
		SSOPayableAccount: optRef(s.SSOPayableAccount), TaxPayableAccount: optRef(s.TaxPayableAccount), PFExpenseAccount: optRef(s.PFExpenseAccount),
		PFPayableAccount: optRef(s.PFPayableAccount), LoanAccount: optRef(s.LoanAccount), SalaryPayableAccount: optRef(s.SalaryPayableAccount),
		SSORate: str(s.SSORate), SSOFloor: str(s.SSOFloor), SSOCeiling: str(s.SSOCeiling), SSOAccountNo: s.SSOAccountNo, SSOBranchNo: s.SSOBranchNo,
		WorkStart: s.WorkStart, LateDeduction: s.LateDeduction}
}

// ---------- พนักงาน ----------

type Employee struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Title       string    `json:"title"`
	FirstName   string    `json:"first_name"`
	LastName    string    `json:"last_name"`
	Name        string    `json:"name"`
	NationalID  string    `json:"national_id"`
	Address     string    `json:"address"`
	Phone       string    `json:"phone"`
	Department  *Ref      `json:"department"`
	Position    string    `json:"position"`
	StartDate   string    `json:"start_date"`
	EndDate     *string   `json:"end_date"`
	Schedule    string    `json:"schedule"`
	SSOEnrolled bool      `json:"sso_enrolled"`
	PFRate      string    `json:"pf_rate"`
	PFEmployer  string    `json:"pf_employer"`
	Bank        Bank      `json:"bank"`
	Status      string    `json:"status"`
	Salary      *string   `json:"salary"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func FromEmployee(e dto.Employee) Employee {
	out := Employee{ID: e.ID, Code: e.Code, Title: e.Title, FirstName: e.FirstName, LastName: e.LastName, Name: e.Title + e.FirstName + " " + e.LastName,
		NationalID: e.NationalID, Address: e.Address, Phone: e.Phone, Department: optRef(e.Department), Position: e.Position,
		StartDate: date(e.StartDate), EndDate: optDate(e.EndDate), Schedule: string(e.Schedule), SSOEnrolled: e.SSOEnrolled,
		PFRate: str(e.PFRate), PFEmployer: str(e.PFEmployer), Bank: Bank{BankName: e.Bank.BankName, AccountNo: e.Bank.AccountNo, AccountName: e.Bank.AccountName},
		Status: string(e.Status), CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt}
	if e.Salary != nil {
		s := str(*e.Salary)
		out.Salary = &s
	}
	return out
}

type Salary struct {
	ID            string `json:"id"`
	EffectiveFrom string `json:"effective_from"`
	Amount        string `json:"amount"`
	Note          string `json:"note"`
}

func FromSalaries(in []dto.Salary) []Salary {
	return list(in, func(s dto.Salary) Salary {
		return Salary{ID: s.ID, EffectiveFrom: date(s.EffectiveFrom), Amount: str(s.Amount), Note: s.Note}
	})
}

type Allowance struct {
	Year             int     `json:"year"`
	Spouse           bool    `json:"spouse"`
	Children         int     `json:"children"`
	Parents          int     `json:"parents"`
	LifeInsurance    string  `json:"life_insurance"`
	HealthInsurance  string  `json:"health_insurance"`
	HomeLoanInterest string  `json:"home_loan_interest"`
	Other            string  `json:"other"`
	Opening          Opening `json:"opening"`
}

type Opening struct {
	Month  int    `json:"month"`
	Income string `json:"income"`
	Tax    string `json:"tax"`
	SSO    string `json:"sso"`
	PF     string `json:"pf"`
}

func FromAllowance(a entities.TaxAllowance) Allowance {
	return Allowance{Year: a.Year, Spouse: a.Spouse, Children: a.Children, Parents: a.Parents, LifeInsurance: str(a.LifeInsurance),
		HealthInsurance: str(a.HealthInsurance), HomeLoanInterest: str(a.HomeLoanInterest), Other: str(a.Other),
		Opening: Opening{Month: a.Opening.Month, Income: str(a.Opening.Income), Tax: str(a.Opening.Tax), SSO: str(a.Opening.SSO), PF: str(a.Opening.PF)}}
}

// ---------- ลา / ลงเวลา ----------

type LeaveType struct {
	ID     string `json:"id"`
	Code   string `json:"code"`
	Name   string `json:"name"`
	Paid   bool   `json:"paid"`
	Quota  string `json:"quota"`
	Status string `json:"status"`
}

func FromLeaveType(t dto.LeaveType) LeaveType {
	return LeaveType{ID: t.ID, Code: t.Code, Name: t.Name, Paid: t.Paid, Quota: str(t.Quota), Status: string(t.Status)}
}

type Leave struct {
	ID        string    `json:"id"`
	Employee  Ref       `json:"employee"`
	Type      Ref       `json:"type"`
	Paid      bool      `json:"paid"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	Days      string    `json:"days"`
	Note      string    `json:"note"`
	Status    string    `json:"status"`
	Locked    bool      `json:"locked"`
	CreatedAt time.Time `json:"created_at"`
}

func FromLeave(l dto.Leave) Leave {
	return Leave{ID: l.ID, Employee: ref(l.Employee), Type: ref(l.Type), Paid: l.Paid, From: date(l.From), To: date(l.To), Days: str(l.Days),
		Note: l.Note, Status: string(l.Status), Locked: l.Locked, CreatedAt: l.CreatedAt}
}

type LeaveBalance struct {
	Employee Ref    `json:"employee"`
	Type     Ref    `json:"type"`
	Paid     bool   `json:"paid"`
	Quota    string `json:"quota"`
	Used     string `json:"used"`
	Remain   string `json:"remain"`
}

type LeaveBalanceReport struct {
	Rows []LeaveBalance `json:"rows"`
}

func FromLeaveBalances(in []dto.LeaveBalance) LeaveBalanceReport {
	return LeaveBalanceReport{Rows: list(in, func(b dto.LeaveBalance) LeaveBalance {
		return LeaveBalance{Employee: ref(b.Employee), Type: ref(b.Type), Paid: b.Paid, Quota: str(b.Quota), Used: str(b.Used), Remain: str(b.Remain)}
	})}
}

type TimeEntry struct {
	CheckIn      string `json:"check_in"`
	CheckOut     string `json:"check_out"`
	LateMinutes  int    `json:"late_minutes"`
	OtHours      string `json:"ot_hours"`
	OtMultiplier string `json:"ot_multiplier"`
	Note         string `json:"note"`
}

type TimeRow struct {
	Employee Ref        `json:"employee"`
	Status   string     `json:"status"`
	Entry    *TimeEntry `json:"entry"`
	Leave    *Ref       `json:"leave"`
}

type TimeSheet struct {
	Date      string    `json:"date"`
	WorkStart string    `json:"work_start"`
	Locked    bool      `json:"locked"`
	Rows      []TimeRow `json:"rows"`
}

func FromTimeSheet(t dto.TimeSheet) TimeSheet {
	return TimeSheet{Date: date(t.Date), WorkStart: t.WorkStart, Locked: t.Locked, Rows: list(t.Rows, func(r dto.TimeRow) TimeRow {
		out := TimeRow{Employee: ref(r.Employee), Status: string(r.Status), Leave: optRef(r.Leave)}
		if e := r.Entry; e != nil {
			out.Entry = &TimeEntry{CheckIn: e.CheckIn, CheckOut: e.CheckOut, LateMinutes: e.LateMinutes, OtHours: str(e.OtHours),
				OtMultiplier: str(e.OtMultiplier), Note: e.Note}
		}
		return out
	})}
}

// ---------- ประเภทเงินได้ / เงินหัก ----------

type IncomeType struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Taxable   bool   `json:"taxable"`
	SSO       bool   `json:"sso"`
	Irregular bool   `json:"irregular"`
	Account   Ref    `json:"account"`
	Status    string `json:"status"`
}

func FromIncomeType(t dto.IncomeType) IncomeType {
	return IncomeType{ID: t.ID, Code: t.Code, Name: t.Name, Kind: string(t.Kind), Taxable: t.Taxable, SSO: t.SSO, Irregular: t.Irregular,
		Account: ref(t.Account), Status: string(t.Status)}
}

// ---------- เงินกู้ ----------

type Loan struct {
	ID          string             `json:"id"`
	DocumentNo  string             `json:"document_no"`
	Employee    Ref                `json:"employee"`
	Date        string             `json:"date"`
	Amount      string             `json:"amount"`
	Installment string             `json:"installment"`
	Deducted    string             `json:"deducted"`
	Outstanding string             `json:"outstanding"`
	Voucher     DocRef             `json:"voucher"`
	Note        string             `json:"note"`
	Status      string             `json:"status"`
	Deductions  []AdvanceDeduction `json:"deductions"`
	CreatedAt   time.Time          `json:"created_at"`
}

func FromLoan(l dto.Loan) Loan {
	return Loan{ID: l.ID, DocumentNo: l.DocumentNo, Employee: ref(l.Employee), Date: date(l.Date), Amount: str(l.Amount),
		Installment: str(l.Installment), Deducted: str(l.Deducted), Outstanding: str(l.Outstanding),
		Voucher: DocRef{ID: l.Voucher.ID, DocumentNo: l.Voucher.Code}, Note: l.Note, Status: string(l.Status), CreatedAt: l.CreatedAt,
		Deductions: list(l.Deductions, func(d dto.AdvanceDeduction) AdvanceDeduction {
			return AdvanceDeduction{PayRun: DocRef{ID: d.PayRun.ID, DocumentNo: d.PayRun.Code}, Amount: str(d.Amount)}
		})}
}

// ---------- งวดเงินเดือน ----------

type PayrollTotals struct {
	Salary      string `json:"salary"`
	Unpaid      string `json:"unpaid"`
	Late        string `json:"late"`
	Ot          string `json:"ot"`
	Earnings    string `json:"earnings"`
	Deductions  string `json:"deductions"`
	Gross       string `json:"gross"`
	SSO         string `json:"sso"`
	SSOEmployer string `json:"sso_employer"`
	PF          string `json:"pf"`
	PFEmployer  string `json:"pf_employer"`
	Tax         string `json:"tax"`
	Loan        string `json:"loan"`
	Net         string `json:"net"`
}

func payrollTotals(t entities.PayrollTotals) PayrollTotals {
	return PayrollTotals{Salary: str(t.Salary), Unpaid: str(t.Unpaid), Late: str(t.Late), Ot: str(t.Ot), Earnings: str(t.Earnings),
		Deductions: str(t.Deductions), Gross: str(t.Gross), SSO: str(t.SSO), SSOEmployer: str(t.SSOEmployer), PF: str(t.PF),
		PFEmployer: str(t.PFEmployer), Tax: str(t.Tax), Loan: str(t.Loan), Net: str(t.Net)}
}

type PayrollLineView struct {
	Type   Ref    `json:"type"`
	Kind   string `json:"kind"`
	Amount string `json:"amount"`
	Note   string `json:"note"`
}

type PayrollSlip struct {
	ID          *string           `json:"id"`
	Employee    Ref               `json:"employee"`
	NationalID  string            `json:"national_id"`
	Department  *Ref              `json:"department"`
	Bank        Bank              `json:"bank"`
	MonthSalary string            `json:"month_salary"`
	UnpaidDays  string            `json:"unpaid_days"`
	LateMinutes int               `json:"late_minutes"`
	Salary      string            `json:"salary"`
	Unpaid      string            `json:"unpaid"`
	Late        string            `json:"late"`
	OtHours     string            `json:"ot_hours"`
	Ot          string            `json:"ot"`
	Earnings    string            `json:"earnings"`
	Deductions  string            `json:"deductions"`
	Gross       string            `json:"gross"`
	Taxable     string            `json:"taxable"`
	Irregular   string            `json:"irregular"`
	SSOWage     string            `json:"sso_wage"`
	SSO         string            `json:"sso"`
	SSOEmployer string            `json:"sso_employer"`
	PF          string            `json:"pf"`
	PFEmployer  string            `json:"pf_employer"`
	Tax         string            `json:"tax"`
	Loan        string            `json:"loan"`
	Net         string            `json:"net"`
	Lines       []PayrollLineView `json:"lines"`
	Loans       []SlipAdvance     `json:"loans"`
	Missing     *string           `json:"missing"`
}

func payrollSlip(s dto.PayrollSlip) PayrollSlip {
	out := PayrollSlip{Employee: ref(s.Employee), NationalID: s.NationalID, Department: optRef(s.Department),
		Bank:        Bank{BankName: s.Bank.BankName, AccountNo: s.Bank.AccountNo, AccountName: s.Bank.AccountName},
		MonthSalary: str(s.MonthSalary), UnpaidDays: str(s.UnpaidDays), LateMinutes: s.LateMinutes, Salary: str(s.Salary), Unpaid: str(s.Unpaid),
		Late: str(s.Late), OtHours: str(s.OtHours), Ot: str(s.Ot), Earnings: str(s.Earnings), Deductions: str(s.Deductions), Gross: str(s.Gross),
		Taxable: str(s.Taxable), Irregular: str(s.Irregular), SSOWage: str(s.SSOWage), SSO: str(s.SSO), SSOEmployer: str(s.SSOEmployer),
		PF: str(s.PF), PFEmployer: str(s.PFEmployer), Tax: str(s.Tax), Loan: str(s.Loan), Net: str(s.Net),
		Lines: list(s.Lines, func(l dto.PayrollLineView) PayrollLineView {
			return PayrollLineView{Type: ref(l.Type), Kind: string(l.Kind), Amount: str(l.Amount), Note: l.Note}
		}),
		Loans: list(s.Loans, func(l dto.SlipAdvance) SlipAdvance {
			return SlipAdvance{ID: l.ID, DocumentNo: l.DocumentNo, Date: date(l.Date), Amount: str(l.Amount)}
		})}
	if s.ID != "" {
		id := s.ID
		out.ID = &id
	}
	if s.Missing != "" {
		m := s.Missing
		out.Missing = &m
	}
	return out
}

type PayrollLine struct {
	EmployeeID string `json:"employee_id"`
	TypeID     string `json:"type_id"`
	Amount     string `json:"amount"`
	Note       string `json:"note"`
}

type Payment struct {
	ID         string `json:"id"`
	DocumentNo string `json:"document_no"`
	Date       string `json:"date"`
}

type PayrollRun struct {
	ID          string        `json:"id"`
	DocumentNo  string        `json:"document_no"`
	Schedule    string        `json:"schedule"`
	Part        string        `json:"part"`
	PeriodStart string        `json:"period_start"`
	PeriodEnd   string        `json:"period_end"`
	Description string        `json:"description"`
	Status      string        `json:"status"`
	Totals      PayrollTotals `json:"totals"`
	Slips       []PayrollSlip `json:"slips"`
	Lines       []PayrollLine `json:"lines"`
	Entry       *DocRef       `json:"entry"`
	Payment     *Payment      `json:"payment"`
	CreatedBy   UserRef       `json:"created_by"`
	CreatedAt   time.Time     `json:"created_at"`
	ApprovedBy  *UserRef      `json:"approved_by"`
	ApprovedAt  *time.Time    `json:"approved_at"`
}

func FromPayrollRun(r dto.PayrollRun) PayrollRun {
	out := PayrollRun{ID: r.ID, DocumentNo: r.DocumentNo, Schedule: string(r.Schedule), Part: string(r.Part), PeriodStart: date(r.From),
		PeriodEnd: date(r.To), Description: r.Description, Status: string(r.Status), Totals: payrollTotals(r.Totals), Slips: list(r.Slips, payrollSlip),
		Lines: list(r.Lines, func(l entities.PayrollLine) PayrollLine {
			return PayrollLine{EmployeeID: l.EmployeeID.String(), TypeID: l.TypeID.String(), Amount: str(l.Amount), Note: l.Note}
		}),
		CreatedBy: UserRef{ID: r.CreatedBy.ID, Name: r.CreatedBy.Name}, CreatedAt: r.CreatedAt, ApprovedBy: optUser(r.ApprovedBy), ApprovedAt: r.ApprovedAt}
	if r.Entry != nil {
		out.Entry = &DocRef{ID: r.Entry.ID, DocumentNo: r.Entry.Code}
	}
	if r.Payment != nil {
		out.Payment = &Payment{ID: r.Payment.ID, DocumentNo: r.Payment.Code, Date: r.Payment.Name}
	}
	return out
}

type PayrollRunSummary struct {
	ID          string    `json:"id"`
	DocumentNo  string    `json:"document_no"`
	Schedule    string    `json:"schedule"`
	Part        string    `json:"part"`
	PeriodStart string    `json:"period_start"`
	PeriodEnd   string    `json:"period_end"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	Employees   int       `json:"employees"`
	Net         *string   `json:"net"`
	Paid        bool      `json:"paid"`
	CreatedAt   time.Time `json:"created_at"`
}

func FromPayrollRunSummary(r dto.PayrollRunSummary) PayrollRunSummary {
	out := PayrollRunSummary{ID: r.ID, DocumentNo: r.DocumentNo, Schedule: string(r.Schedule), Part: string(r.Part), PeriodStart: date(r.From),
		PeriodEnd: date(r.To), Description: r.Description, Status: string(r.Status), Employees: r.Employees, Paid: r.Paid, CreatedAt: r.CreatedAt}
	if r.Net != nil {
		n := str(*r.Net)
		out.Net = &n
	}
	return out
}

// ---------- รายงานเงินเดือน ----------

type TaxRow struct {
	Seq        int     `json:"seq"`
	Employee   Ref     `json:"employee"`
	Title      string  `json:"title"`
	FirstName  string  `json:"first_name"`
	LastName   string  `json:"last_name"`
	NationalID string  `json:"national_id"`
	Address    string  `json:"address"`
	PaidDate   *string `json:"paid_date"`
	Income     string  `json:"income"`
	Tax        string  `json:"tax"`
	SSO        string  `json:"sso"`
	PF         string  `json:"pf"`
}

type TaxReport struct {
	Rows   []TaxRow `json:"rows"`
	Income string   `json:"income"`
	Tax    string   `json:"tax"`
	SSO    string   `json:"sso"`
	PF     string   `json:"pf"`
}

func FromTaxReport(r dto.TaxReport) TaxReport {
	return TaxReport{Income: str(r.Income), Tax: str(r.Tax), SSO: str(r.SSO), PF: str(r.PF), Rows: list(r.Rows, func(x dto.TaxRow) TaxRow {
		return TaxRow{Seq: x.Seq, Employee: ref(x.Employee), Title: x.Title, FirstName: x.FirstName, LastName: x.LastName, NationalID: x.NationalID,
			Address: x.Address, PaidDate: optDate(x.PaidDate), Income: str(x.Income), Tax: str(x.Tax), SSO: str(x.SSO), PF: str(x.PF)}
	})}
}

type SSORow struct {
	Seq        int    `json:"seq"`
	Employee   Ref    `json:"employee"`
	Title      string `json:"title"`
	FirstName  string `json:"first_name"`
	LastName   string `json:"last_name"`
	NationalID string `json:"national_id"`
	Wage       string `json:"wage"`
	EmployeeC  string `json:"employee_contribution"`
	EmployerC  string `json:"employer_contribution"`
}

type SSOReport struct {
	Month     string   `json:"month"`
	Rate      string   `json:"rate"`
	AccountNo string   `json:"account_no"`
	BranchNo  string   `json:"branch_no"`
	Rows      []SSORow `json:"rows"`
	Wage      string   `json:"wage"`
	EmployeeC string   `json:"employee_contribution"`
	EmployerC string   `json:"employer_contribution"`
}

func FromSSOReport(r dto.SSOReport) SSOReport {
	return SSOReport{Month: r.Month.Format("2006-01"), Rate: str(r.Rate), AccountNo: r.AccountNo, BranchNo: r.BranchNo, Wage: str(r.Wage),
		EmployeeC: str(r.Employee), EmployerC: str(r.Employer), Rows: list(r.Rows, func(x dto.SSORow) SSORow {
			return SSORow{Seq: x.Seq, Employee: ref(x.Employee), Title: x.Title, FirstName: x.FirstName, LastName: x.LastName, NationalID: x.NationalID,
				Wage: str(x.Wage), EmployeeC: str(x.Employee5), EmployerC: str(x.EmployerAmt)}
		})}
}

type PayrollRegisterRow struct {
	Run         *DocRef `json:"run,omitempty"`
	PeriodStart string  `json:"period_start,omitempty"`
	PeriodEnd   string  `json:"period_end,omitempty"`
	Employee    *Ref    `json:"employee,omitempty"`
	Department  *Ref    `json:"department,omitempty"`
	Gross       string  `json:"gross"`
	SSO         string  `json:"sso"`
	PF          string  `json:"pf"`
	Tax         string  `json:"tax"`
	Loan        string  `json:"loan"`
	Deductions  string  `json:"deductions"`
	Net         string  `json:"net"`
}

type PayrollRegister struct {
	Rows   []PayrollRegisterRow `json:"rows"`
	Totals PayrollRegisterRow   `json:"totals"`
}

func FromPayrollRegister(r dto.PayrollRegister) PayrollRegister {
	money := func(x dto.PayrollRegisterRow) PayrollRegisterRow {
		return PayrollRegisterRow{Gross: str(x.Gross), SSO: str(x.SSO), PF: str(x.PF), Tax: str(x.Tax), Loan: str(x.Loan), Deductions: str(x.Deductions),
			Net: str(x.Net)}
	}
	return PayrollRegister{Totals: money(r.Totals), Rows: list(r.Rows, func(x dto.PayrollRegisterRow) PayrollRegisterRow {
		out := money(x)
		e := ref(x.Employee)
		out.Run, out.PeriodStart, out.PeriodEnd = &DocRef{ID: x.Run.ID, DocumentNo: x.Run.Code}, date(x.From), date(x.To)
		out.Employee, out.Department = &e, optRef(x.Department)
		return out
	})}
}

package entities

import (
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/hr/domain/errors"
	"apexis/backend/internal/modules/hr/domain/services"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

// PayrollPeriod คืองวดเงินเดือน: monthly = ทั้งเดือน; semimonthly = 1–15 (first) / 16–สิ้นเดือน (second)
type PayrollPeriod struct {
	Schedule vo.PaySchedule
	Part     vo.PayrollPart
	From, To time.Time
}

// NewPayrollPeriod: start = วันที่ 1 (monthly / รอบแรก) หรือ 16 (รอบสอง ของเดือนละ 2 รอบ)
func NewPayrollPeriod(schedule vo.PaySchedule, start time.Time) (PayrollPeriod, error) {
	if _, err := vo.ParsePaySchedule(string(schedule)); err != nil {
		return PayrollPeriod{}, err
	}
	if !vo.IsDateOnly(start) || (start.Day() != 1 && (schedule != vo.ScheduleSemiMonthly || start.Day() != 16)) {
		return PayrollPeriod{}, domain.ErrInvalidPeriod
	}
	return PayrollPeriodOf(schedule, start), nil
}

// PayrollPeriodOf: งวดของวันที่ d ตามรอบจ่าย
func PayrollPeriodOf(schedule vo.PaySchedule, d time.Time) PayrollPeriod {
	monthStart := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
	monthEnd := monthStart.AddDate(0, 1, -1)
	if schedule == vo.ScheduleMonthly {
		return PayrollPeriod{Schedule: schedule, Part: vo.PartFull, From: monthStart, To: monthEnd}
	}
	half := vo.PayPeriodOf(d)
	part := vo.PartFirst
	if half.Start().Day() == 16 {
		part = vo.PartSecond
	}
	return PayrollPeriod{Schedule: schedule, Part: part, From: half.Start(), To: half.End()}
}

func (p PayrollPeriod) MonthStart() time.Time {
	return time.Date(p.From.Year(), p.From.Month(), 1, 0, 0, 0, 0, time.UTC)
}
func (p PayrollPeriod) MonthEnd() time.Time { return p.MonthStart().AddDate(0, 1, -1) }
func (p PayrollPeriod) Days() int           { return int(p.To.Sub(p.From).Hours()/24) + 1 }

// PayrollLine คือเงินได้ / เงินหักที่กรอกในร่าง
type PayrollLine struct {
	EmployeeID vo.EmployeeID
	TypeID     vo.IncomeTypeID
	Amount     vo.Money
	Note       string
}

// PayrollSlip คือเงินเดือนรายคนที่แช่ยอดตอนอนุมัติ
type PayrollSlip struct {
	ID           vo.PayrollSlipID
	EmployeeID   vo.EmployeeID
	Code         string
	Name         string // คำนำหน้า + ชื่อ + นามสกุล ณ วันอนุมัติ
	NationalID   string
	DepartmentID *vo.DepartmentID
	MonthSalary  vo.Money
	UnpaidDays   vo.Money
	LateMinutes  int
	services.SalaryPay
	Lines []services.IncomeLine
}

type PayrollTotals struct {
	Salary, Unpaid, Late, Ot, Earnings, Deductions, Gross vo.Money
	SSO, SSOEmployer, PF, PFEmployer, Tax, Loan, Net      vo.Money
}

func SumPayroll(slips []PayrollSlip) PayrollTotals {
	z := decimal.Zero
	t := PayrollTotals{z, z, z, z, z, z, z, z, z, z, z, z, z, z}
	for _, s := range slips {
		t.Salary, t.Unpaid, t.Late, t.Ot = t.Salary.Add(s.Salary), t.Unpaid.Add(s.Unpaid), t.Late.Add(s.Late), t.Ot.Add(s.Ot)
		t.Earnings, t.Deductions, t.Gross = t.Earnings.Add(s.Earnings), t.Deductions.Add(s.SalaryPay.Deductions), t.Gross.Add(s.Gross)
		t.SSO, t.SSOEmployer, t.PF, t.PFEmployer = t.SSO.Add(s.SSO), t.SSOEmployer.Add(s.SSOEmployer), t.PF.Add(s.PF), t.PFEmployer.Add(s.PFEmployer)
		t.Tax, t.Loan, t.Net = t.Tax.Add(s.Tax), t.Loan.Add(s.Loan), t.Net.Add(s.Net)
	}
	return t
}

// PayrollPayment คือใบจ่ายของการเงินที่จ่ายงวดนี้ (ทั้งงวดในใบเดียว)
type PayrollPayment struct {
	DocumentID [16]byte
	DocumentNo string
	Date       time.Time
}

type PayrollRunState struct {
	ID          vo.PayrollRunID
	CompanyID   vo.CompanyID
	DocumentNo  string
	Period      PayrollPeriod
	Description string
	Status      vo.PayRunStatus
	Lines       []PayrollLine
	Slips       []PayrollSlip
	Totals      PayrollTotals
	PayableID   *vo.AccountID // บัญชีเงินเดือนค้างจ่าย ณ วันอนุมัติ
	EntryID     *vo.EntryID
	EntryNo     string
	Payment     *PayrollPayment
	CreatedBy   vo.UserID
	ApprovedBy  *vo.UserID
	ApprovedAt  *time.Time
	CancelledBy *vo.UserID
	CancelledAt *time.Time
}

// PayrollRun คืองวดเงินเดือน: draft (คำนวณสด) -> approved (แช่ยอด + ตั้งค้างจ่าย) -> จ่ายที่การเงิน; draft / approved (ยังไม่จ่าย) -> cancelled
type PayrollRun struct{ s PayrollRunState }

func NewPayrollRun(companyID vo.CompanyID, no string, period PayrollPeriod, description string, by vo.UserID) (*PayrollRun, error) {
	d, err := vo.OptionalText(description, 500)
	if err != nil {
		return nil, err
	}
	return &PayrollRun{s: PayrollRunState{ID: vo.NewID[vo.PayrollRunID](), CompanyID: companyID, DocumentNo: no, Period: period,
		Description: d, Status: vo.PayRunDraft, CreatedBy: by, Totals: SumPayroll(nil)}}, nil
}

func RehydratePayrollRun(s PayrollRunState) *PayrollRun { return &PayrollRun{s: s} }

func (r *PayrollRun) ID() vo.PayrollRunID    { return r.s.ID }
func (r *PayrollRun) State() PayrollRunState { return r.s }

func (r *PayrollRun) UpdateDraft(description string, lines []PayrollLine, dec int) error {
	if r.s.Status != vo.PayRunDraft {
		return domain.ErrPayrollNotDraft
	}
	d, err := vo.OptionalText(description, 500)
	if err != nil {
		return err
	}
	if len(lines) > MaxAdjustments {
		return fmt.Errorf("%w: at most %d lines", domain.ErrInvalidAmount, MaxAdjustments)
	}
	for i := range lines {
		if !lines[i].Amount.IsPositive() || !vo.FitsCompany(lines[i].Amount, dec) {
			return fmt.Errorf("%w: lines[%d].amount must be positive", domain.ErrInvalidAmount, i+1)
		}
		if lines[i].Note, err = vo.OptionalText(lines[i].Note, 200); err != nil {
			return err
		}
	}
	r.s.Description, r.s.Lines = d, lines
	return nil
}

// Approve แช่ยอด — ไม่มีพนักงาน / สุทธิติดลบ = ปฏิเสธ
func (r *PayrollRun) Approve(slips []PayrollSlip, payable vo.AccountID, by vo.UserID, at time.Time) error {
	if r.s.Status != vo.PayRunDraft {
		return domain.ErrPayrollNotDraft
	}
	if len(slips) == 0 {
		return domain.ErrPayrollEmpty
	}
	for i := range slips {
		if slips[i].Net.IsNegative() {
			return fmt.Errorf("%w: %s (%s)", domain.ErrPayrollNegative, slips[i].Code, slips[i].Net)
		}
		slips[i].ID = vo.NewID[vo.PayrollSlipID]()
	}
	r.s.Slips, r.s.Totals, r.s.PayableID = slips, SumPayroll(slips), &payable
	r.s.Status, r.s.ApprovedBy, r.s.ApprovedAt = vo.PayRunApproved, &by, &at
	return nil
}

func (r *PayrollRun) SetEntry(id vo.EntryID, no string) { r.s.EntryID, r.s.EntryNo = &id, no }

// Pay: การเงินจ่ายทั้งงวด (อนุมัติแล้ว, ยังไม่จ่าย, วันที่ไม่ก่อนสิ้นงวด)
func (r *PayrollRun) Pay(p PayrollPayment) error {
	switch {
	case r.s.Status != vo.PayRunApproved:
		return domain.ErrPayrollNotApproved
	case r.s.Payment != nil:
		return domain.ErrPayrollPaid
	case p.Date.Before(r.s.Period.To):
		return domain.ErrPaymentBeforePayroll
	}
	r.s.Payment = &p
	return nil
}

func (r *PayrollRun) Unpay() { r.s.Payment = nil }

// Cancel: ร่าง / อนุมัติแล้วที่ยังไม่จ่าย — คืน true เมื่อต้องกลับรายการบัญชี
func (r *PayrollRun) Cancel(by vo.UserID, at time.Time) (bool, error) {
	switch {
	case r.s.Status == vo.PayRunCancelled:
		return false, domain.ErrAlreadyCancelled
	case r.s.Payment != nil:
		return false, domain.ErrPayrollPaid
	}
	reverse := r.s.Status == vo.PayRunApproved && r.s.EntryID != nil
	r.s.Status, r.s.CancelledBy, r.s.CancelledAt = vo.PayRunCancelled, &by, &at
	return reverse, nil
}

// PayrollJournal: Dr เงินเดือน (สุทธิหลังลา / สาย, มิติแผนก) + Dr OT (มิติแผนก) + Dr เงินได้อื่น / Cr เงินหักอื่น (ตามบัญชีของประเภท)
// + Dr สมทบประกันสังคม / กองทุนฝั่งนายจ้าง / Cr ประกันสังคม / กองทุนรอนำส่ง (ลูกจ้าง + นายจ้าง) / Cr ภาษี ภ.ง.ด.1 / Cr เงินให้กู้ยืม
// / Cr เงินเดือนค้างจ่าย (สุทธิ) — ไม่มีบรรทัดยอดศูนย์
func PayrollJournal(slips []PayrollSlip, s PayrollSettings) []services.JournalLine {
	type key struct {
		acc  vo.AccountID
		dept vo.DepartmentID
		has  bool
	}
	sums := map[key]decimal.Decimal{}
	var order []key
	add := func(acc vo.AccountID, dept *vo.DepartmentID, v decimal.Decimal) {
		if v.IsZero() {
			return
		}
		k := key{acc: acc}
		if dept != nil {
			k.dept, k.has = *dept, true
		}
		if _, ok := sums[k]; !ok {
			order = append(order, k)
			sums[k] = decimal.Zero
		}
		sums[k] = sums[k].Add(v)
	}
	t := SumPayroll(slips)
	for _, sl := range slips {
		add(*s.SalaryAccountID, sl.DepartmentID, sl.Salary.Sub(sl.Unpaid).Sub(sl.Late))
		add(*s.OtAccountID, sl.DepartmentID, sl.Ot)
		for _, l := range sl.Lines {
			if l.Kind == vo.IncomeEarning {
				add(l.AccountID, nil, l.Amount)
			} else {
				add(l.AccountID, nil, l.Amount.Neg())
			}
		}
	}
	add(*s.SSOExpenseAccountID, nil, t.SSOEmployer)
	add(*s.PFExpenseAccountID, nil, t.PFEmployer)
	add(*s.SSOPayableAccountID, nil, t.SSO.Add(t.SSOEmployer).Neg())
	add(*s.PFPayableAccountID, nil, t.PF.Add(t.PFEmployer).Neg())
	add(*s.TaxPayableAccountID, nil, t.Tax.Neg())
	add(*s.LoanAccountID, nil, t.Loan.Neg())
	add(*s.SalaryPayableAccount, nil, t.Net.Neg())
	var lines []services.JournalLine
	for _, k := range order {
		v := sums[k]
		if v.IsZero() {
			continue
		}
		l := services.JournalLine{AccountID: k.acc, Debit: decimal.Zero, Credit: decimal.Zero, Description: "Payroll"}
		if k.has {
			d := k.dept
			l.DepartmentID = &d
		}
		if v.IsPositive() {
			l.Debit = v
		} else {
			l.Credit = v.Neg()
		}
		lines = append(lines, l)
	}
	return lines
}

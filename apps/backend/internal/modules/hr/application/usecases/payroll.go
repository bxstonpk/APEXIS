package usecases

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/domain/entities"
	domain "apexis/backend/internal/modules/hr/domain/errors"
	"apexis/backend/internal/modules/hr/domain/services"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// PayrollUseCases คืองวดเงินเดือนพนักงาน + ค่าตั้ง / ประเภทเงินได้-เงินหัก / เงินกู้
type PayrollUseCases struct{ base }

func (uc *PayrollUseCases) List(ctx context.Context, a dto.Actor, f dto.PayrollFilter) (listing.Result[dto.PayrollRunSummary], error) {
	return read(ctx, uc.base, a, vo.PermPayrollRead, func() (listing.Result[dto.PayrollRunSummary], error) {
		return uc.payrolls.List(ctx, a.CompanyID, f)
	})
}

// Get: ร่าง = คำนวณสด (ข้อมูลหลายชุด รวมใน Go เพราะเงินเดือน / ลา / OT / ภาษีสะสมคิดรายคน); อนุมัติแล้ว = ยอดที่แช่ไว้
// + ชื่อแผนก (organization 1) + บัญชีธนาคารพนักงาน (query 1) + ชื่อผู้ใช้ (identity 1)
func (uc *PayrollUseCases) Get(ctx context.Context, in dto.ByPayroll) (dto.PayrollRun, error) {
	return read(ctx, uc.base, in.Actor, vo.PermPayrollRead, func() (dto.PayrollRun, error) {
		r, err := uc.payrolls.Get(ctx, in.CompanyID, in.ID)
		if err != nil {
			return r, err
		}
		if r.Status == vo.PayRunDraft {
			s, err := uc.payrollSettings(ctx, in.CompanyID)
			if err != nil {
				return r, err
			}
			dec, err := uc.decimals(ctx, in.CompanyID)
			if err != nil {
				return r, err
			}
			period := entities.PayrollPeriod{Schedule: r.Schedule, Part: r.Part, From: r.From, To: r.To}
			c, err := uc.compute(ctx, in.CompanyID, period, r.Lines, s, dec, false)
			if err != nil {
				return r, err
			}
			r.Slips = make([]dto.PayrollSlip, len(c.slips))
			for i, sl := range c.slips {
				r.Slips[i] = payrollSlipView(sl, c.types)
				if c.missing[sl.EmployeeID] {
					r.Slips[i].Missing = "salary"
				}
			}
			r.Totals = entities.SumPayroll(c.slips)
		}
		ids := make([]vo.EmployeeID, 0, len(r.Slips))
		refs := make([]*dto.Ref, 0, len(r.Slips))
		for i := range r.Slips {
			if id, err := vo.ParseID[vo.EmployeeID](r.Slips[i].Employee.ID); err == nil {
				ids = append(ids, id)
			}
			refs = append(refs, r.Slips[i].Department)
		}
		emps, err := uc.employees.States(ctx, in.CompanyID, ids)
		if err != nil {
			return r, err
		}
		for i := range r.Slips {
			if id, err := vo.ParseID[vo.EmployeeID](r.Slips[i].Employee.ID); err == nil {
				r.Slips[i].Bank = emps[id].Bank
			}
		}
		if err := uc.departmentRefs(ctx, in.CompanyID, refs); err != nil {
			return r, err
		}
		return r, uc.userRefs(ctx, in.CompanyID, []*dto.Ref{&r.CreatedBy, r.ApprovedBy})
	})
}

func (uc *PayrollUseCases) decimals(ctx context.Context, companyID vo.CompanyID) (int, error) {
	s, err := uc.org.CompanySettings(ctx, companyID)
	return s.AmountDecimals, err
}

// Create: งวดตามรอบจ่าย (เดือนละครั้ง = วันที่ 1, เดือนละ 2 รอบ = 1 / 16); งวดซ้ำ = 409; เลขที่ PY ตามปีบัญชีของวันสิ้นงวด
func (uc *PayrollUseCases) Create(ctx context.Context, in dto.PayrollInput) (dto.PayrollRun, error) {
	var id vo.PayrollRunID
	err := uc.writeWith(ctx, in.Actor, vo.PermPayrollManage, func(ctx context.Context, _ int) error {
		period, err := entities.NewPayrollPeriod(in.Schedule, in.PeriodStart)
		if err != nil {
			return err
		}
		no, err := uc.number(ctx, in.CompanyID, vo.DocPayroll, period.To)
		if err != nil {
			return err
		}
		r, err := entities.NewPayrollRun(in.CompanyID, no, period, in.Description, in.UserID)
		if err != nil {
			return err
		}
		id = r.ID()
		return uc.payrolls.Create(ctx, r)
	})
	if err != nil {
		return dto.PayrollRun{}, err
	}
	return uc.Get(ctx, dto.ByPayroll{Actor: in.Actor, ID: id})
}

// Update แก้ร่าง: คำอธิบาย + เงินได้ / เงินหักรายคน (ประเภทใช้งานอยู่, พนักงานต้องอยู่ในงวด)
func (uc *PayrollUseCases) Update(ctx context.Context, in dto.PayrollUpdate) (dto.PayrollRun, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermPayrollManage, func(ctx context.Context, dec int) error {
		r, err := uc.payrolls.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if err := r.UpdateDraft(in.Description, in.Lines, dec); err != nil {
			return err
		}
		if len(in.Lines) > 0 {
			s, err := uc.payrollSettings(ctx, in.CompanyID)
			if err != nil {
				return err
			}
			if _, err := uc.compute(ctx, in.CompanyID, r.State().Period, r.State().Lines, s, dec, false); err != nil {
				return err
			}
		}
		return uc.payrolls.SaveDraft(ctx, r)
	})
	if err != nil {
		return dto.PayrollRun{}, err
	}
	return uc.Get(ctx, dto.ByPayroll{Actor: in.Actor, ID: in.ID})
}

// Approve ใน transaction เดียว: lock ใบ + งวด -> ค่าตั้ง / บัญชี / สมุด -> คำนวณ (lock เงินกู้; ไม่มีเงินเดือน / สุทธิติดลบ = 422)
// -> แช่ยอดรายคน -> ลงบัญชีตั้งค้างจ่าย ณ วันสิ้นงวด
func (uc *PayrollUseCases) Approve(ctx context.Context, in dto.ByPayroll) (dto.PayrollRun, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermPayrollApprove, func(ctx context.Context, dec int) error {
		r, err := uc.payrolls.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		st := r.State()
		if st.Status != vo.PayRunDraft {
			return domain.ErrPayrollNotDraft
		}
		s, err := uc.payrollSettings(ctx, in.CompanyID)
		if err != nil {
			return err
		}
		if err := s.Require(); err != nil {
			return err
		}
		hr, err := uc.settings.Get(ctx, in.CompanyID)
		if err != nil {
			return err
		}
		if hr.JournalID == nil {
			return wrap(domain.ErrSettingsMissing, "journal_id")
		}
		if err := uc.checkAccounts(ctx, in.CompanyID, []vo.AccountID{*s.SalaryAccountID, *s.OtAccountID, *s.SSOExpenseAccountID,
			*s.SSOPayableAccountID, *s.TaxPayableAccountID, *s.PFExpenseAccountID, *s.PFPayableAccountID, *s.LoanAccountID, *s.SalaryPayableAccount}); err != nil {
			return err
		}
		if err := uc.payrolls.Lock(ctx, in.CompanyID, st.Period.Schedule, st.Period.From); err != nil {
			return err
		}
		c, err := uc.compute(ctx, in.CompanyID, st.Period, st.Lines, s, dec, true)
		if err != nil {
			return err
		}
		for _, sl := range c.slips {
			if c.missing[sl.EmployeeID] {
				return wrap(domain.ErrSalaryMissing, sl.Code)
			}
		}
		if err := r.Approve(c.slips, *s.SalaryPayableAccount, in.UserID, uc.now()); err != nil {
			return err
		}
		if lines := entities.PayrollJournal(c.slips, s); len(lines) > 0 {
			entryID, entryNo, err := uc.ledger.Post(ctx, in.CompanyID, in.UserID, *hr.JournalID, st.Period.To, "Payroll "+st.DocumentNo, st.DocumentNo, lines)
			if err != nil {
				return err
			}
			r.SetEntry(entryID, entryNo)
		}
		return uc.payrolls.SaveApproval(ctx, r)
	})
	if err != nil {
		return dto.PayrollRun{}, err
	}
	return uc.Get(ctx, in)
}

// Cancel: ร่าง (manage) / อนุมัติแล้วที่ยังไม่จ่าย (+ approve) — กลับรายการบัญชี ณ วันสิ้นงวด, คืนยอดเงินกู้ที่หัก
func (uc *PayrollUseCases) Cancel(ctx context.Context, in dto.ByPayroll) (dto.PayrollRun, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermPayrollManage, func(ctx context.Context, _ int) error {
		r, err := uc.payrolls.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		st := r.State()
		if st.Status == vo.PayRunApproved {
			if err := uc.auth.Authorize(ctx, in.UserID, in.CompanyID, vo.PermPayrollApprove); err != nil {
				return err
			}
		}
		reverse, err := r.Cancel(in.UserID, uc.now())
		if err != nil {
			return err
		}
		if reverse {
			if err := uc.ledger.Reverse(ctx, in.CompanyID, in.UserID, *st.EntryID, st.Period.To, "Cancel payroll "+st.DocumentNo); err != nil {
				return err
			}
		}
		return uc.payrolls.SaveStatus(ctx, r)
	})
	if err != nil {
		return dto.PayrollRun{}, err
	}
	return uc.Get(ctx, in)
}

// ---------- คำนวณ ----------

type payrollComputed struct {
	slips   []entities.PayrollSlip
	types   map[vo.IncomeTypeID]entities.IncomeTypeState
	missing map[vo.EmployeeID]bool
}

// compute: พนักงานตามรอบจ่าย, เงินเดือน, ลา (ทั้งปี — คิดลาเกินสิทธิ์), ลงเวลา, เงินได้ / เงินหัก, รอบแรกของเดือน, ยอดสะสม, ค่าลดหย่อน, เงินกู้
// — แต่ละชุด 1 query (ข้อมูลอิสระต่อกัน — รวมรายคนใน Go)
func (uc *PayrollUseCases) compute(ctx context.Context, companyID vo.CompanyID, p entities.PayrollPeriod, lines []entities.PayrollLine,
	s entities.PayrollSettings, dec int, lock bool) (payrollComputed, error) {
	c := payrollComputed{missing: map[vo.EmployeeID]bool{}}
	emps, err := uc.employees.InPeriod(ctx, companyID, p.Schedule, p.From, p.To)
	if err != nil {
		return c, err
	}
	ids := make([]vo.EmployeeID, len(emps))
	for i, e := range emps {
		ids[i] = e.ID
	}
	inRun := func(id vo.EmployeeID) bool { return slices.Contains(ids, id) }
	typeIDs := make([]vo.IncomeTypeID, 0, len(lines))
	for _, l := range lines {
		if !slices.Contains(typeIDs, l.TypeID) {
			typeIDs = append(typeIDs, l.TypeID)
		}
	}
	if c.types, err = uc.incomeTypes.States(ctx, companyID, typeIDs); err != nil {
		return c, err
	}
	byEmp := map[vo.EmployeeID][]services.IncomeLine{}
	for i, l := range lines {
		t, ok := c.types[l.TypeID]
		if !ok {
			return c, wrap(domain.ErrIncomeTypeNotFound, l.TypeID.String())
		}
		if t.Status != vo.StatusActive {
			return c, wrap(domain.ErrIncomeTypeNotFound, t.Code)
		}
		if !inRun(l.EmployeeID) {
			return c, wrap(domain.ErrEmployeeNotInRun, fmt.Sprintf("lines[%d]", i+1))
		}
		byEmp[l.EmployeeID] = append(byEmp[l.EmployeeID], services.IncomeLine{TypeID: t.ID, Kind: t.Kind, Taxable: t.Taxable, SSO: t.SSO,
			Irregular: t.Irregular, AccountID: t.AccountID, Amount: l.Amount, Note: l.Note})
	}
	if len(emps) == 0 {
		return c, nil
	}
	salaries, err := uc.salaries.At(ctx, companyID, ids, p.To)
	if err != nil {
		return c, err
	}
	unpaid, err := uc.unpaidLeave(ctx, companyID, ids, p)
	if err != nil {
		return c, err
	}
	records, err := uc.times.InRange(ctx, companyID, ids, p.From, p.To)
	if err != nil {
		return c, err
	}
	ot := map[vo.EmployeeID][]services.OtRow{}
	late := map[vo.EmployeeID]int{}
	for _, r := range records {
		if r.OtHours.IsPositive() {
			ot[r.EmployeeID] = append(ot[r.EmployeeID], services.OtRow{Hours: r.OtHours, Multiplier: r.OtMultiplier})
		}
		late[r.EmployeeID] += r.LateMinutes
	}
	first := map[vo.EmployeeID]services.FirstHalf{}
	if p.Part == vo.PartSecond {
		if first, err = uc.payrolls.FirstHalf(ctx, companyID, p.MonthStart()); err != nil {
			return c, err
		}
	}
	ytd, err := uc.payrolls.YTD(ctx, companyID, ids, p.MonthStart())
	if err != nil {
		return c, err
	}
	taxYear, err := uc.allowances.ForEmployees(ctx, companyID, ids, p.From.Year())
	if err != nil {
		return c, err
	}
	var loans map[vo.EmployeeID][]services.LoanRow
	if p.Part != vo.PartFirst {
		if loans, err = uc.loans.Outstanding(ctx, companyID, ids, p.To, lock); err != nil {
			return c, err
		}
	}
	monthDays := int(p.MonthEnd().Sub(p.MonthStart()).Hours()/24) + 1
	for _, e := range emps {
		salary, ok := salaries[e.ID]
		if !ok {
			c.missing[e.ID], salary = true, decimal.Zero
		}
		in := services.SalaryInput{Part: p.Part, Month: int(p.From.Month()), MonthSalary: salary,
			EmployedDays: e.EmployedDays(p.From, p.To), PartDays: p.Days(), MonthEmployed: e.EmployedDays(p.MonthStart(), p.MonthEnd()), MonthDays: monthDays,
			UnpaidDays: unpaid[e.ID], LateMinutes: late[e.ID], OT: ot[e.ID], Lines: byEmp[e.ID], YTD: taxYear[e.ID].Opening.AddTo(ytd[e.ID], int(p.From.Month())), Allowances: taxYear[e.ID].Allowances(),
			Loans: loans[e.ID], SSOEnrolled: e.SSOEnrolled, PFRate: e.PFRate, PFEmployer: e.PFEmployer,
			SSORate: s.SSORate, SSOFloor: s.SSOFloor, SSOCeiling: s.SSOCeiling, LateDeduction: s.LateDeduction}
		if in.UnpaidDays.IsZero() {
			in.UnpaidDays = decimal.Zero
		}
		if f, ok := first[e.ID]; ok {
			in.First = &f
		}
		pay := services.CalculateSalary(in, dec)
		c.slips = append(c.slips, entities.PayrollSlip{EmployeeID: e.ID, Code: e.Code, Name: e.FullName(), NationalID: e.NationalID,
			DepartmentID: e.DepartmentID, MonthSalary: salary, UnpaidDays: in.UnpaidDays, LateMinutes: in.LateMinutes, SalaryPay: pay, Lines: byEmp[e.ID]})
	}
	return c, nil
}

// unpaidLeave: วันลาที่ไม่ได้รับค่าจ้างของงวด — ลาไม่รับค่าจ้างทั้งหมด + ลาที่ได้ค่าจ้างส่วนที่เกินสิทธิ์ของปี
// (การลานับเข้างวดตามวันเริ่มลา; สิทธิ์คิดสะสมตามลำดับวันเริ่มลาของปี)
func (b base) unpaidLeave(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, p entities.PayrollPeriod) (map[vo.EmployeeID]vo.Money, error) {
	leaves, err := b.leaves.InYear(ctx, companyID, ids, p.From.Year(), p.To)
	if err != nil {
		return nil, err
	}
	types, err := b.leaveTypes.All(ctx, companyID)
	if err != nil {
		return nil, err
	}
	typeOf := map[vo.LeaveTypeID]entities.LeaveTypeState{}
	for _, t := range types {
		typeOf[t.ID] = t
	}
	sort.SliceStable(leaves, func(i, j int) bool { return leaves[i].From.Before(leaves[j].From) })
	used := map[vo.EmployeeID]map[vo.LeaveTypeID]vo.Money{}
	out := map[vo.EmployeeID]vo.Money{}
	for _, l := range leaves {
		t := typeOf[l.TypeID]
		if used[l.EmployeeID] == nil {
			used[l.EmployeeID] = map[vo.LeaveTypeID]vo.Money{}
		}
		before := used[l.EmployeeID][l.TypeID]
		after := before.Add(l.Days)
		used[l.EmployeeID][l.TypeID] = after
		if l.From.Before(p.From) || l.From.After(p.To) {
			continue
		}
		var unpaidDays vo.Money
		switch {
		case !t.Paid:
			unpaidDays = l.Days
		case t.Quota.IsPositive():
			over := func(v vo.Money) vo.Money { return decimal.Max(v.Sub(t.Quota), decimal.Zero) }
			unpaidDays = over(after).Sub(over(before))
		default:
			unpaidDays = decimal.Zero
		}
		out[l.EmployeeID] = out[l.EmployeeID].Add(unpaidDays)
	}
	return out, nil
}

// payrollSlipView แปลงใบรายคนเป็น read model (ชื่อประเภทเงินได้ / เงินหักจาก types)
func payrollSlipView(s entities.PayrollSlip, types map[vo.IncomeTypeID]entities.IncomeTypeState) dto.PayrollSlip {
	out := dto.PayrollSlip{Employee: dto.Ref{ID: s.EmployeeID.String(), Code: s.Code, Name: s.Name}, NationalID: s.NationalID,
		MonthSalary: s.MonthSalary, UnpaidDays: s.UnpaidDays, LateMinutes: s.LateMinutes,
		Salary: s.Salary, Unpaid: s.Unpaid, Late: s.Late, OtHours: s.OtHours, Ot: s.Ot, Earnings: s.Earnings, Deductions: s.SalaryPay.Deductions,
		Gross: s.Gross, Taxable: s.Taxable, Irregular: s.Irregular, SSOWage: s.SSOWage, SSO: s.SSO, SSOEmployer: s.SSOEmployer,
		PF: s.PF, PFEmployer: s.PFEmployer, Tax: s.Tax, Loan: s.Loan, Net: s.Net,
		Lines: make([]dto.PayrollLineView, len(s.Lines)), Loans: make([]dto.SlipAdvance, len(s.Loans))}
	if s.ID != (vo.PayrollSlipID{}) {
		out.ID = s.ID.String()
	}
	if s.DepartmentID != nil {
		out.Department = &dto.Ref{ID: s.DepartmentID.String()}
	}
	for i, l := range s.Lines {
		t := types[l.TypeID]
		out.Lines[i] = dto.PayrollLineView{Type: dto.Ref{ID: l.TypeID.String(), Code: t.Code, Name: t.Name}, Kind: l.Kind, Amount: l.Amount, Note: l.Note}
	}
	for i, l := range s.Loans {
		out.Loans[i] = dto.SlipAdvance{ID: l.LoanID.String(), DocumentNo: l.DocumentNo, Date: l.Date, Amount: l.Amount}
	}
	return out
}

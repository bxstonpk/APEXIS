package usecases

import (
	"context"
	"time"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/application/ports/repositories"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

// PayrollReportUseCases: ภ.ง.ด.1 (เดือน), ภ.ง.ด.1ก / 50 ทวิ (ปี), สปส.1-10 (เดือน), ทะเบียนเงินเดือน, สิทธิ์การลา
// จากงวดที่อนุมัติแล้ว (นับเข้าเดือนตามวันสิ้นงวด) — query เดียวต่อรายงาน
type PayrollReportUseCases struct {
	base
	reports repositories.PayrollReportRepository
}

func taxReport(rows []dto.TaxRow) dto.TaxReport {
	z := decimal.Zero
	out := dto.TaxReport{Rows: rows, Income: z, Tax: z, SSO: z, PF: z}
	for i := range out.Rows {
		out.Rows[i].Seq = i + 1
		out.Income, out.Tax = out.Income.Add(rows[i].Income), out.Tax.Add(rows[i].Tax)
		out.SSO, out.PF = out.SSO.Add(rows[i].SSO), out.PF.Add(rows[i].PF)
	}
	return out
}

// PND1: เดือน (monthStart = วันที่ 1)
func (uc *PayrollReportUseCases) PND1(ctx context.Context, a dto.Actor, monthStart time.Time) (dto.TaxReport, error) {
	return read(ctx, uc.base, a, vo.PermReportRead, func() (dto.TaxReport, error) {
		rows, err := uc.reports.Tax(ctx, a.CompanyID, monthStart, monthStart.AddDate(0, 1, -1), nil, false)
		return taxReport(rows), err
	})
}

// Annual: ภ.ง.ด.1ก / 50 ทวิ ของปี (employeeID = เฉพาะคน) — รวมยอดยกมาก่อนเริ่มใช้ระบบ
func (uc *PayrollReportUseCases) Annual(ctx context.Context, a dto.Actor, year int, employeeID *vo.EmployeeID) (dto.TaxReport, error) {
	return read(ctx, uc.base, a, vo.PermReportRead, func() (dto.TaxReport, error) {
		from := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
		rows, err := uc.reports.Tax(ctx, a.CompanyID, from, from.AddDate(1, 0, -1), employeeID, true)
		return taxReport(rows), err
	})
}

func (uc *PayrollReportUseCases) SSO(ctx context.Context, a dto.Actor, monthStart time.Time) (dto.SSOReport, error) {
	return read(ctx, uc.base, a, vo.PermReportRead, func() (dto.SSOReport, error) {
		s, err := uc.payrollSettings(ctx, a.CompanyID)
		if err != nil {
			return dto.SSOReport{}, err
		}
		rows, err := uc.reports.SSO(ctx, a.CompanyID, monthStart)
		z := decimal.Zero
		out := dto.SSOReport{Month: monthStart, Rate: s.SSORate, AccountNo: s.SSOAccountNo, BranchNo: s.SSOBranchNo, Rows: rows, Wage: z, Employee: z, Employer: z}
		for i := range out.Rows {
			out.Rows[i].Seq = i + 1
			out.Wage, out.Employee, out.Employer = out.Wage.Add(rows[i].Wage), out.Employee.Add(rows[i].Employee5), out.Employer.Add(rows[i].EmployerAmt)
		}
		return out, err
	})
}

func (uc *PayrollReportUseCases) Register(ctx context.Context, a dto.Actor, from, to time.Time) (dto.PayrollRegister, error) {
	return read(ctx, uc.base, a, vo.PermReportRead, func() (dto.PayrollRegister, error) {
		rows, err := uc.reports.Register(ctx, a.CompanyID, from, to)
		if err != nil {
			return dto.PayrollRegister{}, err
		}
		z := decimal.Zero
		out := dto.PayrollRegister{Rows: rows, Totals: dto.PayrollRegisterRow{Gross: z, SSO: z, PF: z, Tax: z, Loan: z, Deductions: z, Net: z}}
		refs := make([]*dto.Ref, len(rows))
		t := &out.Totals
		for i, r := range rows {
			refs[i] = out.Rows[i].Department
			t.Gross, t.SSO, t.PF, t.Tax = t.Gross.Add(r.Gross), t.SSO.Add(r.SSO), t.PF.Add(r.PF), t.Tax.Add(r.Tax)
			t.Loan, t.Deductions, t.Net = t.Loan.Add(r.Loan), t.Deductions.Add(r.Deductions), t.Net.Add(r.Net)
		}
		return out, uc.departmentRefs(ctx, a.CompanyID, refs)
	})
}

func (uc *PayrollReportUseCases) LeaveBalances(ctx context.Context, a dto.Actor, year int, employeeID *vo.EmployeeID) ([]dto.LeaveBalance, error) {
	return read(ctx, uc.base, a, vo.PermAttendanceRead, func() ([]dto.LeaveBalance, error) {
		return uc.reports.LeaveBalances(ctx, a.CompanyID, year, employeeID)
	})
}

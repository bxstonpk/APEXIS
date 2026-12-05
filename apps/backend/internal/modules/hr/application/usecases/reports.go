package usecases

import (
	"context"
	"sort"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/application/ports/repositories"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

// ReportUseCases: รายงานของ hr — query เดียวต่อรายงาน + organization 1 (ชื่อโครงการ)
type ReportUseCases struct {
	base
	reports repositories.ReportRepository
}

// Attendance: วันทำงาน / OT จากลงงาน (รวมรอบที่ยังไม่อนุมัติ) รายคน × โครงการ
func (uc *ReportUseCases) Attendance(ctx context.Context, a dto.Actor, f dto.ReportFilter) (dto.AttendanceReport, error) {
	return read(ctx, uc.base, a, vo.PermReportRead, func() (dto.AttendanceReport, error) {
		rows, err := uc.reports.Attendance(ctx, a.CompanyID, f)
		if err != nil {
			return dto.AttendanceReport{}, err
		}
		out := dto.AttendanceReport{Rows: rows, Days: decimal.Zero, OtHours: decimal.Zero}
		refs := make([]*dto.Ref, len(rows))
		for i := range out.Rows {
			refs[i] = &out.Rows[i].Project
			out.Days, out.OtHours = out.Days.Add(rows[i].Days), out.OtHours.Add(rows[i].OtHours)
		}
		return out, uc.projectRefs(ctx, a.CompanyID, refs)
	})
}

// ProjectLabor: ค่าแรงตามโครงการจากใบที่อนุมัติแล้วของรอบที่อยู่ในช่วง
func (uc *ReportUseCases) ProjectLabor(ctx context.Context, a dto.Actor, f dto.ReportFilter) (dto.ProjectLaborReport, error) {
	return read(ctx, uc.base, a, vo.PermReportRead, func() (dto.ProjectLaborReport, error) {
		rows, err := uc.reports.ProjectLabor(ctx, a.CompanyID, f)
		if err != nil {
			return dto.ProjectLaborReport{}, err
		}
		z := decimal.Zero
		out := dto.ProjectLaborReport{Rows: rows, Totals: dto.ProjectLaborRow{Days: z, OtHours: z, Labor: z, Ot: z, LumpSum: z, Total: z}}
		refs := make([]*dto.Ref, len(rows))
		t := &out.Totals
		for i, r := range rows {
			refs[i] = &out.Rows[i].Project
			t.Days, t.OtHours, t.Labor = t.Days.Add(r.Days), t.OtHours.Add(r.OtHours), t.Labor.Add(r.Labor)
			t.Ot, t.LumpSum, t.Total = t.Ot.Add(r.Ot), t.LumpSum.Add(r.LumpSum), t.Total.Add(r.Total)
		}
		if err := uc.projectRefs(ctx, a.CompanyID, refs); err != nil {
			return out, err
		}
		sort.SliceStable(out.Rows, func(i, j int) bool {
			if out.Rows[i].Project.Code != out.Rows[j].Project.Code {
				return out.Rows[i].Project.Code < out.Rows[j].Project.Code
			}
			return out.Rows[i].Contractor.Code < out.Rows[j].Contractor.Code
		})
		return out, nil
	})
}

// ContractorSummary: สรุปรายคนจากใบที่อนุมัติแล้วของรอบที่อยู่ในช่วง
func (uc *ReportUseCases) ContractorSummary(ctx context.Context, a dto.Actor, f dto.ReportFilter) (dto.ContractorSummaryReport, error) {
	return read(ctx, uc.base, a, vo.PermReportRead, func() (dto.ContractorSummaryReport, error) {
		rows, err := uc.reports.ContractorSummary(ctx, a.CompanyID, f)
		if err != nil {
			return dto.ContractorSummaryReport{}, err
		}
		z := decimal.Zero
		out := dto.ContractorSummaryReport{Rows: rows, Totals: dto.ContractorSummaryRow{Days: z, OtHours: z, Gross: z, Additions: z,
			Deductions: z, Advance: z, Net: z, WhtEstimate: z, Paid: z, Outstanding: z}}
		t := &out.Totals
		for _, r := range rows {
			t.Slips += r.Slips
			t.Days, t.OtHours, t.Gross = t.Days.Add(r.Days), t.OtHours.Add(r.OtHours), t.Gross.Add(r.Gross)
			t.Additions, t.Deductions, t.Net = t.Additions.Add(r.Additions), t.Deductions.Add(r.Deductions), t.Net.Add(r.Net)
			t.Advance = t.Advance.Add(r.Advance)
			t.WhtEstimate, t.Paid, t.Outstanding = t.WhtEstimate.Add(r.WhtEstimate), t.Paid.Add(r.Paid), t.Outstanding.Add(r.Outstanding)
		}
		return out, nil
	})
}

// Outstanding: ใบรายคนที่ยังค้างจ่าย (รอบที่อยู่ในช่วง)
func (uc *ReportUseCases) Outstanding(ctx context.Context, a dto.Actor, f dto.ReportFilter) (dto.OutstandingReport, error) {
	return read(ctx, uc.base, a, vo.PermReportRead, func() (dto.OutstandingReport, error) {
		rows, err := uc.reports.Outstanding(ctx, a.CompanyID, f)
		if err != nil {
			return dto.OutstandingReport{}, err
		}
		out := dto.OutstandingReport{Rows: rows, Net: decimal.Zero, Paid: decimal.Zero, Outstanding: decimal.Zero}
		for _, r := range rows {
			out.Net, out.Paid, out.Outstanding = out.Net.Add(r.Net), out.Paid.Add(r.Paid), out.Outstanding.Add(r.Outstanding)
		}
		return out, nil
	})
}

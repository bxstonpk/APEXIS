package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"apexis/backend/internal/modules/hr/application/dto"
	ports "apexis/backend/internal/modules/hr/application/ports/repositories"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/platform/database"
)

var _ ports.ReportRepository = (*ReportRepository)(nil)

// ReportRepository: รายงานละ 1 query (GROUP BY ใน DB) — โครงการมีแค่ id (use case เติมชื่อ)
type ReportRepository struct{ db *gorm.DB }

func NewReportRepository(db *gorm.DB) *ReportRepository { return &ReportRepository{db: db} }

// approvedSlips: ใบรายคนของใบที่อนุมัติแล้วที่รอบคาบเกี่ยวช่วงวันที่ (+ ผู้รับเหมา / มีงานในโครงการ)
func (r *ReportRepository) approvedSlips(ctx context.Context, companyID vo.CompanyID, f dto.ReportFilter) *gorm.DB {
	q := database.Conn(ctx, r.db).Table("hr_pay_slips AS s").
		Joins("JOIN hr_pay_runs r ON r.id = s.pay_run_id").
		Joins("JOIN hr_contractors c ON c.id = s.contractor_id").
		Where("s.company_id = ? AND r.status = ?", uuidOf(companyID), string(vo.PayRunApproved))
	if !f.From.IsZero() {
		q = q.Where("r.period_end >= ?", f.From)
	}
	if !f.To.IsZero() {
		q = q.Where("r.period_start <= ?", f.To)
	}
	if f.ContractorID != nil {
		q = q.Where("s.contractor_id = ?", uuidOf(*f.ContractorID))
	}
	return q
}

func (r *ReportRepository) Attendance(ctx context.Context, companyID vo.CompanyID, f dto.ReportFilter) ([]dto.AttendanceRow, error) {
	type row struct {
		ContractorID  uuid.UUID
		Code, Name    string
		ProjectSiteID *uuid.UUID
		WorkDays      int
		Leave, Absent int
		Days, OtHours decimal.Decimal
	}
	// วันทำงานแยกโครงการ; ลา / ขาดไม่มีโครงการ (แถวของคนนั้นที่ project_site_id = NULL)
	q := database.Conn(ctx, r.db).Table("hr_work_logs AS w").
		Select(`w.contractor_id, c.code, c.name, w.project_site_id,
			COUNT(*) FILTER (WHERE w.kind = 'work') AS work_days, COUNT(*) FILTER (WHERE w.kind = 'leave') AS leave,
			COUNT(*) FILTER (WHERE w.kind = 'absent') AS absent,
			COALESCE(SUM(w.days) FILTER (WHERE w.kind = 'work'), 0) AS days, SUM(w.ot_hours) AS ot_hours`).
		Joins("JOIN hr_contractors c ON c.id = w.contractor_id").
		Where("w.company_id = ? AND w.work_date BETWEEN ? AND ?", uuidOf(companyID), f.From, f.To)
	if f.ProjectSiteID != nil {
		q = q.Where("w.project_site_id = ?", uuidOf(*f.ProjectSiteID))
	}
	if f.ContractorID != nil {
		q = q.Where("w.contractor_id = ?", uuidOf(*f.ContractorID))
	}
	var rows []row
	err := q.Group("w.contractor_id, c.code, c.name, w.project_site_id").Order("c.code, w.project_site_id NULLS LAST").Scan(&rows).Error
	out := make([]dto.AttendanceRow, len(rows))
	for i, x := range rows {
		out[i] = dto.AttendanceRow{Contractor: dto.Ref{ID: x.ContractorID.String(), Code: x.Code, Name: x.Name},
			WorkDays: x.WorkDays, Leave: x.Leave, Absent: x.Absent, Days: x.Days, OtHours: x.OtHours}
		if x.ProjectSiteID != nil {
			out[i].Project = dto.Ref{ID: x.ProjectSiteID.String()}
		}
	}
	return out, err
}

func (r *ReportRepository) ProjectLabor(ctx context.Context, companyID vo.CompanyID, f dto.ReportFilter) ([]dto.ProjectLaborRow, error) {
	type row struct {
		ProjectSiteID                     uuid.UUID
		ContractorID                      uuid.UUID
		Code, Name                        string
		Days, OtHours, Labor, Ot, LumpSum decimal.Decimal
	}
	q := r.approvedSlips(ctx, companyID, f).Joins("JOIN hr_pay_slip_projects p ON p.slip_id = s.id").
		Select(`p.project_site_id, s.contractor_id, c.code, c.name, SUM(p.days) AS days, SUM(p.ot_hours) AS ot_hours,
			SUM(p.labor) AS labor, SUM(p.ot) AS ot, SUM(p.lump_sum) AS lump_sum`)
	if f.ProjectSiteID != nil {
		q = q.Where("p.project_site_id = ?", uuidOf(*f.ProjectSiteID))
	}
	var rows []row
	err := q.Group("p.project_site_id, s.contractor_id, c.code, c.name").Order("p.project_site_id, c.code").Scan(&rows).Error
	out := make([]dto.ProjectLaborRow, len(rows))
	for i, x := range rows {
		out[i] = dto.ProjectLaborRow{Project: dto.Ref{ID: x.ProjectSiteID.String()}, Contractor: dto.Ref{ID: x.ContractorID.String(), Code: x.Code, Name: x.Name},
			Days: x.Days, OtHours: x.OtHours, Labor: x.Labor, Ot: x.Ot, LumpSum: x.LumpSum, Total: x.Labor.Add(x.Ot).Add(x.LumpSum)}
	}
	return out, err
}

func (r *ReportRepository) ContractorSummary(ctx context.Context, companyID vo.CompanyID, f dto.ReportFilter) ([]dto.ContractorSummaryRow, error) {
	type row struct {
		ContractorID                                     uuid.UUID
		Code, Name, TaxType, TaxID                       string
		Slips                                            int
		Days, OtHours, Gross, Additions, Deductions, Net decimal.Decimal
		Advance                                          decimal.Decimal
		WhtEstimate, Paid                                decimal.Decimal
	}
	q := r.approvedSlips(ctx, companyID, f).Select(`s.contractor_id, c.code, c.name, c.tax_type, c.tax_id, COUNT(*) AS slips,
		SUM(s.days) AS days, SUM(s.ot_hours) AS ot_hours, SUM(s.labor + s.ot + s.lump_sum) AS gross, SUM(s.additions) AS additions,
		SUM(s.deductions) AS deductions, SUM(s.advance) AS advance, SUM(s.net) AS net, SUM(s.wht_estimate) AS wht_estimate, SUM(s.paid) AS paid`)
	if f.ProjectSiteID != nil {
		q = q.Where("EXISTS (SELECT 1 FROM hr_pay_slip_projects p WHERE p.slip_id = s.id AND p.project_site_id = ?)", uuidOf(*f.ProjectSiteID))
	}
	var rows []row
	err := q.Group("s.contractor_id, c.code, c.name, c.tax_type, c.tax_id").Order("c.code").Scan(&rows).Error
	out := make([]dto.ContractorSummaryRow, len(rows))
	for i, x := range rows {
		out[i] = dto.ContractorSummaryRow{Contractor: dto.Ref{ID: x.ContractorID.String(), Code: x.Code, Name: x.Name},
			TaxType: vo.TaxType(x.TaxType), TaxID: x.TaxID, Slips: x.Slips, Days: x.Days, OtHours: x.OtHours, Gross: x.Gross,
			Additions: x.Additions, Deductions: x.Deductions, Advance: x.Advance, Net: x.Net, WhtEstimate: x.WhtEstimate, Paid: x.Paid, Outstanding: x.Net.Sub(x.Paid)}
	}
	return out, err
}

func (r *ReportRepository) Outstanding(ctx context.Context, companyID vo.CompanyID, f dto.ReportFilter) ([]dto.OutstandingRow, error) {
	type row struct {
		PayRunID               uuid.UUID
		DocumentNo             string
		SlipID                 uuid.UUID
		PeriodStart, PeriodEnd time.Time
		ContractorID           uuid.UUID
		Code, Name             string
		Net, Paid              decimal.Decimal
	}
	q := r.approvedSlips(ctx, companyID, f).Where("s.paid < s.net").
		Select("r.id AS pay_run_id, r.document_no, s.id AS slip_id, r.period_start, r.period_end, s.contractor_id, c.code, c.name, s.net, s.paid")
	if f.ProjectSiteID != nil {
		q = q.Where("EXISTS (SELECT 1 FROM hr_pay_slip_projects p WHERE p.slip_id = s.id AND p.project_site_id = ?)", uuidOf(*f.ProjectSiteID))
	}
	var rows []row
	err := q.Order("r.period_start, r.document_no, c.code").Scan(&rows).Error
	out := make([]dto.OutstandingRow, len(rows))
	for i, x := range rows {
		out[i] = dto.OutstandingRow{PayRun: dto.Ref{ID: x.PayRunID.String(), Code: x.DocumentNo}, SlipID: x.SlipID.String(),
			PeriodStart: dateOnly(x.PeriodStart), PeriodEnd: dateOnly(x.PeriodEnd),
			Contractor: dto.Ref{ID: x.ContractorID.String(), Code: x.Code, Name: x.Name}, Net: x.Net, Paid: x.Paid, Outstanding: x.Net.Sub(x.Paid)}
	}
	return out, err
}

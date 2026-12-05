// Package usecases คือ business operation ของ hr (ผู้รับเหมา / ลงงาน / ใบสรุปค่าแรง)
//
// กติกา:
//   - เขียนทุกอย่างใน tx.WithinTransaction พร้อมตรวจสิทธิ์ + สถานะบริษัท (inactive = อ่านอย่างเดียว)
//   - hr ตั้งค้างจ่ายเท่านั้น (อนุมัติใบสรุปค่าแรง) — จ่ายเงินที่การเงิน (finance เรียก Settle / Unsettle ใน transaction ของใบจ่าย)
//   - แก้ลงงาน / งานเหมา และอนุมัติใบสรุปค่าแรง lock รอบ (advisory lock) ก่อนตรวจว่ารอบอนุมัติแล้วหรือยัง
//   - ข้อมูลของ module อื่น (โครงการ / บัญชี / ผู้ใช้) เติมผ่าน port — 1 call ต่อ request
package usecases

import (
	"context"
	"fmt"
	"time"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/application/ports"
	"apexis/backend/internal/modules/hr/application/ports/repositories"
	domain "apexis/backend/internal/modules/hr/domain/errors"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/platform/numbering"
)

type Deps struct {
	Tx              ports.TransactionManager
	Auth            ports.Authorizer
	Members         ports.Members
	Org             ports.Organization
	Ledger          ports.Ledger
	Settings        repositories.SettingsRepository
	Contractors     repositories.ContractorRepository
	Rates           repositories.RateRepository
	WorkLogs        repositories.WorkLogRepository
	Jobs            repositories.JobRepository
	AdjustmentTypes repositories.AdjustmentTypeRepository
	PayRuns         repositories.PayRunRepository
	Slips           repositories.SlipRepository
	Advances        repositories.AdvanceRepository
	PettyCash       ports.PettyCash
	PayrollSettings repositories.PayrollSettingsRepository
	Employees       repositories.EmployeeRepository
	Salaries        repositories.SalaryRepository
	Allowances      repositories.AllowanceRepository
	LeaveTypes      repositories.LeaveTypeRepository
	Leaves          repositories.LeaveRepository
	Times           repositories.TimeRepository
	IncomeTypes     repositories.IncomeTypeRepository
	Loans           repositories.LoanRepository
	Payrolls        repositories.PayrollRepository
	PayrollReports  repositories.PayrollReportRepository
	Sequence        repositories.Sequence
	Reports         repositories.ReportRepository
	Clock           func() time.Time // optional
}

type UseCases struct {
	Settings        *SettingsUseCases
	Contractors     *ContractorUseCases
	Timesheets      *TimesheetUseCases
	Jobs            *JobUseCases
	AdjustmentTypes *AdjustmentTypeUseCases
	PayRuns         *PayRunUseCases
	Advances        *AdvanceUseCases
	Employees       *EmployeeUseCases
	Attendance      *AttendanceUseCases
	Payroll         *PayrollUseCases
	PayrollFinance  *PayrollFinanceUseCases
	PayrollReports  *PayrollReportUseCases
	Finance         *FinanceUseCases
	Reports         *ReportUseCases
}

func New(d Deps) *UseCases {
	if d.Clock == nil {
		d.Clock = func() time.Time { return time.Now().UTC() }
	}
	b := base{tx: d.Tx, auth: d.Auth, members: d.Members, org: d.Org, ledger: d.Ledger, settings: d.Settings,
		contractors: d.Contractors, rates: d.Rates, logs: d.WorkLogs, jobs: d.Jobs, adjTypes: d.AdjustmentTypes,
		runs: d.PayRuns, slips: d.Slips, advances: d.Advances, pettyCash: d.PettyCash, seq: d.Sequence, now: d.Clock,
		paySettings: d.PayrollSettings, employees: d.Employees, salaries: d.Salaries, allowances: d.Allowances, leaveTypes: d.LeaveTypes,
		leaves: d.Leaves, times: d.Times, incomeTypes: d.IncomeTypes, loans: d.Loans, payrolls: d.Payrolls}
	return &UseCases{
		Settings:        &SettingsUseCases{base: b},
		Contractors:     &ContractorUseCases{base: b},
		Timesheets:      &TimesheetUseCases{base: b},
		Jobs:            &JobUseCases{base: b},
		AdjustmentTypes: &AdjustmentTypeUseCases{base: b},
		PayRuns:         &PayRunUseCases{base: b},
		Advances:        &AdvanceUseCases{base: b},
		Employees:       &EmployeeUseCases{base: b},
		Attendance:      &AttendanceUseCases{base: b},
		Payroll:         &PayrollUseCases{base: b},
		PayrollFinance:  &PayrollFinanceUseCases{base: b},
		PayrollReports:  &PayrollReportUseCases{base: b, reports: d.PayrollReports},
		Finance:         &FinanceUseCases{base: b},
		Reports:         &ReportUseCases{base: b, reports: d.Reports},
	}
}

type base struct {
	tx          ports.TransactionManager
	auth        ports.Authorizer
	members     ports.Members
	org         ports.Organization
	ledger      ports.Ledger
	settings    repositories.SettingsRepository
	contractors repositories.ContractorRepository
	rates       repositories.RateRepository
	logs        repositories.WorkLogRepository
	jobs        repositories.JobRepository
	adjTypes    repositories.AdjustmentTypeRepository
	runs        repositories.PayRunRepository
	slips       repositories.SlipRepository
	advances    repositories.AdvanceRepository
	pettyCash   ports.PettyCash
	paySettings repositories.PayrollSettingsRepository
	employees   repositories.EmployeeRepository
	salaries    repositories.SalaryRepository
	allowances  repositories.AllowanceRepository
	leaveTypes  repositories.LeaveTypeRepository
	leaves      repositories.LeaveRepository
	times       repositories.TimeRepository
	incomeTypes repositories.IncomeTypeRepository
	loans       repositories.LoanRepository
	payrolls    repositories.PayrollRepository
	seq         repositories.Sequence
	now         func() time.Time
}

func wrap(err error, detail string) error { return fmt.Errorf("%w: %s", err, detail) }

// writeWith: transaction -> ตรวจสิทธิ์ -> บริษัทต้อง active -> fn(ทศนิยมของเงิน)
func (b base) writeWith(ctx context.Context, a dto.Actor, p vo.Permission, fn func(ctx context.Context, dec int) error) error {
	return b.tx.WithinTransaction(ctx, func(ctx context.Context) error {
		if err := b.auth.Authorize(ctx, a.UserID, a.CompanyID, p); err != nil {
			return err
		}
		s, err := b.org.CompanySettings(ctx, a.CompanyID)
		if err != nil {
			return err
		}
		if !s.Active {
			return domain.ErrCompanyInactive
		}
		return fn(ctx, s.AmountDecimals)
	})
}

func read[T any](ctx context.Context, b base, a dto.Actor, p vo.Permission, fn func() (T, error)) (T, error) {
	if err := b.auth.Authorize(ctx, a.UserID, a.CompanyID, p); err != nil {
		var zero T
		return zero, err
	}
	return fn()
}

// number ออกเลขที่ถัดไปตามรูปแบบที่บริษัทตั้ง (ค่าเริ่มต้น WG2026-000001) — วันที่ต้องอยู่ในปีบัญชี
func (b base) number(ctx context.Context, companyID vo.CompanyID, t vo.DocType, date time.Time) (string, error) {
	p, err := b.org.PeriodAt(ctx, companyID, date)
	if err != nil {
		return "", err
	}
	f, err := b.org.DocumentFormat(ctx, companyID, t)
	if err != nil {
		return "", err
	}
	nc := numbering.Context{Date: date, FiscalYear: p.FiscalYear}
	n, err := b.seq.NextNumber(ctx, companyID, t, f.PeriodKey(nc))
	if err != nil {
		return "", err
	}
	return f.Render(nc, n), nil
}

// checkAccounts: บัญชีต้องลงรายการได้และใช้งานอยู่ (query เดียว)
func (b base) checkAccounts(ctx context.Context, companyID vo.CompanyID, ids []vo.AccountID) error {
	if len(ids) == 0 {
		return nil
	}
	bad, err := b.ledger.InvalidAccounts(ctx, companyID, ids)
	if err != nil {
		return err
	}
	if len(bad) > 0 {
		return wrap(domain.ErrAccountInvalid, bad[0].String())
	}
	return nil
}

// usableProjects: โครงการต้องมีอยู่ สถานะ active และทุกวันที่อยู่ในช่วงโครงการ — 1 call ไป organization
func (b base) usableProjects(ctx context.Context, companyID vo.CompanyID, dates map[vo.ProjectSiteID][]time.Time) (map[vo.ProjectSiteID]ports.Project, error) {
	ids := make([]vo.ProjectSiteID, 0, len(dates))
	for id := range dates {
		ids = append(ids, id)
	}
	found, err := b.org.Projects(ctx, companyID, ids)
	if err != nil {
		return nil, err
	}
	for id, ds := range dates {
		p, ok := found[id]
		if !ok {
			return nil, wrap(domain.ErrProjectNotFound, id.String())
		}
		if p.Status != "active" {
			return nil, wrap(domain.ErrProjectNotActive, p.Code)
		}
		for _, d := range ds {
			if d.Before(p.StartDate) || (p.EndDate != nil && d.After(*p.EndDate)) {
				return nil, wrap(domain.ErrDateOutsideProject, p.Code+" "+d.Format(time.DateOnly))
			}
		}
	}
	return found, nil
}

// unlockedDates: lock รอบของช่วงวันที่ แล้วตรวจว่าไม่มีรอบใดอนุมัติแล้ว (ต้องอยู่ใน transaction)
func (b base) unlockedDates(ctx context.Context, companyID vo.CompanyID, from, to time.Time) error {
	periods := vo.PayPeriodsBetween(from, to)
	starts := make([]time.Time, len(periods))
	for i, p := range periods {
		starts[i] = p.Start()
	}
	if err := b.runs.LockPeriods(ctx, companyID, starts); err != nil {
		return err
	}
	locked, err := b.runs.Locked(ctx, companyID, from, to)
	if err != nil {
		return err
	}
	if len(locked) > 0 {
		l := locked[0]
		return wrap(domain.ErrPeriodLocked, fmt.Sprintf("%s (%s to %s)", l.DocumentNo, l.Start.Format(time.DateOnly), l.End.Format(time.DateOnly)))
	}
	return nil
}

// projectRefs เติมรหัส / ชื่อโครงการ (Ref.ID) จาก organization — 1 call ต่อ request
func (b base) projectRefs(ctx context.Context, companyID vo.CompanyID, refs []*dto.Ref) error {
	ids := make([]vo.ProjectSiteID, 0, len(refs))
	seen := map[vo.ProjectSiteID]bool{}
	for _, r := range refs {
		if r == nil {
			continue
		}
		if id, err := vo.ParseID[vo.ProjectSiteID](r.ID); err == nil && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	found, err := b.org.Projects(ctx, companyID, ids)
	if err != nil {
		return err
	}
	for _, r := range refs {
		if r == nil {
			continue
		}
		if id, err := vo.ParseID[vo.ProjectSiteID](r.ID); err == nil {
			if p, ok := found[id]; ok {
				r.Code, r.Name = p.Code, p.Name
			}
		}
	}
	return nil
}

// accountRefs เติมรหัส / ชื่อบัญชีจาก ledger — 1 query ต่อ request
func (b base) accountRefs(ctx context.Context, companyID vo.CompanyID, refs []*dto.Ref) error {
	ids := make([]vo.AccountID, 0, len(refs))
	seen := map[vo.AccountID]bool{}
	for _, r := range refs {
		if r == nil {
			continue
		}
		if id, err := vo.ParseID[vo.AccountID](r.ID); err == nil && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	found, err := b.ledger.AccountRefs(ctx, companyID, ids)
	if err != nil {
		return err
	}
	for _, r := range refs {
		if r == nil {
			continue
		}
		if id, err := vo.ParseID[vo.AccountID](r.ID); err == nil {
			if x, ok := found[id]; ok {
				r.Code, r.Name = x.Code, x.Name
			}
		}
	}
	return nil
}

// userRefs เติมชื่อผู้ใช้ — 1 query ต่อ request
func (b base) userRefs(ctx context.Context, companyID vo.CompanyID, refs []*dto.Ref) error {
	ids := make([]vo.UserID, 0, len(refs))
	seen := map[vo.UserID]bool{}
	for _, r := range refs {
		if r == nil {
			continue
		}
		if id, err := vo.ParseID[vo.UserID](r.ID); err == nil && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	found, err := b.members.Names(ctx, companyID, ids)
	if err != nil {
		return err
	}
	for _, r := range refs {
		if r == nil {
			continue
		}
		if id, err := vo.ParseID[vo.UserID](r.ID); err == nil {
			r.Name = found[id]
		}
	}
	return nil
}

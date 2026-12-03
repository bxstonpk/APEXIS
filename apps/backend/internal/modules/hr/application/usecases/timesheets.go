package usecases

import (
	"context"
	"time"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/domain/entities"
	domain "apexis/backend/internal/modules/hr/domain/errors"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// ---------- ลงงานรายวัน ----------

type TimesheetUseCases struct{ base }

// Day: ลงงานของทุกคนในวันเดียว — query 2 (ผู้รับเหมา + ลงงาน JOIN เดียว, รอบที่อนุมัติแล้ว) + organization 1 (ชื่อโครงการ)
func (uc *TimesheetUseCases) Day(ctx context.Context, a dto.Actor, date time.Time) (dto.DaySheet, error) {
	return read(ctx, uc.base, a, vo.PermTimesheetRead, func() (dto.DaySheet, error) {
		if !vo.IsDateOnly(date) {
			return dto.DaySheet{}, domain.ErrInvalidDate
		}
		rows, err := uc.logs.DaySheet(ctx, a.CompanyID, date)
		if err != nil {
			return dto.DaySheet{}, err
		}
		locked, err := uc.runs.Locked(ctx, a.CompanyID, date, date)
		if err != nil {
			return dto.DaySheet{}, err
		}
		out := dto.DaySheet{Date: date, Rows: rows}
		if len(locked) > 0 {
			out.Locked = &locked[0]
		}
		refs := make([]*dto.Ref, 0, len(rows))
		for i := range out.Rows {
			if e := out.Rows[i].Entry; e != nil {
				refs = append(refs, e.Project)
			}
		}
		return out, uc.projectRefs(ctx, a.CompanyID, refs)
	})
}

// SaveDay แทนที่ลงงานทั้งวันใน transaction เดียว:
// ตรวจรูปแบบ -> lock รอบ + รอบต้องยังไม่อนุมัติ -> โครงการของคนที่ทำงานใช้ได้ -> ผู้รับเหมา (คนที่เพิ่มใหม่ต้อง active) -> ลบ + เพิ่ม
func (uc *TimesheetUseCases) SaveDay(ctx context.Context, in dto.DaySheetInput) (dto.DaySheet, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermTimesheetManage, func(ctx context.Context, _ int) error {
		sheet, err := entities.NewDaySheet(in.Date, in.Entries)
		if err != nil {
			return err
		}
		if err := uc.unlockedDates(ctx, in.CompanyID, in.Date, in.Date); err != nil {
			return err
		}
		if projects := sheet.Projects(); len(projects) > 0 {
			dates := make(map[vo.ProjectSiteID][]time.Time, len(projects))
			for _, p := range projects {
				dates[p] = []time.Time{in.Date}
			}
			if _, err := uc.usableProjects(ctx, in.CompanyID, dates); err != nil {
				return err
			}
		}
		if err := uc.checkContractors(ctx, in, sheet); err != nil {
			return err
		}
		return uc.logs.Replace(ctx, in.CompanyID, sheet, in.UserID)
	})
	if err != nil {
		return dto.DaySheet{}, err
	}
	return uc.Day(ctx, in.Actor, in.Date)
}

// checkContractors: ทุกคนต้องมีอยู่; คนที่ยังไม่มีลงงานวันนี้ต้อง active (คนที่ปิดใช้งานภายหลังคงรายการเดิมไว้ได้)
func (uc *TimesheetUseCases) checkContractors(ctx context.Context, in dto.DaySheetInput, sheet *entities.DaySheet) error {
	ids := sheet.ContractorIDs()
	found, err := uc.contractors.States(ctx, in.CompanyID, ids)
	if err != nil {
		return err
	}
	current, err := uc.logs.DaySheet(ctx, in.CompanyID, in.Date)
	if err != nil {
		return err
	}
	had := map[string]bool{}
	for _, r := range current {
		if r.Entry != nil {
			had[r.Contractor.ID] = true
		}
	}
	for _, id := range ids {
		c, ok := found[id]
		if !ok {
			return wrap(domain.ErrContractorNotFound, id.String())
		}
		if c.Status != vo.StatusActive && !had[id.String()] {
			return wrap(domain.ErrContractorInactive, c.Code)
		}
	}
	return nil
}

// Calendar: ลงงานของช่วงวันที่ (≤ 31 วัน) รายคน — query 2 + organization 1
func (uc *TimesheetUseCases) Calendar(ctx context.Context, a dto.Actor, q dto.CalendarQuery) (dto.Calendar, error) {
	return read(ctx, uc.base, a, vo.PermTimesheetRead, func() (dto.Calendar, error) {
		if err := vo.CheckRange(q.From, q.To); err != nil {
			return dto.Calendar{}, err
		}
		rows, err := uc.logs.Calendar(ctx, a.CompanyID, q)
		if err != nil {
			return dto.Calendar{}, err
		}
		locked, err := uc.runs.Locked(ctx, a.CompanyID, q.From, q.To)
		if err != nil {
			return dto.Calendar{}, err
		}
		out := dto.Calendar{From: q.From, To: q.To, Rows: rows, Locked: locked}
		var refs []*dto.Ref
		for i := range out.Rows {
			for j := range out.Rows[i].Days {
				refs = append(refs, out.Rows[i].Days[j].Project)
			}
		}
		return out, uc.projectRefs(ctx, a.CompanyID, refs)
	})
}

// ---------- งานเหมา ----------

type JobUseCases struct{ base }

func (uc *JobUseCases) List(ctx context.Context, a dto.Actor, f dto.JobFilter) (listing.Result[dto.Job], error) {
	return read(ctx, uc.base, a, vo.PermTimesheetRead, func() (listing.Result[dto.Job], error) {
		res, err := uc.jobs.List(ctx, a.CompanyID, f)
		if err != nil {
			return res, err
		}
		return res, uc.fill(ctx, a.CompanyID, res.Items)
	})
}

func (uc *JobUseCases) Get(ctx context.Context, a dto.Actor, id vo.JobID) (dto.Job, error) {
	return read(ctx, uc.base, a, vo.PermTimesheetRead, func() (dto.Job, error) {
		j, err := uc.jobs.Get(ctx, a.CompanyID, id)
		if err != nil {
			return j, err
		}
		items := []dto.Job{j}
		err = uc.fill(ctx, a.CompanyID, items)
		return items[0], err
	})
}

// fill เติมชื่อโครงการ + สถานะล็อก (รอบอนุมัติแล้ว) — organization 1 + query 1
func (uc *JobUseCases) fill(ctx context.Context, companyID vo.CompanyID, items []dto.Job) error {
	if len(items) == 0 {
		return nil
	}
	refs := make([]*dto.Ref, len(items))
	from, to := items[0].Date, items[0].Date
	for i := range items {
		refs[i] = &items[i].Project
		if items[i].Date.Before(from) {
			from = items[i].Date
		}
		if items[i].Date.After(to) {
			to = items[i].Date
		}
	}
	if err := uc.projectRefs(ctx, companyID, refs); err != nil {
		return err
	}
	locked, err := uc.runs.Locked(ctx, companyID, from, to)
	if err != nil {
		return err
	}
	for i := range items {
		for _, l := range locked {
			if !items[i].Date.Before(l.Start) && !items[i].Date.After(l.End) {
				items[i].Locked = true
			}
		}
	}
	return nil
}

func (uc *JobUseCases) Create(ctx context.Context, in dto.JobInput) (dto.Job, error) {
	var id vo.JobID
	err := uc.writeWith(ctx, in.Actor, vo.PermTimesheetManage, func(ctx context.Context, dec int) error {
		j, err := entities.NewJob(in.CompanyID, in.Data, dec)
		if err != nil {
			return err
		}
		if err := uc.check(ctx, in.CompanyID, in.Data, nil); err != nil {
			return err
		}
		id = j.ID()
		return uc.jobs.Create(ctx, j)
	})
	if err != nil {
		return dto.Job{}, err
	}
	return uc.Get(ctx, in.Actor, id)
}

func (uc *JobUseCases) Update(ctx context.Context, in dto.JobInput, id vo.JobID) (dto.Job, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermTimesheetManage, func(ctx context.Context, dec int) error {
		j, err := uc.jobs.FindForUpdate(ctx, in.CompanyID, id)
		if err != nil {
			return err
		}
		old := j.State()
		if err := j.Update(in.Data, dec); err != nil {
			return err
		}
		if err := uc.check(ctx, in.CompanyID, in.Data, &old); err != nil {
			return err
		}
		return uc.jobs.Update(ctx, j)
	})
	if err != nil {
		return dto.Job{}, err
	}
	return uc.Get(ctx, in.Actor, id)
}

func (uc *JobUseCases) Delete(ctx context.Context, a dto.Actor, id vo.JobID) error {
	return uc.writeWith(ctx, a, vo.PermTimesheetManage, func(ctx context.Context, _ int) error {
		j, err := uc.jobs.FindForUpdate(ctx, a.CompanyID, id)
		if err != nil {
			return err
		}
		d := j.State().Date
		if err := uc.unlockedDates(ctx, a.CompanyID, d, d); err != nil {
			return err
		}
		return uc.jobs.Delete(ctx, a.CompanyID, id)
	})
}

// check: รอบของวันที่ (เดิม + ใหม่) ยังไม่อนุมัติ, โครงการใช้ได้ ณ วันที่, ผู้รับเหมามีอยู่ (เปลี่ยนคน / สร้างใหม่ = ต้อง active)
func (uc *JobUseCases) check(ctx context.Context, companyID vo.CompanyID, d entities.JobData, old *entities.JobState) error {
	from, to := d.Date, d.Date
	if old != nil {
		if old.Date.Before(from) {
			from = old.Date
		}
		if old.Date.After(to) {
			to = old.Date
		}
	}
	if err := uc.unlockedDates(ctx, companyID, from, to); err != nil {
		return err
	}
	if _, err := uc.usableProjects(ctx, companyID, map[vo.ProjectSiteID][]time.Time{d.ProjectSiteID: {d.Date}}); err != nil {
		return err
	}
	found, err := uc.contractors.States(ctx, companyID, []vo.ContractorID{d.ContractorID})
	if err != nil {
		return err
	}
	c, ok := found[d.ContractorID]
	if !ok {
		return wrap(domain.ErrContractorNotFound, d.ContractorID.String())
	}
	if c.Status != vo.StatusActive && (old == nil || old.ContractorID != d.ContractorID) {
		return wrap(domain.ErrContractorInactive, c.Code)
	}
	return nil
}

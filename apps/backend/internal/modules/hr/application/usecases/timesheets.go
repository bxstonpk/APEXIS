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

// Get: ลงงานของโครงการในช่วง + วันที่ลงโครงการอื่น + รอบที่อนุมัติแล้ว — query 2 + organization 1
func (uc *TimesheetUseCases) Get(ctx context.Context, a dto.Actor, q dto.TimesheetQuery) (dto.Timesheet, error) {
	return read(ctx, uc.base, a, vo.PermTimesheetRead, func() (dto.Timesheet, error) {
		if err := vo.CheckRange(q.From, q.To); err != nil {
			return dto.Timesheet{}, err
		}
		entries, elsewhere, err := uc.logs.Timesheet(ctx, a.CompanyID, q)
		if err != nil {
			return dto.Timesheet{}, err
		}
		locked, err := uc.runs.Locked(ctx, a.CompanyID, q.From, q.To)
		if err != nil {
			return dto.Timesheet{}, err
		}
		out := dto.Timesheet{Project: dto.Ref{ID: q.ProjectSiteID.String()}, From: q.From, To: q.To,
			Entries: entries, Elsewhere: elsewhere, Locked: locked}
		refs := []*dto.Ref{&out.Project}
		for i := range out.Entries {
			refs = append(refs, &out.Entries[i].Project)
		}
		for i := range out.Elsewhere {
			refs = append(refs, &out.Elsewhere[i].Project)
		}
		if err := uc.projectRefs(ctx, a.CompanyID, refs); err != nil {
			return out, err
		}
		if out.Project.Code == "" {
			return out, wrap(domain.ErrProjectNotFound, q.ProjectSiteID.String())
		}
		return out, nil
	})
}

// Save แทนที่ลงงานของโครงการในช่วงวันที่ทั้งหมดใน transaction เดียว:
// ตรวจรูปแบบ -> lock รอบ + รอบต้องยังไม่อนุมัติ -> โครงการใช้ได้ -> ผู้รับเหมา (คนที่เพิ่มใหม่ต้อง active)
// -> 1 คน 1 วัน 1 โครงการ (ตรวจก่อนเพื่อบอกวันที่ที่ชน; unique index ใน DB เป็นผู้ตัดสินสุดท้าย) -> ลบ + เพิ่ม
func (uc *TimesheetUseCases) Save(ctx context.Context, in dto.TimesheetInput) (dto.Timesheet, error) {
	var ids []vo.ContractorID
	err := uc.writeWith(ctx, in.Actor, vo.PermTimesheetManage, func(ctx context.Context, _ int) error {
		ts, err := entities.NewTimesheet(in.ProjectSiteID, in.From, in.To, in.Entries)
		if err != nil {
			return err
		}
		if err := uc.unlockedDates(ctx, in.CompanyID, in.From, in.To); err != nil {
			return err
		}
		dates := map[vo.ProjectSiteID][]time.Time{in.ProjectSiteID: nil}
		for _, e := range ts.Entries {
			dates[in.ProjectSiteID] = append(dates[in.ProjectSiteID], e.Date)
		}
		if _, err := uc.usableProjects(ctx, in.CompanyID, dates); err != nil {
			return err
		}
		ids = ts.ContractorIDs()
		if err := uc.checkContractors(ctx, in, ts, ids); err != nil {
			return err
		}
		conflicts, err := uc.logs.Conflicts(ctx, in.CompanyID, ts)
		if err != nil {
			return err
		}
		if len(conflicts) > 0 {
			return wrap(domain.ErrOtherProjectSameDay, uc.contractorCode(ctx, in.CompanyID, conflicts[0].ContractorID)+" "+conflicts[0].Date.Format(time.DateOnly))
		}
		return uc.logs.Replace(ctx, in.CompanyID, ts, in.UserID)
	})
	if err != nil {
		return dto.Timesheet{}, err
	}
	return uc.Get(ctx, in.Actor, dto.TimesheetQuery{ProjectSiteID: in.ProjectSiteID, From: in.From, To: in.To, ContractorIDs: ids})
}

// checkContractors: ทุกคนต้องมีอยู่; คนที่ไม่ได้ลงโครงการนี้ในช่วงเดิมต้อง active (คนที่ปิดใช้งานภายหลังยังคงลงงานเดิมไว้ได้)
func (uc *TimesheetUseCases) checkContractors(ctx context.Context, in dto.TimesheetInput, ts *entities.Timesheet, ids []vo.ContractorID) error {
	found, err := uc.contractors.States(ctx, in.CompanyID, ids)
	if err != nil {
		return err
	}
	current, _, err := uc.logs.Timesheet(ctx, in.CompanyID, dto.TimesheetQuery{ProjectSiteID: in.ProjectSiteID, From: in.From, To: in.To})
	if err != nil {
		return err
	}
	had := map[string]bool{}
	for _, e := range current {
		had[e.Contractor.ID] = true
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

func (uc *TimesheetUseCases) contractorCode(ctx context.Context, companyID vo.CompanyID, id vo.ContractorID) string {
	found, err := uc.contractors.States(ctx, companyID, []vo.ContractorID{id})
	if c, ok := found[id]; err == nil && ok {
		return c.Code
	}
	return id.String()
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

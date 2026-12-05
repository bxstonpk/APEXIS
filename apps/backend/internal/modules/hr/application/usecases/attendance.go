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

// AttendanceUseCases คือลงเวลาเข้า-ออก / OT รายวัน + การลา + ประเภทลา
type AttendanceUseCases struct{ base }

func (b base) payrollSettings(ctx context.Context, companyID vo.CompanyID) (entities.PayrollSettings, error) {
	s, ok, err := b.paySettings.Get(ctx, companyID)
	if !ok && err == nil {
		s = entities.DefaultPayrollSettings()
	}
	return s, err
}

// ---------- ลงเวลา ----------

// TimeSheet: พนักงานที่ใช้งานอยู่ ณ วันนั้น + เวลา / OT + ประเภทลาของวัน — query 3 (พนักงาน, เวลา, ลา) + ล็อก 1
func (uc *AttendanceUseCases) TimeSheet(ctx context.Context, a dto.Actor, date time.Time) (dto.TimeSheet, error) {
	return read(ctx, uc.base, a, vo.PermAttendanceRead, func() (dto.TimeSheet, error) {
		if !vo.IsDateOnly(date) {
			return dto.TimeSheet{}, domain.ErrInvalidDate
		}
		s, err := uc.payrollSettings(ctx, a.CompanyID)
		if err != nil {
			return dto.TimeSheet{}, err
		}
		records, err := uc.times.OnDate(ctx, a.CompanyID, date)
		if err != nil {
			return dto.TimeSheet{}, err
		}
		include := make([]vo.EmployeeID, 0, len(records))
		for id := range records {
			include = append(include, id)
		}
		emps, err := uc.employees.Working(ctx, a.CompanyID, date, include)
		if err != nil {
			return dto.TimeSheet{}, err
		}
		leaves, err := uc.leaves.OnDate(ctx, a.CompanyID, date)
		if err != nil {
			return dto.TimeSheet{}, err
		}
		types, err := uc.leaveTypes.All(ctx, a.CompanyID)
		if err != nil {
			return dto.TimeSheet{}, err
		}
		typeRef := map[vo.LeaveTypeID]dto.Ref{}
		for _, t := range types {
			typeRef[t.ID] = dto.Ref{ID: t.ID.String(), Code: t.Code, Name: t.Name}
		}
		ids := make([]vo.EmployeeID, len(emps))
		out := dto.TimeSheet{Date: date, WorkStart: s.WorkStart, Rows: make([]dto.TimeRow, len(emps))}
		for i, e := range emps {
			ids[i] = e.ID
			row := dto.TimeRow{Employee: dto.Ref{ID: e.ID.String(), Code: e.Code, Name: e.FullName()}, Status: e.Status}
			if r, ok := records[e.ID]; ok {
				row.Entry = &dto.TimeEntry{CheckIn: r.CheckIn, CheckOut: r.CheckOut, LateMinutes: r.LateMinutes, OtHours: r.OtHours,
					OtMultiplier: r.OtMultiplier, Note: r.Note}
			}
			if t, ok := leaves[e.ID]; ok {
				ref := typeRef[t]
				row.Leave = &ref
			}
			out.Rows[i] = row
		}
		locked, err := uc.payrolls.Locked(ctx, a.CompanyID, ids, date, date)
		out.Locked = len(locked) > 0 && len(locked) == len(ids)
		return out, err
	})
}

// SaveTimeSheet แทนที่ลงเวลาทั้งวัน: ตรวจรูปแบบ (คิดสายจากเวลาเข้างาน) -> lock งวด + พนักงานที่มีใบเงินเดือนอนุมัติแล้วแก้ไม่ได้ -> ลบ + เพิ่ม
func (uc *AttendanceUseCases) SaveTimeSheet(ctx context.Context, in dto.TimeSheetInput) (dto.TimeSheet, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermAttendanceManage, func(ctx context.Context, _ int) error {
		s, err := uc.payrollSettings(ctx, in.CompanyID)
		if err != nil {
			return err
		}
		sheet, err := entities.NewTimeSheet(in.Date, in.Entries, s.WorkStart)
		if err != nil {
			return err
		}
		current, err := uc.times.OnDate(ctx, in.CompanyID, in.Date)
		if err != nil {
			return err
		}
		ids := make([]vo.EmployeeID, 0, len(sheet.Entries)+len(current))
		for _, e := range sheet.Entries {
			ids = append(ids, e.EmployeeID)
		}
		for id := range current {
			ids = append(ids, id)
		}
		found, err := uc.employees.States(ctx, in.CompanyID, ids)
		if err != nil {
			return err
		}
		for _, e := range sheet.Entries {
			if _, ok := found[e.EmployeeID]; !ok {
				return wrap(domain.ErrEmployeeNotFound, e.EmployeeID.String())
			}
		}
		if err := uc.unlockedEmployeeDates(ctx, in.CompanyID, ids, in.Date, in.Date); err != nil {
			return err
		}
		return uc.times.Replace(ctx, in.CompanyID, sheet, in.UserID)
	})
	if err != nil {
		return dto.TimeSheet{}, err
	}
	return uc.TimeSheet(ctx, in.Actor, in.Date)
}

// ---------- การลา ----------

func (uc *AttendanceUseCases) Leaves(ctx context.Context, a dto.Actor, f dto.LeaveFilter) (listing.Result[dto.Leave], error) {
	return read(ctx, uc.base, a, vo.PermAttendanceRead, func() (listing.Result[dto.Leave], error) { return uc.leaves.List(ctx, a.CompanyID, f) })
}

func (uc *AttendanceUseCases) Leave(ctx context.Context, a dto.Actor, id vo.LeaveID) (dto.Leave, error) {
	return read(ctx, uc.base, a, vo.PermAttendanceRead, func() (dto.Leave, error) { return uc.leaves.Get(ctx, a.CompanyID, id) })
}

// checkLeave: พนักงานมีอยู่ (บันทึกใหม่ต้องใช้งานอยู่), ประเภทลาใช้งานอยู่, ไม่ซ้อนการลาอื่น, งวดเงินเดือนยังไม่อนุมัติ
func (uc *AttendanceUseCases) checkLeave(ctx context.Context, l entities.LeaveState, old *entities.LeaveState) error {
	if err := l.Validate(); err != nil {
		return err
	}
	found, err := uc.employees.States(ctx, l.CompanyID, []vo.EmployeeID{l.EmployeeID})
	if err != nil {
		return err
	}
	e, ok := found[l.EmployeeID]
	if !ok {
		return wrap(domain.ErrEmployeeNotFound, l.EmployeeID.String())
	}
	if old == nil && e.Status != vo.StatusActive {
		return wrap(domain.ErrEmployeeInactive, e.Code)
	}
	t, err := uc.leaveTypes.Find(ctx, l.CompanyID, l.TypeID)
	if err != nil {
		return err
	}
	if t.Status != vo.StatusActive && (old == nil || old.TypeID != l.TypeID) {
		return wrap(domain.ErrLeaveTypeNotFound, t.Code)
	}
	var except *vo.LeaveID
	from, to := l.From, l.To
	if old != nil {
		except = &old.ID
		if old.From.Before(from) {
			from = old.From
		}
		if old.To.After(to) {
			to = old.To
		}
	}
	overlap, err := uc.leaves.Overlaps(ctx, l.CompanyID, l.EmployeeID, l.From, l.To, except)
	if err != nil {
		return err
	}
	if overlap {
		return wrap(domain.ErrLeaveOverlap, e.Code)
	}
	return uc.unlockedEmployeeDates(ctx, l.CompanyID, []vo.EmployeeID{l.EmployeeID}, from, to)
}

func (uc *AttendanceUseCases) CreateLeave(ctx context.Context, in dto.LeaveInput) (dto.Leave, error) {
	l := in.Data
	l.ID, l.CompanyID, l.CreatedBy = vo.NewID[vo.LeaveID](), in.CompanyID, in.UserID
	err := uc.writeWith(ctx, in.Actor, vo.PermAttendanceManage, func(ctx context.Context, _ int) error {
		if err := uc.checkLeave(ctx, l, nil); err != nil {
			return err
		}
		return uc.leaves.Create(ctx, l)
	})
	if err != nil {
		return dto.Leave{}, err
	}
	return uc.leaves.Get(ctx, in.CompanyID, l.ID)
}

func (uc *AttendanceUseCases) UpdateLeave(ctx context.Context, in dto.LeaveInput, id vo.LeaveID) (dto.Leave, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermAttendanceManage, func(ctx context.Context, _ int) error {
		old, err := uc.leaves.FindForUpdate(ctx, in.CompanyID, id)
		if err != nil {
			return err
		}
		if old.CancelledAt != nil {
			return domain.ErrAlreadyCancelled
		}
		l := in.Data
		l.ID, l.CompanyID, l.CreatedBy = old.ID, old.CompanyID, old.CreatedBy
		if err := uc.checkLeave(ctx, l, &old); err != nil {
			return err
		}
		return uc.leaves.Update(ctx, l)
	})
	if err != nil {
		return dto.Leave{}, err
	}
	return uc.leaves.Get(ctx, in.CompanyID, id)
}

// CancelLeave: งวดเงินเดือนของช่วงลายังไม่อนุมัติ
func (uc *AttendanceUseCases) CancelLeave(ctx context.Context, a dto.Actor, id vo.LeaveID) (dto.Leave, error) {
	err := uc.writeWith(ctx, a, vo.PermAttendanceManage, func(ctx context.Context, _ int) error {
		l, err := uc.leaves.FindForUpdate(ctx, a.CompanyID, id)
		if err != nil {
			return err
		}
		if l.CancelledAt != nil {
			return domain.ErrAlreadyCancelled
		}
		if err := uc.unlockedEmployeeDates(ctx, a.CompanyID, []vo.EmployeeID{l.EmployeeID}, l.From, l.To); err != nil {
			return err
		}
		now := uc.now()
		l.CancelledAt = &now
		return uc.leaves.Update(ctx, l)
	})
	if err != nil {
		return dto.Leave{}, err
	}
	return uc.leaves.Get(ctx, a.CompanyID, id)
}

// ---------- ประเภทลา ----------

func leaveTypeView(t entities.LeaveTypeState) dto.LeaveType {
	return dto.LeaveType{ID: t.ID.String(), Code: t.Code, Name: t.Name, Paid: t.Paid, Quota: t.Quota, Status: t.Status}
}

func (uc *AttendanceUseCases) LeaveTypes(ctx context.Context, a dto.Actor) ([]dto.LeaveType, error) {
	return read(ctx, uc.base, a, vo.PermAttendanceRead, func() ([]dto.LeaveType, error) {
		rows, err := uc.leaveTypes.All(ctx, a.CompanyID)
		out := make([]dto.LeaveType, len(rows))
		for i, t := range rows {
			out[i] = leaveTypeView(t)
		}
		return out, err
	})
}

func (uc *AttendanceUseCases) SaveLeaveType(ctx context.Context, in dto.LeaveTypeInput, id *vo.LeaveTypeID) (dto.LeaveType, error) {
	t := in.Data
	t.CompanyID = in.CompanyID
	err := uc.writeWith(ctx, in.Actor, vo.PermSettingsManage, func(ctx context.Context, _ int) error {
		if err := t.Validate(); err != nil {
			return err
		}
		if id == nil {
			t.ID = vo.NewID[vo.LeaveTypeID]()
			return uc.leaveTypes.Create(ctx, t)
		}
		if _, err := uc.leaveTypes.Find(ctx, in.CompanyID, *id); err != nil {
			return err
		}
		t.ID = *id
		return uc.leaveTypes.Update(ctx, t)
	})
	return leaveTypeView(t), err
}

func (uc *AttendanceUseCases) DeleteLeaveType(ctx context.Context, a dto.Actor, id vo.LeaveTypeID) error {
	return uc.writeWith(ctx, a, vo.PermSettingsManage, func(ctx context.Context, _ int) error { return uc.leaveTypes.Delete(ctx, a.CompanyID, id) })
}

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

// EmployeeUseCases คือพนักงานประจำ + ประวัติเงินเดือน + ค่าลดหย่อน (ล.ย.01)
type EmployeeUseCases struct{ base }

// departmentRefs เติมรหัส / ชื่อแผนก (Ref.ID) จาก organization — 1 call ต่อ request
func (b base) departmentRefs(ctx context.Context, companyID vo.CompanyID, refs []*dto.Ref) error {
	var ids []vo.DepartmentID
	seen := map[vo.DepartmentID]bool{}
	for _, r := range refs {
		if r == nil {
			continue
		}
		if id, err := vo.ParseID[vo.DepartmentID](r.ID); err == nil && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	found, err := b.org.Departments(ctx, companyID, ids)
	if err != nil {
		return err
	}
	for _, r := range refs {
		if r == nil {
			continue
		}
		if id, err := vo.ParseID[vo.DepartmentID](r.ID); err == nil {
			if d, ok := found[id]; ok {
				r.Code, r.Name = d.Code, d.Name
			}
		}
	}
	return nil
}

func (uc *EmployeeUseCases) List(ctx context.Context, a dto.Actor, f dto.EmployeeFilter) (listing.Result[dto.Employee], error) {
	return read(ctx, uc.base, a, vo.PermEmployeeRead, func() (listing.Result[dto.Employee], error) {
		res, err := uc.employees.List(ctx, a.CompanyID, f)
		if err != nil {
			return res, err
		}
		refs := make([]*dto.Ref, len(res.Items))
		for i := range res.Items {
			refs[i] = res.Items[i].Department
		}
		return res, uc.departmentRefs(ctx, a.CompanyID, refs)
	})
}

func (uc *EmployeeUseCases) Get(ctx context.Context, a dto.Actor, id vo.EmployeeID) (dto.Employee, error) {
	return read(ctx, uc.base, a, vo.PermEmployeeRead, func() (dto.Employee, error) {
		e, err := uc.employees.Get(ctx, a.CompanyID, id)
		if err != nil {
			return e, err
		}
		return e, uc.departmentRefs(ctx, a.CompanyID, []*dto.Ref{e.Department})
	})
}

func (uc *EmployeeUseCases) checkDepartment(ctx context.Context, companyID vo.CompanyID, id *vo.DepartmentID) error {
	if id == nil {
		return nil
	}
	found, err := uc.org.Departments(ctx, companyID, []vo.DepartmentID{*id})
	if err != nil {
		return err
	}
	if _, ok := found[*id]; !ok {
		return wrap(domain.ErrDepartmentNotFound, id.String())
	}
	return nil
}

// Create: รหัส / เลขบัตรประชาชนซ้ำ = 409 (unique index); แผนกต้องมีอยู่
func (uc *EmployeeUseCases) Create(ctx context.Context, in dto.EmployeeInput) (dto.Employee, error) {
	var id vo.EmployeeID
	err := uc.writeWith(ctx, in.Actor, vo.PermEmployeeManage, func(ctx context.Context, _ int) error {
		e, err := entities.NewEmployee(in.CompanyID, in.Data)
		if err != nil {
			return err
		}
		if err := uc.checkDepartment(ctx, in.CompanyID, in.Data.DepartmentID); err != nil {
			return err
		}
		id = e.ID()
		return uc.employees.Create(ctx, e)
	})
	if err != nil {
		return dto.Employee{}, err
	}
	return uc.Get(ctx, in.Actor, id)
}

func (uc *EmployeeUseCases) Update(ctx context.Context, in dto.EmployeeInput, id vo.EmployeeID) (dto.Employee, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermEmployeeManage, func(ctx context.Context, _ int) error {
		e, err := uc.employees.FindForUpdate(ctx, in.CompanyID, id)
		if err != nil {
			return err
		}
		if err := e.Update(in.Data); err != nil {
			return err
		}
		if err := uc.checkDepartment(ctx, in.CompanyID, in.Data.DepartmentID); err != nil {
			return err
		}
		return uc.employees.Update(ctx, e)
	})
	if err != nil {
		return dto.Employee{}, err
	}
	return uc.Get(ctx, in.Actor, id)
}

// ---------- เงินเดือน ----------

func (uc *EmployeeUseCases) Salaries(ctx context.Context, a dto.Actor, id vo.EmployeeID) ([]dto.Salary, error) {
	return read(ctx, uc.base, a, vo.PermEmployeeRead, func() ([]dto.Salary, error) { return uc.salaries.List(ctx, a.CompanyID, id) })
}

// CreateSalary: วันที่มีผลซ้ำ = 409; งวดที่อนุมัติแล้วแช่ยอดไว้ไม่กระทบ
func (uc *EmployeeUseCases) CreateSalary(ctx context.Context, in dto.SalaryInput) ([]dto.Salary, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermEmployeeManage, func(ctx context.Context, dec int) error {
		if _, err := uc.employees.FindForUpdate(ctx, in.CompanyID, in.EmployeeID); err != nil {
			return err
		}
		s, err := entities.NewSalary(in.CompanyID, in.EmployeeID, in.EffectiveFrom, in.Amount, in.Note, dec)
		if err != nil {
			return err
		}
		return uc.salaries.Create(ctx, s)
	})
	if err != nil {
		return nil, err
	}
	return uc.Salaries(ctx, in.Actor, in.EmployeeID)
}

func (uc *EmployeeUseCases) UpdateSalary(ctx context.Context, in dto.SalaryInput, id vo.RateID) ([]dto.Salary, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermEmployeeManage, func(ctx context.Context, dec int) error {
		s, err := uc.salaries.Find(ctx, in.CompanyID, in.EmployeeID, id)
		if err != nil {
			return err
		}
		s.EffectiveFrom, s.Amount = in.EffectiveFrom, in.Amount
		if err := s.Validate(in.Note, dec); err != nil {
			return err
		}
		return uc.salaries.Update(ctx, s)
	})
	if err != nil {
		return nil, err
	}
	return uc.Salaries(ctx, in.Actor, in.EmployeeID)
}

func (uc *EmployeeUseCases) DeleteSalary(ctx context.Context, a dto.Actor, employeeID vo.EmployeeID, id vo.RateID) error {
	return uc.writeWith(ctx, a, vo.PermEmployeeManage, func(ctx context.Context, _ int) error {
		return uc.salaries.Delete(ctx, a.CompanyID, employeeID, id)
	})
}

// ---------- ค่าลดหย่อน ----------

func (uc *EmployeeUseCases) Allowance(ctx context.Context, a dto.Actor, id vo.EmployeeID, year int) (entities.TaxAllowance, error) {
	return read(ctx, uc.base, a, vo.PermEmployeeRead, func() (entities.TaxAllowance, error) {
		if _, err := uc.employees.Get(ctx, a.CompanyID, id); err != nil {
			return entities.TaxAllowance{}, err
		}
		return uc.allowances.Get(ctx, a.CompanyID, id, year)
	})
}

func (uc *EmployeeUseCases) SaveAllowance(ctx context.Context, in dto.AllowanceInput) (entities.TaxAllowance, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermEmployeeManage, func(ctx context.Context, _ int) error {
		if err := in.Allowance.Validate(); err != nil {
			return err
		}
		if _, err := uc.employees.FindForUpdate(ctx, in.CompanyID, in.EmployeeID); err != nil {
			return err
		}
		return uc.allowances.Save(ctx, in.CompanyID, in.EmployeeID, in.Allowance)
	})
	if err != nil {
		return entities.TaxAllowance{}, err
	}
	return uc.Allowance(ctx, in.Actor, in.EmployeeID, in.Allowance.Year)
}

// unlockedEmployeeDates: lock งวดเงินเดือนของช่วงวันที่ แล้วตรวจว่าพนักงานยังไม่มีใบเงินเดือนที่อนุมัติแล้วในช่วงนั้น
func (b base) unlockedEmployeeDates(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, from, to time.Time) error {
	for _, sch := range vo.PaySchedules {
		for d := entities.PayrollPeriodOf(sch, from); !d.From.After(to); d = entities.PayrollPeriodOf(sch, d.To.AddDate(0, 0, 1)) {
			if err := b.payrolls.Lock(ctx, companyID, sch, d.From); err != nil {
				return err
			}
		}
	}
	locked, err := b.payrolls.Locked(ctx, companyID, ids, from, to)
	if err != nil {
		return err
	}
	for _, no := range locked {
		return wrap(domain.ErrPayrollLocked, no)
	}
	return nil
}

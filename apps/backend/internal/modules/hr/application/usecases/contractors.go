package usecases

import (
	"context"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/domain/entities"
	domain "apexis/backend/internal/modules/hr/domain/errors"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

type ContractorUseCases struct{ base }

func (uc *ContractorUseCases) List(ctx context.Context, a dto.Actor, f dto.ContractorFilter) (listing.Result[dto.Contractor], error) {
	return read(ctx, uc.base, a, vo.PermContractorRead, func() (listing.Result[dto.Contractor], error) {
		return uc.contractors.List(ctx, a.CompanyID, f)
	})
}

func (uc *ContractorUseCases) Get(ctx context.Context, a dto.Actor, id vo.ContractorID) (dto.Contractor, error) {
	return read(ctx, uc.base, a, vo.PermContractorRead, func() (dto.Contractor, error) {
		return uc.contractors.Get(ctx, a.CompanyID, id)
	})
}

// Create: รหัส / เลขผู้เสียภาษีซ้ำ = 409 (unique index — ไม่ตรวจก่อนเพื่อลด query, DB เป็นผู้ตัดสิน)
func (uc *ContractorUseCases) Create(ctx context.Context, in dto.ContractorInput) (dto.Contractor, error) {
	var id vo.ContractorID
	err := uc.writeWith(ctx, in.Actor, vo.PermContractorManage, func(ctx context.Context, _ int) error {
		c, err := entities.NewContractor(in.CompanyID, in.Data)
		if err != nil {
			return err
		}
		id = c.ID()
		return uc.contractors.Create(ctx, c)
	})
	if err != nil {
		return dto.Contractor{}, err
	}
	return uc.contractors.Get(ctx, in.CompanyID, id)
}

func (uc *ContractorUseCases) Update(ctx context.Context, in dto.ContractorInput, id vo.ContractorID) (dto.Contractor, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermContractorManage, func(ctx context.Context, _ int) error {
		c, err := uc.contractors.FindForUpdate(ctx, in.CompanyID, id)
		if err != nil {
			return err
		}
		if err := c.Update(in.Data); err != nil {
			return err
		}
		return uc.contractors.Update(ctx, c)
	})
	if err != nil {
		return dto.Contractor{}, err
	}
	return uc.contractors.Get(ctx, in.CompanyID, id)
}

// ---------- อัตราค่าจ้าง ----------

// Rates: อัตราทั้งหมดของผู้รับเหมา (ใหม่สุดก่อน) — query 1 + organization 1 (ชื่อโครงการ)
func (uc *ContractorUseCases) Rates(ctx context.Context, a dto.Actor, contractorID vo.ContractorID) ([]dto.Rate, error) {
	return read(ctx, uc.base, a, vo.PermContractorRead, func() ([]dto.Rate, error) {
		rows, err := uc.rates.List(ctx, a.CompanyID, contractorID)
		if err != nil {
			return nil, err
		}
		refs := make([]*dto.Ref, 0, len(rows))
		for i := range rows {
			refs = append(refs, rows[i].Project)
		}
		return rows, uc.projectRefs(ctx, a.CompanyID, refs)
	})
}

// CreateRate: ผู้รับเหมาต้องมีอยู่ (lock แถว), โครงการ (ถ้าระบุ) ต้องมีอยู่ — สถานะใดก็ได้ (ตั้งอัตราล่วงหน้าได้)
func (uc *ContractorUseCases) CreateRate(ctx context.Context, in dto.RateInput) ([]dto.Rate, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermContractorManage, func(ctx context.Context, dec int) error {
		if err := uc.rateRefs(ctx, in); err != nil {
			return err
		}
		r, err := entities.NewRate(in.CompanyID, in.ContractorID, in.Data, dec)
		if err != nil {
			return err
		}
		return uc.rates.Create(ctx, r)
	})
	if err != nil {
		return nil, err
	}
	return uc.Rates(ctx, in.Actor, in.ContractorID)
}

func (uc *ContractorUseCases) UpdateRate(ctx context.Context, in dto.RateInput, id vo.RateID) ([]dto.Rate, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermContractorManage, func(ctx context.Context, dec int) error {
		if err := uc.rateRefs(ctx, in); err != nil {
			return err
		}
		r, err := uc.rates.Find(ctx, in.CompanyID, in.ContractorID, id)
		if err != nil {
			return err
		}
		if err := r.Update(in.Data, dec); err != nil {
			return err
		}
		return uc.rates.Update(ctx, r)
	})
	if err != nil {
		return nil, err
	}
	return uc.Rates(ctx, in.Actor, in.ContractorID)
}

// DeleteRate: ลบได้เสมอ — ใบที่อนุมัติแล้วแช่ยอดไว้ไม่กระทบ
func (uc *ContractorUseCases) DeleteRate(ctx context.Context, a dto.Actor, contractorID vo.ContractorID, id vo.RateID) error {
	return uc.writeWith(ctx, a, vo.PermContractorManage, func(ctx context.Context, _ int) error {
		return uc.rates.Delete(ctx, a.CompanyID, contractorID, id)
	})
}

func (uc *ContractorUseCases) rateRefs(ctx context.Context, in dto.RateInput) error {
	if _, err := uc.contractors.FindForUpdate(ctx, in.CompanyID, in.ContractorID); err != nil {
		return err
	}
	if in.Data.ProjectSiteID == nil {
		return nil
	}
	found, err := uc.org.Projects(ctx, in.CompanyID, []vo.ProjectSiteID{*in.Data.ProjectSiteID})
	if err != nil {
		return err
	}
	if _, ok := found[*in.Data.ProjectSiteID]; !ok {
		return wrap(domain.ErrProjectNotFound, in.Data.ProjectSiteID.String())
	}
	return nil
}

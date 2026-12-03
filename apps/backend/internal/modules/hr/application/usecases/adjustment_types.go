package usecases

import (
	"context"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/domain/entities"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// AdjustmentTypeUseCases คือประเภทเงินบวก / หัก (ใช้สิทธิ์ค่าตั้ง; อ่านได้ด้วยสิทธิ์ใบสรุปค่าแรงด้วย — หน้าแก้ร่างต้องเลือก)
type AdjustmentTypeUseCases struct{ base }

func (uc *AdjustmentTypeUseCases) List(ctx context.Context, a dto.Actor, f dto.AdjustmentTypeFilter) (listing.Result[dto.AdjustmentType], error) {
	return read(ctx, uc.base, a, vo.PermPayRunRead, func() (listing.Result[dto.AdjustmentType], error) {
		res, err := uc.adjTypes.List(ctx, a.CompanyID, f)
		if err != nil {
			return res, err
		}
		refs := make([]*dto.Ref, len(res.Items))
		for i := range res.Items {
			refs[i] = &res.Items[i].Account
		}
		return res, uc.accountRefs(ctx, a.CompanyID, refs)
	})
}

func (uc *AdjustmentTypeUseCases) Get(ctx context.Context, a dto.Actor, id vo.AdjustmentTypeID) (dto.AdjustmentType, error) {
	return read(ctx, uc.base, a, vo.PermPayRunRead, func() (dto.AdjustmentType, error) {
		t, err := uc.adjTypes.Get(ctx, a.CompanyID, id)
		if err != nil {
			return t, err
		}
		return t, uc.accountRefs(ctx, a.CompanyID, []*dto.Ref{&t.Account})
	})
}

func (uc *AdjustmentTypeUseCases) Create(ctx context.Context, in dto.AdjustmentTypeInput) (dto.AdjustmentType, error) {
	var id vo.AdjustmentTypeID
	err := uc.writeWith(ctx, in.Actor, vo.PermSettingsManage, func(ctx context.Context, _ int) error {
		t, err := entities.NewAdjustmentType(in.CompanyID, in.Data)
		if err != nil {
			return err
		}
		if err := uc.checkAccounts(ctx, in.CompanyID, []vo.AccountID{in.Data.AccountID}); err != nil {
			return err
		}
		id = t.ID()
		return uc.adjTypes.Create(ctx, t)
	})
	if err != nil {
		return dto.AdjustmentType{}, err
	}
	return uc.Get(ctx, in.Actor, id)
}

// Update: เปลี่ยนบัญชีได้ — ใบที่อนุมัติแล้วลงบัญชีไปแล้วไม่กระทบ
func (uc *AdjustmentTypeUseCases) Update(ctx context.Context, in dto.AdjustmentTypeInput, id vo.AdjustmentTypeID) (dto.AdjustmentType, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermSettingsManage, func(ctx context.Context, _ int) error {
		t, err := uc.adjTypes.FindForUpdate(ctx, in.CompanyID, id)
		if err != nil {
			return err
		}
		if err := t.Update(in.Data); err != nil {
			return err
		}
		if err := uc.checkAccounts(ctx, in.CompanyID, []vo.AccountID{in.Data.AccountID}); err != nil {
			return err
		}
		return uc.adjTypes.Update(ctx, t)
	})
	if err != nil {
		return dto.AdjustmentType{}, err
	}
	return uc.Get(ctx, in.Actor, id)
}

// Delete: ถูกใช้ในใบสรุปค่าแรงแล้ว = 409 (FK) — ปิดใช้งานแทน
func (uc *AdjustmentTypeUseCases) Delete(ctx context.Context, a dto.Actor, id vo.AdjustmentTypeID) error {
	return uc.writeWith(ctx, a, vo.PermSettingsManage, func(ctx context.Context, _ int) error {
		return uc.adjTypes.Delete(ctx, a.CompanyID, id)
	})
}

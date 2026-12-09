package usecases

import (
	"context"

	"apexis/backend/internal/modules/assets/application/dto"
	"apexis/backend/internal/modules/assets/domain/entities"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

type CategoryUseCases struct{ base }

func (uc *CategoryUseCases) fillRefs(ctx context.Context, companyID vo.CompanyID, cs []dto.Category) error {
	refs := make([]*dto.Ref, 0, len(cs)*3)
	for i := range cs {
		refs = append(refs, &cs[i].CostAccount, cs[i].AccumAccount, cs[i].ExpenseAccount)
	}
	return uc.accountRefs(ctx, companyID, refs)
}

func (uc *CategoryUseCases) Get(ctx context.Context, a dto.Actor, id vo.CategoryID) (dto.Category, error) {
	return read(ctx, uc.base, a, vo.PermAssetRead, func() (dto.Category, error) {
		c, err := uc.categories.Get(ctx, a.CompanyID, id)
		if err != nil {
			return c, err
		}
		out := []dto.Category{c}
		return out[0], uc.fillRefs(ctx, a.CompanyID, out)
	})
}

// List — หน้า 1 query (+COUNT OVER) + ชื่อบัญชี 1 query
func (uc *CategoryUseCases) List(ctx context.Context, a dto.Actor, f dto.CategoryFilter) (listing.Result[dto.Category], error) {
	return read(ctx, uc.base, a, vo.PermAssetRead, func() (listing.Result[dto.Category], error) {
		res, err := uc.categories.List(ctx, a.CompanyID, f)
		if err != nil {
			return res, err
		}
		return res, uc.fillRefs(ctx, a.CompanyID, res.Items)
	})
}

func (uc *CategoryUseCases) Create(ctx context.Context, in dto.CategoryInput) (dto.Category, error) {
	var id vo.CategoryID
	err := uc.writeWith(ctx, in.Actor, vo.PermSettingsManage, func(ctx context.Context, _ int) error {
		c, err := entities.NewCategory(in.CompanyID, in.Data)
		if err != nil {
			return err
		}
		if err := uc.checkAccounts(ctx, in.CompanyID, c.AccountIDs()); err != nil {
			return err
		}
		id = c.ID
		return uc.categories.Create(ctx, c)
	})
	if err != nil {
		return dto.Category{}, err
	}
	return uc.Get(ctx, in.Actor, id)
}

// Update — ทรัพย์สินที่ขึ้นทะเบียนแล้วใช้บัญชีเดิม (คัดลอกไว้ตอนขึ้นทะเบียน)
func (uc *CategoryUseCases) Update(ctx context.Context, in dto.CategoryInput) (dto.Category, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermSettingsManage, func(ctx context.Context, _ int) error {
		c, err := uc.categories.Find(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if err := c.Update(in.Data); err != nil {
			return err
		}
		if err := uc.checkAccounts(ctx, in.CompanyID, c.AccountIDs()); err != nil {
			return err
		}
		return uc.categories.Update(ctx, c)
	})
	if err != nil {
		return dto.Category{}, err
	}
	return uc.Get(ctx, in.Actor, in.ID)
}

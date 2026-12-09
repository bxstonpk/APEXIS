package usecases

import (
	"context"

	"apexis/backend/internal/modules/assets/application/dto"
	"apexis/backend/internal/modules/assets/domain/entities"
	domain "apexis/backend/internal/modules/assets/domain/errors"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
)

// รหัสในผังบัญชีมาตรฐาน (ทุกประเภทธุรกิจ)
const (
	codeJournal      = "GEN"
	codeDisposal     = "6100000000"
	codeLand         = "1206010000"
	codeBuilding     = "1206020000"
	codeEquipment    = "1206030000"
	codeAccumBldg    = "1206050000"
	codeAccumEquip   = "1206060000"
	codeExpenseBldg  = "5311010000"
	codeExpenseEquip = "5311020000"
)

type SettingsUseCases struct{ base }

func (uc *SettingsUseCases) Get(ctx context.Context, a dto.Actor) (dto.Settings, error) {
	return read(ctx, uc.base, a, vo.PermAssetRead, func() (dto.Settings, error) {
		s, err := uc.settings.Get(ctx, a.CompanyID)
		if err != nil {
			return dto.Settings{}, err
		}
		out := dto.Settings{Journal: optRef(s.JournalID), DisposalAccount: optRef(s.DisposalAccountID)}
		if err := uc.journalRefs(ctx, a.CompanyID, []*dto.Ref{out.Journal}); err != nil {
			return out, err
		}
		return out, uc.accountRefs(ctx, a.CompanyID, []*dto.Ref{out.DisposalAccount})
	})
}

func (uc *SettingsUseCases) Update(ctx context.Context, in dto.SettingsInput) (dto.Settings, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermSettingsManage, func(ctx context.Context, _ int) error {
		if id := in.Settings.JournalID; id != nil {
			ok, err := uc.ledger.JournalUsable(ctx, in.CompanyID, *id)
			if err != nil {
				return err
			}
			if !ok {
				return domain.ErrJournalInvalid
			}
		}
		if id := in.Settings.DisposalAccountID; id != nil {
			if err := uc.checkAccounts(ctx, in.CompanyID, []vo.AccountID{*id}); err != nil {
				return err
			}
		}
		if _, err := uc.settings.Lock(ctx, in.CompanyID); err != nil {
			return err
		}
		return uc.settings.Save(ctx, in.CompanyID, in.Settings)
	})
	if err != nil {
		return dto.Settings{}, err
	}
	return uc.Get(ctx, in.Actor)
}

// Provision: ค่าตั้ง + หมวดทรัพย์สินเริ่มต้นจากผังบัญชีมาตรฐาน (ไม่พบในผัง = ไม่ตั้ง)
// เรียกใน transaction ของการสร้างบริษัท (ไม่ตรวจสิทธิ์ — เป็นการตั้งค่าของระบบ)
func (uc *SettingsUseCases) Provision(ctx context.Context, companyID vo.CompanyID) error {
	return uc.tx.WithinTransaction(ctx, func(ctx context.Context) error {
		accounts, err := uc.ledger.AccountsByCode(ctx, companyID, []string{codeDisposal, codeLand, codeBuilding, codeEquipment,
			codeAccumBldg, codeAccumEquip, codeExpenseBldg, codeExpenseEquip})
		if err != nil {
			return err
		}
		journals, err := uc.ledger.JournalsByCode(ctx, companyID, []string{codeJournal})
		if err != nil {
			return err
		}
		if err := uc.settings.Save(ctx, companyID, entities.Settings{JournalID: pick(journals, codeJournal),
			DisposalAccountID: pick(accounts, codeDisposal)}); err != nil {
			return err
		}
		defaults := []struct {
			code, name, cost, accum, expense string
			life                             int
		}{
			{"LAND", "ที่ดิน", codeLand, "", "", 0},
			{"BUILDING", "อาคาร", codeBuilding, codeAccumBldg, codeExpenseBldg, 240},
			{"EQUIPMENT", "อุปกรณ์", codeEquipment, codeAccumEquip, codeExpenseEquip, 60},
		}
		for _, d := range defaults {
			cost := pick(accounts, d.cost)
			if cost == nil {
				continue
			}
			data := entities.CategoryData{Code: d.code, Name: d.name, CostAccountID: *cost, Status: vo.StatusActive}
			if d.life > 0 {
				data.Depreciable, data.AccumAccountID, data.ExpenseAccountID, data.LifeMonths = true, pick(accounts, d.accum), pick(accounts, d.expense), d.life
				if data.AccumAccountID == nil || data.ExpenseAccountID == nil {
					continue
				}
			}
			c, err := entities.NewCategory(companyID, data)
			if err != nil {
				return err
			}
			if err := uc.categories.Create(ctx, c); err != nil {
				return err
			}
		}
		return nil
	})
}

// ProvisionExisting ตั้งค่าเริ่มต้นให้บริษัทที่ยังไม่มีค่าตั้งทรัพย์สิน — บริษัทละ transaction; ทำซ้ำได้
func (uc *SettingsUseCases) ProvisionExisting(ctx context.Context) (int, error) {
	companies, err := uc.settings.Unprovisioned(ctx)
	if err != nil {
		return 0, err
	}
	for _, c := range companies {
		if err := uc.Provision(ctx, c); err != nil {
			return 0, err
		}
	}
	return len(companies), nil
}

// pick คืน id ของรหัส (nil เมื่อไม่พบ)
func pick[T any](found map[string]T, code string) *T {
	if id, ok := found[code]; ok {
		return &id
	}
	return nil
}

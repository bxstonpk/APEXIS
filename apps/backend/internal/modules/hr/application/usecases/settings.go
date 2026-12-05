package usecases

import (
	"context"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/domain/entities"
	domain "apexis/backend/internal/modules/hr/domain/errors"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

type SettingsUseCases struct{ base }

func (uc *SettingsUseCases) Get(ctx context.Context, a dto.Actor) (dto.Settings, error) {
	return read(ctx, uc.base, a, vo.PermSettingsRead, func() (dto.Settings, error) {
		s, err := uc.settings.Get(ctx, a.CompanyID)
		if err != nil {
			return dto.Settings{}, err
		}
		return uc.view(ctx, a.CompanyID, s)
	})
}

// Update แทนที่ค่าตั้งทั้งก้อน — บัญชีต้องลงรายการได้, สมุดรายวันต้องใช้งานได้
func (uc *SettingsUseCases) Update(ctx context.Context, in dto.SettingsInput) (dto.Settings, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermSettingsManage, func(ctx context.Context, _ int) error {
		s := in.Settings
		var ids []vo.AccountID
		for _, id := range []*vo.AccountID{s.LaborAccountID, s.PayableAccountID, s.AdvanceAccountID} {
			if id != nil {
				ids = append(ids, *id)
			}
		}
		if err := uc.checkAccounts(ctx, in.CompanyID, ids); err != nil {
			return err
		}
		if s.JournalID != nil {
			ok, err := uc.ledger.JournalUsable(ctx, in.CompanyID, *s.JournalID)
			if err != nil {
				return err
			}
			if !ok {
				return domain.ErrJournalInvalid
			}
		}
		return uc.settings.Save(ctx, in.CompanyID, s)
	})
	if err != nil {
		return dto.Settings{}, err
	}
	return uc.Get(ctx, in.Actor)
}

func (uc *SettingsUseCases) view(ctx context.Context, companyID vo.CompanyID, s entities.Settings) (dto.Settings, error) {
	var out dto.Settings
	if s.LaborAccountID != nil {
		out.LaborAccount = &dto.Ref{ID: s.LaborAccountID.String()}
	}
	if s.PayableAccountID != nil {
		out.PayableAccount = &dto.Ref{ID: s.PayableAccountID.String()}
	}
	if s.AdvanceAccountID != nil {
		out.AdvanceAccount = &dto.Ref{ID: s.AdvanceAccountID.String()}
	}
	if err := uc.accountRefs(ctx, companyID, []*dto.Ref{out.LaborAccount, out.PayableAccount, out.AdvanceAccount}); err != nil {
		return out, err
	}
	if s.JournalID != nil {
		found, err := uc.ledger.JournalRefs(ctx, companyID, []vo.JournalID{*s.JournalID})
		if err != nil {
			return out, err
		}
		r := found[*s.JournalID]
		out.Journal = &dto.Ref{ID: s.JournalID.String(), Code: r.Code, Name: r.Name}
	}
	return out, nil
}

// รหัสในผังบัญชีมาตรฐาน (ledger) ที่ใช้เป็นค่าตั้ง HR เริ่มต้น — รหัสที่ไม่มีในผังจะไม่ตั้ง
const (
	codeJournal   = "GEN"
	codePayable   = "2102020100" // ค่าใช้จ่ายค้างจ่าย
	codeAdvance   = "1103020300" // เงินทดรองจ่าย
	codeMiscIncom = "4206000000" // รายได้เบ็ดเตล็ด
	codeRetention = "2103030000" // เงินประกันผลงาน-เจ้าหนี้ (ก่อสร้าง)
)

// laborCodes: บัญชีค่าแรงผู้รับเหมาตามประเภทธุรกิจ (ตัวแรกที่มีในผัง)
var laborCodes = map[string][]string{
	"construction":  {"5073000000", "5072000000"}, // ค่าจ้างผู้รับเหมาช่วง, ค่าแรงงานก่อสร้าง
	"service":       {"5103000000", "5101000000"}, // ค่าจ้างผู้รับเหมา / ค่าบริการจ่ายภายนอก
	"manufacturing": {"5062000000", "5063010000"}, // ค่าแรงทางตรง
}

var fallbackLaborCodes = []string{"5103000000", "5073000000", "5062000000", "5301000000"}

// Provision ตั้งค่า HR เริ่มต้นของบริษัทใหม่ (สมุด / บัญชีค่าแรง / ค้างจ่าย) + ประเภทเงินบวก / หักมาตรฐาน
// เรียกจาก hook ตอนสร้างบริษัท — ไม่ตรวจสิทธิ์, เข้าร่วม transaction ของผู้เรียก
// query: บัญชีตามรหัส 1 + สมุดตามรหัส 1 + UPSERT ค่าตั้ง 1 + ประเภทเงินบวก / หัก ≤ 4
func (uc *SettingsUseCases) Provision(ctx context.Context, companyID vo.CompanyID, businessType string) error {
	return uc.tx.WithinTransaction(ctx, func(ctx context.Context) error {
		codes := append(append([]string{}, laborCodes[businessType]...), fallbackLaborCodes...)
		codes = append(codes, codePayable, codeAdvance, codeMiscIncom, codeRetention)
		accounts, err := uc.ledger.AccountsByCode(ctx, companyID, codes)
		if err != nil {
			return err
		}
		journals, err := uc.ledger.JournalsByCode(ctx, companyID, []string{codeJournal})
		if err != nil {
			return err
		}
		s := entities.Settings{PayableAccountID: pick(accounts, codePayable), JournalID: pick(journals, codeJournal),
			AdvanceAccountID: pick(accounts, codeAdvance)}
		for _, c := range append(append([]string{}, laborCodes[businessType]...), fallbackLaborCodes...) {
			if s.LaborAccountID = pick(accounts, c); s.LaborAccountID != nil {
				break
			}
		}
		if err := uc.settings.Save(ctx, companyID, s); err != nil {
			return err
		}
		defaults := []struct {
			code, name string
			kind       vo.AdjustmentKind
			account    *vo.AccountID
		}{
			{"TRAVEL", "ค่าเดินทาง / เบี้ยเลี้ยง", vo.Addition, s.LaborAccountID},
			{"FINE", "หักค่าปรับ", vo.Deduction, pick(accounts, codeMiscIncom)},
			{"RETENTION", "หักเงินประกันผลงาน", vo.Deduction, pick(accounts, codeRetention)},
		}
		for _, d := range defaults {
			if d.account == nil {
				continue
			}
			t, err := entities.NewAdjustmentType(companyID, entities.AdjustmentTypeData{Code: d.code, Name: d.name, Kind: d.kind, AccountID: *d.account})
			if err != nil {
				return err
			}
			if err := uc.adjTypes.Create(ctx, t); err != nil {
				return err
			}
		}
		// เงินเดือนพนักงาน: ค่าตั้ง + ประเภทลา / เงินได้-เงินหักมาตรฐาน
		return uc.provisionPayroll(ctx, companyID)
	})
}

// ProvisionExisting ตั้งค่าเริ่มต้นให้บริษัทที่ยังไม่มีค่าตั้ง HR (สร้างก่อนมี module hr) — บริษัทละ transaction; ทำซ้ำได้
func (uc *SettingsUseCases) ProvisionExisting(ctx context.Context) (int, error) {
	companies, err := uc.settings.Unprovisioned(ctx)
	if err != nil {
		return 0, err
	}
	for _, c := range companies {
		if err := uc.Provision(ctx, c.CompanyID, c.BusinessType); err != nil {
			return 0, err
		}
	}
	// ค่าตั้งที่สร้างก่อนมีเงินเบิก: เติมบัญชีเงินทดรองจ่ายจากผังมาตรฐาน (ไม่มีในผัง = คงว่าง ให้ตั้งเอง)
	missing, err := uc.settings.WithoutAdvanceAccount(ctx)
	if err != nil {
		return 0, err
	}
	for _, id := range missing {
		err := uc.tx.WithinTransaction(ctx, func(ctx context.Context) error {
			accounts, err := uc.ledger.AccountsByCode(ctx, id, []string{codeAdvance})
			if err != nil || pick(accounts, codeAdvance) == nil {
				return err
			}
			s, err := uc.settings.Get(ctx, id)
			if err != nil {
				return err
			}
			s.AdvanceAccountID = pick(accounts, codeAdvance)
			return uc.settings.Save(ctx, id, s)
		})
		if err != nil {
			return 0, err
		}
	}
	// บริษัทที่ตั้งค่า HR ก่อนมีเงินเดือนพนักงาน
	noPayroll, err := uc.paySettings.Unprovisioned(ctx)
	if err != nil {
		return 0, err
	}
	for _, c := range noPayroll {
		if err := uc.tx.WithinTransaction(ctx, func(ctx context.Context) error { return uc.provisionPayroll(ctx, c.CompanyID) }); err != nil {
			return 0, err
		}
	}
	return len(companies) + len(missing) + len(noPayroll), nil
}

// pick คืน id ของรหัส (nil เมื่อไม่พบในผัง)
func pick[T any](found map[string]T, code string) *T {
	if id, ok := found[code]; ok {
		return &id
	}
	return nil
}

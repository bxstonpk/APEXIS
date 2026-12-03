package usecases

import (
	"context"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/application/ports"
	"apexis/backend/internal/modules/hr/domain/entities"
	domain "apexis/backend/internal/modules/hr/domain/errors"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// AdvanceUseCases คือเงินเบิกล่วงหน้าของผู้รับเหมา
//
//	บันทึก = ออกใบสำคัญจ่ายเงินสดย่อย (อนุมัติทันที, Dr เงินทดรองจ่าย) ใน transaction เดียวกัน
//	หักคืน = อัตโนมัติในใบสรุปค่าแรงของรอบที่วันเบิกอยู่ (ไม่พอ = ยกไปรอบหน้า)
type AdvanceUseCases struct{ base }

func (uc *AdvanceUseCases) List(ctx context.Context, a dto.Actor, f dto.AdvanceFilter) (listing.Result[dto.Advance], error) {
	return read(ctx, uc.base, a, vo.PermAdvanceRead, func() (listing.Result[dto.Advance], error) {
		return uc.advances.List(ctx, a.CompanyID, f)
	})
}

func (uc *AdvanceUseCases) Get(ctx context.Context, a dto.Actor, id vo.AdvanceID) (dto.Advance, error) {
	return read(ctx, uc.base, a, vo.PermAdvanceRead, func() (dto.Advance, error) {
		return uc.advances.Get(ctx, a.CompanyID, id)
	})
}

// Create ใน transaction เดียว: บัญชีเงินทดรองจ่าย -> ผู้รับเหมา active -> เลขที่ (ADV) -> ใบสำคัญจ่ายเงินสดย่อย (กองทุน / เงินพอ) -> บันทึก
func (uc *AdvanceUseCases) Create(ctx context.Context, in dto.AdvanceInput) (dto.Advance, error) {
	var id vo.AdvanceID
	err := uc.writeWith(ctx, in.Actor, vo.PermAdvanceManage, func(ctx context.Context, dec int) error {
		s, err := uc.settings.Get(ctx, in.CompanyID)
		if err != nil {
			return err
		}
		account, err := s.RequireAdvance()
		if err != nil {
			return err
		}
		found, err := uc.contractors.States(ctx, in.CompanyID, []vo.ContractorID{in.Data.ContractorID})
		if err != nil {
			return err
		}
		c, ok := found[in.Data.ContractorID]
		if !ok {
			return wrap(domain.ErrContractorNotFound, in.Data.ContractorID.String())
		}
		if c.Status != vo.StatusActive {
			return wrap(domain.ErrContractorInactive, c.Code)
		}
		no, err := uc.number(ctx, in.CompanyID, vo.DocAdvance, in.Data.Date)
		if err != nil {
			return err
		}
		adv, err := entities.NewAdvance(in.CompanyID, no, in.Data, in.UserID, dec)
		if err != nil {
			return err
		}
		desc := "เบิกล่วงหน้า " + no + " " + c.Code + " " + c.Name
		if in.Data.Note != "" {
			desc += " — " + in.Data.Note
		}
		vid, vno, err := uc.pettyCash.Issue(ctx, in.CompanyID, in.UserID, ports.PettyCashVoucher{FundID: in.Data.FundID, Date: in.Data.Date,
			PayeeName: c.Name, PayeeTaxID: c.TaxID, AccountID: account, Description: desc, Amount: adv.State().Amount})
		if err != nil {
			return err
		}
		adv.SetVoucher(vid, vno)
		id = adv.ID()
		return uc.advances.Create(ctx, adv)
	})
	if err != nil {
		return dto.Advance{}, err
	}
	return uc.advances.Get(ctx, in.CompanyID, id)
}

// Cancel: ยังไม่ถูกหักในใบสรุปค่าแรงที่อนุมัติ + ยกเลิกใบสำคัญจ่ายเงินสดย่อย (ใบที่อยู่ในคำขอเบิกชดเชยแล้ว = 422)
func (uc *AdvanceUseCases) Cancel(ctx context.Context, a dto.Actor, id vo.AdvanceID) (dto.Advance, error) {
	err := uc.writeWith(ctx, a, vo.PermAdvanceManage, func(ctx context.Context, _ int) error {
		adv, err := uc.advances.FindForUpdate(ctx, a.CompanyID, id)
		if err != nil {
			return err
		}
		deducted, err := uc.advances.Deducted(ctx, a.CompanyID, id)
		if err != nil {
			return err
		}
		if err := adv.Cancel(deducted, uc.now()); err != nil {
			return err
		}
		if err := uc.pettyCash.Cancel(ctx, a.CompanyID, adv.State().VoucherID); err != nil {
			return err
		}
		return uc.advances.SaveStatus(ctx, adv)
	})
	if err != nil {
		return dto.Advance{}, err
	}
	return uc.advances.Get(ctx, a.CompanyID, id)
}

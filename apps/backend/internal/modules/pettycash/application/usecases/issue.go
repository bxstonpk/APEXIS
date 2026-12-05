package usecases

import (
	"context"
	"fmt"

	"apexis/backend/internal/modules/pettycash/domain/entities"
	domain "apexis/backend/internal/modules/pettycash/domain/errors"
	vo "apexis/backend/internal/modules/pettycash/domain/value_objects"
)

// IssueApproved: module อื่น (hr — เงินเบิกล่วงหน้าของผู้รับเหมา) ออกใบสำคัญจ่ายที่อนุมัติทันที
// ไม่ตรวจสิทธิ์ของเงินสดย่อย (ผู้เรียกตรวจสิทธิ์ของตัวเองแล้ว) — ทำงานใน transaction ของผู้เรียก
// กฎเดียวกับสร้าง + อนุมัติ: บริษัท active, กองทุนใช้งานอยู่และตั้งวงเงินแล้ว, เงินคงเหลือพอ (lock แถวกองทุน), บัญชีลงรายการได้
func (uc *VoucherUseCases) IssueApproved(ctx context.Context, companyID vo.CompanyID, by vo.UserID, d entities.VoucherData) (vo.VoucherID, string, error) {
	var id vo.VoucherID
	var no string
	err := uc.tx.WithinTransaction(ctx, func(ctx context.Context) error {
		s, err := uc.org.CompanySettings(ctx, companyID)
		if err != nil {
			return err
		}
		if !s.Active {
			return domain.ErrCompanyInactive
		}
		f, err := uc.funds.FindForUpdate(ctx, companyID, d.FundID)
		if err != nil {
			return err
		}
		if !f.IsActive() {
			return domain.ErrFundInactive
		}
		ids := make([]vo.AccountID, len(d.Lines))
		for i, l := range d.Lines {
			ids[i] = l.AccountID
		}
		if err := uc.checkAccounts(ctx, companyID, ids); err != nil {
			return err
		}
		if no, err = uc.number(ctx, companyID, vo.DocVoucher, d.Date); err != nil {
			return err
		}
		v, err := entities.NewVoucher(companyID, no, d, by, s.AmountDecimals)
		if err != nil {
			return err
		}
		bal, err := uc.funds.Balances(ctx, companyID, []vo.FundID{f.ID()}, nil)
		if err != nil {
			return err
		}
		b := bal[f.ID()]
		if !b.Funded {
			return domain.ErrFundNotFunded
		}
		if gross := v.State().Totals.Gross; b.CashOnHand.LessThan(gross) {
			return fmt.Errorf("%w: cash on hand %s, voucher %s", domain.ErrInsufficientCash, b.CashOnHand, gross)
		}
		if err := v.Approve(by, uc.now()); err != nil {
			return err
		}
		id = v.ID()
		return uc.vouchers.Create(ctx, v)
	})
	return id, no, err
}

// CancelIssued: ยกเลิกใบที่ module อื่นออก (ยังไม่อยู่ในคำขอเบิกชดเชย) — ไม่ตรวจสิทธิ์ของเงินสดย่อย
func (uc *VoucherUseCases) CancelIssued(ctx context.Context, companyID vo.CompanyID, id vo.VoucherID) error {
	return uc.tx.WithinTransaction(ctx, func(ctx context.Context) error {
		v, err := uc.vouchers.FindForUpdate(ctx, companyID, id)
		if err != nil {
			return err
		}
		if err := v.Cancel(uc.now()); err != nil {
			return err
		}
		return uc.vouchers.Update(ctx, v)
	})
}

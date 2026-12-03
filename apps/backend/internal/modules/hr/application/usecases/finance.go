package usecases

import (
	"context"

	"github.com/google/uuid"

	"apexis/backend/internal/modules/hr/application/dto"
	domain "apexis/backend/internal/modules/hr/domain/errors"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

// FinanceUseCases คือสิ่งที่การเงินเรียก (public API ของ module) — ไม่ตรวจสิทธิ์ของ hr
// (การเงินตรวจสิทธิ์ใบจ่ายเองแล้ว) และทำงานใน transaction ของใบจ่ายของการเงิน
type FinanceUseCases struct{ base }

// Settle ตัดยอดใบรายคนตามใบจ่ายของการเงิน: lock ใบ -> ตรวจ (อนุมัติแล้ว / คนเดียวกัน / ไม่ก่อนสิ้นรอบ / ไม่เกินค้าง)
// -> บันทึกยอดจ่าย + ประวัติ; คืนผู้รับเหมา ณ วันนี้ (ประเภทผู้เสียภาษี -> ภ.ง.ด.3 / 53) + บัญชีค้างจ่าย
func (uc *FinanceUseCases) Settle(ctx context.Context, companyID vo.CompanyID, contractorID vo.ContractorID, doc dto.SettlementDoc, lines []dto.SettlementLine) (dto.SettlementResult, error) {
	var out dto.SettlementResult
	err := uc.tx.WithinTransaction(ctx, func(ctx context.Context) error {
		found, err := uc.contractors.States(ctx, companyID, []vo.ContractorID{contractorID})
		if err != nil {
			return err
		}
		c, ok := found[contractorID]
		if !ok {
			return wrap(domain.ErrContractorNotFound, contractorID.String())
		}
		ids := make([]vo.PaySlipID, len(lines))
		amounts := make([]vo.Money, len(lines))
		for i, l := range lines {
			ids[i], amounts[i] = l.SlipID, l.Amount
		}
		balances, err := uc.slips.BalancesForUpdate(ctx, companyID, ids)
		if err != nil {
			return err
		}
		out = dto.SettlementResult{ContractorID: contractorID, Slips: make([]dto.SettledSlip, len(balances))}
		out.Payee.Code, out.Payee.Name, out.Payee.TaxType = c.Code, c.Name, c.TaxType
		out.Payee.TaxID, out.Payee.BranchNo, out.Payee.Address = c.TaxID, c.BranchNo, c.Address
		for i, b := range balances {
			if err := b.Settle(contractorID, amounts[i], doc.Date); err != nil {
				return err
			}
			if i == 0 {
				out.PayableAccountID = b.PayableAccountID
			} else if b.PayableAccountID != out.PayableAccountID {
				return domain.ErrMixedPayableAccounts
			}
			out.Slips[i] = dto.SettledSlip{ID: b.ID, DocumentNo: b.DocumentNo, Net: b.Net}
		}
		return uc.slips.Settle(ctx, companyID, doc, balances, amounts)
	})
	return out, err
}

// Unsettle คืนยอดค้างของใบจ่าย documentID (การเงินยกเลิกใบจ่าย)
func (uc *FinanceUseCases) Unsettle(ctx context.Context, companyID vo.CompanyID, documentID uuid.UUID) error {
	return uc.tx.WithinTransaction(ctx, func(ctx context.Context) error {
		return uc.slips.Unsettle(ctx, companyID, documentID)
	})
}

// Open: ใบรายคนที่ค้างจ่ายของผู้รับเหมา (เรียงตามรอบ)
func (uc *FinanceUseCases) Open(ctx context.Context, companyID vo.CompanyID, contractorID vo.ContractorID) ([]dto.OpenSlip, error) {
	return uc.slips.Open(ctx, companyID, contractorID)
}

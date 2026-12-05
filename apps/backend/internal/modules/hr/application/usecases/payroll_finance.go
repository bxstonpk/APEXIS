package usecases

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/domain/entities"
	domain "apexis/backend/internal/modules/hr/domain/errors"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

// PayrollFinanceUseCases คือสิ่งที่การเงินเรียก (จ่ายเงินเดือนทั้งงวดในใบเดียว) — ไม่ตรวจสิทธิ์ของ hr, อยู่ใน transaction ของใบจ่าย
type PayrollFinanceUseCases struct{ base }

func (uc *PayrollFinanceUseCases) Open(ctx context.Context, companyID vo.CompanyID) ([]dto.OpenPayroll, error) {
	return uc.payrolls.Open(ctx, companyID)
}

// Pay: lock งวด -> อนุมัติแล้ว + ยังไม่จ่าย + วันจ่ายไม่ก่อนสิ้นงวด + ยอดเต็มงวด -> บันทึกใบจ่าย; คืนยอดสุทธิ + บัญชีเงินเดือนค้างจ่าย
func (uc *PayrollFinanceUseCases) Pay(ctx context.Context, companyID vo.CompanyID, id vo.PayrollRunID, p entities.PayrollPayment, amount vo.Money) (dto.PaidPayroll, error) {
	var out dto.PaidPayroll
	err := uc.tx.WithinTransaction(ctx, func(ctx context.Context) error {
		r, err := uc.payrolls.FindForUpdate(ctx, companyID, id)
		if err != nil {
			return err
		}
		if err := r.Pay(p); err != nil {
			return err
		}
		st := r.State()
		if st.PayableID == nil {
			return domain.ErrPayrollNotApproved
		}
		if !amount.Equal(st.Totals.Net) {
			return fmt.Errorf("%w: a payroll must be paid in full (%s)", domain.ErrInvalidAmount, st.Totals.Net)
		}
		name := "เงินเดือน " + st.Period.From.Format("02/01/2006") + " - " + st.Period.To.Format("02/01/2006")
		if st.Description != "" {
			name = st.Description
		}
		out = dto.PaidPayroll{DocumentNo: st.DocumentNo, Name: name, AccountID: *st.PayableID, Amount: st.Totals.Net}
		return uc.payrolls.SavePayment(ctx, r)
	})
	return out, err
}

// Unpay: การเงินยกเลิกใบจ่าย documentID — งวดกลับเป็นรอจ่าย (ไม่พบ = ไม่ใช่ใบจ่ายเงินเดือน)
func (uc *PayrollFinanceUseCases) Unpay(ctx context.Context, companyID vo.CompanyID, documentID uuid.UUID) error {
	return uc.tx.WithinTransaction(ctx, func(ctx context.Context) error {
		r, err := uc.payrolls.FindByPaymentForUpdate(ctx, companyID, documentID)
		if err != nil {
			return err
		}
		r.Unpay()
		return uc.payrolls.SavePayment(ctx, r)
	})
}

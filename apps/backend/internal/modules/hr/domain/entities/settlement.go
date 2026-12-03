package entities

import (
	"fmt"
	"time"

	domain "apexis/backend/internal/modules/hr/domain/errors"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

// SlipBalance คือใบรายคนที่การเงินกำลังตัดยอด (lock แถวไว้จน commit)
type SlipBalance struct {
	ID               vo.PaySlipID
	PayRunID         vo.PayRunID
	DocumentNo       string
	ContractorID     vo.ContractorID
	Payee            Payee
	PeriodEnd        time.Time
	RunStatus        vo.PayRunStatus
	PayableAccountID vo.AccountID
	Net              vo.Money
	Paid             vo.Money
}

// Settle ตัดยอดค้าง: ใบต้องอนุมัติแล้ว, เป็นของผู้รับเหมาคนนี้, วันจ่ายไม่ก่อนสิ้นรอบ, ยอด > 0 และไม่เกินค้าง
func (b *SlipBalance) Settle(contractorID vo.ContractorID, amount vo.Money, date time.Time) error {
	switch {
	case b.RunStatus != vo.PayRunApproved:
		return fmt.Errorf("%w: %s", domain.ErrPayRunNotApproved, b.DocumentNo)
	case b.ContractorID != contractorID:
		return fmt.Errorf("%w: %s", domain.ErrSlipOtherContractor, b.DocumentNo)
	case date.Before(b.PeriodEnd):
		return fmt.Errorf("%w: %s ends %s", domain.ErrPaymentBeforePeriodEnd, b.DocumentNo, b.PeriodEnd.Format(time.DateOnly))
	case !amount.IsPositive():
		return fmt.Errorf("%w: amount must be positive", domain.ErrInvalidAmount)
	case amount.GreaterThan(b.Net.Sub(b.Paid)):
		return fmt.Errorf("%w: %s %s outstanding %s", domain.ErrOverpaid, b.DocumentNo, b.Payee.Code, b.Net.Sub(b.Paid))
	}
	b.Paid = b.Paid.Add(amount)
	return nil
}

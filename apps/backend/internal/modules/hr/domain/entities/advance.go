package entities

import (
	"fmt"
	"time"

	domain "apexis/backend/internal/modules/hr/domain/errors"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

type AdvanceData struct {
	ContractorID vo.ContractorID
	Date         time.Time
	Amount       vo.Money
	FundID       vo.FundID // กองทุนเงินสดย่อยที่จ่าย
	Note         string
}

type AdvanceState struct {
	ID         vo.AdvanceID
	CompanyID  vo.CompanyID
	DocumentNo string
	AdvanceData
	VoucherID   vo.VoucherID // ใบสำคัญจ่ายเงินสดย่อยที่ออกพร้อมกัน
	VoucherNo   string
	Status      vo.AdvanceStatus
	CreatedBy   vo.UserID
	CancelledAt *time.Time
}

// Advance คือเงินเบิกล่วงหน้าของผู้รับเหมา — จ่ายจากเงินสดย่อยทันที (Dr เงินทดรองจ่าย)
// และหักคืนอัตโนมัติในใบสรุปค่าแรงของรอบที่วันเบิกอยู่ (ค่าแรงไม่พอ = ยกไปรอบถัดไป)
type Advance struct{ s AdvanceState }

func NewAdvance(companyID vo.CompanyID, no string, d AdvanceData, by vo.UserID, amountDecimals int) (*Advance, error) {
	var err error
	if !vo.IsDateOnly(d.Date) {
		return nil, domain.ErrInvalidDate
	}
	if !d.Amount.IsPositive() || !vo.FitsCompany(d.Amount, amountDecimals) {
		return nil, fmt.Errorf("%w: amount must be positive with at most %d decimal places", domain.ErrInvalidAmount, amountDecimals)
	}
	if d.Note, err = vo.OptionalText(d.Note, 300); err != nil {
		return nil, err
	}
	return &Advance{s: AdvanceState{ID: vo.NewID[vo.AdvanceID](), CompanyID: companyID, DocumentNo: no, AdvanceData: d,
		Status: vo.AdvanceActive, CreatedBy: by}}, nil
}

func RehydrateAdvance(s AdvanceState) *Advance { return &Advance{s: s} }

func (a *Advance) ID() vo.AdvanceID    { return a.s.ID }
func (a *Advance) State() AdvanceState { return a.s }
func (a *Advance) SetVoucher(id vo.VoucherID, no string) {
	a.s.VoucherID, a.s.VoucherNo = id, no
}

// Cancel: ยกเลิกได้เมื่อยังไม่ถูกหักในใบสรุปค่าแรงที่อนุมัติแล้ว (deducted = ยอดที่หักไปแล้ว)
func (a *Advance) Cancel(deducted vo.Money, at time.Time) error {
	switch {
	case a.s.Status == vo.AdvanceCancelled:
		return domain.ErrAlreadyCancelled
	case deducted.IsPositive():
		return domain.ErrAdvanceDeducted
	}
	a.s.Status, a.s.CancelledAt = vo.AdvanceCancelled, &at
	return nil
}

package entities

import (
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/hr/domain/errors"
	"apexis/backend/internal/modules/hr/domain/services"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

// MaxAdjustments คือจำนวนเงินบวก / หักสูงสุดต่อใบสรุปค่าแรง
const MaxAdjustments = 2000

// Adjustment คือเงินบวก / หักรายคนที่กรอกในร่าง
type Adjustment struct {
	ContractorID vo.ContractorID
	TypeID       vo.AdjustmentTypeID
	Amount       vo.Money
	Note         string
}

// Payee คือข้อมูลผู้รับเหมา ณ วันอนุมัติ (เก็บติดใบรายคน — ใบพิมพ์ / การเงินใช้ข้อมูลนี้)
type Payee struct {
	Code     string
	Name     string
	TaxType  vo.TaxType
	TaxID    string
	BranchNo string
	Address  string
}

// PaySlip คือค่าแรงรายคนที่แช่ยอดตอนอนุมัติ — การเงินตัดยอดค้าง (Net - Paid)
type PaySlip struct {
	ID           vo.PaySlipID
	ContractorID vo.ContractorID
	Payee        Payee
	services.Pay
	WhtRate     vo.Money
	WhtEstimate vo.Money
	Paid        vo.Money
}

func (s PaySlip) Outstanding() vo.Money { return s.Net.Sub(s.Paid) }

type Totals struct {
	Days       vo.Money
	OtHours    vo.Money
	Labor      vo.Money
	Ot         vo.Money
	LumpSum    vo.Money
	Additions  vo.Money
	Deductions vo.Money
	Advance    vo.Money
	Net        vo.Money
}

// SumTotals รวมยอดของค่าแรงรายคน
func SumTotals(pays []services.Pay) Totals {
	z := decimal.Zero
	t := Totals{z, z, z, z, z, z, z, z, z}
	for _, p := range pays {
		t.Days, t.OtHours = t.Days.Add(p.Days), t.OtHours.Add(p.OtHours)
		t.Labor, t.Ot, t.LumpSum = t.Labor.Add(p.Labor), t.Ot.Add(p.Ot), t.LumpSum.Add(p.LumpSum)
		t.Additions, t.Deductions, t.Net = t.Additions.Add(p.Additions), t.Deductions.Add(p.Deductions), t.Net.Add(p.Net)
		t.Advance = t.Advance.Add(p.Advance)
	}
	return t
}

// Posting คือรายการบัญชีของการอนุมัติ (ตั้งค้างจ่าย)
type Posting struct {
	JournalID        vo.JournalID
	LaborAccountID   vo.AccountID
	PayableAccountID vo.AccountID
	EntryID          *vo.EntryID
	EntryNo          string
}

type PayRunState struct {
	ID          vo.PayRunID
	CompanyID   vo.CompanyID
	DocumentNo  string
	Period      vo.PayPeriod
	Description string
	Status      vo.PayRunStatus
	Adjustments []Adjustment
	Slips       []PaySlip // มีเมื่ออนุมัติแล้ว
	Totals      Totals    // ของใบที่อนุมัติแล้ว (ร่าง = ศูนย์ — คำนวณสดตอนอ่าน)
	Posting     *Posting
	CreatedBy   vo.UserID
	ApprovedBy  *vo.UserID
	ApprovedAt  *time.Time
	CancelledBy *vo.UserID
	CancelledAt *time.Time
}

// PayRun คือใบสรุปค่าแรงผู้รับเหมารายครึ่งเดือน
//
//	draft: ค่าแรงคำนวณสดจากลงงาน / งานเหมา / อัตรา + เงินบวก / หักที่กรอก
//	approved: แช่ยอดเป็นใบรายคน + ลงบัญชีตั้งค้างจ่าย, ล็อกลงงานของรอบ
//	cancelled: จากร่าง หรือจากที่อนุมัติแล้วที่ยังไม่มีการจ่าย (กลับรายการบัญชี)
type PayRun struct{ s PayRunState }

func NewPayRun(companyID vo.CompanyID, no string, period vo.PayPeriod, description string, by vo.UserID) (*PayRun, error) {
	d, err := vo.OptionalText(description, 500)
	if err != nil {
		return nil, err
	}
	return &PayRun{s: PayRunState{ID: vo.NewID[vo.PayRunID](), CompanyID: companyID, DocumentNo: no, Period: period, Description: d,
		Status: vo.PayRunDraft, CreatedBy: by, Totals: SumTotals(nil)}}, nil
}

func RehydratePayRun(s PayRunState) *PayRun { return &PayRun{s: s} }

func (r *PayRun) ID() vo.PayRunID    { return r.s.ID }
func (r *PayRun) State() PayRunState { return r.s }

// UpdateDraft แก้คำอธิบาย + เงินบวก / หัก (แทนที่ทั้งชุด) — use case ตรวจประเภท / ผู้รับเหมามีงานในรอบ
func (r *PayRun) UpdateDraft(description string, adjustments []Adjustment, amountDecimals int) error {
	if r.s.Status != vo.PayRunDraft {
		return domain.ErrPayRunNotDraft
	}
	d, err := vo.OptionalText(description, 500)
	if err != nil {
		return err
	}
	if len(adjustments) > MaxAdjustments {
		return fmt.Errorf("%w: at most %d adjustments", domain.ErrInvalidAmount, MaxAdjustments)
	}
	out := make([]Adjustment, len(adjustments))
	for i, a := range adjustments {
		if !a.Amount.IsPositive() || !vo.FitsCompany(a.Amount, amountDecimals) {
			return fmt.Errorf("%w: adjustments[%d].amount must be positive with at most %d decimal places", domain.ErrInvalidAmount, i+1, amountDecimals)
		}
		if a.Note, err = vo.OptionalText(a.Note, 200); err != nil {
			return err
		}
		out[i] = a
	}
	r.s.Description, r.s.Adjustments = d, out
	return nil
}

// Approve แช่ยอดจากผลคำนวณ — ไม่มีอัตรา / สุทธิติดลบ / ไม่มีรายการ = ปฏิเสธ
// payees = ข้อมูลผู้รับเหมา ณ วันนี้, whtRates = อัตราภาษีประมาณการของแต่ละคน
func (r *PayRun) Approve(pays []services.Pay, payees map[vo.ContractorID]Payee, whtRates map[vo.ContractorID]vo.Money,
	posting Posting, by vo.UserID, at time.Time, dec int) error {
	if r.s.Status != vo.PayRunDraft {
		return domain.ErrPayRunNotDraft
	}
	if len(pays) == 0 {
		return domain.ErrPayRunEmpty
	}
	slips := make([]PaySlip, len(pays))
	for i, p := range pays {
		payee := payees[p.ContractorID]
		if len(p.Missing) > 0 {
			m := p.Missing[0]
			return fmt.Errorf("%w: %s %s", domain.ErrRateMissing, payee.Code, m.Date.Format(time.DateOnly))
		}
		if p.Net.IsNegative() {
			return fmt.Errorf("%w: %s (%s)", domain.ErrNegativeNet, payee.Code, p.Net)
		}
		rate := whtRates[p.ContractorID]
		slips[i] = PaySlip{ID: vo.NewID[vo.PaySlipID](), ContractorID: p.ContractorID, Payee: payee, Pay: p, WhtRate: rate,
			WhtEstimate: services.WhtEstimate(p.Net, rate, dec), Paid: decimal.Zero}
	}
	r.s.Slips, r.s.Totals, r.s.Posting = slips, SumTotals(pays), &posting
	r.s.Status, r.s.ApprovedBy, r.s.ApprovedAt = vo.PayRunApproved, &by, &at
	return nil
}

// SetEntry บันทึกรายการบัญชีที่ ledger ลงให้
func (r *PayRun) SetEntry(id vo.EntryID, no string) {
	if r.s.Posting != nil {
		r.s.Posting.EntryID, r.s.Posting.EntryNo = &id, no
	}
}

// Cancel: ร่าง หรือที่อนุมัติแล้วที่ยังไม่มีการจ่าย — คืน true เมื่อต้องกลับรายการบัญชี
func (r *PayRun) Cancel(by vo.UserID, at time.Time) (reverse bool, err error) {
	switch r.s.Status {
	case vo.PayRunCancelled:
		return false, domain.ErrAlreadyCancelled
	case vo.PayRunApproved:
		for _, s := range r.s.Slips {
			if s.Paid.IsPositive() {
				return false, domain.ErrPayRunPaid
			}
		}
		reverse = r.s.Posting != nil && r.s.Posting.EntryID != nil
	}
	r.s.Status, r.s.CancelledBy, r.s.CancelledAt = vo.PayRunCancelled, &by, &at
	return reverse, nil
}

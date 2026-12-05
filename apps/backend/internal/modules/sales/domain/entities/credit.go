package entities

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/sales/domain/errors"
	vo "apexis/backend/internal/modules/sales/domain/value_objects"
)

// CreditSource: ที่มาของเครดิตลูกค้า
type CreditSource string

const (
	CreditFromCreditNote CreditSource = "credit_note" // ใบลดหนี้ส่วนที่เกินยอดค้างของใบแจ้งหนี้
	CreditFromReceipt    CreditSource = "receipt"     // ใบรับเงินของ finance ที่รับเกินยอด
)

type CreditState struct {
	ID         vo.CreditID
	CompanyID  vo.CompanyID
	CustomerID vo.CustomerID
	Source     CreditSource
	SourceID   uuid.UUID // id ของใบลดหนี้ / ใบรับเงิน
	SourceNo   string
	Date       time.Time
	Amount     vo.Money
	Used       vo.Money // หักกลบ + จ่ายคืนแล้ว
	Status     vo.DocStatus
}

// Credit คือเครดิตของลูกค้า (ลูกหนี้ติดลบ) — ใช้หักกลบในใบรับเงิน หรือจ่ายคืนที่ finance
type Credit struct{ s CreditState }

func NewCredit(s CreditState) (*Credit, error) {
	if !vo.IsDateOnly(s.Date) {
		return nil, domain.ErrInvalidDate
	}
	if !s.Amount.IsPositive() {
		return nil, fmt.Errorf("%w: credit amount must be positive", domain.ErrInvalidAmount)
	}
	s.ID, s.Used, s.Status = vo.NewID[vo.CreditID](), decimal.Zero, vo.DocPosted
	return &Credit{s: s}, nil
}

func RehydrateCredit(s CreditState) *Credit { return &Credit{s: s} }

func (c *Credit) ID() vo.CreditID      { return c.s.ID }
func (c *Credit) State() CreditState   { return c.s }
func (c *Credit) Remaining() vo.Money { return c.s.Amount.Sub(c.s.Used) }

// Use: เครดิตที่ยังมีผลของลูกค้ารายนี้ ใช้ได้ไม่เกินที่เหลือ
func (c *Credit) Use(customerID vo.CustomerID, amount vo.Money) error {
	if c.s.Status != vo.DocPosted || c.s.CustomerID != customerID {
		return fmt.Errorf("%w: %s", domain.ErrCreditNotUsable, c.s.SourceNo)
	}
	if !amount.IsPositive() || amount.GreaterThan(c.Remaining()) {
		return fmt.Errorf("%w: %s (remaining %s)", domain.ErrOverCreditUse, c.s.SourceNo, c.Remaining())
	}
	c.s.Used = c.s.Used.Add(amount)
	return nil
}

func (c *Credit) Unuse(amount vo.Money) { c.s.Used = c.s.Used.Sub(amount) }

// Cancel: ยกเลิกพร้อมเอกสารต้นทาง — ถูกใช้แล้ว = ต้องยกเลิกเอกสารที่ใช้ก่อน
func (c *Credit) Cancel() error {
	if c.s.Used.IsPositive() {
		return fmt.Errorf("%w: %s", domain.ErrCreditUsed, c.s.SourceNo)
	}
	c.s.Status = vo.DocCancelled
	return nil
}

package entities

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/purchasing/domain/errors"
	vo "apexis/backend/internal/modules/purchasing/domain/value_objects"
)

// CreditSource: ที่มาของเครดิตผู้ขาย
type CreditSource string

const (
	CreditFromCreditNote CreditSource = "credit_note" // ใบลดหนี้ส่วนที่เกินยอดค้างของใบแจ้งหนี้
	CreditFromPayment    CreditSource = "payment"     // ใบจ่ายเงินของ finance ที่จ่ายเกินยอด
)

type CreditState struct {
	ID         vo.CreditID
	CompanyID  vo.CompanyID
	SupplierID vo.SupplierID
	Source     CreditSource
	SourceID   uuid.UUID // id ของใบลดหนี้ / ใบจ่ายเงิน
	SourceNo   string
	Date       time.Time
	Amount     vo.Money
	Used       vo.Money // หักกลบ + จ่ายคืนแล้ว
	Status     vo.DocStatus
}

// Credit คือเครดิตของผู้ขาย (เจ้าหนี้ติดลบ) — ใช้หักกลบในใบจ่ายเงิน หรือรับเงินคืนที่ finance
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

// Use: เครดิตที่ยังมีผลของผู้ขายรายนี้ ใช้ได้ไม่เกินที่เหลือ
func (c *Credit) Use(supplierID vo.SupplierID, amount vo.Money) error {
	if c.s.Status != vo.DocPosted || c.s.SupplierID != supplierID {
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

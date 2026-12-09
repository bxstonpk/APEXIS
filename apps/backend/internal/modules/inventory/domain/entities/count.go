package entities

import (
	"fmt"
	"time"

	domain "apexis/backend/internal/modules/inventory/domain/errors"
	vo "apexis/backend/internal/modules/inventory/domain/value_objects"
	"apexis/backend/internal/platform/numeric"
)

// CountLine คือบรรทัดของใบตรวจนับ: ยอดตามระบบ ณ วันที่นับ (snapshot) และยอดที่นับได้
type CountLine struct {
	ItemID          vo.ItemID
	SystemQuantity  vo.Quantity  // คงเหลือในคลัง ณ สิ้นวันที่นับ — คำนวณใหม่ทุกครั้งที่บันทึก / ยืนยัน
	CountedQuantity *vo.Quantity // nil = ยังไม่นับ (ไม่ปรับปรุง)
	UnitCost        *vo.Money    // ต้นทุนต่อหน่วยของส่วนที่นับเกิน (nil = ต้นทุนล่าสุดของสินค้า)
	Note            string
}

// Difference: นับได้ - ตามระบบ (ยังไม่นับ = 0)
func (l CountLine) Difference() vo.Quantity {
	if l.CountedQuantity == nil {
		return vo.Quantity{}
	}
	return l.CountedQuantity.Sub(l.SystemQuantity)
}

type CountData struct {
	WarehouseID vo.WarehouseID
	Date        time.Time
	Description string
	Lines       []CountLine
}

type CountConfirmation struct {
	CountNo      string
	AdjustmentID *vo.DocumentID // nil = นับตรงทุกบรรทัด (ไม่มีใบปรับปรุง)
	By           vo.UserID
	At           time.Time
}

type CountState struct {
	ID           vo.CountID
	CompanyID    vo.CompanyID
	Data         CountData
	Status       vo.CountStatus
	Confirmation *CountConfirmation
	Cancellation *Cancellation
	CreatedBy    vo.UserID
}

// Count คือใบตรวจนับสินค้าของคลังหนึ่ง ณ วันที่หนึ่ง
//
// กฎ:
//   - draft แก้ยอดนับ / เพิ่มสินค้า / ลบได้; สินค้าในใบไม่ซ้ำ, ไม่เกิน MaxLines บรรทัด
//   - ยอดนับไม่ติดลบ ทศนิยมไม่เกินที่บริษัทกำหนด; ต้นทุนต่อหน่วยไม่ติดลบ
//   - ยืนยันได้เมื่อมีบรรทัดที่นับแล้วอย่างน้อย 1 บรรทัด — ส่วนต่างทั้งหมดออกเป็นใบปรับปรุงสต็อกวันที่เดียวกัน
//   - ยกเลิกได้เฉพาะที่ยืนยันแล้ว (use case ยกเลิกใบปรับปรุงด้วย)
type Count struct{ s CountState }

func NewCount(companyID vo.CompanyID, createdBy vo.UserID, d CountData, quantityDecimals int) (*Count, error) {
	n, err := normalizeCount(d, quantityDecimals)
	if err != nil {
		return nil, err
	}
	return &Count{s: CountState{ID: vo.NewID[vo.CountID](), CompanyID: companyID, Data: n, Status: vo.CountDraft, CreatedBy: createdBy}}, nil
}

func RehydrateCount(s CountState) *Count { return &Count{s: s} }

func (c *Count) ID() vo.CountID         { return c.s.ID }
func (c *Count) Data() CountData        { return c.s.Data }
func (c *Count) Status() vo.CountStatus { return c.s.Status }
func (c *Count) State() CountState      { return c.s }

func (c *Count) ItemIDs() []vo.ItemID {
	out := make([]vo.ItemID, len(c.s.Data.Lines))
	for i, l := range c.s.Data.Lines {
		out[i] = l.ItemID
	}
	return out
}

func (c *Count) EnsureDraft() error {
	if c.s.Status != vo.CountDraft {
		return domain.ErrCountNotDraft
	}
	return nil
}

// Update แทนที่คำอธิบายและบรรทัด (คลัง / วันที่คงเดิม)
func (c *Count) Update(description string, lines []CountLine, quantityDecimals int) error {
	if err := c.EnsureDraft(); err != nil {
		return err
	}
	d := c.s.Data
	d.Description, d.Lines = description, lines
	n, err := normalizeCount(d, quantityDecimals)
	if err != nil {
		return err
	}
	c.s.Data = n
	return nil
}

// SetSystemQuantities: ยอดตามระบบล่าสุด ณ วันที่นับ (สินค้าที่ไม่มีใน map = 0)
func (c *Count) SetSystemQuantities(q map[vo.ItemID]vo.Quantity) {
	for i := range c.s.Data.Lines {
		c.s.Data.Lines[i].SystemQuantity = q[c.s.Data.Lines[i].ItemID]
	}
}

// Adjustments: บรรทัดใบปรับปรุงจากส่วนต่าง (บวก = นับเกิน ต้องมีต้นทุน, ลบ = นับขาด ตัด FIFO)
// lastCosts = ต้นทุนล่าสุดของสินค้า ใช้เมื่อบรรทัดไม่ได้ระบุต้นทุน
func (c *Count) Adjustments(lastCosts map[vo.ItemID]vo.Money, itemCodes map[vo.ItemID]string) ([]LineData, error) {
	counted := false
	var out []LineData
	for _, l := range c.s.Data.Lines {
		if l.CountedQuantity == nil {
			continue
		}
		counted = true
		diff := l.Difference()
		if diff.IsZero() {
			continue
		}
		line := LineData{ItemID: l.ItemID, Quantity: diff, Description: l.Note}
		if diff.IsPositive() {
			cost := l.UnitCost
			if cost == nil {
				if last, ok := lastCosts[l.ItemID]; ok {
					cost = &last
				}
			}
			if cost == nil {
				return nil, fmt.Errorf("%w: %s", domain.ErrCountCostRequired, itemCodes[l.ItemID])
			}
			line.UnitCost = cost
		}
		out = append(out, line)
	}
	if !counted {
		return nil, domain.ErrNothingCounted
	}
	return out, nil
}

func (c *Count) Confirm(conf CountConfirmation) error {
	if err := c.EnsureDraft(); err != nil {
		return err
	}
	c.s.Status = vo.CountConfirmed
	c.s.Confirmation = &conf
	return nil
}

// AdjustmentID: ใบปรับปรุงที่ออกตอนยืนยัน (nil = ไม่มี)
func (c *Count) AdjustmentID() *vo.DocumentID {
	if c.s.Confirmation == nil {
		return nil
	}
	return c.s.Confirmation.AdjustmentID
}

func (c *Count) Cancel(by vo.UserID, at time.Time) error {
	if c.s.Status != vo.CountConfirmed {
		return domain.ErrCountNotConfirmed
	}
	c.s.Status = vo.CountCancelled
	c.s.Cancellation = &Cancellation{By: by, At: at}
	return nil
}

func normalizeCount(d CountData, quantityDecimals int) (CountData, error) {
	if !vo.IsDateOnly(d.Date) {
		return CountData{}, domain.ErrInvalidDate
	}
	desc, err := vo.OptionalText(d.Description, 500)
	if err != nil {
		return CountData{}, err
	}
	if len(d.Lines) > MaxLines {
		return CountData{}, fmt.Errorf("%w: a stock count must have at most %d lines", domain.ErrInvalidLine, MaxLines)
	}
	out := CountData{WarehouseID: d.WarehouseID, Date: d.Date, Description: desc, Lines: make([]CountLine, len(d.Lines))}
	seen := make(map[vo.ItemID]bool, len(d.Lines))
	for i, l := range d.Lines {
		bad := func(format string, args ...any) error {
			return fmt.Errorf("%w: line %d "+format, append([]any{domain.ErrInvalidLine, i + 1}, args...)...)
		}
		if seen[l.ItemID] {
			return CountData{}, bad("item appears more than once")
		}
		seen[l.ItemID] = true
		n := CountLine{ItemID: l.ItemID, SystemQuantity: l.SystemQuantity}
		if q := l.CountedQuantity; q != nil {
			if q.IsNegative() || !numeric.InRange(*q) || !numeric.FitsScale(*q, quantityDecimals) {
				return CountData{}, bad("counted quantity must be zero or positive with at most %d decimal places", quantityDecimals)
			}
			v := *q
			n.CountedQuantity = &v
		}
		if u := l.UnitCost; u != nil {
			if u.IsNegative() || !numeric.InRange(*u) || !numeric.FitsScale(*u, numeric.MaxScale) {
				return CountData{}, bad("unit_cost must be zero or positive with at most %d decimal places", numeric.MaxScale)
			}
			v := *u
			n.UnitCost = &v
		}
		if n.Note, err = vo.OptionalText(l.Note, 200); err != nil {
			return CountData{}, bad("note is too long")
		}
		out.Lines[i] = n
	}
	return out, nil
}

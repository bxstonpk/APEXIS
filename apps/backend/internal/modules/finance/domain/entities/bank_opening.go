package entities

import (
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/finance/domain/errors"
	vo "apexis/backend/internal/modules/finance/domain/value_objects"
)

// ยอดยกมาสำหรับกระทบยอด (ต่อทะเบียนธนาคาร — มีได้ 1 รายการ)
//
//   - ณ วันที่ยกมา: ยอดตาม statement + รายการค้างฝั่งบัญชี (เช็คจ่ายที่ยังไม่ขึ้นเงิน − / เงินฝากระหว่างทาง +) = ยอดตามบัญชีแยกประเภท
//   - บรรทัด statement และบรรทัดบัญชีที่ลงวันที่ถึงวันที่ยกมาไม่อยู่ในการกระทบยอด (สรุปไว้ในยอดยกมาแล้ว)
//     ยกเว้นบรรทัดบัญชีที่ลงย้อนหลังหลังบันทึกยอดยกมา (แสดงเป็นรายการค้าง)
//   - รายการค้างของยอดยกมาเป็นบรรทัดฝั่งบัญชีที่จับคู่กับบรรทัด statement หลังวันที่ยกมาได้ (เหมือนบรรทัดบัญชี)

// MaxOpeningItems: จำนวนรายการค้างสูงสุดต่อยอดยกมา
const MaxOpeningItems = 500

// OpeningItemData: Amount = เดบิต − เครดิต แบบบรรทัดบัญชี (+ เงินฝากระหว่างทาง / − เช็คจ่ายค้าง)
type OpeningItemData struct {
	Date        time.Time
	Description string
	Reference   string
	Amount      vo.Money
}

type OpeningItem struct {
	ID   vo.OpeningItemID
	Data OpeningItemData
}

type OpeningData struct {
	Date             time.Time
	StatementBalance vo.Money
	Items            []OpeningItemData
}

type BankOpening struct {
	ID               vo.BankOpeningID
	CompanyID        vo.CompanyID
	CashAccountID    vo.CashAccountID
	Date             time.Time
	StatementBalance vo.Money
	Items            []OpeningItem
	CreatedBy        vo.UserID
	CreatedAt        time.Time
	UpdatedBy        vo.UserID
	UpdatedAt        time.Time // เวลาบันทึกล่าสุด — บรรทัดบัญชีถึงวันที่ยกมาที่ผ่านหลังเวลานี้คือรายการลงย้อนหลัง
}

func invalidOpening(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{domain.ErrInvalidOpening}, args...)...)
}

// NewBankOpening: bookBalance = ยอดบัญชีแยกประเภทของทะเบียน ณ วันที่ยกมา (ต้องเท่ายอด statement + รายการค้าง)
func NewBankOpening(companyID vo.CompanyID, account vo.CashAccountID, d OpeningData, bookBalance vo.Money, decimals int, by vo.UserID,
	at time.Time) (*BankOpening, error) {
	o := &BankOpening{ID: vo.NewID[vo.BankOpeningID](), CompanyID: companyID, CashAccountID: account, CreatedBy: by, CreatedAt: at}
	return o, o.Replace(d, bookBalance, decimals, by, at)
}

// Replace แทนที่ทั้งก้อน (รายการค้างได้ id ใหม่ทั้งหมด) — use case ตรวจแล้วว่ายังแก้ได้ (ไม่มีรายการที่จับคู่ / เดือนที่ปิดหลังวันที่ยกมา)
func (o *BankOpening) Replace(d OpeningData, bookBalance vo.Money, decimals int, by vo.UserID, at time.Time) error {
	n, err := NormalizeOpening(d, decimals)
	if err != nil {
		return err
	}
	if !n.Total().Equal(bookBalance) {
		return domain.ErrOpeningMismatch
	}
	o.Date, o.StatementBalance = n.Date, n.StatementBalance
	o.Items = make([]OpeningItem, len(n.Items))
	for i, it := range n.Items {
		o.Items[i] = OpeningItem{ID: vo.NewID[vo.OpeningItemID](), Data: it}
	}
	o.UpdatedBy, o.UpdatedAt = by, at
	return nil
}

// ItemsTotal: ผลรวมรายการค้าง
func (d OpeningData) ItemsTotal() vo.Money {
	sum := decimal.Zero
	for _, it := range d.Items {
		sum = sum.Add(it.Amount)
	}
	return sum
}

// Total = ยอดตาม statement + รายการค้าง (ต้องเท่ายอดตามบัญชี ณ วันที่ยกมา)
func (d OpeningData) Total() vo.Money { return d.StatementBalance.Add(d.ItemsTotal()) }

func (o *BankOpening) Data() OpeningData {
	d := OpeningData{Date: o.Date, StatementBalance: o.StatementBalance, Items: make([]OpeningItemData, len(o.Items))}
	for i, it := range o.Items {
		d.Items[i] = it.Data
	}
	return d
}

// Covers: วันที่อยู่ในช่วงที่ยอดยกมาสรุปไว้แล้ว (ถึงวันที่ยกมา)
func (o *BankOpening) Covers(t time.Time) bool { return !t.After(o.Date) }

// FirstPeriod: เดือนแรกที่กระทบยอดได้ (เดือนของวันถัดจากวันที่ยกมา)
func (o *BankOpening) FirstPeriod() vo.Period { return vo.PeriodOf(o.Date.AddDate(0, 0, 1)) }

// NormalizeOpening ตรวจรูปแบบข้อมูลยอดยกมา (วันที่ / ทศนิยม / จำนวนรายการ / ข้อความ)
func NormalizeOpening(d OpeningData, decimals int) (OpeningData, error) {
	if !vo.IsDateOnly(d.Date) {
		return d, invalidOpening("date is required")
	}
	if !d.StatementBalance.Equal(d.StatementBalance.Round(int32(decimals))) {
		return d, invalidOpening("statement_balance has more than %d decimal places", decimals)
	}
	if len(d.Items) > MaxOpeningItems {
		return d, invalidOpening("at most %d items", MaxOpeningItems)
	}
	out := OpeningData{Date: d.Date, StatementBalance: d.StatementBalance, Items: make([]OpeningItemData, len(d.Items))}
	for i, it := range d.Items {
		if !vo.IsDateOnly(it.Date) {
			return d, invalidOpening("item %d: date is required", i+1)
		}
		if it.Date.After(d.Date) {
			return d, invalidOpening("item %d: date must be on or before the opening date", i+1)
		}
		if it.Amount.IsZero() {
			return d, invalidOpening("item %d: amount must not be 0", i+1)
		}
		if !it.Amount.Equal(it.Amount.Round(int32(decimals))) {
			return d, invalidOpening("item %d: amount has more than %d decimal places", i+1, decimals)
		}
		var err error
		if it.Description, err = vo.OptionalText(it.Description, 500); err != nil {
			return d, invalidOpening("item %d: description must be at most 500 characters", i+1)
		}
		if it.Reference, err = vo.OptionalText(it.Reference, 100); err != nil {
			return d, invalidOpening("item %d: reference must be at most 100 characters", i+1)
		}
		out.Items[i] = it
	}
	return out, nil
}

// CheckOpeningEditable: แก้ / ลบยอดยกมาไม่ได้เมื่อมีเดือนที่ปิดหลังวันที่ยกมา หรือรายการค้างถูกจับคู่แล้ว
// latestClosed = เดือนล่าสุดที่ปิดอยู่ของทะเบียน (nil = ไม่มี), dates = วันที่ยกมาเดิม / ใหม่
func CheckOpeningEditable(latestClosed *vo.Period, itemMatched bool, dates ...time.Time) error {
	if latestClosed != nil {
		for _, d := range dates {
			if latestClosed.End().After(d) {
				return domain.ErrOpeningReconciled
			}
		}
	}
	if itemMatched {
		return domain.ErrOpeningMatched
	}
	return nil
}

// Package services คือกฎคำนวณของ sales ที่ไม่ผูกกับ entity ใด (pure function)
package services

import (
	"fmt"
	"sort"

	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/sales/domain/errors"
	vo "apexis/backend/internal/modules/sales/domain/value_objects"
	"apexis/backend/internal/platform/numeric"
)

var hundred = decimal.NewFromInt(100)

// VatTerms คือเงื่อนไข VAT ที่ใบเสนอราคา / ใบสั่งขายเก็บไว้ตอนสร้าง — เอกสารที่ตามมาใช้ค่านี้เสมอ
//
//	Registered: บริษัทจด VAT; Rate: อัตรา VAT (%) — ไม่จด = 0
//	Inclusive: ราคาในเอกสารรวม VAT แล้ว (เฉพาะบริษัทที่จด VAT)
type VatTerms struct {
	Registered bool
	Rate       decimal.Decimal
	Inclusive  bool
}

type Amounts struct {
	Net   vo.Money // ก่อน VAT (รายได้)
	Vat   vo.Money // ภาษีขาย
	Gross vo.Money // รวม VAT (ลูกหนี้)
}

func (a Amounts) Add(b Amounts) Amounts {
	return Amounts{Net: a.Net.Add(b.Net), Vat: a.Vat.Add(b.Vat), Gross: a.Gross.Add(b.Gross)}
}

func ZeroAmounts() Amounts { return Amounts{Net: decimal.Zero, Vat: decimal.Zero, Gross: decimal.Zero} }

// LineAmounts: ยอดของบรรทัด (จำนวน × ราคา ปัดตามทศนิยมของบริษัท) แยก VAT ตามเงื่อนไข
//
//	แยก VAT:  net = ยอด, vat = net × rate / 100
//	รวม VAT:  gross = ยอด, vat = gross × rate / (100 + rate), net = gross - vat
func LineAmounts(qty, price vo.Money, t VatTerms, amountDecimals int) Amounts {
	return BaseAmounts(qty.Mul(price).Round(int32(amountDecimals)), t, amountDecimals)
}

// BaseAmounts: แยก VAT จากยอดที่ปัดแล้ว (ยอดตามราคาในเอกสาร — รวมหรือไม่รวม VAT ตาม t.Inclusive)
func BaseAmounts(base vo.Money, t VatTerms, amountDecimals int) Amounts {
	d := int32(amountDecimals)
	switch {
	case t.Rate.IsZero():
		return Amounts{Net: base, Vat: decimal.Zero, Gross: base}
	case t.Inclusive:
		vat := base.Mul(t.Rate).Div(hundred.Add(t.Rate)).Round(d)
		return Amounts{Net: base.Sub(vat), Vat: vat, Gross: base}
	default:
		vat := base.Mul(t.Rate).Div(hundred).Round(d)
		return Amounts{Net: base, Vat: vat, Gross: base.Add(vat)}
	}
}

// ---------- ส่วนลดท้ายบิล ----------

type DiscountKind string

const (
	DiscountNone    DiscountKind = "none"
	DiscountPercent DiscountKind = "percent" // Value = ร้อยละ (0 < v <= 100, ทศนิยม 2 ตำแหน่ง)
	DiscountAmount  DiscountKind = "amount"  // Value = ยอดเงินตามราคาในเอกสาร (รวมหรือไม่รวม VAT ตามเอกสาร)
)

// Discount คือส่วนลดท้ายบิลของเอกสาร
type Discount struct {
	Kind  DiscountKind
	Value decimal.Decimal
}

func NoDiscount() Discount { return Discount{Kind: DiscountNone, Value: decimal.Zero} }

func ParseDiscountKind(raw string) (DiscountKind, error) {
	switch k := DiscountKind(raw); k {
	case DiscountNone, DiscountPercent, DiscountAmount:
		return k, nil
	case "":
		return DiscountNone, nil
	}
	return "", fmt.Errorf("%w: discount_kind must be none, percent or amount", domain.ErrInvalidDiscount)
}

// Validate ตรวจรูปแบบส่วนลด (ยังไม่เทียบกับยอดเอกสาร)
func (d Discount) Validate(amountDecimals int) (Discount, error) {
	switch d.Kind {
	case "", DiscountNone:
		if !d.Value.IsZero() {
			return d, fmt.Errorf("%w: discount_value must be 0 when there is no discount", domain.ErrInvalidDiscount)
		}
		return NoDiscount(), nil
	case DiscountPercent:
		if !d.Value.IsPositive() || d.Value.GreaterThan(hundred) || !numeric.FitsScale(d.Value, 2) {
			return d, fmt.Errorf("%w: percent must be greater than 0 and at most 100 with at most 2 decimal places", domain.ErrInvalidDiscount)
		}
	case DiscountAmount:
		if !d.Value.IsPositive() || !numeric.InRange(d.Value) || !numeric.FitsScale(d.Value, amountDecimals) {
			return d, fmt.Errorf("%w: amount must be greater than 0 with at most %d decimal places", domain.ErrInvalidDiscount, amountDecimals)
		}
	default:
		return d, fmt.Errorf("%w: discount_kind must be none, percent or amount", domain.ErrInvalidDiscount)
	}
	return d, nil
}

// AllocateDiscount คิดยอดส่วนลด (ปัดตามทศนิยมของบริษัท) แล้วกระจายให้บรรทัดตามสัดส่วนยอด (largest remainder)
// — ผลรวมของบรรทัดเท่ากับยอดส่วนลดพอดี; ภาษีคิดต่อบรรทัดจากยอดหลังหักส่วนลด
func AllocateDiscount(bases []vo.Money, d Discount, amountDecimals int) ([]vo.Money, vo.Money, error) {
	out := make([]vo.Money, len(bases))
	for i := range out {
		out[i] = decimal.Zero
	}
	sum := decimal.Zero
	for _, b := range bases {
		sum = sum.Add(b)
	}
	dec := int32(amountDecimals)
	var total vo.Money
	switch d.Kind {
	case DiscountPercent:
		total = sum.Mul(d.Value).Div(hundred).Round(dec)
	case DiscountAmount:
		total = d.Value
	default:
		return out, decimal.Zero, nil
	}
	if total.GreaterThan(sum) {
		return nil, decimal.Zero, domain.ErrDiscountExceeds
	}
	if total.IsZero() {
		return out, total, nil
	}
	unit := decimal.New(1, -dec)
	units := total.Div(unit).IntPart()
	type rem struct {
		i int
		r decimal.Decimal
	}
	rems := make([]rem, len(bases))
	used := int64(0)
	for i, b := range bases {
		exact := decimal.NewFromInt(units).Mul(b).Div(sum)
		floor := exact.Floor()
		out[i] = floor.Mul(unit)
		used += floor.IntPart()
		rems[i] = rem{i, exact.Sub(floor)}
	}
	sort.SliceStable(rems, func(a, b int) bool { return rems[a].r.GreaterThan(rems[b].r) })
	for k := int64(0); k < units-used; k++ {
		i := rems[k].i
		out[i] = out[i].Add(unit)
	}
	return out, total, nil
}

// ---------- รายการบัญชี ----------

type JournalLine struct {
	AccountID vo.AccountID
	Debit     vo.Money
	Credit    vo.Money
}

// Journal รวมยอดสุทธิต่อบัญชี (เดบิต +, เครดิต -) — 1 ผังบัญชี = 1 บรรทัด ตามลำดับที่เพิ่มครั้งแรก
type Journal struct {
	order []vo.AccountID
	net   map[vo.AccountID]vo.Money
}

func NewJournal() *Journal { return &Journal{net: map[vo.AccountID]vo.Money{}} }

func (j *Journal) Debit(acc vo.AccountID, amount vo.Money)  { j.add(acc, amount) }
func (j *Journal) Credit(acc vo.AccountID, amount vo.Money) { j.add(acc, amount.Neg()) }

func (j *Journal) add(acc vo.AccountID, amount vo.Money) {
	if _, ok := j.net[acc]; !ok {
		j.order = append(j.order, acc)
		j.net[acc] = decimal.Zero
	}
	j.net[acc] = j.net[acc].Add(amount)
}

// Lines คืนบรรทัดของบัญชีที่ยอดสุทธิไม่เป็นศูนย์ — ไม่มีบรรทัด = ไม่ต้องลงบัญชี
func (j *Journal) Lines() []JournalLine {
	var out []JournalLine
	for _, acc := range j.order {
		n := j.net[acc]
		switch {
		case n.IsPositive():
			out = append(out, JournalLine{AccountID: acc, Debit: n, Credit: decimal.Zero})
		case n.IsNegative():
			out = append(out, JournalLine{AccountID: acc, Debit: decimal.Zero, Credit: n.Neg()})
		}
	}
	return out
}

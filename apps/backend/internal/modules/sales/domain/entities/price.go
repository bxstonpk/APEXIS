package entities

import (
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/sales/domain/errors"
	"apexis/backend/internal/modules/sales/domain/services"
	vo "apexis/backend/internal/modules/sales/domain/value_objects"
	"apexis/backend/internal/platform/numeric"
)

// ---------- กลุ่มราคา ----------

type PriceGroupData struct {
	Code   string
	Name   string
	Status vo.Status
}

// PriceGroup คือกลุ่มราคาขาย (เช่น ขายส่ง / ตัวแทน) — ลูกค้าอยู่ได้ 1 กลุ่ม; ราคาของกลุ่มใช้กับลูกค้าทุกคนในกลุ่ม
type PriceGroup struct {
	id        vo.PriceGroupID
	companyID vo.CompanyID
	data      PriceGroupData
}

func NewPriceGroup(companyID vo.CompanyID, d PriceGroupData) (*PriceGroup, error) {
	n, err := normalizePriceGroup(d)
	if err != nil {
		return nil, err
	}
	return &PriceGroup{id: vo.NewID[vo.PriceGroupID](), companyID: companyID, data: n}, nil
}

func RehydratePriceGroup(id vo.PriceGroupID, companyID vo.CompanyID, d PriceGroupData) *PriceGroup {
	return &PriceGroup{id: id, companyID: companyID, data: d}
}

func (g *PriceGroup) ID() vo.PriceGroupID     { return g.id }
func (g *PriceGroup) CompanyID() vo.CompanyID { return g.companyID }
func (g *PriceGroup) Data() PriceGroupData    { return g.data }

func (g *PriceGroup) Update(d PriceGroupData) error {
	n, err := normalizePriceGroup(d)
	if err != nil {
		return err
	}
	g.data = n
	return nil
}

func (g *PriceGroup) EnsureActive() error {
	if g.data.Status != vo.StatusActive {
		return domain.ErrPriceGroupInactive
	}
	return nil
}

func normalizePriceGroup(d PriceGroupData) (PriceGroupData, error) {
	var out PriceGroupData
	var err error
	if out.Code, err = vo.NewCode(d.Code); err != nil {
		return out, err
	}
	if out.Name, err = vo.NewName(d.Name, 200); err != nil {
		return out, err
	}
	if out.Status, err = vo.ParseStatus(string(d.Status)); err != nil {
		return out, err
	}
	return out, nil
}

// ---------- ราคาขาย ----------

// PriceData คือราคาขายของสินค้าสำหรับกลุ่มราคา หรือ ลูกค้า (อย่างใดอย่างหนึ่ง) ในช่วงวันที่
//
//	ValidTo nil = ไม่มีวันสิ้นสุด; PriceIncludesVat = ราคานี้รวม VAT แล้ว (หน้าจอแปลงตามเอกสาร)
//	ราคาเฉพาะลูกค้ามาก่อนราคากลุ่ม; สินค้า + กลุ่ม/ลูกค้าเดียวกัน ช่วงวันที่ต้องไม่ทับกัน
type PriceData struct {
	ItemID           vo.ItemID
	GroupID          *vo.PriceGroupID
	CustomerID       *vo.CustomerID
	UnitPrice        vo.Money
	PriceIncludesVat bool
	ValidFrom        time.Time
	ValidTo          *time.Time
}

type Price struct {
	id        vo.PriceID
	companyID vo.CompanyID
	data      PriceData
}

func NewPrice(companyID vo.CompanyID, d PriceData) (*Price, error) {
	if err := checkPrice(d); err != nil {
		return nil, err
	}
	return &Price{id: vo.NewID[vo.PriceID](), companyID: companyID, data: d}, nil
}

func RehydratePrice(id vo.PriceID, companyID vo.CompanyID, d PriceData) *Price {
	return &Price{id: id, companyID: companyID, data: d}
}

func (p *Price) ID() vo.PriceID          { return p.id }
func (p *Price) CompanyID() vo.CompanyID { return p.companyID }
func (p *Price) Data() PriceData         { return p.data }

// Update: เปลี่ยนสินค้า / กลุ่ม / ลูกค้าไม่ได้ (ลบแล้วเพิ่มใหม่) — แก้ราคาและช่วงวันที่
func (p *Price) Update(d PriceData) error {
	d.ItemID, d.GroupID, d.CustomerID = p.data.ItemID, p.data.GroupID, p.data.CustomerID
	if err := checkPrice(d); err != nil {
		return err
	}
	p.data = d
	return nil
}

func checkPrice(d PriceData) error {
	switch {
	case (d.GroupID == nil) == (d.CustomerID == nil):
		return domain.ErrPriceTarget
	case d.UnitPrice.IsNegative() || !numeric.InRange(d.UnitPrice) || !numeric.FitsScale(d.UnitPrice, numeric.MaxScale):
		return fmt.Errorf("%w: unit_price must be zero or positive with at most %d decimal places", domain.ErrInvalidAmount, numeric.MaxScale)
	case !vo.IsDateOnly(d.ValidFrom) || (d.ValidTo != nil && !vo.IsDateOnly(*d.ValidTo)):
		return domain.ErrInvalidDate
	case d.ValidTo != nil && d.ValidTo.Before(d.ValidFrom):
		return domain.ErrInvalidPeriod
	}
	return nil
}

// ConvertPrice แปลงราคาให้ตรงกับเอกสาร: รวม VAT <-> ไม่รวม VAT ตามอัตราของเอกสาร (ปัดตามทศนิยมยอดเงิน)
// อัตรา 0 (ไม่จด VAT) หรือฐานเดียวกัน = ราคาเดิม
func ConvertPrice(p vo.Money, includesVat bool, doc services.VatTerms, amountDecimals int) vo.Money {
	if doc.Rate.IsZero() || includesVat == doc.Inclusive {
		return p
	}
	hundred := decimal.NewFromInt(100)
	if includesVat {
		return p.Mul(hundred).Div(hundred.Add(doc.Rate)).Round(int32(amountDecimals))
	}
	return p.Mul(hundred.Add(doc.Rate)).Div(hundred).Round(int32(amountDecimals))
}

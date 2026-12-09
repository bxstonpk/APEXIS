package dto

import (
	"time"

	vo "apexis/backend/internal/modules/sales/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// ---------- กลุ่มราคา / ราคาขาย ----------

type PriceGroup struct {
	ID        string
	Code      string
	Name      string
	Status    string
	Customers int // จำนวนลูกค้าในกลุ่ม
	Prices    int // จำนวนราคาของกลุ่ม
}

var (
	PriceGroupSortKeys    = []string{"code", "name"}
	DefaultPriceGroupSort = []listing.Sort{{Key: "code"}}
	PriceSortKeys         = []string{"valid_from", "created_at"}
	DefaultPriceSort      = []listing.Sort{{Key: "valid_from", Desc: true}}
)

// PriceGroupFilter: ?q=&status=&sort=&page=&page_size=
type PriceGroupFilter struct {
	Search   string
	Statuses []vo.Status
	Sort     []listing.Sort
	Page     listing.Page
}

// Price: Group หรือ Customer อย่างใดอย่างหนึ่ง (Code / Name เติมจาก JOIN; สินค้าเติมจาก inventory)
type Price struct {
	ID               string
	Item             Ref
	Group            *Ref
	Customer         *Ref
	UnitPrice        vo.Money
	PriceIncludesVat bool
	ValidFrom        time.Time
	ValidTo          *time.Time
}

// PriceFilter: ?q=&item_id=&price_group_id=&customer_id=&date=(มีผล ณ วันที่)&sort=&page=&page_size=
// q ค้นรหัส / ชื่อกลุ่มราคาและลูกค้า (รหัสสินค้าอยู่ใน inventory — กรองด้วย item_id)
type PriceFilter struct {
	Search     string
	ItemID     *vo.ItemID
	GroupID    *vo.PriceGroupID
	CustomerID *vo.CustomerID
	Date       *time.Time
	Sort       []listing.Sort
	Page       listing.Page
}

// PriceLookupInput: ราคาที่ใช้กับเอกสารของลูกค้า ณ วันที่ — แปลงเป็นราคารวม / ไม่รวม VAT ตาม PriceIncludesVat (VatRate nil = ค่าตั้งขาย)
type PriceLookupInput struct {
	CustomerID       vo.CustomerID
	Date             time.Time
	ItemIDs          []vo.ItemID
	PriceIncludesVat bool
	VatRate          *vo.Money
}

// PriceRule คือราคาที่ตรงเงื่อนไขของสินค้า (repository คืนก่อนแปลง VAT): Source = customer | group
type PriceRule struct {
	ItemID           vo.ItemID
	UnitPrice        vo.Money
	PriceIncludesVat bool
	Source           string
}

// PriceQuote คือราคาที่ใช้กับเอกสาร (แปลง VAT แล้ว)
type PriceQuote struct {
	ItemID    string
	UnitPrice vo.Money
	Source    string
}

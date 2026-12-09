package dto

import (
	"time"

	"apexis/backend/internal/modules/inventory/domain/entities"
	vo "apexis/backend/internal/modules/inventory/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// ---------- ใบตรวจนับ ----------

// CountCreate: POST /stock-counts — ดึงสินค้าของคลัง ณ วันที่ (ยอดไม่เป็นศูนย์ หรือสินค้า stock ทั้งหมดเมื่อ AllItems)
type CountCreate struct {
	WarehouseID vo.WarehouseID
	Date        time.Time
	Description string
	CategoryID  *vo.CategoryID
	AllItems    bool
}

// CountUpdate: PUT /stock-counts/{id} — แทนที่คำอธิบาย + บรรทัด (ยอดตามระบบคำนวณใหม่)
type CountUpdate struct {
	Description string
	Lines       []entities.CountLine
}

var (
	CountSortKeys    = []string{"date", "count_no", "created_at"}
	DefaultCountSort = []listing.Sort{{Key: "date", Desc: true}, {Key: "created_at", Desc: true}}
)

// CountFilter: GET /stock-counts?q=&status=&warehouse_id=&start_date=&end_date=&sort=&page=&page_size=
type CountFilter struct {
	Search      string // เลขที่ / คำอธิบาย
	Statuses    []vo.CountStatus
	WarehouseID *vo.WarehouseID
	StartDate   *time.Time
	EndDate     *time.Time
	Sort        []listing.Sort
	Page        listing.Page
}

type DocRef struct {
	ID         string
	DocumentNo string
}

type CountSummary struct {
	ID          string
	CountNo     string // ว่างจนกว่าจะยืนยัน
	Date        time.Time
	Warehouse   Ref
	Description string
	Status      string
	Lines       int // จำนวนสินค้าในใบ
	Counted     int // นับแล้ว
	Differences int // นับแล้วและไม่ตรงระบบ
	Adjustment  *DocRef
}

type CountLine struct {
	Item            Ref
	UomCode         string
	SystemQuantity  vo.Quantity
	CountedQuantity *vo.Quantity
	Difference      *vo.Quantity // nil = ยังไม่นับ
	UnitCost        *vo.Money
	Note            string
}

type Count struct {
	CountSummary
	CreatedBy   string
	ConfirmedBy *string
	ConfirmedAt *time.Time
	CancelledBy *string
	CancelledAt *time.Time
	Lines       []CountLine
}

// ---------- รายงานจุดสั่งซื้อ ----------

var (
	ReorderSortKeys    = []string{"item_code", "item_name", "gap"}
	DefaultReorderSort = []listing.Sort{{Key: "gap", Desc: true}, {Key: "item_code"}}
)

// ReorderFilter: book=reorder — สินค้าที่ตั้งจุดสั่งซื้อ (ค่าเริ่มต้นเฉพาะที่คงเหลือทุกคลัง ณ end_date ไม่เกินจุดสั่งซื้อ)
type ReorderFilter struct {
	AsOf       time.Time
	Search     string
	CategoryID *vo.CategoryID
	All        bool // รวมสินค้าที่ยังเหนือจุดสั่งซื้อ
	Sort       []listing.Sort
	Page       listing.Page
}

type ReorderRow struct {
	Item         Ref
	UomCode      string
	ReorderPoint vo.Quantity
	OnHand       vo.Quantity
	OnOrder      vo.Quantity // ใบสั่งซื้อที่อนุมัติแล้วยังไม่รับ (จากจัดซื้อ)
	Shortage     vo.Quantity // จุดสั่งซื้อ - คงเหลือ - ค้างรับ (ไม่ติดลบ) = ควรสั่งเพิ่มอย่างน้อย
}

type Reorder struct {
	AsOf time.Time
	Rows listing.Result[ReorderRow]
}

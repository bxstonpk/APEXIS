package entities

import (
	"fmt"
	"time"

	domain "apexis/backend/internal/modules/inventory/domain/errors"
	vo "apexis/backend/internal/modules/inventory/domain/value_objects"
)

// MaxOpeningImport คือจำนวนรายการสูงสุดต่อการนำเข้าสินค้ายกมาหนึ่งครั้ง (ไม่เกินบรรทัดต่อเอกสาร
// จึงไม่ต้องแบ่งเอกสารตามจำนวนบรรทัด — แบ่งตามคลังเท่านั้น)
const MaxOpeningImport = MaxLines

// OpeningItem คือสินค้ายกมาหนึ่งรายการ (สินค้า + คลัง + จำนวน + ต้นทุนต่อหน่วย)
type OpeningItem struct {
	ItemID      vo.ItemID
	WarehouseID vo.WarehouseID
	Quantity    vo.Quantity
	UnitCost    vo.Money
}

// NewOpeningDocuments สร้างเอกสารสินค้ายกมา (draft) จากรายการนำเข้า
//
//   - 1 ถึง MaxOpeningImport รายการ; รายการที่ผิดคืน error ขึ้นต้นด้วย "item N: " (N เริ่มที่ 1 ตามลำดับที่ส่งมา)
//   - เอกสารหนึ่งใบมีคลังเดียว จึงแยกเป็นหนึ่งใบต่อคลัง เรียงตามคลังที่พบก่อน (บรรทัดเรียงตามลำดับรายการ)
func NewOpeningDocuments(companyID vo.CompanyID, createdBy vo.UserID, date time.Time, description string, items []OpeningItem, quantityDecimals int) ([]*Document, error) {
	if len(items) == 0 || len(items) > MaxOpeningImport {
		return nil, fmt.Errorf("%w: an opening import must have 1 to %d items", domain.ErrInvalidLine, MaxOpeningImport)
	}
	var order []vo.WarehouseID
	byWarehouse := map[vo.WarehouseID][]LineData{}
	for n, it := range items {
		cost := it.UnitCost
		line := LineData{ItemID: it.ItemID, Quantity: it.Quantity, UnitCost: &cost}
		if _, err := normalizeLine(vo.DocOpening, line, "", quantityDecimals); err != nil {
			return nil, fmt.Errorf("item %d: %w", n+1, err)
		}
		if _, ok := byWarehouse[it.WarehouseID]; !ok {
			order = append(order, it.WarehouseID)
		}
		byWarehouse[it.WarehouseID] = append(byWarehouse[it.WarehouseID], line)
	}
	docs := make([]*Document, 0, len(order))
	for _, wh := range order {
		d, err := NewDocument(companyID, createdBy, DocumentData{
			Type: vo.DocOpening, Date: date, WarehouseID: wh, Description: description, Lines: byWarehouse[wh],
		}, quantityDecimals)
		if err != nil {
			return nil, err
		}
		docs = append(docs, d)
	}
	return docs, nil
}

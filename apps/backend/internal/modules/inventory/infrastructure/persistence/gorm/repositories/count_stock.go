package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"apexis/backend/internal/modules/inventory/application/dto"
	vo "apexis/backend/internal/modules/inventory/domain/value_objects"
	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/listing"
)

// Balances — 1 query: SUM(การเคลื่อนไหว) ของสินค้าในคลังถึงวันที่ asOf
func (r *StockRepository) Balances(ctx context.Context, companyID vo.CompanyID, warehouseID vo.WarehouseID, asOf time.Time, itemIDs []vo.ItemID) (map[vo.ItemID]vo.Quantity, error) {
	out := make(map[vo.ItemID]vo.Quantity, len(itemIDs))
	if len(itemIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		ItemID   uuid.UUID
		Quantity decimal.Decimal
	}
	err := database.Conn(ctx, r.db).Table("inventory_movements").
		Select("item_id, SUM(quantity) AS quantity").
		Where("company_id = ? AND warehouse_id = ? AND movement_date <= ? AND item_id IN ?", uuidOf(companyID), uuidOf(warehouseID), asOf, uuids(itemIDs)).
		Group("item_id").Having("SUM(quantity) <> 0").Scan(&rows).Error
	for _, x := range rows {
		out[vo.ItemID(x.ItemID)] = x.Quantity
	}
	return out, err
}

// CountItems — 1 query: สินค้า stock ที่ active (กรองหมวด) เรียงรหัส; all = false เฉพาะที่คงเหลือในคลังไม่เป็นศูนย์
func (r *StockRepository) CountItems(ctx context.Context, companyID vo.CompanyID, warehouseID vo.WarehouseID, asOf time.Time, categoryID *vo.CategoryID, all bool, limit int) ([]vo.ItemID, error) {
	q := database.Conn(ctx, r.db).Table("inventory_items AS i").
		Where("i.company_id = ? AND i.deleted_at IS NULL AND i.type = 'stock' AND i.status = 'active'", uuidOf(companyID))
	if categoryID != nil {
		q = q.Where("i.category_id = ?", uuidOf(*categoryID))
	}
	if !all {
		q = q.Where(`EXISTS (SELECT 1 FROM inventory_movements AS m
			WHERE m.company_id = i.company_id AND m.item_id = i.id AND m.warehouse_id = ? AND m.movement_date <= ?
			HAVING SUM(m.quantity) <> 0)`, uuidOf(warehouseID), asOf)
	}
	var ids []uuid.UUID
	if err := q.Order("i.code").Limit(limit).Pluck("i.id", &ids).Error; err != nil {
		return nil, err
	}
	out := make([]vo.ItemID, len(ids))
	for i, id := range ids {
		out[i] = vo.ItemID(id)
	}
	return out, nil
}

// LastCosts — 1 query: DISTINCT ON สินค้า เลือกชั้นต้นทุนล่าสุด (คลังนี้ก่อน) ที่ลงวันที่ไม่เกิน asOf
func (r *StockRepository) LastCosts(ctx context.Context, companyID vo.CompanyID, warehouseID vo.WarehouseID, asOf time.Time, itemIDs []vo.ItemID) (map[vo.ItemID]vo.Money, error) {
	out := make(map[vo.ItemID]vo.Money, len(itemIDs))
	if len(itemIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		ItemID   uuid.UUID
		Value    decimal.Decimal
		Quantity decimal.Decimal
	}
	err := database.Conn(ctx, r.db).Raw(`SELECT DISTINCT ON (item_id) item_id, value, quantity
		FROM inventory_layers
		WHERE company_id = ? AND item_id IN ? AND layer_date <= ?
		ORDER BY item_id, (warehouse_id = ?) DESC, layer_date DESC, created_at DESC`,
		uuidOf(companyID), uuids(itemIDs), asOf, uuidOf(warehouseID)).Scan(&rows).Error
	for _, x := range rows {
		out[vo.ItemID(x.ItemID)] = x.Value.DivRound(x.Quantity, 6)
	}
	return out, err
}

var reorderSortColumns = map[string]string{"item_code": "i.code", "item_name": "i.name", "gap": "i.reorder_point - COALESCE(o.qty, 0)"}

// Reorder — 1 query (+1 COUNT เฉพาะหน้าที่เกินข้อมูล): สินค้าที่ตั้งจุดสั่งซื้อ JOIN คงเหลือรวมทุกคลัง ณ AsOf
func (r *StockRepository) Reorder(ctx context.Context, companyID vo.CompanyID, f dto.ReorderFilter) (listing.Result[dto.ReorderRow], error) {
	order, err := database.OrderBy(f.Sort, reorderSortColumns, "i.id")
	if err != nil {
		return listing.Result[dto.ReorderRow]{}, err
	}
	onHand := database.Conn(ctx, r.db).Table("inventory_movements").
		Select("item_id, SUM(quantity) AS qty").
		Where("company_id = ? AND movement_date <= ?", uuidOf(companyID), f.AsOf).Group("item_id")
	base := func() *gorm.DB {
		q := database.Conn(ctx, r.db).Table("inventory_items AS i").
			Joins("JOIN inventory_uoms AS u ON u.id = i.uom_id").
			Joins("LEFT JOIN (?) AS o ON o.item_id = i.id", onHand).
			Where("i.company_id = ? AND i.deleted_at IS NULL AND i.status = 'active' AND i.type = 'stock' AND i.reorder_point IS NOT NULL", uuidOf(companyID))
		if !f.All {
			q = q.Where("COALESCE(o.qty, 0) <= i.reorder_point")
		}
		if f.CategoryID != nil {
			q = q.Where("i.category_id = ?", uuidOf(*f.CategoryID))
		}
		return search(q, f.Search, "i.code", "i.name")
	}
	type row struct {
		ID           uuid.UUID
		Code         string
		Name         string
		UomCode      string
		ReorderPoint decimal.Decimal
		OnHand       decimal.Decimal
		Total        int64
	}
	rows, total, err := database.FetchPage(base, "i.id, i.code, i.name, u.code AS uom_code, i.reorder_point, COALESCE(o.qty, 0) AS on_hand",
		order, f.Page, func(x row) int64 { return x.Total })
	return toResult(rows, total, f.Page, func(x row) dto.ReorderRow {
		return dto.ReorderRow{Item: dto.Ref{ID: x.ID.String(), Code: x.Code, Name: x.Name}, UomCode: x.UomCode, ReorderPoint: x.ReorderPoint, OnHand: x.OnHand}
	}), err
}

package requests

import (
	"fmt"
	"strings"
	"time"

	"apexis/backend/internal/modules/inventory/application/dto"
	"apexis/backend/internal/modules/inventory/domain/entities"
	"apexis/backend/internal/platform/listing"
)

// OpeningImportItem คือหนึ่งแถวของไฟล์สินค้ายกมา
type OpeningImportItem struct {
	ItemCode      string   `json:"item_code"`
	WarehouseCode string   `json:"warehouse_code"`
	Quantity      *Decimal `json:"quantity"`
	UnitCost      *Decimal `json:"unit_cost"`
}

// OpeningImport: POST /stock-documents/opening-imports {date, description?, items: [{item_code, warehouse_code, quantity, unit_cost}]}
// error ของรายการขึ้นต้นด้วย "item N: " (N = ลำดับใน items เริ่มที่ 1)
type OpeningImport struct {
	Date        string              `json:"date"`
	Description string              `json:"description"`
	Items       []OpeningImportItem `json:"items"`
}

func (r OpeningImport) ToInput() (dto.OpeningImport, error) {
	if err := required(map[string]string{"date": r.Date}); err != nil {
		return dto.OpeningImport{}, err
	}
	date, err := listing.ParseDate(r.Date)
	if err != nil {
		return dto.OpeningImport{}, invalid("date must be a date in YYYY-MM-DD format")
	}
	if len(r.Items) == 0 || len(r.Items) > entities.MaxOpeningImport {
		return dto.OpeningImport{}, invalid("items must have 1 to %d entries", entities.MaxOpeningImport)
	}
	out := dto.OpeningImport{Date: time.Time(date), Description: r.Description, Items: make([]dto.OpeningImportItem, len(r.Items))}
	for i, it := range r.Items {
		if out.Items[i], err = it.toInput(); err != nil {
			return dto.OpeningImport{}, fmt.Errorf("item %d: %w", i+1, err)
		}
	}
	return out, nil
}

func (it OpeningImportItem) toInput() (dto.OpeningImportItem, error) {
	out := dto.OpeningImportItem{ItemCode: strings.TrimSpace(it.ItemCode), WarehouseCode: strings.TrimSpace(it.WarehouseCode)}
	if err := required(map[string]string{"item_code": out.ItemCode, "warehouse_code": out.WarehouseCode}); err != nil {
		return out, err
	}
	qty, err := it.Quantity.parse("quantity")
	if err != nil {
		return out, err
	}
	cost, err := it.UnitCost.parse("unit_cost")
	if err != nil {
		return out, err
	}
	switch {
	case qty == nil:
		return out, invalid("quantity is required")
	case cost == nil:
		return out, invalid("unit_cost is required")
	}
	out.Quantity, out.UnitCost = *qty, *cost
	return out, nil
}

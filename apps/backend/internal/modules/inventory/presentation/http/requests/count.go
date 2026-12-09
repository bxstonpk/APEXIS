package requests

import (
	"fmt"
	"net/url"
	"time"

	"apexis/backend/internal/modules/inventory/application/dto"
	"apexis/backend/internal/modules/inventory/domain/entities"
	vo "apexis/backend/internal/modules/inventory/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// CountCreate: POST /stock-counts {warehouse_id, date, description?, category_id?, all_items?}
type CountCreate struct {
	WarehouseID string  `json:"warehouse_id"`
	Date        string  `json:"date"`
	Description string  `json:"description"`
	CategoryID  *string `json:"category_id"`
	AllItems    bool    `json:"all_items"`
}

func (r CountCreate) ToInput() (dto.CountCreate, error) {
	if err := required(map[string]string{"warehouse_id": r.WarehouseID, "date": r.Date}); err != nil {
		return dto.CountCreate{}, err
	}
	wh, err := id[vo.WarehouseID]("warehouse_id", r.WarehouseID)
	if err != nil {
		return dto.CountCreate{}, err
	}
	date, err := listing.ParseDate(r.Date)
	if err != nil {
		return dto.CountCreate{}, invalid("date must be a date in YYYY-MM-DD format")
	}
	cat, err := optionalID[vo.CategoryID]("category_id", r.CategoryID)
	if err != nil {
		return dto.CountCreate{}, err
	}
	return dto.CountCreate{WarehouseID: wh, Date: time.Time(date), Description: r.Description, CategoryID: cat, AllItems: r.AllItems}, nil
}

type CountLine struct {
	ItemID          string   `json:"item_id"`
	CountedQuantity *Decimal `json:"counted_quantity"` // null = ยังไม่นับ
	UnitCost        *Decimal `json:"unit_cost"`        // null = ต้นทุนล่าสุด
	Note            string   `json:"note"`
}

// CountUpdate: PUT /stock-counts/{id} {description, lines:[{item_id, counted_quantity, unit_cost, note}]} — แทนที่ทั้งชุด
type CountUpdate struct {
	Description string      `json:"description"`
	Lines       []CountLine `json:"lines"`
}

func (r CountUpdate) ToInput() (dto.CountUpdate, error) {
	out := dto.CountUpdate{Description: r.Description, Lines: make([]entities.CountLine, len(r.Lines))}
	for i, l := range r.Lines {
		field := func(name string) string { return fmt.Sprintf("lines[%d].%s", i+1, name) }
		if l.ItemID == "" {
			return dto.CountUpdate{}, invalid("%s is required", field("item_id"))
		}
		item, err := id[vo.ItemID](field("item_id"), l.ItemID)
		if err != nil {
			return dto.CountUpdate{}, err
		}
		counted, err := l.CountedQuantity.parse(field("counted_quantity"))
		if err != nil {
			return dto.CountUpdate{}, err
		}
		cost, err := l.UnitCost.parse(field("unit_cost"))
		if err != nil {
			return dto.CountUpdate{}, err
		}
		out.Lines[i] = entities.CountLine{ItemID: item, CountedQuantity: counted, UnitCost: cost, Note: l.Note}
	}
	return out, nil
}

// CountStatus: PATCH /stock-counts/{id} {"status": "confirmed" | "cancelled"}
type CountStatus struct {
	Status string `json:"status"`
}

func (r CountStatus) Parse() (vo.CountStatus, error) {
	switch vo.CountStatus(r.Status) {
	case vo.CountConfirmed, vo.CountCancelled:
		return vo.CountStatus(r.Status), nil
	}
	return "", invalid(`status must be "confirmed" or "cancelled"`)
}

// GET /stock-counts?q=&status=&warehouse_id=&start_date=&end_date=&sort=-date&page=&page_size=
func ParseCountFilter(v url.Values) (dto.CountFilter, error) {
	q := &query{v: v}
	f := dto.CountFilter{
		Search:      q.search(),
		Statuses:    parse(q, func() ([]vo.CountStatus, error) { return listing.ParseList(v, "status", vo.ParseCountStatus) }),
		WarehouseID: optionalIDParam[vo.WarehouseID](q, "warehouse_id"),
		Sort:        q.sort(dto.CountSortKeys, dto.DefaultCountSort), Page: q.page(),
	}
	if q.err == nil {
		f.StartDate, f.EndDate, q.err = listing.ParseDateRange(v, "start_date", "end_date")
	}
	return f, q.err
}

// GET /reports?book=reorder&end_date=&q=&category_id=&all=true&sort=-gap&page=&page_size=
func ParseReorder(v url.Values) (dto.ReorderFilter, error) {
	q := &query{v: v}
	f := dto.ReorderFilter{
		AsOf:       q.requiredDate("end_date"),
		Search:     q.search(),
		CategoryID: optionalIDParam[vo.CategoryID](q, "category_id"),
		Sort:       q.sort(dto.ReorderSortKeys, dto.DefaultReorderSort),
		Page:       q.page(),
	}
	switch v.Get("all") {
	case "", "false":
	case "true":
		f.All = true
	default:
		if q.err == nil {
			q.err = fmt.Errorf("%w: all must be true or false", listing.ErrInvalidQuery)
		}
	}
	return f, q.err
}

package requests

import (
	"net/url"
	"strings"

	"apexis/backend/internal/modules/sales/application/dto"
	"apexis/backend/internal/modules/sales/domain/entities"
	vo "apexis/backend/internal/modules/sales/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// ---------- กลุ่มราคา / ราคาขาย ----------

// PriceGroup: POST / PUT /price-groups
type PriceGroup struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

func (r PriceGroup) ToData(isCreate bool) (entities.PriceGroupData, error) {
	if err := required(map[string]string{"code": r.Code, "name": r.Name}); err != nil {
		return entities.PriceGroupData{}, err
	}
	st, err := status(r.Status, isCreate)
	if err != nil {
		return entities.PriceGroupData{}, err
	}
	return entities.PriceGroupData{Code: r.Code, Name: r.Name, Status: st}, nil
}

// Price: POST /prices (item_id + price_group_id หรือ customer_id อย่างใดอย่างหนึ่ง) / PUT /prices/{id} (แก้ราคาและช่วงวันที่)
type Price struct {
	ItemID           string   `json:"item_id"`
	PriceGroupID     *string  `json:"price_group_id"`
	CustomerID       *string  `json:"customer_id"`
	UnitPrice        *Decimal `json:"unit_price"`
	PriceIncludesVat bool     `json:"price_includes_vat"`
	ValidFrom        string   `json:"valid_from"`
	ValidTo          *string  `json:"valid_to"`
}

func (r Price) ToData(isCreate bool) (entities.PriceData, error) {
	if err := required(map[string]string{"valid_from": r.ValidFrom}); err != nil {
		return entities.PriceData{}, err
	}
	out := entities.PriceData{PriceIncludesVat: r.PriceIncludesVat}
	var err error
	if isCreate {
		if err := required(map[string]string{"item_id": r.ItemID}); err != nil {
			return out, err
		}
		if out.ItemID, err = id[vo.ItemID]("item_id", r.ItemID); err != nil {
			return out, err
		}
		if out.GroupID, err = optionalID[vo.PriceGroupID]("price_group_id", r.PriceGroupID); err != nil {
			return out, err
		}
		if out.CustomerID, err = optionalID[vo.CustomerID]("customer_id", r.CustomerID); err != nil {
			return out, err
		}
	} else if r.ItemID != "" || (r.PriceGroupID != nil && *r.PriceGroupID != "") || (r.CustomerID != nil && *r.CustomerID != "") {
		return out, invalid("item_id / price_group_id / customer_id cannot be changed (delete and add a new price)")
	}
	if out.UnitPrice, err = r.UnitPrice.required("unit_price"); err != nil {
		return out, err
	}
	if out.ValidFrom, err = date("valid_from", r.ValidFrom); err != nil {
		return out, err
	}
	if out.ValidTo, err = optionalDate("valid_to", r.ValidTo); err != nil {
		return out, err
	}
	return out, nil
}

// GET /price-groups?q=&status=&sort=code|name&page=&page_size=
func ParsePriceGroupFilter(v url.Values) (dto.PriceGroupFilter, error) {
	q := &query{v: v}
	f := dto.PriceGroupFilter{
		Search:   parse(q, func() (string, error) { return listing.ParseSearch(v) }),
		Statuses: parse(q, func() ([]vo.Status, error) { return listing.ParseList(v, "status", vo.ParseStatus) }),
		Sort: parse(q, func() ([]listing.Sort, error) {
			return listing.ParseSort(v, dto.PriceGroupSortKeys, dto.DefaultPriceGroupSort)
		}),
		Page: parse(q, func() (listing.Page, error) { return listing.ParsePage(v) }),
	}
	return f, q.err
}

// GET /prices?q=&item_id=&price_group_id=&customer_id=&date=&sort=valid_from|created_at&page=&page_size=
func ParsePriceFilter(v url.Values) (dto.PriceFilter, error) {
	q := &query{v: v}
	f := dto.PriceFilter{
		Search:     parse(q, func() (string, error) { return listing.ParseSearch(v) }),
		ItemID:     optionalIDParam[vo.ItemID](q, "item_id"),
		GroupID:    optionalIDParam[vo.PriceGroupID](q, "price_group_id"),
		CustomerID: optionalIDParam[vo.CustomerID](q, "customer_id"),
		Sort: parse(q, func() ([]listing.Sort, error) {
			return listing.ParseSort(v, dto.PriceSortKeys, dto.DefaultPriceSort)
		}),
		Page: parse(q, func() (listing.Page, error) { return listing.ParsePage(v) }),
	}
	if q.err != nil {
		return f, q.err
	}
	if raw := v.Get("date"); raw != "" {
		d, err := date("date", raw)
		if err != nil {
			return f, err
		}
		f.Date = &d
	}
	return f, nil
}

// GET /prices/lookup?customer_id=&date=&item_ids=a,b&price_includes_vat=true|false&vat_rate=
func ParsePriceLookup(v url.Values) (dto.PriceLookupInput, error) {
	if err := required(map[string]string{"customer_id": v.Get("customer_id"), "date": v.Get("date"), "item_ids": v.Get("item_ids")}); err != nil {
		return dto.PriceLookupInput{}, err
	}
	var out dto.PriceLookupInput
	var err error
	if out.CustomerID, err = id[vo.CustomerID]("customer_id", v.Get("customer_id")); err != nil {
		return out, err
	}
	if out.Date, err = date("date", v.Get("date")); err != nil {
		return out, err
	}
	seen := map[vo.ItemID]bool{}
	for _, raw := range strings.Split(v.Get("item_ids"), ",") {
		if raw = strings.TrimSpace(raw); raw == "" {
			continue
		}
		item, err := id[vo.ItemID]("item_ids", raw)
		if err != nil {
			return out, err
		}
		if !seen[item] {
			seen[item] = true
			out.ItemIDs = append(out.ItemIDs, item)
		}
	}
	switch v.Get("price_includes_vat") {
	case "", "false":
	case "true":
		out.PriceIncludesVat = true
	default:
		return out, invalid("price_includes_vat must be true or false")
	}
	if raw := v.Get("vat_rate"); raw != "" {
		d := Decimal(raw)
		rate, err := d.required("vat_rate")
		if err != nil {
			return out, err
		}
		out.VatRate = &rate
	}
	return out, nil
}

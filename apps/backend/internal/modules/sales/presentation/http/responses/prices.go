package responses

import "apexis/backend/internal/modules/sales/application/dto"

// ---------- กลุ่มราคา / ราคาขาย ----------

type PriceGroup struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Customers int    `json:"customer_count"`
	Prices    int    `json:"price_count"`
}

func FromPriceGroup(g dto.PriceGroup) PriceGroup {
	return PriceGroup{ID: g.ID, Code: g.Code, Name: g.Name, Status: g.Status, Customers: g.Customers, Prices: g.Prices}
}

type Price struct {
	ID               string  `json:"id"`
	Item             Ref     `json:"item"`
	PriceGroup       *Ref    `json:"price_group"`
	Customer         *Ref    `json:"customer"`
	UnitPrice        string  `json:"unit_price"`
	PriceIncludesVat bool    `json:"price_includes_vat"`
	ValidFrom        string  `json:"valid_from"`
	ValidTo          *string `json:"valid_to"`
}

func FromPrice(p dto.Price) Price {
	return Price{ID: p.ID, Item: ref(p.Item), PriceGroup: optRef(p.Group), Customer: optRef(p.Customer), UnitPrice: str(p.UnitPrice),
		PriceIncludesVat: p.PriceIncludesVat, ValidFrom: date(p.ValidFrom), ValidTo: optDate(p.ValidTo)}
}

// PriceQuote: ราคาของสินค้าสำหรับเอกสาร — source = customer | group
type PriceQuote struct {
	ItemID    string `json:"item_id"`
	UnitPrice string `json:"unit_price"`
	Source    string `json:"source"`
}

func FromPriceQuotes(in []dto.PriceQuote) []PriceQuote {
	out := make([]PriceQuote, len(in))
	for i, q := range in {
		out[i] = PriceQuote{ItemID: q.ItemID, UnitPrice: str(q.UnitPrice), Source: q.Source}
	}
	return out
}

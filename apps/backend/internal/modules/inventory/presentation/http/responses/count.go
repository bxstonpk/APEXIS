package responses

import (
	"time"

	"apexis/backend/internal/modules/inventory/application/dto"
	"apexis/backend/internal/platform/httpx"
)

type DocRef struct {
	ID         string `json:"id"`
	DocumentNo string `json:"document_no"`
}

type CountSummary struct {
	ID          string  `json:"id"`
	CountNo     string  `json:"count_no"`
	Date        string  `json:"date"`
	Warehouse   Ref     `json:"warehouse"`
	Description string  `json:"description"`
	Status      string  `json:"status"`
	LineCount   int     `json:"line_count"`
	Counted     int     `json:"counted_count"`
	Differences int     `json:"difference_count"`
	Adjustment  *DocRef `json:"adjustment"`
}

type CountLine struct {
	Item            Ref     `json:"item"`
	UomCode         string  `json:"uom_code"`
	SystemQuantity  string  `json:"system_quantity"`
	CountedQuantity *string `json:"counted_quantity"`
	Difference      *string `json:"difference"`
	UnitCost        *string `json:"unit_cost"`
	Note            string  `json:"note"`
}

type Count struct {
	CountSummary
	CreatedBy   string      `json:"created_by"`
	ConfirmedBy *string     `json:"confirmed_by"`
	ConfirmedAt *time.Time  `json:"confirmed_at"`
	CancelledBy *string     `json:"cancelled_by"`
	CancelledAt *time.Time  `json:"cancelled_at"`
	Lines       []CountLine `json:"lines"`
}

func FromCountSummary(c dto.CountSummary) CountSummary {
	out := CountSummary{
		ID: c.ID, CountNo: c.CountNo, Date: date(c.Date), Warehouse: ref(c.Warehouse), Description: c.Description, Status: c.Status,
		LineCount: c.Lines, Counted: c.Counted, Differences: c.Differences,
	}
	if c.Adjustment != nil {
		out.Adjustment = &DocRef{ID: c.Adjustment.ID, DocumentNo: c.Adjustment.DocumentNo}
	}
	return out
}

func FromCount(c dto.Count) Count {
	out := Count{
		CountSummary: FromCountSummary(c.CountSummary), CreatedBy: c.CreatedBy, ConfirmedBy: c.ConfirmedBy, ConfirmedAt: c.ConfirmedAt,
		CancelledBy: c.CancelledBy, CancelledAt: c.CancelledAt, Lines: make([]CountLine, len(c.Lines)),
	}
	for i, l := range c.Lines {
		out.Lines[i] = CountLine{
			Item: ref(l.Item), UomCode: l.UomCode, SystemQuantity: l.SystemQuantity.String(),
			CountedQuantity: optDecimal(l.CountedQuantity), Difference: optDecimal(l.Difference), UnitCost: optDecimal(l.UnitCost), Note: l.Note,
		}
	}
	return out
}

type ReorderRow struct {
	Item         Ref    `json:"item"`
	UomCode      string `json:"uom_code"`
	ReorderPoint string `json:"reorder_point"`
	OnHand       string `json:"on_hand"`
	OnOrder      string `json:"on_order"`
	Shortage     string `json:"shortage"`
}

type Reorder struct {
	Book string       `json:"book"`
	AsOf string       `json:"as_of"`
	Rows []ReorderRow `json:"rows"`
}

type ReorderBody struct {
	Data Reorder    `json:"data"`
	Meta httpx.Meta `json:"meta"`
}

func FromReorder(book string, r dto.Reorder) ReorderBody {
	rows := make([]ReorderRow, len(r.Rows.Items))
	for i, x := range r.Rows.Items {
		rows[i] = ReorderRow{
			Item: ref(x.Item), UomCode: x.UomCode, ReorderPoint: x.ReorderPoint.String(), OnHand: x.OnHand.String(),
			OnOrder: x.OnOrder.String(), Shortage: x.Shortage.String(),
		}
	}
	return ReorderBody{Data: Reorder{Book: book, AsOf: date(r.AsOf), Rows: rows}, Meta: meta(r.Rows)}
}

// Package responses คือรูปแบบ JSON ขาออกของ assets (Response DTO — ไม่เปิดเผย gorm model)
// ตัวเลขเป็น string (ไม่เสียความแม่นยำ), วันที่ YYYY-MM-DD, เวลาเป็น RFC 3339
package responses

import (
	"time"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/assets/application/dto"
	"apexis/backend/internal/platform/httpx"
)

func str(d decimal.Decimal) string { return d.String() }

func date(t time.Time) string { return t.Format(time.DateOnly) }

func optDate(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := date(*t)
	return &s
}

type Ref struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

func ref(r dto.Ref) Ref { return Ref{ID: r.ID, Code: r.Code, Name: r.Name} }

func optRef(r *dto.Ref) *Ref {
	if r == nil {
		return nil
	}
	out := ref(*r)
	return &out
}

// ---------- ค่าตั้ง ----------

type Settings struct {
	Journal         *Ref `json:"journal"`
	DisposalAccount *Ref `json:"disposal_account"`
}

func FromSettings(s dto.Settings) Settings {
	return Settings{Journal: optRef(s.Journal), DisposalAccount: optRef(s.DisposalAccount)}
}

// ---------- หมวด ----------

type Category struct {
	ID             string `json:"id"`
	Code           string `json:"code"`
	Name           string `json:"name"`
	CostAccount    Ref    `json:"cost_account"`
	Depreciable    bool   `json:"depreciable"`
	AccumAccount   *Ref   `json:"accumulated_account"`
	ExpenseAccount *Ref   `json:"expense_account"`
	LifeMonths     int    `json:"useful_life_months"`
	Status         string `json:"status"`
	AssetCount     int64  `json:"asset_count"`
	UpdatedAt      string `json:"updated_at"`
}

func FromCategory(c dto.Category) Category {
	return Category{ID: c.ID, Code: c.Code, Name: c.Name, CostAccount: ref(c.CostAccount), Depreciable: c.Depreciable,
		AccumAccount: optRef(c.AccumAccount), ExpenseAccount: optRef(c.ExpenseAccount), LifeMonths: c.LifeMonths, Status: string(c.Status),
		AssetCount: c.AssetCount, UpdatedAt: c.UpdatedAt.Format(time.RFC3339)}
}

// ---------- ทรัพย์สิน ----------

type AssetRow struct {
	ID          string `json:"id"`
	AssetNo     string `json:"asset_no"`
	Name        string `json:"name"`
	Category    Ref    `json:"category"`
	AcquiredOn  string `json:"acquired_on"`
	Cost        string `json:"cost"`
	Accumulated string `json:"accumulated_depreciation"`
	BookValue   string `json:"book_value"`
	Department  *Ref   `json:"department"`
	Location    string `json:"location"`
	Status      string `json:"status"`
}

func FromAssetRow(a dto.AssetSummary) AssetRow {
	book := a.Cost.Sub(a.Accumulated)
	return AssetRow{ID: a.ID, AssetNo: a.AssetNo, Name: a.Name, Category: ref(a.Category), AcquiredOn: date(a.AcquiredOn), Cost: str(a.Cost),
		Accumulated: str(a.Accumulated), BookValue: str(book), Department: optRef(a.Department), Location: a.Location, Status: string(a.Status)}
}

type Source struct {
	Kind               string  `json:"kind"`
	EntryID            *string `json:"entry_id"`
	EntryNo            string  `json:"entry_no"`
	LineNo             int     `json:"line_no"`
	OpeningAsOf        *string `json:"opening_as_of"`
	OpeningAccumulated string  `json:"opening_accumulated"`
}

type Disposal struct {
	Kind         string `json:"kind"`
	Date         string `json:"date"`
	Reference    string `json:"reference"`
	Note         string `json:"note"`
	Depreciation string `json:"depreciation"`
	BookValue    string `json:"book_value"`
	EntryID      string `json:"entry_id"`
	EntryNo      string `json:"entry_no"`
}

type DepreciationRow struct {
	RunID      string `json:"run_id"`
	DocumentNo string `json:"document_no"`
	Date       string `json:"date"`
	Amount     string `json:"amount"`
	EntryID    string `json:"entry_id"`
	EntryNo    string `json:"entry_no"`
}

type TransferRow struct {
	Date           string `json:"date"`
	FromDepartment *Ref   `json:"from_department"`
	ToDepartment   *Ref   `json:"to_department"`
	FromLocation   string `json:"from_location"`
	ToLocation     string `json:"to_location"`
	Note           string `json:"note"`
	CreatedAt      string `json:"created_at"`
}

type Asset struct {
	AssetRow
	InServiceOn        string            `json:"in_service_on"`
	Salvage            string            `json:"salvage_value"`
	LifeMonths         int               `json:"useful_life_months"`
	Depreciable        bool              `json:"depreciable"`
	CostAccount        Ref               `json:"cost_account"`
	AccumAccount       *Ref              `json:"accumulated_account"`
	ExpenseAccount     *Ref              `json:"expense_account"`
	Note               string            `json:"note"`
	Source             Source            `json:"source"`
	Monthly            string            `json:"monthly_depreciation"`
	FullyDepreciatedOn *string           `json:"fully_depreciated_on"`
	HasDepreciation    bool              `json:"has_depreciation"`
	Disposal           *Disposal         `json:"disposal"`
	History            []DepreciationRow `json:"depreciation"`
	Transfers          []TransferRow     `json:"transfers"`
	CreatedAt          string            `json:"created_at"`
	UpdatedAt          string            `json:"updated_at"`
}

func FromAsset(d dto.Asset) Asset {
	a := d.Asset
	if a == nil {
		return Asset{}
	}
	row := FromAssetRow(dto.AssetSummary{ID: a.ID.String(), AssetNo: a.AssetNo, Name: a.Data.Name, Category: d.Category,
		AcquiredOn: a.Data.AcquiredOn, Cost: a.Data.Cost, Accumulated: a.Accumulated, Department: d.Department, Location: a.Data.Location,
		Status: a.Status})
	out := Asset{AssetRow: row, InServiceOn: date(a.Data.InServiceOn), Salvage: str(a.Data.Salvage), LifeMonths: a.Data.LifeMonths,
		Depreciable: a.Depreciable, CostAccount: ref(d.CostAccount), AccumAccount: optRef(d.AccumAccount), ExpenseAccount: optRef(d.ExpenseAccount),
		Note: a.Data.Note, Monthly: str(d.Monthly), FullyDepreciatedOn: optDate(d.FullyDepreciatedOn), HasDepreciation: a.HasDepreciation(),
		Source: Source{Kind: string(a.Source.Kind), EntryNo: a.Source.EntryNo, LineNo: a.Source.LineNo, OpeningAsOf: optDate(a.Source.OpeningAsOf),
			OpeningAccumulated: str(a.Source.OpeningAccumulated)},
		History: make([]DepreciationRow, len(d.History)), Transfers: make([]TransferRow, len(d.Transfers)),
		CreatedAt: d.CreatedAt.Format(time.RFC3339), UpdatedAt: d.UpdatedAt.Format(time.RFC3339)}
	if a.Source.EntryID != nil {
		s := a.Source.EntryID.String()
		out.Source.EntryID = &s
	}
	if x := a.Disposal; x != nil {
		out.Disposal = &Disposal{Kind: string(x.Kind), Date: date(x.Date), Reference: x.Reference, Note: x.Note, Depreciation: str(x.Depreciation),
			BookValue: str(x.BookValue), EntryID: x.EntryID.String(), EntryNo: x.EntryNo}
		out.BookValue = "0"
	}
	for i, h := range d.History {
		out.History[i] = DepreciationRow{RunID: h.RunID, DocumentNo: h.DocumentNo, Date: date(h.Date), Amount: str(h.Amount), EntryID: h.EntryID,
			EntryNo: h.EntryNo}
	}
	for i, t := range d.Transfers {
		out.Transfers[i] = TransferRow{Date: date(t.Date), FromDepartment: optRef(t.FromDepartment), ToDepartment: optRef(t.ToDepartment),
			FromLocation: t.FromLocation, ToLocation: t.ToLocation, Note: t.Note, CreatedAt: t.CreatedAt.Format(time.RFC3339)}
	}
	return out
}

type SourceLine struct {
	EntryID     string `json:"entry_id"`
	EntryNo     string `json:"entry_no"`
	LineNo      int    `json:"line_no"`
	Date        string `json:"date"`
	Reference   string `json:"reference"`
	Description string `json:"description"`
	Account     Ref    `json:"account"`
	Category    Ref    `json:"category"`
	Amount      string `json:"amount"`
	Registered  string `json:"registered"`
	Remaining   string `json:"remaining"`
	Department  *Ref   `json:"department"`
	// Document: เอกสารซื้อ (null = ไม่ได้มาจากจัดซื้อ)
	Document *SourceDocument `json:"document"`
}

type SourceDocument struct {
	Type       string       `json:"type"`
	ID         string       `json:"id"`
	DocumentNo string       `json:"document_no"`
	Supplier   Ref          `json:"supplier"`
	Items      []SourceItem `json:"items"`
}

type SourceItem struct {
	Item        Ref    `json:"item"`
	Description string `json:"description"`
	Quantity    string `json:"quantity"`
	Amount      string `json:"amount"`
}

func FromSources(rows []dto.SourceLine) httpx.Data[[]SourceLine] {
	out := make([]SourceLine, len(rows))
	for i, x := range rows {
		out[i] = SourceLine{EntryID: x.EntryID, EntryNo: x.EntryNo, LineNo: x.LineNo, Date: date(x.Date), Reference: x.Reference,
			Description: x.Description, Account: ref(x.Account), Category: ref(x.Category), Amount: str(x.Amount), Registered: str(x.Registered),
			Remaining: str(x.Remaining), Department: optRef(x.Department)}
		if d := x.Document; d != nil {
			sd := &SourceDocument{Type: d.Type, ID: d.ID, DocumentNo: d.DocumentNo, Supplier: ref(d.Supplier), Items: make([]SourceItem, len(d.Items))}
			for j, it := range d.Items {
				sd.Items[j] = SourceItem{Item: ref(it.Item), Description: it.Description, Quantity: str(it.Quantity), Amount: str(it.Amount)}
			}
			out[i].Document = sd
		}
	}
	return httpx.Data[[]SourceLine]{Data: out}
}

// ---------- ค่าเสื่อมประจำเดือน ----------

type RunRow struct {
	ID         string `json:"id"`
	DocumentNo string `json:"document_no"`
	Year       int    `json:"year"`
	Month      int    `json:"month"`
	Date       string `json:"date"`
	Total      string `json:"total"`
	Status     string `json:"status"`
	EntryID    string `json:"entry_id"`
	EntryNo    string `json:"entry_no"`
	AssetCount int64  `json:"asset_count"`
	CreatedAt  string `json:"created_at"`
}

func FromRunRow(r dto.RunSummary) RunRow {
	return RunRow{ID: r.ID, DocumentNo: r.DocumentNo, Year: r.Year, Month: r.Month, Date: date(r.Date), Total: str(r.Total), Status: string(r.Status),
		EntryID: r.EntryID, EntryNo: r.EntryNo, AssetCount: r.AssetCount, CreatedAt: r.CreatedAt.Format(time.RFC3339)}
}

type RunLine struct {
	Asset      Ref    `json:"asset"`
	Category   Ref    `json:"category"`
	Amount     string `json:"amount"`
	Department *Ref   `json:"department"`
}

func runLines(lines []dto.RunLine) []RunLine {
	out := make([]RunLine, len(lines))
	for i, l := range lines {
		out[i] = RunLine{Asset: ref(l.Asset), Category: ref(l.Category), Amount: str(l.Amount), Department: optRef(l.Department)}
	}
	return out
}

type Run struct {
	RunRow
	Lines []RunLine `json:"lines"`
}

func FromRun(r dto.Run) Run { return Run{RunRow: FromRunRow(r.RunSummary), Lines: runLines(r.Lines)} }

type RunPreview struct {
	Year  int       `json:"year"`
	Month int       `json:"month"`
	Date  string    `json:"date"`
	Total string    `json:"total"`
	Lines []RunLine `json:"lines"`
}

func FromPreview(p dto.RunPreview) RunPreview {
	return RunPreview{Year: p.Year, Month: p.Month, Date: date(p.Date), Total: str(p.Total), Lines: runLines(p.Lines)}
}

// ---------- รายงาน ----------

type RegisterRow struct {
	ID          string `json:"id"`
	AssetNo     string `json:"asset_no"`
	Name        string `json:"name"`
	Category    Ref    `json:"category"`
	AcquiredOn  string `json:"acquired_on"`
	Cost        string `json:"cost"`
	Accumulated string `json:"accumulated_depreciation"`
	BookValue   string `json:"book_value"`
}

type RegisterTotals struct {
	Cost        string `json:"cost"`
	Accumulated string `json:"accumulated_depreciation"`
	BookValue   string `json:"book_value"`
}

type Register struct {
	Book   string         `json:"book"`
	AsOf   string         `json:"end_date"`
	Rows   []RegisterRow  `json:"rows"`
	Totals RegisterTotals `json:"totals"`
}

// RegisterBody: รายงานหนึ่งหน้า + meta ของการแบ่งหน้า (รูปแบบเดียวกับ collection)
type RegisterBody struct {
	Data Register   `json:"data"`
	Meta httpx.Meta `json:"meta"`
}

func FromRegister(book string, r dto.RegisterReport) RegisterBody {
	out := Register{Book: book, AsOf: date(r.AsOf), Rows: make([]RegisterRow, len(r.Rows)),
		Totals: RegisterTotals{Cost: str(r.TotalCost), Accumulated: str(r.TotalAccumulated), BookValue: str(r.TotalCost.Sub(r.TotalAccumulated))}}
	for i, x := range r.Rows {
		out.Rows[i] = RegisterRow{ID: x.ID, AssetNo: x.AssetNo, Name: x.Name, Category: ref(x.Category), AcquiredOn: date(x.AcquiredOn),
			Cost: str(x.Cost), Accumulated: str(x.Accumulated), BookValue: str(x.Cost.Sub(x.Accumulated))}
	}
	return RegisterBody{Data: out, Meta: httpx.Meta{Page: r.Page.Number, PageSize: r.Page.Size, Total: r.Total}}
}

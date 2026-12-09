// Package requests คือรูปแบบ JSON ขาเข้า / URL query ของ assets และการแปลงเป็น input ของ use case
//
// presentation validation: field ที่ต้องมี, รูปแบบ UUID / วันที่ / ตัวเลข / enum
// กฎธุรกิจ (ราคาซาก < ราคาทุน, ยอดของบรรทัดที่มา, ลงเรียงเดือน ฯลฯ) ตรวจใน domain / use case
package requests

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/assets/application/dto"
	"apexis/backend/internal/modules/assets/domain/entities"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
	"apexis/backend/internal/platform/listing"
	"apexis/backend/internal/platform/numeric"
)

// ErrValidation ถูก wrap พร้อมรายละเอียดที่ปลอดภัยต่อการแสดงให้ client (HTTP 400)
var ErrValidation = errors.New("validation failed")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrValidation}, args...)...)
}

func required(fields map[string]string) error {
	var missing []string
	for name, val := range fields {
		if strings.TrimSpace(val) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	slices.Sort(missing)
	return invalid("%s is required", strings.Join(missing, ", "))
}

func id[T ~[16]byte](field, raw string) (T, error) {
	v, err := vo.ParseID[T](raw)
	if err != nil {
		return T{}, invalid("%s must be a UUID", field)
	}
	return v, nil
}

func optionalID[T ~[16]byte](field string, raw *string) (*T, error) {
	if raw == nil || *raw == "" {
		return nil, nil
	}
	v, err := id[T](field, *raw)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func date(field, raw string) (time.Time, error) {
	d, err := listing.ParseDate(raw)
	if err != nil {
		return time.Time{}, invalid("%s must be YYYY-MM-DD", field)
	}
	return d, nil
}

func optionalDate(field, raw string) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	return date(field, raw)
}

// Decimal รับตัวเลขเป็น string ("12.5") หรือ number (12.5) — เก็บข้อความดิบแล้วแปลงแบบไม่ผ่าน float
type Decimal string

func (d *Decimal) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '"' {
		*d = Decimal(bytes.Trim(b, `"`))
	} else {
		*d = Decimal(b)
	}
	return nil
}

func (d *Decimal) optional(field string) (decimal.Decimal, error) {
	if d == nil || *d == "" || *d == "null" {
		return decimal.Zero, nil
	}
	v, ok := numeric.Parse(strings.TrimSpace(string(*d)))
	if !ok {
		return decimal.Zero, invalid("%s must be a decimal number (up to 18 integer digits and 6 decimal places)", field)
	}
	return v, nil
}

// ---------- ค่าตั้ง ----------

// Settings: PUT /fixed-asset-settings — แทนที่ทั้งก้อน (ไม่ส่ง = ไม่ตั้ง)
type Settings struct {
	JournalID         *string `json:"journal_id"`
	DisposalAccountID *string `json:"disposal_account_id"`
}

func (r Settings) ToSettings() (entities.Settings, error) {
	j, err := optionalID[vo.JournalID]("journal_id", r.JournalID)
	if err != nil {
		return entities.Settings{}, err
	}
	acc, err := optionalID[vo.AccountID]("disposal_account_id", r.DisposalAccountID)
	return entities.Settings{JournalID: j, DisposalAccountID: acc}, err
}

// ---------- หมวด ----------

// Category: POST / PUT /fixed-asset-categories — status ไม่ส่ง = active; หมวดที่ไม่คิดค่าเสื่อมไม่ต้องส่งบัญชีค่าเสื่อม / อายุ
type Category struct {
	Code             string  `json:"code"`
	Name             string  `json:"name"`
	CostAccountID    string  `json:"cost_account_id"`
	Depreciable      bool    `json:"depreciable"`
	AccumAccountID   *string `json:"accumulated_account_id"`
	ExpenseAccountID *string `json:"expense_account_id"`
	LifeMonths       int     `json:"useful_life_months"`
	Status           string  `json:"status"`
}

func (r Category) ToData(isCreate bool) (entities.CategoryData, error) {
	fields := map[string]string{"name": r.Name, "cost_account_id": r.CostAccountID}
	if isCreate {
		fields["code"] = r.Code
	}
	if err := required(fields); err != nil {
		return entities.CategoryData{}, err
	}
	cost, err := id[vo.AccountID]("cost_account_id", r.CostAccountID)
	if err != nil {
		return entities.CategoryData{}, err
	}
	d := entities.CategoryData{Code: r.Code, Name: r.Name, CostAccountID: cost, Depreciable: r.Depreciable, LifeMonths: r.LifeMonths,
		Status: vo.StatusActive}
	if r.Depreciable {
		if d.AccumAccountID, err = optionalID[vo.AccountID]("accumulated_account_id", r.AccumAccountID); err != nil {
			return d, err
		}
		if d.ExpenseAccountID, err = optionalID[vo.AccountID]("expense_account_id", r.ExpenseAccountID); err != nil {
			return d, err
		}
		if d.AccumAccountID == nil || d.ExpenseAccountID == nil || r.LifeMonths <= 0 {
			return d, invalid("accumulated_account_id, expense_account_id and useful_life_months are required when depreciable")
		}
	}
	if r.Status != "" {
		if d.Status, err = vo.ParseStatus(r.Status); err != nil {
			return d, invalid("status must be active or inactive")
		}
	}
	return d, nil
}

// ---------- ทรัพย์สิน ----------

// Asset: POST /fixed-assets (source + ข้อมูล) / PUT /fixed-assets/{id} (ข้อมูล)
//   - source=ledger: entry_id + line_no; ไม่ส่ง cost / acquired_on / department_id = ตามบรรทัดที่มา
//   - source=opening: opening_as_of + opening_accumulated (ค่าเสื่อมสะสม ณ วันนั้น)
//   - in_service_on ไม่ส่ง = acquired_on; useful_life_months ไม่ส่ง = ตามหมวด
type Asset struct {
	Source             string   `json:"source"`
	EntryID            string   `json:"entry_id"`
	LineNo             int      `json:"line_no"`
	OpeningAsOf        string   `json:"opening_as_of"`
	OpeningAccumulated *Decimal `json:"opening_accumulated"`
	Name               string   `json:"name"`
	CategoryID         string   `json:"category_id"`
	AcquiredOn         string   `json:"acquired_on"`
	InServiceOn        string   `json:"in_service_on"`
	Cost               *Decimal `json:"cost"`
	Salvage            *Decimal `json:"salvage_value"`
	LifeMonths         int      `json:"useful_life_months"`
	DepartmentID       *string  `json:"department_id"`
	Location           string   `json:"location"`
	Note               string   `json:"note"`
}

func (r Asset) data(ledger bool) (entities.AssetData, error) {
	fields := map[string]string{"name": r.Name, "category_id": r.CategoryID}
	if !ledger {
		fields["acquired_on"] = r.AcquiredOn
		fields["cost"] = ""
		if r.Cost != nil {
			fields["cost"] = string(*r.Cost)
		}
	}
	if err := required(fields); err != nil {
		return entities.AssetData{}, err
	}
	cat, err := id[vo.CategoryID]("category_id", r.CategoryID)
	if err != nil {
		return entities.AssetData{}, err
	}
	d := entities.AssetData{Name: r.Name, CategoryID: cat, LifeMonths: r.LifeMonths, Location: r.Location, Note: r.Note}
	if r.LifeMonths < 0 {
		return d, invalid("useful_life_months must not be negative")
	}
	if d.AcquiredOn, err = optionalDate("acquired_on", r.AcquiredOn); err != nil {
		return d, err
	}
	if d.InServiceOn, err = optionalDate("in_service_on", r.InServiceOn); err != nil {
		return d, err
	}
	if d.Cost, err = r.Cost.optional("cost"); err != nil {
		return d, err
	}
	if d.Salvage, err = r.Salvage.optional("salvage_value"); err != nil {
		return d, err
	}
	d.DepartmentID, err = optionalID[vo.DepartmentID]("department_id", r.DepartmentID)
	return d, err
}

func (r Asset) ToCreate(a dto.Actor) (dto.AssetInput, error) {
	kind, err := vo.ParseSourceKind(r.Source)
	if err != nil {
		return dto.AssetInput{}, invalid("source must be ledger or opening")
	}
	d, err := r.data(kind == vo.SourceLedger)
	if err != nil {
		return dto.AssetInput{}, err
	}
	src := entities.Source{Kind: kind}
	if kind == vo.SourceLedger {
		entry, err := id[vo.EntryID]("entry_id", r.EntryID)
		if err != nil {
			return dto.AssetInput{}, err
		}
		if r.LineNo <= 0 {
			return dto.AssetInput{}, invalid("line_no is required")
		}
		src.EntryID, src.LineNo = &entry, r.LineNo
	} else {
		if err := required(map[string]string{"opening_as_of": r.OpeningAsOf}); err != nil {
			return dto.AssetInput{}, err
		}
		asOf, err := date("opening_as_of", r.OpeningAsOf)
		if err != nil {
			return dto.AssetInput{}, err
		}
		src.OpeningAsOf = &asOf
		if src.OpeningAccumulated, err = r.OpeningAccumulated.optional("opening_accumulated"); err != nil {
			return dto.AssetInput{}, err
		}
	}
	return dto.AssetInput{Actor: a, Data: d, Source: src}, nil
}

func (r Asset) ToUpdate(a dto.Actor, assetID vo.AssetID) (dto.AssetInput, error) {
	d, err := r.data(false)
	return dto.AssetInput{Actor: a, ID: assetID, Data: d}, err
}

// Transfer: POST /fixed-assets/{id}/transfer — department_id ไม่ส่ง = ไม่ระบุแผนก
type Transfer struct {
	Date         string  `json:"date"`
	DepartmentID *string `json:"department_id"`
	Location     string  `json:"location"`
	Note         string  `json:"note"`
}

func (r Transfer) ToInput(a dto.Actor, assetID vo.AssetID) (dto.TransferInput, error) {
	if err := required(map[string]string{"date": r.Date}); err != nil {
		return dto.TransferInput{}, err
	}
	d, err := date("date", r.Date)
	if err != nil {
		return dto.TransferInput{}, err
	}
	dept, err := optionalID[vo.DepartmentID]("department_id", r.DepartmentID)
	return dto.TransferInput{Actor: a, ID: assetID, Date: d, DepartmentID: dept, Location: r.Location, Note: r.Note}, err
}

// Dispose: POST /fixed-assets/{id}/dispose — kind = sale | write_off
type Dispose struct {
	Kind      string `json:"kind"`
	Date      string `json:"date"`
	Reference string `json:"reference"`
	Note      string `json:"note"`
}

func (r Dispose) ToInput(a dto.Actor, assetID vo.AssetID) (dto.DisposeInput, error) {
	if err := required(map[string]string{"kind": r.Kind, "date": r.Date}); err != nil {
		return dto.DisposeInput{}, err
	}
	kind, err := vo.ParseDisposalKind(r.Kind)
	if err != nil {
		return dto.DisposeInput{}, invalid("kind must be sale or write_off")
	}
	d, err := date("date", r.Date)
	if err != nil {
		return dto.DisposeInput{}, err
	}
	return dto.DisposeInput{Actor: a, ID: assetID, Data: entities.DisposalData{Kind: kind, Date: d, Reference: r.Reference, Note: r.Note}}, nil
}

// Run: POST /depreciation-runs
type Run struct {
	Year  int `json:"year"`
	Month int `json:"month"`
}

func (r Run) ToInput(a dto.Actor) (dto.RunInput, error) {
	if r.Month < 1 || r.Month > 12 || r.Year < 1900 || r.Year > 9999 {
		return dto.RunInput{}, invalid("year and month are required (month 1-12)")
	}
	return dto.RunInput{Actor: a, Year: r.Year, Month: r.Month}, nil
}

// ---------- URL query ----------

type query struct {
	v   url.Values
	err error
}

func parse[T any](q *query, fn func() (T, error)) T {
	var zero T
	if q.err != nil {
		return zero
	}
	v, err := fn()
	if err != nil {
		q.err = err
		return zero
	}
	return v
}

func (q *query) search() string {
	return parse(q, func() (string, error) { return listing.ParseSearch(q.v) })
}

func (q *query) sort(keys []string, def []listing.Sort) []listing.Sort {
	return parse(q, func() ([]listing.Sort, error) { return listing.ParseSort(q.v, keys, def) })
}

func (q *query) page() listing.Page {
	return parse(q, func() (listing.Page, error) { return listing.ParsePage(q.v) })
}

func (q *query) category() *vo.CategoryID {
	return parse(q, func() (*vo.CategoryID, error) {
		return listing.ParseOptional(q.v, "category_id", vo.ParseID[vo.CategoryID])
	})
}

func (q *query) number(key string) *int {
	return parse(q, func() (*int, error) {
		return listing.ParseOptional(q.v, key, func(s string) (int, error) {
			n, err := strconv.Atoi(s)
			if err != nil {
				return 0, fmt.Errorf("%w: %s must be a number", listing.ErrInvalidQuery, key)
			}
			return n, nil
		})
	})
}

// GET /fixed-asset-categories?q=&status=&sort=code|name|updated_at&page=&page_size=
func ParseCategoryFilter(v url.Values) (dto.CategoryFilter, error) {
	q := &query{v: v}
	f := dto.CategoryFilter{Search: q.search(),
		Status: parse(q, func() ([]vo.Status, error) { return listing.ParseList(v, "status", vo.ParseStatus) }),
		Sort:   q.sort(dto.CategorySortKeys, dto.DefaultCategorySort), Page: q.page()}
	return f, q.err
}

// GET /fixed-assets?q=&category_id=&department_id=&status=&sort=asset_no|name|acquired_on|cost&page=&page_size=
func ParseAssetFilter(v url.Values) (dto.AssetFilter, error) {
	q := &query{v: v}
	f := dto.AssetFilter{Search: q.search(), CategoryID: q.category(),
		DepartmentID: parse(q, func() (*vo.DepartmentID, error) {
			return listing.ParseOptional(v, "department_id", vo.ParseID[vo.DepartmentID])
		}),
		Status: parse(q, func() ([]vo.AssetStatus, error) { return listing.ParseList(v, "status", vo.ParseAssetStatus) }),
		Sort:   q.sort(dto.AssetSortKeys, dto.DefaultAssetSort), Page: q.page()}
	return f, q.err
}

// GET /fixed-asset-sources?category_id=&from=&to=
func ParseSourceFilter(v url.Values) (dto.SourceFilter, error) {
	q := &query{v: v}
	f := dto.SourceFilter{CategoryID: q.category()}
	if q.err == nil {
		f.From, f.To, q.err = listing.ParseDateRange(v, "from", "to")
	}
	return f, q.err
}

// GET /depreciation-runs?year=&status=&sort=period|created_at&page=&page_size=
func ParseRunFilter(v url.Values) (dto.RunFilter, error) {
	q := &query{v: v}
	f := dto.RunFilter{Year: q.number("year"),
		Status: parse(q, func() ([]vo.RunStatus, error) { return listing.ParseList(v, "status", vo.ParseRunStatus) }),
		Sort:   q.sort(dto.RunSortKeys, dto.DefaultRunSort), Page: q.page()}
	return f, q.err
}

// GET /depreciation-runs/preview?year=&month=
func ParsePeriod(v url.Values) (int, int, error) {
	q := &query{v: v}
	y, m := q.number("year"), q.number("month")
	if q.err != nil {
		return 0, 0, q.err
	}
	if y == nil || m == nil {
		return 0, 0, fmt.Errorf("%w: year and month are required", listing.ErrInvalidQuery)
	}
	return *y, *m, nil
}

// GET /reports?book=fixed-asset-register&end_date=&category_id=&q=&page=&page_size= — end_date ไม่ส่ง = วันนี้
func ParseRegisterFilter(v url.Values, today time.Time) (dto.RegisterFilter, error) {
	q := &query{v: v}
	f := dto.RegisterFilter{AsOf: today, CategoryID: q.category(), Search: q.search(), Page: q.page()}
	if raw := v.Get("end_date"); raw != "" && q.err == nil {
		d, err := listing.ParseDate(raw)
		if err != nil {
			return f, fmt.Errorf("%w: end_date must be YYYY-MM-DD", listing.ErrInvalidQuery)
		}
		f.AsOf = d
	}
	return f, q.err
}

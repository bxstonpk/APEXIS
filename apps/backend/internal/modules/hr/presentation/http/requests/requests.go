// Package requests คือรูปแบบ JSON ขาเข้า / URL query ของ hr และการแปลงเป็น input ของ use case
//
// presentation validation: field ที่ต้องมี, รูปแบบ UUID / วันที่ / ตัวเลข / enum
// กฎธุรกิจ (1 วัน 1 โครงการ, ครึ่งวัน, รอบที่อนุมัติแล้ว ฯลฯ) ตรวจใน domain / use case
package requests

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/domain/entities"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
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

func (d *Decimal) parse(field string) (*decimal.Decimal, error) {
	if d == nil || *d == "" || *d == "null" {
		return nil, nil
	}
	v, ok := numeric.Parse(strings.TrimSpace(string(*d)))
	if !ok {
		return nil, invalid("%s must be a decimal number (up to 18 integer digits and 6 decimal places)", field)
	}
	return &v, nil
}

func (d *Decimal) required(field string) (decimal.Decimal, error) {
	v, err := d.parse(field)
	if err != nil {
		return decimal.Zero, err
	}
	if v == nil {
		return decimal.Zero, invalid("%s is required", field)
	}
	return *v, nil
}

func (d *Decimal) optional(field string, def decimal.Decimal) (decimal.Decimal, error) {
	v, err := d.parse(field)
	if err != nil || v == nil {
		return def, err
	}
	return *v, nil
}

// ---------- ค่าตั้ง ----------

// Settings: PUT /hr-settings — แทนที่ทั้งก้อน (ไม่ส่ง = ไม่ตั้ง)
type Settings struct {
	JournalID        *string `json:"journal_id"`
	LaborAccountID   *string `json:"labor_account_id"`
	PayableAccountID *string `json:"payable_account_id"`
	AdvanceAccountID *string `json:"advance_account_id"`
}

func (r Settings) ToSettings() (entities.Settings, error) {
	var s entities.Settings
	var err error
	if s.JournalID, err = optionalID[vo.JournalID]("journal_id", r.JournalID); err != nil {
		return s, err
	}
	if s.LaborAccountID, err = optionalID[vo.AccountID]("labor_account_id", r.LaborAccountID); err != nil {
		return s, err
	}
	if s.PayableAccountID, err = optionalID[vo.AccountID]("payable_account_id", r.PayableAccountID); err != nil {
		return s, err
	}
	s.AdvanceAccountID, err = optionalID[vo.AccountID]("advance_account_id", r.AdvanceAccountID)
	return s, err
}

// ---------- ผู้รับเหมา ----------

type Bank struct {
	BankName    string `json:"bank_name"`
	AccountNo   string `json:"account_no"`
	AccountName string `json:"account_name"`
}

// Contractor: POST / PUT /hr-contractors — tax_type: individual / juristic; wht_rate ไม่ส่ง = 3; status ไม่ส่ง = active
type Contractor struct {
	Code     string   `json:"code"`
	Name     string   `json:"name"`
	TaxType  string   `json:"tax_type"`
	TaxID    string   `json:"tax_id"`
	BranchNo string   `json:"branch_no"`
	Address  string   `json:"address"`
	Phone    string   `json:"phone"`
	Bank     *Bank    `json:"bank"`
	WhtRate  *Decimal `json:"wht_rate"`
	Note     string   `json:"note"`
	Status   string   `json:"status"`
}

func (r Contractor) ToInput(a dto.Actor) (dto.ContractorInput, error) {
	out := dto.ContractorInput{Actor: a}
	if err := required(map[string]string{"code": r.Code, "name": r.Name, "tax_type": r.TaxType}); err != nil {
		return out, err
	}
	tt, err := vo.ParseTaxType(r.TaxType)
	if err != nil {
		return out, invalid("tax_type must be individual or juristic")
	}
	var status vo.Status
	if r.Status != "" {
		if status, err = vo.ParseStatus(r.Status); err != nil {
			return out, invalid("status must be active or inactive")
		}
	}
	rate, err := r.WhtRate.optional("wht_rate", entities.DefaultWhtRate)
	if err != nil {
		return out, err
	}
	out.Data = entities.ContractorData{Code: r.Code, Name: r.Name, TaxType: tt, TaxID: r.TaxID, BranchNo: r.BranchNo, Address: r.Address,
		Phone: r.Phone, WhtRate: rate, Note: r.Note, Status: status}
	if r.Bank != nil {
		out.Data.Bank = entities.BankAccount{BankName: r.Bank.BankName, AccountNo: r.Bank.AccountNo, AccountName: r.Bank.AccountName}
	}
	return out, nil
}

// Rate: POST / PUT /hr-contractors/{id}/rates — project_site_id ไม่ส่ง = อัตราทั่วไป; ot_hourly_rate ไม่ส่ง = 0
type Rate struct {
	ProjectSiteID *string  `json:"project_site_id"`
	EffectiveFrom string   `json:"effective_from"`
	DailyRate     *Decimal `json:"daily_rate"`
	OtHourlyRate  *Decimal `json:"ot_hourly_rate"`
	Note          string   `json:"note"`
}

func (r Rate) ToInput(a dto.Actor, contractorID vo.ContractorID) (dto.RateInput, error) {
	out := dto.RateInput{Actor: a, ContractorID: contractorID}
	var err error
	if out.Data.ProjectSiteID, err = optionalID[vo.ProjectSiteID]("project_site_id", r.ProjectSiteID); err != nil {
		return out, err
	}
	if out.Data.EffectiveFrom, err = date("effective_from", r.EffectiveFrom); err != nil {
		return out, err
	}
	if out.Data.DailyRate, err = r.DailyRate.required("daily_rate"); err != nil {
		return out, err
	}
	if out.Data.OtHourlyRate, err = r.OtHourlyRate.optional("ot_hourly_rate", decimal.Zero); err != nil {
		return out, err
	}
	out.Data.Note = r.Note
	return out, nil
}

// ---------- ลงงาน ----------

type DayEntry struct {
	ContractorID  string   `json:"contractor_id"`
	Kind          string   `json:"kind"`
	ProjectSiteID *string  `json:"project_site_id"`
	Days          *Decimal `json:"days"`
	OtHours       *Decimal `json:"ot_hours"`
	Note          string   `json:"note"`
}

// DaySheet: PUT /hr-day-sheets — แทนที่ลงงานทั้งวัน; kind: work (+ project_site_id, days 1 / 0.5 ไม่ส่ง = 1, ot_hours) / leave / absent
type DaySheet struct {
	Date    string     `json:"date"`
	Entries []DayEntry `json:"entries"`
}

func (r DaySheet) ToInput(a dto.Actor) (dto.DaySheetInput, error) {
	out := dto.DaySheetInput{Actor: a}
	var err error
	if out.Date, err = date("date", r.Date); err != nil {
		return out, err
	}
	out.Entries = make([]entities.WorkLog, len(r.Entries))
	for i, e := range r.Entries {
		n := i + 1
		w := entities.WorkLog{Note: e.Note}
		if w.ContractorID, err = id[vo.ContractorID](fmt.Sprintf("entries[%d].contractor_id", n), e.ContractorID); err != nil {
			return out, err
		}
		kind := e.Kind
		if kind == "" {
			kind = string(vo.WorkDay)
		}
		if w.Kind, err = vo.ParseWorkKind(kind); err != nil {
			return out, invalid("entries[%d].kind must be work, leave or absent", n)
		}
		if w.ProjectSiteID, err = optionalID[vo.ProjectSiteID](fmt.Sprintf("entries[%d].project_site_id", n), e.ProjectSiteID); err != nil {
			return out, err
		}
		if w.Days, err = e.Days.optional(fmt.Sprintf("entries[%d].days", n), decimal.NewFromInt(1)); err != nil {
			return out, err
		}
		if w.OtHours, err = e.OtHours.optional(fmt.Sprintf("entries[%d].ot_hours", n), decimal.Zero); err != nil {
			return out, err
		}
		out.Entries[i] = w
	}
	return out, nil
}

// GET /hr-day-sheets?date=YYYY-MM-DD
func ParseDay(v url.Values) (time.Time, error) { return date("date", v.Get("date")) }

// GET /hr-calendar?from=&to=&project_site_id=&contractor_id= (ช่วง ≤ 31 วัน)
func ParseCalendarQuery(v url.Values) (dto.CalendarQuery, error) {
	q := &query{v: v}
	out := dto.CalendarQuery{ProjectSiteID: optional[vo.ProjectSiteID](q, "project_site_id"), ContractorID: optional[vo.ContractorID](q, "contractor_id")}
	if q.err != nil {
		return out, q.err
	}
	var err error
	if out.From, err = date("from", v.Get("from")); err != nil {
		return out, err
	}
	out.To, err = date("to", v.Get("to"))
	return out, err
}

// ---------- เงินเบิก ----------

// Advance: POST /hr-advances — จ่ายจากกองทุนเงินสดย่อย fund_id ทันที
type Advance struct {
	ContractorID string   `json:"contractor_id"`
	Date         string   `json:"date"`
	Amount       *Decimal `json:"amount"`
	FundID       string   `json:"fund_id"`
	Note         string   `json:"note"`
}

func (r Advance) ToInput(a dto.Actor) (dto.AdvanceInput, error) {
	out := dto.AdvanceInput{Actor: a}
	var err error
	d := &out.Data
	if d.ContractorID, err = id[vo.ContractorID]("contractor_id", r.ContractorID); err != nil {
		return out, err
	}
	if d.FundID, err = id[vo.FundID]("fund_id", r.FundID); err != nil {
		return out, err
	}
	if d.Date, err = date("date", r.Date); err != nil {
		return out, err
	}
	if d.Amount, err = r.Amount.required("amount"); err != nil {
		return out, err
	}
	d.Note = r.Note
	return out, nil
}

// GET /hr-advances?q=&contractor_id=&status=&outstanding=true&from=&to=&sort=date|document_no|amount&page=&page_size=
func ParseAdvanceFilter(v url.Values) (dto.AdvanceFilter, error) {
	q := &query{v: v}
	f := dto.AdvanceFilter{Search: q.search(), ContractorID: optional[vo.ContractorID](q, "contractor_id"),
		Status: parse(q, func() ([]vo.AdvanceStatus, error) { return listing.ParseList(v, "status", vo.ParseAdvanceStatus) }),
		Sort:   q.sort(dto.AdvanceSortKeys, dto.DefaultAdvanceSort), Page: q.page()}
	f.From, f.To = q.dates("from", "to")
	if raw := v.Get("outstanding"); raw != "" && q.err == nil {
		f.Outstanding, q.err = listing.ParseBool(raw)
	}
	return f, q.err
}

// ---------- งานเหมา ----------

// Job: POST / PUT /hr-jobs
type Job struct {
	ContractorID  string   `json:"contractor_id"`
	ProjectSiteID string   `json:"project_site_id"`
	Date          string   `json:"date"`
	Description   string   `json:"description"`
	Quantity      *Decimal `json:"quantity"`
	Unit          string   `json:"unit"`
	UnitPrice     *Decimal `json:"unit_price"`
}

func (r Job) ToInput(a dto.Actor) (dto.JobInput, error) {
	out := dto.JobInput{Actor: a}
	var err error
	d := &out.Data
	if d.ContractorID, err = id[vo.ContractorID]("contractor_id", r.ContractorID); err != nil {
		return out, err
	}
	if d.ProjectSiteID, err = id[vo.ProjectSiteID]("project_site_id", r.ProjectSiteID); err != nil {
		return out, err
	}
	if d.Date, err = date("date", r.Date); err != nil {
		return out, err
	}
	if d.Quantity, err = r.Quantity.optional("quantity", decimal.NewFromInt(1)); err != nil {
		return out, err
	}
	if d.UnitPrice, err = r.UnitPrice.required("unit_price"); err != nil {
		return out, err
	}
	d.Description, d.Unit = r.Description, r.Unit
	return out, nil
}

// ---------- ประเภทเงินบวก / หัก ----------

type AdjustmentType struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	AccountID string `json:"account_id"`
	Status    string `json:"status"`
}

func (r AdjustmentType) ToInput(a dto.Actor) (dto.AdjustmentTypeInput, error) {
	out := dto.AdjustmentTypeInput{Actor: a}
	if err := required(map[string]string{"code": r.Code, "name": r.Name, "kind": r.Kind}); err != nil {
		return out, err
	}
	kind, err := vo.ParseAdjustmentKind(r.Kind)
	if err != nil {
		return out, invalid("kind must be addition or deduction")
	}
	acc, err := id[vo.AccountID]("account_id", r.AccountID)
	if err != nil {
		return out, err
	}
	var status vo.Status
	if r.Status != "" {
		if status, err = vo.ParseStatus(r.Status); err != nil {
			return out, invalid("status must be active or inactive")
		}
	}
	out.Data = entities.AdjustmentTypeData{Code: r.Code, Name: r.Name, Kind: kind, AccountID: acc, Status: status}
	return out, nil
}

// ---------- ใบสรุปค่าแรง ----------

// PayRun: POST /hr-pay-runs — period_start = วันที่ 1 หรือ 16
type PayRun struct {
	PeriodStart string `json:"period_start"`
	Description string `json:"description"`
}

func (r PayRun) ToInput(a dto.Actor) (dto.PayRunInput, error) {
	start, err := date("period_start", r.PeriodStart)
	return dto.PayRunInput{Actor: a, PeriodStart: start, Description: r.Description}, err
}

type Adjustment struct {
	ContractorID string   `json:"contractor_id"`
	TypeID       string   `json:"type_id"`
	Amount       *Decimal `json:"amount"`
	Note         string   `json:"note"`
}

// PayRunUpdate: PUT /hr-pay-runs/{id} (ร่าง) — adjustments แทนที่ทั้งชุด
type PayRunUpdate struct {
	Description string       `json:"description"`
	Adjustments []Adjustment `json:"adjustments"`
}

func (r PayRunUpdate) ToInput(a dto.Actor, runID vo.PayRunID) (dto.PayRunUpdate, error) {
	out := dto.PayRunUpdate{Actor: a, ID: runID, Description: r.Description, Adjustments: make([]entities.Adjustment, len(r.Adjustments))}
	for i, x := range r.Adjustments {
		n := i + 1
		var adj entities.Adjustment
		var err error
		if adj.ContractorID, err = id[vo.ContractorID](fmt.Sprintf("adjustments[%d].contractor_id", n), x.ContractorID); err != nil {
			return out, err
		}
		if adj.TypeID, err = id[vo.AdjustmentTypeID](fmt.Sprintf("adjustments[%d].type_id", n), x.TypeID); err != nil {
			return out, err
		}
		if adj.Amount, err = x.Amount.required(fmt.Sprintf("adjustments[%d].amount", n)); err != nil {
			return out, err
		}
		adj.Note = x.Note
		out.Adjustments[i] = adj
	}
	return out, nil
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

func optional[T ~[16]byte](q *query, key string) *T {
	return parse(q, func() (*T, error) { return listing.ParseOptional(q.v, key, vo.ParseID[T]) })
}

func (q *query) dates(from, to string) (*time.Time, *time.Time) {
	if q.err != nil {
		return nil, nil
	}
	a, b, err := listing.ParseDateRange(q.v, from, to)
	q.err = err
	return a, b
}

// GET /hr-contractors?q=&status=&tax_type=&sort=code|name|updated_at&page=&page_size=
func ParseContractorFilter(v url.Values) (dto.ContractorFilter, error) {
	q := &query{v: v}
	f := dto.ContractorFilter{Search: q.search(),
		Status:  parse(q, func() ([]vo.Status, error) { return listing.ParseList(v, "status", vo.ParseStatus) }),
		TaxType: parse(q, func() ([]vo.TaxType, error) { return listing.ParseList(v, "tax_type", vo.ParseTaxType) }),
		Sort:    q.sort(dto.ContractorSortKeys, dto.DefaultContractorSort), Page: q.page()}
	return f, q.err
}

// GET /hr-jobs?q=&contractor_id=&project_site_id=&from=&to=&sort=date|amount|created_at&page=&page_size=
func ParseJobFilter(v url.Values) (dto.JobFilter, error) {
	q := &query{v: v}
	f := dto.JobFilter{Search: q.search(), ContractorID: optional[vo.ContractorID](q, "contractor_id"),
		ProjectSiteID: optional[vo.ProjectSiteID](q, "project_site_id"), Sort: q.sort(dto.JobSortKeys, dto.DefaultJobSort), Page: q.page()}
	f.From, f.To = q.dates("from", "to")
	return f, q.err
}

// GET /hr-adjustment-types?q=&kind=&status=&sort=code|name&page=&page_size=
func ParseAdjustmentTypeFilter(v url.Values) (dto.AdjustmentTypeFilter, error) {
	q := &query{v: v}
	f := dto.AdjustmentTypeFilter{Search: q.search(),
		Kind:   parse(q, func() ([]vo.AdjustmentKind, error) { return listing.ParseList(v, "kind", vo.ParseAdjustmentKind) }),
		Status: parse(q, func() ([]vo.Status, error) { return listing.ParseList(v, "status", vo.ParseStatus) }),
		Sort:   q.sort(dto.AdjustmentTypeSortKeys, dto.DefaultAdjustmentSort), Page: q.page()}
	return f, q.err
}

// GET /hr-pay-runs?q=&status=&from=&to=&sort=period|document_no|created_at&page=&page_size= (from / to = วันเริ่มรอบ)
func ParsePayRunFilter(v url.Values) (dto.PayRunFilter, error) {
	q := &query{v: v}
	f := dto.PayRunFilter{Search: q.search(),
		Status: parse(q, func() ([]vo.PayRunStatus, error) { return listing.ParseList(v, "status", vo.ParsePayRunStatus) }),
		Sort:   q.sort(dto.PayRunSortKeys, dto.DefaultPayRunSort), Page: q.page()}
	f.From, f.To = q.dates("from", "to")
	return f, q.err
}

// ParseReportFilter: GET /reports?book=hr-...&start_date=&end_date=&project_site_id=&contractor_id=
// needRange: ต้องมีช่วงวันที่ (ค่าแรงค้างจ่ายไม่บังคับ = ทุกรอบ)
func ParseReportFilter(v url.Values, needRange bool) (dto.ReportFilter, error) {
	q := &query{v: v}
	f := dto.ReportFilter{ProjectSiteID: optional[vo.ProjectSiteID](q, "project_site_id"), ContractorID: optional[vo.ContractorID](q, "contractor_id")}
	from, to := q.dates("start_date", "end_date")
	if q.err != nil {
		return f, q.err
	}
	if needRange && (from == nil || to == nil) {
		return f, invalid("start_date and end_date are required")
	}
	if from != nil {
		f.From = *from
	}
	if to != nil {
		f.To = *to
	}
	return f, nil
}

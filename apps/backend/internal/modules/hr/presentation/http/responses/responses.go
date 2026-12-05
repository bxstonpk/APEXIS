// Package responses คือรูปแบบ JSON ขาออกของ hr (Response DTO — ไม่เปิดเผย gorm model)
// ตัวเลขเป็น string (ไม่เสียความแม่นยำ), วันที่ YYYY-MM-DD, เวลาเป็น RFC 3339
package responses

import (
	"time"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/domain/entities"
)

func str(d decimal.Decimal) string { return d.String() }

func date(t time.Time) string { return t.Format(time.DateOnly) }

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

type UserRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func optUser(r *dto.Ref) *UserRef {
	if r == nil {
		return nil
	}
	return &UserRef{ID: r.ID, Name: r.Name}
}

func list[A any, B any](in []A, fn func(A) B) []B {
	out := make([]B, len(in))
	for i, x := range in {
		out[i] = fn(x)
	}
	return out
}

// ---------- ค่าตั้ง ----------

type Settings struct {
	Journal        *Ref `json:"journal"`
	LaborAccount   *Ref `json:"labor_account"`
	PayableAccount *Ref `json:"payable_account"`
	AdvanceAccount *Ref `json:"advance_account"`
}

func FromSettings(s dto.Settings) Settings {
	return Settings{Journal: optRef(s.Journal), LaborAccount: optRef(s.LaborAccount), PayableAccount: optRef(s.PayableAccount),
		AdvanceAccount: optRef(s.AdvanceAccount)}
}

// ---------- ผู้รับเหมา ----------

type Bank struct {
	BankName    string `json:"bank_name"`
	AccountNo   string `json:"account_no"`
	AccountName string `json:"account_name"`
}

type Contractor struct {
	ID        string    `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	TaxType   string    `json:"tax_type"`
	TaxID     string    `json:"tax_id"`
	BranchNo  string    `json:"branch_no"`
	Address   string    `json:"address"`
	Phone     string    `json:"phone"`
	Bank      Bank      `json:"bank"`
	WhtRate   string    `json:"wht_rate"`
	Note      string    `json:"note"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func FromContractor(c dto.Contractor) Contractor {
	return Contractor{ID: c.ID, Code: c.Code, Name: c.Name, TaxType: string(c.TaxType), TaxID: c.TaxID, BranchNo: c.BranchNo,
		Address: c.Address, Phone: c.Phone, Bank: Bank{BankName: c.Bank.BankName, AccountNo: c.Bank.AccountNo, AccountName: c.Bank.AccountName},
		WhtRate: str(c.WhtRate), Note: c.Note, Status: string(c.Status), CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
}

type Rate struct {
	ID            string `json:"id"`
	Project       *Ref   `json:"project"`
	EffectiveFrom string `json:"effective_from"`
	DailyRate     string `json:"daily_rate"`
	OtHourlyRate  string `json:"ot_hourly_rate"`
	Note          string `json:"note"`
}

func FromRates(in []dto.Rate) []Rate {
	return list(in, func(r dto.Rate) Rate {
		return Rate{ID: r.ID, Project: optRef(r.Project), EffectiveFrom: date(r.EffectiveFrom), DailyRate: str(r.DailyRate),
			OtHourlyRate: str(r.OtHourlyRate), Note: r.Note}
	})
}

// ---------- ลงงาน ----------

type DayEntry struct {
	Kind    string `json:"kind"`
	Project *Ref   `json:"project"`
	Days    string `json:"days"`
	OtHours string `json:"ot_hours"`
	Note    string `json:"note"`
}

func dayEntry(e dto.DayEntry) DayEntry {
	return DayEntry{Kind: string(e.Kind), Project: optRef(e.Project), Days: str(e.Days), OtHours: str(e.OtHours), Note: e.Note}
}

type DayRow struct {
	Contractor Ref       `json:"contractor"`
	Status     string    `json:"status"`
	Entry      *DayEntry `json:"entry"`
}

type LockedPeriod struct {
	Start      string `json:"start"`
	End        string `json:"end"`
	DocumentNo string `json:"document_no"`
}

func locked(l dto.LockedPeriod) LockedPeriod {
	return LockedPeriod{Start: date(l.Start), End: date(l.End), DocumentNo: l.DocumentNo}
}

type DaySheet struct {
	Date   string        `json:"date"`
	Locked *LockedPeriod `json:"locked"`
	Rows   []DayRow      `json:"rows"`
}

func FromDaySheet(d dto.DaySheet) DaySheet {
	out := DaySheet{Date: date(d.Date), Rows: list(d.Rows, func(r dto.DayRow) DayRow {
		row := DayRow{Contractor: ref(r.Contractor), Status: string(r.Status)}
		if r.Entry != nil {
			e := dayEntry(*r.Entry)
			row.Entry = &e
		}
		return row
	})}
	if d.Locked != nil {
		l := locked(*d.Locked)
		out.Locked = &l
	}
	return out
}

type CalendarDay struct {
	Date string `json:"date"`
	DayEntry
}

type CalendarRow struct {
	Contractor Ref           `json:"contractor"`
	Days       []CalendarDay `json:"days"`
}

type Calendar struct {
	From   string         `json:"from"`
	To     string         `json:"to"`
	Rows   []CalendarRow  `json:"rows"`
	Locked []LockedPeriod `json:"locked"`
}

func FromCalendar(c dto.Calendar) Calendar {
	return Calendar{From: date(c.From), To: date(c.To), Locked: list(c.Locked, locked), Rows: list(c.Rows, func(r dto.CalendarRow) CalendarRow {
		return CalendarRow{Contractor: ref(r.Contractor), Days: list(r.Days, func(d dto.CalendarDay) CalendarDay {
			return CalendarDay{Date: date(d.Date), DayEntry: dayEntry(d.DayEntry)}
		})}
	})}
}

// ---------- เงินเบิก ----------

type DocRef struct {
	ID         string `json:"id"`
	DocumentNo string `json:"document_no"`
}

type AdvanceDeduction struct {
	PayRun DocRef `json:"pay_run"`
	Amount string `json:"amount"`
}

type Advance struct {
	ID          string             `json:"id"`
	DocumentNo  string             `json:"document_no"`
	Contractor  Ref                `json:"contractor"`
	Date        string             `json:"date"`
	Amount      string             `json:"amount"`
	Deducted    string             `json:"deducted"`
	Outstanding string             `json:"outstanding"`
	FundID      string             `json:"fund_id"`
	Voucher     DocRef             `json:"voucher"`
	Note        string             `json:"note"`
	Status      string             `json:"status"`
	Deductions  []AdvanceDeduction `json:"deductions"`
	CreatedAt   time.Time          `json:"created_at"`
}

func FromAdvance(a dto.Advance) Advance {
	return Advance{ID: a.ID, DocumentNo: a.DocumentNo, Contractor: ref(a.Contractor), Date: date(a.Date), Amount: str(a.Amount),
		Deducted: str(a.Deducted), Outstanding: str(a.Outstanding), FundID: a.FundID, Voucher: DocRef{ID: a.Voucher.ID, DocumentNo: a.Voucher.Code},
		Note: a.Note, Status: string(a.Status), CreatedAt: a.CreatedAt,
		Deductions: list(a.Deductions, func(d dto.AdvanceDeduction) AdvanceDeduction {
			return AdvanceDeduction{PayRun: DocRef{ID: d.PayRun.ID, DocumentNo: d.PayRun.Code}, Amount: str(d.Amount)}
		})}
}

// ---------- งานเหมา ----------

type Job struct {
	ID          string    `json:"id"`
	Contractor  Ref       `json:"contractor"`
	Project     Ref       `json:"project"`
	Date        string    `json:"date"`
	Description string    `json:"description"`
	Quantity    string    `json:"quantity"`
	Unit        string    `json:"unit"`
	UnitPrice   string    `json:"unit_price"`
	Amount      string    `json:"amount"`
	Locked      bool      `json:"locked"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func FromJob(j dto.Job) Job {
	return Job{ID: j.ID, Contractor: ref(j.Contractor), Project: ref(j.Project), Date: date(j.Date), Description: j.Description,
		Quantity: str(j.Quantity), Unit: j.Unit, UnitPrice: str(j.UnitPrice), Amount: str(j.Amount), Locked: j.Locked,
		CreatedAt: j.CreatedAt, UpdatedAt: j.UpdatedAt}
}

// ---------- ประเภทเงินบวก / หัก ----------

type AdjustmentType struct {
	ID      string `json:"id"`
	Code    string `json:"code"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Account Ref    `json:"account"`
	Status  string `json:"status"`
}

func FromAdjustmentType(t dto.AdjustmentType) AdjustmentType {
	return AdjustmentType{ID: t.ID, Code: t.Code, Name: t.Name, Kind: string(t.Kind), Account: ref(t.Account), Status: string(t.Status)}
}

// ---------- ใบสรุปค่าแรง ----------

type Totals struct {
	Days       string `json:"days"`
	OtHours    string `json:"ot_hours"`
	Labor      string `json:"labor"`
	Ot         string `json:"ot"`
	LumpSum    string `json:"lump_sum"`
	Additions  string `json:"additions"`
	Deductions string `json:"deductions"`
	Advance    string `json:"advance"`
	Net        string `json:"net"`
}

func totals(t entities.Totals) Totals {
	return Totals{Days: str(t.Days), OtHours: str(t.OtHours), Labor: str(t.Labor), Ot: str(t.Ot), LumpSum: str(t.LumpSum),
		Additions: str(t.Additions), Deductions: str(t.Deductions), Advance: str(t.Advance), Net: str(t.Net)}
}

type SlipProject struct {
	Project Ref    `json:"project"`
	Days    string `json:"days"`
	OtHours string `json:"ot_hours"`
	Labor   string `json:"labor"`
	Ot      string `json:"ot"`
	LumpSum string `json:"lump_sum"`
	Total   string `json:"total"`
}

type SlipAdjustment struct {
	Type   Ref    `json:"type"`
	Kind   string `json:"kind"`
	Amount string `json:"amount"`
	Note   string `json:"note"`
}

type SlipAdvance struct {
	ID         string `json:"id"`
	DocumentNo string `json:"document_no"`
	Date       string `json:"date"`
	Amount     string `json:"amount"`
}

type MissingRate struct {
	Project Ref    `json:"project"`
	Date    string `json:"date"`
}

type Slip struct {
	ID          *string          `json:"id"` // ร่าง = null
	Contractor  Ref              `json:"contractor"`
	TaxType     string           `json:"tax_type"`
	TaxID       string           `json:"tax_id"`
	BranchNo    string           `json:"branch_no"`
	Address     string           `json:"address"`
	Days        string           `json:"days"`
	OtHours     string           `json:"ot_hours"`
	Labor       string           `json:"labor"`
	Ot          string           `json:"ot"`
	LumpSum     string           `json:"lump_sum"`
	Gross       string           `json:"gross"`
	Additions   string           `json:"additions"`
	Deductions  string           `json:"deductions"`
	Advance     string           `json:"advance"`
	Advances    []SlipAdvance    `json:"advances"`
	Net         string           `json:"net"`
	WhtRate     string           `json:"wht_rate"`
	WhtEstimate string           `json:"wht_estimate"`
	Paid        string           `json:"paid"`
	Outstanding string           `json:"outstanding"`
	Projects    []SlipProject    `json:"projects"`
	Adjustments []SlipAdjustment `json:"adjustments"`
	Missing     []MissingRate    `json:"missing_rates"`
}

func slip(s dto.Slip) Slip {
	var id *string
	if s.ID != "" {
		v := s.ID
		id = &v
	}
	return Slip{ID: id, Contractor: ref(s.Contractor), TaxType: string(s.TaxType), TaxID: s.TaxID, BranchNo: s.BranchNo, Address: s.Address,
		Days: str(s.Days), OtHours: str(s.OtHours), Labor: str(s.Labor), Ot: str(s.Ot), LumpSum: str(s.LumpSum),
		Gross: str(s.Labor.Add(s.Ot).Add(s.LumpSum)), Additions: str(s.Additions), Deductions: str(s.Deductions), Advance: str(s.Advance), Net: str(s.Net),
		Advances: list(s.Advances, func(a dto.SlipAdvance) SlipAdvance {
			return SlipAdvance{ID: a.ID, DocumentNo: a.DocumentNo, Date: date(a.Date), Amount: str(a.Amount)}
		}),
		WhtRate: str(s.WhtRate), WhtEstimate: str(s.WhtEstimate), Paid: str(s.Paid), Outstanding: str(s.Outstanding),
		Projects: list(s.Projects, func(p dto.SlipProject) SlipProject {
			return SlipProject{Project: ref(p.Project), Days: str(p.Days), OtHours: str(p.OtHours), Labor: str(p.Labor), Ot: str(p.Ot),
				LumpSum: str(p.LumpSum), Total: str(p.Total)}
		}),
		Adjustments: list(s.Adjustments, func(a dto.SlipAdjustment) SlipAdjustment {
			return SlipAdjustment{Type: ref(a.Type), Kind: string(a.Kind), Amount: str(a.Amount), Note: a.Note}
		}),
		Missing: list(s.Missing, func(m dto.MissingRate) MissingRate { return MissingRate{Project: ref(m.Project), Date: date(m.Date)} }),
	}
}

type PayRun struct {
	ID          string     `json:"id"`
	DocumentNo  string     `json:"document_no"`
	PeriodStart string     `json:"period_start"`
	PeriodEnd   string     `json:"period_end"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	Totals      Totals     `json:"totals"`
	Paid        string     `json:"paid"`
	Outstanding string     `json:"outstanding"`
	Slips       []Slip     `json:"slips"`
	Journal     *Ref       `json:"journal"`
	Entry       *Ref       `json:"entry"`
	CreatedBy   UserRef    `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	ApprovedBy  *UserRef   `json:"approved_by"`
	ApprovedAt  *time.Time `json:"approved_at"`
	CancelledBy *UserRef   `json:"cancelled_by"`
	CancelledAt *time.Time `json:"cancelled_at"`
}

func FromPayRun(r dto.PayRun) PayRun {
	return PayRun{ID: r.ID, DocumentNo: r.DocumentNo, PeriodStart: date(r.PeriodStart), PeriodEnd: date(r.PeriodEnd), Description: r.Description,
		Status: string(r.Status), Totals: totals(r.Totals), Paid: str(r.Paid), Outstanding: str(r.Totals.Net.Sub(r.Paid)),
		Slips: list(r.Slips, slip), Journal: optRef(r.Journal), Entry: optRef(r.Entry),
		CreatedBy: UserRef{ID: r.CreatedBy.ID, Name: r.CreatedBy.Name}, CreatedAt: r.CreatedAt,
		ApprovedBy: optUser(r.ApprovedBy), ApprovedAt: r.ApprovedAt, CancelledBy: optUser(r.CancelledBy), CancelledAt: r.CancelledAt}
}

type PayRunSummary struct {
	ID          string    `json:"id"`
	DocumentNo  string    `json:"document_no"`
	PeriodStart string    `json:"period_start"`
	PeriodEnd   string    `json:"period_end"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	Contractors int       `json:"contractors"`
	Net         *string   `json:"net"`
	Paid        string    `json:"paid"`
	CreatedAt   time.Time `json:"created_at"`
}

func FromPayRunSummary(r dto.PayRunSummary) PayRunSummary {
	out := PayRunSummary{ID: r.ID, DocumentNo: r.DocumentNo, PeriodStart: date(r.PeriodStart), PeriodEnd: date(r.PeriodEnd),
		Description: r.Description, Status: string(r.Status), Contractors: r.Contractors, Paid: str(r.Paid), CreatedAt: r.CreatedAt}
	if r.Net != nil {
		n := str(*r.Net)
		out.Net = &n
	}
	return out
}

// ---------- รายงาน ----------

type AttendanceRow struct {
	Contractor Ref    `json:"contractor"`
	Project    Ref    `json:"project"`
	WorkDays   int    `json:"work_days"`
	Leave      int    `json:"leave"`
	Absent     int    `json:"absent"`
	Days       string `json:"days"`
	OtHours    string `json:"ot_hours"`
}

type AttendanceReport struct {
	Rows    []AttendanceRow `json:"rows"`
	Days    string          `json:"days"`
	OtHours string          `json:"ot_hours"`
}

func FromAttendance(r dto.AttendanceReport) AttendanceReport {
	return AttendanceReport{Days: str(r.Days), OtHours: str(r.OtHours), Rows: list(r.Rows, func(x dto.AttendanceRow) AttendanceRow {
		return AttendanceRow{Contractor: ref(x.Contractor), Project: ref(x.Project), WorkDays: x.WorkDays, Leave: x.Leave, Absent: x.Absent,
			Days: str(x.Days), OtHours: str(x.OtHours)}
	})}
}

type ProjectLaborRow struct {
	Project    *Ref   `json:"project,omitempty"`
	Contractor *Ref   `json:"contractor,omitempty"`
	Days       string `json:"days"`
	OtHours    string `json:"ot_hours"`
	Labor      string `json:"labor"`
	Ot         string `json:"ot"`
	LumpSum    string `json:"lump_sum"`
	Total      string `json:"total"`
}

func projectLabor(x dto.ProjectLaborRow, withRefs bool) ProjectLaborRow {
	out := ProjectLaborRow{Days: str(x.Days), OtHours: str(x.OtHours), Labor: str(x.Labor), Ot: str(x.Ot), LumpSum: str(x.LumpSum), Total: str(x.Total)}
	if withRefs {
		p, c := ref(x.Project), ref(x.Contractor)
		out.Project, out.Contractor = &p, &c
	}
	return out
}

type ProjectLaborReport struct {
	Rows   []ProjectLaborRow `json:"rows"`
	Totals ProjectLaborRow   `json:"totals"`
}

func FromProjectLabor(r dto.ProjectLaborReport) ProjectLaborReport {
	return ProjectLaborReport{Totals: projectLabor(r.Totals, false),
		Rows: list(r.Rows, func(x dto.ProjectLaborRow) ProjectLaborRow { return projectLabor(x, true) })}
}

type ContractorSummaryRow struct {
	Contractor  *Ref   `json:"contractor,omitempty"`
	TaxType     string `json:"tax_type,omitempty"`
	TaxID       string `json:"tax_id,omitempty"`
	Slips       int    `json:"slips"`
	Days        string `json:"days"`
	OtHours     string `json:"ot_hours"`
	Gross       string `json:"gross"`
	Additions   string `json:"additions"`
	Deductions  string `json:"deductions"`
	Advance     string `json:"advance"`
	Net         string `json:"net"`
	WhtEstimate string `json:"wht_estimate"`
	Paid        string `json:"paid"`
	Outstanding string `json:"outstanding"`
}

func contractorSummary(x dto.ContractorSummaryRow, withRef bool) ContractorSummaryRow {
	out := ContractorSummaryRow{TaxType: string(x.TaxType), TaxID: x.TaxID, Slips: x.Slips, Days: str(x.Days), OtHours: str(x.OtHours),
		Gross: str(x.Gross), Additions: str(x.Additions), Deductions: str(x.Deductions), Advance: str(x.Advance), Net: str(x.Net), WhtEstimate: str(x.WhtEstimate),
		Paid: str(x.Paid), Outstanding: str(x.Outstanding)}
	if withRef {
		c := ref(x.Contractor)
		out.Contractor = &c
	}
	return out
}

type ContractorSummaryReport struct {
	Rows   []ContractorSummaryRow `json:"rows"`
	Totals ContractorSummaryRow   `json:"totals"`
}

func FromContractorSummary(r dto.ContractorSummaryReport) ContractorSummaryReport {
	return ContractorSummaryReport{Totals: contractorSummary(r.Totals, false),
		Rows: list(r.Rows, func(x dto.ContractorSummaryRow) ContractorSummaryRow { return contractorSummary(x, true) })}
}

type OutstandingRow struct {
	PayRun      Ref    `json:"pay_run"`
	SlipID      string `json:"slip_id"`
	PeriodStart string `json:"period_start"`
	PeriodEnd   string `json:"period_end"`
	Contractor  Ref    `json:"contractor"`
	Net         string `json:"net"`
	Paid        string `json:"paid"`
	Outstanding string `json:"outstanding"`
}

type OutstandingReport struct {
	Rows        []OutstandingRow `json:"rows"`
	Net         string           `json:"net"`
	Paid        string           `json:"paid"`
	Outstanding string           `json:"outstanding"`
}

func FromOutstanding(r dto.OutstandingReport) OutstandingReport {
	return OutstandingReport{Net: str(r.Net), Paid: str(r.Paid), Outstanding: str(r.Outstanding),
		Rows: list(r.Rows, func(x dto.OutstandingRow) OutstandingRow {
			return OutstandingRow{PayRun: ref(x.PayRun), SlipID: x.SlipID, PeriodStart: date(x.PeriodStart), PeriodEnd: date(x.PeriodEnd),
				Contractor: ref(x.Contractor), Net: str(x.Net), Paid: str(x.Paid), Outstanding: str(x.Outstanding)}
		})}
}

package entities

import (
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/hr/domain/errors"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

// ---------- ลงงานรายวัน ----------

var (
	halfDay  = decimal.RequireFromString("0.5")
	fullDay  = decimal.NewFromInt(1)
	maxOt    = decimal.NewFromInt(24)
	maxQty   = decimal.NewFromInt(1_000_000_000)
	qtyScale = 4
)

// MaxTimesheetEntries คือจำนวนรายการสูงสุดต่อการบันทึก timesheet หนึ่งครั้ง (เช่น 500 คน × 31 วัน)
const MaxTimesheetEntries = 15_500

// WorkLog คือการลงงานของผู้รับเหมา 1 คน 1 วัน (1 โครงการ — unique index บริษัท + ผู้รับเหมา + วันที่)
type WorkLog struct {
	ID            vo.WorkLogID
	ContractorID  vo.ContractorID
	ProjectSiteID vo.ProjectSiteID
	Date          time.Time
	Days          vo.Money // 1 หรือ 0.5
	OtHours       vo.Money // 0–24
	Note          string
}

// Timesheet คือการลงงานของโครงการหนึ่งในช่วงวันที่ — บันทึกแทนที่ทั้งช่วง (รายการเดิมของโครงการในช่วงถูกลบ)
type Timesheet struct {
	ProjectSiteID vo.ProjectSiteID
	From, To      time.Time
	Entries       []WorkLog
}

// NewTimesheet: ช่วง ≤ 31 วัน; วันที่อยู่ในช่วง; วัน 1 หรือ 0.5; OT 0–24 (ทศนิยม 2); ผู้รับเหมา + วันที่ไม่ซ้ำ
func NewTimesheet(projectID vo.ProjectSiteID, from, to time.Time, entries []WorkLog) (*Timesheet, error) {
	if err := vo.CheckRange(from, to); err != nil {
		return nil, err
	}
	if len(entries) > MaxTimesheetEntries {
		return nil, fmt.Errorf("%w: at most %d entries", domain.ErrInvalidEntry, MaxTimesheetEntries)
	}
	type key struct {
		c vo.ContractorID
		d time.Time
	}
	seen := make(map[key]bool, len(entries))
	out := make([]WorkLog, len(entries))
	for i, e := range entries {
		n := i + 1
		var err error
		switch {
		case !vo.IsDateOnly(e.Date) || e.Date.Before(from) || e.Date.After(to):
			return nil, fmt.Errorf("%w: entry %d: date must be within %s to %s", domain.ErrInvalidEntry, n, from.Format(time.DateOnly), to.Format(time.DateOnly))
		case !e.Days.Equal(fullDay) && !e.Days.Equal(halfDay):
			return nil, fmt.Errorf("%w: entry %d: days must be 1 or 0.5", domain.ErrInvalidEntry, n)
		case e.OtHours.IsNegative() || e.OtHours.GreaterThan(maxOt) || !vo.FitsCompany(e.OtHours, 2):
			return nil, fmt.Errorf("%w: entry %d: ot_hours must be 0 to 24 with at most 2 decimal places", domain.ErrInvalidEntry, n)
		case seen[key{e.ContractorID, e.Date}]:
			return nil, fmt.Errorf("%w: entry %d (%s)", domain.ErrDuplicateContractorIn, n, e.Date.Format(time.DateOnly))
		}
		seen[key{e.ContractorID, e.Date}] = true
		if e.Note, err = vo.OptionalText(e.Note, 200); err != nil {
			return nil, err
		}
		e.ID, e.ProjectSiteID = vo.NewID[vo.WorkLogID](), projectID
		out[i] = e
	}
	return &Timesheet{ProjectSiteID: projectID, From: from, To: to, Entries: out}, nil
}

// ContractorIDs: ผู้รับเหมาที่มีในรายการ (ไม่ซ้ำ)
func (t *Timesheet) ContractorIDs() []vo.ContractorID {
	seen := map[vo.ContractorID]bool{}
	var out []vo.ContractorID
	for _, e := range t.Entries {
		if !seen[e.ContractorID] {
			seen[e.ContractorID] = true
			out = append(out, e.ContractorID)
		}
	}
	return out
}

// ---------- งานเหมา ----------

type JobData struct {
	ContractorID  vo.ContractorID
	ProjectSiteID vo.ProjectSiteID
	Date          time.Time // วันที่ตรวจรับงาน (กำหนดรอบค่าแรง)
	Description   string
	Quantity      vo.Money
	Unit          string
	UnitPrice     vo.Money
}

type JobState struct {
	ID        vo.JobID
	CompanyID vo.CompanyID
	JobData
	Amount vo.Money // จำนวน × ราคาต่อหน่วย ปัดตามทศนิยมบริษัท
}

// Job คืองานเหมา (จ่ายตามผลงาน ไม่ใช่รายวัน) — ไม่ผูกกับกฎ 1 วัน 1 โครงการ
type Job struct{ s JobState }

func NewJob(companyID vo.CompanyID, d JobData, amountDecimals int) (*Job, error) {
	j := &Job{s: JobState{ID: vo.NewID[vo.JobID](), CompanyID: companyID}}
	return j, j.Update(d, amountDecimals)
}

func RehydrateJob(s JobState) *Job { return &Job{s: s} }

func (j *Job) ID() vo.JobID    { return j.s.ID }
func (j *Job) State() JobState { return j.s }

func (j *Job) Update(d JobData, dec int) error {
	var err error
	if !vo.IsDateOnly(d.Date) {
		return domain.ErrInvalidDate
	}
	if d.Description, err = vo.NewName(d.Description, 300); err != nil {
		return err
	}
	if d.Unit, err = vo.OptionalText(d.Unit, 30); err != nil {
		return err
	}
	if !d.Quantity.IsPositive() || d.Quantity.GreaterThanOrEqual(maxQty) || !vo.FitsCompany(d.Quantity, qtyScale) {
		return fmt.Errorf("%w: quantity must be positive with at most %d decimal places", domain.ErrInvalidAmount, qtyScale)
	}
	if !d.UnitPrice.IsPositive() || !vo.FitsCompany(d.UnitPrice, 6) {
		return fmt.Errorf("%w: unit_price must be positive", domain.ErrInvalidAmount)
	}
	amount := d.Quantity.Mul(d.UnitPrice).Round(int32(dec))
	if !amount.IsPositive() || !vo.FitsCompany(amount, dec) {
		return fmt.Errorf("%w: quantity × unit_price must be positive", domain.ErrInvalidAmount)
	}
	j.s.JobData, j.s.Amount = d, amount
	return nil
}

// ---------- ประเภทเงินบวก / หัก ----------

type AdjustmentTypeData struct {
	Code      string
	Name      string
	Kind      vo.AdjustmentKind
	AccountID vo.AccountID
	Status    vo.Status
}

type AdjustmentTypeState struct {
	ID        vo.AdjustmentTypeID
	CompanyID vo.CompanyID
	AdjustmentTypeData
}

type AdjustmentType struct{ s AdjustmentTypeState }

func NewAdjustmentType(companyID vo.CompanyID, d AdjustmentTypeData) (*AdjustmentType, error) {
	t := &AdjustmentType{s: AdjustmentTypeState{ID: vo.NewID[vo.AdjustmentTypeID](), CompanyID: companyID}}
	return t, t.Update(d)
}

func RehydrateAdjustmentType(s AdjustmentTypeState) *AdjustmentType { return &AdjustmentType{s: s} }

func (t *AdjustmentType) ID() vo.AdjustmentTypeID    { return t.s.ID }
func (t *AdjustmentType) State() AdjustmentTypeState { return t.s }
func (t *AdjustmentType) IsActive() bool             { return t.s.Status == vo.StatusActive }

func (t *AdjustmentType) Update(d AdjustmentTypeData) error {
	var err error
	if d.Code, err = vo.NewCode(d.Code); err != nil {
		return err
	}
	if d.Name, err = vo.NewName(d.Name, 100); err != nil {
		return err
	}
	if _, err = vo.ParseAdjustmentKind(string(d.Kind)); err != nil {
		return err
	}
	if d.Status == "" {
		d.Status = vo.StatusActive
	}
	if _, err = vo.ParseStatus(string(d.Status)); err != nil {
		return err
	}
	t.s.AdjustmentTypeData = d
	return nil
}

// ---------- ค่าตั้ง ----------

// Settings คือค่าตั้ง HR ของบริษัท (ตั้งให้อัตโนมัติตอนสร้างบริษัท)
//   - JournalID: สมุดรายวันที่ลงรายการตั้งค้างจ่ายค่าแรงตอนอนุมัติใบสรุปค่าแรง
//   - LaborAccountID: บัญชีค่าแรง / ค่าจ้างผู้รับเหมา (Dr — แยกบรรทัดตามโครงการ)
//   - PayableAccountID: บัญชีค่าแรงค้างจ่าย (Cr — การเงินตัดตอนจ่าย)
type Settings struct {
	JournalID        *vo.JournalID
	LaborAccountID   *vo.AccountID
	PayableAccountID *vo.AccountID
}

// Require: ต้องตั้งครบก่อนอนุมัติใบสรุปค่าแรง
func (s Settings) Require() error {
	switch {
	case s.JournalID == nil:
		return fmt.Errorf("%w: journal_id", domain.ErrSettingsMissing)
	case s.LaborAccountID == nil:
		return fmt.Errorf("%w: labor_account_id", domain.ErrSettingsMissing)
	case s.PayableAccountID == nil:
		return fmt.Errorf("%w: payable_account_id", domain.ErrSettingsMissing)
	}
	return nil
}

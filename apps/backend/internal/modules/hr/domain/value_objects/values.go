// Package valueobjects คือ value object ของ hr (ผู้รับเหมา / ลงงาน / ใบสรุปค่าแรง)
package valueobjects

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/hr/domain/errors"
	"apexis/backend/internal/platform/numeric"
)

// ---------- ID ----------
//
// CompanyID / UserID / ProjectSiteID เป็น id ของ organization / identity; AccountID / JournalID / EntryID เป็นของ ledger
type (
	CompanyID        uuid.UUID
	UserID           uuid.UUID
	ProjectSiteID    uuid.UUID
	AccountID        uuid.UUID
	JournalID        uuid.UUID
	EntryID          uuid.UUID
	ContractorID     uuid.UUID
	RateID           uuid.UUID
	WorkLogID        uuid.UUID
	JobID            uuid.UUID
	AdjustmentTypeID uuid.UUID
	PayRunID         uuid.UUID
	PaySlipID        uuid.UUID
	AdvanceID        uuid.UUID
	FundID           uuid.UUID // กองทุนเงินสดย่อย (pettycash)
	DepartmentID     uuid.UUID // แผนก (organization)
	EmployeeID       uuid.UUID
	LeaveTypeID      uuid.UUID
	LeaveID          uuid.UUID
	TimeRecordID     uuid.UUID
	IncomeTypeID     uuid.UUID
	LoanID           uuid.UUID
	PayrollRunID     uuid.UUID
	PayrollSlipID    uuid.UUID
	VoucherID        uuid.UUID // ใบสำคัญจ่ายเงินสดย่อย (pettycash)
)

type anyID interface{ ~[16]byte }

func NewID[T anyID]() T { return T(uuid.Must(uuid.NewV7())) }

func ParseID[T anyID](s string) (T, error) {
	id, err := uuid.Parse(s)
	if err != nil || id == uuid.Nil {
		return T{}, domain.ErrInvalidID
	}
	return T(id), nil
}

func IDString[T anyID](id T) string { return uuid.UUID(id).String() }

func (id CompanyID) String() string        { return IDString(id) }
func (id UserID) String() string           { return IDString(id) }
func (id ProjectSiteID) String() string    { return IDString(id) }
func (id AccountID) String() string        { return IDString(id) }
func (id JournalID) String() string        { return IDString(id) }
func (id ContractorID) String() string     { return IDString(id) }
func (id AdjustmentTypeID) String() string { return IDString(id) }
func (id PayRunID) String() string         { return IDString(id) }
func (id PaySlipID) String() string        { return IDString(id) }
func (id AdvanceID) String() string        { return IDString(id) }
func (id FundID) String() string           { return IDString(id) }
func (id DepartmentID) String() string     { return IDString(id) }
func (id EmployeeID) String() string       { return IDString(id) }
func (id LeaveTypeID) String() string      { return IDString(id) }
func (id IncomeTypeID) String() string     { return IDString(id) }
func (id LoanID) String() string           { return IDString(id) }
func (id PayrollRunID) String() string     { return IDString(id) }
func (id PayrollSlipID) String() string    { return IDString(id) }

// ---------- ข้อความ ----------

var (
	codePattern   = regexp.MustCompile(`^[0-9A-Z][0-9A-Z._/-]{0,19}$`)
	taxIDPattern  = regexp.MustCompile(`^[0-9]{13}$`)
	branchPattern = regexp.MustCompile(`^[0-9]{5}$`)
)

func NewCode(raw string) (string, error) {
	c := strings.ToUpper(strings.TrimSpace(raw))
	if !codePattern.MatchString(c) {
		return "", domain.ErrInvalidCode
	}
	return c, nil
}

func NewName(raw string, max int) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || utf8.RuneCountInString(s) > max {
		return "", domain.ErrInvalidName
	}
	return s, nil
}

func OptionalText(raw string, max int) (string, error) {
	s := strings.TrimSpace(raw)
	if utf8.RuneCountInString(s) > max {
		return "", domain.ErrInvalidText
	}
	return s, nil
}

// OptionalTaxID: ว่างได้ ไม่งั้น 13 หลัก (ตัดขีด / ช่องว่างออก)
func OptionalTaxID(raw string) (string, error) {
	s := strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(raw))
	if s == "" {
		return "", nil
	}
	if !taxIDPattern.MatchString(s) {
		return "", domain.ErrInvalidTaxID
	}
	return s, nil
}

func BranchNo(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if !branchPattern.MatchString(s) {
		return "", domain.ErrInvalidBranch
	}
	return s, nil
}

// IsDateOnly: วันที่ใน domain ต้องเป็นเที่ยงคืน UTC
func IsDateOnly(t time.Time) bool {
	return !t.IsZero() && t.Location() == time.UTC && t.Equal(t.Truncate(24*time.Hour))
}

// ---------- ตัวเลข ----------

type Money = decimal.Decimal

var Hundred = decimal.NewFromInt(100)

// FitsCompany: อยู่ในช่วง NUMERIC(24,6) และทศนิยมไม่เกินที่กำหนด
func FitsCompany(v decimal.Decimal, decimals int) bool {
	return numeric.InRange(v) && numeric.FitsScale(v, decimals)
}

// ---------- enum ----------

type Status string

const (
	StatusActive   Status = "active"
	StatusInactive Status = "inactive"
)

var Statuses = []Status{StatusActive, StatusInactive}

func ParseStatus(raw string) (Status, error) {
	return parseEnum(raw, Statuses, domain.ErrInvalidStatus)
}

// TaxType: individual = บุคคลธรรมดา (ภ.ง.ด.3), juristic = นิติบุคคล (ภ.ง.ด.53)
type TaxType string

const (
	TaxIndividual TaxType = "individual"
	TaxJuristic   TaxType = "juristic"
)

var TaxTypes = []TaxType{TaxIndividual, TaxJuristic}

func ParseTaxType(raw string) (TaxType, error) {
	return parseEnum(raw, TaxTypes, domain.ErrInvalidKind)
}

// WorkKind: work = ทำงาน (ระบุโครงการ, 1 / ½ วัน), leave = ลา (แจ้งหยุด), absent = ขาด — ลา / ขาดไม่ได้ค่าแรง
type WorkKind string

const (
	WorkDay    WorkKind = "work"
	WorkLeave  WorkKind = "leave"
	WorkAbsent WorkKind = "absent"
)

var WorkKinds = []WorkKind{WorkDay, WorkLeave, WorkAbsent}

func ParseWorkKind(raw string) (WorkKind, error) {
	return parseEnum(raw, WorkKinds, domain.ErrInvalidKind)
}

// AdvanceStatus: active = ใช้อยู่ (หักคืนตอนสรุปรอบ), cancelled = ยกเลิก (ยกเลิกใบสำคัญจ่ายเงินสดย่อยด้วย)
type AdvanceStatus string

const (
	AdvanceActive    AdvanceStatus = "active"
	AdvanceCancelled AdvanceStatus = "cancelled"
)

var AdvanceStatuses = []AdvanceStatus{AdvanceActive, AdvanceCancelled}

func ParseAdvanceStatus(raw string) (AdvanceStatus, error) {
	return parseEnum(raw, AdvanceStatuses, domain.ErrInvalidStatus)
}

// PaySchedule: monthly = เดือนละครั้ง, semimonthly = เดือนละ 2 รอบ (1–15 / 16–สิ้นเดือน)
type PaySchedule string

const (
	ScheduleMonthly     PaySchedule = "monthly"
	ScheduleSemiMonthly PaySchedule = "semimonthly"
)

var PaySchedules = []PaySchedule{ScheduleMonthly, ScheduleSemiMonthly}

func ParsePaySchedule(raw string) (PaySchedule, error) {
	return parseEnum(raw, PaySchedules, domain.ErrInvalidKind)
}

// PayrollPart: ส่วนของเดือนในงวดเงินเดือน — full = ทั้งเดือน, first = 1–15, second = 16–สิ้นเดือน (หักภาษี / ประกันสังคมรอบนี้)
type PayrollPart string

const (
	PartFull   PayrollPart = "full"
	PartFirst  PayrollPart = "first"
	PartSecond PayrollPart = "second"
)

// IncomeKind: earning = เงินได้เพิ่ม (OT พิเศษ, ค่าตำแหน่ง, โบนัส), deduction = เงินหัก (หักสาย, ค่าเครื่องแบบ)
type IncomeKind string

const (
	IncomeEarning   IncomeKind = "earning"
	IncomeDeduction IncomeKind = "deduction"
)

var IncomeKinds = []IncomeKind{IncomeEarning, IncomeDeduction}

func ParseIncomeKind(raw string) (IncomeKind, error) {
	return parseEnum(raw, IncomeKinds, domain.ErrInvalidKind)
}

// AdjustmentKind: addition = เงินบวก (Dr บัญชีของประเภท), deduction = เงินหัก (Cr บัญชีของประเภท)
type AdjustmentKind string

const (
	Addition  AdjustmentKind = "addition"
	Deduction AdjustmentKind = "deduction"
)

var AdjustmentKinds = []AdjustmentKind{Addition, Deduction}

func ParseAdjustmentKind(raw string) (AdjustmentKind, error) {
	return parseEnum(raw, AdjustmentKinds, domain.ErrInvalidKind)
}

// PayRunStatus: draft -> approved; draft / approved -> cancelled
type PayRunStatus string

const (
	PayRunDraft     PayRunStatus = "draft"
	PayRunApproved  PayRunStatus = "approved"
	PayRunCancelled PayRunStatus = "cancelled"
)

var PayRunStatuses = []PayRunStatus{PayRunDraft, PayRunApproved, PayRunCancelled}

func ParsePayRunStatus(raw string) (PayRunStatus, error) {
	return parseEnum(raw, PayRunStatuses, domain.ErrInvalidStatus)
}

func parseEnum[T ~string](raw string, allowed []T, invalid error) (T, error) {
	if slices.Contains(allowed, T(raw)) {
		return T(raw), nil
	}
	return "", invalid
}

// ---------- รอบค่าแรง (ครึ่งเดือน) ----------

// PayPeriod คือรอบค่าแรง: วันที่ 1–15 หรือ 16–สิ้นเดือน
type PayPeriod struct{ start, end time.Time }

// NewPayPeriod: วันเริ่มต้องเป็นวันที่ 1 หรือ 16
func NewPayPeriod(start time.Time) (PayPeriod, error) {
	if !IsDateOnly(start) || (start.Day() != 1 && start.Day() != 16) {
		return PayPeriod{}, domain.ErrInvalidPeriod
	}
	return PayPeriodOf(start), nil
}

// PayPeriodOf: รอบที่มีวันที่ d
func PayPeriodOf(d time.Time) PayPeriod {
	y, m := d.Year(), d.Month()
	if d.Day() <= 15 {
		return PayPeriod{start: time.Date(y, m, 1, 0, 0, 0, 0, time.UTC), end: time.Date(y, m, 15, 0, 0, 0, 0, time.UTC)}
	}
	return PayPeriod{start: time.Date(y, m, 16, 0, 0, 0, 0, time.UTC), end: time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC)}
}

func (p PayPeriod) Start() time.Time { return p.start }
func (p PayPeriod) End() time.Time   { return p.end }
func (p PayPeriod) Contains(d time.Time) bool {
	return !d.Before(p.start) && !d.After(p.end)
}

// PayPeriodsBetween: รอบทั้งหมดที่ช่วงวันที่ [from, to] คาบเกี่ยว (เรียงตามวันที่)
func PayPeriodsBetween(from, to time.Time) []PayPeriod {
	var out []PayPeriod
	for p := PayPeriodOf(from); !p.start.After(to); p = PayPeriodOf(p.end.AddDate(0, 0, 1)) {
		out = append(out, p)
	}
	return out
}

// MaxRangeDays คือช่วงวันที่สูงสุดของ timesheet หนึ่งครั้ง
const MaxRangeDays = 31

// CheckRange: from <= to และไม่เกิน 31 วัน
func CheckRange(from, to time.Time) error {
	if !IsDateOnly(from) || !IsDateOnly(to) || to.Before(from) || to.Sub(from) >= MaxRangeDays*24*time.Hour {
		return domain.ErrInvalidRange
	}
	return nil
}

// ---------- ชนิดเอกสาร (เลขที่ตั้งรูปแบบได้) ----------

type DocType string

const (
	DocPayRun  DocType = "hr.pay_run"
	DocAdvance DocType = "hr.advance"
	DocPayroll DocType = "hr.payroll"
	DocLoan    DocType = "hr.loan"
)

var DocTypes = []DocType{DocPayRun, DocAdvance, DocPayroll, DocLoan}

var docTypeInfo = map[DocType][2]string{
	DocPayRun:  {"WG", "ใบสรุปค่าแรงผู้รับเหมา"},
	DocAdvance: {"ADV", "ใบเบิกเงินล่วงหน้าผู้รับเหมา"},
	DocPayroll: {"PY", "งวดเงินเดือนพนักงาน"},
	DocLoan:    {"LN", "ใบเบิกเงินล่วงหน้า / เงินกู้พนักงาน"},
}

func (t DocType) Prefix() string { return docTypeInfo[t][0] }
func (t DocType) Name() string   { return docTypeInfo[t][1] }

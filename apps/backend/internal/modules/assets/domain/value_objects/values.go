// Package valueobjects คือ value object ของ assets (ทรัพย์สินถาวร)
package valueobjects

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/assets/domain/errors"
	"apexis/backend/internal/platform/numeric"
)

// ---------- ID ----------
//
// CompanyID / UserID / DepartmentID เป็น id ของ organization / identity; AccountID / JournalID / EntryID เป็นของ ledger
type (
	CompanyID    uuid.UUID
	UserID       uuid.UUID
	AccountID    uuid.UUID
	JournalID    uuid.UUID
	EntryID      uuid.UUID
	DepartmentID uuid.UUID
	CategoryID   uuid.UUID
	AssetID      uuid.UUID
	RunID        uuid.UUID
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

func (id CompanyID) String() string    { return IDString(id) }
func (id UserID) String() string       { return IDString(id) }
func (id AccountID) String() string    { return IDString(id) }
func (id JournalID) String() string    { return IDString(id) }
func (id EntryID) String() string      { return IDString(id) }
func (id DepartmentID) String() string { return IDString(id) }
func (id CategoryID) String() string   { return IDString(id) }
func (id AssetID) String() string      { return IDString(id) }
func (id RunID) String() string        { return IDString(id) }

// ---------- ข้อความ ----------

var codePattern = regexp.MustCompile(`^[0-9A-Z][0-9A-Z._/-]{0,19}$`)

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

// IsDateOnly: วันที่ใน domain ต้องเป็นเที่ยงคืน UTC
func IsDateOnly(t time.Time) bool {
	return !t.IsZero() && t.Location() == time.UTC && t.Equal(t.Truncate(24*time.Hour))
}

// MonthEnd คือวันสุดท้ายของเดือน (year, month)
func MonthEnd(year int, month time.Month) time.Time {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC)
}

// ---------- ตัวเลข ----------

type Money = decimal.Decimal

// FitsCompany: อยู่ในช่วง NUMERIC(24,6) และทศนิยมไม่เกินที่บริษัทกำหนด
func FitsCompany(v decimal.Decimal, decimals int) bool {
	return numeric.InRange(v) && numeric.FitsScale(v, decimals)
}

// MaxLifeMonths: อายุการใช้งานสูงสุด 100 ปี
const MaxLifeMonths = 1200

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

// AssetStatus: active -> disposed (ขาย / ตัดจำหน่าย) -> active (ยกเลิกการจำหน่าย); active -> cancelled (ยกเลิกการขึ้นทะเบียน)
type AssetStatus string

const (
	AssetActive    AssetStatus = "active"
	AssetDisposed  AssetStatus = "disposed"
	AssetCancelled AssetStatus = "cancelled"
)

var AssetStatuses = []AssetStatus{AssetActive, AssetDisposed, AssetCancelled}

func ParseAssetStatus(raw string) (AssetStatus, error) {
	return parseEnum(raw, AssetStatuses, domain.ErrInvalidStatus)
}

// SourceKind: ledger = ขึ้นทะเบียนจากบรรทัดเดบิตบัญชีราคาทุนในรายการบัญชีที่ผ่านแล้ว,
// opening = ทรัพย์สินยกมา (ยอดอยู่ในยอดยกมาของบัญชีแล้ว — ไม่ลงบัญชี)
type SourceKind string

const (
	SourceLedger  SourceKind = "ledger"
	SourceOpening SourceKind = "opening"
)

var SourceKinds = []SourceKind{SourceLedger, SourceOpening}

func ParseSourceKind(raw string) (SourceKind, error) {
	return parseEnum(raw, SourceKinds, domain.ErrInvalidKind)
}

// DisposalKind: sale = ขาย (รายได้จากการขายออกใบในระบบขาย เข้าบัญชีกำไร / ขาดทุนจากการจำหน่าย), write_off = ตัดจำหน่าย / ทำลาย
type DisposalKind string

const (
	DisposalSale     DisposalKind = "sale"
	DisposalWriteOff DisposalKind = "write_off"
)

var DisposalKinds = []DisposalKind{DisposalSale, DisposalWriteOff}

func ParseDisposalKind(raw string) (DisposalKind, error) {
	return parseEnum(raw, DisposalKinds, domain.ErrInvalidKind)
}

// RunStatus: posted -> cancelled (กลับรายการ)
type RunStatus string

const (
	RunPosted    RunStatus = "posted"
	RunCancelled RunStatus = "cancelled"
)

var RunStatuses = []RunStatus{RunPosted, RunCancelled}

func ParseRunStatus(raw string) (RunStatus, error) {
	return parseEnum(raw, RunStatuses, domain.ErrInvalidStatus)
}

func parseEnum[T ~string](raw string, allowed []T, invalid error) (T, error) {
	if slices.Contains(allowed, T(raw)) {
		return T(raw), nil
	}
	return "", invalid
}

// ---------- ชนิดเอกสาร (เลขที่ตั้งรูปแบบได้) ----------

type DocType string

const (
	DocAsset        DocType = "assets.asset"
	DocDepreciation DocType = "assets.depreciation"
)

var DocTypes = []DocType{DocAsset, DocDepreciation}

// Prefix คือ prefix เริ่มต้นของเลขที่ (บริษัทเปลี่ยนได้)
func (t DocType) Prefix() string {
	if t == DocDepreciation {
		return "DEP"
	}
	return "FA"
}

func (t DocType) Name() string {
	if t == DocDepreciation {
		return "รายการค่าเสื่อมราคาประจำเดือน"
	}
	return "ทะเบียนทรัพย์สินถาวร"
}

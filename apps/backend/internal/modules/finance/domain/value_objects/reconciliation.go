package valueobjects

import (
	"time"

	"github.com/google/uuid"

	domain "apexis/backend/internal/modules/finance/domain/errors"
)

// กระทบยอดธนาคาร: บรรทัด statement / การนำเข้า / การจับคู่ / เอกสารกระทบยอดรายเดือน
type (
	StatementLineID   uuid.UUID
	StatementImportID uuid.UUID
	BankMatchID       uuid.UUID
	ReconciliationID  uuid.UUID
)

func (id StatementLineID) String() string   { return uuid.UUID(id).String() }
func (id StatementImportID) String() string { return uuid.UUID(id).String() }
func (id BankMatchID) String() string       { return uuid.UUID(id).String() }
func (id ReconciliationID) String() string  { return uuid.UUID(id).String() }

// ReconStatus: closed = ปิดกระทบยอดแล้ว (ล็อกรายการถึงสิ้นเดือน), reopened = เปิดใหม่ (เก็บประวัติ)
type ReconStatus string

const (
	ReconClosed   ReconStatus = "closed"
	ReconReopened ReconStatus = "reopened"
)

var ReconStatuses = []ReconStatus{ReconClosed, ReconReopened}

func ParseReconStatus(raw string) (ReconStatus, error) {
	return parseEnum(raw, ReconStatuses, domain.ErrInvalidStatus)
}

// Period คือเดือนของการกระทบยอด
type Period struct {
	Year  int
	Month int
}

func NewPeriod(year, month int) (Period, error) {
	if year < 1900 || year > 9999 || month < 1 || month > 12 {
		return Period{}, domain.ErrInvalidPeriod
	}
	return Period{Year: year, Month: month}, nil
}

func PeriodOf(t time.Time) Period { return Period{Year: t.Year(), Month: int(t.Month())} }

// Start / End: วันแรก / วันสุดท้ายของเดือน (UTC)
func (p Period) Start() time.Time {
	return time.Date(p.Year, time.Month(p.Month), 1, 0, 0, 0, 0, time.UTC)
}
func (p Period) End() time.Time { return p.Start().AddDate(0, 1, -1) }
func (p Period) Next() Period   { return PeriodOf(p.Start().AddDate(0, 1, 0)) }
func (p Period) Before(o Period) bool {
	return p.Year < o.Year || (p.Year == o.Year && p.Month < o.Month)
}

// BookKey คือบรรทัดของรายการบัญชี (ฝั่งบัญชีของการกระทบยอด)
type BookKey struct {
	EntryID EntryID
	LineNo  int
}

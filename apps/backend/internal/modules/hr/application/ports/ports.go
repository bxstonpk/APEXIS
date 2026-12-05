// Package ports คือ interface ที่ application ของ hr ต้องการจากโลกภายนอก
// (ทุกตัวเข้าร่วม transaction ใน ctx — อนุมัติใบสรุปค่าแรง + ลงบัญชีอยู่ใน transaction เดียว)
package ports

import (
	"context"
	"time"

	"apexis/backend/internal/modules/hr/domain/services"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/platform/numbering"
)

type TransactionManager interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error
}

// Authorizer คืน domain.ErrForbidden เมื่อไม่มีสิทธิ์
type Authorizer interface {
	Authorize(ctx context.Context, userID vo.UserID, companyID vo.CompanyID, perm vo.Permission) error
}

// Members: ชื่อของผู้ใช้ที่เป็นสมาชิกของบริษัท (identity)
type Members interface {
	Names(ctx context.Context, companyID vo.CompanyID, ids []vo.UserID) (map[vo.UserID]string, error)
}

type CompanySettings struct {
	Active         bool
	AmountDecimals int
}

type Period struct {
	FiscalYear int
	Open       bool
}

// Project คือโครงการ / ไซต์งานของ organization
type Project struct {
	ID        vo.ProjectSiteID
	Code      string
	Name      string
	Status    string // planned / active / closed
	StartDate time.Time
	EndDate   *time.Time
}

// Organization: PeriodAt คืน domain.ErrNoFiscalPeriod ถ้าไม่มีงวด; Projects ไม่คืน id ที่ไม่พบ (ถูกลบ)
type Organization interface {
	CompanySettings(ctx context.Context, companyID vo.CompanyID) (CompanySettings, error)
	PeriodAt(ctx context.Context, companyID vo.CompanyID, date time.Time) (Period, error)
	DocumentFormat(ctx context.Context, companyID vo.CompanyID, docType vo.DocType) (numbering.Format, error)
	Projects(ctx context.Context, companyID vo.CompanyID, ids []vo.ProjectSiteID) (map[vo.ProjectSiteID]Project, error)
	// Departments: แผนกที่ยังไม่ถูกลบ (ไม่พบ = ไม่อยู่ในผล)
	Departments(ctx context.Context, companyID vo.CompanyID, ids []vo.DepartmentID) (map[vo.DepartmentID]Ref, error)
}

// PettyCash: ออก / ยกเลิกใบสำคัญจ่ายเงินสดย่อยของเงินเบิก (อนุมัติทันที, เข้าร่วม transaction ของ use case)
// กฎของเงินสดย่อย (กองทุนปิด / เงินไม่พอ / อยู่ในคำขอเบิกชดเชยแล้ว) คืนเป็น integration.ErrRejected
type PettyCash interface {
	Issue(ctx context.Context, companyID vo.CompanyID, userID vo.UserID, v PettyCashVoucher) (vo.VoucherID, string, error)
	Cancel(ctx context.Context, companyID vo.CompanyID, id vo.VoucherID) error
}

type PettyCashVoucher struct {
	FundID      vo.FundID
	Date        time.Time
	PayeeName   string
	PayeeTaxID  string
	AccountID   vo.AccountID
	Description string
	Amount      vo.Money
}

// Ref คือรหัส / ชื่อของบัญชี / สมุดรายวัน
type Ref struct {
	Code string
	Name string
}

// Ledger: ตรวจ / อ่านบัญชี + ลงบัญชี / กลับรายการ (เข้าร่วม transaction ของ use case)
type Ledger interface {
	InvalidAccounts(ctx context.Context, companyID vo.CompanyID, ids []vo.AccountID) ([]vo.AccountID, error)
	AccountsByCode(ctx context.Context, companyID vo.CompanyID, codes []string) (map[string]vo.AccountID, error)
	AccountRefs(ctx context.Context, companyID vo.CompanyID, ids []vo.AccountID) (map[vo.AccountID]Ref, error)
	JournalUsable(ctx context.Context, companyID vo.CompanyID, id vo.JournalID) (bool, error)
	JournalsByCode(ctx context.Context, companyID vo.CompanyID, codes []string) (map[string]vo.JournalID, error)
	JournalRefs(ctx context.Context, companyID vo.CompanyID, ids []vo.JournalID) (map[vo.JournalID]Ref, error)
	Post(ctx context.Context, companyID vo.CompanyID, userID vo.UserID, journalID vo.JournalID, date time.Time,
		description, reference string, lines []services.JournalLine) (vo.EntryID, string, error)
	Reverse(ctx context.Context, companyID vo.CompanyID, userID vo.UserID, entryID vo.EntryID, date time.Time, description string) error
}

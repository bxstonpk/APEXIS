// Package ports คือ interface ที่ application ของ assets ต้องการจากโลกภายนอก
// (ทุกตัวเข้าร่วม transaction ใน ctx — ลงบัญชีค่าเสื่อม + ปรับค่าเสื่อมสะสมของทรัพย์สินอยู่ใน transaction เดียว)
package ports

import (
	"context"
	"time"

	ds "apexis/backend/internal/modules/assets/domain/services"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
	"apexis/backend/internal/platform/numbering"
)

type TransactionManager interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error
}

// Authorizer คืน domain.ErrForbidden เมื่อไม่มีสิทธิ์
type Authorizer interface {
	Authorize(ctx context.Context, userID vo.UserID, companyID vo.CompanyID, perm vo.Permission) error
}

type CompanySettings struct {
	Active         bool
	AmountDecimals int
}

type Period struct {
	FiscalYear int
	Open       bool
}

// Ref คือรหัส / ชื่อของข้อมูลของ module อื่น
type Ref struct {
	Code string
	Name string
}

// Organization: PeriodAt คืน domain.ErrNoFiscalPeriod ถ้าไม่มีงวด; Departments คืนเฉพาะแผนกที่พบ
type Organization interface {
	CompanySettings(ctx context.Context, companyID vo.CompanyID) (CompanySettings, error)
	PeriodAt(ctx context.Context, companyID vo.CompanyID, date time.Time) (Period, error)
	DocumentFormat(ctx context.Context, companyID vo.CompanyID, docType vo.DocType) (numbering.Format, error)
	Departments(ctx context.Context, companyID vo.CompanyID, ids []vo.DepartmentID) (map[vo.DepartmentID]Ref, error)
}

// LedgerLine คือบรรทัดเดบิตของรายการบัญชีที่ผ่านแล้ว (ที่มาของทรัพย์สิน)
type LedgerLine struct {
	EntryID      vo.EntryID
	LineNo       int
	EntryNo      string
	Date         time.Time
	Reference    string
	Description  string
	AccountID    vo.AccountID
	Amount       vo.Money
	DepartmentID *vo.DepartmentID
}

// PurchaseDoc คือเอกสารซื้อที่ลงรายการบัญชี EntryID — Items = บรรทัดที่ลงเดบิตบัญชี AccountID
type PurchaseDoc struct {
	EntryID    vo.EntryID
	Type       string // goods_receipt / supplier_invoice / service_invoice
	ID         string
	DocumentNo string
	Supplier   Ref
	Items      []PurchaseItem
}

type PurchaseItem struct {
	AccountID   vo.AccountID
	Item        Ref
	Description string
	Quantity    vo.Money
	Amount      vo.Money
}

// Purchasing: เอกสารซื้อของรายการบัญชี (ไม่พบ = ไม่ได้มาจากจัดซื้อ เช่น เงินสดย่อย / บันทึกเอง)
type Purchasing interface {
	Documents(ctx context.Context, companyID vo.CompanyID, entryIDs []vo.EntryID) (map[vo.EntryID]PurchaseDoc, error)
}

// Ledger: ตรวจ / อ่านบัญชี, ลงรายการค่าเสื่อม / การจำหน่าย และกลับรายการ (ใน transaction ของผู้เรียก)
type Ledger interface {
	InvalidAccounts(ctx context.Context, companyID vo.CompanyID, ids []vo.AccountID) ([]vo.AccountID, error)
	AccountsByCode(ctx context.Context, companyID vo.CompanyID, codes []string) (map[string]vo.AccountID, error)
	JournalsByCode(ctx context.Context, companyID vo.CompanyID, codes []string) (map[string]vo.JournalID, error)
	JournalUsable(ctx context.Context, companyID vo.CompanyID, id vo.JournalID) (bool, error)
	AccountRefs(ctx context.Context, companyID vo.CompanyID, ids []vo.AccountID) (map[vo.AccountID]Ref, error)
	JournalRefs(ctx context.Context, companyID vo.CompanyID, ids []vo.JournalID) (map[vo.JournalID]Ref, error)
	Post(ctx context.Context, companyID vo.CompanyID, userID vo.UserID, journalID vo.JournalID, date time.Time,
		description, reference string, lines []ds.JournalLine) (vo.EntryID, string, error)
	Reverse(ctx context.Context, companyID vo.CompanyID, userID vo.UserID, entryID vo.EntryID, date time.Time, description string) error
	// DebitLines: บรรทัดเดบิตของรายการที่ผ่านแล้วบนบัญชีที่ขอ (ล่าสุดก่อน ไม่เกิน limit)
	DebitLines(ctx context.Context, companyID vo.CompanyID, accounts []vo.AccountID, from, to *time.Time, limit int) ([]LedgerLine, error)
	// DebitLine: บรรทัดเดียว — found = false เมื่อไม่ใช่บรรทัดเดบิตของรายการที่ผ่านแล้ว
	DebitLine(ctx context.Context, companyID vo.CompanyID, entryID vo.EntryID, lineNo int) (LedgerLine, bool, error)
}

// Package repositories คือสัญญา persistence ที่ application ของ finance ต้องการ
//
// กติกา: ทุก method รับ CompanyID, ไม่เปิด transaction เอง (ใช้ transaction ของ use case ใน ctx),
// Find* / Get คืน domain.Err*NotFound เมื่อไม่พบ, Create คืน domain.ErrCodeExists / ErrDocumentNoUsed เมื่อชน unique
package repositories

import (
	"context"
	"time"

	"apexis/backend/internal/modules/finance/application/dto"
	"apexis/backend/internal/modules/finance/domain/entities"
	vo "apexis/backend/internal/modules/finance/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

type CashAccountRepository interface {
	Create(ctx context.Context, a *entities.CashAccount) error
	Update(ctx context.Context, a *entities.CashAccount) error
	Delete(ctx context.Context, companyID vo.CompanyID, id vo.CashAccountID) error
	FindByID(ctx context.Context, companyID vo.CompanyID, id vo.CashAccountID) (*entities.CashAccount, error)
	FindByIDs(ctx context.Context, companyID vo.CompanyID, ids []vo.CashAccountID) ([]*entities.CashAccount, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.CashAccountID) (dto.CashAccount, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.Filter) (listing.Result[dto.CashAccount], error)
}

type SettingsRepository interface {
	// Get: ยังไม่เคยตั้ง = ค่าว่าง (ไม่ error)
	Get(ctx context.Context, companyID vo.CompanyID) (entities.Settings, error)
	Save(ctx context.Context, companyID vo.CompanyID, s entities.Settings) error
}

type WhtTypeRepository interface {
	Create(ctx context.Context, w *entities.WhtType) error
	Update(ctx context.Context, w *entities.WhtType) error
	Delete(ctx context.Context, companyID vo.CompanyID, id vo.WhtTypeID) error // soft delete
	FindByID(ctx context.Context, companyID vo.CompanyID, id vo.WhtTypeID) (*entities.WhtType, error)
	FindByIDs(ctx context.Context, companyID vo.CompanyID, ids []vo.WhtTypeID) ([]*entities.WhtType, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.WhtTypeFilter) (listing.Result[dto.WhtType], error)
}

// Sequence: เลขลำดับถัดไปของชนิดเอกสาร + ช่วงนับ — ต้องอยู่ใน transaction (แถวถูก lock จน commit)
type Sequence interface {
	NextNumber(ctx context.Context, companyID vo.CompanyID, docType vo.DocType, periodKey string) (int64, error)
}

type ReceiptRepository interface {
	// Create เขียนหัว + บรรทัด + ช่องทาง — ต้องอยู่ใน transaction
	Create(ctx context.Context, r *entities.Receipt) error
	UpdateStatus(ctx context.Context, r *entities.Receipt) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.ReceiptID) (*entities.Receipt, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.ReceiptID) (dto.Receipt, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.DocumentFilter) (listing.Result[dto.DocumentSummary], error)
}

type PaymentRepository interface {
	Create(ctx context.Context, p *entities.Payment) error
	UpdateStatus(ctx context.Context, p *entities.Payment) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.PaymentID) (*entities.Payment, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.PaymentID) (dto.Payment, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.DocumentFilter) (listing.Result[dto.DocumentSummary], error)
}

type TransferRepository interface {
	Create(ctx context.Context, t *entities.Transfer) error
	UpdateStatus(ctx context.Context, t *entities.Transfer) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.TransferID) (*entities.Transfer, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.TransferID) (dto.Transfer, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.DocumentFilter) (listing.Result[dto.Transfer], error)
}

type ReportRepository interface {
	// WithholdingPaid: บรรทัดใบจ่าย (ยังไม่ยกเลิก) ที่หักภาษี + ยอดรวม — query เดียว แบ่งหน้าใน DB
	WithholdingPaid(ctx context.Context, companyID vo.CompanyID, f dto.WithholdingFilter) (listing.Result[dto.WithholdingRow], dto.WithholdingTotals, error)
	// WithholdingReceived: ใบรับ (ยังไม่ยกเลิก) ที่ลูกค้าหักภาษีไว้ + ยอดรวม — query เดียว
	WithholdingReceived(ctx context.Context, companyID vo.CompanyID, f dto.WithholdingFilter) (listing.Result[dto.WithholdingRow], dto.WithholdingTotals, error)
	// ActiveCashAccounts: ทะเบียนเงินที่ใช้งาน (เรียงตามรหัส) พร้อมบัญชีแยกประเภทที่ผูก
	ActiveCashAccounts(ctx context.Context, companyID vo.CompanyID) ([]dto.DashboardCashAccount, error)
	// FlowTotals: ยอดรับ / จ่าย / ภาษี / จำนวนโอนของช่วง — query เดียว (UNION ALL + FILTER)
	FlowTotals(ctx context.Context, companyID vo.CompanyID, start, end time.Time) (dto.FlowTotals, error)
	// MonthlyFlows: ยอดรับ / จ่ายรายเดือนของ [from, to] — query เดียว (GROUP BY เดือน) — เดือนที่ไม่มีรายการไม่อยู่ในผล
	MonthlyFlows(ctx context.Context, companyID vo.CompanyID, from, to time.Time) ([]dto.MonthlyFlow, error)
	// RecentDocuments: เอกสารรับ / จ่าย / โอนที่ยังไม่ยกเลิกล่าสุด — query เดียว (UNION ALL)
	RecentDocuments(ctx context.Context, companyID vo.CompanyID, limit int) ([]dto.RecentDocument, error)

	// WhtFormLines: บรรทัดใบจ่ายที่หักภาษีของแบบ ภ.ง.ด. (ประเภทผู้มีเงินได้ taxType) ในเดือน เรียงวันที่ / เลขที่ / บรรทัด
	// พร้อมลำดับที่ในใบแนบ (DENSE_RANK ต่อใบจ่าย) — query เดียว ไม่แบ่งหน้า (แบบยื่น 1 เดือนต้องครบทุกบรรทัด)
	WhtFormLines(ctx context.Context, companyID vo.CompanyID, taxType vo.TaxType, start, end time.Time) ([]dto.WhtFormLine, error)
	// WhtMonthly: ยอดภาษีหัก ณ ที่จ่ายต่อเดือน / แบบ ของ [start, end] — query เดียว (GROUP BY เดือน, ประเภทผู้มีเงินได้)
	WhtMonthly(ctx context.Context, companyID vo.CompanyID, start, end time.Time) ([]dto.WhtMonthTotal, error)
	// WhtSequence: ลำดับที่ของใบจ่ายในใบแนบ ภ.ง.ด. ของเดือน (0 = ไม่มีภาษีหัก / ยกเลิกแล้ว) — query เดียว
	WhtSequence(ctx context.Context, companyID vo.CompanyID, id vo.PaymentID) (int, error)
}

// TaxFilingRepository: ทะเบียนการยื่นแบบภาษี — 1 แบบ / 1 เดือน ยังไม่ยกเลิกได้ 1 รายการ (unique partial index)
type TaxFilingRepository interface {
	// Create คืน domain.ErrTaxFilingExists เมื่อชน unique index
	Create(ctx context.Context, f *entities.TaxFiling) error
	UpdateStatus(ctx context.Context, f *entities.TaxFiling) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.TaxFilingID) (*entities.TaxFiling, error)
	// List เรียงเดือน / แบบ — ข้อมูลน้อย (ไม่เกิน 36 รายการต่อปี) จึงไม่แบ่งหน้า
	List(ctx context.Context, companyID vo.CompanyID, f dto.TaxFilingFilter) ([]*entities.TaxFiling, error)
	// Active: บันทึกที่ยังไม่ยกเลิกของแบบ / เดือน (nil = ยังไม่ยื่น)
	Active(ctx context.Context, companyID vo.CompanyID, form vo.TaxForm, month vo.TaxMonth) (*entities.TaxFiling, error)
}

// BankRepository: กระทบยอดธนาคาร — บรรทัด statement / การนำเข้า / การจับคู่ / เอกสารกระทบยอด
type BankRepository interface {
	// LockAccount: SELECT ... FOR UPDATE ทะเบียนธนาคาร — เรียงลำดับงานกระทบยอดของบัญชีเดียวกัน
	LockAccount(ctx context.Context, companyID vo.CompanyID, id vo.CashAccountID) (*entities.CashAccount, error)

	// Format: found = false เมื่อยังไม่เคยบันทึก
	Format(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID) (dto.ImportFormat, bool, error)
	SaveFormat(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, f dto.ImportFormat) error

	CreateImport(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, id vo.StatementImportID, fileName string, lines, skipped int,
		by vo.UserID, at time.Time) error
	// ImportInfo: ทะเบียน / วันที่แรกสุด / มีบรรทัดที่จับคู่แล้วหรือไม่
	ImportInfo(ctx context.Context, companyID vo.CompanyID, id vo.StatementImportID) (account vo.CashAccountID, first *time.Time, matched bool, err error)
	DeleteImport(ctx context.Context, companyID vo.CompanyID, id vo.StatementImportID) error
	Imports(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID) ([]dto.StatementImport, error)

	CreateStatementLines(ctx context.Context, lines []*entities.StatementLine) error
	// FindStatementLine: matched = อยู่ในการจับคู่แล้ว
	FindStatementLine(ctx context.Context, companyID vo.CompanyID, id vo.StatementLineID) (*entities.StatementLine, bool, error)
	UpdateStatementLine(ctx context.Context, l *entities.StatementLine) error
	DeleteStatementLine(ctx context.Context, companyID vo.CompanyID, id vo.StatementLineID) error
	// StatementLines: บรรทัดของทะเบียนตาม id พร้อมการจับคู่ (ไม่พบ = ไม่อยู่ในผล)
	StatementLines(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, ids []vo.StatementLineID) ([]dto.StatementRow, error)
	// StatementData: บรรทัดของทะเบียนช่วงวันที่ (ตรวจบรรทัดซ้ำตอนนำเข้า)
	StatementData(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, from, to time.Time) ([]entities.StatementLineData, error)
	// OutstandingStatement: บรรทัดถึงวันที่ end (หลัง after ถ้าระบุ — วันที่ยกมา) ที่ยังไม่จับคู่ หรือจับคู่ด้วยการจับคู่ที่ลงวันที่หลัง end
	OutstandingStatement(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, after *time.Time, end time.Time) ([]dto.StatementRow, error)
	// StatementBalance: ผลรวมบรรทัดถึง end (หลัง after ถ้าระบุ) + ยอดคงเหลือตามไฟล์ของบรรทัดล่าสุดที่มี (ถึง end)
	StatementBalance(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, after *time.Time, end time.Time) (vo.Money, *vo.Money, error)

	// CreateMatch: บรรทัดที่จับคู่แล้ว = domain.ErrLineMatched — book รวมรายการค้างของยอดยกมา (Key.IsOpening)
	CreateMatch(ctx context.Context, m *entities.Match, book []dto.BookRow) error
	// FindMatch: คืนทะเบียน + วันที่ของการจับคู่ + รายการบัญชีที่สร้างจากบรรทัด statement (ถ้ามี)
	FindMatch(ctx context.Context, companyID vo.CompanyID, id vo.BankMatchID) (vo.CashAccountID, time.Time, *vo.EntryID, error)
	DeleteMatch(ctx context.Context, companyID vo.CompanyID, id vo.BankMatchID) error
	// BookMatches: การจับคู่ของบรรทัดบัญชีที่ขอ (บรรทัดที่ยังไม่จับคู่ / key ของยอดยกมาไม่อยู่ในผล)
	BookMatches(ctx context.Context, companyID vo.CompanyID, keys []vo.BookKey) (map[vo.BookKey]dto.MatchRef, error)
	// Matches: การจับคู่ของทะเบียนที่ลงวันที่ในช่วง (from nil = ตั้งแต่แรก) พร้อมบรรทัด (ฝั่งบัญชีรวมรายการค้างของยอดยกมา)
	Matches(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, from *time.Time, to time.Time) ([]dto.MatchView, error)

	// LatestClosed: เอกสารกระทบยอดเดือนล่าสุดที่ปิดอยู่ของทะเบียน พร้อมรายการค้าง (ไม่มี = nil)
	LatestClosed(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID) (*entities.Reconciliation, error)
	CreateReconciliation(ctx context.Context, r *entities.Reconciliation) error
	UpdateReconStatus(ctx context.Context, r *entities.Reconciliation) error
	FindReconciliation(ctx context.Context, companyID vo.CompanyID, id vo.ReconciliationID) (*entities.Reconciliation, error)
	GetReconciliation(ctx context.Context, companyID vo.CompanyID, id vo.ReconciliationID) (dto.Reconciliation, error)
	ListReconciliations(ctx context.Context, companyID vo.CompanyID, f dto.ReconFilter) (listing.Result[dto.ReconSummary], error)

	// Opening: ยอดยกมาของทะเบียน + การจับคู่ของรายการค้างที่จับคู่แล้ว — query เดียว (ยังไม่มี = nil)
	Opening(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID) (*entities.BankOpening, map[vo.OpeningItemID]dto.MatchRef, error)
	CreateOpening(ctx context.Context, o *entities.BankOpening) error
	// ReplaceOpening: แก้หัว + แทนที่รายการค้างทั้งหมด — รายการที่จับคู่แล้วลบไม่ได้ (FK) = domain.ErrOpeningMatched
	ReplaceOpening(ctx context.Context, o *entities.BankOpening) error
	DeleteOpening(ctx context.Context, companyID vo.CompanyID, id vo.BankOpeningID) error
	// MatchSplits: มีการจับคู่ของทะเบียนที่ลงวันที่หลัง date แต่มีบรรทัด statement / บัญชีลงวันที่ถึง date หรือไม่ — query เดียว
	MatchSplits(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID, date time.Time) (bool, error)
}

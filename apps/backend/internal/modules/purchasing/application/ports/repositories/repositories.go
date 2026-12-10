// Package repositories คือสัญญา (port) ที่ application ของ purchasing ต้องการจาก persistence
//
// กติกา: ทุก method รับ CompanyID, ไม่เปิด transaction เอง; Find* / Get คืน domain.Err*NotFound เมื่อไม่พบ
package repositories

import (
	"apexis/backend/internal/platform/dashperiod"
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/purchasing/application/dto"
	"apexis/backend/internal/modules/purchasing/domain/entities"
	vo "apexis/backend/internal/modules/purchasing/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

type SettingsRepository interface {
	// Get: ยังไม่เคยตั้ง = entities.DefaultSettings()
	Get(ctx context.Context, companyID vo.CompanyID) (entities.Settings, error)
	Save(ctx context.Context, companyID vo.CompanyID, s entities.Settings) error
}

type SupplierRepository interface {
	Create(ctx context.Context, s *entities.Supplier) error // domain.ErrCodeExists เมื่อรหัสซ้ำ
	Update(ctx context.Context, s *entities.Supplier) error
	Delete(ctx context.Context, companyID vo.CompanyID, id vo.SupplierID) error // soft delete
	FindByID(ctx context.Context, companyID vo.CompanyID, id vo.SupplierID) (*entities.Supplier, error)
	InUse(ctx context.Context, companyID vo.CompanyID, id vo.SupplierID) (bool, error)
	// TaxIDOwner: รหัสผู้ขายอื่นที่ใช้เลขผู้เสียภาษีนี้อยู่ ("" = ไม่มี) — ใช้แจ้ง error ที่อ่านเข้าใจได้ (DB unique index เป็นตัวกันจริง)
	TaxIDOwner(ctx context.Context, companyID vo.CompanyID, taxID string, except *vo.SupplierID) (string, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.SupplierID) (dto.Supplier, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.SupplierFilter) (listing.Result[dto.Supplier], error)
	// IDsByCode: รหัส (ตัวพิมพ์เล็ก) -> id ของผู้ขายที่ยังไม่ถูกลบ — คิวรีเดียว; รหัสที่ไม่พบไม่อยู่ใน map
	IDsByCode(ctx context.Context, companyID vo.CompanyID, codes []string) (map[string]vo.SupplierID, error)
}

// Sequence: เลขลำดับถัดไปต่อชนิดเอกสาร + คีย์ช่วงนับ (numbering.Format.PeriodKey)
// lock แถวลำดับจน commit (ไม่ซ้ำ / ไม่ขาดตอน)
type Sequence interface {
	NextNumber(ctx context.Context, companyID vo.CompanyID, docType vo.DocType, periodKey string) (int64, error)
}

type OrderRepository interface {
	// Create / Update เขียนหัว + บรรทัด (Update แทนที่บรรทัดของ draft) — ต้องอยู่ใน transaction
	Create(ctx context.Context, o *entities.Order) error
	Update(ctx context.Context, o *entities.Order) error
	// SaveProgress เขียนสถานะ / การอนุมัติ / ปิด / ยกเลิก และความคืบหน้าของทุกบรรทัด
	SaveProgress(ctx context.Context, o *entities.Order) error
	Delete(ctx context.Context, companyID vo.CompanyID, id vo.OrderID) error // ลบจริง (เฉพาะ draft)
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.OrderID) (*entities.Order, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.OrderID) (dto.Order, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.DocumentFilter) (listing.Result[dto.OrderSummary], error)
}

type ReceiptRepository interface {
	Create(ctx context.Context, r *entities.Receipt) error
	UpdateStatus(ctx context.Context, r *entities.Receipt) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.ReceiptID) (*entities.Receipt, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.ReceiptID) (dto.Receipt, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.DocumentFilter) (listing.Result[dto.ReceiptSummary], error)
}

// PurchaseDocumentRepository: รายการรวมเอกสารซื้อทุกชนิด (ใบสั่ง / ใบรับ / ใบแจ้งหนี้ × สินค้า / บริการ)
// query เดียว — f.Types ต้องไม่ว่าง (use case กรองตามสิทธิ์แล้ว)
type PurchaseDocumentRepository interface {
	List(ctx context.Context, companyID vo.CompanyID, f dto.PurchaseDocumentFilter) (listing.Result[dto.PurchaseDocument], error)
}

type InvoiceRepository interface {
	// SupplierInvoiceNoUsed: เลขที่ใบแจ้งหนี้ของผู้ขายนี้ถูกบันทึกแล้ว (ยังไม่ยกเลิก)
	SupplierInvoiceNoUsed(ctx context.Context, companyID vo.CompanyID, supplierID vo.SupplierID, no string) (bool, error)
	Create(ctx context.Context, i *entities.Invoice) error
	UpdateStatus(ctx context.Context, i *entities.Invoice) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.InvoiceID) (*entities.Invoice, error)
	// LockForSettlement โหลดหัวใบแจ้งหนี้ (ไม่มีบรรทัด) พร้อม lock FOR UPDATE เรียงตาม id — query เดียว
	LockForSettlement(ctx context.Context, companyID vo.CompanyID, ids []vo.InvoiceID) ([]*entities.Invoice, error)
	// SavePaid เขียนยอดจ่ายแล้วของหลายใบ — statement เดียว
	SavePaid(ctx context.Context, invoices []*entities.Invoice) error
	// SaveVat เขียนภาษีซื้อยังไม่ถึงกำหนดที่ได้รับใบกำกับ / ลดหนี้แล้วของใบ — statement เดียว
	SaveVat(ctx context.Context, i *entities.Invoice) error
	// SaveApplied: ยอดที่ถูกหักของใบมัดจำ
	SaveApplied(ctx context.Context, i *entities.Invoice) error
	// OpenDeposits: มัดจำของผู้ขายที่จ่ายครบแล้วและยังหักได้
	OpenDeposits(ctx context.Context, companyID vo.CompanyID, supplierID vo.SupplierID) ([]dto.OpenDeposit, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.InvoiceID) (dto.Invoice, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.DocumentFilter) (listing.Result[dto.InvoiceSummary], error)
	// Open: ใบแจ้งหนี้ที่ยังค้างจ่ายของผู้ขาย เรียงวันครบกำหนด — query เดียว
	Open(ctx context.Context, companyID vo.CompanyID, supplierID vo.SupplierID) ([]dto.OpenInvoice, error)
}

// TaxInvoiceRepository: ใบกำกับภาษีที่ได้รับจากผู้ขายภายหลังใบแจ้งหนี้ (ทำให้ภาษีซื้อยังไม่ถึงกำหนดถึงกำหนด)
type TaxInvoiceRepository interface {
	Create(ctx context.Context, t dto.TaxInvoiceRecord) error
	// FindForUpdate: ใบกำกับของใบแจ้งหนี้นี้ พร้อม lock
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, invoiceID vo.InvoiceID, id uuid.UUID) (dto.TaxInvoiceRecord, error)
	Cancel(ctx context.Context, companyID vo.CompanyID, id uuid.UUID, by vo.UserID, at time.Time) error
	// NoUsed: เลขที่ใบกำกับของผู้ขายนี้ถูกบันทึกแล้ว (ยังไม่ยกเลิก)
	NoUsed(ctx context.Context, companyID vo.CompanyID, supplierID vo.SupplierID, no string) (bool, error)
}

type CreditNoteRepository interface {
	Create(ctx context.Context, c *entities.CreditNote) error
	UpdateStatus(ctx context.Context, c *entities.CreditNote) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.CreditNoteID) (*entities.CreditNote, error)
	// SupplierNoUsed: เลขที่ใบลดหนี้ของผู้ขายนี้ถูกบันทึกแล้ว (ยังไม่ยกเลิก)
	SupplierNoUsed(ctx context.Context, companyID vo.CompanyID, supplierID vo.SupplierID, no string) (bool, error)
	// InvoiceCredits: ยอดส่งคืน / ลดหนี้แล้วต่อ line_no ของใบแจ้งหนี้ (ใบลดหนี้ที่ยังไม่ยกเลิก) — query เดียว
	InvoiceCredits(ctx context.Context, companyID vo.CompanyID, invoiceID vo.InvoiceID) (map[int]dto.LineCredit, error)
	// HasPosted: ใบแจ้งหนี้มีใบลดหนี้ที่ยังไม่ยกเลิก
	HasPosted(ctx context.Context, companyID vo.CompanyID, invoiceID vo.InvoiceID) (bool, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.CreditNoteID) (dto.CreditNote, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.DocumentFilter) (listing.Result[dto.CreditNoteSummary], error)
}

// SettlementRepository: ประวัติการตัดยอดใบแจ้งหนี้จากเอกสารจ่ายเงินของ finance (ใช้คำนวณอายุเจ้าหนี้ ณ วันที่)
type SettlementRepository interface {
	Create(ctx context.Context, companyID vo.CompanyID, doc dto.SettlementDoc, lines []dto.SettlementLine) error
	// LockDocument: รายการที่ยังมีผลของเอกสาร (FOR UPDATE) — ว่าง = ไม่พบ / ยกเลิกแล้ว
	LockDocument(ctx context.Context, companyID vo.CompanyID, documentID uuid.UUID) ([]dto.SettlementLine, error)
	Cancel(ctx context.Context, companyID vo.CompanyID, documentID uuid.UUID) error
}

// CreditRepository: เครดิตของผู้ขาย + การใช้เครดิตในเอกสารของ finance (หักกลบ / จ่ายคืน)
type CreditRepository interface {
	Create(ctx context.Context, c *entities.Credit) error
	// LockByIDs / LockBySource: FOR UPDATE เรียง id (กัน deadlock) — LockByIDs ไม่พบบางรายการ = ErrCreditNotFound
	LockByIDs(ctx context.Context, companyID vo.CompanyID, ids []vo.CreditID) ([]*entities.Credit, error)
	LockBySource(ctx context.Context, companyID vo.CompanyID, sourceID uuid.UUID) ([]*entities.Credit, error)
	SaveState(ctx context.Context, credits []*entities.Credit) error
	CreateUses(ctx context.Context, companyID vo.CompanyID, doc dto.SettlementDoc, uses []dto.CreditUse) error
	// LockUses: การใช้ที่ยังมีผลของเอกสาร (FOR UPDATE)
	LockUses(ctx context.Context, companyID vo.CompanyID, documentID uuid.UUID) ([]dto.CreditUse, error)
	CancelUses(ctx context.Context, companyID vo.CompanyID, documentID uuid.UUID) error
	// Open: เครดิตที่ยังเหลือของผู้ขาย (supplierID nil = ทุกราย) เรียงตามวันที่
	Open(ctx context.Context, companyID vo.CompanyID, supplierID *vo.SupplierID) ([]dto.OpenCredit, error)
}

type ReportRepository interface {
	Outstanding(ctx context.Context, companyID vo.CompanyID, f dto.OutstandingFilter) (listing.Result[dto.OutstandingRow], error)
	// Aging: ใบแจ้งหนี้ที่ลงบัญชีถึงวันที่ asOf (ยังไม่ยกเลิก) ตามอายุนับจากวันครบกำหนด — แบ่งหน้าใน DB
	Aging(ctx context.Context, companyID vo.CompanyID, f dto.AgingFilter) (listing.Result[dto.AgingRow], dto.AgingRow, error)
	// Dashboard: ภาพรวมแอปจัดซื้อในช่วง (aggregate ไม่กี่ query)
	Dashboard(ctx context.Context, companyID vo.CompanyID, p dashperiod.Period) (dto.Dashboard, error)
	// InputVat: รายงานภาษีซื้อ (ใบแจ้งหนี้ + ใบลดหนี้ติดลบ) แบ่งหน้าใน DB พร้อมยอดรวมทุกแถว
	InputVat(ctx context.Context, companyID vo.CompanyID, f dto.InputVatFilter) (listing.Result[dto.InputVatRow], dto.InputVatRow, error)
	// VatTotals: ยอดรวมภาษีซื้อของช่วงวันที่ (ใบแจ้งหนี้ - ใบลดหนี้) — query เดียว
	VatTotals(ctx context.Context, companyID vo.CompanyID, start, end time.Time) (dto.VatTotals, error)
	// UndueInputVat: ซื้อบริการที่ภาษีซื้อยังรอใบกำกับ ณ วันที่ — แบ่งหน้าใน DB พร้อมยอดรวม
	UndueInputVat(ctx context.Context, companyID vo.CompanyID, f dto.UndueInputVatFilter) (listing.Result[dto.UndueInputVatRow], dto.UndueInputVatRow, error)
	// EntryDocuments: เอกสารซื้อที่ลงรายการบัญชีที่ขอ พร้อมบรรทัดที่ลงเดบิตบัญชีของสินค้า — query เดียว
	EntryDocuments(ctx context.Context, companyID vo.CompanyID, entryIDs []vo.EntryID) ([]dto.EntryDocument, error)
	// OnOrder: จำนวนที่สั่งซื้อแล้วยังไม่รับ (ใบสั่งซื้อที่อนุมัติ) ต่อสินค้า — query เดียว (สินค้าที่ไม่มีค้างรับไม่อยู่ใน map)
	OnOrder(ctx context.Context, companyID vo.CompanyID, itemIDs []vo.ItemID) (map[vo.ItemID]decimal.Decimal, error)
}

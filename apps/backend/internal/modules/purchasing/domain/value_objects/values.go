// Package valueobjects คือ value object ของ purchasing
package valueobjects

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/purchasing/domain/errors"
)

// ---------- ID ----------
//
// CompanyID / UserID / FiscalPeriodID เป็น id ของ organization / identity
// ItemID / WarehouseID / StockDocumentID เป็น id ของ inventory; AccountID / JournalID / EntryID เป็นของ ledger
type (
	CompanyID       uuid.UUID
	UserID          uuid.UUID
	FiscalPeriodID  uuid.UUID
	SupplierID      uuid.UUID
	OrderID         uuid.UUID
	ReceiptID       uuid.UUID
	InvoiceID       uuid.UUID
	CreditNoteID    uuid.UUID
	CreditID        uuid.UUID // เครดิตของผู้ขาย (ใบลดหนี้เกินยอดค้าง / จ่ายเงินเกิน)
	ItemID          uuid.UUID
	WarehouseID     uuid.UUID
	StockDocumentID uuid.UUID
	AccountID       uuid.UUID
	JournalID       uuid.UUID
	EntryID         uuid.UUID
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
func (id SupplierID) String() string   { return IDString(id) }
func (id OrderID) String() string      { return IDString(id) }
func (id ReceiptID) String() string    { return IDString(id) }
func (id InvoiceID) String() string    { return IDString(id) }
func (id CreditNoteID) String() string { return IDString(id) }
func (id ItemID) String() string       { return IDString(id) }
func (id WarehouseID) String() string  { return IDString(id) }
func (id AccountID) String() string    { return IDString(id) }
func (id JournalID) String() string    { return IDString(id) }
func (id EntryID) String() string      { return IDString(id) }

// ---------- ข้อความ ----------

var (
	codePattern     = regexp.MustCompile(`^[0-9A-Z][0-9A-Z._/-]{0,29}$`)
	taxIDPattern    = regexp.MustCompile(`^[0-9]{13}$`)
	branchNoPattern = regexp.MustCompile(`^[0-9]{5}$`)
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

// TaxID: เลขประจำตัวผู้เสียภาษี 13 หลัก (ว่างได้ เช่น ผู้ขายต่างประเทศ)
func TaxID(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s != "" && !taxIDPattern.MatchString(s) {
		return "", domain.ErrInvalidTaxID
	}
	return s, nil
}

// BranchNo: เลขสาขาตามใบกำกับภาษี 5 หลัก — ว่าง = สำนักงานใหญ่ (00000)
func BranchNo(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "00000", nil
	}
	if !branchNoPattern.MatchString(s) {
		return "", domain.ErrInvalidBranchNo
	}
	return s, nil
}

// IsDateOnly: วันที่ใน domain ต้องเป็นเที่ยงคืน UTC
func IsDateOnly(t time.Time) bool {
	return !t.IsZero() && t.Location() == time.UTC && t.Equal(t.Truncate(24*time.Hour))
}

// ---------- ตัวเลข ----------

type (
	Quantity = decimal.Decimal
	Money    = decimal.Decimal
)

func MustDecimal(s string) decimal.Decimal { return decimal.RequireFromString(s) }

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

// OrderStatus: draft -> approved -> closed (รับครบ + แจ้งหนี้ครบ หรือปิดเอง) / cancelled (ยังไม่มีการรับ)
type OrderStatus string

const (
	OrderDraft     OrderStatus = "draft"
	OrderApproved  OrderStatus = "approved"
	OrderClosed    OrderStatus = "closed"
	OrderCancelled OrderStatus = "cancelled"
)

var OrderStatuses = []OrderStatus{OrderDraft, OrderApproved, OrderClosed, OrderCancelled}

func ParseOrderStatus(raw string) (OrderStatus, error) {
	return parseEnum(raw, OrderStatuses, domain.ErrInvalidStatus)
}

// DocStatus ของใบรับสินค้า / ใบแจ้งหนี้: สร้างแล้วลงบัญชีทันที (posted) -> ยกเลิกด้วยการกลับรายการ (cancelled)
type DocStatus string

const (
	DocPosted    DocStatus = "posted"
	DocCancelled DocStatus = "cancelled"
)

var DocStatuses = []DocStatus{DocPosted, DocCancelled}

func ParseDocStatus(raw string) (DocStatus, error) {
	return parseEnum(raw, DocStatuses, domain.ErrInvalidStatus)
}

// AccountingSystem ของปีบัญชี (กำหนดใน inventory)
type AccountingSystem string

const (
	Perpetual AccountingSystem = "perpetual"
	Periodic  AccountingSystem = "periodic"
)

func parseEnum[T ~string](raw string, allowed []T, invalid error) (T, error) {
	if slices.Contains(allowed, T(raw)) {
		return T(raw), nil
	}
	return "", invalid
}

// CreditNoteKind ของใบลดหนี้ผู้ขาย: return = ส่งคืนสินค้า (ตัดสต็อกออก), allowance = ลดราคา / ส่วนลดภายหลัง (ไม่มีสินค้าเคลื่อนไหว)
type CreditNoteKind string

const (
	CreditReturn    CreditNoteKind = "return"
	CreditAllowance CreditNoteKind = "allowance"
)

var CreditNoteKinds = []CreditNoteKind{CreditReturn, CreditAllowance}

func ParseCreditNoteKind(raw string) (CreditNoteKind, error) {
	return parseEnum(raw, CreditNoteKinds, domain.ErrInvalidKind)
}

// DocType คือชนิดเอกสารของจัดซื้อที่ลงทะเบียนกับ organization เพื่อตั้งรูปแบบเลขที่
type DocType string

const (
	DocOrder             DocType = "purchasing.order"
	DocReceipt           DocType = "purchasing.receipt"
	DocInvoice           DocType = "purchasing.invoice"
	DocCreditNote        DocType = "purchasing.credit_note"
	DocWorkOrder         DocType = "purchasing.work_order"
	DocServiceAcceptance DocType = "purchasing.service_acceptance"
	DocServiceInvoice    DocType = "purchasing.service_invoice"
	DocDeposit           DocType = "purchasing.deposit" // มัดจำจ่ายผู้ขาย
	DocOpening           DocType = "purchasing.opening" // เจ้าหนี้ยกมา (ใบแจ้งหนี้ค้างจ่าย ณ วันเริ่มใช้ระบบ)
)

var DocTypes = []DocType{DocOrder, DocReceipt, DocInvoice, DocWorkOrder, DocServiceAcceptance, DocServiceInvoice, DocCreditNote, DocDeposit, DocOpening}

// Prefix คือ prefix เริ่มต้นของเลขที่ (บริษัทเปลี่ยนได้)
func (t DocType) Prefix() string {
	switch t {
	case DocOrder:
		return "PO"
	case DocReceipt:
		return "RC"
	case DocInvoice:
		return "PI"
	case DocCreditNote:
		return "PCN"
	case DocWorkOrder:
		return "WO"
	case DocServiceAcceptance:
		return "SA"
	case DocServiceInvoice:
		return "SI"
	case DocDeposit:
		return "PD"
	case DocOpening:
		return "AP"
	default:
		return "PV"
	}
}

func (t DocType) Name() string {
	switch t {
	case DocOrder:
		return "ใบสั่งซื้อ"
	case DocReceipt:
		return "ใบรับสินค้า"
	case DocInvoice:
		return "ซื้อสินค้า (ใบแจ้งหนี้ / ใบกำกับภาษีผู้ขาย)"
	case DocCreditNote:
		return "ใบลดหนี้ผู้ขาย"
	case DocWorkOrder:
		return "ใบสั่งจ้าง"
	case DocServiceAcceptance:
		return "ใบตรวจรับงาน"
	case DocServiceInvoice:
		return "ซื้อบริการ (ใบแจ้งหนี้ค่าบริการผู้ขาย)"
	case DocDeposit:
		return "มัดจำจ่ายผู้ขาย"
	case DocOpening:
		return "เจ้าหนี้ยกมา"
	default:
		return "ใบจ่ายชำระ"
	}
}

// PurchaseKind คือสายของเอกสารจัดซื้อ — เอกสารแต่ละใบเป็นสายเดียว (จุดเกิดภาษีซื้อต่างกัน)
//
//	goods   = ซื้อสินค้า (สินค้านับสต็อก / ไม่นับสต็อก): ใบสั่งซื้อ -> ใบรับสินค้า -> ซื้อสินค้า — ภาษีซื้อเกิดตามใบกำกับที่มากับสินค้า
//	service = จ้างบริการ (สินค้าชนิดบริการ): ใบสั่งจ้าง -> ใบตรวจรับงาน -> ซื้อบริการ — ภาษีซื้อรอใบกำกับที่ผู้ขายออกเมื่อได้รับเงิน (ม.78/1, ม.82/3)
type PurchaseKind string

const (
	KindGoods   PurchaseKind = "goods"
	KindService PurchaseKind = "service"
	// KindDeposit: มัดจำ / เงินจ่ายล่วงหน้าตามใบสั่งซื้อ / ใบสั่งจ้าง (ไม่มีบรรทัด) — หักในซื้อสินค้า / ซื้อบริการภายหลัง
	KindDeposit PurchaseKind = "deposit"
	// KindOpening: เจ้าหนี้ยกมา — ใบที่ค้างจ่าย ณ วันเริ่มใช้ระบบ (ไม่มีใบสั่ง / บรรทัด, ไม่ใช่ยอดซื้อของงวด);
	// ภาษีซื้อยังไม่ถึงกำหนดของใบบริการเดิมระบุได้ — ใช้สิทธิเมื่อบันทึกใบกำกับที่ได้รับเหมือนซื้อบริการ
	KindOpening PurchaseKind = "opening"
)

// OrderDoc / ReceiptDoc / InvoiceDoc คือชนิดเลขที่ของเอกสารแต่ละสาย
func (k PurchaseKind) OrderDoc() DocType {
	if k == KindService {
		return DocWorkOrder
	}
	return DocOrder
}

func (k PurchaseKind) ReceiptDoc() DocType {
	if k == KindService {
		return DocServiceAcceptance
	}
	return DocReceipt
}

func (k PurchaseKind) InvoiceDoc() DocType {
	switch k {
	case KindService:
		return DocServiceInvoice
	case KindDeposit:
		return DocDeposit
	case KindOpening:
		return DocOpening
	}
	return DocInvoice
}

// PurchaseDocType คือชนิดเอกสารในรายการรวม "เอกสารซื้อ" (GET /purchase-documents?type=)
// = ขั้นของเอกสาร (ใบสั่ง / ใบรับ / ใบแจ้งหนี้) × สาย (สินค้า / บริการ)
type PurchaseDocType string

const (
	DocTypeOrder             PurchaseDocType = "order"              // ใบสั่งซื้อ
	DocTypeReceipt           PurchaseDocType = "receipt"            // ใบรับสินค้า
	DocTypeInvoice           PurchaseDocType = "invoice"            // ซื้อสินค้า
	DocTypeWorkOrder         PurchaseDocType = "work_order"         // ใบสั่งจ้าง
	DocTypeServiceAcceptance PurchaseDocType = "service_acceptance" // ใบตรวจรับงาน
	DocTypeServiceInvoice    PurchaseDocType = "service_invoice"    // ซื้อบริการ
)

var PurchaseDocTypes = []PurchaseDocType{
	DocTypeOrder, DocTypeReceipt, DocTypeInvoice, DocTypeWorkOrder, DocTypeServiceAcceptance, DocTypeServiceInvoice,
}

func ParsePurchaseDocType(raw string) (PurchaseDocType, error) {
	return parseEnum(raw, PurchaseDocTypes, domain.ErrInvalidDocType)
}

// Kind: สายของชนิดเอกสาร
func (t PurchaseDocType) Kind() PurchaseKind {
	switch t {
	case DocTypeWorkOrder, DocTypeServiceAcceptance, DocTypeServiceInvoice:
		return KindService
	}
	return KindGoods
}

// ReadPermission: สิทธิ์อ่านของชนิดเอกสาร (สิทธิ์เดียวกับ endpoint รายการของเอกสารนั้น)
func (t PurchaseDocType) ReadPermission() Permission {
	p := t.Kind().Perms()
	switch t {
	case DocTypeReceipt, DocTypeServiceAcceptance:
		return p.ReceiptRead
	case DocTypeInvoice, DocTypeServiceInvoice:
		return p.InvoiceRead
	}
	return p.OrderRead
}

// KindOrDefault: ค่าว่าง (ข้อมูลเดิมก่อนแยกสาย) = สินค้า
func KindOrDefault(raw string) PurchaseKind {
	if raw == string(KindService) || raw == string(KindDeposit) || raw == string(KindOpening) {
		return PurchaseKind(raw)
	}
	return KindGoods
}

// TaxType ของผู้ขาย — กำหนดแบบยื่นภาษีหัก ณ ที่จ่าย: individual = ภ.ง.ด.3, juristic = ภ.ง.ด.53
type TaxType string

const (
	TaxIndividual TaxType = "individual"
	TaxJuristic   TaxType = "juristic"
)

var TaxTypes = []TaxType{TaxIndividual, TaxJuristic}

func ParseTaxType(raw string) (TaxType, error) {
	return parseEnum(raw, TaxTypes, domain.ErrInvalidTaxType)
}

// Form คือแบบยื่นภาษีหัก ณ ที่จ่าย
func (t TaxType) Form() string {
	if t == TaxIndividual {
		return "pnd3"
	}
	return "pnd53"
}

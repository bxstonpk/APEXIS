// Package integration คือ "สัญญากลาง" ของการเรียกข้าม module (shared kernel)
//
// public API ของ module ใช้ uuid / primitive / type ในแพ็กเกจนี้เท่านั้น
// เพื่อไม่ให้ module หนึ่ง import type ภายในของอีก module
//
//   - ledger.Module: ลงบัญชีจาก module อื่น (JournalLine), กลับรายการ, ตรวจบัญชี, อ่านยอด
//   - inventory.Module: ข้อมูลสินค้าสำหรับจัดซื้อ (Item), ออกใบรับเข้า (ReceiptLine / Receipt), ยกเลิก
package integration

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ErrRejected: module ปลายทางปฏิเสธคำขอด้วยกฎธุรกิจ (เช่นงวดปิด, สต็อกไม่พอ)
// ถูก wrap ด้วยข้อความจาก module ปลายทาง — ผู้เรียกแปลงเป็น HTTP 422 พร้อมรายละเอียดได้
var ErrRejected = errors.New("rejected")

// Reject ห่อ error กฎธุรกิจของ module ปลายทางเป็น ErrRejected (คงข้อความเดิมไว้)
func Reject(module string, err error) error {
	return fmt.Errorf("%w by %s: %v", ErrRejected, module, err)
}

// ---------- ledger ----------

// FiscalYearCreatedHook ถูกเรียกหลังสร้างปีบัญชีใหม่ ภายใน transaction เดียวกัน (error = ยกเลิกการสร้างปี)
// ledger ใช้ผ่านรายการกลับอัตโนมัติของรายการปรับปรุงที่รอปีนี้
type FiscalYearCreatedHook func(ctx context.Context, companyID uuid.UUID, year int) error

// FiscalYearStatus คือปีบัญชี (organization) พร้อมจำนวนงวดทั้งหมด / งวดที่ยังเปิด — ledger ใช้กับการปิดบัญชีสิ้นปี
type FiscalYearStatus struct {
	Year        int
	Start       time.Time
	End         time.Time
	Periods     int
	OpenPeriods int
}

// JournalLine คือบรรทัดรายการบัญชีที่ module อื่นส่งให้ ledger ลงบัญชี (เดบิตหรือเครดิตด้านเดียว)
type JournalLine struct {
	AccountID   uuid.UUID
	Debit       decimal.Decimal
	Credit      decimal.Decimal
	Description string
	// ProjectSiteID: มิติโครงการของบรรทัด (ไม่บังคับ — ledger ตรวจว่ามีอยู่ในบริษัท)
	ProjectSiteID *uuid.UUID
	// DepartmentID: มิติแผนกของบรรทัด (ไม่บังคับ)
	DepartmentID *uuid.UUID
}

// PostedEntry คือผลของการลงบัญชี
type PostedEntry struct {
	EntryID uuid.UUID
	EntryNo string
}

// LedgerDebitLine: บรรทัดเดบิตของรายการบัญชีที่ผ่านแล้ว (ไม่ใช่รายการกลับ และยังไม่ถูกกลับ)
// ทรัพย์สินถาวรขึ้นทะเบียนจากบรรทัดเดบิตบัญชีราคาทุน (ซื้อ / รับสินค้า / จ่ายเงิน / เงินสดย่อย / บันทึกเอง)
type LedgerDebitLine struct {
	EntryID      uuid.UUID
	LineNo       int
	EntryNo      string
	Date         time.Time
	Reference    string
	Description  string // คำอธิบายบรรทัด (ว่าง = คำอธิบายรายการ)
	AccountID    uuid.UUID
	Amount       decimal.Decimal
	DepartmentID *uuid.UUID
}

// PurchaseEntryDoc: เอกสารซื้อที่ลงรายการบัญชี EntryID (ใบรับสินค้า / ใบแจ้งหนี้ / ซื้อบริการ)
// ทรัพย์สินถาวรแสดงผู้ขาย / เลขที่ และใช้บรรทัดสินค้าเติมชื่อ / ราคาทุนตอนขึ้นทะเบียน
type PurchaseEntryDoc struct {
	EntryID    uuid.UUID
	Type       string // goods_receipt / supplier_invoice / service_invoice
	ID         uuid.UUID
	DocumentNo string
	Supplier   Ref
	Items      []PurchaseEntryItem
}

// PurchaseEntryItem: บรรทัดของเอกสารซื้อที่ลงเดบิตบัญชี AccountID
type PurchaseEntryItem struct {
	AccountID   uuid.UUID
	Item        Ref
	Description string
	Quantity    decimal.Decimal
	Amount      decimal.Decimal
}

// LedgerLineKey: บรรทัดของรายการบัญชี (entry, line_no)
type LedgerLineKey struct {
	EntryID uuid.UUID
	LineNo  int
}

// LedgerAccountLineQuery: บรรทัดของรายการที่ผ่านแล้ว (รวมรายการกลับ) บนบัญชีเดียว ที่ลงวันที่ไม่เกิน To
// และเข้าเงื่อนไขอย่างน้อยหนึ่งข้อ: วันที่ >= From (From nil = ทุกวันที่), ผ่านหลัง PostedAfter, หรืออยู่ใน Keys
// KeysOnly = เฉพาะบรรทัดใน Keys (ไม่จำกัดวันที่)
type LedgerAccountLineQuery struct {
	AccountID   uuid.UUID
	From        *time.Time
	To          time.Time
	PostedAfter *time.Time
	Keys        []LedgerLineKey
	KeysOnly    bool
}

// LedgerAccountLine: Amount = เดบิต - เครดิต; ReversalOfID = รายการนี้กลับรายการใด
type LedgerAccountLine struct {
	EntryID      uuid.UUID
	LineNo       int
	EntryNo      string
	Date         time.Time
	Reference    string
	Description  string
	Amount       decimal.Decimal
	ReversalOfID *uuid.UUID
}

// ---------- เงินสดย่อย (pettycash) ----------

// PettyCashVoucher: ใบสำคัญจ่ายที่ module อื่นออกจากกองทุน (อนุมัติทันที) เช่นเงินเบิกล่วงหน้าของผู้รับเหมา (hr)
// บรรทัดเดียว ไม่มี VAT: Dr AccountID / เงินออกจากกองทุน (การเงินชดเชยกองทุนภายหลังตามปกติ)
type PettyCashVoucher struct {
	FundID      uuid.UUID
	Date        time.Time
	PayeeName   string
	PayeeTaxID  string
	AccountID   uuid.UUID
	Description string
	Amount      decimal.Decimal
}

// IssuedDocument คือเอกสารที่ module ปลายทางออกให้
type IssuedDocument struct {
	ID         uuid.UUID
	DocumentNo string
}

// ---------- organization ----------

// ProjectSite คือโครงการ / ไซต์งานของ organization (module อื่นใช้ตรวจสถานะ / ช่วงวันที่ และแสดงชื่อ)
type ProjectSite struct {
	ID        uuid.UUID
	Code      string
	Name      string
	Status    string // planned / active / closed
	StartDate time.Time
	EndDate   *time.Time
}

// ---------- inventory ----------

// AccountingSystem คือระบบบัญชีสินค้าของบริษัท (ตั้งต่อปีบัญชี)
type AccountingSystem string

const (
	Perpetual AccountingSystem = "perpetual" // บันทึกสินค้าคงเหลือ / ต้นทุนขายทันที
	Periodic  AccountingSystem = "periodic"  // ลงบัญชีซื้อระหว่างงวด ปรับปรุงสินค้าคงเหลือสิ้นงวด
)

// Item คือข้อมูลสินค้าที่จัดซื้อใช้ — บัญชีถูก resolve แล้ว (สินค้า -> หมวด -> ค่าเริ่มต้นของบริษัท; uuid.Nil = ไม่ได้ตั้ง)
type Item struct {
	ID                 uuid.UUID
	Code               string
	Name               string
	Uom                string // รหัสหน่วยนับ
	Stock              bool   // ชนิด stock (นับสต็อก / มีใบรับเข้า)
	Service            bool   // ชนิดบริการ (ขาย: ภาษีเกิดเมื่อรับชำระ ม.78/1)
	Active             bool
	PurchaseAccountID  uuid.UUID
	InventoryAccountID uuid.UUID
	RevenueAccountID   uuid.UUID // uuid.Nil = ไม่ได้ตั้งที่สินค้า / หมวด (ใช้ค่าเริ่มต้นของค่าตั้งขาย)
}

// Ref คือรหัส / ชื่อของข้อมูลหลักใน module อื่น (เช่นบัญชี / สมุดรายวันของ ledger) สำหรับแสดงในเอกสาร
type Ref struct {
	ID   uuid.UUID
	Code string
	Name string
}

// Warehouse คือคลังสินค้าของ inventory (ใช้แสดงชื่อ / ตรวจสถานะในเอกสารของ module อื่น)
type Warehouse struct {
	ID     uuid.UUID
	Code   string
	Name   string
	Active bool
}

// PurchaseContext คือข้อมูลที่จัดซื้อต้องใช้ ณ วันที่เอกสาร
type PurchaseContext struct {
	System AccountingSystem
	Items  map[uuid.UUID]Item
}

// ReceiptLine คือบรรทัดใบรับเข้าที่จัดซื้อส่งให้ inventory
type ReceiptLine struct {
	ItemID   uuid.UUID
	Quantity decimal.Decimal
	UnitCost decimal.Decimal // ราคาก่อน VAT ต่อหน่วย
}

// IssueLine คือบรรทัดใบเบิก (ตัดสต็อก FIFO) ที่ module ขายส่งให้ inventory
type IssueLine struct {
	ItemID   uuid.UUID
	Quantity decimal.Decimal
}

// Receipt คือผลของการออกเอกสารสต็อก (ใบรับเข้า / ใบเบิก) — LineValues คือมูลค่าที่ inventory บันทึกจริง
// (ใบเบิก = ต้นทุน FIFO ของแต่ละบรรทัด)
type Receipt struct {
	DocumentID uuid.UUID
	DocumentNo string
	LineValues []decimal.Decimal
}

// ---------- เลขที่เอกสาร ----------

// DocumentType คือชนิดเอกสารที่ module ลงทะเบียนกับ organization เพื่อให้บริษัทตั้งรูปแบบเลขที่ได้
//
//	Key: "<module>.<ชนิด>" เช่น "purchasing.payment" — ไม่เปลี่ยนหลังใช้งานจริง
type DocumentType struct {
	Key           string
	Name          string
	DefaultPrefix string
}

// ---------- การตัดยอดใบแจ้งหนี้ (finance -> sales / purchasing) ----------
//
// finance เป็นเจ้าของเอกสารรับ / จ่ายเงิน ส่วนใบแจ้งหนี้และยอดค้างเป็นของ sales / purchasing:
// finance ขอตัดยอดผ่าน public API ของ module นั้นใน transaction เดียวกับใบรับ / จ่าย
// module ปลายทางเก็บประวัติการตัดยอด (วันที่ + เอกสารการเงิน) ไว้เอง — รายงานอายุหนี้จึงไม่ต้อง JOIN ข้าม module

// Settlement คือยอดที่ตัดจากใบแจ้งหนี้หนึ่งใบ (รวม VAT, ก่อนหักภาษี ณ ที่จ่าย)
// Settlement: Credit = InvoiceID คือ id เครดิตของคู่ค้า (ใบลดหนี้เกินยอด / รับ-จ่ายเกิน) ที่ใช้หักกลบ / คืนเงิน
type Settlement struct {
	InvoiceID uuid.UUID
	Credit    bool
	Amount    decimal.Decimal
}

// SettlementDoc คือเอกสารของ finance ที่ตัดยอด (ใช้ยกเลิกทั้งชุดด้วย DocumentID)
// Excess = รับ / จ่ายเกินยอดที่ตัด (module ปลายทางเก็บเป็นเครดิตของคู่ค้า; ยกเลิกเอกสาร = ยกเลิกเครดิต)
type SettlementDoc struct {
	DocumentID uuid.UUID
	DocumentNo string
	Date       time.Time
	Excess     decimal.Decimal
}

// Counterparty คือข้อมูลคู่ค้า ณ วันเอกสาร (finance เก็บติดเอกสารไว้ใช้ทำรายงานภาษี)
type Counterparty struct {
	ID       uuid.UUID
	Code     string
	Name     string
	TaxID    string
	BranchNo string
	Address  string
	TaxType  string // individual / juristic (ผู้ขาย — กำหนดแบบ ภ.ง.ด.3 / 53); ลูกค้า = ""
}

// SettledInvoice คือข้อมูลใบแจ้งหนี้ที่ตัดยอดแล้ว — Net / Gross ใช้คำนวณฐานภาษีหัก ณ ที่จ่ายตามสัดส่วน
type SettledInvoice struct {
	InvoiceID  uuid.UUID
	DocumentNo string
	PartnerRef string // เลขที่ใบแจ้งหนี้ของผู้ขาย (จัดซื้อ)
	Kind       string // ขาย: invoice | service_invoice | deposit; credit = เครดิตของคู่ค้า
	Net        decimal.Decimal
	Gross      decimal.Decimal
	VatBase    decimal.Decimal // ขายบริการ: ฐานของภาษีขายที่ถึงกำหนดจากการรับเงินครั้งนี้ (ม.78/1)
	Vat        decimal.Decimal // ขายบริการ: ภาษีขายที่ถึงกำหนด (0 = ไม่มี)
}

// SettlementResult คือผลการตัดยอด: คู่ค้า + บัญชีคุม (ลูกหนี้ / เจ้าหนี้) ที่ต้องลงบัญชี + ใบแจ้งหนี้ตามลำดับที่ส่งมา
type SettlementResult struct {
	Party            Counterparty
	ControlAccountID uuid.UUID
	Invoices         []SettledInvoice
	// ExtraJournal: บรรทัดที่ผู้เรียกต้องลงเพิ่มในรายการเดียวกัน (ขาย: Dr ภาษีขายยังไม่ถึงกำหนด / Cr ภาษีขาย)
	ExtraJournal []JournalLine
}

// OpenInvoice คือใบแจ้งหนี้ที่ยังค้างชำระ (ให้หน้ารับ / จ่ายเงินเลือก)
type OpenInvoice struct {
	ID          uuid.UUID
	DocumentNo  string
	PartnerRef  string
	Date        time.Time
	DueDate     time.Time
	Net         decimal.Decimal // ยอดก่อน VAT (ใช้คำนวณฐานภาษีหัก ณ ที่จ่าย)
	Gross       decimal.Decimal
	Outstanding decimal.Decimal
	Kind        string          // ขาย: invoice | service_invoice | deposit; credit = เครดิตของคู่ค้า (Outstanding = ที่เหลือ)
	VatUndue    decimal.Decimal // ขายบริการ: ภาษีขายที่ยังไม่ถึงกำหนด
	TaxInvoice  bool            // ขายบริการที่ออกใบกำกับภาษีแล้ว
	WhtRate     decimal.Decimal // ค่าแรงผู้รับเหมา: อัตราภาษีหัก ณ ที่จ่ายที่แนะนำ (%) — 0 = ไม่มีคำแนะนำ
}

// PartyMerge คือคู่ค้ารหัสซ้ำ (เลขผู้เสียภาษีเดียวกัน) ที่ถูกรวมตอน migrate — From ถูกลบ, เอกสารย้ายไป To
// module ที่เก็บ id คู่ค้าไว้ในเอกสารของตัวเอง (เช่น finance) ใช้รายการนี้ปรับ id ตาม
type PartyMerge struct {
	From uuid.UUID
	To   uuid.UUID
}

// ---------- ภาษีมูลค่าเพิ่ม (สรุป ภ.พ.30) ----------

// VatTotals คือยอดรวมของเอกสารภาษีในช่วงวันที่ — ใบกำกับภาษีหักด้วยใบลดหนี้แล้ว
// sales.Module.OutputVat (ภาษีขาย) / purchasing.Module.InputVat (ภาษีซื้อ) คืนค่านี้ให้ finance ทำสรุป ภ.พ.30
type VatTotals struct {
	Base      decimal.Decimal // มูลค่าสินค้า / บริการ (ก่อน VAT)
	Tax       decimal.Decimal // ภาษีมูลค่าเพิ่ม
	Documents int             // จำนวนเอกสาร (ใบกำกับ + ใบลดหนี้)
}

// VatRow คือ 1 แถวของรายงานภาษีขาย / ภาษีซื้อตามแบบกรมสรรพากร (ภาษีที่เกิดแล้วในช่วงวันที่ — ใบลดหนี้เป็นยอดติดลบ)
// sales.Module.OutputVatRows / purchasing.Module.InputVatRows / pettycash.Module.InputVatRows คืนค่านี้ให้ finance พิมพ์รายงานประกอบ ภ.พ.30
type VatRow struct {
	Date       time.Time       // วันที่ใบกำกับภาษี
	DocumentNo string          // เลขที่ใบกำกับภาษี (ภาษีซื้อ = เลขที่ของผู้ขาย)
	PartyName  string          // ผู้ซื้อ / ผู้ขาย / ผู้รับเงิน
	TaxID      string          // เลขประจำตัวผู้เสียภาษี
	BranchNo   string          // สาขา (00000 = สำนักงานใหญ่)
	Base       decimal.Decimal // มูลค่าก่อน VAT
	Tax        decimal.Decimal // ภาษีมูลค่าเพิ่ม
}

// ---------- เงินสดย่อย (finance -> pettycash) ----------

// PettyCashRequest คือคำขอเงินสดย่อยที่รอการเงินจ่าย (Kind: establish = ตั้งวงเงิน, increase = เพิ่มวงเงิน, replenish = เบิกชดเชย)
type PettyCashRequest struct {
	ID         uuid.UUID
	DocumentNo string
	FundCode   string
	FundName   string
	Kind       string
	Date       time.Time
	Amount     decimal.Decimal
}

// PettyCashDebit คือบรรทัดเดบิตที่การเงินลงบัญชีเมื่อจ่ายคำขอ (เครดิต = ช่องทางจ่ายเงินของการเงิน)
type PettyCashDebit struct {
	AccountID   uuid.UUID
	Description string
	Amount      decimal.Decimal
}

// PettyCashPayment คือผลของการจ่ายคำขอ: ยอดรวมของ Debits = Amount
type PettyCashPayment struct {
	DocumentNo string
	FundCode   string
	FundName   string
	Amount     decimal.Decimal
	Debits     []PettyCashDebit
}

// ---------- ประเภทธุรกิจ / ตั้งค่าบริษัทใหม่ ----------

// BusinessType คือประเภทธุรกิจของบริษัท (organization เป็นเจ้าของ) — กำหนดผังบัญชีมาตรฐานและค่าตั้งเริ่มต้น
type BusinessType string

const (
	BusinessService       BusinessType = "service"       // ธุรกิจบริการทั่วไป
	BusinessTrading       BusinessType = "trading"       // ธุรกิจซื้อขายสินค้า
	BusinessManufacturing BusinessType = "manufacturing" // ธุรกิจผลิตสินค้า
	BusinessConstruction  BusinessType = "construction"  // ธุรกิจก่อสร้าง
)

// NewCompany คือบริษัทที่เพิ่งสร้าง — ส่งให้ hook ของ module อื่น (organization.Module.OnCompanyCreated)
type NewCompany struct {
	ID           uuid.UUID
	BusinessType BusinessType
}

// CompanyCreatedHook ตั้งค่าเริ่มต้นของ module ให้บริษัทใหม่ — ทำงานใน transaction เดียวกับการสร้างบริษัท (ctx)
// คืน error = rollback การสร้างบริษัททั้งหมด
type CompanyCreatedHook func(ctx context.Context, c NewCompany) error

// AuditTable: ตารางที่ module ให้บันทึก audit log — module audit ติดตั้ง trigger ของฐานข้อมูลให้ทุกตาราง
// (ทุก INSERT / UPDATE / DELETE บันทึกในทรานแซกชันเดียวกับการเขียน รวมถึง SQL ที่เขียนเอง)
//   - แถวหลัก (AuditRoot): เอกสาร / ทะเบียน — entity = แถวนั้น
//   - ค่าตั้งต่อบริษัท (AuditCompany): entity = บริษัท (IDColumn = company_id)
//   - ตารางลูก (AuditChild): บรรทัดของเอกสาร — บันทึกเป็นการเปลี่ยนแปลงของเอกสารแม่ (entity = แม่, KeyColumn = คีย์ของแถว)
type AuditTable struct {
	Module        string
	Table         string
	IDColumn      string // ว่าง = id
	CompanyColumn string // ว่าง = company_id (ตารางลูกใช้ company_id ของแม่)
	LabelColumn   string // คอลัมน์ที่แสดงแทนรายการ เช่น document_no / code (ว่าง = ไม่มี)
	ParentTable   string
	ParentColumn  string // FK ของแถวลูกไปแม่ (id ของแม่)
	ParentLabel   string // คอลัมน์ป้ายของแม่
	KeyColumn     string // คีย์ของแถว เช่น line_no (ว่าง = ไม่มี)
}

func AuditRoot(module, table, label string) AuditTable {
	return AuditTable{Module: module, Table: table, LabelColumn: label}
}

func AuditCompany(module, table, key string) AuditTable {
	return AuditTable{Module: module, Table: table, IDColumn: "company_id", KeyColumn: key}
}

func AuditChild(module, table, parentTable, parentColumn, parentLabel, key string) AuditTable {
	return AuditTable{Module: module, Table: table, ParentTable: parentTable, ParentColumn: parentColumn, ParentLabel: parentLabel, KeyColumn: key}
}

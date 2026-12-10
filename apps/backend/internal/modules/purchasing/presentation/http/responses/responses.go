// Package responses คือรูปแบบ JSON ขาออกของ purchasing
//
//   - วันที่ "YYYY-MM-DD" (ค.ศ.)
//   - จำนวน / มูลค่า / อัตรา VAT เป็น string ทศนิยมตามค่าจริง — frontend จัดรูปแบบตามทศนิยมที่บริษัทกำหนด
package responses

import (
	"apexis/backend/internal/platform/thaiaddress"
	"time"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/purchasing/application/dto"
	"apexis/backend/internal/platform/httpx"
)

func date(t time.Time) string { return t.Format(time.DateOnly) }

func optDate(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := date(*t)
	return &s
}

func str(d decimal.Decimal) string { return d.String() }

func optStr(d *decimal.Decimal) *string {
	if d == nil {
		return nil
	}
	s := d.String()
	return &s
}

type Ref struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

func ref(r dto.Ref) Ref { return Ref{ID: r.ID, Code: r.Code, Name: r.Name} }

type Totals struct {
	Net   string `json:"net"`
	Vat   string `json:"vat"`
	Gross string `json:"gross"`
}

func totals(t dto.Totals) Totals {
	return Totals{Net: str(t.Net), Vat: str(t.Vat), Gross: str(t.Gross)}
}

// ---------- ค่าตั้ง / ผู้ขาย ----------

type Settings struct {
	VatRate                  string  `json:"vat_rate"`
	JournalID                *string `json:"journal_id"`
	GRIRAccountID            *string `json:"grir_account_id"`
	APAccountID              *string `json:"ap_account_id"`
	InputVatAccountID        *string `json:"input_vat_account_id"`
	PriceVarianceAccountID   *string `json:"price_variance_account_id"`
	PurchaseReturnsAccountID *string `json:"purchase_returns_account_id"`
	UndueInputVatAccountID   *string `json:"undue_input_vat_account_id"`
	ServiceExpenseAccountID  *string `json:"service_expense_account_id"`
	DepositAccountID         *string `json:"deposit_account_id"`
}

func FromSettings(s dto.Settings) Settings {
	return Settings{
		VatRate: str(s.VatRate), JournalID: s.JournalID, GRIRAccountID: s.GRIRAccountID, APAccountID: s.APAccountID,
		InputVatAccountID: s.InputVatAccountID, PriceVarianceAccountID: s.PriceVarianceAccountID,
		PurchaseReturnsAccountID: s.PurchaseReturnsAccountID, UndueInputVatAccountID: s.UndueInputVatAccountID,
		ServiceExpenseAccountID: s.ServiceExpenseAccountID, DepositAccountID: s.DepositAccountID,
	}
}

type Supplier struct {
	ID              string           `json:"id"`
	Code            string           `json:"code"`
	Name            string           `json:"name"`
	TaxID           string           `json:"tax_id"`
	BranchNo        string           `json:"branch_no"`
	Address         string           `json:"address"`
	AddressDetail   thaiaddress.JSON `json:"address_detail"`
	PaymentTermDays int              `json:"payment_term_days"`
	VatRegistered   bool             `json:"vat_registered"`
	TaxType         string           `json:"tax_type"`
	Status          string           `json:"status"`
	Branches        []Branch         `json:"branches,omitempty"` // เฉพาะ GET รายตัว
}

func FromSupplier(s dto.Supplier) Supplier {
	return Supplier{
		ID: s.ID, Code: s.Code, Name: s.Name, TaxID: s.TaxID, BranchNo: s.BranchNo, Address: s.Address, AddressDetail: thaiaddress.ToJSON(s.AddressDetail),
		PaymentTermDays: s.PaymentTermDays, VatRegistered: s.VatRegistered, TaxType: s.TaxType, Status: s.Status,
		Branches: branchList(s.Branches),
	}
}

type Branch struct {
	BranchNo      string           `json:"branch_no"`
	Name          string           `json:"name"`
	Address       string           `json:"address"`
	AddressDetail thaiaddress.JSON `json:"address_detail"`
}

func branchList(in []dto.SupplierBranch) []Branch {
	if in == nil {
		return nil
	}
	out := make([]Branch, len(in))
	for i, b := range in {
		out[i] = Branch{BranchNo: b.BranchNo, Name: b.Name, Address: b.Address, AddressDetail: thaiaddress.ToJSON(b.AddressDetail)}
	}
	return out
}

// ---------- ใบสั่งซื้อ ----------

type OrderSummary struct {
	Kind             string  `json:"kind"` // goods = ใบสั่งซื้อ, service = ใบสั่งจ้าง
	ID               string  `json:"id"`
	OrderNo          *string `json:"order_no"` // null จนกว่าจะอนุมัติ
	Date             string  `json:"date"`
	DeliveryDate     *string `json:"delivery_date"`
	Supplier         Ref     `json:"supplier"`
	SupplierBranchNo string  `json:"supplier_branch_no"`
	Reference        string  `json:"reference"`
	VatRate          string  `json:"vat_rate"`
	PriceIncludesVat bool    `json:"price_includes_vat"`
	Totals           Totals  `json:"totals"`
	Status           string  `json:"status"`
}

func FromOrderSummary(o dto.OrderSummary) OrderSummary {
	out := OrderSummary{
		Kind: o.Kind, ID: o.ID, Date: date(o.Date), DeliveryDate: optDate(o.DeliveryDate), Supplier: ref(o.Supplier), SupplierBranchNo: o.SupplierBranchNo, Reference: o.Reference,
		VatRate: str(o.VatRate), PriceIncludesVat: o.PriceIncludesVat, Totals: totals(o.Totals), Status: o.Status,
	}
	if o.OrderNo != "" {
		no := o.OrderNo
		out.OrderNo = &no
	}
	return out
}

type OrderLine struct {
	LineNo      int    `json:"line_no"`
	Item        Ref    `json:"item"`
	Description string `json:"description"`
	Quantity    string `json:"quantity"`
	UnitPrice   string `json:"unit_price"`
	Amounts     Totals `json:"amounts"`
	Received    string `json:"received_quantity"`
	Invoiced    string `json:"invoiced_quantity"`
}

type Order struct {
	OrderSummary
	Description     string      `json:"description"`
	VatRegistered   bool        `json:"vat_registered"`
	PaymentTermDays int         `json:"payment_term_days"`
	CreatedBy       string      `json:"created_by"`
	ApprovedBy      *string     `json:"approved_by"`
	ApprovedAt      *time.Time  `json:"approved_at"`
	ClosedAt        *time.Time  `json:"closed_at"`
	CancelledAt     *time.Time  `json:"cancelled_at"`
	Lines           []OrderLine `json:"lines"`
}

func FromOrder(o dto.Order) Order {
	out := Order{
		OrderSummary: FromOrderSummary(o.OrderSummary), Description: o.Description, VatRegistered: o.VatRegistered,
		PaymentTermDays: o.PaymentTermDays, CreatedBy: o.CreatedBy, ApprovedBy: o.ApprovedBy, ApprovedAt: o.ApprovedAt,
		ClosedAt: o.ClosedAt, CancelledAt: o.CancelledAt, Lines: make([]OrderLine, len(o.Lines)),
	}
	for i, l := range o.Lines {
		out.Lines[i] = OrderLine{
			LineNo: l.LineNo, Item: ref(l.Item), Description: l.Description, Quantity: str(l.Quantity), UnitPrice: str(l.UnitPrice),
			Amounts: totals(l.Amounts), Received: str(l.Received), Invoiced: str(l.Invoiced),
		}
	}
	return out
}

// ---------- ใบรับสินค้า / ใบแจ้งหนี้ ----------

type DocumentSummary struct {
	Kind        string     `json:"kind"` // goods | service (ใบลดหนี้: สายของใบแจ้งหนี้เดิม)
	ID          string     `json:"id"`
	DocumentNo  string     `json:"document_no"`
	Date        string     `json:"date"`
	Order       OrderRef   `json:"order"`
	Supplier    Ref        `json:"supplier"`
	Status      string     `json:"status"`
	EntryID     *string    `json:"entry_id"` // รายการบัญชีใน ledger (null = มูลค่าเป็นศูนย์)
	EntryNo     string     `json:"entry_no"`
	CancelledAt *time.Time `json:"cancelled_at"`
}

type OrderRef struct {
	ID      string `json:"id"`
	OrderNo string `json:"order_no"`
}

func docSummary(d dto.DocumentSummary) DocumentSummary {
	return DocumentSummary{
		Kind: d.Kind, ID: d.ID, DocumentNo: d.DocumentNo, Date: date(d.Date), Order: OrderRef{ID: d.Order.ID, OrderNo: d.Order.Code},
		Supplier: ref(d.Supplier), Status: d.Status, EntryID: d.EntryID, EntryNo: d.EntryNo, CancelledAt: d.CancelledAt,
	}
}

type ReceiptSummary struct {
	DocumentSummary
	WarehouseID     *string `json:"warehouse_id"`
	StockDocumentNo string  `json:"stock_document_no"` // ใบรับเข้าของ inventory (ว่าง = ไม่มีสินค้า stock)
	System          string  `json:"accounting_system"`
	TotalValue      string  `json:"total_value"`
}

func FromReceiptSummary(r dto.ReceiptSummary) ReceiptSummary {
	return ReceiptSummary{
		DocumentSummary: docSummary(r.DocumentSummary), WarehouseID: r.WarehouseID, StockDocumentNo: r.StockDocumentNo,
		System: r.System, TotalValue: str(r.TotalValue),
	}
}

type ReceiptLine struct {
	OrderLineNo int    `json:"order_line_no"`
	Item        Ref    `json:"item"`
	Quantity    string `json:"quantity"`
	UnitCost    string `json:"unit_cost"`
	Value       string `json:"value"`
	AccountID   string `json:"account_id"`
}

type Receipt struct {
	ReceiptSummary
	Reference   string        `json:"reference"`
	Description string        `json:"description"`
	CreatedBy   string        `json:"created_by"`
	Lines       []ReceiptLine `json:"lines"`
}

func FromReceipt(r dto.Receipt) Receipt {
	out := Receipt{
		ReceiptSummary: FromReceiptSummary(r.ReceiptSummary), Reference: r.Reference, Description: r.Description,
		CreatedBy: r.CreatedBy, Lines: make([]ReceiptLine, len(r.Lines)),
	}
	for i, l := range r.Lines {
		out.Lines[i] = ReceiptLine{
			OrderLineNo: l.OrderLineNo, Item: ref(l.Item), Quantity: str(l.Quantity), UnitCost: str(l.UnitCost),
			Value: str(l.Value), AccountID: l.AccountID,
		}
	}
	return out
}

type InvoiceSummary struct {
	DocumentSummary
	SupplierInvoiceNo string `json:"supplier_invoice_no"`
	InvoiceDate       string `json:"invoice_date"`
	DueDate           string `json:"due_date"`
	Totals            Totals `json:"totals"`
	Paid              string `json:"paid_amount"`     // จ่ายด้วยใบจ่ายเงิน
	Credited          string `json:"credited_amount"` // ลดหนี้ (รวม VAT)
	Outstanding       string `json:"outstanding"`
	// ภาษีซื้อ: vat_status none | claimed (ใช้สิทธิได้ทั้งใบ) | undue (รอใบกำกับ) | partial
	TaxInvoiceReceived bool    `json:"tax_invoice_received"`
	VatStatus          string  `json:"vat_status"`
	VatClaimed         string  `json:"vat_claimed"`
	VatUndue           string  `json:"vat_undue"`
	TaxInvoiceNo       string  `json:"tax_invoice_no"`   // ซื้อบริการ: ใบกำกับที่มาพร้อมใบแจ้งหนี้
	TaxInvoiceDate     *string `json:"tax_invoice_date"` // ซื้อบริการ: วันที่ในใบกำกับที่มาพร้อมใบแจ้งหนี้
	// มัดจำที่หักในใบนี้ (ฐาน / ภาษี); deposit_applied / deposit_remaining: เฉพาะใบมัดจำ (ฐานที่ถูกหักแล้ว / ยังหักได้)
	DepositBase      string  `json:"deposit_base"`
	DepositVat       string  `json:"deposit_vat"`
	DepositApplied   *string `json:"deposit_applied"`
	DepositRemaining *string `json:"deposit_remaining"`
}

// PurchaseDocument คือแถวของ GET /purchase-documents
//
//	type: order | receipt | invoice | work_order | service_acceptance | service_invoice
//	total: ยอดรวม (null = ใบรับสินค้า / ใบตรวจรับงาน), outstanding: ค้างจ่าย (เฉพาะใบแจ้งหนี้), vat_status: เฉพาะใบแจ้งหนี้
type PurchaseDocument struct {
	Type        string  `json:"type"`
	ID          string  `json:"id"`
	DocumentNo  string  `json:"document_no"`
	Date        string  `json:"date"`
	Supplier    Ref     `json:"supplier"`
	Status      string  `json:"status"`
	Reference   string  `json:"reference"`
	Total       *string `json:"total"`
	Outstanding *string `json:"outstanding"`
	VatStatus   *string `json:"vat_status"`
}

func FromPurchaseDocument(d dto.PurchaseDocument) PurchaseDocument {
	out := PurchaseDocument{
		Type: string(d.Type), ID: d.ID, DocumentNo: d.DocumentNo, Date: date(d.Date), Supplier: ref(d.Supplier),
		Status: d.Status, Reference: d.Reference,
	}
	if d.Total != nil {
		s := str(*d.Total)
		out.Total = &s
	}
	if d.Outstanding != nil {
		s := str(*d.Outstanding)
		out.Outstanding = &s
	}
	if d.VatStatus != "" {
		s := d.VatStatus
		out.VatStatus = &s
	}
	return out
}

func FromInvoiceSummary(i dto.InvoiceSummary) InvoiceSummary {
	claimed := i.VatRecognized
	if i.TaxInvoiceReceived {
		claimed = i.Totals.Vat.Sub(i.DepositVat)
	}
	return InvoiceSummary{
		DocumentSummary: docSummary(i.DocumentSummary), SupplierInvoiceNo: i.SupplierInvoiceNo,
		InvoiceDate: date(i.InvoiceDate), DueDate: date(i.DueDate), Totals: totals(i.Totals),
		Paid: str(i.Paid), Credited: str(i.Credited), Outstanding: str(i.Outstanding),
		TaxInvoiceReceived: i.TaxInvoiceReceived, VatStatus: i.VatStatus, VatClaimed: str(claimed), VatUndue: str(i.VatUndue),
		TaxInvoiceNo: i.TaxInvoiceNo, TaxInvoiceDate: optDate(i.TaxInvoiceDate),
		DepositBase: str(i.DepositBase), DepositVat: str(i.DepositVat),
		DepositApplied: optStr(i.DepositApplied), DepositRemaining: optStr(i.DepositRemaining),
	}
}

// DepositUse คือมัดจำที่หักในใบ / เอกสารที่หักมัดจำนี้ (document.code = เลขที่)
type DepositUse struct {
	Document Ref    `json:"document"`
	Amount   string `json:"amount"`
	Vat      string `json:"vat"`
}

// DocumentRef: เอกสารที่สร้างแล้ว (POST /purchase-openings/import)
type DocumentRef struct {
	ID         string `json:"id"`
	DocumentNo string `json:"document_no"`
}

func FromDocumentRefs(refs []dto.DocumentRef) []DocumentRef {
	out := make([]DocumentRef, len(refs))
	for i, r := range refs {
		out[i] = DocumentRef{ID: r.ID.String(), DocumentNo: r.DocumentNo}
	}
	return out
}

// OpenDeposit คือมัดจำที่จ่ายครบแล้วและยังหักได้ (GET /supplier-deposits/open)
type OpenDeposit struct {
	ID         string `json:"id"`
	DocumentNo string `json:"document_no"`
	Order      Ref    `json:"order"`
	Date       string `json:"date"`
	VatRate    string `json:"vat_rate"`
	Base       string `json:"base"`
	Vat        string `json:"vat"`
	Remaining  string `json:"remaining_amount"`
}

func FromOpenDeposit(d dto.OpenDeposit) OpenDeposit {
	return OpenDeposit{ID: d.ID, DocumentNo: d.DocumentNo, Order: ref(d.Order), Date: date(d.Date), VatRate: str(d.VatRate),
		Base: str(d.Base), Vat: str(d.Vat), Remaining: str(d.Remaining)}
}

// TaxInvoice คือใบกำกับภาษีที่ได้รับจากผู้ขายภายหลัง (ซื้อบริการ)
type TaxInvoice struct {
	ID             string     `json:"id"`
	TaxInvoiceNo   string     `json:"tax_invoice_no"`
	TaxInvoiceDate string     `json:"tax_invoice_date"`
	Date           string     `json:"date"` // วันที่ลงบัญชี (เดือนภาษีที่ใช้สิทธิ)
	Base           string     `json:"base"`
	Vat            string     `json:"vat"`
	EntryID        *string    `json:"entry_id"`
	EntryNo        string     `json:"entry_no"`
	Status         string     `json:"status"`
	CancelledAt    *time.Time `json:"cancelled_at"`
}

type InvoiceLine struct {
	LineNo            int     `json:"line_no"` // อ้างจากใบลดหนี้ (invoice_line_no)
	OrderLineNo       int     `json:"order_line_no"`
	Item              Ref     `json:"item"`
	Quantity          string  `json:"quantity"`
	UnitPrice         string  `json:"unit_price"`
	Amounts           Totals  `json:"amounts"`
	Cleared           string  `json:"grir_cleared"`
	Variance          string  `json:"price_variance"`
	VarianceAccountID *string `json:"price_variance_account_id"`
	Returned          string  `json:"returned_quantity"` // ส่งคืนแล้ว (ใบลดหนี้ที่ยังไม่ยกเลิก)
	CreditedNet       string  `json:"credited_amount"`   // ลดหนี้แล้ว (ก่อน VAT)
}

// BillFrom คือผู้ขายตามใบกำกับภาษี ณ วันบันทึก (ชื่อ / เลขผู้เสียภาษี / สาขา / ที่อยู่)
type BillFrom struct {
	Name     string `json:"name"`
	TaxID    string `json:"tax_id"`
	BranchNo string `json:"branch_no"`
	Address  string `json:"address"`
}

type Invoice struct {
	InvoiceSummary
	BillFrom         BillFrom      `json:"bill_from"`
	Description      string        `json:"description"`
	VatRate          string        `json:"vat_rate"`
	PriceIncludesVat bool          `json:"price_includes_vat"`
	CreatedBy        string        `json:"created_by"`
	Lines            []InvoiceLine `json:"lines"`
	TaxInvoices      []TaxInvoice  `json:"tax_invoices"`  // ใบกำกับที่ได้รับภายหลัง (รวมที่ยกเลิก)
	Deposits         []DepositUse  `json:"deposits"`      // มัดจำที่หัก / มัดจำ: เอกสารที่หักมัดจำนี้
	VatSuggested     string        `json:"vat_suggested"` // ภาษีตั้งต้นของใบกำกับถัดไป (ตามสัดส่วนที่จ่ายแล้ว / ที่เหลือทั้งหมด; 0 = ไม่มีที่รอ)
}

func FromInvoice(i dto.Invoice) Invoice {
	out := Invoice{
		InvoiceSummary: FromInvoiceSummary(i.InvoiceSummary), Description: i.Description, VatRate: str(i.VatRate),
		PriceIncludesVat: i.PriceIncludesVat, CreatedBy: i.CreatedBy, Lines: make([]InvoiceLine, len(i.Lines)),
		BillFrom:    BillFrom{Name: i.BillFrom.Name, TaxID: i.BillFrom.TaxID, BranchNo: i.BillFrom.BranchNo, Address: i.BillFrom.Address},
		TaxInvoices: make([]TaxInvoice, len(i.TaxInvoices)), VatSuggested: str(i.DefaultVat), Deposits: make([]DepositUse, len(i.Deposits)),
	}
	for n, d := range i.Deposits {
		out.Deposits[n] = DepositUse{Document: ref(d.Document), Amount: str(d.Amount), Vat: str(d.Vat)}
	}
	for n, t := range i.TaxInvoices {
		var entryID *string
		if t.EntryID != nil {
			s := t.EntryID.String()
			entryID = &s
		}
		out.TaxInvoices[n] = TaxInvoice{
			ID: t.ID.String(), TaxInvoiceNo: t.TaxInvoiceNo, TaxInvoiceDate: date(t.TaxInvoiceDate), Date: date(t.Date),
			Base: str(t.Base), Vat: str(t.Vat), EntryID: entryID, EntryNo: t.EntryNo, Status: string(t.Status), CancelledAt: t.CancelledAt,
		}
	}
	for n, l := range i.Lines {
		line := InvoiceLine{
			LineNo: l.LineNo, OrderLineNo: l.OrderLineNo, Item: ref(l.Item), Quantity: str(l.Quantity), UnitPrice: str(l.UnitPrice),
			Amounts: totals(l.Amounts), Cleared: str(l.Cleared), Variance: str(l.Variance),
			Returned: str(l.Returned), CreditedNet: str(l.CreditedNet),
		}
		if l.VarianceAccountID != "" {
			acc := l.VarianceAccountID
			line.VarianceAccountID = &acc
		}
		out.Lines[n] = line
	}
	return out
}

// ---------- ใบลดหนี้ผู้ขาย ----------

type InvoiceRef struct {
	ID                string `json:"id"`
	DocumentNo        string `json:"document_no"`
	SupplierInvoiceNo string `json:"supplier_invoice_no"`
}

type CreditNoteSummary struct {
	DocumentSummary
	Invoice              InvoiceRef `json:"invoice"`
	Kind                 string     `json:"kind"`         // return | allowance (บังสายเอกสารของ DocumentSummary)
	InvoiceKind          string     `json:"invoice_kind"` // สายของใบแจ้งหนี้เดิม: goods | service
	VatKind              string     `json:"vat_kind"`     // output = ลดภาษีซื้อ, undue = ลดภาษีซื้อยังไม่ถึงกำหนด
	SupplierCreditNoteNo string     `json:"supplier_credit_note_no"`
	CreditNoteDate       string     `json:"credit_note_date"`
	Reason               string     `json:"reason"`
	Totals               Totals     `json:"totals"`
}

func FromCreditNoteSummary(c dto.CreditNoteSummary) CreditNoteSummary {
	return CreditNoteSummary{
		DocumentSummary: docSummary(c.DocumentSummary),
		Invoice:         InvoiceRef{ID: c.Invoice.ID, DocumentNo: c.Invoice.Code, SupplierInvoiceNo: c.Invoice.Name},
		Kind:            c.Kind, InvoiceKind: c.DocumentSummary.Kind, VatKind: c.VatKind, SupplierCreditNoteNo: c.SupplierCreditNoteNo, CreditNoteDate: date(c.CreditNoteDate),
		Reason: c.Reason, Totals: totals(c.Totals),
	}
}

type CreditNoteLine struct {
	LineNo             int     `json:"line_no"`
	InvoiceLineNo      int     `json:"invoice_line_no"`
	Item               Ref     `json:"item"`
	Quantity           string  `json:"quantity"`   // ลดราคา = 0
	UnitPrice          string  `json:"unit_price"` // ลดราคา = ยอดที่ลด
	Amounts            Totals  `json:"amounts"`
	AccountID          string  `json:"account_id"`
	Stock              bool    `json:"stock"`
	Cost               string  `json:"cost"`
	InventoryAccountID *string `json:"inventory_account_id"`
	Variance           string  `json:"price_variance"`
}

type CreditNote struct {
	CreditNoteSummary
	BillFrom         BillFrom         `json:"bill_from"`
	Description      string           `json:"description"`
	VatRate          string           `json:"vat_rate"`
	PriceIncludesVat bool             `json:"price_includes_vat"`
	WarehouseID      *string          `json:"warehouse_id"`
	System           string           `json:"accounting_system"`
	StockDocumentNo  string           `json:"stock_document_no"`
	CreatedBy        string           `json:"created_by"`
	Lines            []CreditNoteLine `json:"lines"`
}

func FromCreditNote(c dto.CreditNote) CreditNote {
	out := CreditNote{
		CreditNoteSummary: FromCreditNoteSummary(c.CreditNoteSummary), Description: c.Description, VatRate: str(c.VatRate),
		PriceIncludesVat: c.PriceIncludesVat, WarehouseID: c.WarehouseID, System: c.System, StockDocumentNo: c.StockDocumentNo,
		CreatedBy: c.CreatedBy, Lines: make([]CreditNoteLine, len(c.Lines)),
		BillFrom: BillFrom{Name: c.BillFrom.Name, TaxID: c.BillFrom.TaxID, BranchNo: c.BillFrom.BranchNo, Address: c.BillFrom.Address},
	}
	for i, l := range c.Lines {
		out.Lines[i] = CreditNoteLine{
			LineNo: l.LineNo, InvoiceLineNo: l.InvoiceLineNo, Item: ref(l.Item), Quantity: str(l.Quantity), UnitPrice: str(l.UnitPrice),
			Amounts: totals(l.Amounts), AccountID: l.AccountID, Stock: l.Stock, Cost: str(l.Cost),
			InventoryAccountID: l.InventoryAccountID, Variance: str(l.Variance),
		}
	}
	return out
}

// ---------- รายงาน ----------

type OutstandingRow struct {
	Order        OrderRef `json:"order"`
	Date         string   `json:"date"`
	DeliveryDate *string  `json:"delivery_date"`
	Supplier     Ref      `json:"supplier"`
	LineNo       int      `json:"line_no"`
	Item         Ref      `json:"item"`
	Quantity     string   `json:"quantity"`
	Received     string   `json:"received_quantity"`
	Invoiced     string   `json:"invoiced_quantity"`
	ToReceive    string   `json:"to_receive"`
	ToInvoice    string   `json:"to_invoice"`
}

type Outstanding struct {
	Book string           `json:"book"`
	Rows []OutstandingRow `json:"rows"`
}

type OutstandingBody struct {
	Data Outstanding `json:"data"`
	Meta httpx.Meta  `json:"meta"`
}

func FromOutstanding(book string, r httpx.List[OutstandingRow]) OutstandingBody {
	return OutstandingBody{Data: Outstanding{Book: book, Rows: r.Data}, Meta: r.Meta}
}

func FromOutstandingRow(r dto.OutstandingRow) OutstandingRow {
	return OutstandingRow{
		Order: OrderRef{ID: r.Order.ID, OrderNo: r.Order.Code}, Date: date(r.Date), DeliveryDate: optDate(r.DeliveryDate),
		Supplier: ref(r.Supplier), LineNo: r.LineNo, Item: ref(r.Item), Quantity: str(r.Quantity), Received: str(r.Received),
		Invoiced: str(r.Invoiced), ToReceive: str(r.ToReceive), ToInvoice: str(r.ToInvoice),
	}
}

type AgingAmounts struct {
	NotDue     string `json:"not_due"`
	Days1To30  string `json:"days_1_30"`
	Days31To60 string `json:"days_31_60"`
	Days61To90 string `json:"days_61_90"`
	Over90     string `json:"over_90"`
	Total      string `json:"total"`
}

func agingAmounts(r dto.AgingRow) AgingAmounts {
	return AgingAmounts{
		NotDue: str(r.NotDue), Days1To30: str(r.Days1To30), Days31To60: str(r.Days31To60), Days61To90: str(r.Days61To90),
		Over90: str(r.Over90), Total: str(r.Total),
	}
}

type AgingRow struct {
	Supplier Ref `json:"supplier"`
	AgingAmounts
}

type Aging struct {
	Book   string       `json:"book"`
	AsOf   string       `json:"as_of"`
	Rows   []AgingRow   `json:"rows"`
	Totals AgingAmounts `json:"totals"` // รวมทุกผู้ขายที่ตรงเงื่อนไข (ไม่ใช่แค่หน้านี้)
}

type AgingBody struct {
	Data Aging      `json:"data"`
	Meta httpx.Meta `json:"meta"`
}

func FromAging(book string, a dto.Aging) AgingBody {
	rows := make([]AgingRow, len(a.Rows.Items))
	for i, r := range a.Rows.Items {
		rows[i] = AgingRow{Supplier: ref(r.Supplier), AgingAmounts: agingAmounts(r)}
	}
	return AgingBody{
		Data: Aging{Book: book, AsOf: date(a.AsOf), Rows: rows, Totals: agingAmounts(a.Totals)},
		Meta: httpx.Meta{Page: a.Rows.Page.Number, PageSize: a.Rows.Page.Size, Total: a.Rows.Total},
	}
}

// ---------- ภาษีซื้อยังไม่ถึงกำหนด ----------

type UndueInputVatRow struct {
	Invoice     InvoiceRef `json:"invoice"`
	Kind        string     `json:"kind"` // service | deposit | opening
	Date        string     `json:"date"`
	Supplier    Ref        `json:"supplier"`
	Gross       string     `json:"gross"`
	VatTotal    string     `json:"vat_total"`
	VatClaimed  string     `json:"vat_claimed"`  // ได้รับใบกำกับแล้ว
	VatCredited string     `json:"vat_credited"` // ลดด้วยใบลดหนี้ (ส่วนที่ยังไม่ถึงกำหนด)
	VatUndue    string     `json:"vat_undue"`
}

type UndueInputVatTotals struct {
	Gross       string `json:"gross"`
	VatTotal    string `json:"vat_total"`
	VatClaimed  string `json:"vat_claimed"`
	VatCredited string `json:"vat_credited"`
	VatUndue    string `json:"vat_undue"`
}

type UndueInputVat struct {
	Book    string              `json:"book"`
	EndDate string              `json:"end_date"`
	Rows    []UndueInputVatRow  `json:"rows"`
	Totals  UndueInputVatTotals `json:"totals"`
}

type UndueInputVatBody struct {
	Data UndueInputVat `json:"data"`
	Meta httpx.Meta    `json:"meta"`
}

func FromUndueInputVat(book string, u dto.UndueInputVat) UndueInputVatBody {
	rows := make([]UndueInputVatRow, len(u.Rows.Items))
	for i, r := range u.Rows.Items {
		rows[i] = UndueInputVatRow{
			Invoice: InvoiceRef{ID: r.Invoice.ID, DocumentNo: r.Invoice.Code, SupplierInvoiceNo: r.Invoice.Name}, Kind: r.Kind, Date: date(r.Date),
			Supplier: ref(r.Supplier), Gross: str(r.Gross), VatTotal: str(r.VatTotal), VatClaimed: str(r.VatRecognized),
			VatCredited: str(r.VatCredited), VatUndue: str(r.VatUndue),
		}
	}
	t := u.Totals
	return UndueInputVatBody{
		Data: UndueInputVat{Book: book, EndDate: date(u.End), Rows: rows, Totals: UndueInputVatTotals{
			Gross: str(t.Gross), VatTotal: str(t.VatTotal), VatClaimed: str(t.VatRecognized), VatCredited: str(t.VatCredited), VatUndue: str(t.VatUndue),
		}},
		Meta: httpx.Meta{Page: u.Rows.Page.Number, PageSize: u.Rows.Page.Size, Total: u.Rows.Total},
	}
}

// ---------- ภาพรวม (dashboard) ----------

type MonthNet struct {
	Month string `json:"month"`
	Net   string `json:"net"`
}

type Aging5 struct {
	NotDue     string `json:"not_due"`
	Days1To30  string `json:"days_1_30"`
	Days31To60 string `json:"days_31_60"`
	Days61To90 string `json:"days_61_90"`
	Over90     string `json:"over_90"`
}

type Comparison struct {
	Current  string `json:"current"`
	Previous string `json:"previous"`
}

type TopSupplier struct {
	Supplier Ref    `json:"supplier"`
	Net      string `json:"net"`
}

type Dashboard struct {
	StartDate    string     `json:"start_date"`
	EndDate      string     `json:"end_date"`
	Purchases    Comparison `json:"purchases"`
	InvoiceCount int64      `json:"invoice_count"`
	Monthly      []MonthNet `json:"monthly"`
	Orders       struct {
		DraftCount     int64 `json:"draft_count"`
		ToReceiveCount int64 `json:"to_receive_count"`
		ToInvoiceCount int64 `json:"to_invoice_count"`
	} `json:"orders"`
	Payables struct {
		Outstanding string `json:"outstanding"`
		Overdue     string `json:"overdue"`
		Due7Days    string `json:"due_7_days"`
		Aging       Aging5 `json:"aging"`
	} `json:"payables"`
	TopSuppliers []TopSupplier `json:"top_suppliers"`
}

func FromDashboard(d dto.Dashboard) Dashboard {
	out := Dashboard{
		StartDate: date(d.Period.Start), EndDate: date(d.Period.End),
		Purchases:    Comparison{Current: str(d.PurchasesCurrent), Previous: str(d.PurchasesPrevious)},
		InvoiceCount: d.InvoiceCount, Monthly: make([]MonthNet, len(d.Monthly)), TopSuppliers: make([]TopSupplier, len(d.TopSuppliers)),
	}
	for i, m := range d.Monthly {
		out.Monthly[i] = MonthNet{Month: m.Month, Net: str(m.Net)}
	}
	out.Orders.DraftCount, out.Orders.ToReceiveCount, out.Orders.ToInvoiceCount = d.OrderDraftCount, d.OrderToReceiveCount, d.OrderToInvoiceCount
	p := d.Payables
	out.Payables.Outstanding, out.Payables.Overdue, out.Payables.Due7Days = str(p.Outstanding), str(p.Overdue), str(p.Due7Days)
	out.Payables.Aging = Aging5{NotDue: str(p.NotDue), Days1To30: str(p.Days1To30), Days31To60: str(p.Days31To60), Days61To90: str(p.Days61To90), Over90: str(p.Over90)}
	for i, s := range d.TopSuppliers {
		out.TopSuppliers[i] = TopSupplier{Supplier: ref(s.Supplier), Net: str(s.Net)}
	}
	return out
}

// ---------- ภาษีซื้อ ----------

type InputVatRow struct {
	Date           string `json:"date"` // วันที่ลงบัญชี (เดือนที่ใช้สิทธิ์)
	DocumentID     string `json:"document_id"`
	DocumentNo     string `json:"document_no"`
	Kind           string `json:"kind"`             // invoice | credit_note
	TaxInvoiceNo   string `json:"tax_invoice_no"`   // เลขที่ใบกำกับภาษี / ใบลดหนี้ของผู้ขาย
	TaxInvoiceDate string `json:"tax_invoice_date"` // วันที่ในใบกำกับภาษี / ใบลดหนี้ของผู้ขาย
	ReferenceNo    string `json:"reference_no"`     // ใบลดหนี้: เลขที่ใบกำกับภาษีเดิม
	Supplier       Ref    `json:"supplier"`
	TaxID          string `json:"tax_id"`
	BranchNo       string `json:"branch_no"`
	Base           string `json:"base"` // ใบลดหนี้ติดลบ
	Tax            string `json:"tax"`
}

type InputVat struct {
	Book      string        `json:"book"`
	StartDate string        `json:"start_date"`
	EndDate   string        `json:"end_date"`
	Rows      []InputVatRow `json:"rows"`
	TotalBase string        `json:"total_base"` // รวมทุกแถวที่ตรงเงื่อนไข (ไม่ใช่แค่หน้านี้)
	TotalTax  string        `json:"total_tax"`
}

type InputVatBody struct {
	Data InputVat   `json:"data"`
	Meta httpx.Meta `json:"meta"`
}

func FromInputVat(book string, r dto.InputVat) InputVatBody {
	rows := make([]InputVatRow, len(r.Rows.Items))
	for i, x := range r.Rows.Items {
		rows[i] = InputVatRow{
			Date: date(x.Date), DocumentID: x.DocumentID, DocumentNo: x.DocumentNo, Kind: x.Kind, TaxInvoiceNo: x.TaxInvoiceNo,
			TaxInvoiceDate: date(x.TaxInvoiceDate), ReferenceNo: x.ReferenceNo, Supplier: ref(x.Supplier), TaxID: x.TaxID,
			BranchNo: x.BranchNo, Base: str(x.Base), Tax: str(x.Tax),
		}
	}
	return InputVatBody{
		Data: InputVat{Book: book, StartDate: date(r.Start), EndDate: date(r.End), Rows: rows, TotalBase: str(r.TotalBase), TotalTax: str(r.TotalTax)},
		Meta: httpx.Meta{Page: r.Rows.Page.Number, PageSize: r.Rows.Page.Size, Total: r.Rows.Total},
	}
}

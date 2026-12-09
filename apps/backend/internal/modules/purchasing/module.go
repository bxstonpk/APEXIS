// Package purchasing คือจัดซื้อ: ผู้ขาย (จด / ไม่จด VAT), ใบสั่งซื้อ (อนุมัติ), ใบรับสินค้า, ใบแจ้งหนี้ผู้ขาย
// ใบลดหนี้ผู้ขาย (ส่งคืนสินค้า / ลดราคา) และรายงานใบสั่งซื้อค้างรับ / อายุเจ้าหนี้ / ภาษีซื้อ
//
// กฎ VAT: ใบสั่งซื้อเก็บสถานะจด VAT / อัตรา / ราคารวมหรือแยก VAT ของผู้ขาย ณ ตอนสร้าง —
// ใบรับสินค้าและใบแจ้งหนี้ใช้ค่าในใบสั่งซื้อเสมอ; ต้นทุนสินค้าไม่รวม VAT
//
// การลงบัญชี (ระบบบัญชีตามปีบัญชีที่ inventory กำหนด):
//   - รับสินค้า: Dr สินค้าคงเหลือ (perpetual + stock) หรือบัญชีซื้อ (อื่นๆ) / Cr GR/IR
//   - แจ้งหนี้: Dr GR/IR ± ผลต่างราคา + Dr ภาษีซื้อ / Cr เจ้าหนี้
//
// พึ่งพา module อื่นผ่าน interface เท่านั้น (ทั้งหมดอยู่ใน transaction เดียวกัน):
//   - identity: ตรวจ token, user ปัจจุบัน, ตรวจสิทธิ์
//   - organization: สถานะบริษัท + จำนวนทศนิยม, งวดบัญชี
//   - inventory: สินค้า + บัญชี, ระบบบัญชี, ใบรับเข้าคลัง (FIFO)
//   - ledger: ตรวจบัญชี / สมุดรายวัน, ลงรายการ / กลับรายการ
//
// ใบจ่ายชำระเป็นของ finance: ตัดยอดใบแจ้งหนี้ผ่าน SettlePayables / UnsettlePayables ใน transaction เดียวกัน
package purchasing

import (
	"context"
	nethttp "net/http"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"apexis/backend/internal/modules/purchasing/application/dto"
	"apexis/backend/internal/modules/purchasing/application/usecases"
	domain "apexis/backend/internal/modules/purchasing/domain/errors"
	vo "apexis/backend/internal/modules/purchasing/domain/value_objects"
	gp "apexis/backend/internal/modules/purchasing/infrastructure/persistence/gorm"
	gormrepo "apexis/backend/internal/modules/purchasing/infrastructure/persistence/gorm/repositories"
	"apexis/backend/internal/modules/purchasing/infrastructure/services"
	purchasinghttp "apexis/backend/internal/modules/purchasing/presentation/http"
	"apexis/backend/internal/modules/purchasing/presentation/http/handlers"
	"apexis/backend/internal/platform/integration"
	"apexis/backend/internal/platform/reports"
)

// Identity คือสิ่งที่ purchasing ต้องการจาก identity module (*identity.Module implement)
type Identity interface {
	Authenticate(next nethttp.Handler) nethttp.Handler
	CurrentUserID(ctx context.Context) (uuid.UUID, bool)
	Authorize(ctx context.Context, userID, companyID uuid.UUID, permission string) (bool, error)
}

// Organization / Ledger / Inventory คือ public API ของ module นั้น (*organization.Module, *ledger.Module, *inventory.Module)
type (
	Organization = services.OrganizationAccess
	Ledger       = services.LedgerAccess
	Inventory    = services.InventoryAccess
)

type Module struct {
	UseCases *usecases.UseCases
	identity Identity
	handler  *handlers.Handler
}

func New(db *gorm.DB, identity Identity, org Organization, ledger Ledger, inventory Inventory) *Module {
	org.RegisterDocumentTypes(DocumentTypes()...)
	uc := usecases.New(usecases.Deps{
		Tx:          gp.NewTransactionManager(db),
		Auth:        services.NewIdentityAuthorizer(identity),
		Org:         services.NewOrganization(org),
		Ledger:      services.NewLedger(ledger),
		Inventory:   services.NewInventory(inventory),
		Settings:    gormrepo.NewSettingsRepository(db),
		Suppliers:   gormrepo.NewSupplierRepository(db),
		Sequence:    gormrepo.NewSequenceRepository(),
		Orders:      gormrepo.NewOrderRepository(db),
		Receipts:    gormrepo.NewReceiptRepository(db),
		Invoices:    gormrepo.NewInvoiceRepository(db),
		Reports:     gormrepo.NewReportRepository(db),
		Settlements: gormrepo.NewSettlementRepository(db),
		Credits:     gormrepo.NewCreditRepository(db),
		CreditNotes: gormrepo.NewCreditNoteRepository(db),
		TaxInvoices: gormrepo.NewTaxInvoiceRepository(db),
		Documents:   gormrepo.NewPurchaseDocumentRepository(db),
	})
	return &Module{UseCases: uc, identity: identity, handler: handlers.NewHandler(uc, identity.CurrentUserID)}
}

func (m *Module) RegisterRoutes(mux *nethttp.ServeMux) {
	purchasinghttp.RegisterRoutes(mux, m.handler, m.identity.Authenticate)
}

// RegisterReports ลงทะเบียน book ของ purchasing กับ GET /reports?book=
func (m *Module) RegisterReports(reg *reports.Registry) {
	purchasinghttp.RegisterReports(reg, m.handler)
}

// DocumentTypes คือชนิดเอกสารของจัดซื้อที่ตั้งรูปแบบเลขที่ได้ (ลงทะเบียนกับ organization ตอน New)
func DocumentTypes() []integration.DocumentType {
	out := make([]integration.DocumentType, len(vo.DocTypes))
	for i, t := range vo.DocTypes {
		out[i] = integration.DocumentType{Key: string(t), Name: t.Name(), DefaultPrefix: t.Prefix()}
	}
	return out
}

// Migrate สร้างตารางของ purchasing
// Migrate: คืนผู้ขายรหัสซ้ำที่ถูกรวม (finance ต้องปรับ id คู่ค้าในใบจ่ายเงินตาม — ดู main.go)
func Migrate(db *gorm.DB) ([]integration.PartyMerge, error) { return gp.Migrate(db) }

// ---------- public API สำหรับ finance (เรียกภายใน transaction ของ finance) ----------

// SettlePayables ตัดยอดใบแจ้งหนี้ผู้ขายตามเอกสารจ่ายเงิน — คืนผู้ขาย ณ วันนี้ (ประเภทผู้เสียภาษี) + บัญชีเจ้าหนี้ + ใบแจ้งหนี้
// กฎธุรกิจของจัดซื้อ (เช่นเกินยอดค้าง, ไม่ได้ตั้งบัญชีเจ้าหนี้) ถูกห่อเป็น integration.ErrRejected
func (m *Module) SettlePayables(ctx context.Context, companyID, supplierID uuid.UUID, doc integration.SettlementDoc, lines []integration.Settlement) (integration.SettlementResult, error) {
	in := make([]dto.SettlementLine, len(lines))
	for i, l := range lines {
		in[i] = dto.SettlementLine{InvoiceID: vo.InvoiceID(l.InvoiceID), Amount: l.Amount}
		if l.Credit {
			id := vo.CreditID(l.InvoiceID)
			in[i].CreditID = &id
		}
	}
	res, err := m.UseCases.Settlements.Settle(ctx, vo.CompanyID(companyID), vo.SupplierID(supplierID),
		dto.SettlementDoc{ID: doc.DocumentID, No: doc.DocumentNo, Date: doc.Date, Excess: doc.Excess}, in)
	if err != nil {
		return integration.SettlementResult{}, reject(err)
	}
	s := res.Supplier
	out := integration.SettlementResult{
		Party: integration.Counterparty{ID: uuid.UUID(s.ID), Code: s.Code, Name: s.Name, TaxID: s.TaxID, BranchNo: s.BranchNo,
			Address: s.Address, TaxType: string(s.TaxType)},
		ControlAccountID: uuid.UUID(res.APAccountID), Invoices: make([]integration.SettledInvoice, len(res.Invoices)),
	}
	for i, x := range res.Invoices {
		out.Invoices[i] = integration.SettledInvoice{InvoiceID: uuid.UUID(x.ID), DocumentNo: x.DocumentNo, PartnerRef: x.SupplierInvoiceNo, Net: x.Net, Gross: x.Gross}
		if x.Credit {
			out.Invoices[i].Kind = "credit"
		}
	}
	return out, nil
}

// UnsettlePayables คืนยอดค้างให้ใบแจ้งหนี้ของเอกสารจ่ายเงิน (ยกเลิกใบจ่าย)
func (m *Module) UnsettlePayables(ctx context.Context, companyID, documentID uuid.UUID) error {
	return reject(m.UseCases.Settlements.Unsettle(ctx, vo.CompanyID(companyID), documentID))
}

// OpenPayables: ใบแจ้งหนี้ค้างจ่ายของผู้ขาย (ไม่ตรวจสิทธิ์ — finance ตรวจ finance.payment:read แล้ว)
func (m *Module) OpenPayables(ctx context.Context, companyID, supplierID uuid.UUID) ([]integration.OpenInvoice, error) {
	rows, err := m.UseCases.Settlements.Open(ctx, vo.CompanyID(companyID), vo.SupplierID(supplierID))
	if err != nil {
		return nil, err
	}
	out := make([]integration.OpenInvoice, len(rows))
	for i, r := range rows {
		id, _ := uuid.Parse(r.ID)
		out[i] = integration.OpenInvoice{ID: id, DocumentNo: r.DocumentNo, PartnerRef: r.SupplierInvoiceNo, Date: r.Date, DueDate: r.DueDate,
			Net: r.Net, Gross: r.Gross, Outstanding: r.Outstanding, Kind: r.Kind} // goods = ซื้อสินค้า, service = ซื้อบริการ
	}
	// เครดิตของผู้ขายที่ยังเหลือ (Kind credit) — หักกลบในใบจ่าย / รับเงินคืนที่ finance
	credits, err := m.UseCases.Settlements.Credits(ctx, vo.CompanyID(companyID), vo.SupplierID(supplierID))
	if err != nil {
		return nil, err
	}
	for _, c := range credits {
		out = append(out, integration.OpenInvoice{ID: uuid.UUID(c.ID), DocumentNo: c.DocumentNo, PartnerRef: c.Source, Date: c.Date, DueDate: c.Date,
			Net: c.Amount, Gross: c.Amount, Outstanding: c.Remaining, Kind: "credit"})
	}
	return out, nil
}

func reject(err error) error {
	if err != nil && domain.IsBusiness(err) {
		return integration.Reject("purchasing", err)
	}
	return err
}

// ProvisionCompany ตั้งค่าเริ่มต้นของ module ให้บริษัทใหม่ตามประเภทธุรกิจ (บัญชี / สมุดรายวันจากผังบัญชีมาตรฐาน)
// ลงทะเบียนเป็น hook ของ organization.Module.OnCompanyCreated หลัง ledger — ทำงานใน transaction ของการสร้างบริษัท
func (m *Module) ProvisionCompany(ctx context.Context, c integration.NewCompany) error {
	return m.UseCases.Settings.Provision(ctx, vo.CompanyID(c.ID), c.BusinessType)
}

// Permissions คือรหัสสิทธิ์ทั้งหมดของ module นี้ — main.go ลงทะเบียนกับ platform/permissions (GET /api/v1/permissions)
func (m *Module) Permissions() []string {
	out := make([]string, len(vo.AllPermissions))
	for i, p := range vo.AllPermissions {
		out[i] = string(p)
	}
	return out
}

// PurchaseDocuments: เอกสารซื้อที่ลงรายการบัญชีที่ขอ (ไม่ยกเลิก) พร้อมบรรทัดที่ลงเดบิตบัญชีของสินค้า — 2 query
// ไม่ตรวจสิทธิ์ — ทรัพย์สินถาวรตรวจ assets.asset:manage แล้ว
func (m *Module) PurchaseDocuments(ctx context.Context, companyID uuid.UUID, entryIDs []uuid.UUID) ([]integration.PurchaseEntryDoc, error) {
	ids := make([]vo.EntryID, len(entryIDs))
	for i, id := range entryIDs {
		ids[i] = vo.EntryID(id)
	}
	docs, err := m.UseCases.Reports.EntryDocuments(ctx, vo.CompanyID(companyID), ids)
	if err != nil {
		return nil, reject(err)
	}
	out := make([]integration.PurchaseEntryDoc, len(docs))
	for i, d := range docs {
		out[i] = integration.PurchaseEntryDoc{EntryID: uuid.UUID(d.EntryID), Type: d.Type, ID: uuid.MustParse(d.ID), DocumentNo: d.DocumentNo,
			Supplier: integration.Ref{ID: uuid.MustParse(d.Supplier.ID), Code: d.Supplier.Code, Name: d.Supplier.Name},
			Items:    make([]integration.PurchaseEntryItem, len(d.Items))}
		for j, x := range d.Items {
			item, _ := uuid.Parse(x.Item.ID)
			out[i].Items[j] = integration.PurchaseEntryItem{AccountID: uuid.UUID(x.AccountID), Item: integration.Ref{ID: item, Code: x.Item.Code, Name: x.Item.Name},
				Description: x.Description, Quantity: x.Quantity, Amount: x.Amount}
		}
	}
	return out, nil
}

// InputVat: ยอดภาษีซื้อของช่วงวันที่ (ใบแจ้งหนี้ผู้ขายที่ผ่านรายการ หักใบลดหนี้) — finance ใช้ทำสรุป ภ.พ.30
// นับเฉพาะเอกสารที่มี VAT ตามวันที่ลงบัญชี (ชุดเดียวกับ book=input-vat); ไม่ตรวจสิทธิ์ — finance ตรวจ finance.report:read แล้ว
func (m *Module) InputVat(ctx context.Context, companyID uuid.UUID, start, end time.Time) (integration.VatTotals, error) {
	t, err := m.UseCases.Reports.VatTotals(ctx, vo.CompanyID(companyID), start, end)
	if err != nil {
		return integration.VatTotals{}, reject(err)
	}
	return integration.VatTotals{Base: t.Base, Tax: t.Tax, Documents: t.Documents}, nil
}

// OnOrderQuantities: จำนวนสั่งซื้อค้างรับ (ใบสั่งซื้อที่อนุมัติ) ต่อสินค้า — inventory ใช้ในรายงานจุดสั่งซื้อ
// ไม่ตรวจสิทธิ์ (inventory ตรวจ inventory.report:read แล้ว); สินค้าที่ไม่มีค้างรับไม่อยู่ใน map
func (m *Module) OnOrderQuantities(ctx context.Context, companyID uuid.UUID, itemIDs []uuid.UUID) (map[uuid.UUID]decimal.Decimal, error) {
	ids := make([]vo.ItemID, len(itemIDs))
	for i, id := range itemIDs {
		ids[i] = vo.ItemID(id)
	}
	q, err := m.UseCases.Reports.OnOrder(ctx, vo.CompanyID(companyID), ids)
	if err != nil {
		return nil, reject(err)
	}
	out := make(map[uuid.UUID]decimal.Decimal, len(q))
	for id, n := range q {
		out[uuid.UUID(id)] = n
	}
	return out, nil
}

// InputVatRows: แถวภาษีซื้อของช่วงวันที่ — finance พิมพ์รายงานภาษีซื้อตามแบบกรมสรรพากรประกอบ ภ.พ.30
// วันที่ / เลขที่ = ของใบกำกับภาษีจากผู้ขาย (ไม่มี = วันที่ / เลขที่เอกสารของเรา)
func (m *Module) InputVatRows(ctx context.Context, companyID uuid.UUID, start, end time.Time) ([]integration.VatRow, error) {
	rows, err := m.UseCases.Reports.VatRows(ctx, vo.CompanyID(companyID), start, end)
	if err != nil {
		return nil, reject(err)
	}
	out := make([]integration.VatRow, len(rows))
	for i, r := range rows {
		date, no := r.Date, r.DocumentNo
		if !r.TaxInvoiceDate.IsZero() {
			date = r.TaxInvoiceDate
		}
		if r.TaxInvoiceNo != "" {
			no = r.TaxInvoiceNo
		}
		out[i] = integration.VatRow{Date: date, DocumentNo: no, PartyName: r.Supplier.Name, TaxID: r.TaxID, BranchNo: r.BranchNo, Base: r.Base, Tax: r.Tax}
	}
	return out, nil
}

// AuditTables: ตารางของ purchasing ที่บันทึก audit log (module audit ติดตั้ง trigger ให้ — ดู integration.AuditTable)
func AuditTables() []integration.AuditTable {
	r, c, k := integration.AuditRoot, integration.AuditChild, integration.AuditCompany
	return []integration.AuditTable{
		r("purchasing", "purchasing_suppliers", "code"),
		c("purchasing", "purchasing_supplier_branches", "purchasing_suppliers", "supplier_id", "code", "branch_no"),
		r("purchasing", "purchasing_orders", "order_no"),
		c("purchasing", "purchasing_order_lines", "purchasing_orders", "order_id", "order_no", "line_no"),
		r("purchasing", "purchasing_receipts", "document_no"),
		c("purchasing", "purchasing_receipt_lines", "purchasing_receipts", "receipt_id", "document_no", "line_no"),
		r("purchasing", "purchasing_invoices", "document_no"),
		c("purchasing", "purchasing_invoice_lines", "purchasing_invoices", "invoice_id", "document_no", "line_no"),
		r("purchasing", "purchasing_credit_notes", "document_no"),
		c("purchasing", "purchasing_credit_note_lines", "purchasing_credit_notes", "credit_note_id", "document_no", "line_no"),
		r("purchasing", "purchasing_tax_invoices", "tax_invoice_no"),
		k("purchasing", "purchasing_settings", ""),
	}
}

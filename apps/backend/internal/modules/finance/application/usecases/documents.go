package usecases

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/finance/application/dto"
	"apexis/backend/internal/modules/finance/application/ports"
	"apexis/backend/internal/modules/finance/application/ports/repositories"
	"apexis/backend/internal/modules/finance/domain/entities"
	domain "apexis/backend/internal/modules/finance/domain/errors"
	"apexis/backend/internal/modules/finance/domain/services"
	vo "apexis/backend/internal/modules/finance/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

func wrapf(err error, format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{err}, args...)...)
}

func partyFrom(c ports.Counterparty) entities.Party {
	id := c.ID
	return entities.Party{ID: &id, Code: c.Code, Name: c.Name, TaxID: c.TaxID, BranchNo: c.BranchNo, Address: c.Address, TaxType: c.TaxType}
}

func partyInput(p dto.PartyInput) entities.Party {
	return entities.Party{Name: p.Name, TaxID: p.TaxID, BranchNo: p.BranchNo, Address: p.Address, TaxType: p.TaxType}
}

func openInvoices(rows []ports.OpenInvoice) []dto.OpenInvoice {
	out := make([]dto.OpenInvoice, len(rows))
	for i, r := range rows {
		out[i] = dto.OpenInvoice{ID: uuid.UUID(r.ID).String(), DocumentNo: r.DocumentNo, PartnerRef: r.PartnerRef, Date: r.Date,
			DueDate: r.DueDate, Net: r.Net, Gross: r.Gross, Outstanding: r.Outstanding, Kind: r.Kind, VatUndue: r.VatUndue, TaxInvoice: r.TaxInvoice,
			WhtRate: r.WhtRate}
	}
	return out
}

// ---------- ใบรับเงิน ----------

type ReceiptUseCases struct {
	base
	receipts    repositories.ReceiptRepository
	receivables ports.Settlements
	payables    ports.Settlements // รับเงินคืนจากผู้ขาย (เครดิตของผู้ขายในจัดซื้อ)
}

// SupplierCredits: เครดิตของผู้ขายที่ยังเหลือ (หน้ารับเงินชนิด supplier_refund)
func (uc *ReceiptUseCases) SupplierCredits(ctx context.Context, a dto.Actor, supplierID uuid.UUID) ([]dto.OpenInvoice, error) {
	return read(ctx, uc.base, a, vo.PermReceiptRead, func() ([]dto.OpenInvoice, error) {
		rows, err := uc.payables.Open(ctx, a.CompanyID, supplierID, nil)
		return openInvoices(creditsOnly(rows)), err
	})
}

// creditsOnly: เฉพาะเครดิตของคู่ค้า (หน้ารับเงินคืน / จ่ายคืน)
func creditsOnly(rows []ports.OpenInvoice) []ports.OpenInvoice {
	out := make([]ports.OpenInvoice, 0, len(rows))
	for _, r := range rows {
		if r.Kind == "credit" {
			out = append(out, r)
		}
	}
	return out
}

// receiptSettler: เอกสารของ module อื่นที่ใบรับชนิดนี้ตัดยอด + คู่ค้า
func (uc *ReceiptUseCases) receiptSettler(in dto.ReceiptInput) (ports.Settlements, *uuid.UUID) {
	if in.Kind == vo.ReceiptSupplierRefund {
		return uc.payables, in.SupplierID
	}
	return uc.receivables, in.CustomerID
}

func (uc *ReceiptUseCases) Get(ctx context.Context, in dto.ByDoc[vo.ReceiptID]) (dto.Receipt, error) {
	return read(ctx, uc.base, in.Actor, vo.PermReceiptRead, func() (dto.Receipt, error) { return uc.receipts.Get(ctx, in.CompanyID, in.ID) })
}

func (uc *ReceiptUseCases) List(ctx context.Context, a dto.Actor, f dto.DocumentFilter) (listing.Result[dto.DocumentSummary], error) {
	return read(ctx, uc.base, a, vo.PermReceiptRead, func() (listing.Result[dto.DocumentSummary], error) { return uc.receipts.List(ctx, a.CompanyID, f) })
}

// OpenInvoices: ใบแจ้งหนี้ขายค้างรับของลูกค้า (เลือกในหน้ารับเงิน)
// OpenInvoices: เอกสารขายค้างรับของลูกค้า (ขายสินค้า / ขายบริการ / มัดจำ) — billingNoteID = เฉพาะใบในใบวางบิล
func (uc *ReceiptUseCases) OpenInvoices(ctx context.Context, a dto.Actor, customerID uuid.UUID, billingNoteID *uuid.UUID) ([]dto.OpenInvoice, error) {
	return read(ctx, uc.base, a, vo.PermReceiptRead, func() ([]dto.OpenInvoice, error) {
		rows, err := uc.receivables.Open(ctx, a.CompanyID, customerID, billingNoteID)
		return openInvoices(rows), err
	})
}

// Create รับเงินใน transaction เดียว:
// ค่าตั้ง -> ทะเบียนเงิน -> (บัญชีที่ระบุเอง) -> งวดเปิด + เลขที่ -> ตัดยอดใบแจ้งหนี้ขาย (customer) -> ตรวจกฎ -> ลงบัญชี -> บันทึก
func (uc *ReceiptUseCases) Create(ctx context.Context, a dto.Actor, in dto.ReceiptInput) (dto.Receipt, error) {
	var id vo.ReceiptID
	err := uc.writeWith(ctx, a, vo.PermReceiptPost, func(ctx context.Context, cs ports.CompanySettings) error {
		settings, err := uc.settings.Get(ctx, a.CompanyID)
		if err != nil {
			return err
		}
		if err := settings.Require("receipt_journal_id"); err != nil {
			return err
		}
		if in.Kind == vo.ReceiptCustomer && in.CustomerID == nil {
			return wrapf(domain.ErrInvalidReceipt, "customer_id is required for a customer receipt")
		}
		if in.Kind == vo.ReceiptSupplierRefund && (in.SupplierID == nil || uc.payables == nil) {
			return wrapf(domain.ErrInvalidReceipt, "supplier_id is required for a supplier refund")
		}
		methods, err := uc.methods(ctx, a.CompanyID, in.Methods)
		if err != nil {
			return err
		}
		var accountIDs []vo.GLAccountID
		lines := make([]entities.ReceiptLine, len(in.Lines))
		for i, l := range in.Lines {
			lines[i] = entities.ReceiptLine{InvoiceID: l.InvoiceID, Credit: l.Credit, AccountID: l.AccountID, Description: l.Description, Amount: l.Amount, Wht: l.Wht}
			if l.AccountID != nil {
				accountIDs = append(accountIDs, *l.AccountID)
			}
		}
		if err := uc.checkAccounts(ctx, a.CompanyID, accountIDs); err != nil {
			return err
		}
		posting, err := uc.posting(ctx, a, vo.DocReceipt, in.Date)
		if err != nil {
			return err
		}
		state := entities.ReceiptState{CompanyID: a.CompanyID, Kind: in.Kind, Party: partyInput(in.Payer), Date: in.Date,
			Description: in.Description, Lines: lines, Excess: in.Excess, Methods: methods, Posting: posting}
		// ตรวจกฎของเอกสารก่อนตัดยอดลูกหนี้ (ข้อความผิดพลาดชัดกว่า) — id ใหม่ใช้อ้างอิงการตัดยอด
		r, err := entities.NewReceipt(state, cs.AmountDecimals)
		if err != nil {
			return err
		}
		ar := vo.GLAccountID{}
		var extra []services.JournalLine // ภาษีขายถึงกำหนด (ขายบริการ) จาก sales — ลงในรายการเดียวกัน
		if in.Kind.SettlesDocuments() {
			settler, partyID := uc.receiptSettler(in)
			settle := make([]ports.Settlement, len(lines))
			for i, l := range lines {
				settle[i] = ports.Settlement{InvoiceID: *l.InvoiceID, Credit: l.Credit, Amount: l.Amount}
			}
			res, err := settler.Settle(ctx, a.CompanyID, *partyID,
				ports.SettlementDoc{ID: uuid.UUID(r.ID()), No: posting.DocumentNo, Date: in.Date, Excess: r.State().Excess}, settle)
			if err != nil {
				return err
			}
			for i := range state.Lines {
				x := res.Invoices[i]
				state.Lines[i].InvoiceNo, state.Lines[i].InvoiceKind, state.Lines[i].VatBase, state.Lines[i].Vat = x.DocumentNo, x.Kind, x.VatBase, x.Vat
			}
			state.Party, ar, extra = partyFrom(res.Party), res.ControlAccountID, res.ExtraJournal
			r = entities.RehydrateReceipt(withReceiptParty(r.State(), state))
		}
		whtAccount := vo.GLAccountID{}
		if !r.State().Totals.Wht.IsZero() {
			if err := settings.Require("wht_received_account_id"); err != nil {
				return err
			}
			whtAccount = *settings.WhtReceivedAccountID
		}
		entryID, entryNo, err := uc.post(ctx, a, *settings.ReceiptJournalID, in.Date, receiptDescription(r.State()), posting.DocumentNo,
			ports.LedgerEntry{Lines: append(r.Journal(ar, whtAccount), extra...)})
		if err != nil {
			return err
		}
		if entryID != nil {
			r.SetEntry(*entryID, entryNo)
		}
		id = r.ID()
		return uc.receipts.Create(ctx, r)
	})
	if err != nil {
		return dto.Receipt{}, err
	}
	return uc.receipts.Get(ctx, a.CompanyID, id)
}

// withReceiptParty: คงค่าที่ entity คำนวณแล้ว (id, ยอดรวม, สถานะ) และเติมคู่ค้า / เลขที่ใบแจ้งหนี้จาก sales
func withReceiptParty(s, filled entities.ReceiptState) entities.ReceiptState {
	s.Party = filled.Party
	for i := range s.Lines {
		f := filled.Lines[i]
		s.Lines[i].InvoiceNo, s.Lines[i].InvoiceKind, s.Lines[i].VatBase, s.Lines[i].Vat = f.InvoiceNo, f.InvoiceKind, f.VatBase, f.Vat
	}
	return s
}

func receiptDescription(s entities.ReceiptState) string {
	switch s.Kind {
	case vo.ReceiptCustomer:
		return "Customer receipt " + s.Posting.DocumentNo + " / " + s.Party.Code
	case vo.ReceiptSupplierRefund:
		return "Supplier refund " + s.Posting.DocumentNo + " / " + s.Party.Code
	}
	return "Receipt " + s.Posting.DocumentNo + " / " + s.Party.Name
}

// Cancel: กลับรายการบัญชี ณ วันที่เดิม (งวดต้องเปิด) และคืนยอดค้างให้ใบแจ้งหนี้ขาย
func (uc *ReceiptUseCases) Cancel(ctx context.Context, in dto.ByDoc[vo.ReceiptID]) (dto.Receipt, error) {
	err := uc.write(ctx, in.Actor, vo.PermReceiptPost, func(ctx context.Context) error {
		r, err := uc.receipts.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if err := r.Cancel(in.UserID, uc.now()); err != nil {
			return err
		}
		s := r.State()
		if err := uc.unpost(ctx, in.Actor, s.Posting, s.Date, "receipt"); err != nil {
			return err
		}
		if s.Kind.SettlesDocuments() {
			settler := uc.receivables
			if s.Kind == vo.ReceiptSupplierRefund {
				settler = uc.payables
			}
			if err := settler.Unsettle(ctx, in.CompanyID, uuid.UUID(s.ID)); err != nil {
				return err
			}
		}
		return uc.receipts.UpdateStatus(ctx, r)
	})
	if err != nil {
		return dto.Receipt{}, err
	}
	return uc.receipts.Get(ctx, in.CompanyID, in.ID)
}

// ---------- ใบสำคัญจ่าย ----------

type PaymentUseCases struct {
	base
	payments    repositories.PaymentRepository
	payables    ports.Settlements
	receivables ports.Settlements // จ่ายคืนเงินลูกค้า (เครดิตของลูกค้าในขาย)
	wages       ports.Settlements // hr: ใบรายคนของใบสรุปค่าแรงผู้รับเหมา (nil = ไม่มี module hr)
	payroll     ports.Settlements // hr: งวดเงินเดือนพนักงาน (nil = ไม่มี module hr)
	pettyCash   ports.PettyCash
	whtTypes    repositories.WhtTypeRepository
	reports     repositories.ReportRepository // ลำดับที่ในใบแนบ ภ.ง.ด. (พิมพ์ใน 50 ทวิ)
}

// PettyCashRequests: คำขอเงินสดย่อยที่รอการเงินจ่าย (เลือกในหน้าจ่ายเงินชนิด petty_cash)
func (uc *PaymentUseCases) PettyCashRequests(ctx context.Context, a dto.Actor) ([]dto.PettyCashRequest, error) {
	return read(ctx, uc.base, a, vo.PermPaymentRead, func() ([]dto.PettyCashRequest, error) {
		if uc.pettyCash == nil {
			return []dto.PettyCashRequest{}, nil
		}
		rows, err := uc.pettyCash.Open(ctx, a.CompanyID)
		out := make([]dto.PettyCashRequest, len(rows))
		for i, r := range rows {
			out[i] = dto.PettyCashRequest{ID: r.ID.String(), DocumentNo: r.DocumentNo, FundCode: r.FundCode, FundName: r.FundName,
				Kind: r.Kind, Date: r.Date, Amount: r.Amount}
		}
		return out, err
	})
}

// pettyCashLines: จ่ายคำขอเงินสดย่อย -> ผู้รับ = กองทุน, บรรทัด = เดบิตที่เงินสดย่อยกำหนด (ไม่มีภาษีหัก ณ ที่จ่าย)
func (uc *PaymentUseCases) pettyCashLines(ctx context.Context, a dto.Actor, in dto.PaymentInput, doc ports.SettlementDoc) (entities.Party, []dto.PaymentLineInput, error) {
	if uc.pettyCash == nil || in.PettyCashRequestID == nil {
		return entities.Party{}, nil, wrapf(domain.ErrInvalidPayment, "petty_cash_request_id is required for a petty cash payment")
	}
	res, err := uc.pettyCash.Pay(ctx, a.CompanyID, *in.PettyCashRequestID, doc)
	if err != nil {
		return entities.Party{}, nil, err
	}
	lines := make([]dto.PaymentLineInput, len(res.Debits))
	for i, d := range res.Debits {
		acc := d.AccountID
		lines[i] = dto.PaymentLineInput{AccountID: &acc, Description: d.Description, Amount: d.Amount}
	}
	return entities.Party{Code: res.FundCode, Name: res.FundName}, lines, nil
}

// Get: ใบจ่ายที่มีภาษีหัก ณ ที่จ่ายได้ลำดับที่ในใบแนบ ภ.ง.ด. ของเดือนด้วย (คำนวณ — query เพิ่ม 1 เฉพาะใบที่มีภาษีหัก)
func (uc *PaymentUseCases) Get(ctx context.Context, in dto.ByDoc[vo.PaymentID]) (dto.Payment, error) {
	return read(ctx, uc.base, in.Actor, vo.PermPaymentRead, func() (dto.Payment, error) {
		p, err := uc.payments.Get(ctx, in.CompanyID, in.ID)
		if err != nil || !p.Wht.IsPositive() || p.Status != string(vo.DocPosted) || uc.reports == nil {
			return p, err
		}
		p.WhtFormSeq, err = uc.reports.WhtSequence(ctx, in.CompanyID, in.ID)
		return p, err
	})
}

func (uc *PaymentUseCases) List(ctx context.Context, a dto.Actor, f dto.DocumentFilter) (listing.Result[dto.DocumentSummary], error) {
	return read(ctx, uc.base, a, vo.PermPaymentRead, func() (listing.Result[dto.DocumentSummary], error) { return uc.payments.List(ctx, a.CompanyID, f) })
}

// OpenInvoices: ใบแจ้งหนี้ผู้ขายค้างจ่าย (เลือกในหน้าจ่ายเงิน)
func (uc *PaymentUseCases) OpenInvoices(ctx context.Context, a dto.Actor, supplierID uuid.UUID) ([]dto.OpenInvoice, error) {
	return read(ctx, uc.base, a, vo.PermPaymentRead, func() ([]dto.OpenInvoice, error) {
		rows, err := uc.payables.Open(ctx, a.CompanyID, supplierID, nil)
		return openInvoices(rows), err
	})
}

// OpenPaySlips: ใบรายคนค่าแรงผู้รับเหมาที่ค้างจ่าย (เลือกในหน้าจ่ายเงินชนิด contractor)
func (uc *PaymentUseCases) OpenPaySlips(ctx context.Context, a dto.Actor, contractorID uuid.UUID) ([]dto.OpenInvoice, error) {
	return read(ctx, uc.base, a, vo.PermPaymentRead, func() ([]dto.OpenInvoice, error) {
		if uc.wages == nil {
			return []dto.OpenInvoice{}, nil
		}
		rows, err := uc.wages.Open(ctx, a.CompanyID, contractorID, nil)
		return openInvoices(rows), err
	})
}

// OpenPayrolls: งวดเงินเดือนที่อนุมัติแล้วรอจ่าย (เลือกในหน้าจ่ายเงินชนิด payroll)
func (uc *PaymentUseCases) OpenPayrolls(ctx context.Context, a dto.Actor) ([]dto.OpenInvoice, error) {
	return read(ctx, uc.base, a, vo.PermPaymentRead, func() ([]dto.OpenInvoice, error) {
		if uc.payroll == nil {
			return []dto.OpenInvoice{}, nil
		}
		rows, err := uc.payroll.Open(ctx, a.CompanyID, uuid.Nil, nil)
		return openInvoices(rows), err
	})
}

// settler: เอกสารของ module อื่นที่ใบจ่ายชนิดนี้ตัดยอด (supplier = ใบแจ้งหนี้ซื้อ, contractor = ใบรายคนค่าแรง, payroll = งวดเงินเดือน)
func (uc *PaymentUseCases) settler(kind vo.PaymentKind) ports.Settlements {
	switch kind {
	case vo.PaymentContractor:
		return uc.wages
	case vo.PaymentPayroll:
		return uc.payroll
	case vo.PaymentCustomerRefund:
		return uc.receivables
	}
	return uc.payables
}

// CustomerCredits: เครดิตของลูกค้าที่ยังเหลือ (หน้าจ่ายเงินชนิด customer_refund)
func (uc *PaymentUseCases) CustomerCredits(ctx context.Context, a dto.Actor, customerID uuid.UUID) ([]dto.OpenInvoice, error) {
	return read(ctx, uc.base, a, vo.PermPaymentRead, func() ([]dto.OpenInvoice, error) {
		rows, err := uc.receivables.Open(ctx, a.CompanyID, customerID, nil)
		return openInvoices(creditsOnly(rows)), err
	})
}

// Create จ่ายเงินใน transaction เดียว:
// ค่าตั้ง -> ทะเบียนเงิน -> ประเภทภาษี -> (บัญชีที่ระบุเอง) -> งวดเปิด + เลขที่ -> ตัดยอดใบแจ้งหนี้ซื้อ (supplier)
// -> ภาษีหัก ณ ที่จ่าย (อัตรา ณ วันจ่าย, ฐานตามสัดส่วนก่อน VAT) -> ตรวจกฎ -> ลงบัญชี -> บันทึก
func (uc *PaymentUseCases) Create(ctx context.Context, a dto.Actor, in dto.PaymentInput) (dto.Payment, error) {
	var id vo.PaymentID
	err := uc.writeWith(ctx, a, vo.PermPaymentPost, func(ctx context.Context, cs ports.CompanySettings) error {
		settings, err := uc.settings.Get(ctx, a.CompanyID)
		if err != nil {
			return err
		}
		if err := settings.Require("payment_journal_id"); err != nil {
			return err
		}
		if in.Kind == vo.PaymentSupplier && in.SupplierID == nil {
			return wrapf(domain.ErrInvalidPayment, "supplier_id is required for a supplier payment")
		}
		if in.Kind == vo.PaymentContractor && (in.ContractorID == nil || uc.wages == nil) {
			return wrapf(domain.ErrInvalidPayment, "contractor_id is required for a contractor payment")
		}
		if in.Kind == vo.PaymentCustomerRefund && (in.CustomerID == nil || uc.receivables == nil) {
			return wrapf(domain.ErrInvalidPayment, "customer_id is required for a customer refund")
		}
		if in.Kind == vo.PaymentPayroll && uc.payroll == nil {
			return wrapf(domain.ErrInvalidPayment, "payroll payments are not available")
		}
		methods, err := uc.methods(ctx, a.CompanyID, in.Methods)
		if err != nil {
			return err
		}
		var whtIDs []vo.WhtTypeID
		var accountIDs []vo.GLAccountID
		for _, l := range in.Lines {
			if l.WhtTypeID != nil && !slices.Contains(whtIDs, *l.WhtTypeID) {
				whtIDs = append(whtIDs, *l.WhtTypeID)
			}
			if l.AccountID != nil {
				accountIDs = append(accountIDs, *l.AccountID)
			}
		}
		rates, err := uc.rates(ctx, a.CompanyID, whtIDs)
		if err != nil {
			return err
		}
		if err := uc.checkAccounts(ctx, a.CompanyID, accountIDs); err != nil {
			return err
		}
		posting, err := uc.posting(ctx, a, vo.DocPayment, in.Date)
		if err != nil {
			return err
		}
		docID := vo.NewID[vo.PaymentID]()
		party := partyInput(in.Payee)
		if in.Kind == vo.PaymentPettyCash {
			var lines []dto.PaymentLineInput
			if party, lines, err = uc.pettyCashLines(ctx, a, in, ports.SettlementDoc{ID: uuid.UUID(docID), No: posting.DocumentNo, Date: in.Date}); err != nil {
				return err
			}
			in.Lines = lines
			ids := make([]vo.GLAccountID, len(lines))
			for i, l := range lines {
				ids[i] = *l.AccountID
			}
			if err := uc.checkAccounts(ctx, a.CompanyID, ids); err != nil {
				return err
			}
		}
		ap := vo.GLAccountID{}
		var settled []ports.SettledInvoice
		if in.Kind.SettlesDocuments() {
			settle := make([]ports.Settlement, len(in.Lines))
			for i, l := range in.Lines {
				if l.InvoiceID == nil {
					return wrapf(domain.ErrInvalidPayment, "line %d: invoice_id is required for a %s payment", i+1, in.Kind)
				}
				settle[i] = ports.Settlement{InvoiceID: *l.InvoiceID, Credit: l.Credit, Amount: l.Amount}
			}
			partyID := in.SupplierID
			switch in.Kind {
			case vo.PaymentCustomerRefund:
				partyID = in.CustomerID
			case vo.PaymentContractor:
				partyID = in.ContractorID
			case vo.PaymentPayroll:
				partyID = &uuid.Nil
			}
			excess := in.Excess
			if in.Kind != vo.PaymentSupplier {
				excess = decimal.Zero
			}
			res, err := uc.settler(in.Kind).Settle(ctx, a.CompanyID, *partyID, ports.SettlementDoc{ID: uuid.UUID(docID), No: posting.DocumentNo, Date: in.Date,
				Excess: excess}, settle)
			if err != nil {
				return err
			}
			party, ap, settled = partyFrom(res.Party), res.ControlAccountID, res.Invoices
		}
		lines := make([]entities.PaymentLine, len(in.Lines))
		for i, l := range in.Lines {
			line := entities.PaymentLine{InvoiceID: l.InvoiceID, Credit: l.Credit, AccountID: l.AccountID, Description: l.Description, Amount: l.Amount,
				WhtRate: decimal.Zero, WhtBase: decimal.Zero, Wht: decimal.Zero}
			if settled != nil {
				line.InvoiceNo, line.SupplierInvoiceNo = settled[i].DocumentNo, settled[i].PartnerRef
			}
			if l.WhtTypeID != nil {
				line.WhtTypeID, line.WhtRate = l.WhtTypeID, rates[*l.WhtTypeID]
				if settled != nil {
					line.WhtBase, line.Wht = services.Withholding(l.Amount, settled[i].Net, settled[i].Gross, line.WhtRate, cs.AmountDecimals)
				} else {
					line.WhtBase, line.Wht = services.WithholdingOnAmount(l.Amount, line.WhtRate, cs.AmountDecimals)
				}
			}
			lines[i] = line
		}
		p, err := entities.NewPayment(entities.PaymentState{CompanyID: a.CompanyID, Kind: in.Kind, Party: party, Date: in.Date,
			Description: in.Description, Lines: lines, Excess: in.Excess, Methods: methods, Posting: posting}, cs.AmountDecimals)
		if err != nil {
			return err
		}
		st := p.State()
		st.ID = docID                // id เดียวกับที่ใช้ตัดยอดใบแจ้งหนี้ (ยกเลิกแล้วคืนยอดได้ถูกเอกสาร)
		if !st.Totals.Wht.IsZero() { // มีภาษีหัก ณ ที่จ่าย -> ออกเลขที่หนังสือรับรอง (50 ทวิ) ใน transaction เดียวกัน
			if st.WhtCertificateNo, err = uc.number(ctx, a.CompanyID, vo.DocWhtCertificate, in.Date, posting.FiscalYear); err != nil {
				return err
			}
		}
		p = entities.RehydratePayment(st)
		whtAccount := vo.GLAccountID{}
		if !st.Totals.Wht.IsZero() {
			acc, field := settings.WhtPayable(st.Party.TaxType)
			if acc == nil {
				return settings.Require(field)
			}
			whtAccount = *acc
		}
		entryID, entryNo, err := uc.post(ctx, a, *settings.PaymentJournalID, in.Date, paymentDescription(st), posting.DocumentNo,
			ports.LedgerEntry{Lines: p.Journal(ap, whtAccount)})
		if err != nil {
			return err
		}
		if entryID != nil {
			p.SetEntry(*entryID, entryNo)
		}
		id = p.ID()
		return uc.payments.Create(ctx, p)
	})
	if err != nil {
		return dto.Payment{}, err
	}
	return uc.payments.Get(ctx, a.CompanyID, id)
}

// rates: อัตราภาษี ณ วันจ่ายของประเภทที่ใช้ — ต้องมีอยู่และใช้งานอยู่ (query เดียว)
func (uc *PaymentUseCases) rates(ctx context.Context, companyID vo.CompanyID, ids []vo.WhtTypeID) (map[vo.WhtTypeID]vo.Money, error) {
	found, err := uc.whtTypes.FindByIDs(ctx, companyID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[vo.WhtTypeID]vo.Money, len(found))
	for _, w := range found {
		if !w.IsActive() {
			return nil, wrapf(domain.ErrInactiveRef, "withholding tax type %s", w.Data().Code)
		}
		out[w.ID()] = w.Data().Rate
	}
	for _, id := range ids {
		if _, ok := out[id]; !ok {
			return nil, wrapf(domain.ErrWhtTypeNotFound, "%s", id)
		}
	}
	return out, nil
}

func paymentDescription(s entities.PaymentState) string {
	switch s.Kind {
	case vo.PaymentSupplier:
		return "Supplier payment " + s.Posting.DocumentNo + " / " + s.Party.Code
	case vo.PaymentPettyCash:
		return "Petty cash payment " + s.Posting.DocumentNo + " / " + s.Party.Code
	case vo.PaymentContractor:
		return "Contractor payment " + s.Posting.DocumentNo + " / " + s.Party.Code
	case vo.PaymentPayroll:
		return "Payroll payment " + s.Posting.DocumentNo + " / " + s.Party.Code
	case vo.PaymentCustomerRefund:
		return "Customer refund " + s.Posting.DocumentNo + " / " + s.Party.Code
	}
	return "Payment " + s.Posting.DocumentNo + " / " + s.Party.Name
}

// Cancel: กลับรายการบัญชี ณ วันที่จ่ายเดิม (งวดต้องเปิด) และคืนยอดค้างให้ใบแจ้งหนี้ซื้อ
func (uc *PaymentUseCases) Cancel(ctx context.Context, in dto.ByDoc[vo.PaymentID]) (dto.Payment, error) {
	err := uc.write(ctx, in.Actor, vo.PermPaymentPost, func(ctx context.Context) error {
		p, err := uc.payments.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if err := p.Cancel(in.UserID, uc.now()); err != nil {
			return err
		}
		s := p.State()
		if err := uc.unpost(ctx, in.Actor, s.Posting, s.Date, "payment"); err != nil {
			return err
		}
		if s.Kind.SettlesDocuments() && uc.settler(s.Kind) != nil {
			if err := uc.settler(s.Kind).Unsettle(ctx, in.CompanyID, uuid.UUID(s.ID)); err != nil {
				return err
			}
		}
		if s.Kind == vo.PaymentPettyCash && uc.pettyCash != nil { // คำขอเงินสดย่อยกลับเป็นรอการเงินจ่าย
			if err := uc.pettyCash.Unpay(ctx, in.CompanyID, uuid.UUID(s.ID)); err != nil {
				return err
			}
		}
		return uc.payments.UpdateStatus(ctx, p)
	})
	if err != nil {
		return dto.Payment{}, err
	}
	return uc.payments.Get(ctx, in.CompanyID, in.ID)
}

// ---------- โอนเงินระหว่างบัญชี ----------

type TransferUseCases struct {
	base
	transfers repositories.TransferRepository
}

func (uc *TransferUseCases) Get(ctx context.Context, in dto.ByDoc[vo.TransferID]) (dto.Transfer, error) {
	return read(ctx, uc.base, in.Actor, vo.PermTransferRead, func() (dto.Transfer, error) { return uc.transfers.Get(ctx, in.CompanyID, in.ID) })
}

func (uc *TransferUseCases) List(ctx context.Context, a dto.Actor, f dto.DocumentFilter) (listing.Result[dto.Transfer], error) {
	return read(ctx, uc.base, a, vo.PermTransferRead, func() (listing.Result[dto.Transfer], error) { return uc.transfers.List(ctx, a.CompanyID, f) })
}

// Create: ทะเบียนทั้งสองฝั่ง -> งวดเปิด + เลขที่ -> ลงบัญชี Dr ปลายทาง / Cr ต้นทาง -> บันทึก (transaction เดียว)
func (uc *TransferUseCases) Create(ctx context.Context, a dto.Actor, in dto.TransferInput) (dto.Transfer, error) {
	var id vo.TransferID
	err := uc.writeWith(ctx, a, vo.PermTransferPost, func(ctx context.Context, cs ports.CompanySettings) error {
		settings, err := uc.settings.Get(ctx, a.CompanyID)
		if err != nil {
			return err
		}
		if err := settings.Require("transfer_journal_id"); err != nil {
			return err
		}
		ms, err := uc.methods(ctx, a.CompanyID, []dto.MethodInput{{CashAccountID: in.FromID, Amount: in.Amount}, {CashAccountID: in.ToID, Amount: in.Amount}})
		if err != nil {
			return err
		}
		posting, err := uc.posting(ctx, a, vo.DocTransfer, in.Date)
		if err != nil {
			return err
		}
		t, err := entities.NewTransfer(entities.TransferState{CompanyID: a.CompanyID, Date: in.Date, Description: in.Description,
			Reference: in.Reference, From: ms[0], To: ms[1], Posting: posting}, cs.AmountDecimals)
		if err != nil {
			return err
		}
		entryID, entryNo, err := uc.post(ctx, a, *settings.TransferJournalID, in.Date, "Cash transfer "+posting.DocumentNo, posting.DocumentNo,
			ports.LedgerEntry{Lines: t.Journal()})
		if err != nil {
			return err
		}
		if entryID != nil {
			t.SetEntry(*entryID, entryNo)
		}
		id = t.ID()
		return uc.transfers.Create(ctx, t)
	})
	if err != nil {
		return dto.Transfer{}, err
	}
	return uc.transfers.Get(ctx, a.CompanyID, id)
}

func (uc *TransferUseCases) Cancel(ctx context.Context, in dto.ByDoc[vo.TransferID]) (dto.Transfer, error) {
	err := uc.write(ctx, in.Actor, vo.PermTransferPost, func(ctx context.Context) error {
		t, err := uc.transfers.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if err := t.Cancel(in.UserID, uc.now()); err != nil {
			return err
		}
		s := t.State()
		if err := uc.unpost(ctx, in.Actor, s.Posting, s.Date, "transfer"); err != nil {
			return err
		}
		return uc.transfers.UpdateStatus(ctx, t)
	})
	if err != nil {
		return dto.Transfer{}, err
	}
	return uc.transfers.Get(ctx, in.CompanyID, in.ID)
}

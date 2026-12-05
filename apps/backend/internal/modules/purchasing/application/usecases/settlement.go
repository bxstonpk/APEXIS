package usecases

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"apexis/backend/internal/modules/purchasing/application/dto"
	"apexis/backend/internal/modules/purchasing/application/ports/repositories"
	"apexis/backend/internal/modules/purchasing/domain/entities"
	domain "apexis/backend/internal/modules/purchasing/domain/errors"
	vo "apexis/backend/internal/modules/purchasing/domain/value_objects"
)

// SettlementUseCases: ตัดยอด / คืนยอดใบแจ้งหนี้ผู้ขายตามคำขอของ finance (เอกสารจ่ายเงิน)
//
// เรียกภายใน transaction ของ finance เสมอ — finance ตรวจสิทธิ์ finance.payment:* และสถานะบริษัทแล้ว
type SettlementUseCases struct {
	base
	invoices    repositories.InvoiceRepository
	suppliers   repositories.SupplierRepository
	settlements repositories.SettlementRepository
	credits     repositories.CreditRepository
}

// Settle: lock ใบแจ้งหนี้ (เรียง id) -> ต้องเป็นของผู้ขายนี้และยอดไม่เกินค้าง -> บันทึกยอดจ่าย + ประวัติการตัดยอด
// บรรทัด CreditID = ใช้เครดิตของผู้ขาย (หักกลบ / รับเงินคืน) ไม่เกินที่เหลือ; doc.Excess > 0 = จ่ายเกิน -> สร้างเครดิตใหม่ของผู้ขาย
func (uc *SettlementUseCases) Settle(ctx context.Context, companyID vo.CompanyID, supplierID vo.SupplierID, doc dto.SettlementDoc, lines []dto.SettlementLine) (dto.SettlementResult, error) {
	settings, err := uc.settings.Get(ctx, companyID)
	if err != nil {
		return dto.SettlementResult{}, err
	}
	if err := settings.Require("ap_account_id"); err != nil {
		return dto.SettlementResult{}, err
	}
	supplier, err := uc.suppliers.FindByID(ctx, companyID, supplierID)
	if err != nil {
		return dto.SettlementResult{}, err
	}
	var ids []vo.InvoiceID
	var creditIDs []vo.CreditID
	for _, l := range lines {
		if l.CreditID != nil {
			creditIDs = append(creditIDs, *l.CreditID)
		} else {
			ids = append(ids, l.InvoiceID)
		}
	}
	invoices, err := uc.invoices.LockForSettlement(ctx, companyID, ids)
	if err != nil {
		return dto.SettlementResult{}, err
	}
	byID := make(map[vo.InvoiceID]*entities.Invoice, len(invoices))
	for _, inv := range invoices {
		byID[inv.ID()] = inv
	}
	credits, err := uc.credits.LockByIDs(ctx, companyID, creditIDs)
	if err != nil {
		return dto.SettlementResult{}, err
	}
	creditByID := make(map[vo.CreditID]*entities.Credit, len(credits))
	for _, c := range credits {
		creditByID[c.ID()] = c
	}
	d := supplier.Data()
	out := dto.SettlementResult{
		Supplier:    dto.SettlementParty{ID: supplier.ID(), Code: d.Code, Name: d.Name, TaxID: d.TaxID, BranchNo: d.BranchNo, Address: d.Address, TaxType: d.TaxType},
		APAccountID: *settings.APAccountID, Invoices: make([]dto.SettledInvoice, len(lines)),
	}
	var settled []dto.SettlementLine
	var uses []dto.CreditUse
	for i, l := range lines {
		if l.CreditID != nil {
			cr := creditByID[*l.CreditID]
			if err := cr.Use(supplier.ID(), l.Amount); err != nil {
				return dto.SettlementResult{}, err
			}
			st := cr.State()
			out.Invoices[i] = dto.SettledInvoice{ID: vo.InvoiceID(st.ID), Credit: true, DocumentNo: st.SourceNo, Net: l.Amount, Gross: l.Amount}
			uses = append(uses, dto.CreditUse{CreditID: st.ID, Amount: l.Amount})
			continue
		}
		inv, ok := byID[l.InvoiceID]
		if !ok {
			return dto.SettlementResult{}, fmt.Errorf("%w: line %d", domain.ErrInvoiceNotFound, i+1)
		}
		if err := inv.Pay(supplier.ID(), l.Amount); err != nil {
			return dto.SettlementResult{}, err
		}
		st := inv.State()
		out.Invoices[i] = dto.SettledInvoice{ID: inv.ID(), DocumentNo: st.Posting.DocumentNo, SupplierInvoiceNo: st.SupplierInvoiceNo,
			Net: st.Totals.Net, Gross: st.Totals.Gross}
		settled = append(settled, l)
	}
	if err := uc.invoices.SavePaid(ctx, invoices); err != nil {
		return dto.SettlementResult{}, err
	}
	if err := uc.credits.SaveState(ctx, credits); err != nil {
		return dto.SettlementResult{}, err
	}
	if err := uc.credits.CreateUses(ctx, companyID, doc, uses); err != nil {
		return dto.SettlementResult{}, err
	}
	if doc.Excess.IsPositive() {
		cr, err := entities.NewCredit(entities.CreditState{CompanyID: companyID, SupplierID: supplier.ID(), Source: entities.CreditFromPayment,
			SourceID: doc.ID, SourceNo: doc.No, Date: doc.Date, Amount: doc.Excess})
		if err != nil {
			return dto.SettlementResult{}, err
		}
		if err := uc.credits.Create(ctx, cr); err != nil {
			return dto.SettlementResult{}, err
		}
	}
	return out, uc.settlements.Create(ctx, companyID, doc, settled)
}

// Unsettle: คืนยอดค้างให้ใบแจ้งหนี้ + เครดิตที่ใช้ / ที่สร้างจากเอกสารนี้ (ยกเลิกใบจ่าย / ใบรับของ finance) — ไม่พบรายการ = ไม่ทำอะไร
func (uc *SettlementUseCases) Unsettle(ctx context.Context, companyID vo.CompanyID, documentID uuid.UUID) error {
	if err := unsettleCredits(ctx, uc.credits, companyID, documentID); err != nil {
		return err
	}
	lines, err := uc.settlements.LockDocument(ctx, companyID, documentID)
	if err != nil || len(lines) == 0 {
		return err
	}
	ids := make([]vo.InvoiceID, len(lines))
	amounts := make(map[vo.InvoiceID]vo.Money, len(lines))
	for i, l := range lines {
		ids[i] = l.InvoiceID
		amounts[l.InvoiceID] = amounts[l.InvoiceID].Add(l.Amount)
	}
	invoices, err := uc.invoices.LockForSettlement(ctx, companyID, ids)
	if err != nil {
		return err
	}
	for _, inv := range invoices {
		inv.Unpay(amounts[inv.ID()])
	}
	if err := uc.invoices.SavePaid(ctx, invoices); err != nil {
		return err
	}
	return uc.settlements.Cancel(ctx, companyID, documentID)
}

// unsettleCredits: ยกเลิกเครดิตที่เอกสารนี้สร้าง (ถูกใช้แล้ว = ErrCreditUsed) + คืนเครดิตที่เอกสารนี้ใช้
func unsettleCredits(ctx context.Context, credits repositories.CreditRepository, companyID vo.CompanyID, documentID uuid.UUID) error {
	created, err := credits.LockBySource(ctx, companyID, documentID)
	if err != nil {
		return err
	}
	for _, c := range created {
		if err := c.Cancel(); err != nil {
			return err
		}
	}
	if err := credits.SaveState(ctx, created); err != nil {
		return err
	}
	uses, err := credits.LockUses(ctx, companyID, documentID)
	if err != nil || len(uses) == 0 {
		return err
	}
	ids := make([]vo.CreditID, 0, len(uses))
	amounts := map[vo.CreditID]vo.Money{}
	for _, u := range uses {
		if _, ok := amounts[u.CreditID]; !ok {
			ids = append(ids, u.CreditID)
		}
		amounts[u.CreditID] = amounts[u.CreditID].Add(u.Amount)
	}
	used, err := credits.LockByIDs(ctx, companyID, ids)
	if err != nil {
		return err
	}
	for _, c := range used {
		c.Unuse(amounts[c.ID()])
	}
	if err := credits.SaveState(ctx, used); err != nil {
		return err
	}
	return credits.CancelUses(ctx, companyID, documentID)
}

// Credits: เครดิตที่ยังเหลือของผู้ขาย (หน้าจ่ายเงิน / รับเงินคืนของ finance)
func (uc *SettlementUseCases) Credits(ctx context.Context, companyID vo.CompanyID, supplierID vo.SupplierID) ([]dto.OpenCredit, error) {
	return uc.credits.Open(ctx, companyID, &supplierID)
}

// Open: ใบแจ้งหนี้ค้างจ่ายของผู้ขาย (หน้าจ่ายเงินของ finance)
func (uc *SettlementUseCases) Open(ctx context.Context, companyID vo.CompanyID, supplierID vo.SupplierID) ([]dto.OpenInvoice, error) {
	return uc.invoices.Open(ctx, companyID, supplierID)
}

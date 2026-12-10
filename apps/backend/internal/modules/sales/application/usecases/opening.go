package usecases

import (
	"context"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/sales/application/dto"
	"apexis/backend/internal/modules/sales/application/ports"
	"apexis/backend/internal/modules/sales/domain/entities"
	domain "apexis/backend/internal/modules/sales/domain/errors"
	"apexis/backend/internal/modules/sales/domain/services"
	vo "apexis/backend/internal/modules/sales/domain/value_objects"
	"apexis/backend/internal/platform/numeric"
)

// MaxOpeningImport: จำนวนใบสูงสุดต่อการนำเข้าหนึ่งครั้ง (ทรานแซกชันเดียว)
const MaxOpeningImport = 500

// CreateOpening ลูกหนี้ยกมาหนึ่งใบ: Dr ลูกหนี้ / Cr บัญชีคู่ — รับชำระที่ finance เหมือนใบแจ้งหนี้ทั่วไป
func (uc *InvoiceUseCases) CreateOpening(ctx context.Context, in dto.Create[dto.OpeningInput]) (dto.Invoice, error) {
	var id vo.InvoiceID
	err := uc.writeWith(ctx, in.Actor, vo.PermInvoicePost, func(ctx context.Context, s ports.CompanySettings) error {
		settings, err := openingSettings(ctx, uc, in.CompanyID)
		if err != nil {
			return err
		}
		ref, err := uc.createOpening(ctx, in.Actor, s, settings, in.Data)
		id = ref.ID
		return err
	})
	if err != nil {
		return dto.Invoice{}, err
	}
	return uc.get(ctx, in.CompanyID, id)
}

// ImportOpenings ลูกหนี้ยกมาหลายใบ (ไม่เกิน MaxOpeningImport) — ใบใดผิด = ไม่บันทึกทั้งชุด (ข้อความบอกลำดับที่ผิด)
func (uc *InvoiceUseCases) ImportOpenings(ctx context.Context, in dto.Create[dto.OpeningImportInput]) ([]dto.DocumentRef, error) {
	items := in.Data.Items
	if len(items) == 0 || len(items) > MaxOpeningImport {
		return nil, fmt.Errorf("%w: 1-%d items", domain.ErrInvalidLine, MaxOpeningImport)
	}
	out := make([]dto.DocumentRef, 0, len(items))
	err := uc.writeWith(ctx, in.Actor, vo.PermInvoicePost, func(ctx context.Context, s ports.CompanySettings) error {
		settings, err := openingSettings(ctx, uc, in.CompanyID)
		if err != nil {
			return err
		}
		var codes []string
		for _, item := range items {
			if item.CustomerCode != "" {
				codes = append(codes, item.CustomerCode)
			}
		}
		byCode, err := uc.customers.IDsByCode(ctx, in.CompanyID, codes)
		if err != nil {
			return err
		}
		for n, item := range items {
			if item.CustomerCode != "" {
				cid, ok := byCode[strings.ToUpper(strings.TrimSpace(item.CustomerCode))]
				if !ok {
					return fmt.Errorf("item %d: %w: %s", n+1, domain.ErrCustomerNotFound, item.CustomerCode)
				}
				item.CustomerID = cid
			}
			item.OffsetAccountID = in.Data.OffsetAccountID
			ref, err := uc.createOpening(ctx, in.Actor, s, settings, item)
			if err != nil {
				return fmt.Errorf("item %d: %w", n+1, err)
			}
			out = append(out, ref)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func openingSettings(ctx context.Context, uc *InvoiceUseCases, companyID vo.CompanyID) (entities.Settings, error) {
	settings, err := uc.settings.Get(ctx, companyID)
	if err != nil {
		return settings, err
	}
	return settings, settings.Require("journal_id", "ar_account_id")
}

// createOpening: ลูกค้า (active) -> ยอด -> งวดเปิด -> เลขที่ -> ลงบัญชี -> บันทึก (ใน transaction ของผู้เรียก)
func (uc *InvoiceUseCases) createOpening(ctx context.Context, a dto.Actor, s ports.CompanySettings, settings entities.Settings, d dto.OpeningInput) (dto.DocumentRef, error) {
	c, err := uc.customers.FindByID(ctx, a.CompanyID, d.CustomerID)
	if err != nil {
		return dto.DocumentRef{}, err
	}
	if err := c.EnsureActive(); err != nil {
		return dto.DocumentRef{}, err
	}
	if !numeric.FitsScale(d.Amount, s.AmountDecimals) || !numeric.FitsScale(d.UndueVat, s.AmountDecimals) {
		return dto.DocumentRef{}, fmt.Errorf("%w: at most %d decimal places", domain.ErrInvalidAmount, s.AmountDecimals)
	}
	period, err := uc.openPeriod(ctx, a.CompanyID, d.Date)
	if err != nil {
		return dto.DocumentRef{}, err
	}
	billTo, err := uc.billTo(ctx, a.CompanyID, d.CustomerID, "")
	if err != nil {
		return dto.DocumentRef{}, err
	}
	no, err := uc.number(ctx, a.CompanyID, vo.DocOpening, d.Date, period.FiscalYear)
	if err != nil {
		return dto.DocumentRef{}, err
	}
	vat := services.VatTerms{Rate: decimal.Zero}
	if d.UndueVat.IsPositive() {
		vat = services.VatTerms{Registered: true, Rate: settings.VatRate, Inclusive: true}
	}
	inv, err := entities.NewInvoice(entities.InvoiceState{
		CompanyID: a.CompanyID, Kind: vo.KindOpening, CustomerID: d.CustomerID, BillTo: billTo, Date: d.Date, DueDate: d.DueDate,
		Reference: d.Reference, Description: d.Description, Vat: vat, Stock: entities.Stock{System: vo.Periodic},
		Totals:  services.Amounts{Net: d.Amount.Sub(d.UndueVat), Vat: d.UndueVat, Gross: d.Amount},
		Posting: entities.Posting{DocumentNo: no, FiscalYear: period.FiscalYear, PeriodID: period.ID, By: a.UserID, At: uc.now()},
	}, 0)
	if err != nil {
		return dto.DocumentRef{}, err
	}
	desc := "Opening receivable " + no
	if d.Reference != "" {
		desc += " / " + d.Reference
	}
	lines := inv.Journal(entities.JournalAccounts{AR: *settings.ARAccountID, Opening: d.OffsetAccountID})
	entryID, entryNo, err := uc.post(ctx, a, *settings.JournalID, d.Date, desc, no, lines)
	if err != nil {
		return dto.DocumentRef{}, err
	}
	if entryID != nil {
		inv.SetEntry(*entryID, entryNo)
	}
	if err := uc.invoices.Create(ctx, inv); err != nil {
		return dto.DocumentRef{}, err
	}
	return dto.DocumentRef{ID: inv.ID(), DocumentNo: no}, nil
}

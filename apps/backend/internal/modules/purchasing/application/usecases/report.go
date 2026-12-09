package usecases

import (
	"apexis/backend/internal/platform/dashperiod"
	"context"
	"time"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/purchasing/application/dto"
	"apexis/backend/internal/modules/purchasing/application/ports/repositories"
	vo "apexis/backend/internal/modules/purchasing/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// ReportUseCases: รายงานจัดซื้อ (ใช้ร่วมกับ GET /reports?book=)
type ReportUseCases struct {
	base
	reports repositories.ReportRepository
}

// Outstanding: บรรทัดใบสั่งซื้อที่ยังรับหรือแจ้งหนี้ไม่ครบ
func (uc *ReportUseCases) Outstanding(ctx context.Context, in dto.List[dto.OutstandingFilter]) (listing.Result[dto.OutstandingRow], error) {
	return read(ctx, uc.base, in.Actor, vo.PermReportRead, func() (listing.Result[dto.OutstandingRow], error) {
		res, err := uc.reports.Outstanding(ctx, in.CompanyID, in.Filter)
		if err != nil {
			return res, err
		}
		refs := make([]*dto.Ref, len(res.Items))
		for i := range res.Items {
			refs[i] = &res.Items[i].Item
		}
		return res, uc.itemRefs(ctx, in.CompanyID, refs)
	})
}

// Aging: อายุเจ้าหนี้ ณ วันที่
// Dashboard: ภาพรวมแอปจัดซื้อ — สิทธิ์เดียวกับรายงาน (purchasing.report:read), อ่านอย่างเดียว ไม่ใช้ transaction
func (uc *ReportUseCases) Dashboard(ctx context.Context, in dto.List[dashperiod.Period]) (dto.Dashboard, error) {
	return read(ctx, uc.base, in.Actor, vo.PermReportRead, func() (dto.Dashboard, error) {
		return uc.reports.Dashboard(ctx, in.CompanyID, in.Filter)
	})
}

// InputVat: รายงานภาษีซื้อ (ใบแจ้งหนี้ผู้ขาย + ใบลดหนี้ติดลบ) ตามวันที่ลงบัญชี
func (uc *ReportUseCases) InputVat(ctx context.Context, in dto.List[dto.InputVatFilter]) (dto.InputVat, error) {
	return read(ctx, uc.base, in.Actor, vo.PermReportRead, func() (dto.InputVat, error) {
		rows, t, err := uc.reports.InputVat(ctx, in.CompanyID, in.Filter)
		return dto.InputVat{Start: in.Filter.Start, End: in.Filter.End, Rows: rows, TotalBase: t.Base, TotalTax: t.Tax}, err
	})
}

// UndueInputVat: ภาษีซื้อยังไม่ถึงกำหนด ณ วันที่ (ซื้อบริการที่ยังรอใบกำกับภาษีจากผู้ขาย)
func (uc *ReportUseCases) UndueInputVat(ctx context.Context, in dto.List[dto.UndueInputVatFilter]) (dto.UndueInputVat, error) {
	return read(ctx, uc.base, in.Actor, vo.PermReportRead, func() (dto.UndueInputVat, error) {
		rows, t, err := uc.reports.UndueInputVat(ctx, in.CompanyID, in.Filter)
		return dto.UndueInputVat{End: in.Filter.End, Rows: rows, Totals: t}, err
	})
}

// VatTotals: ยอดรวมภาษีซื้อของช่วงวันที่ — ไม่ตรวจสิทธิ์ (finance เรียกหลังตรวจ finance.report:read แล้ว)
func (uc *ReportUseCases) VatTotals(ctx context.Context, companyID vo.CompanyID, start, end time.Time) (dto.VatTotals, error) {
	return uc.reports.VatTotals(ctx, companyID, start, end)
}

// OnOrder: จำนวนค้างรับของใบสั่งซื้อที่อนุมัติแล้ว ต่อสินค้า — ไม่ตรวจสิทธิ์ (inventory ตรวจ inventory.report:read แล้ว)
func (uc *ReportUseCases) OnOrder(ctx context.Context, companyID vo.CompanyID, itemIDs []vo.ItemID) (map[vo.ItemID]decimal.Decimal, error) {
	if len(itemIDs) == 0 {
		return map[vo.ItemID]decimal.Decimal{}, nil
	}
	return uc.reports.OnOrder(ctx, companyID, itemIDs)
}

// VatRowsLimit: จำนวนแถวสูงสุดของรายงานภาษีซื้อ 1 เดือนที่ finance พิมพ์ประกอบ ภ.พ.30 (ไม่แบ่งหน้า)
const VatRowsLimit = 20000

// VatRows: แถวภาษีซื้อของช่วงวันที่ (ชุดเดียวกับ book=input-vat เรียงวันที่ / เลขที่) — ไม่ตรวจสิทธิ์ (finance ตรวจแล้ว)
func (uc *ReportUseCases) VatRows(ctx context.Context, companyID vo.CompanyID, start, end time.Time) ([]dto.InputVatRow, error) {
	res, _, err := uc.reports.InputVat(ctx, companyID, dto.InputVatFilter{Start: start, End: end, Sort: dto.DefaultInputVatSort,
		Page: listing.Page{Number: 1, Size: VatRowsLimit}})
	return res.Items, err
}

func (uc *ReportUseCases) Aging(ctx context.Context, in dto.List[dto.AgingFilter]) (dto.Aging, error) {
	return read(ctx, uc.base, in.Actor, vo.PermReportRead, func() (dto.Aging, error) {
		rows, totals, err := uc.reports.Aging(ctx, in.CompanyID, in.Filter)
		return dto.Aging{AsOf: in.Filter.AsOf, Rows: rows, Totals: totals}, err
	})
}

// EntryDocuments: เอกสารซื้อของรายการบัญชีที่ขอ + รหัส / ชื่อสินค้า (1 query + สินค้า 1 query)
// ไม่ตรวจสิทธิ์ — module ที่เรียก (ทรัพย์สินถาวร) ตรวจสิทธิ์ของตัวเองแล้ว
func (uc *ReportUseCases) EntryDocuments(ctx context.Context, companyID vo.CompanyID, entryIDs []vo.EntryID) ([]dto.EntryDocument, error) {
	docs, err := uc.reports.EntryDocuments(ctx, companyID, entryIDs)
	if err != nil || len(docs) == 0 {
		return docs, err
	}
	var refs []*dto.Ref
	for i := range docs {
		for j := range docs[i].Items {
			refs = append(refs, &docs[i].Items[j].Item)
		}
	}
	return docs, uc.itemRefs(ctx, companyID, refs)
}

package usecases

import (
	"context"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/inventory/application/dto"
	"apexis/backend/internal/modules/inventory/application/ports"
	"apexis/backend/internal/modules/inventory/domain/entities"
	domain "apexis/backend/internal/modules/inventory/domain/errors"
	vo "apexis/backend/internal/modules/inventory/domain/value_objects"
)

// ImportOpening นำเข้าสินค้ายกมา (ไม่เกิน entities.MaxOpeningImport รายการ) แล้วผ่านเอกสารทันที — หนึ่งใบต่อคลัง
//
// ทั้งชุดอยู่ใน transaction เดียว: รายการใดผิด = ไม่บันทึกเลย และข้อความ error ขึ้นต้นด้วย "item N: "
// (N = ลำดับรายการเริ่มที่ 1) เพื่อให้หน้าจอชี้แถวของไฟล์ที่ผิดได้
// สินค้ายกมาไม่ลงบัญชี (ยอดบัญชีสินค้าคงเหลือยกมามาจากงบทดลองยกมาของ ledger)
// สิทธิ์: เหมือนสร้างแล้วผ่านเอกสาร (document:manage + document:post)
func (uc *DocumentUseCases) ImportOpening(ctx context.Context, in dto.Create[dto.OpeningImport]) ([]dto.DocumentSummary, error) {
	items := in.Data.Items
	if len(items) == 0 || len(items) > entities.MaxOpeningImport {
		return nil, fmt.Errorf("%w: an opening import must have 1 to %d items", domain.ErrInvalidLine, entities.MaxOpeningImport)
	}
	var out []dto.DocumentSummary
	err := uc.writeWith(ctx, in.Actor, vo.PermDocumentManage, func(ctx context.Context, s ports.CompanySettings) error {
		if err := uc.authorize(ctx, in.Actor, vo.PermDocumentPost); err != nil {
			return err
		}
		lines, whs, err := uc.resolveOpening(ctx, in.CompanyID, items)
		if err != nil {
			return err
		}
		docs, err := entities.NewOpeningDocuments(in.CompanyID, in.UserID, in.Data.Date, in.Data.Description, lines, s.QuantityDecimals)
		if err != nil {
			return err
		}
		out = make([]dto.DocumentSummary, 0, len(docs))
		for _, d := range docs {
			if err := uc.docs.Create(ctx, d); err != nil {
				return err
			}
			if err := uc.post(ctx, in.Actor, s, d); err != nil {
				return err
			}
			out = append(out, openingSummary(d, whs[d.Data().WarehouseID]))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// resolveOpening: รหัสสินค้า / คลัง -> id (สองครั้งต่อการนำเข้า ไม่ว่ากี่รายการ)
// สินค้าต้องเป็นชนิด stock ที่ active, คลังต้อง active
func (uc *DocumentUseCases) resolveOpening(ctx context.Context, companyID vo.CompanyID, items []dto.OpeningImportItem) ([]entities.OpeningItem, map[vo.WarehouseID]*entities.Warehouse, error) {
	itemCodes := make([]string, 0, len(items))
	whCodes := make([]string, 0, len(items))
	for _, it := range items {
		itemCodes = append(itemCodes, it.ItemCode)
		whCodes = append(whCodes, it.WarehouseCode)
	}
	foundItems, err := uc.items.FindByCodes(ctx, companyID, unique(itemCodes))
	if err != nil {
		return nil, nil, err
	}
	foundWhs, err := uc.warehouses.FindByCodes(ctx, companyID, unique(whCodes))
	if err != nil {
		return nil, nil, err
	}
	itemByCode := make(map[string]*entities.Item, len(foundItems))
	for _, i := range foundItems {
		itemByCode[i.Data().Code] = i
	}
	whByCode := make(map[string]*entities.Warehouse, len(foundWhs))
	byID := make(map[vo.WarehouseID]*entities.Warehouse, len(foundWhs))
	for _, w := range foundWhs {
		whByCode[w.Data().Code] = w
		byID[w.ID()] = w
	}
	out := make([]entities.OpeningItem, len(items))
	for n, it := range items {
		i, ok := itemByCode[codeKey(it.ItemCode)]
		switch {
		case !ok:
			return nil, nil, fmt.Errorf("item %d: %w: %s", n+1, domain.ErrItemNotFound, it.ItemCode)
		case !i.IsStockable():
			return nil, nil, fmt.Errorf("item %d: %w: %s", n+1, domain.ErrItemNotStocked, i.Data().Code)
		}
		w, ok := whByCode[codeKey(it.WarehouseCode)]
		switch {
		case !ok:
			return nil, nil, fmt.Errorf("item %d: %w: %s", n+1, domain.ErrWarehouseNotFound, it.WarehouseCode)
		case !w.IsActive():
			return nil, nil, fmt.Errorf("item %d: %w: %s", n+1, domain.ErrWarehouseInactive, w.Data().Code)
		}
		out[n] = entities.OpeningItem{ItemID: i.ID(), WarehouseID: w.ID(), Quantity: it.Quantity, UnitCost: it.UnitCost}
	}
	return out, byID, nil
}

// codeKey: รหัสเก็บเป็นตัวพิมพ์ใหญ่เสมอ — เทียบรหัสขาเข้าแบบไม่สนตัวพิมพ์
func codeKey(raw string) string { return strings.ToUpper(strings.TrimSpace(raw)) }

func unique(codes []string) []string {
	seen := make(map[string]bool, len(codes))
	out := make([]string, 0, len(codes))
	for _, c := range codes {
		if k := codeKey(c); k != "" && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// openingSummary: สรุปเอกสารที่ผ่านแล้วจากข้อมูลที่มีในมือ (ไม่ต้อง query ซ้ำ)
func openingSummary(d *entities.Document, w *entities.Warehouse) dto.DocumentSummary {
	st := d.State()
	total := decimal.Zero
	for _, l := range st.Data.Lines {
		total = total.Add(l.Value)
	}
	out := dto.DocumentSummary{
		ID: st.ID.String(), Type: string(st.Data.Type), Date: st.Data.Date, Description: st.Data.Description,
		Status: string(st.Status), TotalValue: total,
	}
	if w != nil {
		out.Warehouse = dto.Ref{ID: w.ID().String(), Code: w.Data().Code, Name: w.Data().Name}
	}
	if p := st.Posting; p != nil {
		at := p.At
		out.DocumentNo, out.PostedAt = p.DocumentNo, &at
	}
	return out
}

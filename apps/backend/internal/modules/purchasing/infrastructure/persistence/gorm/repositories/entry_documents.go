package repositories

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/purchasing/application/dto"
	vo "apexis/backend/internal/modules/purchasing/domain/value_objects"
	"apexis/backend/internal/platform/database"
)

// EntryDocuments — 1 query (UNION ALL ใบรับสินค้า + ใบแจ้งหนี้ / ซื้อบริการ ที่ยังไม่ยกเลิก): เอกสารที่ลงรายการบัญชีที่ขอ
// พร้อมบรรทัดที่ลงเดบิตบัญชีของสินค้า — ใบรับ: บัญชีของบรรทัด × มูลค่ารับ; ใบแจ้งหนี้: variance_account_id × (net − cleared)
// ใบแจ้งหนี้ที่ไม่มีบรรทัดแบบนั้นยังคืนหัวเอกสาร (บรรทัดว่าง) เพื่อแสดงที่มา
func (r *ReportRepository) EntryDocuments(ctx context.Context, companyID vo.CompanyID, entryIDs []vo.EntryID) ([]dto.EntryDocument, error) {
	if len(entryIDs) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, len(entryIDs))
	for i, id := range entryIDs {
		ids[i] = uuidOf(id)
	}
	co := uuidOf(companyID)
	var rows []struct {
		EntryID      uuid.UUID
		Type         string
		ID           uuid.UUID
		DocumentNo   string
		SupplierID   uuid.UUID
		SupplierCode string
		SupplierName string
		LineNo       int
		AccountID    *uuid.UUID
		ItemID       *uuid.UUID
		Description  string
		Quantity     decimal.Decimal
		Amount       decimal.Decimal
	}
	err := database.Conn(ctx, r.db).Raw(`
		SELECT d.entry_id, d.type, d.id, d.document_no, s.id AS supplier_id, s.code AS supplier_code, s.name AS supplier_name,
			l.line_no, l.account_id, l.item_id, COALESCE(ol.description, '') AS description, COALESCE(l.quantity, 0) AS quantity, COALESCE(l.amount, 0) AS amount
		FROM (
			SELECT r.entry_id, 'goods_receipt' AS type, r.id, r.document_no, r.supplier_id, r.order_id FROM purchasing_receipts r
			WHERE r.company_id = ? AND r.status = 'posted' AND r.entry_id IN ?
			UNION ALL
			SELECT i.entry_id, CASE i.kind WHEN 'service' THEN 'service_invoice' ELSE 'supplier_invoice' END, i.id, i.document_no, i.supplier_id, i.order_id
			FROM purchasing_invoices i
			WHERE i.company_id = ? AND i.status = 'posted' AND i.kind <> 'opening' AND i.entry_id IN ?
		) d
		JOIN purchasing_suppliers s ON s.id = d.supplier_id
		LEFT JOIN (
			SELECT rl.receipt_id AS doc_id, rl.line_no, rl.order_line_no, rl.account_id, rl.item_id, rl.quantity, rl.value AS amount
			FROM purchasing_receipt_lines rl WHERE rl.value > 0
			UNION ALL
			SELECT il.invoice_id, il.line_no, il.order_line_no, il.variance_account_id, il.item_id, il.quantity, il.net - il.cleared
			FROM purchasing_invoice_lines il WHERE il.variance_account_id IS NOT NULL AND il.net - il.cleared > 0
		) l ON l.doc_id = d.id
		LEFT JOIN purchasing_order_lines ol ON ol.order_id = d.order_id AND ol.line_no = l.order_line_no
		ORDER BY d.entry_id, d.type, l.line_no`, co, ids, co, ids).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	var out []dto.EntryDocument
	for _, x := range rows {
		if n := len(out); n == 0 || out[n-1].ID != x.ID.String() {
			out = append(out, dto.EntryDocument{EntryID: vo.EntryID(x.EntryID), Type: x.Type, ID: x.ID.String(), DocumentNo: x.DocumentNo,
				Supplier: dto.Ref{ID: x.SupplierID.String(), Code: x.SupplierCode, Name: x.SupplierName}, Items: []dto.EntryItem{}})
		}
		if x.AccountID != nil && x.ItemID != nil {
			d := &out[len(out)-1]
			d.Items = append(d.Items, dto.EntryItem{AccountID: vo.AccountID(*x.AccountID), Item: dto.Ref{ID: x.ItemID.String()},
				Description: x.Description, Quantity: x.Quantity, Amount: x.Amount})
		}
	}
	return out, nil
}

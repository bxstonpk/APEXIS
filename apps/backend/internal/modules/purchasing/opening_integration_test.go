package purchasing_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"apexis/backend/internal/platform/integration"
)

// TestOpeningPayables: เจ้าหนี้ยกมา ณ วันเริ่มใช้ระบบ — Dr บัญชีคู่ / Cr เจ้าหนี้, อายุเจ้าหนี้นับจากวันครบกำหนดเดิม,
// จ่ายชำระผ่าน finance (OpenPayables / SettlePayables), ภาษีซื้อยังไม่ถึงกำหนด -> บันทึกใบกำกับภายหลัง,
// นำเข้าหลายใบ (ผิดหนึ่ง = ไม่บันทึกทั้งชุด, ระบุผู้ขายด้วยรหัสได้), ยกเลิก และไม่ใช่ยอดซื้อ / ภาษีซื้อของงวด
func TestOpeningPayables(t *testing.T) {
	a := setup(t)
	owner := a.user("owner@example.com")
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": "op", "name": "Opening Co", "business_type": "service"}), 201, "company").id()
	base := "/api/v1/companies/" + company
	a.expect(a.do("POST", base+"/fiscal-years", owner, obj{"year": 2026, "start_date": "2026-01-01"}), 201, "FY2026")

	account := func(code, typ string) string {
		t.Helper()
		return a.expect(a.do("POST", base+"/accounts", owner, obj{"code": code, "name": code, "type": typ}), 201, "account "+code).id()
	}
	vatAcc, undueAcc, apAcc, offset := account("1160", "asset"), account("1170", "asset"), account("2100", "liability"), account("3302", "equity")
	jv := a.expect(a.do("POST", base+"/journals", owner, obj{"code": "PJ", "name": "สมุดรายวันซื้อ"}), 201, "journal").id()
	a.expect(a.do("PUT", base+"/purchasing-settings", owner, obj{"vat_rate": "7", "journal_id": jv, "ap_account_id": apAcc,
		"input_vat_account_id": vatAcc, "undue_input_vat_account_id": undueAcc}), 200, "settings")
	sup := a.expect(a.do("POST", base+"/suppliers", owner, obj{"code": "V-01", "name": "V", "tax_id": "0105551234567", "vat_registered": true, "tax_type": "juristic"}), 201, "supplier").id()
	idle := a.expect(a.do("POST", base+"/suppliers", owner, obj{"code": "X", "name": "X", "tax_id": "0105551234568", "vat_registered": false, "tax_type": "juristic", "status": "inactive"}), 201, "inactive supplier").id()

	tb := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, r := range objs(a.expect(a.do("GET", base+"/reports?book=trial-balance&start_date=2026-01-01&end_date=2026-12-31", owner, nil), 200, "TB").data()["rows"]) {
			out[r["account"].(obj)["code"].(string)] = r["closing_balance"].(string)
		}
		return out
	}
	book := func(q string) obj {
		t.Helper()
		return a.expect(a.do("GET", base+"/reports?book="+q, owner, nil), 200, q).data()
	}
	listTotal := func() int {
		t.Helper()
		return a.expect(a.do("GET", base+"/purchase-openings", owner, nil), 200, "list").total()
	}
	opening := func(body obj) resp { return a.do("POST", base+"/purchase-openings", owner, body) }
	body := func(kv ...any) obj {
		b := obj{"supplier_id": sup, "supplier_invoice_no": "S-OLD-1", "date": "2026-01-01", "due_date": "2025-11-30", "amount": "100", "offset_account_id": offset}
		for i := 0; i < len(kv); i += 2 {
			if kv[i+1] == nil {
				delete(b, kv[i].(string))
			} else {
				b[kv[i].(string)] = kv[i+1]
			}
		}
		return b
	}

	// ---------- ตรวจข้อมูล ----------
	a.expect(opening(body("offset_account_id", nil)), 400, "missing offset account")
	a.expect(opening(body("due_date", nil)), 400, "missing due date")
	a.expect(opening(body("supplier_invoice_no", nil)), 400, "missing supplier invoice no")
	a.expect(opening(body("amount", "0")), 400, "zero amount")
	a.expect(opening(body("undue_vat", "100")), 400, "undue vat = amount")
	a.expect(opening(body("date", "2025-12-31")), 422, "no fiscal period")
	a.expect(opening(body("supplier_id", idle)), 422, "inactive supplier")

	// ---------- AP1: ใบซื้อบริการเดิม ค้าง 5,350 (ภาษีซื้อยังไม่ถึงกำหนด 350) เกินกำหนดตั้งแต่ 30 พ.ย. 68 ----------
	ap1 := a.expect(opening(body("amount", "5350", "undue_vat", "350")), 201, "AP1").data()
	ap1ID := ap1["id"].(string)
	if ap1["document_no"] != "AP2026-000001" || ap1["kind"] != "opening" || ap1["due_date"] != "2025-11-30" || ap1["outstanding"] != "5350" ||
		ap1["vat_status"] != "undue" || ap1["vat_undue"] != "350" || ap1["totals"].(obj)["gross"] != "5350" {
		t.Fatalf("AP1 = %v", ap1)
	}
	a.expect(opening(body("amount", "1")), 409, "duplicate supplier invoice no")
	if c := tb(); c["3302"] != "5350" || c["2100"] != "-5350" || c["1170"] != "" {
		t.Fatalf("TB after AP1 = %v", c)
	}
	if r := book("ap-aging&end_date=2026-01-31"); r["totals"].(obj)["days_61_90"] != "5350" || r["totals"].(obj)["total"] != "5350" {
		t.Fatalf("aging = %v", r)
	}
	if r := book("undue-input-vat&end_date=2026-01-31"); r["totals"].(obj)["vat_undue"] != "350" || objs(r["rows"])[0]["kind"] != "opening" {
		t.Fatalf("undue report = %v", r)
	}
	if r := book("input-vat&start_date=2026-01-01&end_date=2026-01-31"); len(objs(r["rows"])) != 0 {
		t.Fatalf("opening must not be input VAT of the period: %v", r)
	}
	d := a.expect(a.do("GET", base+"/dashboards/purchasing?start_date=2026-01-01&end_date=2026-01-31", owner, nil), 200, "dashboard").data()
	if d["purchases"].(obj)["current"] != "0" || d["invoice_count"].(float64) != 0 || d["payables"].(obj)["outstanding"] != "5350" {
		t.Fatalf("dashboard = %v", d)
	}
	// ใบลดหนี้อ้างเจ้าหนี้ยกมาไม่ได้ (ไม่มีบรรทัดสินค้า)
	if r := a.do("POST", base+"/supplier-credit-notes", owner, obj{"invoice_id": ap1ID, "date": "2026-01-05", "reason": "x",
		"lines": []obj{{"invoice_line_no": 1, "quantity": "1"}}}); r.status < 400 {
		t.Fatalf("credit note on opening = %d %v", r.status, r.body)
	}

	// ---------- จ่ายเต็มที่ finance: ใบค้างจ่ายของผู้ขายรวมเจ้าหนี้ยกมา -> ตัดยอด ----------
	open, err := a.pur.OpenPayables(context.Background(), uuid.MustParse(company), uuid.MustParse(sup))
	if err != nil || len(open) != 1 || open[0].Kind != "opening" || open[0].DocumentNo != "AP2026-000001" || !open[0].Outstanding.Equal(decimal.NewFromInt(5350)) {
		t.Fatalf("open payables = %v, %v", open, err)
	}
	if _, err := a.pur.SettlePayables(context.Background(), uuid.MustParse(company), uuid.MustParse(sup),
		integration.SettlementDoc{DocumentID: uuid.New(), DocumentNo: "PV2026-000001", Date: time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC)},
		[]integration.Settlement{{InvoiceID: uuid.MustParse(ap1ID), Amount: decimal.NewFromInt(5350)}}); err != nil {
		t.Fatalf("pay AP1: %v", err)
	}
	if r := a.expect(a.do("GET", base+"/purchase-openings/"+ap1ID, owner, nil), 200, "AP1 after").data(); r["outstanding"] != "0" {
		t.Fatalf("AP1 after payment = %v", r)
	}
	if r := book("ap-aging&end_date=2026-01-31"); len(objs(r["rows"])) != 0 {
		t.Fatalf("aging after payment = %v", r)
	}
	// ได้รับใบกำกับภาษีเดิม: Dr ภาษีซื้อ / Cr ภาษีซื้อยังไม่ถึงกำหนด -> ภาษีซื้อของงวด
	a.expect(a.do("POST", base+"/supplier-service-invoices/"+ap1ID+"/tax-invoices", owner, obj{"tax_invoice_no": "TX-OLD-1", "tax_invoice_date": "2026-01-25"}), 404, "tax invoice through service invoices")
	if r := a.expect(a.do("POST", base+"/purchase-openings/"+ap1ID+"/tax-invoices", owner, obj{"tax_invoice_no": "TX-OLD-1", "tax_invoice_date": "2026-01-25"}), 201, "AP1 tax invoice").data(); r["vat_status"] != "claimed" || r["vat_claimed"] != "350" {
		t.Fatalf("AP1 after tax invoice = %v", r)
	}
	if r := book("input-vat&start_date=2026-01-01&end_date=2026-01-31"); r["total_tax"] != "350" || r["total_base"] != "5000" || objs(r["rows"])[0]["kind"] != "opening" {
		t.Fatalf("input VAT after tax invoice = %v", r)
	}
	if c := tb(); c["1160"] != "350" || c["1170"] != "-350" {
		t.Fatalf("TB after tax invoice = %v", c)
	}

	// ---------- นำเข้าหลายใบ: ผิดหนึ่งใบ = ไม่บันทึกทั้งชุด ----------
	importOK := func(items ...obj) resp {
		return a.do("POST", base+"/purchase-openings/import", owner, obj{"offset_account_id": offset, "items": items})
	}
	item := func(no, due, amount string) obj {
		return obj{"supplier_id": sup, "supplier_invoice_no": no, "date": "2026-01-01", "due_date": due, "amount": amount}
	}
	before := listTotal()
	a.expect(importOK(item("S-OLD-2", "2026-01-15", "1000"),
		obj{"supplier_id": "00000000-0000-0000-0000-000000000001", "supplier_invoice_no": "S-OLD-9", "date": "2026-01-01", "due_date": "2026-01-15", "amount": "1"}), 404, "import with unknown supplier")
	a.expect(importOK(item("S-OLD-2", "2026-01-15", "1000"),
		obj{"supplier_code": "NOPE", "supplier_invoice_no": "S-OLD-9", "date": "2026-01-01", "due_date": "2026-01-15", "amount": "1"}), 404, "import with unknown supplier code")
	a.expect(importOK(obj{"supplier_id": sup, "supplier_invoice_no": "S-OLD-9", "date": "2026-01-01", "amount": "1"}), 400, "import item without due date")
	a.expect(importOK(obj{"supplier_invoice_no": "S-OLD-9", "date": "2026-01-01", "due_date": "2026-01-15", "amount": "1"}), 400, "import item without supplier")
	a.expect(importOK(obj{"supplier_id": sup, "supplier_code": "V-01", "supplier_invoice_no": "S-OLD-9", "date": "2026-01-01", "due_date": "2026-01-15", "amount": "1"}), 400, "import item with id and code")
	if listTotal() != before {
		t.Fatal("failed import must not create documents")
	}
	byCode := obj{"supplier_code": "v-01", "supplier_invoice_no": "S-OLD-2", "date": "2026-01-01", "due_date": "2026-02-15", "amount": "1000"}
	refs := a.expect(importOK(byCode, item("S-OLD-3", "2026-01-10", "250.5")), 201, "import").body["data"].([]any)
	if len(refs) != 2 || refs[0].(obj)["document_no"] != "AP2026-000002" || refs[1].(obj)["document_no"] != "AP2026-000003" || listTotal() != before+2 {
		t.Fatalf("import = %v", refs)
	}
	ap2, ap3 := refs[0].(obj)["id"].(string), refs[1].(obj)["id"].(string)
	if r := a.expect(a.do("GET", base+"/purchase-openings/"+ap2, owner, nil), 200, "AP2").data(); r["supplier"].(obj)["id"] != sup {
		t.Fatalf("AP2 supplier by code = %v", r["supplier"])
	}
	if r := book("ap-aging&end_date=2026-01-31"); r["totals"].(obj)["not_due"] != "1000" || r["totals"].(obj)["days_1_30"] != "250.5" {
		t.Fatalf("aging after import = %v", r)
	}

	// ยกเลิก (ยังไม่จ่าย) = กลับรายการ; จ่ายแล้วยกเลิกไม่ได้
	if c := a.expect(a.do("PATCH", base+"/purchase-openings/"+ap3, owner, obj{"status": "cancelled"}), 200, "cancel AP3").data(); c["status"] != "cancelled" {
		t.Fatalf("cancel = %v", c)
	}
	if c := tb(); c["3302"] != "6350" || c["2100"] != "-6350" {
		t.Fatalf("TB after cancel = %v", c)
	}
	a.expect(a.do("PATCH", base+"/purchase-openings/"+ap1ID, owner, obj{"status": "cancelled"}), 422, "cancel paid opening")
	// คนละชนิด: ใบซื้อบริการไม่ได้เปิดผ่าน /purchase-openings และกลับกัน
	a.expect(a.do("GET", base+"/supplier-service-invoices/"+ap2, owner, nil), 404, "opening via service invoices")
}

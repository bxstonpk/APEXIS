package sales_test

import (
	"testing"
)

// TestOpeningReceivables: ลูกหนี้ยกมา ณ วันเริ่มใช้ระบบ — Dr ลูกหนี้ / Cr บัญชีคู่, อายุลูกหนี้นับจากวันครบกำหนดเดิม,
// รับชำระที่ finance (ภาษียังไม่ถึงกำหนดของใบบริการเดิมถึงกำหนดเมื่อรับ), ใบวางบิล, นำเข้าหลายใบ (ผิดหนึ่ง = ไม่บันทึกทั้งชุด), ยกเลิก
// และไม่ใช่ยอดขาย / ภาษีขายของงวด
func TestOpeningReceivables(t *testing.T) {
	a, owner := setupApp(t, true)
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": "op", "name": "Opening Co", "business_type": "service"}), 201, "company").id()
	base := "/api/v1/companies/" + company
	a.expect(a.do("POST", base+"/fiscal-years", owner, obj{"year": 2026, "start_date": "2026-01-01"}), 201, "FY2026")
	accountID := func(code string) string {
		t.Helper()
		for _, r := range objs(a.expect(a.do("GET", base+"/accounts?q="+code, owner, nil), 200, "account "+code).body["data"]) {
			if r["code"] == code {
				return r["id"].(string)
			}
		}
		t.Fatalf("account %s not in chart", code)
		return ""
	}
	entryLines := func(id any) map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, l := range objs(a.expect(a.do("GET", base+"/journal-entries/"+id.(string), owner, nil), 200, "entry").data()["lines"]) {
			out[l["account"].(obj)["code"].(string)] = l["debit"].(string) + "/" + l["credit"].(string)
		}
		return out
	}
	book := func(q string) obj {
		t.Helper()
		return a.expect(a.do("GET", base+"/reports?book="+q, owner, nil), 200, q).data()
	}
	listTotal := func() int {
		t.Helper()
		return int(a.expect(a.do("GET", base+"/sales-openings", owner, nil), 200, "list").body["meta"].(obj)["total"].(float64))
	}
	offset := accountID("3302000000")
	cust := a.expect(a.do("POST", base+"/customers", owner, obj{"code": "C", "name": "ลูกค้า C", "tax_id": "0105551234567", "tax_type": "juristic"}), 201, "customer").id()
	cash := a.expect(a.do("POST", base+"/cash-accounts", owner, obj{"code": "CASH", "name": "เงินสด", "type": "cash", "gl_account_id": accountID("1101010100")}), 201, "cash").id()
	opening := func(body obj) resp { return a.do("POST", base+"/sales-openings", owner, body) }

	// ---------- ตรวจข้อมูล ----------
	a.expect(opening(obj{"customer_id": cust, "date": "2026-01-01", "due_date": "2025-11-30", "amount": "100"}), 400, "missing offset account")
	a.expect(opening(obj{"customer_id": cust, "date": "2026-01-01", "amount": "100", "offset_account_id": offset}), 400, "missing due date")
	a.expect(opening(obj{"customer_id": cust, "date": "2026-01-01", "due_date": "2025-11-30", "amount": "0", "offset_account_id": offset}), 400, "zero amount")
	a.expect(opening(obj{"customer_id": cust, "date": "2026-01-01", "due_date": "2025-11-30", "amount": "100", "undue_vat": "100", "offset_account_id": offset}), 400, "undue vat = amount")
	a.expect(opening(obj{"customer_id": cust, "date": "2025-12-31", "due_date": "2025-11-30", "amount": "100", "offset_account_id": offset}), 422, "no fiscal period")

	// ---------- AR1: ใบบริการเดิม ค้าง 5,350 (ภาษียังไม่ถึงกำหนด 350) เกินกำหนดตั้งแต่ 30 พ.ย. 68 ----------
	ar1 := a.expect(opening(obj{"customer_id": cust, "date": "2026-01-01", "due_date": "2025-11-30", "reference": "INV-OLD-1",
		"amount": "5350", "undue_vat": "350", "offset_account_id": offset}), 201, "AR1").data()
	if ar1["document_no"] != "AR2026-000001" || ar1["kind"] != "opening" || ar1["due_date"] != "2025-11-30" || ar1["outstanding"] != "5350" ||
		ar1["vat_status"] != "undue" || ar1["vat_undue"] != "350" {
		t.Fatalf("AR1 = %v", ar1)
	}
	if got := entryLines(ar1["entry_id"]); len(got) != 2 || got["1103010100"] != "5350/0" || got["3302000000"] != "0/5350" {
		t.Fatalf("AR1 entry = %v", got)
	}
	if r := book("ar-aging&end_date=2026-01-31"); r["totals"].(obj)["days_61_90"] != "5350" || r["totals"].(obj)["total"] != "5350" {
		t.Fatalf("aging = %v", r)
	}
	if r := book("undue-output-vat&end_date=2026-01-31"); len(objs(r["rows"])) != 1 || r["totals"].(obj)["vat_undue"] != "350" {
		t.Fatalf("undue report = %v", r)
	}
	if r := book("output-vat&start_date=2026-01-01&end_date=2026-01-31"); len(objs(r["rows"])) != 0 {
		t.Fatalf("opening must not be output VAT of the period: %v", r)
	}
	// ใบลดหนี้อ้างลูกหนี้ยกมาไม่ได้ (ไม่มีบรรทัดสินค้า)
	if r := a.do("POST", base+"/sales-credit-notes", owner, obj{"invoice_id": ar1["id"], "date": "2026-01-05", "kind": "allowance",
		"reason": "x", "lines": []obj{{"invoice_line_no": 1, "amount": "10"}}}); r.status < 400 {
		t.Fatalf("credit note on opening = %d %v", r.status, r.body)
	}

	// ---------- รับชำระเต็มที่ finance: ภาษี 350 ถึงกำหนด ----------
	rc := a.expect(a.do("POST", base+"/receipts", owner, obj{"kind": "customer", "customer_id": cust, "date": "2026-01-20",
		"lines": []obj{{"invoice_id": ar1["id"], "amount": "5350"}}, "methods": []obj{{"cash_account_id": cash, "amount": "5350"}}}), 201, "receipt").data()
	if objs(rc["vat_lines"])[0]["vat"] != "350" || objs(rc["vat_lines"])[0]["base"] != "5000" {
		t.Fatalf("receipt = %v", rc)
	}
	if r := a.expect(a.do("GET", base+"/sales-openings/"+ar1["id"].(string), owner, nil), 200, "AR1 after").data(); r["outstanding"] != "0" || r["vat_undue"] != "0" {
		t.Fatalf("AR1 after receipt = %v", r)
	}
	if r := book("output-vat&start_date=2026-01-01&end_date=2026-01-31"); r["total_tax"] != "350" || r["total_base"] != "5000" {
		t.Fatalf("output VAT after receipt = %v", r)
	}
	if r := book("ar-aging&end_date=2026-01-31"); len(objs(r["rows"])) != 0 {
		t.Fatalf("aging after receipt = %v", r)
	}

	// ---------- นำเข้าหลายใบ: ผิดหนึ่งใบ = ไม่บันทึกทั้งชุด ----------
	before := listTotal()
	a.expect(a.do("POST", base+"/sales-openings/import", owner, obj{"offset_account_id": offset, "items": []obj{
		{"customer_id": cust, "date": "2026-01-01", "due_date": "2026-01-15", "amount": "1000"},
		{"customer_id": "00000000-0000-0000-0000-000000000001", "date": "2026-01-01", "due_date": "2026-01-15", "amount": "1"},
	}}), 404, "import with unknown customer")
	a.expect(a.do("POST", base+"/sales-openings/import", owner, obj{"offset_account_id": offset, "items": []obj{
		{"customer_id": cust, "date": "2026-01-01", "amount": "1"},
	}}), 400, "import item without due date")
	if listTotal() != before {
		t.Fatal("failed import must not create documents")
	}
	refs := a.expect(a.do("POST", base+"/sales-openings/import", owner, obj{"offset_account_id": offset, "items": []obj{
		{"customer_id": cust, "date": "2026-01-01", "due_date": "2026-02-15", "reference": "INV-OLD-2", "amount": "1000"},
		{"customer_id": cust, "date": "2026-01-01", "due_date": "2026-01-10", "reference": "INV-OLD-3", "amount": "250.5"},
	}}), 201, "import").body["data"].([]any)
	if len(refs) != 2 || refs[0].(obj)["document_no"] != "AR2026-000002" || refs[1].(obj)["document_no"] != "AR2026-000003" || listTotal() != before+2 {
		t.Fatalf("import = %v", refs)
	}
	ar2, ar3 := refs[0].(obj)["id"].(string), refs[1].(obj)["id"].(string)
	// นำเข้าด้วยรหัสลูกค้า (ไม่สนตัวพิมพ์) — รหัสที่ไม่พบ = ไม่บันทึกทั้งชุด
	a.expect(a.do("POST", base+"/sales-openings/import", owner, obj{"offset_account_id": offset, "items": []obj{
		{"customer_code": "c", "date": "2026-01-01", "due_date": "2026-03-31", "amount": "10"},
		{"customer_code": "NOPE", "date": "2026-01-01", "due_date": "2026-03-31", "amount": "10"},
	}}), 404, "import with unknown code")
	a.expect(a.do("POST", base+"/sales-openings/import", owner, obj{"offset_account_id": offset, "items": []obj{
		{"date": "2026-01-01", "due_date": "2026-03-31", "amount": "10"},
	}}), 400, "import item without customer")
	byCode := a.expect(a.do("POST", base+"/sales-openings/import", owner, obj{"offset_account_id": offset, "items": []obj{
		{"customer_code": "c", "date": "2026-01-01", "due_date": "2026-03-31", "amount": "10"},
	}}), 201, "import by code").body["data"].([]any)
	if r := a.expect(a.do("GET", base+"/sales-openings/"+byCode[0].(obj)["id"].(string), owner, nil), 200, "by code").data(); r["customer"].(obj)["code"] != "C" {
		t.Fatalf("imported by code = %v", r)
	}
	a.expect(a.do("PATCH", base+"/sales-openings/"+byCode[0].(obj)["id"].(string), owner, obj{"status": "cancelled"}), 200, "cancel by-code")
	if r := book("ar-aging&end_date=2026-01-31"); r["totals"].(obj)["not_due"] != "1000" || r["totals"].(obj)["days_1_30"] != "250.5" {
		t.Fatalf("aging after import = %v", r)
	}

	// ใบวางบิลรวมลูกหนี้ยกมาได้
	a.expect(a.do("POST", base+"/billing-notes", owner, obj{"customer_id": cust, "date": "2026-01-25", "due_date": "2026-02-15",
		"invoice_ids": []string{ar2}}), 201, "billing note with opening")

	// ยกเลิก (ยังไม่รับชำระ) = กลับรายการ; รับชำระแล้วยกเลิกไม่ได้
	c := a.expect(a.do("PATCH", base+"/sales-openings/"+ar3, owner, obj{"status": "cancelled"}), 200, "cancel AR3").data()
	if c["status"] != "cancelled" {
		t.Fatalf("cancel = %v", c)
	}
	a.expect(a.do("PATCH", base+"/sales-openings/"+ar1["id"].(string), owner, obj{"status": "cancelled"}), 422, "cancel paid opening")
	// คนละชนิด: ใบขายบริการไม่ได้เปิดผ่าน /sales-openings
	a.expect(a.do("GET", base+"/service-invoices/"+ar2, owner, nil), 404, "opening via service-invoices")
}

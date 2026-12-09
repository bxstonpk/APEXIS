package sales_test

import (
	"fmt"
	"testing"
)

// กลุ่มราคา + ราคาเฉพาะลูกค้า (ช่วงวันที่) + ส่วนลดท้ายบิล: ใบเสนอราคา -> ใบสั่งขาย -> ขายสินค้า -> รับคืน
func TestSalesPricing(t *testing.T) {
	a, owner := setup(t)
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": "acme", "name": "ACME", "business_type": "trading"}), 201, "company").id()
	base := "/api/v1/companies/" + company
	a.expect(a.do("POST", base+"/fiscal-years", owner, obj{"year": 2026, "start_date": "2026-01-01"}), 201, "FY2026")
	acc := map[string]string{}
	for code, typ := range map[string]string{"1130": "asset", "1150": "asset", "2140": "liability", "4100": "revenue", "4120": "revenue", "5100": "expense"} {
		acc[code] = a.expect(a.do("POST", base+"/accounts", owner, obj{"code": code, "name": code, "type": typ}), 201, "account "+code).id()
	}
	sj := a.expect(a.do("POST", base+"/journals", owner, obj{"code": "SJ", "name": "สมุดขาย"}), 201, "journal").id()
	a.expect(a.do("PUT", base+"/sales-settings", owner, obj{"vat_registered": true, "vat_rate": "7", "journal_id": sj, "ar_account_id": acc["1130"],
		"output_vat_account_id": acc["2140"], "cogs_account_id": acc["5100"], "sales_returns_account_id": acc["4120"]}), 200, "settings")
	pcs := a.expect(a.do("POST", base+"/uoms", owner, obj{"code": "PCS", "name": "ชิ้น"}), 201, "uom").id()
	fg := a.expect(a.do("POST", base+"/item-categories", owner, obj{"code": "FG", "name": "สินค้า", "inventory_account_id": acc["1150"], "revenue_account_id": acc["4100"]}), 201, "category").id()
	itemA := a.expect(a.do("POST", base+"/items", owner, obj{"code": "A", "name": "A", "uom_id": pcs, "category_id": fg}), 201, "item A").id()
	itemB := a.expect(a.do("POST", base+"/items", owner, obj{"code": "B", "name": "B", "uom_id": pcs, "category_id": fg}), 201, "item B").id()
	wh := a.expect(a.do("POST", base+"/warehouses", owner, obj{"code": "WH", "name": "คลัง"}), 201, "warehouse").id()
	a.expect(a.do("POST", base+"/stock-documents", owner, obj{"type": "receipt", "date": "2026-03-01", "warehouse_id": wh, "status": "posted",
		"lines": []obj{{"item_id": itemA, "quantity": "10", "unit_cost": "50"}, {"item_id": itemB, "quantity": "10", "unit_cost": "50"}}}), 201, "opening stock")

	// ---------- กลุ่มราคา / ลูกค้า ----------
	group := a.expect(a.do("POST", base+"/price-groups", owner, obj{"code": "WHOLESALE", "name": "ขายส่ง"}), 201, "price group").id()
	a.expect(a.do("POST", base+"/price-groups", owner, obj{"code": "WHOLESALE", "name": "ซ้ำ"}), 409, "duplicate group code")
	cust := a.expect(a.do("POST", base+"/customers", owner, obj{"code": "C", "name": "ลูกค้า C", "tax_type": "juristic", "price_group_id": group}), 201, "customer").data()
	if cust["price_group"].(obj)["code"] != "WHOLESALE" {
		t.Fatalf("customer group = %v", cust["price_group"])
	}
	custID := cust["id"].(string)
	if n := len(objs(a.expect(a.do("GET", base+"/customers?price_group_id="+group, owner, nil), 200, "customers by group").body["data"])); n != 1 {
		t.Fatalf("customers in group = %d", n)
	}

	// ---------- ราคา: กลุ่ม A 90 (ไม่รวม VAT) + B 107 (รวม VAT); ลูกค้า A 80 เฉพาะเดือน มี.ค. ----------
	price := func(body obj, status int, what string) resp { return a.expect(a.do("POST", base+"/prices", owner, body), status, what) }
	price(obj{"item_id": itemA, "price_group_id": group, "unit_price": "90", "valid_from": "2026-01-01"}, 201, "group price A")
	price(obj{"item_id": itemB, "price_group_id": group, "unit_price": "107", "price_includes_vat": true, "valid_from": "2026-01-01"}, 201, "group price B")
	custPrice := price(obj{"item_id": itemA, "customer_id": custID, "unit_price": "80", "valid_from": "2026-03-01", "valid_to": "2026-03-31"}, 201, "customer price A").id()
	price(obj{"item_id": itemA, "customer_id": custID, "unit_price": "70", "valid_from": "2026-03-15"}, 409, "overlapping customer price")
	price(obj{"item_id": itemA, "price_group_id": group, "customer_id": custID, "unit_price": "1", "valid_from": "2026-01-01"}, 400, "both group and customer")
	price(obj{"item_id": itemA, "customer_id": custID, "unit_price": "1", "valid_from": "2026-05-01", "valid_to": "2026-04-01"}, 400, "valid_to before valid_from")
	a.expect(a.do("PUT", base+"/prices/"+custPrice, owner, obj{"unit_price": "85", "valid_from": "2026-03-01", "valid_to": "2026-03-31"}), 200, "update price")
	if n := len(objs(a.expect(a.do("GET", base+"/prices?item_id="+itemA+"&date=2026-03-10", owner, nil), 200, "prices on date").body["data"])); n != 2 {
		t.Fatalf("prices of A on 2026-03-10 = %d", n)
	}

	lookup := func(date string, inclusive string) map[string]obj {
		t.Helper()
		out := map[string]obj{}
		r := a.expect(a.do("GET", base+"/prices/lookup?customer_id="+custID+"&date="+date+"&price_includes_vat="+inclusive+"&item_ids="+itemA+","+itemB, owner, nil), 200, "lookup")
		for _, q := range objs(r.body["data"]) {
			out[q["item_id"].(string)] = q
		}
		return out
	}
	q := lookup("2026-03-10", "false")
	if q[itemA]["unit_price"] != "85" || q[itemA]["source"] != "customer" || q[itemB]["unit_price"] != "100" || q[itemB]["source"] != "group" {
		t.Fatalf("lookup March = %v", q)
	}
	if q = lookup("2026-04-10", "true"); q[itemA]["unit_price"] != "96.3" || q[itemA]["source"] != "group" || q[itemB]["unit_price"] != "107" {
		t.Fatalf("lookup April inclusive = %v", q)
	}
	a.expect(a.do("PUT", base+"/price-groups/"+group, owner, obj{"code": "WHOLESALE", "name": "ขายส่ง", "status": "inactive"}), 200, "deactivate group")
	if q = lookup("2026-04-10", "false"); len(q) != 0 {
		t.Fatalf("inactive group prices must not apply: %v", q)
	}
	a.expect(a.do("PUT", base+"/price-groups/"+group, owner, obj{"code": "WHOLESALE", "name": "ขายส่ง", "status": "active"}), 200, "reactivate group")
	a.expect(a.do("DELETE", base+"/price-groups/"+group, owner, nil), 409, "delete group with customers")

	// ---------- ส่วนลดท้ายบิล: A 3 @ 100 + B 1 @ 100 ลด 10% = 40 (A 30, B 10) ----------
	lines := []obj{{"item_id": itemA, "quantity": "3", "unit_price": "100"}, {"item_id": itemB, "quantity": "1", "unit_price": "100"}}
	a.expect(a.do("POST", base+"/quotations", owner, obj{"customer_id": custID, "date": "2026-03-02", "valid_until": "2026-03-09",
		"discount_kind": "amount", "discount_value": "400.01", "lines": lines}), 422, "discount above subtotal")
	a.expect(a.do("POST", base+"/quotations", owner, obj{"customer_id": custID, "date": "2026-03-02", "valid_until": "2026-03-09",
		"discount_kind": "percent", "discount_value": "101", "lines": lines}), 400, "percent above 100")
	qt := a.expect(a.do("POST", base+"/quotations", owner, obj{"customer_id": custID, "date": "2026-03-02", "valid_until": "2026-03-09",
		"discount_kind": "percent", "discount_value": "10", "lines": lines}), 201, "quotation").data()
	disc := qt["discount"].(obj)
	if disc["kind"] != "percent" || disc["amount"] != "40" || disc["subtotal"] != "400" || qt["totals"].(obj)["gross"] != "385.2" ||
		objs(qt["lines"])[0]["discount"] != "30" || objs(qt["lines"])[0]["amounts"].(obj)["net"] != "270" {
		t.Fatalf("quotation = %v", qt)
	}
	a.expect(a.do("PATCH", base+"/quotations/"+qt["id"].(string), owner, obj{"status": "sent"}), 200, "send")
	so := a.expect(a.do("POST", base+"/sales-orders", owner, obj{"quotation_id": qt["id"], "date": "2026-03-05"}), 201, "order").data()
	if so["discount"].(obj)["amount"] != "40" || so["totals"].(obj)["gross"] != "385.2" {
		t.Fatalf("order discount = %v", so)
	}
	a.expect(a.do("PATCH", base+"/sales-orders/"+so["id"].(string), owner, obj{"status": "approved"}), 200, "approve")

	// ขายทั้งหมด ส่วนลด 10% ของใบ -> ยอดเท่ากับใบสั่งขาย; ภาษีขาย 25.2 จากฐานหลังหักส่วนลด
	iv := a.expect(a.do("POST", base+"/sales-invoices", owner, obj{"order_id": so["id"], "date": "2026-03-07", "warehouse_id": wh,
		"discount_kind": "percent", "discount_value": "10",
		"lines": []obj{{"order_line_no": 1, "quantity": "3"}, {"order_line_no": 2, "quantity": "1"}}}), 201, "invoice").data()
	if iv["totals"].(obj)["net"] != "360" || iv["totals"].(obj)["vat"] != "25.2" || iv["discount"].(obj)["amount"] != "40" || objs(iv["lines"])[0]["discount"] != "30" {
		t.Fatalf("invoice = %v", iv)
	}
	if r := a.expect(a.do("GET", base+"/reports?book=output-vat&start_date=2026-03-01&end_date=2026-03-31", owner, nil), 200, "output vat").data(); r["total_base"] != "360" || r["total_tax"] != "25.2" {
		t.Fatalf("output VAT = %v", r)
	}

	// รับคืน A ทั้ง 3 ชิ้นทีละ 1 ที่ราคาในใบ — ส่วนลดคืนตามสัดส่วน รวมเท่ายอดสุทธิของบรรทัด (270) พอดี
	total := 0.0
	for i := 0; i < 3; i++ {
		cn := a.expect(a.do("POST", base+"/sales-credit-notes", owner, obj{"invoice_id": iv["id"], "date": "2026-03-10", "kind": "return", "reason": "คืน",
			"warehouse_id": wh, "lines": []obj{{"invoice_line_no": 1, "quantity": "1"}}}), 201, "return").data()
		var n float64
		_, _ = fmtSscan(cn["totals"].(obj)["net"].(string), &n)
		total += n
	}
	if total != 270 {
		t.Fatalf("returned net = %v, want 270", total)
	}
	a.expect(a.do("POST", base+"/sales-credit-notes", owner, obj{"invoice_id": iv["id"], "date": "2026-03-10", "kind": "return", "reason": "คืน",
		"warehouse_id": wh, "lines": []obj{{"invoice_line_no": 1, "quantity": "1"}}}), 422, "return more than invoiced")
}

func fmtSscan(s string, v *float64) (int, error) { return fmt.Sscan(s, v) }

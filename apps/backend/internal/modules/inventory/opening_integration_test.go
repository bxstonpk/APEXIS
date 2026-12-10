package inventory_test

import (
	"fmt"
	"strings"
	"testing"
)

// สินค้ายกมา (type=opening): ผ่าน endpoint เอกสารทั่วไป + นำเข้าทั้งไฟล์ (opening-imports)
// ชั้น FIFO ลงวันที่เอกสาร, ไม่ลงบัญชีทั้ง perpetual / periodic, ยกเลิกได้เฉพาะเมื่อยังไม่ถูกใช้
func TestOpeningStock(t *testing.T) {
	a := setup(t)
	owner := a.user("owner@example.com")
	staff := a.user("staff@example.com")

	// ---------- บริษัทที่ใช้ระบบ perpetual ----------
	base := newOpeningCompany(t, a, owner, "perp", "perpetual")
	pcs := a.expect(a.do("POST", base+"/uoms", owner, obj{"code": "PCS", "name": "ชิ้น"}), 201, "uom").id()
	wh1 := a.expect(a.do("POST", base+"/warehouses", owner, obj{"code": "WH1", "name": "คลังหลัก"}), 201, "WH1").id()
	wh2 := a.expect(a.do("POST", base+"/warehouses", owner, obj{"code": "WH2", "name": "คลังสาขา"}), 201, "WH2").id()
	a.expect(a.do("POST", base+"/warehouses", owner, obj{"code": "OLDWH", "name": "คลังเลิกใช้", "status": "inactive"}), 201, "inactive warehouse")
	item := func(body obj) string {
		t.Helper()
		return a.expect(a.do("POST", base+"/items", owner, body), 201, "item "+body["code"].(string)).id()
	}
	skuA := item(obj{"code": "SKU-A", "name": "A", "uom_id": pcs})
	skuB := item(obj{"code": "SKU-B", "name": "B", "uom_id": pcs})
	item(obj{"code": "SVC", "name": "บริการ", "type": "service", "uom_id": pcs})
	item(obj{"code": "OLD", "name": "เลิกขาย", "uom_id": pcs, "status": "inactive"})

	doc := func(typ, date, wh, status string, lines ...obj) obj {
		return obj{"type": typ, "date": date, "warehouse_id": wh, "status": status, "lines": lines}
	}
	in := func(it, qty, cost string) obj { return obj{"item_id": it, "quantity": qty, "unit_cost": cost} }
	post := func(body obj, status int, what string) resp {
		t.Helper()
		return a.expect(a.do("POST", base+"/stock-documents", owner, body), status, what)
	}
	status := func(id, s string, want int, what string) resp {
		t.Helper()
		return a.expect(a.do("PATCH", base+"/stock-documents/"+id, owner, obj{"status": s}), want, what)
	}
	entries := func(base string) int {
		t.Helper()
		return a.expect(a.do("GET", base+"/journal-entries", owner, nil), 200, "journal entries").total()
	}

	// ---------- ผ่าน endpoint ทั่วไป ----------
	op := post(doc("opening", "2026-01-01", wh1, "posted", in(skuA, "10", "10")), 201, "opening A 10 @ 10")
	if d := op.data(); d["type"] != "opening" || d["document_no"] != "OB2026-000001" || d["total_value"] != "100" || d["status"] != "posted" {
		t.Fatalf("opening = %v", d)
	}
	post(doc("opening", "2026-01-01", wh1, "", obj{"item_id": skuA, "quantity": "1"}), 400, "opening without unit_cost")
	post(doc("opening", "2026-01-01", wh1, "", in(skuA, "-1", "1")), 400, "opening with negative quantity")
	post(doc("receipt", "2026-01-05", wh1, "posted", in(skuA, "5", "20")), 201, "receipt A 5 @ 20")
	// FIFO: ชั้นยกมา (วันที่ 1) ถูกตัดก่อน -> 10 @ 10 + 2 @ 20
	iss := post(doc("issue", "2026-01-10", wh1, "posted", obj{"item_id": skuA, "quantity": "12"}), 201, "issue 12")
	if v := objs(iss.data()["lines"])[0]["value"]; v != "140" {
		t.Fatalf("issue value = %v, want 140", v)
	}
	status(op.id(), "cancelled", 422, "cancel opening already consumed")

	// draft -> แก้ -> ผ่าน -> ยกเลิก (ยังไม่ถูกใช้)
	draft := post(doc("opening", "2026-01-01", wh2, "", in(skuB, "3", "4")), 201, "opening draft")
	a.expect(a.do("PUT", base+"/stock-documents/"+draft.id(), owner, doc("opening", "2026-01-01", wh2, "", in(skuB, "4", "4"))), 200, "edit opening draft")
	if p := status(draft.id(), "posted", 200, "post opening draft").data(); p["document_no"] != "OB2026-000002" || p["total_value"] != "16" {
		t.Fatalf("posted draft = %v", p)
	}
	if c := status(draft.id(), "cancelled", 200, "cancel untouched opening").data(); c["status"] != "cancelled" {
		t.Fatalf("cancelled opening = %v", c)
	}

	// stock card แสดงชนิดเอกสาร opening
	sc := a.expect(a.do("GET", base+"/reports?book=stock-card&item_id="+skuA+"&warehouse_id="+wh1+"&start_date=2026-01-01&end_date=2026-01-31", owner, nil), 200, "stock card")
	if l := objs(sc.data()["lines"]); len(l) != 3 || l[0]["document_type"] != "opening" || l[0]["document_no"] != "OB2026-000001" || l[0]["balance_value"] != "100" {
		t.Fatalf("stock card = %v", sc.data()["lines"])
	}

	// ---------- นำเข้า ----------
	imp := func(body obj, want int, what string) resp {
		t.Helper()
		return a.expect(a.do("POST", base+"/stock-documents/opening-imports", owner, body), want, what)
	}
	row := func(itemCode, whCode, qty, cost string) obj {
		return obj{"item_code": itemCode, "warehouse_code": whCode, "quantity": qty, "unit_cost": cost}
	}
	errMsg := func(r resp) string {
		e, _ := r.body["error"].(obj)
		m, _ := e["message"].(string)
		return m
	}
	openings := func() int {
		t.Helper()
		return a.expect(a.do("GET", base+"/stock-documents?type=opening", owner, nil), 200, "list openings").total()
	}

	ok := imp(obj{"date": "2026-01-01", "description": "ยกมาเริ่มใช้ระบบ", "items": []obj{
		row("sku-b", "wh1", "5", "3"), row(" SKU-A ", "Wh2", "2", "11"), row("Sku-B", "WH2", "1", "3.5"),
	}}, 201, "import 3 items into 2 warehouses")
	docs := objs(ok.body["data"])
	if len(docs) != 2 || docs[0]["document_no"] != "OB2026-000003" || docs[0]["warehouse"].(obj)["code"] != "WH1" || docs[0]["total_value"] != "15" ||
		docs[1]["document_no"] != "OB2026-000004" || docs[1]["warehouse"].(obj)["code"] != "WH2" || docs[1]["total_value"] != "25.5" ||
		docs[0]["type"] != "opening" || docs[0]["status"] != "posted" || docs[0]["id"] == "" {
		t.Fatalf("import = %v", docs)
	}
	if d := a.expect(a.do("GET", base+"/stock-documents/"+docs[1]["id"].(string), owner, nil), 200, "get imported").data(); len(objs(d["lines"])) != 2 || d["description"] != "ยกมาเริ่มใช้ระบบ" {
		t.Fatalf("imported doc = %v", d)
	}
	if n := openings(); n != 4 {
		t.Fatalf("openings = %d, want 4", n)
	}

	// รายการที่ผิด: ไม่บันทึกทั้งชุด, ข้อความขึ้นต้นด้วย "item N: "
	good := row("SKU-A", "WH1", "1", "1")
	for _, c := range []struct {
		items  []obj
		status int
		prefix string
	}{
		{[]obj{good, row("SVC", "WH1", "1", "1")}, 422, "item 2: item is not a stock item"},
		{[]obj{good, row("OLD", "WH1", "1", "1")}, 422, "item 2: item is not a stock item"},
		{[]obj{good, row("NOPE", "WH1", "1", "1")}, 404, "item 2: item not found"},
		{[]obj{good, row("SKU-A", "WH1", "0", "1")}, 400, "item 2: invalid line"},
		{[]obj{good, row("SKU-A", "WH1", "1", "-1")}, 400, "item 2: invalid line"},
		{[]obj{good, row("SKU-A", "WH1", "abc", "1")}, 400, "item 2: validation failed"},
		{[]obj{good, {"item_code": "SKU-A", "warehouse_code": "WH1", "quantity": "1"}}, 400, "item 2: validation failed: unit_cost is required"},
		{[]obj{row("SKU-A", "WH9", "1", "1"), good}, 404, "item 1: warehouse not found: WH9"},
		{[]obj{row("SKU-A", "oldwh", "1", "1")}, 422, "item 1: warehouse is inactive"},
	} {
		r := imp(obj{"date": "2026-01-01", "items": c.items}, c.status, "import failing with "+c.prefix)
		if !strings.HasPrefix(errMsg(r), c.prefix) {
			t.Fatalf("message = %q, want prefix %q", errMsg(r), c.prefix)
		}
	}
	many := make([]obj, 501)
	for i := range many {
		many[i] = good
	}
	imp(obj{"date": "2026-01-01", "items": many}, 400, "501 items")
	imp(obj{"date": "2026-01-01", "items": []obj{}}, 400, "no items")
	imp(obj{"items": []obj{good}}, 400, "no date")
	if n := openings(); n != 4 {
		t.Fatalf("failed imports left documents: openings = %d", n)
	}
	// เลขที่ไม่ถูกใช้ไปกับการนำเข้าที่ล้มเหลว (rollback ทั้งหมด)
	if r := imp(obj{"date": "2026-01-01", "items": many[:500]}, 201, "500 items"); objs(r.body["data"])[0]["document_no"] != "OB2026-000005" {
		t.Fatalf("500 items = %v", r.body["data"])
	}

	// ไม่ลงบัญชีเลย (perpetual)
	if n := entries(base); n != 0 {
		t.Fatalf("perpetual: journal entries = %d, want 0", n)
	}

	// ---------- สิทธิ์: นำเข้าต้องมี document:post ----------
	role := a.expect(a.do("POST", base+"/roles", owner, obj{"code": "clerk", "name": "Clerk", "permissions": []string{"inventory.document:manage", "inventory.document:read"}}), 201, "role").id()
	a.expect(a.do("POST", base+"/members", owner, obj{"email": "staff@example.com", "role_ids": []string{role}}), 201, "add staff")
	a.expect(a.do("POST", base+"/stock-documents/opening-imports", staff, obj{"date": "2026-01-01", "items": []obj{good}}), 403, "staff imports without post")
	a.expect(a.do("POST", base+"/stock-documents", staff, doc("opening", "2026-01-01", wh1, "", in(skuA, "1", "1"))), 201, "staff creates opening draft")

	// ---------- บริษัท inactive = อ่านอย่างเดียว ----------
	companyBody := obj{"name": "perp", "base_currency": "THB", "fiscal_year_start_month": 1, "amount_decimals": 2, "quantity_decimals": 2, "status": "inactive"}
	a.expect(a.do("PUT", base, owner, companyBody), 200, "deactivate company")
	if r := imp(obj{"date": "2026-01-01", "items": []obj{good}}, 422, "import into inactive company"); r.body["error"].(obj)["code"] != "company_is_inactive_(read-only)" {
		t.Fatalf("inactive import = %v", r.body)
	}
	post(doc("opening", "2026-01-01", wh1, "posted", in(skuA, "1", "1")), 422, "opening into inactive company")
	a.expect(a.do("GET", base+"/stock-documents?type=opening", owner, nil), 200, "read inactive company")

	// ---------- บริษัทที่ใช้ระบบ periodic: ยกมาเป็นสินค้าคงเหลือต้นงวด ----------
	pbase := newOpeningCompany(t, a, owner, "peri", "periodic")
	account := func(code, typ string) string {
		t.Helper()
		return a.expect(a.do("POST", pbase+"/accounts", owner, obj{"code": code, "name": code, "type": typ}), 201, "account "+code).id()
	}
	invAcc, cogs, equity := account("1150", "asset"), account("5100", "expense"), account("3100", "equity")
	jv := a.expect(a.do("POST", pbase+"/journals", owner, obj{"code": "JV", "name": "JV"}), 201, "journal").id()
	a.expect(a.do("PUT", pbase+"/inventory-settings", owner, obj{"cogs_account_id": cogs, "journal_id": jv, "default_inventory_account_id": invAcc}), 200, "settings")
	ppcs := a.expect(a.do("POST", pbase+"/uoms", owner, obj{"code": "PCS", "name": "ชิ้น"}), 201, "uom").id()
	cat := a.expect(a.do("POST", pbase+"/item-categories", owner, obj{"code": "GOODS", "name": "สินค้า", "inventory_account_id": invAcc}), 201, "category").id()
	pitem := a.expect(a.do("POST", pbase+"/items", owner, obj{"code": "P1", "name": "P1", "uom_id": ppcs, "category_id": cat}), 201, "item").id()
	pwh := a.expect(a.do("POST", pbase+"/warehouses", owner, obj{"code": "MAIN", "name": "คลัง"}), 201, "warehouse").id()
	// งบทดลองยกมา (ledger): สินค้าคงเหลือ 100
	a.expect(a.do("POST", pbase+"/journal-entries", owner, obj{"journal_id": jv, "date": "2026-01-01", "status": "posted", "lines": []obj{
		{"account_id": invAcc, "debit": "100", "credit": "0"}, {"account_id": equity, "debit": "0", "credit": "100"},
	}}), 201, "opening trial balance")

	r := a.expect(a.do("POST", pbase+"/stock-documents/opening-imports", owner, obj{"date": "2026-01-01", "items": []obj{
		{"item_code": "p1", "warehouse_code": "main", "quantity": "10", "unit_cost": "10"},
	}}), 201, "periodic import")
	if d := objs(r.body["data"]); len(d) != 1 || d[0]["document_no"] != "OB2026-000001" || d[0]["total_value"] != "100" {
		t.Fatalf("periodic import = %v", d)
	}
	if n := entries(pbase); n != 1 {
		t.Fatalf("periodic: journal entries = %d, want 1 (opening trial balance only)", n)
	}
	a.expect(a.do("POST", pbase+"/stock-documents", owner, doc("issue", "2026-01-20", pwh, "posted", obj{"item_id": pitem, "quantity": "4"})), 201, "periodic issue 4")
	// ปิดงวด ม.ค.: FIFO คงเหลือ 60 (รวมชั้นยกมา) เทียบ ledger 100 -> ลดสินค้าคงเหลือ 40 (ต้นทุนขาย 40)
	cl := a.expect(a.do("POST", pbase+"/inventory-closings", owner, obj{"date": "2026-01-31"}), 201, "close Jan").data()
	if cl["adjustment"] != "-40" {
		t.Fatalf("closing adjustment = %v, want -40", cl["adjustment"])
	}
}

// newOpeningCompany: บริษัท + ปีบัญชี 2026 (จำนวนทศนิยม 2) ตั้งระบบบัญชีสินค้าของปี 2026
func newOpeningCompany(t *testing.T, a api, owner, code, system string) string {
	t.Helper()
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": code, "name": code, "business_type": "trading"}), 201, "company "+code).id()
	base := "/api/v1/companies/" + company
	a.expect(a.do("PUT", base, owner, obj{"name": code, "base_currency": "THB", "fiscal_year_start_month": 1, "amount_decimals": 2, "quantity_decimals": 2, "status": "active"}), 200, "company settings")
	a.expect(a.do("POST", base+"/fiscal-years", owner, obj{"year": 2026, "start_date": "2026-01-01"}), 201, "fiscal year")
	a.expect(a.do("PUT", base+"/inventory-settings/accounting-systems/2026", owner, obj{"system": system}), 200, fmt.Sprintf("%s 2026", system))
	return base
}

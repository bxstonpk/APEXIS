package inventory_test

import "testing"

func errorCode(r resp) string {
	if e, ok := r.body["error"].(obj); ok {
		c, _ := e["code"].(string)
		return c
	}
	return ""
}

// ใบตรวจนับ: ดึงสินค้าตามยอดของคลัง ณ วันที่ -> บันทึกยอดนับ -> ยืนยัน = ใบปรับปรุงส่วนต่าง -> ยกเลิก; รายงานจุดสั่งซื้อ
func TestStockCount(t *testing.T) {
	a := setup(t)
	owner := a.user("owner@example.com")
	staff := a.user("staff@example.com")
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": "acme", "name": "ACME", "business_type": "trading"}), 201, "company").id()
	base := "/api/v1/companies/" + company
	a.expect(a.do("POST", base+"/fiscal-years", owner, obj{"year": 2026, "start_date": "2026-01-01"}), 201, "fiscal year")
	pcs := a.expect(a.do("POST", base+"/uoms", owner, obj{"code": "PCS", "name": "ชิ้น"}), 201, "uom").id()
	raw := a.expect(a.do("POST", base+"/item-categories", owner, obj{"code": "RAW", "name": "วัตถุดิบ"}), 201, "category").id()
	wh := a.expect(a.do("POST", base+"/warehouses", owner, obj{"code": "WH1", "name": "คลังหลัก"}), 201, "warehouse").id()
	item := func(body obj) string {
		t.Helper()
		return a.expect(a.do("POST", base+"/items", owner, body), 201, "item").id()
	}
	itA := item(obj{"code": "A", "name": "สินค้า A", "uom_id": pcs, "category_id": raw, "reorder_point": "9"})
	itB := item(obj{"code": "B", "name": "สินค้า B", "uom_id": pcs})
	itC := item(obj{"code": "C", "name": "สินค้า C", "uom_id": pcs})

	a.expect(a.do("POST", base+"/stock-documents", owner, obj{"type": "receipt", "date": "2026-01-05", "warehouse_id": wh, "status": "posted",
		"lines": []obj{{"item_id": itA, "quantity": "10", "unit_cost": "10"}, {"item_id": itB, "quantity": "5", "unit_cost": "20"}}}), 201, "receipt")
	a.expect(a.do("POST", base+"/stock-documents", owner, obj{"type": "issue", "date": "2026-01-20", "warehouse_id": wh, "status": "posted",
		"lines": []obj{{"item_id": itA, "quantity": "2"}}}), 201, "issue after count date")

	// ---------- สร้าง: สินค้าที่มียอด ณ 15 ม.ค. (A 10, B 5) — หมวด RAW + ทั้งหมด = A ----------
	cnt := a.expect(a.do("POST", base+"/stock-counts", owner, obj{"warehouse_id": wh, "date": "2026-01-15", "description": "นับกลางเดือน"}), 201, "create count").data()
	lines := objs(cnt["lines"])
	if cnt["status"] != "draft" || cnt["count_no"] != "" || len(lines) != 2 || lines[0]["system_quantity"] != "10" || lines[1]["system_quantity"] != "5" ||
		lines[0]["counted_quantity"] != nil || cnt["counted_count"].(float64) != 0 {
		t.Fatalf("count = %v", cnt)
	}
	id := cnt["id"].(string)
	byCat := a.expect(a.do("POST", base+"/stock-counts", owner, obj{"warehouse_id": wh, "date": "2026-01-15", "category_id": raw, "all_items": true}), 201, "count by category").data()
	if l := objs(byCat["lines"]); len(l) != 1 || l[0]["item"].(obj)["code"] != "A" {
		t.Fatalf("count by category = %v", byCat)
	}
	a.expect(a.do("DELETE", base+"/stock-counts/"+byCat["id"].(string), owner, nil), 204, "delete draft")

	if e := a.expect(a.do("PATCH", base+"/stock-counts/"+id, owner, obj{"status": "confirmed"}), 422, "confirm without counts"); errorCode(e) != "no_counted_quantity_has_been_entered" {
		t.Fatalf("error = %v", e.body)
	}

	// ---------- บันทึกยอดนับ: A 7 (-3), B 6 (+1 ต้นทุนล่าสุด 20), C 2 (+2 ไม่มีต้นทุนเดิม) ----------
	save := func(cCost any) resp {
		return a.do("PUT", base+"/stock-counts/"+id, owner, obj{"description": "นับกลางเดือน", "lines": []obj{
			{"item_id": itA, "counted_quantity": "7", "note": "ชำรุด"}, {"item_id": itB, "counted_quantity": "6"},
			{"item_id": itC, "counted_quantity": "2", "unit_cost": cCost},
		}})
	}
	saved := a.expect(save(nil), 200, "save counts").data()
	if saved["counted_count"].(float64) != 3 || saved["difference_count"].(float64) != 3 || objs(saved["lines"])[2]["difference"] != "2" {
		t.Fatalf("saved = %v", saved)
	}
	if e := a.expect(a.do("PATCH", base+"/stock-counts/"+id, owner, obj{"status": "confirmed"}), 422, "surplus without cost"); errorCode(e) != "unit_cost_is_required_for_a_counted_surplus_of_an_item_without_previous_cost" {
		t.Fatalf("error = %v", e.body)
	}
	a.expect(save("15"), 200, "save C cost")

	// ผู้ที่ไม่มีสิทธิ์ผ่านเอกสารสต็อกยืนยันไม่ได้
	role := a.expect(a.do("POST", base+"/roles", owner, obj{"code": "counter", "name": "Counter", "permissions": []string{"inventory.count:manage", "inventory.count:read"}}), 201, "role").id()
	a.expect(a.do("POST", base+"/members", owner, obj{"email": "staff@example.com", "role_ids": []string{role}}), 201, "add staff")
	a.expect(a.do("GET", base+"/stock-counts?status=draft", staff, nil), 200, "staff lists counts")
	a.expect(a.do("PATCH", base+"/stock-counts/"+id, staff, obj{"status": "confirmed"}), 403, "staff confirms")

	done := a.expect(a.do("PATCH", base+"/stock-counts/"+id, owner, obj{"status": "confirmed"}), 200, "confirm").data()
	adj := done["adjustment"].(obj)
	if done["status"] != "confirmed" || done["count_no"] != "SC2026-000001" || adj["document_no"] != "AJ2026-000001" {
		t.Fatalf("confirmed = %v", done)
	}
	doc := a.expect(a.do("GET", base+"/stock-documents/"+adj["id"].(string), owner, nil), 200, "adjustment").data()
	dl := objs(doc["lines"])
	if doc["reference"] != "SC2026-000001" || doc["status"] != "posted" || len(dl) != 3 ||
		dl[0]["quantity"] != "-3" || dl[0]["value"] != "30" || dl[1]["unit_cost"] != "20" || dl[2]["unit_cost"] != "15" || dl[2]["value"] != "30" {
		t.Fatalf("adjustment = %v", doc)
	}
	onHand := func() map[string]string {
		rows := objs(a.expect(a.do("GET", base+"/reports?book=stock-on-hand&end_date=2026-01-31", owner, nil), 200, "on hand").data()["rows"])
		out := map[string]string{}
		for _, r := range rows {
			out[r["item"].(obj)["code"].(string)] = r["quantity"].(string)
		}
		return out
	}
	if q := onHand(); q["A"] != "5" || q["B"] != "6" || q["C"] != "2" {
		t.Fatalf("on hand after count = %v", q)
	}
	a.expect(a.do("PUT", base+"/stock-counts/"+id, owner, obj{"lines": []obj{}}), 422, "edit confirmed count")
	a.expect(a.do("DELETE", base+"/stock-counts/"+id, owner, nil), 422, "delete confirmed count")

	// ---------- รายงานจุดสั่งซื้อ: A จุดสั่งซื้อ 9, คงเหลือ 5 -> ขาด 4 (ไม่มีจัดซื้อ = ค้างรับ 0) ----------
	reorder := objs(a.expect(a.do("GET", base+"/reports?book=reorder&end_date=2026-01-31", owner, nil), 200, "reorder").data()["rows"])
	if len(reorder) != 1 || reorder[0]["item"].(obj)["code"] != "A" || reorder[0]["on_hand"] != "5" || reorder[0]["on_order"] != "0" || reorder[0]["shortage"] != "4" {
		t.Fatalf("reorder = %v", reorder)
	}

	// ---------- ยกเลิก: ใบปรับปรุงถูกยกเลิก ยอดกลับเป็นเดิม ----------
	cancelled := a.expect(a.do("PATCH", base+"/stock-counts/"+id, owner, obj{"status": "cancelled"}), 200, "cancel").data()
	if cancelled["status"] != "cancelled" {
		t.Fatalf("cancelled = %v", cancelled)
	}
	if d := a.expect(a.do("GET", base+"/stock-documents/"+adj["id"].(string), owner, nil), 200, "adjustment after cancel").data(); d["status"] != "cancelled" {
		t.Fatalf("adjustment after cancel = %v", d)
	}
	if q := onHand(); q["A"] != "8" || q["B"] != "5" || q["C"] != "" {
		t.Fatalf("on hand after cancel = %v", q)
	}
	if r := a.expect(a.do("GET", base+"/reports?book=reorder&end_date=2026-01-31&all=true", owner, nil), 200, "reorder all"); len(objs(r.data()["rows"])) != 1 {
		t.Fatalf("reorder all = %v", r.body)
	}
	if r := a.expect(a.do("GET", base+"/stock-counts?status=cancelled", owner, nil), 200, "list"); r.total() != 1 {
		t.Fatalf("list = %v", r.body)
	}
}

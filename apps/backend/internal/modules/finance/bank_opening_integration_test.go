package finance_test

import (
	"testing"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/platform/integration"
)

// TestBankReconciliationOpening: ยอดยกมาสำหรับกระทบยอด — ยอดไม่ตรงบัญชี (422), แทนที่ได้ก่อนใช้, เดือนถึงวันที่ยกมาปิดไม่ได้,
// หน้ากระทบยอดเดือนแรก (ยอด statement ยกมา + บรรทัดหลังวันที่ยกมา + รายการค้างของยอดยกมา), จับคู่เอง / อัตโนมัติกับรายการค้าง,
// ปิดเดือน (รายการค้างของยอดยกมาอยู่ในเอกสาร), รายการลงย้อนหลัง, แก้ / ลบไม่ได้หลังปิดหรือจับคู่, บริษัท inactive อ่านอย่างเดียว
func TestBankReconciliationOpening(t *testing.T) {
	a := setupApp(t, []integration.CompanyCreatedHook{})
	owner := a.user("owner@example.com")
	outsider := a.user("outsider@example.com")
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": "opn", "name": "Opening Co", "business_type": "trading"}), 201, "company").id()
	base := "/api/v1/companies/" + company
	a.expect(a.do("POST", base+"/fiscal-years", owner, obj{"year": 2026, "start_date": "2026-01-01"}), 201, "FY2026")
	acc := map[string]string{}
	for _, x := range objs(a.expect(a.do("GET", base+"/accounts/tree", owner, nil), 200, "tree").body["data"]) {
		acc[x["code"].(string)] = x["id"].(string)
	}
	journals := map[string]string{}
	for _, j := range objs(a.expect(a.do("GET", base+"/journals", owner, nil), 200, "journals").body["data"]) {
		journals[j["code"].(string)] = j["id"].(string)
	}
	bankGL, cashGL := acc["1101030100"], acc["1101010100"]
	bank := a.expect(a.do("POST", base+"/cash-accounts", owner, obj{"code": "BANK", "name": "ธนาคาร", "type": "bank", "bank_name": "KBANK",
		"account_no": "222-2-22222-2", "gl_account_id": bankGL}), 201, "bank").id()
	eq := func(v any, want string) bool {
		return decimal.RequireFromString(v.(string)).Equal(decimal.RequireFromString(want))
	}
	code := func(r resp) string { return r.body["error"].(obj)["code"].(string) }
	jv := func(date, desc, amount string) string {
		d := decimal.RequireFromString(amount)
		bankLine := obj{"account_id": bankGL, "debit": d.String(), "credit": nil}
		other := obj{"account_id": cashGL, "debit": nil, "credit": d.String()}
		if d.IsNegative() {
			bankLine = obj{"account_id": bankGL, "debit": nil, "credit": d.Neg().String()}
			other = obj{"account_id": cashGL, "debit": d.Neg().String(), "credit": nil}
		}
		return a.expect(a.do("POST", base+"/journal-entries", owner, obj{"journal_id": journals["GEN"], "date": date, "description": desc,
			"status": "posted", "lines": []obj{bankLine, other}}), 201, "jv "+desc).id()
	}
	addLine := func(date, amount string) string {
		return a.expect(a.do("POST", base+"/bank-statement-lines", owner, obj{"cash_account_id": bank, "date": date, "amount": amount}), 201,
			"line "+date+" "+amount).id()
	}
	openingURL := base + "/bank-reconciliation-openings/" + bank
	getOpening := func() any { return a.expect(a.do("GET", openingURL, owner, nil), 200, "get opening").body["data"] }
	ws := func(query string) obj {
		return a.expect(a.do("GET", base+"/bank-reconciliations/workspace?cash_account_id="+bank+query, owner, nil), 200, "workspace "+query).data()
	}
	closeMonth := func(period, balance string, status int) resp {
		return a.expect(a.do("POST", base+"/bank-reconciliations", owner, obj{"cash_account_id": bank, "period": period, "statement_balance": balance}),
			status, "close "+period)
	}

	// ---------- ก่อนขึ้นระบบ: ยอดยกมาของบัญชีธนาคาร (JV ณ วันขึ้นระบบ) + บรรทัด statement ก่อนวันขึ้นระบบ ----------
	openingJV := jv("2026-03-31", "ยอดยกมา", "50000")
	preLine := addLine("2026-03-30", "777")

	// ---------- ยอดยกมาไม่ตรงบัญชี ----------
	if getOpening() != nil {
		t.Fatal("opening exists before save")
	}
	if b := a.expect(a.do("GET", openingURL+"/book-balance?date=2026-03-31", owner, nil), 200, "book balance").data(); !eq(b["book_balance"], "50000") {
		t.Fatalf("book balance = %v", b)
	}
	cheque := obj{"date": "2026-03-25", "description": "เช็คจ่าย 001", "reference": "CHQ001", "amount": "-5000"}
	r := a.expect(a.do("PUT", openingURL, owner, obj{"date": "2026-03-31", "statement_balance": "50000", "items": []obj{cheque}}), 422, "mismatch")
	if code(r) != "opening_does_not_match_the_book_balance" {
		t.Fatalf("mismatch code = %v", r.body)
	}
	if getOpening() != nil {
		t.Fatal("mismatched opening saved")
	}
	a.expect(a.do("PUT", openingURL, owner, obj{"date": "2026-03-31", "statement_balance": "55000",
		"items": []obj{{"date": "2026-04-01", "amount": "-5000"}}}), 400, "item after opening date")
	many := make([]obj, 501)
	for i := range many {
		many[i] = obj{"date": "2026-03-01", "amount": "1"}
	}
	a.expect(a.do("PUT", openingURL, owner, obj{"date": "2026-03-31", "statement_balance": "0", "items": many}), 400, "too many items")
	a.expect(a.do("PUT", openingURL, outsider, obj{"date": "2026-03-31", "statement_balance": "55000", "items": []obj{cheque}}), 403, "outsider")

	// ---------- ยอดยกมาถูกต้อง: เช็คจ่ายค้าง 1 ใบ แล้วแทนที่ทั้งก้อน (ยังไม่ใช้) ----------
	o := a.expect(a.do("PUT", openingURL, owner, obj{"date": "2026-03-31", "statement_balance": "55000", "items": []obj{cheque}}), 200, "save opening").data()
	if o["date"] != "2026-03-31" || !eq(o["statement_balance"], "55000") || !eq(o["items_total"], "-5000") || !eq(o["book_balance"], "50000") ||
		!eq(o["difference"], "0") || o["editable"] != true || len(objs(o["items"])) != 1 || objs(o["items"])[0]["reference"] != "CHQ001" {
		t.Fatalf("opening = %v", o)
	}
	items := []obj{cheque,
		{"date": "2026-03-31", "description": "ฝากเงินระหว่างทาง", "amount": "1000"},
		{"date": "2026-03-28", "description": "เช็คจ่าย 002", "reference": "CHQ002", "amount": "-2000"}}
	o = a.expect(a.do("PUT", openingURL, owner, obj{"date": "2026-03-31", "statement_balance": "56000", "items": items}), 200, "replace opening").data()
	if len(objs(o["items"])) != 3 || !eq(o["items_total"], "-6000") || !eq(o["difference"], "0") {
		t.Fatalf("replaced opening = %v", o)
	}
	itemID := map[string]string{}
	for _, it := range objs(o["items"]) {
		itemID[it["amount"].(string)] = it["id"].(string)
	}
	chequeItem, transitItem, cheque2Item := itemID["-5000"], itemID["1000"], itemID["-2000"]
	if chequeItem == "" || transitItem == "" || cheque2Item == "" {
		t.Fatalf("opening items = %v", o["items"])
	}

	// ---------- เดือนถึงวันที่ยกมา ----------
	if r := a.expect(a.do("GET", base+"/bank-reconciliations/workspace?cash_account_id="+bank+"&period=2026-03", owner, nil), 422, "march workspace"); code(r) != "the_month_ends_on_or_before_the_reconciliation_opening_date" {
		t.Fatalf("march workspace = %v", r.body)
	}
	closeMonth("2026-03", "56000", 422)
	closeMonth("2026-02", "0", 422)

	// ---------- เม.ย. (เดือนขึ้นระบบ) ----------
	deposit := jv("2026-04-10", "รับเงิน", "3000")
	inTransit := addLine("2026-04-02", "1000")
	cleared := addLine("2026-04-05", "-5000")
	addLine("2026-04-11", "3000")
	addLine("2026-04-30", "-20")

	apr := ws("")
	tot := apr["totals"].(obj)
	if apr["period"] != "2026-04" || apr["opening"] == nil || apr["opening"].(obj)["date"] != "2026-03-31" || !eq(apr["opening"].(obj)["statement_balance"], "56000") ||
		!eq(tot["statement_balance"], "54980") || !eq(tot["book_balance"], "53000") || !eq(tot["difference"], "0") ||
		len(objs(apr["statement"])) != 4 || len(objs(apr["book"])) != 4 {
		t.Fatalf("april workspace = %v", apr)
	}
	opened := 0
	for _, b := range objs(apr["book"]) {
		if b["entry_id"] == openingJV {
			t.Fatal("pre-opening ledger line is in the workspace")
		}
		if b["source"] == "opening" {
			opened++
			if b["opening_item_id"] == nil || b["entry_id"] != nil || b["line_no"] != nil {
				t.Fatalf("opening book row = %v", b)
			}
		} else if b["source"] != "ledger" || b["entry_id"] != deposit {
			t.Fatalf("ledger book row = %v", b)
		}
	}
	for _, s := range objs(apr["statement"]) {
		if s["id"] == preLine {
			t.Fatal("pre-opening statement line is in the workspace")
		}
	}
	if opened != 3 {
		t.Fatalf("opening rows = %d", opened)
	}

	match := func(body obj, status int, what string) resp {
		body["cash_account_id"] = bank
		return a.expect(a.do("POST", base+"/bank-matches", owner, body), status, what)
	}
	if r := match(obj{"statement_line_ids": []string{preLine}, "opening_item_ids": []string{chequeItem}}, 422, "pre-opening statement line"); code(r) != "line_is_on_or_before_the_reconciliation_opening_date" {
		t.Fatalf("pre-opening statement = %v", r.body)
	}
	openingKey := func(w obj, entryID string) obj {
		for _, b := range objs(w["book"]) {
			if b["entry_id"] == entryID {
				return obj{"entry_id": b["entry_id"], "line_no": b["line_no"]}
			}
		}
		return nil
	}
	match(obj{"statement_line_ids": []string{cleared}, "book_lines": []obj{{"entry_id": openingJV, "line_no": 1}}}, 422, "pre-opening ledger line")
	match(obj{"statement_line_ids": []string{inTransit}, "opening_item_ids": []string{chequeItem}}, 422, "unbalanced")
	match(obj{"statement_line_ids": []string{cleared}, "opening_item_ids": []string{"0190a0a0-0000-7000-8000-000000000000"}}, 404, "unknown item")
	matchID := match(obj{"statement_line_ids": []string{cleared}, "opening_item_ids": []string{chequeItem}}, 201, "match cheque").id()
	match(obj{"statement_line_ids": []string{inTransit}, "opening_item_ids": []string{chequeItem}}, 409, "item matched twice")

	// รายการค้างถูกจับคู่แล้ว: แก้ / ลบยอดยกมาไม่ได้
	if r := a.expect(a.do("PUT", openingURL, owner, obj{"date": "2026-03-31", "statement_balance": "56000", "items": items}), 409, "edit matched"); code(r) != "an_opening_item_is_matched_(unmatch_it_first)" {
		t.Fatalf("edit matched = %v", r.body)
	}
	a.expect(a.do("DELETE", openingURL, owner, nil), 409, "delete matched")
	if o := getOpening().(obj); o["editable"] != false || objs(o["items"])[0]["match"].(obj)["id"] != matchID {
		t.Fatalf("matched opening = %v", o)
	}

	if n := a.expect(a.do("POST", base+"/bank-reconciliations/auto-match", owner, obj{"cash_account_id": bank, "period": "2026-04"}), 200, "auto april").data(); n["matched"] != float64(2) {
		t.Fatalf("auto april = %v", n)
	}
	apr = ws("")
	tot = apr["totals"].(obj)
	if len(objs(apr["book"])) != 1 || objs(apr["book"])[0]["opening_item_id"] != cheque2Item || len(objs(apr["statement"])) != 1 ||
		len(objs(apr["matches"])) != 3 || !eq(tot["outstanding_payments"], "2000") || !eq(tot["bank_debits"], "20") || !eq(tot["difference"], "0") {
		t.Fatalf("april after matching = %v", apr)
	}
	sources := map[string]int{}
	for _, m := range objs(apr["matches"]) {
		for _, b := range objs(m["book"]) {
			sources[b["source"].(string)]++
		}
	}
	if sources["opening"] != 2 || sources["ledger"] != 1 {
		t.Fatalf("match sources = %v", sources)
	}

	// ---------- ปิด เม.ย. ----------
	if r := closeMonth("2026-05", "0", 422); code(r) != "reconcile_the_month_after_the_latest_reconciled_month" {
		t.Fatalf("close may first = %v", r.body)
	}
	closeMonth("2026-04", "55000", 422)
	closedApr := closeMonth("2026-04", "54980", 201).data()
	aprItems := objs(closedApr["items"])
	if closedApr["status"] != "closed" || len(aprItems) != 2 || aprItems[0]["source"] != "opening" || aprItems[0]["opening_item_id"] != cheque2Item ||
		aprItems[0]["side"] != "book" || aprItems[1]["source"] != "statement" || !eq(closedApr["totals"].(obj)["statement_balance"], "54980") {
		t.Fatalf("closed april = %v", closedApr)
	}
	aprID := closedApr["id"].(string)
	if g := a.expect(a.do("GET", base+"/bank-reconciliations/"+aprID, owner, nil), 200, "get april").data(); objs(g["items"])[0]["opening_item_id"] != cheque2Item {
		t.Fatalf("april doc = %v", g)
	}
	if r := a.expect(a.do("PUT", openingURL, owner, obj{"date": "2026-03-31", "statement_balance": "56000", "items": items}), 422, "edit after close"); code(r) != "a_reconciliation_after_the_opening_date_is_closed_(reopen_it_first)" {
		t.Fatalf("edit after close = %v", r.body)
	}
	a.expect(a.do("DELETE", openingURL, owner, nil), 422, "delete after close")
	a.expect(a.do("DELETE", base+"/bank-matches/"+matchID, owner, nil), 422, "unmatch closed month")

	// ---------- รายการลงย้อนหลังถึงวันที่ยกมา: ผลต่างของยอดยกมา + รายการค้างของเดือนถัดไป ----------
	late := jv("2026-03-31", "ลงย้อนหลัง", "100")
	if o := getOpening().(obj); !eq(o["book_balance"], "50100") || !eq(o["difference"], "100") {
		t.Fatalf("opening after backdated entry = %v", o)
	}

	// ---------- พ.ค.: รายการค้างของยอดยกมายกมา จับคู่อัตโนมัติ (ไม่จำกัดระยะวันที่) ----------
	addLine("2026-05-20", "-2000")
	lateLine := addLine("2026-05-25", "100")
	may := ws("")
	if may["period"] != "2026-05" || may["latest"].(obj)["id"] != aprID || len(objs(may["book"])) != 2 || !eq(may["totals"].(obj)["difference"], "0") {
		t.Fatalf("may workspace = %v", may)
	}
	if n := a.expect(a.do("POST", base+"/bank-reconciliations/auto-match", owner, obj{"cash_account_id": bank, "period": "2026-05"}), 200, "auto may").data(); n["matched"] != float64(1) {
		t.Fatalf("auto may = %v", n)
	}
	key := openingKey(ws(""), late)
	if key == nil {
		t.Fatal("backdated line not in the may workspace")
	}
	match(obj{"statement_line_ids": []string{lateLine}, "book_lines": []obj{key}}, 201, "match backdated line")
	may = ws("")
	if len(objs(may["book"])) != 0 || len(objs(may["statement"])) != 1 || !eq(may["totals"].(obj)["statement_balance"], "53080") ||
		!eq(may["totals"].(obj)["book_balance"], "53100") || !eq(may["totals"].(obj)["difference"], "0") {
		t.Fatalf("may matched = %v", may)
	}
	closedMay := closeMonth("2026-05", "53080", 201).data()
	if len(objs(closedMay["items"])) != 1 {
		t.Fatalf("closed may = %v", closedMay)
	}

	// เปิดเดือนใหม่ทั้งหมดแล้ว: รายการค้างยังจับคู่อยู่ — แก้ / ลบไม่ได้
	a.expect(a.do("POST", base+"/bank-reconciliations/"+closedMay["id"].(string)+"/reopen", owner, nil), 200, "reopen may")
	a.expect(a.do("POST", base+"/bank-reconciliations/"+aprID+"/reopen", owner, nil), 200, "reopen april")
	a.expect(a.do("DELETE", openingURL, owner, nil), 409, "delete after reopen (matched)")

	// ---------- บริษัท inactive: อ่านได้ เขียนไม่ได้ ----------
	other := a.expect(a.do("POST", base+"/cash-accounts", owner, obj{"code": "BANK2", "name": "ธนาคาร 2", "type": "bank", "bank_name": "SCB",
		"account_no": "333-3-33333-3", "gl_account_id": acc["1101020100"]}), 201, "bank 2").id()
	otherURL := base + "/bank-reconciliation-openings/" + other
	a.expect(a.do("PUT", otherURL, owner, obj{"date": "2026-03-31", "statement_balance": "0", "items": []obj{}}), 200, "empty opening")
	body := obj{"name": "Opening Co", "base_currency": "THB", "fiscal_year_start_month": 1, "amount_decimals": 2, "quantity_decimals": 2, "status": "inactive"}
	a.expect(a.do("PUT", base, owner, body), 200, "deactivate")
	if r := a.expect(a.do("PUT", otherURL, owner, obj{"date": "2026-03-31", "statement_balance": "0", "items": []obj{}}), 422, "inactive put"); code(r) != "company_is_inactive_(read-only)" {
		t.Fatalf("inactive put = %v", r.body)
	}
	a.expect(a.do("DELETE", otherURL, owner, nil), 422, "inactive delete")
	a.expect(a.do("GET", otherURL, owner, nil), 200, "inactive get")
	body["status"] = "active"
	a.expect(a.do("PUT", base, owner, body), 200, "reactivate")
	a.expect(a.do("DELETE", otherURL, owner, nil), 204, "delete unused opening")
	a.expect(a.do("DELETE", otherURL, owner, nil), 404, "delete missing opening")
	if a.expect(a.do("GET", otherURL, owner, nil), 200, "get deleted").body["data"] != nil {
		t.Fatal("deleted opening still returned")
	}
}

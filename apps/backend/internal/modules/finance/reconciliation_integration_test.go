package finance_test

import (
	"testing"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/platform/integration"
)

// TestBankReconciliation: นำเข้า statement (ข้ามบรรทัดซ้ำ), จับคู่อัตโนมัติ (รายการกับรายการกลับ / 1:1), จับคู่เอง (ยอดไม่เท่า / ซ้ำ),
// ปิดเดือน (ยอดไม่ตรง / ล็อกบรรทัดและการจับคู่), ยกรายการค้างไปเดือนถัดไป + รายการลงย้อนหลังหลังปิด, เปิดใหม่เฉพาะเดือนล่าสุด, สิทธิ์
func TestBankReconciliation(t *testing.T) {
	a := setupApp(t, []integration.CompanyCreatedHook{})
	owner := a.user("owner@example.com")
	outsider := a.user("outsider@example.com")
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": "rec", "name": "Recon Co", "business_type": "trading"}), 201, "company").id()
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
		"account_no": "111-1-11111-1", "gl_account_id": bankGL}), 201, "bank").id()
	cash := a.expect(a.do("POST", base+"/cash-accounts", owner, obj{"code": "CASH", "name": "เงินสด", "type": "cash", "gl_account_id": cashGL}), 201, "cash").id()
	dec := func(v any) decimal.Decimal { return decimal.RequireFromString(v.(string)) }
	eq := func(v any, want string) bool { return dec(v).Equal(decimal.RequireFromString(want)) }

	// เดบิตธนาคาร (+) = เงินเข้า / เครดิต (−) = เงินออก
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
	jv("2026-01-05", "ฝากเปิดบัญชี", "10000")
	cheque := jv("2026-01-20", "เช็คจ่าย", "-3000")
	wrong := jv("2026-01-25", "บันทึกผิด", "500")
	a.expect(a.do("POST", base+"/journal-entries/"+wrong+"/reversals", owner, obj{"date": "2026-01-26"}), 201, "reverse")
	transit := jv("2026-01-28", "ฝากเงินปลายเดือน", "2000")

	ws := func(query string) obj {
		return a.expect(a.do("GET", base+"/bank-reconciliations/workspace?cash_account_id="+bank+query, owner, nil), 200, "workspace "+query).data()
	}
	bookKey := func(w obj, entryID string) obj {
		for _, b := range objs(w["book"]) {
			if b["entry_id"] == entryID {
				return obj{"entry_id": b["entry_id"], "line_no": b["line_no"]}
			}
		}
		t.Fatalf("book line of %s not in workspace", entryID)
		return nil
	}
	stmtID := func(w obj, amount string) string {
		for _, s := range objs(w["statement"]) {
			if eq(s["amount"], amount) {
				return s["id"].(string)
			}
		}
		t.Fatalf("statement %s not in workspace", amount)
		return ""
	}

	// ---------- ตรวจสิทธิ์ / ชนิดบัญชี ----------
	a.expect(a.do("GET", base+"/bank-reconciliations/workspace?cash_account_id="+bank, outsider, nil), 403, "outsider")
	a.expect(a.do("GET", base+"/bank-reconciliations/workspace?cash_account_id="+cash, owner, nil), 422, "cash account")
	a.expect(a.do("GET", base+"/bank-reconciliations/workspace", owner, nil), 400, "no account")

	// ---------- นำเข้า statement ม.ค. ----------
	format := obj{"encoding": "utf-8", "delimiter": ",", "skip_rows": 1, "date_column": 0, "date_format": "dd/mm/yyyy", "description_column": 1,
		"reference_column": -1, "amount_mode": "split", "withdrawal_column": 2, "deposit_column": 3, "amount_column": -1, "balance_column": 4}
	janLines := []obj{
		{"date": "2026-01-05", "description": "DEPOSIT", "amount": "10000", "balance": "10000"},
		{"date": "2026-01-31", "description": "FEE", "amount": "-50", "balance": "9950"},
		{"date": "2026-01-31", "description": "INTEREST", "amount": "12", "balance": "9962"},
	}
	a.expect(a.do("POST", base+"/bank-statement-imports", owner, obj{"cash_account_id": bank, "file_name": "jan.csv",
		"lines": []obj{{"date": "2026-01-05", "amount": "0"}}}), 400, "zero amount")
	imp := a.expect(a.do("POST", base+"/bank-statement-imports", owner, obj{"cash_account_id": bank, "file_name": "jan.csv", "format": format,
		"lines": janLines}), 201, "import jan").data()
	if imp["imported"] != float64(3) || imp["skipped"] != float64(0) {
		t.Fatalf("import = %v", imp)
	}
	janImport := imp["import"].(obj)["id"].(string)
	again := a.expect(a.do("POST", base+"/bank-statement-imports", owner, obj{"cash_account_id": bank, "file_name": "jan.csv", "lines": janLines}), 201, "reimport").data()
	if again["imported"] != float64(0) || again["skipped"] != float64(3) || again["import"] != nil {
		t.Fatalf("reimport = %v", again)
	}
	if f := a.expect(a.do("GET", base+"/bank-import-formats/"+bank, owner, nil), 200, "format").data(); f["withdrawal_column"] != float64(2) || f["amount_mode"] != "split" {
		t.Fatalf("format = %v", f)
	}

	// ---------- ม.ค.: จับคู่อัตโนมัติ ----------
	jan := ws("&period=2026-01")
	if len(objs(jan["book"])) != 5 || len(objs(jan["statement"])) != 3 || !eq(jan["totals"].(obj)["book_balance"], "9000") ||
		!eq(jan["totals"].(obj)["statement_balance"], "9962") || !eq(jan["last_imported_balance"], "9962") {
		t.Fatalf("jan workspace = %v", jan)
	}
	auto := a.expect(a.do("POST", base+"/bank-reconciliations/auto-match", owner, obj{"cash_account_id": bank, "period": "2026-01"}), 200, "auto jan").data()
	if auto["matched"] != float64(2) {
		t.Fatalf("auto = %v", auto)
	}
	jan = ws("&period=2026-01")
	tot := jan["totals"].(obj)
	if len(objs(jan["book"])) != 2 || len(objs(jan["statement"])) != 2 || len(objs(jan["matches"])) != 2 || !eq(tot["deposits_in_transit"], "2000") ||
		!eq(tot["outstanding_payments"], "3000") || !eq(tot["bank_credits"], "12") || !eq(tot["bank_debits"], "50") || !eq(tot["difference"], "0") ||
		!eq(tot["adjusted_statement"], "8962") || !eq(tot["adjusted_book"], "8962") {
		t.Fatalf("jan after auto = %v", jan)
	}
	a.expect(a.do("DELETE", base+"/bank-statement-imports/"+janImport, owner, nil), 422, "import has matches")

	// ---------- ปิด ม.ค. ----------
	a.expect(a.do("POST", base+"/bank-reconciliations", owner, obj{"cash_account_id": bank, "period": "2026-01", "statement_balance": "9999"}), 422, "wrong balance")
	closedJan := a.expect(a.do("POST", base+"/bank-reconciliations", owner, obj{"cash_account_id": bank, "period": "2026-01", "statement_balance": "9962"}), 201, "close jan").data()
	if closedJan["status"] != "closed" || closedJan["item_count"] != float64(4) || len(objs(closedJan["items"])) != 4 || closedJan["period"] != "2026-01" {
		t.Fatalf("closed jan = %v", closedJan)
	}
	janID := closedJan["id"].(string)
	a.expect(a.do("POST", base+"/bank-reconciliations", owner, obj{"cash_account_id": bank, "period": "2026-01", "statement_balance": "9962"}), 422, "close jan twice")
	a.expect(a.do("POST", base+"/bank-reconciliations", owner, obj{"cash_account_id": bank, "period": "2026-03", "statement_balance": "0"}), 422, "skip a month")
	a.expect(a.do("POST", base+"/bank-statement-lines", owner, obj{"cash_account_id": bank, "date": "2026-01-15", "amount": "1"}), 422, "line in closed month")
	a.expect(a.do("DELETE", base+"/bank-matches/"+objs(jan["matches"])[0]["id"].(string), owner, nil), 422, "unmatch closed month")
	a.expect(a.do("GET", base+"/bank-reconciliations/workspace?cash_account_id="+bank+"&period=2026-01", owner, nil), 422, "closed workspace")

	// ---------- ก.พ.: ยกรายการค้าง + รายการลงย้อนหลังหลังปิด ----------
	late := jv("2026-01-30", "ลงย้อนหลัง", "100")
	fee := jv("2026-02-10", "ค่าธรรมเนียม", "-50")
	interest := jv("2026-02-10", "ดอกเบี้ย", "12")
	add := func(date, amount string) string {
		return a.expect(a.do("POST", base+"/bank-statement-lines", owner, obj{"cash_account_id": bank, "date": date, "amount": amount}), 201, "line "+amount).id()
	}
	dep := add("2026-02-02", "2000")
	chq := add("2026-02-03", "-3000")
	add("2026-02-05", "100")
	typo := add("2026-02-06", "7")
	a.expect(a.do("PUT", base+"/bank-statement-lines/"+typo, owner, obj{"date": "2026-02-06", "amount": "8"}), 204, "edit line")
	a.expect(a.do("DELETE", base+"/bank-statement-lines/"+typo, owner, nil), 204, "delete line")

	feb := ws("")
	if feb["period"] != "2026-02" || feb["latest"].(obj)["id"] != janID || len(objs(feb["book"])) != 5 || len(objs(feb["statement"])) != 5 ||
		!eq(feb["totals"].(obj)["book_balance"], "9062") || !eq(feb["totals"].(obj)["statement_balance"], "9062") {
		t.Fatalf("feb workspace = %v", feb)
	}
	match := func(stmt []string, book []obj, status int, what string) resp {
		return a.expect(a.do("POST", base+"/bank-matches", owner, obj{"cash_account_id": bank, "statement_line_ids": stmt, "book_lines": book}), status, what)
	}
	match([]string{chq}, []obj{bookKey(feb, transit)}, 422, "unbalanced")
	match([]string{dep}, nil, 400, "one line")
	match([]string{dep}, []obj{bookKey(feb, transit)}, 201, "deposit")
	match([]string{dep}, []obj{bookKey(feb, transit)}, 409, "matched twice")
	match([]string{chq}, []obj{bookKey(feb, cheque)}, 201, "cheque")
	match([]string{stmtID(feb, "-50")}, []obj{bookKey(feb, fee)}, 201, "fee")
	match([]string{stmtID(feb, "12")}, []obj{bookKey(feb, interest)}, 201, "interest")
	if n := a.expect(a.do("POST", base+"/bank-reconciliations/auto-match", owner, obj{"cash_account_id": bank, "period": "2026-02"}), 200, "auto feb").data(); n["matched"] != float64(1) {
		t.Fatalf("auto feb = %v", n)
	}
	feb = ws("")
	if len(objs(feb["book"])) != 0 || len(objs(feb["statement"])) != 0 || len(objs(feb["matches"])) != 5 || !eq(feb["totals"].(obj)["difference"], "0") {
		t.Fatalf("feb matched = %v", feb)
	}
	_ = late

	// ม.ค. ณ สิ้นเดือน: การจับคู่ที่ลงวันที่ ก.พ. ยังนับเป็นรายการค้างของ ม.ค. (เอกสาร ม.ค. ไม่เปลี่ยน)
	if g := a.expect(a.do("GET", base+"/bank-reconciliations/"+janID, owner, nil), 200, "get jan").data(); g["item_count"] != float64(4) {
		t.Fatalf("jan doc = %v", g)
	}

	closedFeb := a.expect(a.do("POST", base+"/bank-reconciliations", owner, obj{"cash_account_id": bank, "period": "2026-02", "statement_balance": "9062"}), 201, "close feb").data()
	febID := closedFeb["id"].(string)
	a.expect(a.do("POST", base+"/bank-reconciliations/"+janID+"/reopen", owner, nil), 422, "reopen jan (not latest)")
	if r := a.expect(a.do("POST", base+"/bank-reconciliations/"+febID+"/reopen", owner, nil), 200, "reopen feb").data(); r["status"] != "reopened" || r["reopened_at"] == nil {
		t.Fatalf("reopened = %v", r)
	}
	if w := ws(""); w["period"] != "2026-02" {
		t.Fatalf("after reopen = %v", w["period"])
	}
	a.expect(a.do("POST", base+"/bank-reconciliations", owner, obj{"cash_account_id": bank, "period": "2026-02", "statement_balance": "9062"}), 201, "close feb again")

	list := a.expect(a.do("GET", base+"/bank-reconciliations?cash_account_id="+bank, owner, nil), 200, "list")
	rows := objs(list.body["data"])
	if list.total() != 3 || rows[0]["period"] != "2026-02" || rows[2]["period"] != "2026-01" || rows[0]["cash_account"].(obj)["code"] != "BANK" {
		t.Fatalf("list = %v", list.body)
	}
	if l := a.expect(a.do("GET", base+"/bank-reconciliations?status=closed", owner, nil), 200, "closed list"); l.total() != 2 {
		t.Fatalf("closed list = %v", l.body)
	}
	if imps := objs(a.expect(a.do("GET", base+"/bank-statement-imports?cash_account_id="+bank, owner, nil), 200, "imports").body["data"]); len(imps) != 1 ||
		imps[0]["first_date"] != "2026-01-05" || imps[0]["last_date"] != "2026-01-31" {
		t.Fatalf("imports = %v", imps)
	}
}

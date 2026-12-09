package finance_test

import (
	"testing"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/platform/integration"
)

// TestBankStatementEntries: สร้างรายการบัญชีจากบรรทัด statement (ค่าธรรมเนียม / ดอกเบี้ยรับสุทธิภาษีถูกหัก) แล้วจับคู่ทันที,
// กฎ (ยอดไม่สมดุล / ใช้บัญชีธนาคาร / สองด้าน / บรรทัดที่จับคู่แล้ว / เดือนที่ปิด / สิทธิ์), ลบการจับคู่ = กลับรายการ + จับคู่รายการกับรายการกลับ
func TestBankStatementEntries(t *testing.T) {
	a := setupApp(t, []integration.CompanyCreatedHook{})
	owner := a.user("owner@example.com")
	outsider := a.user("outsider@example.com")
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": "bse", "name": "Bank Entry Co", "business_type": "trading"}), 201, "company").id()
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
	a.expect(a.do("PUT", base+"/finance-settings", owner, obj{"receipt_journal_id": journals["GEN"], "payment_journal_id": journals["GEN"]}), 200, "settings")
	bankGL, feeGL, interestGL, whtGL := acc["1101030100"], acc["5310010000"], acc["4201000000"], acc["1106030000"]
	bank := a.expect(a.do("POST", base+"/cash-accounts", owner, obj{"code": "BANK", "name": "ธนาคาร", "type": "bank", "bank_name": "KBANK",
		"account_no": "111-1-11111-1", "gl_account_id": bankGL}), 201, "bank").id()
	eq := func(v any, want string) bool { return decimal.RequireFromString(v.(string)).Equal(decimal.RequireFromString(want)) }
	add := func(date, desc, amount string) string {
		return a.expect(a.do("POST", base+"/bank-statement-lines", owner, obj{"cash_account_id": bank, "date": date, "description": desc,
			"reference": "REF-" + desc, "amount": amount}), 201, "line "+desc).id()
	}
	ws := func() obj {
		return a.expect(a.do("GET", base+"/bank-reconciliations/workspace?cash_account_id="+bank+"&period=2026-01", owner, nil), 200, "workspace").data()
	}
	entry := func(line string, body obj, status int, what string) resp {
		return a.expect(a.do("POST", base+"/bank-statement-lines/"+line+"/entries", owner, body), status, what)
	}
	ln := func(account string, debit, credit any) obj { return obj{"account_id": account, "debit": debit, "credit": credit} }

	fee := add("2026-01-31", "FEE", "-50")
	interest := add("2026-01-31", "INTEREST", "99")

	// ---------- กฎ ----------
	a.expect(a.do("POST", base+"/bank-statement-lines/"+fee+"/entries", outsider, obj{"lines": []obj{ln(feeGL, "50", nil)}}), 403, "outsider")
	entry(fee, obj{"lines": []obj{}}, 400, "no lines")
	entry(fee, obj{"lines": []obj{ln(feeGL, "40", nil)}}, 422, "unbalanced")
	entry(fee, obj{"lines": []obj{ln(bankGL, "50", nil)}}, 400, "bank account as counter line")
	entry(fee, obj{"lines": []obj{ln(feeGL, "50", "50")}}, 400, "both sides")
	entry(fee, obj{"lines": []obj{ln(feeGL, "50.001", nil)}}, 400, "decimals")
	entry(fee, obj{"lines": []obj{ln(acc["1100000000"], "50", nil)}}, 422, "header account")

	// ---------- ค่าธรรมเนียม: Dr ค่าธรรมเนียม / Cr ธนาคาร ----------
	feeRes := entry(fee, obj{"lines": []obj{ln(feeGL, "50", nil)}}, 201, "fee entry").data()
	if feeRes["entry_no"] == "" || feeRes["match_id"] == nil {
		t.Fatalf("fee entry = %v", feeRes)
	}
	je := a.expect(a.do("GET", base+"/journal-entries/"+feeRes["entry_id"].(string), owner, nil), 200, "fee journal").data()
	lines := objs(je["lines"])
	if je["status"] != "posted" || je["date"] != "2026-01-31" || je["description"] != "FEE" || je["reference"] != "REF-FEE" || len(lines) != 2 ||
		lines[0]["account"].(obj)["id"] != bankGL || !eq(lines[0]["credit"], "50") || lines[1]["account"].(obj)["id"] != feeGL || !eq(lines[1]["debit"], "50") {
		t.Fatalf("fee journal = %v", je)
	}
	entry(fee, obj{"lines": []obj{ln(feeGL, "50", nil)}}, 409, "line already matched")

	// ---------- ดอกเบี้ยรับ 100 ถูกหักภาษี 1: Dr ธนาคาร 99 + ภาษีถูกหัก 1 / Cr ดอกเบี้ยรับ 100 ----------
	entry(interest, obj{"description": "ดอกเบี้ยเงินฝาก ม.ค.", "lines": []obj{ln(interestGL, nil, "100"), ln(whtGL, "1", nil)}}, 201, "interest entry")

	w := ws()
	tot := w["totals"].(obj)
	if len(objs(w["statement"])) != 0 || len(objs(w["book"])) != 0 || len(objs(w["matches"])) != 2 || !eq(tot["book_balance"], "49") ||
		!eq(tot["statement_balance"], "49") || !eq(tot["difference"], "0") {
		t.Fatalf("workspace after entries = %v", w)
	}
	for _, m := range objs(w["matches"]) {
		if m["entry"] != true || len(objs(m["statement"])) != 1 || len(objs(m["book"])) != 1 {
			t.Fatalf("match = %v", m)
		}
	}

	// ---------- ลบการจับคู่ = กลับรายการ; รายการกับรายการกลับจับคู่กันเอง ----------
	a.expect(a.do("DELETE", base+"/bank-matches/"+feeRes["match_id"].(string), owner, nil), 204, "unmatch fee")
	w = ws()
	tot = w["totals"].(obj)
	if len(objs(w["statement"])) != 1 || len(objs(w["book"])) != 0 || len(objs(w["matches"])) != 2 || !eq(tot["book_balance"], "99") ||
		!eq(tot["bank_debits"], "50") || !eq(tot["difference"], "0") {
		t.Fatalf("workspace after unmatch = %v", w)
	}
	for _, m := range objs(w["matches"]) {
		if m["entry"] != true && (len(objs(m["statement"])) != 0 || len(objs(m["book"])) != 2) {
			t.Fatalf("reversal match = %v", m)
		}
	}

	// ---------- เดือนที่ปิดแล้ว ----------
	entry(fee, obj{"lines": []obj{ln(feeGL, "50", nil)}}, 201, "fee entry again")
	a.expect(a.do("POST", base+"/bank-reconciliations", owner, obj{"cash_account_id": bank, "period": "2026-01", "statement_balance": "49"}), 201, "close jan")
	late := add("2026-02-01", "LATE", "-10")
	a.expect(a.do("DELETE", base+"/bank-statement-lines/"+late, owner, nil), 204, "delete feb line")
	a.expect(a.do("POST", base+"/bank-statement-lines", owner, obj{"cash_account_id": bank, "date": "2026-01-30", "amount": "-5"}), 422, "jan line after close")
	for _, m := range objs(w["matches"]) {
		if m["entry"] == true {
			a.expect(a.do("DELETE", base+"/bank-matches/"+m["id"].(string), owner, nil), 422, "unmatch closed month")
		}
	}
}

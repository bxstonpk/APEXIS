package ledger_test

import (
	"fmt"
	"strings"
	"testing"
)

// งบทดลองยกมา: ลงด้วยรหัส / id บัญชี, ต้องสมดุล, ผ่านแล้วมีได้ 1 รายการ (กลับรายการก่อนจึงลงใหม่), แสดงยอดบัญชีพัก
func TestOpeningBalances(t *testing.T) {
	a := setupYE(t)
	owner := a.user("ob-owner@example.com")
	staff := a.user("ob-staff@example.com")
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": "ob", "name": "OB", "business_type": "service"}), 201, "company").id()
	base := "/api/v1/companies/" + company
	a.expect(a.do("POST", base+"/fiscal-years", owner, obj{"year": 2026, "start_date": "2026-01-01"}), 201, "FY2026")

	acc := func(code string) string {
		t.Helper()
		for _, x := range a.expect(a.do("GET", base+"/accounts?q="+code, owner, nil), 200, "account "+code).list() {
			if x["code"] == code {
				return x["id"].(string)
			}
		}
		t.Fatalf("account %s not found", code)
		return ""
	}
	suspense, receivable := acc("6400000000"), acc("1103020400")
	gen := ""
	for _, j := range a.expect(a.do("GET", base+"/journals", owner, nil), 200, "journals").list() {
		if j["code"] == "GEN" {
			gen = j["id"].(string)
		}
	}
	byCode := func(code string, debit, credit any) obj {
		return obj{"account_code": code, "debit": debit, "credit": credit}
	}
	body := func(lines ...obj) obj {
		return obj{"journal_id": gen, "date": "2026-01-01", "description": "ยอดยกมา", "lines": lines}
	}
	valid := body(byCode("1101010100", "100000", "0"), ln(suspense, "30000", "0"), byCode("3100000000", "0", "130000"))

	// ยังไม่ลงยกมา
	got := a.expect(a.do("GET", base+"/opening-balances", owner, nil), 200, "empty opening").data()
	if got["entry"] != nil || len(got["suspense"].([]any)) != 0 {
		t.Fatalf("empty opening = %v", got)
	}

	// สิทธิ์ / รูปแบบ / กฎ
	a.expect(a.do("POST", base+"/opening-balances", staff, valid), 403, "no permission")
	a.expect(a.do("POST", base+"/opening-balances", owner, body()), 400, "no lines")
	a.expect(a.do("POST", base+"/opening-balances", owner, body(obj{"debit": "1"}, byCode("3100000000", "0", "1"))), 400, "no account")
	both := ln(suspense, "1", "0")
	both["account_code"] = "1101010100"
	a.expect(a.do("POST", base+"/opening-balances", owner, body(both, byCode("3100000000", "0", "1"))), 400, "account id and code")
	a.expect(a.do("POST", base+"/opening-balances", owner, body(byCode("1101010100", "100", "0"), byCode("3100000000", "0", "90"))), 422, "unbalanced")
	r := a.expect(a.do("POST", base+"/opening-balances", owner, body(byCode("1101010100", "1", "0"), byCode("NOPE", "0", "1"))), 422, "unknown code")
	if !strings.Contains(fmt.Sprint(r.body), "line 2 account NOPE") {
		t.Fatalf("unknown code error = %v", r.body)
	}
	a.expect(a.do("POST", base+"/opening-balances", owner, body(byCode("1000000000", "1", "0"), byCode("3100000000", "0", "1"))), 422, "header account")
	a.expect(a.do("POST", base+"/opening-balances", owner, obj{"journal_id": gen, "date": "2025-12-31", "lines": valid["lines"]}), 422, "no fiscal period")

	// ลงยกมา
	e := a.expect(a.do("POST", base+"/opening-balances", owner, valid), 201, "opening").data()
	if e["is_opening"] != true || e["status"] != "posted" || e["entry_no"] == nil || e["total_debit"] != "130000" {
		t.Fatalf("opening = %v", e)
	}
	opening := e["id"].(string)
	a.expect(a.do("POST", base+"/opening-balances", owner, valid), 409, "second opening")

	got = a.expect(a.do("GET", base+"/opening-balances", owner, nil), 200, "opening").data()
	if got["entry"].(obj)["id"] != opening {
		t.Fatalf("opening entry = %v", got["entry"])
	}
	sus := objs(got["suspense"])
	if len(sus) != 1 || sus[0]["account"].(obj)["code"] != "6400000000" || sus[0]["balance"] != "30000" {
		t.Fatalf("suspense = %v", sus)
	}

	// ลงยอดลูกหนี้รายตัวแทนบัญชีพัก -> บัญชีพักเป็นศูนย์
	a.expect(a.do("POST", base+"/journal-entries", owner, obj{"journal_id": gen, "date": "2026-01-01", "status": "posted",
		"lines": []obj{ln(receivable, "30000", "0"), ln(suspense, "0", "30000")}}), 201, "clear suspense")
	if s := a.expect(a.do("GET", base+"/opening-balances", owner, nil), 200, "cleared").data()["suspense"].([]any); len(s) != 0 {
		t.Fatalf("suspense after clearing = %v", s)
	}

	// แก้ยอดยกมา = กลับรายการเดิมแล้วลงใหม่
	rev := a.expect(a.do("POST", base+"/journal-entries/"+opening+"/reversals", owner, obj{"date": "2026-01-01"}), 201, "reverse opening").data()
	if rev["is_opening"] != false {
		t.Fatalf("reversal flagged as opening: %v", rev)
	}
	if got := a.expect(a.do("GET", base+"/opening-balances", owner, nil), 200, "after reversal").data(); got["entry"] != nil {
		t.Fatalf("opening after reversal = %v", got["entry"])
	}
	again := a.expect(a.do("POST", base+"/opening-balances", owner, valid), 201, "opening again").id()
	if again == opening {
		t.Fatal("expected a new opening entry")
	}
	if !a.expect(a.do("GET", base+"/journal-entries/"+again, owner, nil), 200, "get opening").data()["is_opening"].(bool) {
		t.Fatal("entry is_opening = false")
	}
}

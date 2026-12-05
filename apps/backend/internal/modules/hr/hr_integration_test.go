package hr_test

// Integration test: HTTP -> application -> gorm -> PostgreSQL จริง (hr + การเงินที่จ่ายค่าแรง)
// รันด้วย: IDENTITY_TEST_DSN="postgres://user:pass@localhost:5432/db?sslmode=disable" go test ./internal/modules/hr/
// (ไม่ได้ตั้ง env = skip) — test จะ DROP ทุกตารางใน DB นั้น ห้ามชี้ไป DB จริง

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"apexis/backend/internal/modules/finance"
	"apexis/backend/internal/modules/hr"
	"apexis/backend/internal/modules/identity"
	"apexis/backend/internal/modules/inventory"
	"apexis/backend/internal/modules/ledger"
	"apexis/backend/internal/modules/organization"
	"apexis/backend/internal/modules/pettycash"
	"apexis/backend/internal/modules/purchasing"
	"apexis/backend/internal/modules/sales"
	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/integration"
	"apexis/backend/internal/platform/reports"
)

type obj = map[string]any

type api struct {
	t   *testing.T
	srv *httptest.Server
}

type resp struct {
	status int
	body   obj
}

func (r resp) data() obj  { return r.body["data"].(obj) }
func (r resp) id() string { return r.data()["id"].(string) }

func objs(v any) []obj {
	var out []obj
	for _, x := range v.([]any) {
		out = append(out, x.(obj))
	}
	return out
}

func (a api) do(method, path, token string, body any) resp {
	a.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, a.srv.URL+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := a.srv.Client().Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, _ := io.ReadAll(res.Body)
	out := resp{status: res.StatusCode, body: obj{}}
	_ = json.Unmarshal(raw, &out.body)
	return out
}

func (a api) expect(r resp, status int, what string) resp {
	a.t.Helper()
	if r.status != status {
		a.t.Fatalf("%s: status = %d, want %d, body = %v", what, r.status, status, r.body)
	}
	return r
}

func (a api) user(email string) string {
	a.t.Helper()
	a.expect(a.do("POST", "/api/v1/users", "", obj{"email": email, "name": email, "password": "secret-pass-1"}), 201, "register "+email)
	r := a.expect(a.do("POST", "/api/v1/auth/tokens", "", obj{"email": email, "password": "secret-pass-1"}), 201, "login "+email)
	return r.data()["access_token"].(string)
}

func setup(t *testing.T) api {
	dsn := os.Getenv("IDENTITY_TEST_DSN")
	if dsn == "" {
		t.Skip("IDENTITY_TEST_DSN not set")
	}
	db, err := database.OpenPostgres(dsn)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	if err := db.Raw(`SELECT tablename FROM pg_tables WHERE schemaname = 'public'`).Scan(&tables).Error; err != nil {
		t.Fatal(err)
	}
	for _, tbl := range tables {
		if err := db.Exec(`DROP TABLE IF EXISTS "` + tbl + `" CASCADE`).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, migrate := range []func(*gorm.DB) error{
		identity.Migrate, organization.Migrate, ledger.Migrate, inventory.Migrate, finance.Migrate, pettycash.Migrate, hr.Migrate,
		func(db *gorm.DB) error { _, err := purchasing.Migrate(db); return err },
		func(db *gorm.DB) error { _, err := sales.Migrate(db); return err },
	} {
		if err := migrate(db); err != nil {
			t.Fatal(err)
		}
	}
	idm, err := identity.New(db, identity.Config{JWTSecret: []byte("test-secret-test-secret-test-secret!"), JWTIssuer: "test", BcryptCost: 4})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	idm.RegisterRoutes(mux)
	org := organization.New(db, idm)
	org.RegisterRoutes(mux)
	led := ledger.New(db, idm, org)
	led.RegisterRoutes(mux)
	inv := inventory.New(db, idm, org, led)
	pur := purchasing.New(db, idm, org, led, inv)
	sal := sales.New(db, idm, org, led, inv)
	pc := pettycash.New(db, idm, org, led)
	pc.RegisterRoutes(mux)
	hrm := hr.New(db, idm, org, led, pc)
	hrm.RegisterRoutes(mux)
	fin := finance.New(db, idm, org, led, sal, pur, pc, hrm)
	fin.RegisterRoutes(mux)
	for _, h := range []integration.CompanyCreatedHook{led.ProvisionCompany, fin.ProvisionCompany, hrm.ProvisionCompany} {
		org.OnCompanyCreated(h)
	}
	reg := reports.NewRegistry()
	fin.RegisterReports(reg)
	hrm.RegisterReports(reg)
	mux.Handle("GET /api/v1/companies/{companyID}/reports", idm.Authenticate(reg))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return api{t: t, srv: srv}
}

// TestContractorPayroll: ผู้รับเหมา + อัตรา -> ลงงานรายวัน (ทำงาน / ลา / ขาด, ครึ่งวัน, OT) + ปฏิทิน + งานเหมา
// -> เงินเบิก (ใบสำคัญจ่ายเงินสดย่อย) -> ใบสรุปค่าแรงรายครึ่งเดือน (ร่างคำนวณสด, เงินบวก / หัก, หักเงินเบิกอัตโนมัติ)
// -> อนุมัติ (ลงบัญชีแยกโครงการ, ล็อกรอบ) -> การเงินจ่าย (ภาษีหัก ณ ที่จ่าย ภ.ง.ด.3 / 53) -> รายงาน -> ยกเลิก
func TestContractorPayroll(t *testing.T) {
	a := setup(t)
	owner := a.user("owner@example.com")
	outsider := a.user("outsider@example.com")
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": "bld", "name": "Builder", "business_type": "construction"}), 201, "company").id()
	base := "/api/v1/companies/" + company
	a.expect(a.do("POST", base+"/fiscal-years", owner, obj{"year": 2026, "start_date": "2026-01-01"}), 201, "FY2026")
	acc := map[string]string{}
	for _, x := range objs(a.expect(a.do("GET", base+"/accounts/tree", owner, nil), 200, "tree").body["data"]) {
		acc[x["code"].(string)] = x["id"].(string)
	}
	dec := func(v any) decimal.Decimal { return decimal.RequireFromString(v.(string)) }
	eq := func(v any, want string) bool { return dec(v).Equal(decimal.RequireFromString(want)) }

	// ---------- ค่าตั้ง / สิทธิ์ ----------
	a.expect(a.do("GET", base+"/hr-contractors", outsider, nil), 403, "outsider")
	s := a.expect(a.do("GET", base+"/hr-settings", owner, nil), 200, "settings").data()
	if s["labor_account"].(obj)["code"] != "5073000000" || s["payable_account"].(obj)["code"] != "2102020100" || s["journal"].(obj)["code"] != "GEN" {
		t.Fatalf("provisioned settings = %v", s)
	}
	types := map[string]string{}
	for _, x := range objs(a.expect(a.do("GET", base+"/hr-adjustment-types", owner, nil), 200, "types").body["data"]) {
		types[x["code"].(string)] = x["id"].(string)
	}
	if types["TRAVEL"] == "" || types["ADVANCE"] != "" || types["FINE"] == "" || s["advance_account"].(obj)["code"] != "1103020300" {
		t.Fatalf("provisioned adjustment types = %v", types)
	}

	// ---------- โครงการ / ผู้รับเหมา / อัตรา ----------
	project := func(code, status string) string {
		return a.expect(a.do("POST", base+"/project-sites", owner, obj{"code": code, "name": "โครงการ " + code, "start_date": "2026-11-01", "status": status}), 201, code).id()
	}
	pA, pB, pC := project("PA", "active"), project("PB", "active"), project("PC", "planned")
	somchai := a.expect(a.do("POST", base+"/hr-contractors", owner, obj{"code": "c001", "name": "นายสมชาย", "tax_type": "individual",
		"tax_id": "1-2345-67890-12-3", "bank": obj{"bank_name": "KBANK", "account_no": "123"}}), 201, "somchai").data()
	if somchai["code"] != "C001" || somchai["tax_id"] != "1234567890123" || somchai["wht_rate"] != "3" || somchai["status"] != "active" {
		t.Fatalf("contractor = %v", somchai)
	}
	acme := a.expect(a.do("POST", base+"/hr-contractors", owner, obj{"code": "C002", "name": "บริษัท แรงงาน จำกัด", "tax_type": "juristic",
		"tax_id": "0105555000001"}), 201, "acme").data()
	if acme["branch_no"] != "00000" {
		t.Fatalf("juristic branch = %v", acme["branch_no"])
	}
	a.expect(a.do("POST", base+"/hr-contractors", owner, obj{"code": "C001", "name": "x", "tax_type": "individual"}), 409, "duplicate code")
	a.expect(a.do("POST", base+"/hr-contractors", owner, obj{"code": "C009", "name": "x", "tax_type": "individual", "tax_id": "1234567890123"}), 409, "duplicate tax id")
	a.expect(a.do("POST", base+"/hr-contractors", owner, obj{"code": "C009", "name": "x", "tax_type": "individual", "tax_id": "123"}), 400, "bad tax id")
	sid, aid := somchai["id"].(string), acme["id"].(string)
	rate := func(cid string, body obj, status int, what string) {
		a.expect(a.do("POST", base+"/hr-contractors/"+cid+"/rates", owner, body), status, what)
	}
	rate(sid, obj{"effective_from": "2026-11-01", "daily_rate": "400", "ot_hourly_rate": "75"}, 201, "somchai general")
	rate(sid, obj{"project_site_id": pB, "effective_from": "2026-11-01", "daily_rate": "500", "ot_hourly_rate": "90"}, 201, "somchai B")
	rate(sid, obj{"effective_from": "2026-11-01", "daily_rate": "1"}, 409, "duplicate rate")
	rate(sid, obj{"effective_from": "2026-11-01", "daily_rate": "0"}, 400, "zero rate")
	rate(aid, obj{"effective_from": "2026-12-01", "daily_rate": "1000"}, 201, "acme general")
	if rs := objs(a.expect(a.do("GET", base+"/hr-contractors/"+sid+"/rates", owner, nil), 200, "rates").body["data"]); len(rs) != 2 {
		t.Fatalf("rates = %v", rs)
	}

	// ---------- ลงงานรายวัน ----------
	day := func(date string, entries []obj, status int, what string) resp {
		return a.expect(a.do("PUT", base+"/hr-day-sheets", owner, obj{"date": date, "entries": entries}), status, what)
	}
	work := func(cid, project string, extra obj) obj {
		e := obj{"contractor_id": cid, "kind": "work", "project_site_id": project}
		for k, v := range extra {
			e[k] = v
		}
		return e
	}
	d1 := day("2026-12-01", []obj{work(sid, pA, obj{"ot_hours": "2"}), work(aid, pA, nil)}, 200, "day 1").data()
	if rows := objs(d1["rows"]); len(rows) != 2 || rows[0]["entry"].(obj)["project"].(obj)["code"] != "PA" || rows[0]["entry"].(obj)["ot_hours"] != "2" {
		t.Fatalf("day 1 = %v", d1)
	}
	day("2026-12-02", []obj{work(sid, pA, obj{"days": "0.5"}), work(aid, pA, nil)}, 200, "day 2")
	day("2026-12-03", []obj{work(sid, pB, obj{"ot_hours": "1.5"}), work(aid, pA, nil)}, 200, "day 3")
	day("2026-12-04", []obj{{"contractor_id": sid, "kind": "leave", "note": "ธุระ"}, {"contractor_id": aid, "kind": "absent"}}, 200, "day 4 leave / absent")
	day("2026-12-05", []obj{work(sid, pA, nil), work(sid, pB, nil)}, 409, "same person twice in a day")
	day("2026-12-05", []obj{{"contractor_id": sid, "kind": "work"}}, 400, "work without project")
	day("2026-12-05", []obj{work(sid, pA, obj{"days": "0.7"})}, 400, "days not 1 / 0.5")
	day("2026-12-05", []obj{work(sid, pC, nil)}, 422, "project not active")
	if d := a.expect(a.do("GET", base+"/hr-day-sheets?date=2026-12-04", owner, nil), 200, "get day 4").data(); objs(d["rows"])[0]["entry"].(obj)["kind"] != "leave" {
		t.Fatalf("day 4 = %v", d)
	}
	cal := a.expect(a.do("GET", base+"/hr-calendar?from=2026-12-01&to=2026-12-15", owner, nil), 200, "calendar").data()
	if rows := objs(cal["rows"]); len(rows) != 2 || len(objs(rows[0]["days"])) != 4 || objs(rows[0]["days"])[2]["project"].(obj)["code"] != "PB" {
		t.Fatalf("calendar = %v", cal)
	}
	if c := a.expect(a.do("GET", base+"/hr-calendar?from=2026-12-01&to=2026-12-15&project_site_id="+pB, owner, nil), 200, "calendar B").data(); len(objs(c["rows"])) != 1 {
		t.Fatalf("calendar B = %v", c)
	}
	a.expect(a.do("GET", base+"/hr-calendar?from=2026-12-01&to=2027-01-15", owner, nil), 400, "calendar > 31 days")

	// ---------- เงินเบิก (จ่ายจากเงินสดย่อย) ----------
	me := a.expect(a.do("GET", "/api/v1/me", owner, nil), 200, "me").data()["id"].(string)
	bank := a.expect(a.do("POST", base+"/cash-accounts", owner, obj{"code": "BANK", "name": "ธนาคาร", "type": "bank", "bank_name": "KBANK",
		"account_no": "111-1-11111-1", "gl_account_id": acc["1101030100"]}), 201, "bank").id()
	fund := a.expect(a.do("POST", base+"/petty-cash-funds", owner, obj{"code": "PC-SITE", "name": "เงินสดย่อยหน้างาน", "custodian_user_id": me, "imprest_amount": "5000"}), 201, "fund").id()
	advance := func(cid, amount string, status int, what string) resp {
		return a.expect(a.do("POST", base+"/hr-advances", owner, obj{"contractor_id": cid, "date": "2026-12-05", "amount": amount, "fund_id": fund, "note": "ค่าเดินทาง"}), status, what)
	}
	advance(sid, "300", 422, "fund not established")
	est := a.expect(a.do("POST", base+"/petty-cash-replenishments", owner, obj{"fund_id": fund, "kind": "establish", "date": "2026-12-01"}), 201, "establish").id()
	a.expect(a.do("POST", base+"/payments", owner, obj{"kind": "petty_cash", "petty_cash_request_id": est, "date": "2026-12-01",
		"methods": []obj{{"cash_account_id": bank, "amount": "5000"}}}), 201, "fund paid")
	advance(sid, "6000", 422, "more than cash on hand")
	adv := advance(sid, "300", 201, "advance somchai").data()
	if adv["document_no"] != "ADV2026-000001" || adv["voucher"].(obj)["document_no"] == "" || adv["outstanding"] != "300" {
		t.Fatalf("advance = %v", adv)
	}
	voucher := a.expect(a.do("GET", base+"/petty-cash-vouchers/"+adv["voucher"].(obj)["id"].(string), owner, nil), 200, "voucher").data()
	if voucher["status"] != "approved" || objs(voucher["lines"])[0]["account"].(obj)["code"] != "1103020300" || voucher["totals"].(obj)["gross"] != "300" {
		t.Fatalf("advance voucher = %v", voucher)
	}
	adv2 := advance(aid, "200", 201, "advance acme").data()
	if c := a.expect(a.do("POST", base+"/hr-advances/"+adv2["id"].(string)+"/cancel", owner, nil), 200, "cancel advance").data(); c["status"] != "cancelled" {
		t.Fatalf("cancelled advance = %v", c)
	}
	if v := a.expect(a.do("GET", base+"/petty-cash-vouchers/"+adv2["voucher"].(obj)["id"].(string), owner, nil), 200, "voucher 2").data(); v["status"] != "cancelled" {
		t.Fatalf("voucher after cancel = %v", v)
	}

	// ---------- งานเหมา ----------
	job := a.expect(a.do("POST", base+"/hr-jobs", owner, obj{"contractor_id": aid, "project_site_id": pB, "date": "2026-12-10",
		"description": "เทพื้น", "quantity": "120", "unit": "ตร.ม.", "unit_price": "150"}), 201, "job").data()
	if job["amount"] != "18000" || job["locked"] != false {
		t.Fatalf("job = %v", job)
	}

	// ---------- ใบสรุปค่าแรง (ร่าง) ----------
	a.expect(a.do("POST", base+"/hr-pay-runs", owner, obj{"period_start": "2026-12-02"}), 400, "period not 1 / 16")
	run := a.expect(a.do("POST", base+"/hr-pay-runs", owner, obj{"period_start": "2026-12-01", "description": "งวด 1–15 ธ.ค."}), 201, "pay run").data()
	if run["document_no"] != "WG2026-000001" || run["period_end"] != "2026-12-15" || run["status"] != "draft" {
		t.Fatalf("run = %v", run)
	}
	a.expect(a.do("POST", base+"/hr-pay-runs", owner, obj{"period_start": "2026-12-01"}), 409, "same period twice")
	runID := run["id"].(string)
	slips := objs(run["slips"])
	// C001: A 1.5 วัน × 400 + OT 2 × 75 = 750; B 1 × 500 + 1.5 × 90 = 635 -> 1,385 - เงินเบิก 300 = 1,085 (วันลาไม่ได้ค่าแรง)
	// C002: A 3 × 1,000 = 3,000; B งานเหมา 18,000 -> 21,000 (วันขาดไม่ได้ค่าแรง, เงินเบิกที่ยกเลิกไม่ถูกหัก)
	if len(slips) != 2 || slips[0]["contractor"].(obj)["code"] != "C001" || !eq(slips[0]["gross"], "1385") || !eq(slips[0]["net"], "1085") || !eq(slips[1]["net"], "21000") || slips[0]["id"] != nil {
		t.Fatalf("draft slips = %v", slips)
	}
	a.expect(a.do("PUT", base+"/hr-pay-runs/"+runID, owner, obj{"adjustments": []obj{
		{"contractor_id": sid, "type_id": types["TRAVEL"], "amount": "100"},
	}}), 200, "adjust")
	other := a.expect(a.do("POST", base+"/hr-contractors", owner, obj{"code": "C003", "name": "ไม่มีงาน", "tax_type": "individual"}), 201, "idle").id()
	a.expect(a.do("PUT", base+"/hr-pay-runs/"+runID, owner, obj{"adjustments": []obj{{"contractor_id": other, "type_id": types["TRAVEL"], "amount": "1"}}}), 422, "no work in run")
	run = a.expect(a.do("PUT", base+"/hr-pay-runs/"+runID, owner, obj{"description": "งวด 1–15 ธ.ค.", "adjustments": []obj{
		{"contractor_id": sid, "type_id": types["TRAVEL"], "amount": "100"},
		{"contractor_id": sid, "type_id": types["FINE"], "amount": "500", "note": "ทำของเสียหาย"},
	}}), 200, "adjust 2").data()
	// 1,385 + 100 - 500 - เงินเบิก 300 = 685
	if sl := objs(run["slips"])[0]; !eq(sl["net"], "685") || !eq(sl["additions"], "100") || !eq(sl["deductions"], "500") || !eq(sl["advance"], "300") ||
		!eq(sl["wht_estimate"], "20.55") || len(objs(sl["advances"])) != 1 {
		t.Fatalf("slip after adjustments = %v", sl)
	}

	// ---------- อนุมัติ ----------
	run = a.expect(a.do("POST", base+"/hr-pay-runs/"+runID+"/approve", owner, nil), 200, "approve").data()
	if run["status"] != "approved" || !eq(run["totals"].(obj)["net"], "21685") || objs(run["slips"])[0]["id"] == nil || run["entry"] == nil {
		t.Fatalf("approved = %v", run)
	}
	entry := a.expect(a.do("GET", base+"/journal-entries/"+run["entry"].(obj)["id"].(string), owner, nil), 200, "entry").data()
	byProject := map[string]string{}
	credits := map[string]string{}
	for _, l := range objs(entry["lines"]) {
		if p, ok := l["project_site_id"].(string); ok {
			byProject[p] = l["debit"].(string)
		}
		if l["credit"] != "0" {
			credits[l["account"].(obj)["code"].(string)] = l["credit"].(string)
		}
	}
	if !eq(byProject[pA], "3750") || !eq(byProject[pB], "18635") || !eq(credits["2102020100"], "21685") ||
		!eq(credits["4206000000"], "500") || !eq(credits["1103020300"], "300") {
		t.Fatalf("entry lines = %v", entry["lines"])
	}
	day("2026-12-01", []obj{work(sid, pA, nil)}, 422, "period locked")
	if g := a.expect(a.do("GET", base+"/hr-advances/"+adv["id"].(string), owner, nil), 200, "advance after approve").data(); g["outstanding"] != "0" || len(objs(g["deductions"])) != 1 {
		t.Fatalf("advance after approve = %v", g)
	}
	a.expect(a.do("POST", base+"/hr-advances/"+adv["id"].(string)+"/cancel", owner, nil), 422, "cancel deducted advance")
	a.expect(a.do("DELETE", base+"/hr-jobs/"+job["id"].(string), owner, nil), 422, "job in locked period")

	// ---------- การเงินจ่าย ----------
	wht := a.expect(a.do("POST", base+"/withholding-tax-types", owner, obj{"code": "LABOR", "name": "ค่าจ้างทำของ", "rate": "3", "income_type": "3_tres"}), 201, "wht").id()
	open := objs(a.expect(a.do("GET", base+"/payments/open-pay-slips?contractor_id="+sid, owner, nil), 200, "open slips").body["data"])
	if len(open) != 1 || !eq(open[0]["outstanding"], "685") || open[0]["wht_rate"] != "3" || open[0]["document_no"] != "WG2026-000001" {
		t.Fatalf("open slips = %v", open)
	}
	pay := func(cid, slip, amount, net, date string, status int, what string) resp {
		return a.expect(a.do("POST", base+"/payments", owner, obj{"kind": "contractor", "contractor_id": cid, "date": date,
			"lines":   []obj{{"invoice_id": slip, "amount": amount, "wht_type_id": wht}},
			"methods": []obj{{"cash_account_id": bank, "amount": net}}}), status, what)
	}
	pay(sid, open[0]["id"].(string), "685", "664.45", "2026-12-14", 422, "pay before period end")
	p1 := pay(sid, open[0]["id"].(string), "685", "664.45", "2026-12-16", 201, "pay somchai").data()
	if p1["kind"] != "contractor" || p1["party"].(obj)["tax_type"] != "individual" || p1["wht_certificate_no"] == nil {
		t.Fatalf("payment = %v", p1)
	}
	acmeSlip := objs(a.expect(a.do("GET", base+"/payments/open-pay-slips?contractor_id="+aid, owner, nil), 200, "acme open").body["data"])[0]["id"].(string)
	pay(aid, acmeSlip, "30000", "29100", "2026-12-16", 422, "overpay")
	pay(sid, acmeSlip, "1000", "970", "2026-12-16", 422, "slip of another contractor")
	p2 := pay(aid, acmeSlip, "10000", "9700", "2026-12-16", 201, "pay acme part").data()
	whtReport := func(form string) obj {
		return a.expect(a.do("GET", base+"/reports?book=withholding-tax&start_date=2026-12-01&end_date=2026-12-31&form="+form, owner, nil), 200, "wht "+form).data()
	}
	if r := whtReport("pnd3"); !eq(r["total_wht"], "20.55") {
		t.Fatalf("pnd3 = %v", r)
	}
	if r := whtReport("pnd53"); !eq(r["total_wht"], "300") {
		t.Fatalf("pnd53 = %v", r)
	}
	a.expect(a.do("POST", base+"/hr-pay-runs/"+runID+"/cancel", owner, nil), 422, "cancel with payments")

	// ---------- รายงาน ----------
	report := func(book, extra string) obj {
		return a.expect(a.do("GET", base+"/reports?book="+book+"&start_date=2026-12-01&end_date=2026-12-31"+extra, owner, nil), 200, book).data()
	}
	if r := report("hr-attendance", ""); !eq(r["days"], "5.5") || !eq(r["ot_hours"], "3.5") || len(objs(r["rows"])) != 5 {
		t.Fatalf("attendance = %v", r)
	}
	if r := report("hr-project-labor", ""); !eq(r["totals"].(obj)["total"], "22385") || objs(r["rows"])[0]["project"].(obj)["code"] != "PA" {
		t.Fatalf("project labor = %v", r)
	}
	if r := report("hr-project-labor", "&project_site_id="+pB); !eq(r["totals"].(obj)["lump_sum"], "18000") || len(objs(r["rows"])) != 2 {
		t.Fatalf("project labor B = %v", r)
	}
	if r := report("hr-contractor-summary", ""); !eq(r["totals"].(obj)["paid"], "10685") || !eq(r["totals"].(obj)["advance"], "300") || !eq(r["totals"].(obj)["outstanding"], "11000") {
		t.Fatalf("contractor summary = %v", r)
	}
	if r := a.expect(a.do("GET", base+"/reports?book=hr-outstanding", owner, nil), 200, "outstanding").data(); len(objs(r["rows"])) != 1 || !eq(r["outstanding"], "11000") {
		t.Fatalf("outstanding = %v", r)
	}

	// ---------- ยกเลิกใบจ่าย -> ค้างกลับ; ยกเลิกใบสรุปค่าแรง -> กลับรายการ + ปลดล็อก ----------
	for _, p := range []obj{p1, p2} {
		a.expect(a.do("PATCH", base+"/payments/"+p["id"].(string), owner, obj{"status": "cancelled"}), 200, "cancel payment")
	}
	if open = objs(a.expect(a.do("GET", base+"/payments/open-pay-slips?contractor_id="+sid, owner, nil), 200, "open again").body["data"]); len(open) != 1 || !eq(open[0]["outstanding"], "685") {
		t.Fatalf("open after cancel = %v", open)
	}
	run = a.expect(a.do("POST", base+"/hr-pay-runs/"+runID+"/cancel", owner, nil), 200, "cancel run").data()
	if run["status"] != "cancelled" {
		t.Fatalf("cancelled run = %v", run)
	}
	if e := a.expect(a.do("GET", base+"/journal-entries/"+run["entry"].(obj)["id"].(string), owner, nil), 200, "entry").data(); e["reversed_by_id"] == nil {
		t.Fatalf("entry not reversed = %v", e)
	}
	day("2026-12-01", []obj{work(sid, pA, obj{"ot_hours": "2"}), work(aid, pA, nil)}, 200, "period unlocked")
	if g := a.expect(a.do("GET", base+"/hr-advances/"+adv["id"].(string), owner, nil), 200, "advance after run cancel").data(); g["outstanding"] != "300" {
		t.Fatalf("advance after run cancel = %v", g)
	}
	a.expect(a.do("POST", base+"/hr-pay-runs", owner, obj{"period_start": "2026-12-01"}), 201, "new run after cancel")
}

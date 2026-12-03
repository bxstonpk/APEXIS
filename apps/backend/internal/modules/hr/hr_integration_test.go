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
	hrm := hr.New(db, idm, org, led)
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

// TestContractorPayroll: ผู้รับเหมา + อัตรา -> ลงงาน (1 วัน 1 โครงการ, ครึ่งวัน, OT) + งานเหมา -> ใบสรุปค่าแรงรายครึ่งเดือน
// (ร่างคำนวณสด, เงินบวก / หัก) -> อนุมัติ (ลงบัญชีแยกโครงการ, ล็อกรอบ) -> การเงินจ่าย (ภาษีหัก ณ ที่จ่าย ภ.ง.ด.3 / 53)
// -> รายงาน -> ยกเลิกใบจ่าย / ใบสรุปค่าแรง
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
	if types["TRAVEL"] == "" || types["ADVANCE"] == "" || types["FINE"] == "" {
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

	// ---------- ลงงาน ----------
	sheet := func(projectID string, entries []obj, status int, what string) resp {
		return a.expect(a.do("PUT", base+"/hr-timesheets", owner, obj{"project_site_id": projectID, "from": "2026-12-01", "to": "2026-12-15", "entries": entries}), status, what)
	}
	sheetA := []obj{
		{"contractor_id": sid, "date": "2026-12-01", "ot_hours": "2"},
		{"contractor_id": sid, "date": "2026-12-02", "days": "0.5"},
		{"contractor_id": aid, "date": "2026-12-01"}, {"contractor_id": aid, "date": "2026-12-02"}, {"contractor_id": aid, "date": "2026-12-03"},
	}
	if e := sheet(pA, sheetA, 200, "sheet A").data(); len(objs(e["entries"])) != 5 || e["project"].(obj)["code"] != "PA" {
		t.Fatalf("sheet A = %v", e)
	}
	sheet(pB, []obj{{"contractor_id": sid, "date": "2026-12-01"}}, 409, "same day, other project")
	sheet(pB, []obj{{"contractor_id": sid, "date": "2026-12-03", "days": "0.7"}}, 400, "days not 1 / 0.5")
	sheet(pB, []obj{{"contractor_id": sid, "date": "2026-12-03"}, {"contractor_id": sid, "date": "2026-12-03"}}, 409, "duplicate in sheet")
	sheet(pC, []obj{{"contractor_id": sid, "date": "2026-12-04"}}, 422, "project not active")
	sheet(pB, []obj{{"contractor_id": sid, "date": "2026-12-03", "ot_hours": "1.5"}}, 200, "sheet B")
	a.expect(a.do("PUT", base+"/hr-timesheets", owner, obj{"project_site_id": pA, "from": "2026-12-01", "to": "2027-01-15", "entries": []obj{}}), 400, "range > 31 days")
	got := a.expect(a.do("GET", base+"/hr-timesheets?project_site_id="+pA+"&from=2026-12-01&to=2026-12-15", owner, nil), 200, "get A").data()
	if es := objs(got["elsewhere"]); len(es) != 1 || es[0]["project"].(obj)["code"] != "PB" || es[0]["date"] != "2026-12-03" {
		t.Fatalf("elsewhere = %v", got["elsewhere"])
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
	// C001: A 1.5 วัน × 400 + OT 2 × 75 = 750; B 1 × 500 + 1.5 × 90 = 635 -> 1,385
	// C002: A 3 × 1,000 = 3,000; B งานเหมา 18,000 -> 21,000
	if len(slips) != 2 || slips[0]["contractor"].(obj)["code"] != "C001" || !eq(slips[0]["net"], "1385") || !eq(slips[1]["net"], "21000") || slips[0]["id"] != nil {
		t.Fatalf("draft slips = %v", slips)
	}
	a.expect(a.do("PUT", base+"/hr-pay-runs/"+runID, owner, obj{"adjustments": []obj{
		{"contractor_id": sid, "type_id": types["TRAVEL"], "amount": "100"},
	}}), 200, "adjust")
	other := a.expect(a.do("POST", base+"/hr-contractors", owner, obj{"code": "C003", "name": "ไม่มีงาน", "tax_type": "individual"}), 201, "idle").id()
	a.expect(a.do("PUT", base+"/hr-pay-runs/"+runID, owner, obj{"adjustments": []obj{{"contractor_id": other, "type_id": types["TRAVEL"], "amount": "1"}}}), 422, "no work in run")
	run = a.expect(a.do("PUT", base+"/hr-pay-runs/"+runID, owner, obj{"description": "งวด 1–15 ธ.ค.", "adjustments": []obj{
		{"contractor_id": sid, "type_id": types["TRAVEL"], "amount": "100"},
		{"contractor_id": sid, "type_id": types["ADVANCE"], "amount": "500", "note": "เบิก 5 ธ.ค."},
	}}), 200, "adjust 2").data()
	if sl := objs(run["slips"])[0]; !eq(sl["net"], "985") || !eq(sl["additions"], "100") || !eq(sl["deductions"], "500") || !eq(sl["wht_estimate"], "29.55") {
		t.Fatalf("slip after adjustments = %v", sl)
	}

	// ---------- อนุมัติ ----------
	run = a.expect(a.do("POST", base+"/hr-pay-runs/"+runID+"/approve", owner, nil), 200, "approve").data()
	if run["status"] != "approved" || !eq(run["totals"].(obj)["net"], "21985") || objs(run["slips"])[0]["id"] == nil || run["entry"] == nil {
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
	if !eq(byProject[pA], "3750") || !eq(byProject[pB], "18635") || !eq(credits["2102020100"], "21985") || !eq(credits["1103020300"], "500") {
		t.Fatalf("entry lines = %v", entry["lines"])
	}
	sheet(pA, sheetA, 422, "period locked")
	a.expect(a.do("DELETE", base+"/hr-jobs/"+job["id"].(string), owner, nil), 422, "job in locked period")

	// ---------- การเงินจ่าย ----------
	bank := a.expect(a.do("POST", base+"/cash-accounts", owner, obj{"code": "BANK", "name": "ธนาคาร", "type": "bank", "bank_name": "KBANK",
		"account_no": "111-1-11111-1", "gl_account_id": acc["1101030100"]}), 201, "bank").id()
	wht := a.expect(a.do("POST", base+"/withholding-tax-types", owner, obj{"code": "LABOR", "name": "ค่าจ้างทำของ", "rate": "3", "income_type": "3_tres"}), 201, "wht").id()
	open := objs(a.expect(a.do("GET", base+"/payments/open-pay-slips?contractor_id="+sid, owner, nil), 200, "open slips").body["data"])
	if len(open) != 1 || !eq(open[0]["outstanding"], "985") || open[0]["wht_rate"] != "3" || open[0]["document_no"] != "WG2026-000001" {
		t.Fatalf("open slips = %v", open)
	}
	pay := func(cid, slip, amount, net, date string, status int, what string) resp {
		return a.expect(a.do("POST", base+"/payments", owner, obj{"kind": "contractor", "contractor_id": cid, "date": date,
			"lines":   []obj{{"invoice_id": slip, "amount": amount, "wht_type_id": wht}},
			"methods": []obj{{"cash_account_id": bank, "amount": net}}}), status, what)
	}
	pay(sid, open[0]["id"].(string), "985", "955.45", "2026-12-14", 422, "pay before period end")
	p1 := pay(sid, open[0]["id"].(string), "985", "955.45", "2026-12-16", 201, "pay somchai").data()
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
	if r := whtReport("pnd3"); !eq(r["total_wht"], "29.55") {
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
	if r := report("hr-attendance", ""); !eq(r["days"], "5.5") || !eq(r["ot_hours"], "3.5") || len(objs(r["rows"])) != 3 {
		t.Fatalf("attendance = %v", r)
	}
	if r := report("hr-project-labor", ""); !eq(r["totals"].(obj)["total"], "22385") || objs(r["rows"])[0]["project"].(obj)["code"] != "PA" {
		t.Fatalf("project labor = %v", r)
	}
	if r := report("hr-project-labor", "&project_site_id="+pB); !eq(r["totals"].(obj)["lump_sum"], "18000") || len(objs(r["rows"])) != 2 {
		t.Fatalf("project labor B = %v", r)
	}
	if r := report("hr-contractor-summary", ""); !eq(r["totals"].(obj)["paid"], "10985") || !eq(r["totals"].(obj)["outstanding"], "11000") {
		t.Fatalf("contractor summary = %v", r)
	}
	if r := a.expect(a.do("GET", base+"/reports?book=hr-outstanding", owner, nil), 200, "outstanding").data(); len(objs(r["rows"])) != 1 || !eq(r["outstanding"], "11000") {
		t.Fatalf("outstanding = %v", r)
	}

	// ---------- ยกเลิกใบจ่าย -> ค้างกลับ; ยกเลิกใบสรุปค่าแรง -> กลับรายการ + ปลดล็อก ----------
	for _, p := range []obj{p1, p2} {
		a.expect(a.do("PATCH", base+"/payments/"+p["id"].(string), owner, obj{"status": "cancelled"}), 200, "cancel payment")
	}
	if open = objs(a.expect(a.do("GET", base+"/payments/open-pay-slips?contractor_id="+sid, owner, nil), 200, "open again").body["data"]); len(open) != 1 || !eq(open[0]["outstanding"], "985") {
		t.Fatalf("open after cancel = %v", open)
	}
	run = a.expect(a.do("POST", base+"/hr-pay-runs/"+runID+"/cancel", owner, nil), 200, "cancel run").data()
	if run["status"] != "cancelled" {
		t.Fatalf("cancelled run = %v", run)
	}
	if e := a.expect(a.do("GET", base+"/journal-entries/"+run["entry"].(obj)["id"].(string), owner, nil), 200, "entry").data(); e["reversed_by_id"] == nil {
		t.Fatalf("entry not reversed = %v", e)
	}
	sheet(pA, sheetA, 200, "period unlocked")
	a.expect(a.do("POST", base+"/hr-pay-runs", owner, obj{"period_start": "2026-12-01"}), 201, "new run after cancel")
}

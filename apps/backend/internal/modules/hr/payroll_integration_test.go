package hr_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

// TestEmployeePayroll: พนักงาน (เดือนละครั้ง / 2 รอบ) + เงินเดือน + ค่าลดหย่อน -> ลงเวลา (สาย / OT) + ลา (สิทธิ์ / ไม่รับค่าจ้าง)
// -> เงินกู้ (ใบสำคัญจ่ายเงินสดย่อย) -> งวดเงินเดือน (ร่างคำนวณสด, เงินได้ / เงินหัก, หักเงินกู้) -> อนุมัติ (ลงบัญชีมิติแผนก, ล็อกลงเวลา)
// -> รอบ 2 ของเดือน (ประกันสังคม / กองทุนคิดทั้งเดือน) -> การเงินจ่ายทั้งงวด -> รายงาน / ไฟล์ยื่นแบบ -> ยกเลิก
func TestEmployeePayroll(t *testing.T) {
	a := setup(t)
	owner := a.user("owner@example.com")
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": "svc", "name": "Service", "business_type": "service"}), 201, "company").id()
	base := "/api/v1/companies/" + company
	a.expect(a.do("POST", base+"/fiscal-years", owner, obj{"year": 2026, "start_date": "2026-01-01"}), 201, "FY2026")
	acc := map[string]string{}
	for _, x := range objs(a.expect(a.do("GET", base+"/accounts/tree", owner, nil), 200, "tree").body["data"]) {
		acc[x["code"].(string)] = x["id"].(string)
	}
	dec := func(v any) decimal.Decimal { return decimal.RequireFromString(v.(string)) }
	eq := func(v any, want string) bool { return dec(v).Equal(decimal.RequireFromString(want)) }

	// ---------- ค่าตั้ง / ประเภทมาตรฐาน ----------
	ps := a.expect(a.do("GET", base+"/hr-payroll-settings", owner, nil), 200, "payroll settings").data()
	if ps["salary_account"].(obj)["code"] != "5301000000" || ps["salary_payable_account"].(obj)["code"] != "2102021200" ||
		ps["tax_payable_account"].(obj)["code"] != "2102021300" || !eq(ps["sso_ceiling"], "17500") || ps["work_start"] != "08:30" {
		t.Fatalf("provisioned payroll settings = %v", ps)
	}
	leaveTypes := map[string]string{}
	for _, x := range objs(a.expect(a.do("GET", base+"/hr-leave-types", owner, nil), 200, "leave types").body["data"]) {
		leaveTypes[x["code"].(string)] = x["id"].(string)
	}
	incomes := map[string]string{}
	for _, x := range objs(a.expect(a.do("GET", base+"/hr-income-types", owner, nil), 200, "income types").body["data"]) {
		incomes[x["code"].(string)] = x["id"].(string)
	}
	if leaveTypes["SICK"] == "" || leaveTypes["UNPAID"] == "" || incomes["BONUS"] == "" || incomes["FINE"] == "" {
		t.Fatalf("provisioned types = %v / %v", leaveTypes, incomes)
	}
	a.expect(a.do("DELETE", base+"/hr-leave-types/"+leaveTypes["UNPAID"], owner, nil), 204, "delete unused leave type")
	unpaid := a.expect(a.do("POST", base+"/hr-leave-types", owner, obj{"code": "UNPAID", "name": "ลาไม่รับค่าจ้าง", "paid": false}), 201, "leave type").id()
	a.expect(a.do("POST", base+"/hr-leave-types", owner, obj{"code": "UNPAID", "name": "x"}), 409, "duplicate leave type")

	// ---------- พนักงาน / เงินเดือน ----------
	dept := a.expect(a.do("POST", base+"/departments", owner, obj{"code": "ADM", "name": "บริหาร"}), 201, "department").id()
	emp := func(body obj, status int, what string) resp {
		return a.expect(a.do("POST", base+"/hr-employees", owner, body), status, what)
	}
	e1 := emp(obj{"code": "e001", "title": "นาย", "first_name": "สมชาย", "last_name": "ใจดี", "national_id": "1-1001-00001-00-1",
		"department_id": dept, "start_date": "2026-01-01", "schedule": "monthly", "bank": obj{"bank_name": "KBANK", "account_no": "111"}}, 201, "e001").data()
	if e1["code"] != "E001" || e1["national_id"] != "1100100001001" || e1["sso_enrolled"] != true || e1["department"].(obj)["code"] != "ADM" || e1["salary"] != nil {
		t.Fatalf("employee = %v", e1)
	}
	e2 := emp(obj{"code": "E002", "title": "นางสาว", "first_name": "สมหญิง", "last_name": "ขยัน", "national_id": "1100100001002",
		"start_date": "2026-01-01", "schedule": "semimonthly", "pf_rate": "5", "pf_employer": "5"}, 201, "e002").data()
	emp(obj{"code": "E003", "first_name": "x", "last_name": "y", "national_id": "1100100001001", "start_date": "2026-01-01", "schedule": "monthly"}, 409, "duplicate national id")
	emp(obj{"code": "E003", "first_name": "x", "last_name": "y", "national_id": "1100100001003", "start_date": "2026-01-01", "schedule": "weekly"}, 400, "bad schedule")
	emp(obj{"code": "E003", "first_name": "x", "last_name": "y", "national_id": "1100100001003", "start_date": "2026-01-01", "schedule": "monthly", "pf_rate": "20"}, 400, "pf > 15")
	id1, id2 := e1["id"].(string), e2["id"].(string)
	salary := func(id string, body obj, status int, what string) {
		a.expect(a.do("POST", base+"/hr-employees/"+id+"/salaries", owner, body), status, what)
	}
	salary(id1, obj{"effective_from": "2026-01-01", "amount": "40000"}, 201, "salary e001")
	salary(id1, obj{"effective_from": "2026-12-01", "amount": "50000", "note": "ปรับเงินเดือน"}, 201, "raise e001")
	salary(id1, obj{"effective_from": "2026-12-01", "amount": "1"}, 409, "duplicate salary date")
	salary(id2, obj{"effective_from": "2026-01-01", "amount": "20000"}, 201, "salary e002")
	if e := a.expect(a.do("GET", base+"/hr-employees?q=สมชาย", owner, nil), 200, "search").body; len(objs(e["data"])) != 1 {
		t.Fatalf("search = %v", e)
	}
	al := a.expect(a.do("PUT", base+"/hr-employees/"+id1+"/allowances/2026", owner, obj{"spouse": true, "children": 1, "life_insurance": "10000"}), 200, "allowance").data()
	if al["spouse"] != true || al["children"] != float64(1) || al["life_insurance"] != "10000" {
		t.Fatalf("allowance = %v", al)
	}
	a.expect(a.do("PUT", base+"/hr-employees/"+id1+"/allowances/2026", owner, obj{"parents": 5}), 400, "parents > 4")

	// ---------- ลงเวลา / ลา ----------
	ts := a.expect(a.do("PUT", base+"/hr-time-sheets", owner, obj{"date": "2026-12-01", "entries": []obj{
		{"employee_id": id1, "check_in": "08:45", "check_out": "19:30", "ot_hours": "2"},
		{"employee_id": id2, "check_in": "08:20", "check_out": "17:30"},
	}}), 200, "time sheet").data()
	if rows := objs(ts["rows"]); len(rows) != 2 || rows[0]["entry"].(obj)["late_minutes"] != float64(15) || rows[0]["entry"].(obj)["ot_multiplier"] != "1.5" {
		t.Fatalf("time sheet = %v", ts)
	}
	a.expect(a.do("PUT", base+"/hr-time-sheets", owner, obj{"date": "2026-12-02", "entries": []obj{{"employee_id": id1, "check_in": "18:00", "check_out": "08:00"}}}), 400, "out before in")
	a.expect(a.do("PUT", base+"/hr-time-sheets", owner, obj{"date": "2026-12-02", "entries": []obj{{"employee_id": id1, "ot_hours": "1", "ot_multiplier": "4"}}}), 400, "bad multiplier")
	lv := a.expect(a.do("POST", base+"/hr-leaves", owner, obj{"employee_id": id1, "type_id": unpaid, "from": "2026-12-03", "to": "2026-12-03"}), 201, "unpaid leave").data()
	if lv["days"] != "1" || lv["paid"] != false || lv["locked"] != false {
		t.Fatalf("leave = %v", lv)
	}
	a.expect(a.do("POST", base+"/hr-leaves", owner, obj{"employee_id": id1, "type_id": leaveTypes["SICK"], "from": "2026-12-03", "to": "2026-12-04"}), 409, "overlapping leave")
	sick := a.expect(a.do("POST", base+"/hr-leaves", owner, obj{"employee_id": id1, "type_id": leaveTypes["SICK"], "from": "2026-12-07", "to": "2026-12-08", "days": "1.5"}), 201, "sick").id()
	a.expect(a.do("POST", base+"/hr-leaves/"+sick+"/cancel", owner, nil), 200, "cancel sick")
	if d := a.expect(a.do("GET", base+"/hr-time-sheets?date=2026-12-03", owner, nil), 200, "day with leave").data(); objs(d["rows"])[0]["leave"].(obj)["code"] != "UNPAID" {
		t.Fatalf("day with leave = %v", d)
	}
	bal := objs(a.expect(a.do("GET", base+"/reports?book=hr-leave-balances&year=2026&employee_id="+id1, owner, nil), 200, "leave balances").data()["rows"])
	for _, b := range bal {
		if b["type"].(obj)["code"] == "UNPAID" && b["used"] != "1" || b["type"].(obj)["code"] == "SICK" && (b["used"] != "0" || b["remain"] != "30") {
			t.Fatalf("leave balances = %v", bal)
		}
	}

	// ---------- เงินกู้พนักงาน (จ่ายจากเงินสดย่อย) ----------
	me := a.expect(a.do("GET", "/api/v1/me", owner, nil), 200, "me").data()["id"].(string)
	bank := a.expect(a.do("POST", base+"/cash-accounts", owner, obj{"code": "BANK", "name": "ธนาคาร", "type": "bank", "bank_name": "KBANK",
		"account_no": "111-1-11111-1", "gl_account_id": acc["1101030100"]}), 201, "bank").id()
	fund := a.expect(a.do("POST", base+"/petty-cash-funds", owner, obj{"code": "PC", "name": "เงินสดย่อย", "custodian_user_id": me, "imprest_amount": "5000"}), 201, "fund").id()
	est := a.expect(a.do("POST", base+"/petty-cash-replenishments", owner, obj{"fund_id": fund, "kind": "establish", "date": "2026-12-01"}), 201, "establish").id()
	a.expect(a.do("POST", base+"/payments", owner, obj{"kind": "petty_cash", "petty_cash_request_id": est, "date": "2026-12-01",
		"methods": []obj{{"cash_account_id": bank, "amount": "5000"}}}), 201, "fund paid")
	loan := a.expect(a.do("POST", base+"/hr-loans", owner, obj{"employee_id": id1, "date": "2026-12-05", "amount": "3000", "installment": "1000", "fund_id": fund}), 201, "loan").data()
	if loan["document_no"] != "LN2026-000001" || loan["outstanding"] != "3000" || loan["voucher"].(obj)["document_no"] == "" {
		t.Fatalf("loan = %v", loan)
	}
	a.expect(a.do("POST", base+"/hr-loans", owner, obj{"employee_id": id1, "date": "2026-12-05", "amount": "100", "installment": "200", "fund_id": fund}), 400, "installment > amount")

	// ---------- งวดเงินเดือน (เดือนละครั้ง) ----------
	a.expect(a.do("POST", base+"/hr-payrolls", owner, obj{"schedule": "monthly", "period_start": "2026-12-16"}), 400, "monthly from 16")
	run := a.expect(a.do("POST", base+"/hr-payrolls", owner, obj{"schedule": "monthly", "period_start": "2026-12-01"}), 201, "payroll").data()
	if run["document_no"] != "PY2026-000001" || run["period_end"] != "2026-12-31" || run["part"] != "full" || run["status"] != "draft" {
		t.Fatalf("payroll = %v", run)
	}
	a.expect(a.do("POST", base+"/hr-payrolls", owner, obj{"schedule": "monthly", "period_start": "2026-12-01"}), 409, "same period twice")
	runID := run["id"].(string)
	sl := objs(run["slips"])
	// E001: 50,000 - ลาไม่รับค่าจ้าง 1 วัน (50,000 / 30 = 1,666.67) + OT 2 ชม. × 1.5 × (50,000 / 30 / 8) = 625 -> 48,958.33
	// ประกันสังคม 17,500 × 5% = 875, หักเงินกู้งวดละ 1,000
	if len(sl) != 1 || sl[0]["employee"].(obj)["code"] != "E001" || sl[0]["id"] != nil || !eq(sl[0]["unpaid"], "1666.67") || !eq(sl[0]["ot"], "625") ||
		!eq(sl[0]["gross"], "48958.33") || !eq(sl[0]["sso"], "875") || !eq(sl[0]["loan"], "1000") || sl[0]["department"].(obj)["code"] != "ADM" {
		t.Fatalf("draft slip = %v", sl)
	}
	a.expect(a.do("PUT", base+"/hr-payrolls/"+runID, owner, obj{"lines": []obj{{"employee_id": id2, "type_id": incomes["BONUS"], "amount": "1"}}}), 422, "employee not in run")
	run = a.expect(a.do("PUT", base+"/hr-payrolls/"+runID, owner, obj{"description": "เงินเดือน ธ.ค.", "lines": []obj{
		{"employee_id": id1, "type_id": incomes["BONUS"], "amount": "500000"},
		{"employee_id": id1, "type_id": incomes["FINE"], "amount": "500"},
	}}), 200, "lines").data()
	s1 := objs(run["slips"])[0]
	net := dec(s1["gross"]).Sub(dec(s1["deductions"])).Sub(dec(s1["sso"])).Sub(dec(s1["pf"])).Sub(dec(s1["tax"])).Sub(dec(s1["loan"]))
	// ภาษี: ไม่มีเงินได้สะสมในปี -> เงินได้ทั้งปี = 48,958.33 + โบนัส 500,000 (ภาษีส่วนเพิ่มทั้งหมดในเดือนนี้)
	if !eq(s1["gross"], "548958.33") || !eq(s1["irregular"], "500000") || !eq(s1["deductions"], "500") || !dec(s1["tax"]).IsPositive() || !dec(s1["net"]).Equal(net) {
		t.Fatalf("slip with bonus = %v", s1)
	}

	// ---------- อนุมัติ ----------
	run = a.expect(a.do("POST", base+"/hr-payrolls/"+runID+"/approve", owner, nil), 200, "approve").data()
	if run["status"] != "approved" || objs(run["slips"])[0]["id"] == nil || run["entry"] == nil || len(objs(objs(run["slips"])[0]["loans"])) != 1 {
		t.Fatalf("approved = %v", run)
	}
	total := run["totals"].(obj)
	entry := a.expect(a.do("GET", base+"/journal-entries/"+run["entry"].(obj)["id"].(string), owner, nil), 200, "entry").data()
	credits, debits := map[string]decimal.Decimal{}, map[string]decimal.Decimal{}
	for _, l := range objs(entry["lines"]) {
		code := l["account"].(obj)["code"].(string)
		credits[code], debits[code] = credits[code].Add(dec(l["credit"])), debits[code].Add(dec(l["debit"]))
	}
	if !credits["2102021200"].Equal(dec(total["net"])) || !credits["2102020400"].Equal(decimal.NewFromInt(1750)) || !debits["5304000000"].Equal(decimal.NewFromInt(875)) ||
		!credits["2102021300"].Equal(dec(total["tax"])) || !credits["1104020000"].Equal(decimal.NewFromInt(1000)) || !credits["4206000000"].Equal(decimal.NewFromInt(500)) {
		t.Fatalf("entry lines = %v", entry["lines"])
	}
	a.expect(a.do("PUT", base+"/hr-time-sheets", owner, obj{"date": "2026-12-01", "entries": []obj{}}), 422, "time sheet locked")
	a.expect(a.do("POST", base+"/hr-leaves", owner, obj{"employee_id": id1, "type_id": leaveTypes["SICK"], "from": "2026-12-10", "to": "2026-12-10"}), 422, "leave locked")
	if l := a.expect(a.do("GET", base+"/hr-leaves/"+lv["id"].(string), owner, nil), 200, "leave locked flag").data(); l["locked"] != true {
		t.Fatalf("leave after approve = %v", l)
	}
	a.expect(a.do("POST", base+"/hr-loans/"+loan["id"].(string)+"/cancel", owner, nil), 422, "loan already deducted")
	if l := a.expect(a.do("GET", base+"/hr-loans/"+loan["id"].(string), owner, nil), 200, "loan").data(); l["outstanding"] != "2000" || len(objs(l["deductions"])) != 1 {
		t.Fatalf("loan after approve = %v", l)
	}

	// ---------- เดือนละ 2 รอบ ----------
	half := func(start string) obj {
		r := a.expect(a.do("POST", base+"/hr-payrolls", owner, obj{"schedule": "semimonthly", "period_start": start}), 201, "half "+start).data()
		return a.expect(a.do("POST", base+"/hr-payrolls/"+r["id"].(string)+"/approve", owner, nil), 200, "approve "+start).data()
	}
	// ยอดยกมา (เริ่มใช้ระบบเดือน ธ.ค.): ม.ค.–พ.ย. เงินได้ 1,100,000 ภาษี 95,000 ประกันสังคม 9,625 กองทุน 11,000
	op := a.expect(a.do("PUT", base+"/hr-employees/"+id2+"/allowances/2026", owner, obj{"opening": obj{"month": 11, "income": "1100000", "tax": "95000",
		"sso": "9625", "pf": "11000"}}), 200, "opening").data()["opening"].(obj)
	if op["month"] != float64(11) || op["income"] != "1100000" {
		t.Fatalf("opening = %v", op)
	}
	a.expect(a.do("PUT", base+"/hr-employees/"+id2+"/allowances/2026", owner, obj{"opening": obj{"month": 0, "income": "1"}}), 400, "opening amount without month")
	h1 := objs(half("2026-12-01")["slips"])[0]
	if !eq(h1["salary"], "10000") || !eq(h1["sso"], "0") || !eq(h1["pf"], "0") || !eq(h1["net"], "10000") {
		t.Fatalf("first half = %v", h1)
	}
	h2run := half("2026-12-16")
	h2 := objs(h2run["slips"])[0]
	// ประกันสังคมคิดจากค่าจ้างทั้งเดือน 20,000 (เพดาน 17,500) = 875; กองทุน 5% ของ 20,000 = 1,000 (นายจ้างสมทบเท่ากัน)
	// ภาษี: เงินได้ทั้งปี 1,100,000 + 20,000 - ค่าใช้จ่าย 100,000 - ส่วนตัว 60,000 - ประกันสังคม 10,500 - กองทุน 12,000 = 937,500
	// -> ภาษีทั้งปี 102,500 - หักแล้ว 95,000 = 7,500
	if !eq(h2["salary"], "10000") || !eq(h2["sso"], "875") || !eq(h2["pf"], "1000") || !eq(h2["pf_employer"], "1000") || !eq(h2["tax"], "7500") {
		t.Fatalf("second half = %v", h2)
	}

	// ---------- การเงินจ่ายทั้งงวด ----------
	open := objs(a.expect(a.do("GET", base+"/payments/open-payrolls", owner, nil), 200, "open payrolls").body["data"])
	if len(open) != 3 || open[0]["date"] != "2026-12-15" || open[1]["id"] != runID {
		t.Fatalf("open payrolls = %v", open)
	}
	pay := func(id, amount, date string, status int, what string) resp {
		return a.expect(a.do("POST", base+"/payments", owner, obj{"kind": "payroll", "date": date, "lines": []obj{{"invoice_id": id, "amount": amount}},
			"methods": []obj{{"cash_account_id": bank, "amount": amount}}}), status, what)
	}
	pay(runID, "100", "2026-12-31", 422, "partial payroll payment")
	pay(runID, total["net"].(string), "2026-12-30", 422, "paid before period end")
	p := pay(runID, total["net"].(string), "2026-12-31", 201, "pay payroll").data()
	if p["kind"] != "payroll" {
		t.Fatalf("payment = %v", p)
	}
	pay(runID, total["net"].(string), "2026-12-31", 422, "paid twice")
	if r := a.expect(a.do("GET", base+"/hr-payrolls/"+runID, owner, nil), 200, "paid run").data(); r["payment"] == nil {
		t.Fatalf("run after payment = %v", r)
	}
	a.expect(a.do("POST", base+"/hr-payrolls/"+runID+"/cancel", owner, nil), 422, "cancel paid payroll")
	a.expect(a.do("PATCH", base+"/payments/"+p["id"].(string), owner, obj{"status": "cancelled"}), 200, "cancel payment")
	if r := a.expect(a.do("GET", base+"/hr-payrolls/"+runID, owner, nil), 200, "unpaid run").data(); r["payment"] != nil {
		t.Fatalf("run after payment cancel = %v", r)
	}
	pay(runID, total["net"].(string), "2026-12-31", 201, "pay again")

	// ---------- รายงาน / ไฟล์ยื่นแบบ ----------
	pnd1 := a.expect(a.do("GET", base+"/reports?book=hr-pnd1&month=2026-12", owner, nil), 200, "pnd1").data()
	if rows := objs(pnd1["rows"]); len(rows) != 2 || !dec(pnd1["tax"]).Equal(dec(total["tax"]).Add(decimal.NewFromInt(7500))) || rows[0]["national_id"] != "1100100001001" {
		t.Fatalf("pnd1 = %v", pnd1)
	}
	sso := a.expect(a.do("GET", base+"/reports?book=hr-sso&month=2026-12", owner, nil), 200, "sso").data()
	if rows := objs(sso["rows"]); len(rows) != 2 || !eq(sso["employee_contribution"], "1750") || !eq(rows[1]["wage"], "17500") {
		t.Fatalf("sso = %v", sso)
	}
	reg := a.expect(a.do("GET", base+"/reports?book=hr-payroll-register&start_date=2026-12-01&end_date=2026-12-31", owner, nil), 200, "register").data()
	if rows := objs(reg["rows"]); len(rows) != 3 || rows[0]["department"].(obj)["code"] != "ADM" {
		t.Fatalf("register = %v", reg)
	}
	// ภ.ง.ด.1ก / 50 ทวิ รวมยอดยกมา
	if r := objs(a.expect(a.do("GET", base+"/reports?book=hr-pnd1a&year=2026&employee_id="+id2, owner, nil), 200, "pnd1a").data()["rows"]); len(r) != 1 ||
		!eq(r[0]["income"], "1120000") || !eq(r[0]["tax"], "102500") || !eq(r[0]["sso"], "10500") || !eq(r[0]["pf"], "12000") {
		t.Fatalf("pnd1a = %v", r)
	}
	download := func(path string) string {
		req, _ := http.NewRequest("GET", a.srv.URL+base+path, nil)
		req.Header.Set("Authorization", "Bearer "+owner)
		res, err := http.DefaultClient.Do(req)
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("download %s: %v %v", path, err, res)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b)
	}
	if txt := download("/hr-payroll-exports/pnd1?month=2026-12"); !strings.HasPrefix(txt, "1|1100100001001|นาย|สมชาย|ใจดี|") || strings.Count(txt, "\r\n") != 2 {
		t.Fatalf("pnd1 export = %q", txt)
	}
	if txt := download("/hr-payroll-exports/sso?month=2026-12"); !strings.HasPrefix(txt, "1") || strings.Count(txt, "\r\n") != 3 {
		t.Fatalf("sso export = %q", txt)
	}

	// ---------- ยกเลิกงวด (ยังไม่จ่าย) — คืนยอดเงินกู้ / ปลดล็อก ----------
	c := a.expect(a.do("POST", base+"/hr-payrolls/"+h2run["id"].(string)+"/cancel", owner, nil), 200, "cancel second half").data()
	if c["status"] != "cancelled" {
		t.Fatalf("cancelled = %v", c)
	}
	half("2026-12-16")
}

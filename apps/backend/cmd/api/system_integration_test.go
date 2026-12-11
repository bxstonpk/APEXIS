package main

// System integration test ก่อนปล่อย release: บูตแอปทั้งระบบด้วย wiring เดียวกับ production (newApp + migrations())
// บน schema ใหม่ แล้วเดินสถานการณ์เริ่มใช้ระบบจริงข้าม module ตาม docs/10-go-live.md:
// ตั้งบริษัท -> ข้อมูลหลัก -> ยอดยกมาทุกชนิด -> ตรวจหลังลงยอด -> ซื้อ / ขาย / รับ / จ่าย / ค่าเสื่อม / กระทบยอด -> ตรวจงบ
// รันด้วย IDENTITY_TEST_DSN (ไม่ได้ตั้ง = skip)

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/platform/migrate"
)

type sysObj = map[string]any

type sysResp struct {
	status int
	body   sysObj
}

func (r sysResp) data() sysObj { return r.body["data"].(sysObj) }
func (r sysResp) id() string   { return r.data()["id"].(string) }
func (r sysResp) list() []sysObj {
	return sysObjs(r.body["data"])
}

func sysObjs(v any) []sysObj {
	var out []sysObj
	for _, x := range v.([]any) {
		out = append(out, x.(sysObj))
	}
	return out
}

type sysAPI struct {
	t   *testing.T
	srv *httptest.Server
}

func (a sysAPI) do(method, path, token string, body any) sysResp {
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
	out := sysResp{status: res.StatusCode, body: sysObj{}}
	_ = json.NewDecoder(res.Body).Decode(&out.body)
	return out
}

func (a sysAPI) expect(r sysResp, status int, what string) sysResp {
	a.t.Helper()
	if r.status != status {
		a.t.Fatalf("%s: status = %d, want %d, body = %v", what, r.status, status, r.body)
	}
	return r
}

func dec(t *testing.T, v any) decimal.Decimal {
	t.Helper()
	if v == nil {
		return decimal.Zero
	}
	d, err := decimal.NewFromString(v.(string))
	if err != nil {
		t.Fatalf("not a decimal: %v", v)
	}
	return d
}

func TestSystemGoLive(t *testing.T) {
	db := openSchema(t, "apexis_system")
	if _, err := migrate.Run(context.Background(), db, migrations()); err != nil {
		t.Fatal(err)
	}
	mux, _, err := newApp(db, appConfig{
		JWTSecret: []byte("system-test-secret-system-test-secret!"), JWTIssuer: "test", BcryptCost: 4,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	a := sysAPI{t: t, srv: srv}
	eq := func(v any, want string, what string) {
		t.Helper()
		if !dec(t, v).Equal(decimal.RequireFromString(want)) {
			t.Fatalf("%s = %v, want %s", what, v, want)
		}
	}

	// ---------- ระบบ + ผู้ใช้ ----------
	a.expect(a.do("GET", "/healthz", "", nil), 200, "healthz")
	user := func(email string) string {
		t.Helper()
		a.expect(a.do("POST", "/api/v1/users", "", sysObj{"email": email, "name": email, "password": "secret-pass-1"}), 201, "register "+email)
		return a.expect(a.do("POST", "/api/v1/auth/tokens", "", sysObj{"email": email, "password": "secret-pass-1"}), 201, "login "+email).data()["access_token"].(string)
	}
	owner, outsider := user("owner@example.com"), user("outsider@example.com")
	if perms := a.expect(a.do("GET", "/api/v1/permissions", owner, nil), 200, "permission catalog").body["data"]; len(perms.([]any)) == 0 {
		t.Fatal("permission catalog is empty")
	}

	// ---------- 10.2 เตรียม: บริษัท (ผังมาตรฐาน + ค่าตั้งทุกแอป) / ปีบัญชี / ข้อมูลหลัก ----------
	company := a.expect(a.do("POST", "/api/v1/companies", owner, sysObj{"code": "golive", "name": "Go-Live Trading", "business_type": "trading"}), 201, "company").id()
	base := "/api/v1/companies/" + company
	a.expect(a.do("POST", base+"/fiscal-years", owner, sysObj{"year": 2026, "start_date": "2026-01-01"}), 201, "FY2026")
	a.expect(a.do("GET", base+"/journal-entries", outsider, nil), 403, "outsider")
	a.expect(a.do("GET", base+"/journal-entries", "", nil), 401, "anonymous")

	acc := func(code string) string {
		t.Helper()
		for _, x := range a.expect(a.do("GET", base+"/accounts?q="+code, owner, nil), 200, "account "+code).list() {
			if x["code"] == code {
				return x["id"].(string)
			}
		}
		t.Fatalf("account %s not in the default chart", code)
		return ""
	}
	gen := ""
	for _, j := range a.expect(a.do("GET", base+"/journals", owner, nil), 200, "journals").list() {
		if j["code"] == "GEN" {
			gen = j["id"].(string)
		}
	}
	if gen == "" {
		t.Fatal("GEN journal not provisioned")
	}
	const (
		cashGL, bankGL, arGL, apGL = "1101010100", "1101030100", "1103010100", "2102010000"
		stockGL, buildingGL        = "1105040000", "1206020000"
		accumGL, suspenseGL        = "1206050000", "6400000000"
		capitalGL, retainedGL      = "3100000000", "3302000000"
	)
	suspense := acc(suspenseGL)

	pcs := a.expect(a.do("POST", base+"/uoms", owner, sysObj{"code": "PCS", "name": "ชิ้น"}), 201, "uom").id()
	itemA := a.expect(a.do("POST", base+"/items", owner, sysObj{"code": "A", "name": "สินค้า A", "uom_id": pcs}), 201, "item A").id()
	itemB := a.expect(a.do("POST", base+"/items", owner, sysObj{"code": "B", "name": "สินค้า B", "uom_id": pcs}), 201, "item B").id()
	wh := a.expect(a.do("POST", base+"/warehouses", owner, sysObj{"code": "WH", "name": "คลังหลัก"}), 201, "warehouse").id()
	cust := a.expect(a.do("POST", base+"/customers", owner, sysObj{"code": "C1", "name": "ลูกค้า หนึ่ง", "tax_id": "0105551234567",
		"tax_type": "juristic", "payment_term_days": 30}), 201, "customer").id()
	sup := a.expect(a.do("POST", base+"/suppliers", owner, sysObj{"code": "V1", "name": "ผู้ขาย หนึ่ง", "tax_id": "0105559999999",
		"tax_type": "juristic", "vat_registered": true, "payment_term_days": 30}), 201, "supplier").id()
	bank := a.expect(a.do("POST", base+"/cash-accounts", owner, sysObj{"code": "KBANK", "name": "กสิกร ออมทรัพย์", "type": "bank",
		"bank_name": "KBANK", "account_no": "230-3-13995-0", "gl_account_id": acc(bankGL)}), 201, "bank").id()

	// ---------- 10.3 ข้อ 1: งบทดลองยกมา — ลูกหนี้ / เจ้าหนี้ลงบัญชีพัก ----------
	// สินค้า 30,000 = A 100 @ 200 + B 50 @ 200; ลูกหนี้ 107,000 - เจ้าหนี้ 53,500 = บัญชีพัก 53,500
	ln := func(code, debit, credit string) sysObj {
		return sysObj{"account_code": code, "debit": debit, "credit": credit}
	}
	ob := a.expect(a.do("POST", base+"/opening-balances", owner, sysObj{"journal_id": gen, "date": "2026-01-01", "description": "ยอดยกมา",
		"lines": []sysObj{
			ln(cashGL, "50000", "0"), ln(bankGL, "200000", "0"), ln(stockGL, "30000", "0"),
			ln(buildingGL, "2400000", "0"), ln(accumGL, "0", "720000"), ln(suspenseGL, "53500", "0"),
			ln(capitalGL, "0", "1000000"), ln(retainedGL, "0", "1013500"),
		}}), 201, "opening trial balance").data()
	if ob["is_opening"] != true || ob["status"] != "posted" {
		t.Fatalf("opening entry = %v", ob)
	}
	suspenseLeft := func() []sysObj {
		t.Helper()
		return sysObjs(a.expect(a.do("GET", base+"/opening-balances", owner, nil), 200, "opening").data()["suspense"])
	}
	if s := suspenseLeft(); len(s) != 1 {
		t.Fatalf("suspense before AR/AP = %v", s)
	}

	// ---------- ข้อ 2–3: ลูกหนี้ / เจ้าหนี้ยกมา (บัญชีคู่ = บัญชีพัก) ----------
	ar := a.expect(a.do("POST", base+"/sales-openings/import", owner, sysObj{"offset_account_id": suspense, "items": []sysObj{
		{"customer_code": "C1", "date": "2026-01-01", "due_date": "2025-12-15", "reference": "OLD-IV-1", "amount": "70000"},
		{"customer_code": "C1", "date": "2026-01-01", "due_date": "2026-01-20", "reference": "OLD-IV-2", "amount": "37000"},
	}}), 201, "AR openings").body["data"].([]any)
	arOld := ar[0].(sysObj)["id"].(string)
	ap := a.expect(a.do("POST", base+"/purchase-openings", owner, sysObj{"supplier_id": sup, "supplier_invoice_no": "V-OLD-1",
		"date": "2026-01-01", "due_date": "2026-01-25", "amount": "53500", "offset_account_id": suspense}), 201, "AP opening").id()
	for _, s := range suspenseLeft() {
		eq(s["balance"], "0", "suspense after AR/AP")
	}

	// ---------- ข้อ 4: สินค้ายกมา (ไม่ลงบัญชี) ----------
	a.expect(a.do("POST", base+"/stock-documents/opening-imports", owner, sysObj{"date": "2026-01-01", "items": []sysObj{
		{"item_code": "A", "warehouse_code": "WH", "quantity": "100", "unit_cost": "200"},
		{"item_code": "B", "warehouse_code": "WH", "quantity": "50", "unit_cost": "200"},
	}}), 201, "opening stock")

	// ---------- ข้อ 5: ยอดยกมาธนาคาร — ยอดตาม statement 205,000 มีเช็คค้างจ่าย 5,000 ----------
	openingURL := base + "/bank-reconciliation-openings/" + bank
	a.expect(a.do("PUT", openingURL, owner, sysObj{"date": "2026-01-01", "statement_balance": "200000", "items": []sysObj{
		{"date": "2025-12-28", "description": "เช็คจ่าย 001", "reference": "CHQ001", "amount": "-5000"}}}), 422, "bank opening not matching the book")
	bo := a.expect(a.do("PUT", openingURL, owner, sysObj{"date": "2026-01-01", "statement_balance": "205000", "items": []sysObj{
		{"date": "2025-12-28", "description": "เช็คจ่าย 001", "reference": "CHQ001", "amount": "-5000"}}}), 200, "bank opening").data()
	eq(bo["difference"], "0", "bank opening difference")
	cheque := sysObjs(bo["items"])[0]["id"].(string)

	// ---------- ข้อ 6: ทรัพย์สินยกมา (ไม่ลงบัญชี) — อาคาร 2,400,000 ใช้ไป 6 ปี จาก 20 ปี ----------
	var building string
	for _, c := range a.expect(a.do("GET", base+"/fixed-asset-categories", owner, nil), 200, "asset categories").list() {
		if c["code"] == "BUILDING" {
			building = c["id"].(string)
		}
	}
	fa := a.expect(a.do("POST", base+"/fixed-assets", owner, sysObj{"source": "opening", "category_id": building, "name": "อาคารสำนักงาน",
		"acquired_on": "2020-01-01", "cost": "2400000", "opening_as_of": "2025-12-31", "opening_accumulated": "720000"}), 201, "opening asset").data()
	eq(fa["monthly_depreciation"], "10000", "monthly depreciation")

	// ---------- 10.4 ตรวจหลังลงยอด ----------
	book := func(q string) sysObj {
		t.Helper()
		return a.expect(a.do("GET", base+"/reports?book="+q, owner, nil), 200, q).data()
	}
	tb := func(end string) map[string]decimal.Decimal {
		t.Helper()
		out := map[string]decimal.Decimal{}
		total := decimal.Zero
		for _, r := range sysObjs(book("trial-balance&start_date=2026-01-01&end_date=" + end)["rows"]) {
			v := dec(t, r["closing_balance"])
			out[r["account"].(sysObj)["code"].(string)] = v
			total = total.Add(v)
		}
		if !total.IsZero() {
			t.Fatalf("trial balance at %s does not balance: %s", end, total)
		}
		return out
	}
	open := tb("2026-01-01")
	if !open[suspenseGL].IsZero() || !open[arGL].Equal(decimal.NewFromInt(107000)) || !open[apGL].Equal(decimal.NewFromInt(-53500)) {
		t.Fatalf("opening TB = %v", open)
	}
	eq(book("ar-aging&end_date=2026-01-01")["totals"].(sysObj)["total"], "107000", "AR aging = AR control")
	eq(book("ap-aging&end_date=2026-01-01")["totals"].(sysObj)["total"], "53500", "AP aging = AP control")
	eq(book("stock-on-hand&end_date=2026-01-01")["total_value"], "30000", "stock on hand = inventory account")
	reg := book("fixed-asset-register&end_date=2026-01-01")["totals"].(sysObj)
	eq(reg["cost"], "2400000", "asset register cost")
	eq(reg["accumulated_depreciation"], "720000", "asset register accumulated")

	// ---------- มกราคม: ขาย -> รับเงิน ----------
	iv := a.expect(a.do("POST", base+"/sales-invoices", owner, sysObj{"customer_id": cust, "date": "2026-01-10", "warehouse_id": wh,
		"lines": []sysObj{{"item_id": itemA, "quantity": "10", "unit_price": "500"}}}), 201, "sales invoice").data()
	eq(iv["totals"].(sysObj)["gross"], "5350", "sales invoice gross")
	a.expect(a.do("POST", base+"/receipts", owner, sysObj{"kind": "customer", "customer_id": cust, "date": "2026-01-15", "lines": []sysObj{
		{"invoice_id": arOld, "amount": "70000"}, {"invoice_id": iv["id"], "amount": "5350"}},
		"methods": []sysObj{{"cash_account_id": bank, "amount": "75350"}}}), 201, "receipt")

	// ---------- มกราคม: สั่งซื้อ -> รับของ -> ใบแจ้งหนี้ -> จ่ายเงิน ----------
	po := a.expect(a.do("POST", base+"/purchase-orders", owner, sysObj{"supplier_id": sup, "date": "2026-01-05",
		"lines": []sysObj{{"item_id": itemB, "quantity": "20", "unit_price": "150"}}}), 201, "PO").id()
	a.expect(a.do("PATCH", base+"/purchase-orders/"+po, owner, sysObj{"status": "approved"}), 200, "approve PO")
	a.expect(a.do("POST", base+"/goods-receipts", owner, sysObj{"order_id": po, "date": "2026-01-12", "warehouse_id": wh,
		"lines": []sysObj{{"order_line_no": 1, "quantity": "20"}}}), 201, "goods receipt")
	pi := a.expect(a.do("POST", base+"/supplier-invoices", owner, sysObj{"order_id": po, "supplier_invoice_no": "V-INV-1", "tax_invoice_no": "V-INV-1",
		"date": "2026-01-12", "lines": []sysObj{{"order_line_no": 1, "quantity": "20"}}}), 201, "supplier invoice").data()
	eq(pi["totals"].(sysObj)["gross"], "3210", "supplier invoice gross")
	a.expect(a.do("POST", base+"/payments", owner, sysObj{"kind": "supplier", "supplier_id": sup, "date": "2026-01-25", "lines": []sysObj{
		{"invoice_id": ap, "amount": "53500"}, {"invoice_id": pi["id"], "amount": "3210"}},
		"methods": []sysObj{{"cash_account_id": bank, "amount": "56710", "reference": "CHQ002"}}}), 201, "payment")

	// ---------- มกราคม: ค่าเสื่อม ----------
	dep := a.expect(a.do("POST", base+"/depreciation-runs", owner, sysObj{"year": 2026, "month": 1}), 201, "depreciation jan").data()
	eq(dep["total"], "10000", "depreciation jan")

	// ---------- มกราคม: กระทบยอด — เช็คค้างจ่ายจากยอดยกมาขึ้นเงินในเดือนแรก ----------
	stmt := a.expect(a.do("POST", base+"/bank-statement-lines", owner, sysObj{"cash_account_id": bank, "date": "2026-01-05", "amount": "-5000"}), 201, "statement line").id()
	a.expect(a.do("POST", base+"/bank-matches", owner, sysObj{"cash_account_id": bank, "statement_line_ids": []string{stmt},
		"opening_item_ids": []string{cheque}}), 201, "match cheque")
	if o := a.expect(a.do("GET", openingURL, owner, nil), 200, "bank opening after match").data(); o["editable"] != false {
		t.Fatalf("matched opening must lock: %v", o)
	}

	// ---------- ตรวจสิ้นเดือน: ทุก module ผูกกับบัญชีแยกประเภท ----------
	jan := tb("2026-01-31")
	want := map[string]string{
		bankGL:  "218640",  // 200,000 + 75,350 - 56,710
		arGL:    "37000",   // OLD-IV-2 ยังค้าง
		apGL:    "0",       // จ่ายครบ
		accumGL: "-730000", // 720,000 + 10,000
	}
	for code, w := range want {
		if !jan[code].Equal(decimal.RequireFromString(w)) {
			t.Errorf("TB %s = %s, want %s", code, jan[code], w)
		}
	}
	eq(book("ar-aging&end_date=2026-01-31")["totals"].(sysObj)["total"], jan[arGL].String(), "AR aging = AR control (jan)")
	eq(book("ap-aging&end_date=2026-01-31")["totals"].(sysObj)["total"], jan[apGL].Neg().String(), "AP aging = AP control (jan)")
	eq(book("stock-on-hand&end_date=2026-01-31")["total_value"], "31000", "stock jan") // A 90 @ 200 + B 50 @ 200 + 20 @ 150
	reg = book("fixed-asset-register&end_date=2026-01-31")["totals"].(sysObj)
	eq(reg["accumulated_depreciation"], jan[accumGL].Neg().String(), "asset register = accumulated depreciation account")
	eq(book("output-vat&start_date=2026-01-01&end_date=2026-01-31")["total_tax"], "350", "output VAT")
	eq(book("input-vat&start_date=2026-01-01&end_date=2026-01-31")["total_tax"], "210", "input VAT")
	bs := book("balance-sheet&end_date=2026-01-31")
	eq(bs["total_suspense"], "0", "balance sheet suspense")
	if !dec(t, bs["total_assets"]).Equal(dec(t, bs["total_liabilities_and_equity"])) {
		t.Fatalf("balance sheet does not balance: %v / %v", bs["total_assets"], bs["total_liabilities_and_equity"])
	}

	// ---------- audit ทุก module ถูกบันทึก ----------
	modules := map[string]bool{}
	for _, e := range a.expect(a.do("GET", base+"/audit-events?page_size=100", owner, nil), 200, "audit events").list() {
		modules[e["module"].(string)] = true
	}
	for _, m := range []string{"ledger", "sales", "purchasing", "finance", "inventory", "assets"} {
		if !modules[m] {
			t.Errorf("no audit events for module %s (got %v)", m, modules)
		}
	}
}

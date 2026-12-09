package purchasing_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"apexis/backend/internal/platform/integration"
)

// มัดจำจ่ายผู้ขาย: ใบสั่งจ้าง -> มัดจำ (ภาษีซื้อยังไม่ถึงกำหนด) -> หักก่อนจ่ายไม่ได้ -> จ่าย (finance) -> บันทึกใบกำกับของมัดจำ
// -> ซื้อบริการหักมัดจำ (VAT / เจ้าหนี้หลังหัก, ตัดยอดด้วยมัดจำ) -> ยกเลิกมัดจำไม่ได้ -> ยกเลิกซื้อบริการคืนมัดจำ, รายงาน, สิทธิ์
func TestSupplierDepositFlow(t *testing.T) {
	a := setup(t)
	owner := a.user("owner@example.com")
	staff := a.user("staff@example.com")
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": "dep", "name": "DEP", "business_type": "service"}), 201, "company").id()
	base := "/api/v1/companies/" + company
	a.expect(a.do("POST", base+"/fiscal-years", owner, obj{"year": 2026, "start_date": "2026-01-01"}), 201, "FY2026")

	account := func(code, typ string) string {
		t.Helper()
		return a.expect(a.do("POST", base+"/accounts", owner, obj{"code": code, "name": code, "type": typ}), 201, "account "+code).id()
	}
	vatAcc, undueAcc, depAcc := account("1160", "asset"), account("1170", "asset"), account("1180", "asset")
	apAcc, expenseAcc := account("2100", "liability"), account("5200", "expense")
	jv := a.expect(a.do("POST", base+"/journals", owner, obj{"code": "PJ", "name": "สมุดรายวันซื้อ"}), 201, "journal").id()
	settings := obj{"vat_rate": "7", "journal_id": jv, "ap_account_id": apAcc, "input_vat_account_id": vatAcc,
		"undue_input_vat_account_id": undueAcc, "service_expense_account_id": expenseAcc}
	a.expect(a.do("PUT", base+"/purchasing-settings", owner, settings), 200, "settings")

	hr := a.expect(a.do("POST", base+"/uoms", owner, obj{"code": "HR", "name": "ชั่วโมง"}), 201, "uom").id()
	cons := a.expect(a.do("POST", base+"/items", owner, obj{"code": "CONS", "name": "ที่ปรึกษา", "type": "service", "uom_id": hr, "purchase_account_id": expenseAcc}), 201, "service").id()
	sup := a.expect(a.do("POST", base+"/suppliers", owner, obj{"code": "V", "name": "V", "tax_id": "0105551234567", "payment_term_days": 30, "vat_registered": true, "tax_type": "juristic"}), 201, "supplier").id()
	pay := func(no, invoiceID, amount string) {
		t.Helper()
		_, err := a.pur.SettlePayables(context.Background(), uuid.MustParse(company), uuid.MustParse(sup),
			integration.SettlementDoc{DocumentID: uuid.New(), DocumentNo: no, Date: time.Date(2026, 2, 3, 0, 0, 0, 0, time.UTC)},
			[]integration.Settlement{{InvoiceID: uuid.MustParse(invoiceID), Amount: decimal.RequireFromString(amount)}})
		if err != nil {
			t.Fatalf("pay %s: %v", no, err)
		}
	}

	wo := a.expect(a.do("POST", base+"/work-orders", owner, obj{"supplier_id": sup, "date": "2026-02-01",
		"lines": []obj{{"item_id": cons, "quantity": "10", "unit_price": "1000"}}}), 201, "WO").id()
	depBody := obj{"order_id": wo, "supplier_invoice_no": "DP-1", "date": "2026-02-02", "amount": "3000"}
	a.expect(a.do("POST", base+"/supplier-deposits", owner, depBody), 422, "deposit on draft WO")
	a.expect(a.do("PATCH", base+"/work-orders/"+wo, owner, obj{"status": "approved"}), 200, "approve WO")
	a.expect(a.do("POST", base+"/supplier-deposits", owner, depBody), 422, "deposit account not set")
	settings["deposit_account_id"] = depAcc
	a.expect(a.do("PUT", base+"/purchasing-settings", owner, settings), 200, "settings with deposit account")

	// ---------- มัดจำ 3,000 + VAT 210: Dr เงินมัดจำจ่าย 3,000 + Dr ภาษีซื้อยังไม่ถึงกำหนด 210 / Cr เจ้าหนี้ 3,210 ----------
	dep := a.expect(a.do("POST", base+"/supplier-deposits", owner, depBody), 201, "deposit").data()
	depID := dep["id"].(string)
	if dep["document_no"] != "PD2026-000001" || dep["kind"] != "deposit" || dep["totals"].(obj)["gross"] != "3210" || dep["vat_status"] != "undue" ||
		dep["deposit_remaining"] != "3000" || dep["deposit_applied"] != "0" || dep["outstanding"] != "3210" {
		t.Fatalf("deposit = %v", dep)
	}
	a.expect(a.do("GET", base+"/supplier-service-invoices/"+depID, owner, nil), 404, "deposit through service invoices")
	if r := a.expect(a.do("GET", base+"/supplier-deposits", owner, nil), 200, "deposits"); r.total() != 1 {
		t.Fatalf("deposit list total = %d", r.total())
	}
	open := func() []obj {
		t.Helper()
		return objs(a.expect(a.do("GET", base+"/supplier-deposits/open?supplier_id="+sup, owner, nil), 200, "open deposits").body["data"])
	}
	if o := open(); len(o) != 0 {
		t.Fatalf("open deposits before payment = %v", o)
	}

	a.expect(a.do("POST", base+"/service-acceptances", owner, obj{"order_id": wo, "date": "2026-02-05", "lines": []obj{{"order_line_no": 1, "quantity": "10"}}}), 201, "acceptance")
	si := obj{"order_id": wo, "supplier_invoice_no": "S-1", "date": "2026-02-10", "lines": []obj{{"order_line_no": 1, "quantity": "10"}},
		"deposits": []obj{{"deposit_id": depID, "amount": "3000"}}}
	if e := a.expect(a.do("POST", base+"/supplier-service-invoices", owner, si), 422, "deposit not paid"); e.errorCode() != "deposit_not_paid" {
		t.Fatalf("unpaid deposit code = %v", e.errorCode())
	}

	// ---------- จ่ายมัดจำ + ใบกำกับของมัดจำ ----------
	pay("PV-1", depID, "3210")
	a.expect(a.do("POST", base+"/supplier-service-invoices/"+depID+"/tax-invoices", owner, obj{"tax_invoice_no": "TX-D1", "tax_invoice_date": "2026-02-03"}), 404, "deposit tax invoice through service invoices")
	dep = a.expect(a.do("POST", base+"/supplier-deposits/"+depID+"/tax-invoices", owner, obj{"tax_invoice_no": "TX-D1", "tax_invoice_date": "2026-02-03"}), 201, "deposit tax invoice").data()
	if dep["vat_status"] != "claimed" || dep["vat_claimed"] != "210" || dep["outstanding"] != "0" {
		t.Fatalf("deposit after tax invoice = %v", dep)
	}
	if o := open(); len(o) != 1 || o[0]["remaining_amount"] != "3000" || o[0]["vat"] != "210" {
		t.Fatalf("open deposits = %v", o)
	}

	// ---------- ซื้อบริการ 10,000 + VAT 700 หักมัดจำ 3,000 (VAT 210): เจ้าหนี้ 7,490, ภาษีซื้อยังไม่ถึงกำหนด 490 ----------
	a.expect(a.do("POST", base+"/supplier-service-invoices", owner, obj{"order_id": wo, "supplier_invoice_no": "S-1", "date": "2026-02-10",
		"lines": []obj{{"order_line_no": 1, "quantity": "10"}}, "deposits": []obj{{"deposit_id": depID, "amount": "3001"}}}), 422, "over apply")
	inv := a.expect(a.do("POST", base+"/supplier-service-invoices", owner, si), 201, "service invoice with deposit").data()
	invID := inv["id"].(string)
	if inv["deposit_base"] != "3000" || inv["deposit_vat"] != "210" || inv["paid_amount"] != "0" || inv["outstanding"] != "7490" ||
		inv["vat_undue"] != "490" || len(objs(inv["deposits"])) != 1 || objs(inv["deposits"])[0]["document"].(obj)["code"] != "PD2026-000001" {
		t.Fatalf("invoice with deposit = %v", inv)
	}
	tb := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, r := range objs(a.expect(a.do("GET", base+"/reports?book=trial-balance&start_date=2026-01-01&end_date=2026-12-31", owner, nil), 200, "TB").data()["rows"]) {
			out[r["account"].(obj)["code"].(string)] = r["closing_balance"].(string)
		}
		return out
	}
	// เจ้าหนี้ใน ledger = 3,210 + 7,490 (การจ่ายลงบัญชีที่ finance — ทดสอบนี้ตัดยอดผ่าน SettlePayables อย่างเดียว)
	if c := tb(); c["5200"] != "10000" || c["1180"] != "0" || c["1160"] != "210" || c["1170"] != "490" || c["2100"] != "-10700" {
		t.Fatalf("TB = %v", c)
	}
	if ag := a.expect(a.do("GET", base+"/reports?book=ap-aging&end_date=2026-02-28", owner, nil), 200, "aging").data(); ag["totals"].(obj)["total"] != "7490" {
		t.Fatalf("aging = %v", ag["totals"])
	}
	iv := a.expect(a.do("GET", base+"/reports?book=input-vat&start_date=2026-02-01&end_date=2026-02-28", owner, nil), 200, "input vat").data()
	if rows := objs(iv["rows"]); iv["total_tax"] != "210" || len(rows) != 1 || rows[0]["kind"] != "deposit" {
		t.Fatalf("input vat = %v", iv)
	}
	if u := a.expect(a.do("GET", base+"/reports?book=undue-input-vat&end_date=2026-02-28", owner, nil), 200, "undue").data(); u["totals"].(obj)["vat_undue"] != "490" {
		t.Fatalf("undue = %v", u["totals"])
	}
	if o := open(); len(o) != 0 {
		t.Fatalf("open deposits after apply = %v", o)
	}
	dep = a.expect(a.do("GET", base+"/supplier-deposits/"+depID, owner, nil), 200, "deposit").data()
	if dep["deposit_applied"] != "3000" || dep["deposit_remaining"] != "0" || len(objs(dep["deposits"])) != 1 || objs(dep["deposits"])[0]["document"].(obj)["id"] != invID {
		t.Fatalf("applied deposit = %v", dep)
	}
	a.expect(a.do("PATCH", base+"/supplier-deposits/"+depID, owner, obj{"status": "cancelled"}), 422, "cancel paid + applied deposit")

	// ---------- ยกเลิกซื้อบริการ: คืนมัดจำ ----------
	a.expect(a.do("PATCH", base+"/supplier-service-invoices/"+invID, owner, obj{"status": "cancelled"}), 200, "cancel invoice")
	if o := open(); len(o) != 1 || o[0]["remaining_amount"] != "3000" {
		t.Fatalf("open deposits after cancel = %v", o)
	}
	if ag := a.expect(a.do("GET", base+"/reports?book=ap-aging&end_date=2026-02-28", owner, nil), 200, "aging").data(); ag["totals"].(obj)["total"] != "0" {
		t.Fatalf("aging after cancel = %v", ag["totals"])
	}

	// ---------- ซื้อตรง (ไม่ผ่านใบสั่งจ้าง) หักมัดจำบางส่วน 1,000: ผู้ขายเดียวกัน ----------
	direct := a.expect(a.do("POST", base+"/supplier-service-invoices", owner, obj{"supplier_id": sup, "supplier_invoice_no": "S-2", "date": "2026-02-12",
		"lines": []obj{{"item_id": cons, "quantity": "2", "unit_price": "1000"}}, "deposits": []obj{{"deposit_id": depID, "amount": "1000"}}}), 201, "direct with deposit").data()
	if direct["deposit_base"] != "1000" || direct["deposit_vat"] != "70" || direct["outstanding"] != "1070" {
		t.Fatalf("direct invoice with deposit = %v", direct)
	}
	if o := open(); len(o) != 1 || o[0]["remaining_amount"] != "2000" {
		t.Fatalf("open deposits after direct = %v", o)
	}

	// ---------- สิทธิ์: ไม่มีสิทธิ์มัดจำ ----------
	role := a.expect(a.do("POST", base+"/roles", owner, obj{"code": "buyer", "name": "Buyer", "permissions": []string{"purchasing.service_invoice:read"}}), 201, "role").id()
	a.expect(a.do("POST", base+"/members", owner, obj{"email": "staff@example.com", "role_ids": []string{role}}), 201, "add staff")
	a.expect(a.do("GET", base+"/supplier-deposits", staff, nil), 403, "staff deposits")
	a.expect(a.do("GET", base+"/supplier-deposits/open?supplier_id="+sup, staff, nil), 403, "staff open deposits")
}

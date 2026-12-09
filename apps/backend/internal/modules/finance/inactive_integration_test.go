package finance_test

import "testing"

// TestInactiveCompanyReadOnly: บริษัท inactive อ่านได้ เขียนไม่ได้ (422); เปิดใช้งานกลับแล้วเขียนได้
func TestInactiveCompanyReadOnly(t *testing.T) {
	a := setupApp(t, nil)
	owner := a.user("owner@example.com")
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": "ina", "name": "Inactive Co", "business_type": "trading"}), 201, "company").id()
	base := "/api/v1/companies/" + company
	body := obj{"name": "Inactive Co", "base_currency": "THB", "fiscal_year_start_month": 1, "amount_decimals": 2, "quantity_decimals": 2, "status": "inactive"}
	a.expect(a.do("PUT", base, owner, body), 200, "deactivate")
	a.expect(a.do("PUT", base+"/finance-settings", owner, obj{}), 422, "update finance settings")
	a.expect(a.do("PUT", base+"/petty-cash-settings", owner, obj{}), 422, "update petty cash settings")
	a.expect(a.do("GET", base+"/finance-settings", owner, nil), 200, "read finance settings")
	a.expect(a.do("GET", base+"/petty-cash-settings", owner, nil), 200, "read petty cash settings")
	body["status"] = "active"
	a.expect(a.do("PUT", base, owner, body), 200, "reactivate")
	a.expect(a.do("PUT", base+"/finance-settings", owner, obj{}), 200, "update finance settings after reactivate")
	a.expect(a.do("PUT", base+"/petty-cash-settings", owner, obj{}), 200, "update petty cash settings after reactivate")
}

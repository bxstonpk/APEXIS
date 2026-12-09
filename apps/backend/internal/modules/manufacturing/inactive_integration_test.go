package manufacturing_test

import "testing"

// TestInactiveCompanyReadOnly: บริษัท inactive อ่านได้ เขียนไม่ได้ (422); เปิดใช้งานกลับแล้วเขียนได้
func TestInactiveCompanyReadOnly(t *testing.T) {
	a := setup(t)
	owner := a.user("owner@example.com")
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": "ina", "name": "Inactive Co", "business_type": "manufacturing"}), 201, "company").id()
	base := "/api/v1/companies/" + company
	body := obj{"name": "Inactive Co", "base_currency": "THB", "fiscal_year_start_month": 1, "amount_decimals": 2, "quantity_decimals": 2, "status": "inactive"}
	a.expect(a.do("PUT", base, owner, body), 200, "deactivate")
	a.expect(a.do("PUT", base+"/manufacturing-settings", owner, obj{}), 422, "update settings")
	a.expect(a.do("GET", base+"/manufacturing-settings", owner, nil), 200, "read settings")
	body["status"] = "active"
	a.expect(a.do("PUT", base, owner, body), 200, "reactivate")
	a.expect(a.do("PUT", base+"/manufacturing-settings", owner, obj{}), 200, "update settings after reactivate")
}

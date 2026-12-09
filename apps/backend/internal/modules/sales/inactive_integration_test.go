package sales_test

import "testing"

// TestInactiveCompanyReadOnly: บริษัท inactive อ่านได้ เขียนไม่ได้ (422); เปิดใช้งานกลับแล้วเขียนได้
func TestInactiveCompanyReadOnly(t *testing.T) {
	a, owner := setup(t)
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": "ina", "name": "Inactive Co", "business_type": "trading"}), 201, "company").id()
	base := "/api/v1/companies/" + company
	body := obj{"name": "Inactive Co", "base_currency": "THB", "fiscal_year_start_month": 1, "amount_decimals": 2, "quantity_decimals": 2, "status": "inactive"}
	a.expect(a.do("PUT", base, owner, body), 200, "deactivate")
	cust := obj{"code": "C1", "name": "ลูกค้า", "tax_type": "juristic"}
	a.expect(a.do("POST", base+"/customers", owner, cust), 422, "create customer")
	a.expect(a.do("GET", base+"/customers", owner, nil), 200, "list customers")
	body["status"] = "active"
	a.expect(a.do("PUT", base, owner, body), 200, "reactivate")
	a.expect(a.do("POST", base+"/customers", owner, cust), 201, "create customer after reactivate")
}

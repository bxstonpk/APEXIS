package audit_test

// Integration test: trigger ของ audit บนตารางจริงของทุก module + GET /audit-events
// รันด้วย: IDENTITY_TEST_DSN="postgres://user:pass@localhost:5432/db?sslmode=disable" go test ./internal/modules/audit/
// (ไม่ได้ตั้ง env = skip) — test จะ DROP ทุกตารางใน DB นั้น ห้ามชี้ไป DB จริง

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"gorm.io/gorm"

	"apexis/backend/internal/modules/assets"
	"apexis/backend/internal/modules/audit"
	"apexis/backend/internal/modules/finance"
	"apexis/backend/internal/modules/hr"
	"apexis/backend/internal/modules/identity"
	"apexis/backend/internal/modules/inventory"
	"apexis/backend/internal/modules/ledger"
	"apexis/backend/internal/modules/manufacturing"
	"apexis/backend/internal/modules/organization"
	"apexis/backend/internal/modules/pettycash"
	"apexis/backend/internal/modules/purchasing"
	"apexis/backend/internal/modules/sales"
	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/integration"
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

func (a api) user(email, name string) string {
	a.t.Helper()
	a.expect(a.do("POST", "/api/v1/users", "", obj{"email": email, "name": name, "password": "secret-pass-1"}), 201, "register "+email)
	r := a.expect(a.do("POST", "/api/v1/auth/tokens", "", obj{"email": email, "password": "secret-pass-1"}), 201, "login "+email)
	return r.data()["access_token"].(string)
}

func allTables() [][]integration.AuditTable {
	return [][]integration.AuditTable{identity.AuditTables(), organization.AuditTables(), ledger.AuditTables(), inventory.AuditTables(),
		finance.AuditTables(), purchasing.AuditTables(), sales.AuditTables(), manufacturing.AuditTables(), pettycash.AuditTables(),
		hr.AuditTables(), assets.AuditTables()}
}

// setup migrate ทุก module (ตรวจ AuditTables ของทุก module กับตารางจริง) แล้วติดตั้ง trigger — ถอดออกตอนจบ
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
	migrations := []func(*gorm.DB) error{identity.Migrate, organization.Migrate, ledger.Migrate, inventory.Migrate, finance.Migrate,
		manufacturing.Migrate, pettycash.Migrate, hr.Migrate, assets.Migrate,
		func(db *gorm.DB) error { _, err := purchasing.Migrate(db); return err },
		func(db *gorm.DB) error { _, err := sales.Migrate(db); return err }}
	for _, migrate := range migrations {
		if err := migrate(db); err != nil {
			t.Fatal(err)
		}
	}
	if err := audit.Migrate(db, allTables()...); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = audit.Uninstall(db, allTables()...) })
	// ติดตั้งซ้ำได้ (เริ่มโปรแกรมทุกครั้ง)
	if err := audit.Migrate(db, allTables()...); err != nil {
		t.Fatal(err)
	}
	if err := audit.Migrate(db, []integration.AuditTable{integration.AuditRoot("x", "no_such_table", "")}); err == nil {
		t.Fatal("unknown table accepted")
	}
	if err := audit.Migrate(db, []integration.AuditTable{integration.AuditRoot("x", "ledger_accounts", "no_such_column")}); err == nil {
		t.Fatal("unknown column accepted")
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
	org.OnCompanyCreated(led.ProvisionCompany)
	audit.New(db, idm).RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return api{t: t, srv: srv}
}

// TestAuditEvents: สร้าง (พร้อมบรรทัด) -> แก้ไข -> ผ่านรายการ (เปลี่ยนสถานะ) -> ลบ ของรายการบัญชี
// แต่ละครั้งเป็นเหตุการณ์เดียวพร้อมผู้ใช้ / ค่าก่อน-หลัง; ตัวกรอง; สิทธิ์
func TestAuditEvents(t *testing.T) {
	a := setup(t)
	owner := a.user("owner@example.com", "Somchai")
	outsider := a.user("outsider@example.com", "Outsider")
	staff := a.user("staff@example.com", "Staff")
	auditor := a.user("auditor@example.com", "Auditor")
	company := a.expect(a.do("POST", "/api/v1/companies", owner, obj{"code": "acme", "name": "ACME", "business_type": "trading"}), 201, "company").id()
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
	cash, equip := acc["1101010100"], acc["1206030000"]
	line := func(account string, debit, credit any) obj {
		return obj{"account_id": account, "debit": debit, "credit": credit}
	}
	events := func(query string) []obj {
		t.Helper()
		return objs(a.expect(a.do("GET", base+"/audit-events"+query, owner, nil), 200, "events "+query).body["data"])
	}

	// ---------- สิทธิ์ ----------
	readRole := a.expect(a.do("POST", base+"/roles", owner, obj{"code": "auditor", "name": "Auditor", "permissions": []string{"audit.log:read"}}), 201, "auditor role").id()
	otherRole := a.expect(a.do("POST", base+"/roles", owner, obj{"code": "clerk", "name": "Clerk", "permissions": []string{"ledger.entry:read"}}), 201, "clerk role").id()
	a.expect(a.do("POST", base+"/members", owner, obj{"email": "auditor@example.com", "role_ids": []string{readRole}}), 201, "add auditor")
	a.expect(a.do("POST", base+"/members", owner, obj{"email": "staff@example.com", "role_ids": []string{otherRole}}), 201, "add staff")
	a.expect(a.do("GET", base+"/audit-events", outsider, nil), 403, "outsider")
	a.expect(a.do("GET", base+"/audit-events", staff, nil), 403, "staff")
	a.expect(a.do("GET", base+"/audit-events", auditor, nil), 200, "auditor")
	a.expect(a.do("GET", base+"/audit-events", "", nil), 401, "anonymous")
	a.expect(a.do("GET", base+"/audit-events?action=bogus", owner, nil), 400, "bad action")
	a.expect(a.do("GET", base+"/audit-events?entity_id=x", owner, nil), 400, "bad entity id")
	a.expect(a.do("GET", base+"/audit-events?module=DROP%20TABLE", owner, nil), 400, "bad module")

	// ---------- รายการบัญชี: สร้าง -> แก้ -> ผ่าน ----------
	entry := a.expect(a.do("POST", base+"/journal-entries", owner, obj{"journal_id": journals["GEN"], "date": "2026-01-15", "description": "ซื้อคอมพิวเตอร์",
		"lines": []obj{line(equip, "1000", nil), line(cash, nil, "1000")}}), 201, "draft").id()
	a.expect(a.do("PUT", base+"/journal-entries/"+entry, owner, obj{"journal_id": journals["GEN"], "date": "2026-01-15", "description": "ซื้อคอมพิวเตอร์ 2 ชุด",
		"lines": []obj{line(equip, "2000", nil), line(cash, nil, "2000")}}), 200, "edit draft")
	a.expect(a.do("PATCH", base+"/journal-entries/"+entry, owner, obj{"status": "posted"}), 200, "post")

	evs := events("?entity_id=" + entry)
	if len(evs) != 3 {
		t.Fatalf("entry events = %v", evs)
	}
	posted, edited, created := evs[0], evs[1], evs[2]
	// ป้าย = เลขที่ ณ เหตุการณ์นั้น (ร่างยังไม่มีเลขที่)
	for i, e := range evs {
		if e["user"].(obj)["name"] != "Somchai" || e["module"] != "ledger" || e["entity_type"] != "ledger_journal_entries" || (e["label"] == "GEN2026-000001") != (i == 0) {
			t.Fatalf("event head = %v", e)
		}
	}
	if created["action"] != "create" || len(objs(created["lines"])) != 2 {
		t.Fatalf("created = %v", created)
	}
	if l := objs(created["lines"])[0]; l["table"] != "ledger_journal_lines" || l["key"] != "1" || l["action"] != "create" {
		t.Fatalf("created line = %v", l)
	}
	change := func(e obj, field string) obj {
		for _, c := range objs(e["changes"]) {
			if c["field"] == field {
				return c
			}
		}
		return nil
	}
	if c := change(edited, "description"); edited["action"] != "update" || c == nil || c["before"] != "ซื้อคอมพิวเตอร์" || c["after"] != "ซื้อคอมพิวเตอร์ 2 ชุด" {
		t.Fatalf("edited = %v", edited)
	}
	// บรรทัดถูกแทนที่ทั้งชุด = แก้ไขบรรทัด 1, 2 (ยอดเปลี่ยน) — ไม่ใช่ ลบ + สร้าง
	if ls := objs(edited["lines"]); len(ls) != 2 || ls[0]["action"] != "update" || ls[1]["key"] != "2" {
		t.Fatalf("edited lines = %v", edited["lines"])
	}
	if c := change(posted, "status"); posted["action"] != "status" || c == nil || c["before"] != "draft" || c["after"] != "posted" {
		t.Fatalf("posted = %v", posted)
	}
	if change(posted, "entry_no") == nil {
		t.Fatalf("posted without entry_no = %v", posted)
	}

	// ---------- ลบรายการร่าง ----------
	draft := a.expect(a.do("POST", base+"/journal-entries", owner, obj{"journal_id": journals["GEN"], "date": "2026-01-20", "description": "ร่าง",
		"lines": []obj{line(equip, "5", nil), line(cash, nil, "5")}}), 201, "draft 2").id()
	a.expect(a.do("DELETE", base+"/journal-entries/"+draft, owner, nil), 204, "delete draft")
	if d := events("?entity_id=" + draft); len(d) != 2 || d[0]["action"] != "delete" {
		t.Fatalf("deleted draft events = %v", d)
	}

	// ---------- ตัวกรอง ----------
	if s := events("?action=status&module=ledger"); len(s) != 1 || s[0]["entity_id"] != entry {
		t.Fatalf("status events = %v", s)
	}
	if s := events("?q=gen2026"); len(s) != 1 || s[0]["entity_id"] != entry {
		t.Fatalf("search = %v", s)
	}
	if s := events("?entity_type=organization_companies"); len(s) != 1 || s[0]["action"] != "create" || s[0]["label"] != "ACME" {
		t.Fatalf("company events = %v", s)
	}
	if s := events("?from=2000-01-01&to=2000-01-31"); len(s) != 0 {
		t.Fatalf("old range = %v", s)
	}
	page := a.expect(a.do("GET", base+"/audit-events?page_size=2", owner, nil), 200, "page")
	if len(objs(page.body["data"])) != 2 || page.body["meta"].(obj)["total"].(float64) < 6 {
		t.Fatalf("page = %v", page.body)
	}
	all := events("?page_size=100")
	for _, e := range all {
		if e["module"] == "identity" && e["entity_type"] == "identity_roles" && e["user"] == nil {
			t.Fatalf("role created without user = %v", e)
		}
	}
	// บริษัทอื่นไม่เห็น
	other := a.expect(a.do("POST", "/api/v1/companies", outsider, obj{"code": "other", "name": "Other", "business_type": "trading"}), 201, "other company").id()
	for _, e := range objs(a.expect(a.do("GET", "/api/v1/companies/"+other+"/audit-events?page_size=100", outsider, nil), 200, "other").body["data"]) {
		if e["entity_id"] == entry || e["entity_id"] == company {
			t.Fatalf("leak = %v", e)
		}
	}
}

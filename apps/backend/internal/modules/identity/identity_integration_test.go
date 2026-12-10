package identity_test

// Integration test: HTTP -> application -> gorm -> PostgreSQL จริง
// รันด้วย: IDENTITY_TEST_DSN="postgres://user:pass@localhost:5432/db?sslmode=disable" go test ./internal/modules/identity/
// (ไม่ได้ตั้ง env = skip) — test จะ DROP ตาราง identity_* ใน DB นั้น ห้ามชี้ไป DB จริง

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"apexis/backend/internal/modules/identity"
	"apexis/backend/internal/platform/database"
)

type api struct {
	t   *testing.T
	srv *httptest.Server
	db  *gorm.DB
	mod *identity.Module
}

type resp struct {
	status int
	body   map[string]any
}

func (r resp) data() map[string]any { return r.body["data"].(map[string]any) }
func (r resp) list() []any          { return r.body["data"].([]any) }
func (r resp) total() int           { return int(r.body["meta"].(map[string]any)["total"].(float64)) }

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
	out := resp{status: res.StatusCode, body: map[string]any{}}
	_ = json.NewDecoder(res.Body).Decode(&out.body)
	return out
}

func (a api) expect(r resp, status int, what string) resp {
	a.t.Helper()
	if r.status != status {
		a.t.Fatalf("%s: status = %d, want %d, body = %v", what, r.status, status, r.body)
	}
	return r
}

func (a api) register(email, name string) {
	a.t.Helper()
	a.expect(a.do("POST", "/api/v1/users", "", map[string]any{"email": email, "name": name, "password": "secret-pass-1"}), 201, "register "+email)
}

func (a api) login(email string) string {
	a.t.Helper()
	r := a.expect(a.do("POST", "/api/v1/auth/tokens", "", map[string]any{"email": email, "password": "secret-pass-1"}), 201, "login "+email)
	return r.data()["access_token"].(string)
}

// createCompany: ตัวบริษัทอยู่ที่ organization module — test ของ identity จำลองการสร้างบริษัท
// ด้วย id ใหม่ แล้วเรียก ProvisionCompanyOwner แบบเดียวกับที่ organization เรียก
func (a api) createCompany(token string) string {
	a.t.Helper()
	me := a.expect(a.do("GET", "/api/v1/me", token, nil), 200, "me").data()["id"].(string)
	id := uuid.New()
	ok, err := a.mod.ProvisionCompanyOwner(context.Background(), id, uuid.MustParse(me))
	if err != nil || !ok {
		a.t.Fatalf("provision owner: ok=%v err=%v", ok, err)
	}
	return id.String()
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
	for _, tbl := range []string{"identity_membership_roles", "identity_memberships", "identity_role_permissions", "identity_roles", "identity_users"} {
		if err := db.Exec("DROP TABLE IF EXISTS " + tbl + " CASCADE").Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := identity.Migrate(db); err != nil {
		t.Fatal(err)
	}
	mod, err := identity.New(db, identity.Config{JWTSecret: []byte("test-secret-test-secret-test-secret!"), JWTIssuer: "test", BcryptCost: 4})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mod.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return api{t: t, srv: srv, db: db, mod: mod}
}

func TestMultiCompanyAccessFlow(t *testing.T) {
	a := setup(t)

	a.register("owner@example.com", "Owner")
	a.register("staff@example.com", "Staff")
	a.register("hr@example.com", "HR Admin")
	a.expect(a.do("POST", "/api/v1/users", "", map[string]any{"email": "OWNER@example.com", "name": "Dup", "password": "secret-pass-1"}), 409, "duplicate email")
	a.expect(a.do("POST", "/api/v1/auth/tokens", "", map[string]any{"email": "owner@example.com", "password": "wrong-password"}), 401, "wrong password")
	a.expect(a.do("GET", "/api/v1/me", "", nil), 401, "no token")

	owner := a.login("owner@example.com")
	staff := a.login("staff@example.com")
	hr := a.login("hr@example.com")

	// owner สร้าง 2 บริษัท (ได้ role owner + เป็นสมาชิก)
	compA := a.createCompany(owner)
	compB := a.createCompany(owner)
	if ids, err := a.mod.MemberCompanyIDs(context.Background(), uuid.MustParse(a.expect(a.do("GET", "/api/v1/me", owner, nil), 200, "me").data()["id"].(string))); err != nil || len(ids) != 2 {
		t.Fatalf("owner companies = %v %v", ids, err)
	}
	a.expect(a.do("GET", "/api/v1/companies/"+compA+"/access", staff, nil), 403, "non-member access")

	base := "/api/v1/companies/" + compA
	salesRole := a.expect(a.do("POST", base+"/roles", owner, map[string]any{
		"code": "sales", "name": "Sales", "permissions": []string{"sales.order:*", "organization.company:read"},
	}), 201, "create sales role").data()["id"].(string)
	hrRole := a.expect(a.do("POST", base+"/roles", owner, map[string]any{
		"code": "hr-admin", "name": "HR Admin",
		"permissions": []string{"identity.member:read", "identity.member:manage", "identity.role:read", "sales.order:*"},
	}), 201, "create hr role").data()["id"].(string)
	a.expect(a.do("POST", base+"/roles", owner, map[string]any{"code": "bad", "name": "Bad", "permissions": []string{"not a perm"}}), 400, "invalid permission")

	// เพิ่มพนักงาน
	a.expect(a.do("POST", base+"/members", owner, map[string]any{"email": "staff@example.com", "role_ids": []string{salesRole}}), 201, "add staff")
	a.expect(a.do("POST", base+"/members", owner, map[string]any{"email": "hr@example.com", "role_ids": []string{hrRole}}), 201, "add hr")
	a.expect(a.do("POST", base+"/members", owner, map[string]any{"email": "staff@example.com", "role_ids": []string{salesRole}}), 409, "add staff twice")

	// role ของบริษัท A ใช้ในบริษัท B ไม่ได้ (tenant isolation)
	a.expect(a.do("POST", "/api/v1/companies/"+compB+"/members", owner, map[string]any{"email": "staff@example.com", "role_ids": []string{salesRole}}), 404, "role from other company")

	// staff เห็นสิทธิ์ของตัวเองใน A, เข้า B ไม่ได้, ดูรายชื่อพนักงานไม่ได้
	acc := a.expect(a.do("GET", base+"/access", staff, nil), 200, "staff access").data()
	perms := toStrings(acc["permissions"].([]any))
	if !slices.Equal(perms, []string{"organization.company:read", "sales.order:*"}) {
		t.Fatalf("staff permissions = %v", perms)
	}
	a.expect(a.do("GET", "/api/v1/companies/"+compB+"/access", staff, nil), 403, "staff access company B")
	a.expect(a.do("GET", base+"/members", staff, nil), 403, "staff list members")

	// HR: จัดการพนักงานได้ แต่ให้สิทธิ์เกินตัวเองไม่ได้ และแตะ owner ไม่ได้
	if n := len(a.expect(a.do("GET", base+"/members", hr, nil), 200, "hr list members").list()); n != 3 {
		t.Fatalf("members = %d, want 3", n)
	}
	a.expect(a.do("POST", base+"/roles", hr, map[string]any{"code": "x", "name": "X", "permissions": []string{"*"}}), 403, "hr create role (no role:manage)")
	suspended := map[string]any{"status": "suspended"}
	ownerID := a.expect(a.do("GET", "/api/v1/me", owner, nil), 200, "owner me").data()["id"].(string)
	staffID := a.expect(a.do("GET", "/api/v1/me", staff, nil), 200, "staff me").data()["id"].(string)
	hrID := a.expect(a.do("GET", "/api/v1/me", hr, nil), 200, "hr me").data()["id"].(string)
	a.expect(a.do("PATCH", base+"/members/"+ownerID, hr, suspended), 403, "hr suspend owner")
	a.expect(a.do("PATCH", base+"/members/"+hrID, hr, suspended), 422, "hr suspend self")
	// staff ถือ organization.company:read ซึ่ง hr ไม่มี -> hr จัดการ staff ไม่ได้
	a.expect(a.do("PUT", base+"/members/"+staffID+"/roles", hr, map[string]any{"role_ids": []string{hrRole}}), 403, "hr manage member with more perms")
	a.expect(a.do("PUT", base+"/roles/"+hrRole, owner, map[string]any{
		"name":        "HR Admin",
		"permissions": []string{"organization.company:read", "identity.member:read", "identity.member:manage", "identity.role:read", "sales.order:*"},
	}), 200, "owner widen hr role")
	a.expect(a.do("PUT", base+"/members/"+staffID+"/roles", hr, map[string]any{"role_ids": []string{hrRole}}), 200, "hr promote staff to hr")

	// ระงับ staff แล้วเข้าไม่ได้ทันที (token เดิมยังใช้ได้ แต่สิทธิ์ resolve จาก DB)
	a.expect(a.do("PATCH", base+"/members/"+staffID, hr, map[string]any{"status": "deleted"}), 400, "invalid member status")
	a.expect(a.do("PATCH", base+"/members/"+staffID, hr, suspended), 200, "suspend staff")
	a.expect(a.do("GET", base+"/access", staff, nil), 403, "suspended staff access")
	a.expect(a.do("PATCH", base+"/members/"+staffID, hr, map[string]any{"status": "active"}), 200, "activate staff")
	a.expect(a.do("GET", base+"/access", staff, nil), 200, "reactivated staff access")

	// role
	a.expect(a.do("DELETE", base+"/roles/"+hrRole, owner, nil), 409, "delete role in use")
	roles := a.expect(a.do("GET", base+"/roles", owner, nil), 200, "list roles").list()
	ownerRole := roles[0].(map[string]any)
	if ownerRole["code"] != "owner" || ownerRole["is_system"] != true {
		t.Fatalf("first role should be system owner, got %v", ownerRole)
	}
	a.expect(a.do("PUT", base+"/roles/"+ownerRole["id"].(string), owner, map[string]any{"name": "Boss", "permissions": []string{}}), 422, "edit owner role")
	// timestamp ถูกจัดการโดย gorm (domain ไม่รู้จัก created_at/updated_at)
	before := a.roleTimestamps(salesRole)
	time.Sleep(20 * time.Millisecond)
	upd := a.expect(a.do("PUT", base+"/roles/"+salesRole, owner, map[string]any{"name": "Sales Team", "permissions": []string{"sales.order:read"}}), 200, "update sales role").data()
	after := a.roleTimestamps(salesRole)
	if before.CreatedAt.IsZero() || !after.CreatedAt.Equal(before.CreatedAt) {
		t.Fatalf("created_at should be set once and never change: before=%v after=%v", before.CreatedAt, after.CreatedAt)
	}
	if !after.UpdatedAt.After(before.UpdatedAt) {
		t.Fatalf("updated_at should move forward on update: before=%v after=%v", before.UpdatedAt, after.UpdatedAt)
	}
	if got := toStrings(upd["permissions"].([]any)); !slices.Equal(got, []string{"sales.order:read"}) {
		t.Fatalf("updated permissions = %v", got)
	}
	a.expect(a.do("DELETE", base+"/roles/"+salesRole, owner, nil), 204, "delete unused sales role")
	a.expect(a.do("GET", "/api/v1/companies/not-a-uuid/access", owner, nil), 400, "bad company id")
}

type timestamps struct{ CreatedAt, UpdatedAt time.Time }

func (a api) roleTimestamps(id string) timestamps {
	a.t.Helper()
	var ts timestamps
	if err := a.db.Raw("SELECT created_at, updated_at FROM identity_roles WHERE id = ?", id).Scan(&ts).Error; err != nil {
		a.t.Fatal(err)
	}
	return ts
}

func toStrings(in []any) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = v.(string)
	}
	return out
}

// TestListSearchViaURLQuery: การค้นหา/กรอง/เรียง/แบ่งหน้าผ่าน URL query
// frontend ส่ง query ของหน้าเดิมมาตรงๆ ต้องได้ผลเหมือนเดิมทุกครั้ง (กด Back แล้วได้หน้าการค้นหาเดิม)
func TestListSearchViaURLQuery(t *testing.T) {
	a := setup(t)
	a.register("owner@example.com", "Owner")
	for _, n := range []string{"Somchai", "Somsak", "Malee", "Niran_x"} {
		a.register(strings.ToLower(n)+"@example.com", n)
	}
	owner := a.login("owner@example.com")
	compA := a.createCompany(owner)
	base := "/api/v1/companies/" + compA
	sales := a.expect(a.do("POST", base+"/roles", owner, map[string]any{"code": "sales", "name": "Sales", "permissions": []string{"sales.order:*"}}), 201, "role").data()["id"].(string)
	for _, n := range []string{"somchai", "somsak", "malee", "niran_x"} {
		a.expect(a.do("POST", base+"/members", owner, map[string]any{"email": n + "@example.com", "role_ids": []string{sales}}), 201, "add "+n)
	}
	maleeID := ""
	for _, m := range a.expect(a.do("GET", base+"/members?q=malee", owner, nil), 200, "find malee").list() {
		maleeID = m.(map[string]any)["user"].(map[string]any)["id"].(string)
	}
	a.expect(a.do("PATCH", base+"/members/"+maleeID, owner, map[string]any{"status": "suspended"}), 200, "suspend malee")

	names := func(r resp) []string {
		var out []string
		for _, m := range r.list() {
			out = append(out, m.(map[string]any)["user"].(map[string]any)["name"].(string))
		}
		return out
	}

	// ค่าเริ่มต้น: เรียงตามชื่อ, หน้า 1, 20 ต่อหน้า
	r := a.expect(a.do("GET", base+"/members", owner, nil), 200, "list members")
	if got := names(r); !slices.Equal(got, []string{"Malee", "Niran_x", "Owner", "Somchai", "Somsak"}) || r.total() != 5 {
		t.Fatalf("default list = %v total=%d", got, r.total())
	}
	meta := r.body["meta"].(map[string]any)
	if meta["page"].(float64) != 1 || meta["page_size"].(float64) != 20 {
		t.Fatalf("meta = %v", meta)
	}

	// ค้นหาข้อความ (ไม่สนตัวพิมพ์) + เรียงมากไปน้อย
	if got := names(a.expect(a.do("GET", base+"/members?q=SOM&sort=-name", owner, nil), 200, "search som")); !slices.Equal(got, []string{"Somsak", "Somchai"}) {
		t.Fatalf("q=SOM = %v", got)
	}
	// "_" ต้องถูกค้นแบบตรงตัว ไม่ใช่ wildcard
	if got := names(a.expect(a.do("GET", base+"/members?q=n_x", owner, nil), 200, "search underscore")); !slices.Equal(got, []string{"Niran_x"}) {
		t.Fatalf("q=n_x = %v", got)
	}
	// filter หลายค่า + filter ตาม role
	if got := names(a.expect(a.do("GET", base+"/members?status=suspended", owner, nil), 200, "status")); !slices.Equal(got, []string{"Malee"}) {
		t.Fatalf("status=suspended = %v", got)
	}
	if r := a.expect(a.do("GET", base+"/members?status=active,suspended&role_id="+sales, owner, nil), 200, "role filter"); r.total() != 4 {
		t.Fatalf("role_id filter total = %d, want 4", r.total())
	}

	// แบ่งหน้าใน DB: total คงที่, หน้าไม่ซ้ำกัน, หน้าเกินข้อมูลยังได้ total ถูก
	p1 := a.expect(a.do("GET", base+"/members?page_size=2&page=1", owner, nil), 200, "page 1")
	p3 := a.expect(a.do("GET", base+"/members?page_size=2&page=3", owner, nil), 200, "page 3")
	p9 := a.expect(a.do("GET", base+"/members?page_size=2&page=9", owner, nil), 200, "page 9")
	if !slices.Equal(names(p1), []string{"Malee", "Niran_x"}) || !slices.Equal(names(p3), []string{"Somsak"}) {
		t.Fatalf("pages = %v / %v", names(p1), names(p3))
	}
	if len(p9.list()) != 0 || p9.total() != 5 || p1.total() != 5 {
		t.Fatalf("page 9 = %v total=%d", p9.list(), p9.total())
	}

	// query parameter ที่ผิด -> 400, ที่ไม่รู้จัก -> เพิกเฉย
	for _, bad := range []string{"page=0", "page_size=101", "sort=password_hash", "status=deleted", "role_id=x"} {
		a.expect(a.do("GET", base+"/members?"+bad, owner, nil), 400, "bad query "+bad)
	}
	a.expect(a.do("GET", base+"/members?utm_source=mail", owner, nil), 200, "unknown param ignored")

	// roles ใช้รูปแบบเดียวกัน (me/companies อยู่ที่ organization module)
	if r := a.expect(a.do("GET", base+"/roles?is_system=false", owner, nil), 200, "roles"); r.total() != 1 {
		t.Fatalf("non-system roles = %d", r.total())
	}
	if r := a.expect(a.do("GET", base+"/roles?q=own", owner, nil), 200, "roles q"); r.total() != 1 || r.list()[0].(map[string]any)["code"] != "owner" {
		t.Fatalf("roles q=own = %v", r.list())
	}
}

// TestSeedUser: ผู้ดูแลระบบเริ่มต้น (INITIAL_ADMIN_*) ถูกสร้างครั้งเดียว — เริ่มโปรแกรมใหม่ไม่สร้างซ้ำ / ไม่รีเซ็ตรหัสผ่าน
func TestSeedUser(t *testing.T) {
	a := setup(t)
	ctx := context.Background()

	created, err := a.mod.SeedUser(ctx, "Admin@Example.com", "Administrator", "admin-pass-123")
	if err != nil || !created {
		t.Fatalf("first seed: created=%v err=%v", created, err)
	}
	r := a.expect(a.do("POST", "/api/v1/auth/tokens", "", map[string]any{"email": "admin@example.com", "password": "admin-pass-123"}), 201, "admin login")
	if u := r.data()["user"].(map[string]any); u["name"] != "Administrator" || u["status"] != "active" {
		t.Fatalf("admin = %v", u)
	}

	created, err = a.mod.SeedUser(ctx, "admin@example.com", "Administrator", "changed-pass-456")
	if err != nil || created {
		t.Fatalf("second seed: created=%v err=%v", created, err)
	}
	a.expect(a.do("POST", "/api/v1/auth/tokens", "", map[string]any{"email": "admin@example.com", "password": "admin-pass-123"}), 201, "old password still works")
	a.expect(a.do("POST", "/api/v1/auth/tokens", "", map[string]any{"email": "admin@example.com", "password": "changed-pass-456"}), 401, "password not reset")

	if _, err := a.mod.SeedUser(ctx, "ADMIN_USERNAME", "Administrator", "admin-pass-123"); err == nil {
		t.Fatal("placeholder username (not an email) must be rejected")
	}
	if _, err := a.mod.SeedUser(ctx, "other@example.com", "Administrator", "short"); err == nil {
		t.Fatal("short password must be rejected")
	}
}

// ผู้ดูแลบริษัทสร้างบัญชีให้พนักงานที่ยังไม่มีบัญชี (รหัสผ่านชั่วคราว) แล้วพนักงานต้องเปลี่ยนรหัสผ่านก่อนใช้งานบริษัท
func TestAddMemberWithNewAccount(t *testing.T) {
	a := setup(t)
	a.register("owner@example.com", "Owner")
	a.register("existing@example.com", "Existing")
	owner := a.login("owner@example.com")
	base := "/api/v1/companies/" + a.createCompany(owner)
	role := a.expect(a.do("POST", base+"/roles", owner, map[string]any{
		"code": "viewer", "name": "Viewer", "permissions": []string{"identity.member:read"},
	}), 201, "create role").data()["id"].(string)

	// ไม่พบบัญชี และไม่ได้ขอสร้าง = 404 (frontend แสดงช่องสร้างบัญชี)
	a.expect(a.do("POST", base+"/members", owner, map[string]any{"email": "new@example.com", "role_ids": []string{role}}), 404, "unknown email")

	newUser := map[string]any{"name": "New Staff", "password": "temp-pass-123"}
	a.expect(a.do("POST", base+"/members", owner, map[string]any{"email": "new@example.com", "role_ids": []string{role}, "new_user": map[string]any{"name": "x", "password": "short"}}), 400, "weak temp password")
	a.expect(a.do("POST", base+"/members", owner, map[string]any{"email": "New@Example.com", "role_ids": []string{role}, "new_user": newUser}), 201, "add with new account")
	// มีบัญชีอยู่แล้ว = ไม่ตั้งรหัสผ่านทับ
	a.expect(a.do("POST", base+"/members", owner, map[string]any{"email": "existing@example.com", "role_ids": []string{role}, "new_user": newUser}), 409, "new_user for existing email")

	login := a.expect(a.do("POST", "/api/v1/auth/tokens", "", map[string]any{"email": "new@example.com", "password": "temp-pass-123"}), 201, "login with temp password")
	if u := login.data()["user"].(map[string]any); u["must_change_password"] != true || u["name"] != "New Staff" {
		t.Fatalf("new user = %v", u)
	}
	staff := login.data()["access_token"].(string)
	newID := login.data()["user"].(map[string]any)["id"].(string)

	// ผู้ดูแลเห็นสมาชิกใหม่ว่า "รอเปลี่ยนรหัสผ่าน" และเปิดหน้าสมาชิก / บทบาทรายตัวได้
	if m := a.expect(a.do("GET", base+"/members/"+newID, owner, nil), 200, "get member").data(); m["user"].(map[string]any)["must_change_password"] != true || len(m["role_ids"].([]any)) != 1 {
		t.Fatalf("member = %v", m)
	}
	a.expect(a.do("GET", base+"/members/"+uuid.NewString(), owner, nil), 404, "get non-member")
	if r := a.expect(a.do("GET", base+"/roles/"+role, owner, nil), 200, "get role").data(); r["code"] != "viewer" {
		t.Fatalf("role = %v", r)
	}
	a.expect(a.do("GET", base+"/roles/"+uuid.NewString(), owner, nil), 404, "get unknown role")

	// ยังไม่เปลี่ยนรหัสผ่าน: เข้าข้อมูลบริษัทไม่ได้ แต่ดู / เปลี่ยนข้อมูลตัวเองได้
	if r := a.expect(a.do("GET", base+"/members", staff, nil), 403, "before password change"); r.body["error"].(map[string]any)["code"] != "password_change_required" {
		t.Fatalf("error = %v", r.body)
	}
	ok, err := a.mod.Authorize(context.Background(), uuid.MustParse(login.data()["user"].(map[string]any)["id"].(string)), uuid.MustParse(base[len("/api/v1/companies/"):]), "identity.member:read")
	if err != nil || ok {
		t.Fatalf("facade authorize before change = %v %v", ok, err)
	}
	a.expect(a.do("GET", "/api/v1/me", staff, nil), 200, "me before change")
	a.expect(a.do("PUT", "/api/v1/me/password", staff, map[string]any{"old_password": "temp-pass-123", "new_password": "my-own-pass-1"}), 204, "change password")

	if me := a.expect(a.do("GET", "/api/v1/me", staff, nil), 200, "me after change").data(); me["must_change_password"] != false {
		t.Fatalf("me = %v", me)
	}
	a.expect(a.do("GET", base+"/members", staff, nil), 200, "after password change")
}

// พนักงานลืมรหัสผ่าน: ผู้ดูแลบริษัทตั้งรหัสผ่านชั่วคราวให้ — ต้องเปลี่ยนเองก่อนใช้งานบริษัท
// owner / ผู้ดูแลระบบลืมรหัสผ่าน: ผู้ดูแลเซิร์ฟเวอร์ใช้คำสั่ง reset-password (Module.ResetPassword)
func TestResetMemberPassword(t *testing.T) {
	a := setup(t)
	ctx := context.Background()
	a.register("owner@example.com", "Owner")
	a.register("admin@example.com", "Admin")
	a.register("viewer@example.com", "Viewer")
	a.register("other-owner@example.com", "Other Owner")
	owner := a.login("owner@example.com")
	companyID := a.createCompany(owner)
	base := "/api/v1/companies/" + companyID
	viewerRole := a.expect(a.do("POST", base+"/roles", owner, map[string]any{
		"code": "viewer", "name": "Viewer", "permissions": []string{"identity.member:read"},
	}), 201, "viewer role").data()["id"].(string)
	adminRole := a.expect(a.do("POST", base+"/roles", owner, map[string]any{
		"code": "admin", "name": "Admin", "permissions": []string{"identity.member:read", "identity.member:manage"},
	}), 201, "admin role").data()["id"].(string)
	a.expect(a.do("POST", base+"/members", owner, map[string]any{"email": "admin@example.com", "role_ids": []string{adminRole}}), 201, "add admin")
	a.expect(a.do("POST", base+"/members", owner, map[string]any{"email": "viewer@example.com", "role_ids": []string{viewerRole}}), 201, "add viewer")
	a.expect(a.do("POST", base+"/members", owner, map[string]any{
		"email": "staff@example.com", "role_ids": []string{viewerRole}, "new_user": map[string]any{"name": "Staff", "password": "temp-pass-123"},
	}), 201, "add staff")
	staffLogin := a.expect(a.do("POST", "/api/v1/auth/tokens", "", map[string]any{"email": "staff@example.com", "password": "temp-pass-123"}), 201, "staff first login")
	staffID := staffLogin.data()["user"].(map[string]any)["id"].(string)
	staffOld := staffLogin.data()["access_token"].(string)
	a.expect(a.do("PUT", "/api/v1/me/password", staffOld, map[string]any{"old_password": "temp-pass-123", "new_password": "staff-own-pass"}), 204, "staff sets own password")
	a.expect(a.do("GET", base+"/members", staffOld, nil), 200, "staff works normally")

	admin := a.login("admin@example.com")
	viewer := a.login("viewer@example.com")
	me := func(token string) string {
		return a.expect(a.do("GET", "/api/v1/me", token, nil), 200, "me").data()["id"].(string)
	}
	reset := func(token, userID string, body any) resp {
		return a.do("PUT", base+"/members/"+userID+"/password", token, body)
	}

	// สิทธิ์และกฎการจัดการสมาชิก
	a.expect(reset(viewer, staffID, map[string]any{"password": "new-temp-pass"}), 403, "viewer cannot reset")
	a.expect(reset(admin, me(owner), map[string]any{"password": "new-temp-pass"}), 403, "admin cannot reset owner")
	a.expect(reset(admin, me(admin), map[string]any{"password": "new-temp-pass"}), 422, "cannot reset self here")
	a.expect(reset(admin, uuid.NewString(), map[string]any{"password": "new-temp-pass"}), 404, "non-member")
	a.expect(reset(admin, staffID, map[string]any{"password": "short"}), 400, "weak password")
	a.expect(reset(admin, staffID, map[string]any{}), 400, "missing password")

	a.expect(reset(admin, staffID, map[string]any{"password": "admin-temp-123"}), 204, "admin resets staff")
	a.expect(a.do("POST", "/api/v1/auth/tokens", "", map[string]any{"email": "staff@example.com", "password": "staff-own-pass"}), 401, "old password no longer works")
	login := a.expect(a.do("POST", "/api/v1/auth/tokens", "", map[string]any{"email": "staff@example.com", "password": "admin-temp-123"}), 201, "login with temp password")
	if login.data()["user"].(map[string]any)["must_change_password"] != true {
		t.Fatalf("user after reset = %v", login.data()["user"])
	}
	// session เดิมก็ถูกบังคับให้เปลี่ยนรหัสผ่านก่อน (สถานะอยู่ที่บัญชี ไม่ใช่ที่ token)
	if r := a.expect(a.do("GET", base+"/members", staffOld, nil), 403, "old session after reset"); r.body["error"].(map[string]any)["code"] != "password_change_required" {
		t.Fatalf("error = %v", r.body)
	}
	staff := login.data()["access_token"].(string)
	a.expect(a.do("PUT", "/api/v1/me/password", staff, map[string]any{"old_password": "admin-temp-123", "new_password": "staff-new-pass"}), 204, "staff changes again")
	a.expect(a.do("GET", base+"/members", staff, nil), 200, "staff back to work")

	// เวลาที่รีเซ็ตอยู่ที่ membership ของบริษัท (audit log ของบริษัทเห็นว่าใครรีเซ็ต)
	var resetAt *time.Time
	if err := a.db.Raw("SELECT password_reset_at FROM identity_memberships WHERE company_id = ? AND user_id = ?", companyID, staffID).Scan(&resetAt).Error; err != nil || resetAt == nil {
		t.Fatalf("password_reset_at = %v err = %v", resetAt, err)
	}

	// บัญชีที่เป็นสมาชิกบริษัทอื่นด้วย — ผู้ดูแลบริษัทนี้รีเซ็ตไม่ได้ (บัญชีใช้ร่วมทุกบริษัท)
	other := a.login("other-owner@example.com")
	otherBase := "/api/v1/companies/" + a.createCompany(other)
	otherRole := a.expect(a.do("POST", otherBase+"/roles", other, map[string]any{
		"code": "viewer", "name": "Viewer", "permissions": []string{"identity.member:read"},
	}), 201, "other role").data()["id"].(string)
	a.expect(a.do("POST", otherBase+"/members", other, map[string]any{"email": "staff@example.com", "role_ids": []string{otherRole}}), 201, "staff joins other company")
	if r := a.expect(reset(admin, staffID, map[string]any{"password": "admin-temp-456"}), 422, "member of other company"); r.body["error"] == nil {
		t.Fatalf("body = %v", r.body)
	}
	// พักใช้งานในบริษัทอื่นก็ยังนับ (บัญชีเดียวกัน)
	a.expect(a.do("PATCH", otherBase+"/members/"+staffID, other, map[string]any{"status": "suspended"}), 200, "suspend in other company")
	a.expect(reset(admin, staffID, map[string]any{"password": "admin-temp-456"}), 422, "suspended in other company still counts")
	a.expect(a.do("POST", "/api/v1/auth/tokens", "", map[string]any{"email": "staff@example.com", "password": "staff-new-pass"}), 201, "password unchanged after refusal")

	// owner ลืมรหัสผ่าน — คำสั่ง reset-password ของเซิร์ฟเวอร์
	if err := a.mod.ResetPassword(ctx, "Owner@Example.com", "operator-temp-1"); err != nil {
		t.Fatal(err)
	}
	ownerLogin := a.expect(a.do("POST", "/api/v1/auth/tokens", "", map[string]any{"email": "owner@example.com", "password": "operator-temp-1"}), 201, "owner temp login")
	if ownerLogin.data()["user"].(map[string]any)["must_change_password"] != true {
		t.Fatalf("owner after operator reset = %v", ownerLogin.data()["user"])
	}
	if err := a.mod.ResetPassword(ctx, "nobody@example.com", "operator-temp-1"); err == nil {
		t.Fatal("unknown email must fail")
	}
	if err := a.mod.ResetPassword(ctx, "owner@example.com", "short"); err == nil {
		t.Fatal("weak password must fail")
	}
}

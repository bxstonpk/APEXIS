package assets_test

// Integration test: HTTP -> application -> gorm -> PostgreSQL จริง (ทรัพย์สินถาวร + ledger)
// รันด้วย: IDENTITY_TEST_DSN="postgres://user:pass@localhost:5432/db?sslmode=disable" go test ./internal/modules/assets/
// (ไม่ได้ตั้ง env = skip) — test จะ DROP ทุกตารางใน DB นั้น ห้ามชี้ไป DB จริง

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"apexis/backend/internal/modules/assets"
	"apexis/backend/internal/modules/identity"
	"apexis/backend/internal/modules/ledger"
	"apexis/backend/internal/modules/organization"
	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/integration"
	"apexis/backend/internal/platform/reports"
)

type obj = map[string]any

type api struct {
	t   *testing.T
	srv *httptest.Server
	pur *fakePurchasing
}

// fakePurchasing แทน module จัดซื้อ: เอกสารซื้อของรายการบัญชีตามที่ test ตั้ง
type fakePurchasing struct {
	docs map[uuid.UUID]integration.PurchaseEntryDoc
}

func (f *fakePurchasing) PurchaseDocuments(_ context.Context, _ uuid.UUID, ids []uuid.UUID) ([]integration.PurchaseEntryDoc, error) {
	var out []integration.PurchaseEntryDoc
	for _, id := range ids {
		if d, ok := f.docs[id]; ok {
			out = append(out, d)
		}
	}
	return out, nil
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
	for _, migrate := range []func(*gorm.DB) error{identity.Migrate, organization.Migrate, ledger.Migrate, assets.Migrate} {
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
	pur := &fakePurchasing{docs: map[uuid.UUID]integration.PurchaseEntryDoc{}}
	am := assets.New(db, idm, org, led, pur)
	am.RegisterRoutes(mux)
	for _, h := range []integration.CompanyCreatedHook{led.ProvisionCompany, am.ProvisionCompany} {
		org.OnCompanyCreated(h)
	}
	reg := reports.NewRegistry()
	am.RegisterReports(reg)
	mux.Handle("GET /api/v1/companies/{companyID}/reports", idm.Authenticate(reg))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return api{t: t, srv: srv, pur: pur}
}

// TestFixedAssets: ค่าตั้ง / หมวดเริ่มต้น -> ขึ้นทะเบียนจากบรรทัดบัญชี (แบ่งบรรทัด, เกินยอด) / ยกมา
// -> ค่าเสื่อมประจำเดือน (preview, catch-up, ลงเรียงเดือน) -> รายงานทะเบียน -> โอนย้าย -> จำหน่าย -> ยกเลิกย้อนกลับทั้งหมด
func TestFixedAssets(t *testing.T) {
	a := setup(t)
	owner := a.user("owner@example.com")
	outsider := a.user("outsider@example.com")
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
	eq := func(v any, want string) bool {
		return decimal.RequireFromString(v.(string)).Equal(decimal.RequireFromString(want))
	}

	// ---------- ค่าตั้ง / หมวด / สิทธิ์ ----------
	a.expect(a.do("GET", base+"/fixed-assets", outsider, nil), 403, "outsider")
	s := a.expect(a.do("GET", base+"/fixed-asset-settings", owner, nil), 200, "settings").data()
	if s["journal"].(obj)["code"] != "GEN" || s["disposal_account"].(obj)["code"] != "6100000000" {
		t.Fatalf("provisioned settings = %v", s)
	}
	cats := map[string]string{}
	for _, c := range objs(a.expect(a.do("GET", base+"/fixed-asset-categories", owner, nil), 200, "categories").body["data"]) {
		cats[c["code"].(string)] = c["id"].(string)
		if c["code"] == "EQUIPMENT" && (c["useful_life_months"].(float64) != 60 || c["accumulated_account"].(obj)["code"] != "1206060000") {
			t.Fatalf("equipment category = %v", c)
		}
	}
	if len(cats) != 3 || cats["LAND"] == "" || cats["BUILDING"] == "" {
		t.Fatalf("categories = %v", cats)
	}
	a.expect(a.do("POST", base+"/fixed-asset-categories", owner, obj{"code": "veh", "name": "ยานพาหนะ", "cost_account_id": acc["1206030000"],
		"depreciable": true}), 400, "depreciable without accounts")
	a.expect(a.do("POST", base+"/fixed-asset-categories", owner, obj{"code": "land", "name": "x", "cost_account_id": acc["1206010000"]}), 409, "duplicate code")
	veh := a.expect(a.do("POST", base+"/fixed-asset-categories", owner, obj{"code": "veh", "name": "ยานพาหนะ", "cost_account_id": acc["1206030000"],
		"depreciable": true, "accumulated_account_id": acc["1206060000"], "expense_account_id": acc["5311020000"], "useful_life_months": 60}), 201, "vehicle").data()
	if veh["code"] != "VEH" || veh["asset_count"].(float64) != 0 {
		t.Fatalf("vehicle = %v", veh)
	}

	// ---------- ซื้อทรัพย์สิน (รายการบัญชีที่ผ่านแล้ว) ----------
	dept := a.expect(a.do("POST", base+"/departments", owner, obj{"code": "ADM", "name": "บริหาร"}), 201, "department").id()
	purchase := a.expect(a.do("POST", base+"/journal-entries", owner, obj{"journal_id": journals["GEN"], "date": "2026-01-15", "description": "ซื้อทรัพย์สิน",
		"status": "posted", "lines": []obj{
			{"account_id": acc["1206030000"], "debit": "120000", "credit": nil, "description": "คอมพิวเตอร์ 2 ชุด"},
			{"account_id": acc["1206010000"], "debit": "500000", "credit": nil},
			{"account_id": acc["1101010100"], "debit": nil, "credit": "620000"},
		}}), 201, "purchase entry").data()
	entryID := purchase["id"].(string)
	// เอกสารซื้อของรายการ: บรรทัดสินค้าแสดงเฉพาะที่ลงบัญชีราคาทุนเดียวกับบรรทัดที่มา
	a.pur.docs[uuid.MustParse(entryID)] = integration.PurchaseEntryDoc{EntryID: uuid.MustParse(entryID), Type: "goods_receipt", ID: uuid.New(), DocumentNo: "RC2026-000001",
		Supplier: integration.Ref{Code: "S001", Name: "ผู้ขาย"}, Items: []integration.PurchaseEntryItem{
			{AccountID: uuid.MustParse(acc["1206030000"]), Item: integration.Ref{Code: "NB", Name: "โน้ตบุ๊ก"}, Quantity: decimal.NewFromInt(2), Amount: decimal.NewFromInt(120000)},
			{AccountID: uuid.MustParse(acc["5309050000"]), Item: integration.Ref{Code: "PAPER", Name: "กระดาษ"}, Quantity: decimal.NewFromInt(1), Amount: decimal.NewFromInt(500)},
		}}
	sources := objs(a.expect(a.do("GET", base+"/fixed-asset-sources", owner, nil), 200, "sources").body["data"])
	if len(sources) != 2 {
		t.Fatalf("sources = %v", sources)
	}
	for _, s := range sources {
		d, _ := s["document"].(obj)
		if d == nil || d["document_no"] != "RC2026-000001" || d["supplier"].(obj)["name"] != "ผู้ขาย" {
			t.Fatalf("source document = %v", s)
		}
		items := objs(d["items"])
		if s["account"].(obj)["code"] == "1206030000" && (len(items) != 1 || items[0]["item"].(obj)["code"] != "NB" || !eq(items[0]["quantity"], "2")) ||
			s["account"].(obj)["code"] == "1206010000" && len(items) != 0 {
			t.Fatalf("source items = %v", s)
		}
	}
	if only := objs(a.expect(a.do("GET", base+"/fixed-asset-sources?category_id="+cats["LAND"], owner, nil), 200, "land sources").body["data"]); len(only) != 1 || !eq(only[0]["remaining"], "500000") {
		t.Fatalf("land sources = %v", only)
	}
	register := func(body obj, status int, what string) resp {
		return a.expect(a.do("POST", base+"/fixed-assets", owner, body), status, what)
	}
	fromLine := func(line int, cat string, extra obj) obj {
		b := obj{"source": "ledger", "entry_id": entryID, "line_no": line, "category_id": cat, "name": "คอมพิวเตอร์"}
		for k, v := range extra {
			b[k] = v
		}
		return b
	}
	register(fromLine(1, cats["LAND"], nil), 422, "line not on category cost account")
	register(fromLine(3, cats["EQUIPMENT"], nil), 404, "credit line")
	pc1 := register(fromLine(1, cats["EQUIPMENT"], obj{"cost": "60000", "in_service_on": "2026-02-01", "department_id": dept}), 201, "pc 1").data()
	if pc1["acquired_on"] != "2026-01-15" || !eq(pc1["monthly_depreciation"], "1000") || pc1["source"].(obj)["entry_no"] != purchase["entry_no"] {
		t.Fatalf("pc 1 = %v", pc1)
	}
	register(fromLine(1, cats["EQUIPMENT"], obj{"cost": "60000.01"}), 422, "over the unregistered amount")
	pc2 := register(fromLine(1, cats["EQUIPMENT"], obj{"cost": "60000", "useful_life_months": 12, "name": "คอมพิวเตอร์ 2"}), 201, "pc 2").data()
	land := register(fromLine(2, cats["LAND"], obj{"name": "ที่ดินสำนักงาน"}), 201, "land").data()
	if !eq(land["cost"], "500000") || land["depreciable"] != false || land["fully_depreciated_on"] != nil {
		t.Fatalf("land = %v", land)
	}
	if left := objs(a.expect(a.do("GET", base+"/fixed-asset-sources", owner, nil), 200, "sources after").body["data"]); len(left) != 0 {
		t.Fatalf("sources after = %v", left)
	}
	a.expect(a.do("POST", base+"/fixed-assets/"+land["id"].(string)+"/cancel", owner, nil), 200, "cancel land")
	if left := objs(a.expect(a.do("GET", base+"/fixed-asset-sources", owner, nil), 200, "sources after cancel").body["data"]); len(left) != 1 {
		t.Fatalf("sources after cancel = %v", left)
	}
	register(fromLine(2, cats["LAND"], obj{"name": "ที่ดินสำนักงาน"}), 201, "land again")

	// ยกมา: อาคาร 2,400,000 อายุ 20 ปี ใช้ไป 6 ปี (ค่าเสื่อมสะสม 720,000 ณ 31/12/2025) -> เดือนละ 10,000
	bldg := register(obj{"source": "opening", "category_id": cats["BUILDING"], "name": "อาคารสำนักงาน", "acquired_on": "2020-01-01", "cost": "2400000",
		"opening_as_of": "2025-12-31", "opening_accumulated": "720000"}, 201, "opening building").data()
	if !eq(bldg["monthly_depreciation"], "10000") || bldg["fully_depreciated_on"] != "2039-12-31" || !eq(bldg["book_value"], "1680000") {
		t.Fatalf("building = %v", bldg)
	}
	register(obj{"source": "opening", "category_id": cats["BUILDING"], "name": "x", "acquired_on": "2020-01-01", "cost": "100",
		"opening_as_of": "2025-12-31", "opening_accumulated": "101"}, 422, "opening above depreciable amount")

	// ---------- ค่าเสื่อมประจำเดือน ----------
	prev := a.expect(a.do("GET", base+"/depreciation-runs/preview?year=2026&month=1", owner, nil), 200, "preview jan").data()
	// pc 2: 60,000 / 12 เดือน, เริ่ม 15 ม.ค. -> 17/31 เดือน = 2,741.94; อาคาร 10,000; pc 1 เริ่ม ก.พ.
	if !eq(prev["total"], "12741.94") || len(objs(prev["lines"])) != 2 {
		t.Fatalf("preview jan = %v", prev)
	}
	jan := a.expect(a.do("POST", base+"/depreciation-runs", owner, obj{"year": 2026, "month": 1}), 201, "post jan").data()
	if jan["date"] != "2026-01-31" || jan["status"] != "posted" || jan["asset_count"].(float64) != 2 {
		t.Fatalf("jan = %v", jan)
	}
	entry := a.expect(a.do("GET", base+"/journal-entries/"+jan["entry_id"].(string), owner, nil), 200, "jan entry").data()
	if entry["status"] != "posted" || !eq(entry["total_debit"], "12741.94") || len(objs(entry["lines"])) != 4 {
		t.Fatalf("jan entry = %v", entry)
	}
	a.expect(a.do("POST", base+"/depreciation-runs", owner, obj{"year": 2026, "month": 1}), 409, "jan twice")
	a.expect(a.do("GET", base+"/depreciation-runs/preview?year=2025&month=12", owner, nil), 422, "before latest")
	a.expect(a.do("POST", base+"/fixed-assets/"+pc2["id"].(string)+"/cancel", owner, nil), 422, "cancel depreciated")
	a.expect(a.do("PUT", base+"/fixed-assets/"+pc2["id"].(string), owner, obj{"name": "คอมพิวเตอร์ 2", "category_id": cats["EQUIPMENT"],
		"acquired_on": "2026-01-15", "cost": "50000", "useful_life_months": 12}), 422, "change cost after depreciation")
	renamed := a.expect(a.do("PUT", base+"/fixed-assets/"+pc2["id"].(string), owner, obj{"name": "โน้ตบุ๊ก", "category_id": cats["EQUIPMENT"],
		"acquired_on": "2026-01-15", "in_service_on": "2026-01-15", "cost": "60000", "useful_life_months": 12}), 200, "rename").data()
	if renamed["name"] != "โน้ตบุ๊ก" {
		t.Fatalf("renamed = %v", renamed)
	}

	// ข้าม ก.พ. -> มี.ค. ลงค่าเสื่อมค้าง (catch-up): pc 1 2,000, pc 2 10,000, อาคาร 20,000
	mar := a.expect(a.do("POST", base+"/depreciation-runs", owner, obj{"year": 2026, "month": 3}), 201, "post mar").data()
	if !eq(mar["total"], "32000") {
		t.Fatalf("mar = %v", mar)
	}
	rep := a.expect(a.do("GET", base+"/reports?book=fixed-asset-register&end_date=2026-03-31", owner, nil), 200, "register").body
	tot := rep["data"].(obj)["totals"].(obj)
	if !eq(tot["cost"], "3020000") || !eq(tot["accumulated_depreciation"], "764741.94") || rep["meta"].(obj)["total"].(float64) != 4 {
		t.Fatalf("register = %v", rep)
	}
	if old := a.expect(a.do("GET", base+"/reports?book=fixed-asset-register&end_date=2026-01-31", owner, nil), 200, "register jan").body; !eq(old["data"].(obj)["totals"].(obj)["accumulated_depreciation"], "732741.94") {
		t.Fatalf("register jan = %v", old)
	}

	// ---------- โอนย้าย ----------
	a.expect(a.do("POST", base+"/fixed-assets/"+pc1["id"].(string)+"/transfer", owner, obj{"date": "2026-04-01", "department_id": dept}), 422, "unchanged")
	moved := a.expect(a.do("POST", base+"/fixed-assets/"+pc1["id"].(string)+"/transfer", owner, obj{"date": "2026-04-01", "location": "ชั้น 3"}), 200, "transfer").data()
	if moved["department"] != nil || moved["location"] != "ชั้น 3" || len(objs(moved["transfers"])) != 1 || objs(moved["transfers"])[0]["from_department"].(obj)["code"] != "ADM" {
		t.Fatalf("moved = %v", moved)
	}

	// ---------- จำหน่าย ----------
	pid := pc2["id"].(string)
	a.expect(a.do("POST", base+"/fixed-assets/"+pid+"/dispose", owner, obj{"kind": "sale", "date": "2026-03-15"}), 422, "run covers the date")
	sold := a.expect(a.do("POST", base+"/fixed-assets/"+pid+"/dispose", owner, obj{"kind": "sale", "date": "2026-04-10", "reference": "INV-1"}), 200, "dispose").data()
	d := sold["disposal"].(obj)
	// ค่าเสื่อมถึง 10 เม.ย. = 14,408.60 (ลงแล้ว 12,741.94 -> เพิ่ม 1,666.66), มูลค่าตามบัญชี 45,591.40
	if sold["status"] != "disposed" || !eq(d["depreciation"], "1666.66") || !eq(d["book_value"], "45591.4") {
		t.Fatalf("sold = %v", sold)
	}
	de := a.expect(a.do("GET", base+"/journal-entries/"+d["entry_id"].(string), owner, nil), 200, "disposal entry").data()
	if !eq(de["total_debit"], "60000") || len(objs(de["lines"])) != 4 {
		t.Fatalf("disposal entry = %v", de)
	}
	a.expect(a.do("POST", base+"/depreciation-runs/"+mar["id"].(string)+"/cancel", owner, nil), 422, "cancel run with disposed asset")
	a.expect(a.do("POST", base+"/depreciation-runs/"+jan["id"].(string)+"/cancel", owner, nil), 422, "cancel older run")
	back := a.expect(a.do("POST", base+"/fixed-assets/"+pid+"/cancel-disposal", owner, nil), 200, "cancel disposal").data()
	if back["status"] != "active" || back["disposal"] != nil || !eq(back["accumulated_depreciation"], "12741.94") {
		t.Fatalf("back = %v", back)
	}
	if e := a.expect(a.do("GET", base+"/journal-entries/"+d["entry_id"].(string), owner, nil), 200, "reversed").data(); e["status"] != "reversed" {
		t.Fatalf("disposal entry after cancel = %v", e)
	}

	// ---------- ยกเลิกย้อนกลับ ----------
	a.expect(a.do("POST", base+"/depreciation-runs/"+mar["id"].(string)+"/cancel", owner, nil), 200, "cancel mar")
	a.expect(a.do("POST", base+"/depreciation-runs/"+jan["id"].(string)+"/cancel", owner, nil), 200, "cancel jan")
	if x := a.expect(a.do("GET", base+"/fixed-assets/"+pid, owner, nil), 200, "pc 2 after").data(); !eq(x["accumulated_depreciation"], "0") || len(objs(x["depreciation"])) != 0 {
		t.Fatalf("pc 2 after = %v", x)
	}
	if x := a.expect(a.do("GET", base+"/fixed-assets/"+bldg["id"].(string), owner, nil), 200, "building after").data(); !eq(x["accumulated_depreciation"], "720000") {
		t.Fatalf("building after = %v", x)
	}
	a.expect(a.do("POST", base+"/fixed-assets/"+pid+"/cancel", owner, nil), 200, "cancel pc 2")
	runs := a.expect(a.do("GET", base+"/depreciation-runs?status=cancelled", owner, nil), 200, "runs").body
	if runs["meta"].(obj)["total"].(float64) != 2 {
		t.Fatalf("runs = %v", runs)
	}
	list := a.expect(a.do("GET", base+"/fixed-assets?status=active&q=คอม", owner, nil), 200, "list").body
	if list["meta"].(obj)["total"].(float64) != 1 {
		t.Fatalf("list = %v", list)
	}
}

package main

// integration test ของ baseline: รันด้วย IDENTITY_TEST_DSN (key=value) — ใช้ schema แยก ไม่ยุ่งกับตารางของ test อื่น

import (
	"context"
	"os"
	"testing"

	"gorm.io/gorm"

	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/migrate"
)

func openSchema(t *testing.T, schema string) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("IDENTITY_TEST_DSN")
	if dsn == "" {
		t.Skip("IDENTITY_TEST_DSN not set")
	}
	admin, err := database.OpenPostgres(dsn)
	if err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`, `CREATE SCHEMA ` + schema} {
		if err := admin.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	db, err := database.OpenPostgres(dsn + " search_path=" + schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if s, err := db.DB(); err == nil {
			s.Close()
		}
		admin.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`)
		if s, err := admin.DB(); err == nil {
			s.Close()
		}
	})
	return db
}

func count(t *testing.T, db *gorm.DB, sql string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := db.Raw(sql, args...).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMigrationsList(t *testing.T) {
	ms, err := migrate.Validate(migrations())
	if err != nil {
		t.Fatal(err)
	}
	if ms[0].Name != "baseline" {
		t.Fatalf("first migration = %s, want baseline", ms[0].Name)
	}
}

// ฐานข้อมูลใหม่: baseline สร้างทุกตาราง + trigger ของ audit แล้วบันทึกเวอร์ชัน; รันซ้ำ = ไม่ทำอะไร
func TestBaselineFreshDatabase(t *testing.T) {
	db := openSchema(t, "apexis_baseline_fresh")
	ctx := context.Background()
	res, err := migrate.Run(ctx, db, migrations())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Ran) != len(migrations()) || res.Ran[0] != "20261210000000" {
		t.Fatalf("ran = %v", res.Ran)
	}
	for _, table := range []string{"identity_users", "organization_companies", "ledger_accounts", "sales_invoices", "purchasing_invoices", "finance_receipts", "hr_employees", "audit_logs"} {
		if count(t, db, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = ?`, table) != 1 {
			t.Errorf("table %s missing", table)
		}
	}
	if count(t, db, `SELECT COUNT(*) FROM information_schema.triggers WHERE trigger_schema = current_schema()`) == 0 {
		t.Error("audit triggers missing")
	}
	if res, err := migrate.Run(ctx, db, migrations()); err != nil || len(res.Ran) != 0 {
		t.Fatalf("second run = %+v, %v", res, err)
	}
}

// ฐานข้อมูลเดิม (สร้างด้วย AutoMigrate ตอนเริ่มระบบแบบเก่า ไม่มี schema_migrations): baseline รันซ้ำได้แล้วบันทึกเวอร์ชัน
func TestBaselineExistingDatabase(t *testing.T) {
	db := openSchema(t, "apexis_baseline_existing")
	ctx := context.Background()
	if err := baseline(db); err != nil { // เหมือนการเริ่มระบบแบบเก่า
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO identity_users (id, email, name, password_hash, status, created_at, updated_at)
		VALUES (gen_random_uuid(), 'old@example.com', 'Old', 'x', 'active', now(), now())`).Error; err != nil {
		t.Fatal(err)
	}
	res, err := migrate.Run(ctx, db, migrations())
	if err != nil || len(res.Ran) != len(migrations()) {
		t.Fatalf("baseline on existing database = %+v, %v", res, err)
	}
	if count(t, db, `SELECT COUNT(*) FROM identity_users WHERE email = 'old@example.com'`) != 1 {
		t.Fatal("existing data must survive baseline")
	}
	applied, pending, err := migrate.Status(ctx, db, migrations())
	if err != nil || len(applied) != len(migrations()) || applied[0].Name != "baseline" || len(pending) != 0 {
		t.Fatalf("status = %v / %v / %v", applied, pending, err)
	}
}

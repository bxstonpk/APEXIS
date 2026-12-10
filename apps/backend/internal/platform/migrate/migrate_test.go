package migrate_test

// integration test: รันด้วย IDENTITY_TEST_DSN (key=value) — ใช้ schema แยกของตัวเอง ไม่ยุ่งกับตารางของ module อื่น

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"

	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/migrate"
)

func noop(*gorm.DB) error { return nil }

func TestValidate(t *testing.T) {
	cases := []struct {
		name string
		ms   []migrate.Migration
		want string
	}{
		{"short version", []migrate.Migration{{Version: "2026121000", Name: "a", Up: noop}}, "YYYYMMDDHHMMSS"},
		{"not a time", []migrate.Migration{{Version: "20261340000000", Name: "a", Up: noop}}, "not a valid time"},
		{"no name", []migrate.Migration{{Version: "20261210000000", Up: noop}}, "needs a name"},
		{"no up", []migrate.Migration{{Version: "20261210000000", Name: "a"}}, "needs a name"},
		{"duplicate", []migrate.Migration{{Version: "20261210000000", Name: "a", Up: noop}, {Version: "20261210000000", Name: "b", Up: noop}}, "duplicate version"},
	}
	for _, c := range cases {
		if _, err := migrate.Validate(c.ms); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
	sorted, err := migrate.Validate([]migrate.Migration{
		{Version: "20261211000000", Name: "b", Up: noop},
		{Version: "20261210000000", Name: "a", Up: noop},
	})
	if err != nil || sorted[0].Name != "a" || sorted[1].Name != "b" {
		t.Fatalf("sorted = %v, %v", sorted, err)
	}
}

// openSchema: connection ที่ search_path ชี้ schema ใหม่ (ลบของเดิมทิ้ง)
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
	if err := admin.Exec(`DROP SCHEMA IF EXISTS ` + schema + ` CASCADE`).Error; err != nil {
		t.Fatal(err)
	}
	if err := admin.Exec(`CREATE SCHEMA ` + schema).Error; err != nil {
		t.Fatal(err)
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

func exec(sql string) func(*gorm.DB) error {
	return func(tx *gorm.DB) error { return tx.Exec(sql).Error }
}

func tableExists(t *testing.T, db *gorm.DB, name string) bool {
	t.Helper()
	var n int64
	if err := db.Raw(`SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = ?`, name).Scan(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n == 1
}

func TestRun(t *testing.T) {
	db := openSchema(t, "migrate_test_run")
	ctx := context.Background()
	m1 := migrate.Migration{Version: "20261210000000", Name: "create a", Up: exec(`CREATE TABLE a (id int PRIMARY KEY)`)}
	m2 := migrate.Migration{Version: "20261210000100", Name: "seed a", Up: exec(`INSERT INTO a VALUES (1)`)}

	// ส่งสลับลำดับ — รันตามเวอร์ชัน
	res, err := migrate.Run(ctx, db, []migrate.Migration{m2, m1})
	if err != nil || len(res.Ran) != 2 || res.Ran[0] != m1.Version {
		t.Fatalf("first run = %+v, %v", res, err)
	}
	// รันซ้ำ = ไม่มีอะไรรัน
	if res, err := migrate.Run(ctx, db, []migrate.Migration{m1, m2}); err != nil || len(res.Ran) != 0 {
		t.Fatalf("second run = %+v, %v", res, err)
	}

	// ขั้นที่ล้ม: rollback ทั้งขั้น, ไม่บันทึกเวอร์ชัน, ขั้นถัดไปไม่รัน
	bad := migrate.Migration{Version: "20261211000000", Name: "half done", Up: func(tx *gorm.DB) error {
		if err := tx.Exec(`CREATE TABLE b (id int)`).Error; err != nil {
			return err
		}
		return errors.New("boom")
	}}
	after := migrate.Migration{Version: "20261212000000", Name: "after", Up: exec(`CREATE TABLE c (id int)`)}
	if _, err := migrate.Run(ctx, db, []migrate.Migration{m1, m2, bad, after}); err == nil || !strings.Contains(err.Error(), "20261211000000 half done: boom") {
		t.Fatalf("failing run err = %v", err)
	}
	if tableExists(t, db, "b") || tableExists(t, db, "c") {
		t.Fatal("failed migration must roll back and stop")
	}
	applied, pending, err := migrate.Status(ctx, db, []migrate.Migration{m1, m2, bad, after})
	if err != nil || len(applied) != 2 || len(pending) != 2 || pending[0].Version != bad.Version {
		t.Fatalf("status = %v / %v / %v", applied, pending, err)
	}

	// แก้ขั้นที่ล้มแล้วรันต่อ
	bad.Up = exec(`CREATE TABLE b (id int)`)
	if res, err := migrate.Run(ctx, db, []migrate.Migration{m1, m2, bad, after}); err != nil || len(res.Ran) != 2 {
		t.Fatalf("fixed run = %+v, %v", res, err)
	}

	// เวอร์ชันในฐานข้อมูลที่โค้ดไม่รู้จัก (เช่นสลับ branch) = รายงาน ไม่ล้ม
	if res, err := migrate.Run(ctx, db, []migrate.Migration{m1, m2, bad}); err != nil || len(res.Unknown) != 1 || res.Unknown[0] != after.Version {
		t.Fatalf("unknown = %+v, %v", res, err)
	}
}

// หลาย process เริ่มพร้อมกัน: แต่ละขั้นรันครั้งเดียว (advisory lock)
func TestRunConcurrent(t *testing.T) {
	db := openSchema(t, "migrate_test_concurrent")
	ctx := context.Background()
	if err := db.Exec(`CREATE TABLE hits (version text)`).Error; err != nil {
		t.Fatal(err)
	}
	var ms []migrate.Migration
	for _, v := range []string{"20261210000001", "20261210000002", "20261210000003"} {
		ms = append(ms, migrate.Migration{Version: v, Name: "hit " + v, Up: exec(`INSERT INTO hits VALUES ('` + v + `'); SELECT pg_sleep(0.05)`)})
	}
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = migrate.Run(ctx, db, ms)
		}(i)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	var n int64
	if err := db.Raw(`SELECT COUNT(*) FROM hits`).Scan(&n).Error; err != nil || n != 3 {
		t.Fatalf("hits = %d, %v", n, err)
	}
}

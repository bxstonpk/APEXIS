// Package migrate รัน schema migration แบบมีเวอร์ชัน — บันทึกเวอร์ชันที่รันแล้วในตาราง schema_migrations
//
//   - เวอร์ชัน = เวลา UTC แบบ YYYYMMDDHHMMSS (เรียงตามเวลา, ชนกันยากเมื่อหลาย branch / fork เพิ่มพร้อมกัน)
//   - รันเฉพาะเวอร์ชันที่ยังไม่มีในตาราง ตามลำดับเวอร์ชัน — migration ละหนึ่ง transaction (ล้ม = rollback ทั้ง migration และไม่บันทึกเวอร์ชัน)
//   - หลาย process เริ่มพร้อมกันได้: ถือ advisory lock ระหว่างรัน
//   - เวอร์ชันที่บันทึกไว้แต่ไม่มีในโค้ด (สลับ branch / โค้ดเก่ากว่าฐานข้อมูล) = รายงานใน Result.Unknown ไม่ล้ม
package migrate

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"time"

	"gorm.io/gorm"
)

// Migration: หนึ่งขั้นของ schema — Up รันใน transaction (tx) ของขั้นนั้น
type Migration struct {
	Version string // YYYYMMDDHHMMSS (UTC)
	Name    string
	Up      func(tx *gorm.DB) error
}

// Applied: แถวใน schema_migrations
type Applied struct {
	Version   string    `gorm:"column:version"`
	Name      string    `gorm:"column:name"`
	AppliedAt time.Time `gorm:"column:applied_at"`
}

const (
	table = "schema_migrations"
	// lockKey: advisory lock ของการ migrate (ค่าคงที่ใดก็ได้ที่ไม่ชนกับ lock อื่นของระบบ)
	lockKey int64 = 0x41504558_4d494752 // "APEXMIGR"
)

var versionRe = regexp.MustCompile(`^\d{14}$`)

// Validate: เวอร์ชันถูกรูปแบบ / เป็นเวลาจริง / ไม่ซ้ำ, มีชื่อและ Up — คืนรายการเรียงตามเวอร์ชัน
func Validate(ms []Migration) ([]Migration, error) {
	out := append([]Migration(nil), ms...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	for i, m := range out {
		if !versionRe.MatchString(m.Version) {
			return nil, fmt.Errorf("migrate: version %q of %q must be YYYYMMDDHHMMSS", m.Version, m.Name)
		}
		if _, err := time.Parse("20060102150405", m.Version); err != nil {
			return nil, fmt.Errorf("migrate: version %q of %q is not a valid time", m.Version, m.Name)
		}
		if m.Name == "" || m.Up == nil {
			return nil, fmt.Errorf("migrate: version %s needs a name and Up", m.Version)
		}
		if i > 0 && out[i-1].Version == m.Version {
			return nil, fmt.Errorf("migrate: duplicate version %s (%q, %q)", m.Version, out[i-1].Name, m.Name)
		}
	}
	return out, nil
}

// Result: เวอร์ชันที่รันในครั้งนี้ / เวอร์ชันในฐานข้อมูลที่โค้ดนี้ไม่รู้จัก
type Result struct {
	Ran     []string
	Unknown []string
}

// Run: รัน migration ที่ยังไม่ได้รันตามลำดับเวอร์ชัน
func Run(ctx context.Context, db *gorm.DB, ms []Migration) (Result, error) {
	var res Result
	sorted, err := Validate(ms)
	if err != nil {
		return res, err
	}
	// connection เดียวตลอด: advisory lock ผูกกับ session
	err = db.WithContext(ctx).Connection(func(conn *gorm.DB) error {
		if err := conn.Exec(`SELECT pg_advisory_lock(?)`, lockKey).Error; err != nil {
			return fmt.Errorf("migrate: lock: %w", err)
		}
		defer conn.Exec(`SELECT pg_advisory_unlock(?)`, lockKey)
		if err := ensureTable(conn); err != nil {
			return err
		}
		applied, err := appliedSet(conn)
		if err != nil {
			return err
		}
		known := make(map[string]bool, len(sorted))
		for _, m := range sorted {
			known[m.Version] = true
		}
		for v := range applied {
			if !known[v] {
				res.Unknown = append(res.Unknown, v)
			}
		}
		sort.Strings(res.Unknown)
		for _, m := range sorted {
			if applied[m.Version] {
				continue
			}
			if err := conn.Transaction(func(tx *gorm.DB) error {
				if err := m.Up(tx); err != nil {
					return err
				}
				return tx.Exec(`INSERT INTO `+table+` (version, name, applied_at) VALUES (?, ?, ?)`, m.Version, m.Name, time.Now().UTC()).Error
			}); err != nil {
				return fmt.Errorf("migrate: %s %s: %w", m.Version, m.Name, err)
			}
			res.Ran = append(res.Ran, m.Version)
		}
		return nil
	})
	return res, err
}

// Status: เวอร์ชันที่รันแล้ว (เรียงตามเวอร์ชัน) และที่ยังรอ
func Status(ctx context.Context, db *gorm.DB, ms []Migration) (applied []Applied, pending []Migration, err error) {
	sorted, err := Validate(ms)
	if err != nil {
		return nil, nil, err
	}
	conn := db.WithContext(ctx)
	if err := ensureTable(conn); err != nil {
		return nil, nil, err
	}
	if err := conn.Raw(`SELECT version, name, applied_at FROM ` + table + ` ORDER BY version`).Scan(&applied).Error; err != nil {
		return nil, nil, err
	}
	done := make(map[string]bool, len(applied))
	for _, a := range applied {
		done[a.Version] = true
	}
	for _, m := range sorted {
		if !done[m.Version] {
			pending = append(pending, m)
		}
	}
	return applied, pending, nil
}

func ensureTable(conn *gorm.DB) error {
	err := conn.Exec(`CREATE TABLE IF NOT EXISTS ` + table + ` (
		version    varchar(14)  PRIMARY KEY,
		name       varchar(200) NOT NULL,
		applied_at timestamptz  NOT NULL
	)`).Error
	if err != nil {
		return fmt.Errorf("migrate: create %s: %w", table, err)
	}
	return nil
}

func appliedSet(conn *gorm.DB) (map[string]bool, error) {
	var vs []string
	if err := conn.Raw(`SELECT version FROM ` + table).Scan(&vs).Error; err != nil {
		return nil, fmt.Errorf("migrate: read %s: %w", table, err)
	}
	out := make(map[string]bool, len(vs))
	for _, v := range vs {
		out[v] = true
	}
	return out, nil
}

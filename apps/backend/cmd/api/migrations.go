package main

import (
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
	"apexis/backend/internal/platform/integration"
	"apexis/backend/internal/platform/migrate"
)

// migrations: schema ทั้งระบบตามลำดับเวอร์ชัน (เวลา UTC YYYYMMDDHHMMSS) — ดู docs/06-deployment §migration
//
// กติกา:
//   - ห้ามแก้ / ลบ / เปลี่ยนเวอร์ชันของขั้นที่ merge แล้ว — เปลี่ยน schema = เพิ่มขั้นใหม่ท้ายรายการ
//   - baseline สร้างตารางจาก GORM model ปัจจุบัน (ฐานข้อมูลใหม่ได้ schema ล่าสุดทันที) — ขั้นหลัง baseline
//     จึงต้องรันซ้ำบน schema ที่มีของนั้นแล้วได้ (ADD COLUMN IF NOT EXISTS, CREATE INDEX IF NOT EXISTS, DROP ... IF EXISTS)
//   - fork / module ของบริษัท: เพิ่มขั้นของตัวเองใน forkMigrations (เวอร์ชันตามเวลาจริงที่เขียน ไม่ชนกับ core)
func migrations() []migrate.Migration {
	ms := []migrate.Migration{
		{Version: "20261210000000", Name: "baseline", Up: baseline},
		{Version: "20261211000000", Name: "opening balances (ledger / inventory / bank reconciliation)", Up: openingBalances},
	}
	return append(ms, forkMigrations()...)
}

// forkMigrations: migration ของ module / ฟังก์ชันเฉพาะบริษัท (fork) — core ไม่ใช้ เพื่อให้ merge จาก core ไม่ชนกัน
func forkMigrations() []migrate.Migration {
	return nil
}

// openingBalances: ยอดยกมา ณ วันเริ่มใช้ระบบ — งบทดลองยกมา (ledger), สินค้ายกมา (inventory),
// ยอดตั้งต้นกระทบยอดธนาคาร (finance) — AutoMigrate ของ 3 module นี้ (ทำซ้ำได้) + ตาราง audit
func openingBalances(tx *gorm.DB) error {
	for _, m := range []func(*gorm.DB) error{ledger.Migrate, inventory.Migrate, finance.Migrate} {
		if err := m(tx); err != nil {
			return err
		}
	}
	return audit.Migrate(tx, auditTables()...)
}

// baseline: schema ทั้งระบบ ณ ตอนเริ่มใช้ versioned migration (ทำซ้ำได้ — AutoMigrate + แก้ข้อมูลเดิมแบบ idempotent)
// ฐานข้อมูลเดิมที่สร้างก่อนมี schema_migrations: รัน baseline หนึ่งครั้ง (ปรับให้ตรง model ล่าสุด) แล้วบันทึกเวอร์ชัน
func baseline(tx *gorm.DB) error {
	for _, m := range []func(*gorm.DB) error{
		identity.Migrate, organization.Migrate, ledger.Migrate, inventory.Migrate, finance.Migrate,
		manufacturing.Migrate, pettycash.Migrate, hr.Migrate, assets.Migrate,
	} {
		if err := m(tx); err != nil {
			return err
		}
	}
	// ผู้ขายรหัสซ้ำ (เลขผู้เสียภาษีเดียวกัน) ถูกรวม — ใบจ่ายเงินของ finance ต้องชี้รหัสที่เก็บไว้
	supplierMerges, err := purchasing.Migrate(tx)
	if err != nil {
		return err
	}
	if err := finance.RemapParties(tx, "supplier", supplierMerges); err != nil {
		return err
	}
	// ลูกค้ารหัสซ้ำ (เลขผู้เสียภาษีเดียวกัน) ถูกรวม — ใบรับเงินของ finance ต้องชี้รหัสที่เก็บไว้
	customerMerges, err := sales.Migrate(tx)
	if err != nil {
		return err
	}
	if err := finance.RemapParties(tx, "customer", customerMerges); err != nil {
		return err
	}
	// สิทธิ์เดิมของบทบาทตามความรับผิดชอบที่ย้าย module (รับ / จ่ายเงิน -> finance)
	renames := make([]identity.PermissionRename, 0, len(finance.PermissionMigrations()))
	for _, r := range finance.PermissionMigrations() {
		renames = append(renames, identity.PermissionRename{From: r.From, To: r.To, Keep: r.Keep})
	}
	for _, r := range sales.PermissionMigrations() {
		renames = append(renames, identity.PermissionRename{From: r.From, To: r.To, Keep: r.Keep})
	}
	if err := identity.RenamePermissions(tx, renames); err != nil {
		return err
	}
	// audit log: trigger ของฐานข้อมูลบนตารางที่ทุก module ประกาศ (ต้องอยู่หลัง Migrate ของทุก module)
	return audit.Migrate(tx, auditTables()...)
}

// auditTables: ตารางที่ audit log ติด trigger — module ใหม่ต่อท้ายรายการนี้ (และเพิ่ม migration ที่เรียก audit.Migrate ซ้ำ)
func auditTables() [][]integration.AuditTable {
	return [][]integration.AuditTable{
		identity.AuditTables(), organization.AuditTables(), ledger.AuditTables(), inventory.AuditTables(),
		finance.AuditTables(), purchasing.AuditTables(), sales.AuditTables(), manufacturing.AuditTables(), pettycash.AuditTables(),
		hr.AuditTables(), assets.AuditTables(),
	}
}

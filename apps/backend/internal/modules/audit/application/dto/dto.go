// Package dto คือข้อมูลขาเข้า / ขาออกของ use case audit
package dto

import (
	"time"

	ds "apexis/backend/internal/modules/audit/domain/services"
	vo "apexis/backend/internal/modules/audit/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

type Actor struct {
	UserID    vo.UserID
	CompanyID vo.CompanyID
}

// EventFilter: เหตุการณ์ = การเปลี่ยนแปลงของรายการหนึ่งในทรานแซกชันเดียว (ล่าสุดก่อน)
type EventFilter struct {
	Module     string
	EntityType string
	EntityID   *vo.EntityID
	UserID     *vo.UserID
	Action     *vo.Action
	From, To   *time.Time
	Search     string // ป้ายของรายการ (เลขที่ / รหัส)
	Page       listing.Page
}

// EventKey คือเหตุการณ์หนึ่ง (ทรานแซกชัน + ชนิดรายการ + รายการ)
// ชนิดรายการอยู่ในคีย์ด้วย เพราะค่าตั้งต่อบริษัทหลายตารางใช้ id ของบริษัทเป็นรายการเหมือนกัน
type EventKey struct {
	TxID       int64
	EntityType string
	EntityID   vo.EntityID
}

// EventHead คือหัวของเหตุการณ์จาก repository (ก่อนรวมแถว)
type EventHead struct {
	EventKey
	At     time.Time
	UserID *vo.UserID
	Module string
	Label  string
	Action vo.Action
}

// LogRow คือแถว audit log ของเหตุการณ์ (ตามลำดับที่เกิด)
type LogRow struct {
	EventKey
	Row ds.Row
}

type UserRef struct {
	ID   string
	Name string
}

type Event struct {
	EventHead
	User    *UserRef // null = ระบบ (ไม่มีผู้ใช้ เช่น ตั้งค่าตอนเริ่มโปรแกรม)
	Changes []ds.FieldChange
	Lines   []ds.LineChange
}

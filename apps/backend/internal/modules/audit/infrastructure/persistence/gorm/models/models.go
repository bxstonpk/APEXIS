// Package models คือตาราง audit_logs — เขียนโดย trigger audit_row() ของฐานข้อมูลเท่านั้น (ดู gormpersistence.Install)
package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// LogModel: แถวที่ถูกเขียน 1 แถว = 1 แถวของ log (เหตุการณ์ = ทรานแซกชันเดียวกัน + รายการเดียวกัน)
type LogModel struct {
	ID          int64      `gorm:"primaryKey;autoIncrement"`
	CompanyID   uuid.UUID  `gorm:"type:uuid;not null;index:idx_audit_logs_company_at,priority:1;index:idx_audit_logs_entity,priority:1;index:idx_audit_logs_user,priority:1"`
	TxID        int64      `gorm:"not null"`
	At          time.Time  `gorm:"not null;index:idx_audit_logs_company_at,priority:2,sort:desc;index:idx_audit_logs_user,priority:3,sort:desc"`
	UserID      *uuid.UUID `gorm:"type:uuid;index:idx_audit_logs_user,priority:2"`
	Module      string     `gorm:"size:40;not null"`
	EntityType  string     `gorm:"size:80;not null;index:idx_audit_logs_entity,priority:2"`
	EntityID    uuid.UUID  `gorm:"type:uuid;not null;index:idx_audit_logs_entity,priority:3"`
	Label       string     `gorm:"size:200;not null;default:''"`
	Action      string     `gorm:"size:10;not null;check:chk_audit_logs_action,action IN ('create','update','status','delete')"`
	SourceTable string     `gorm:"size:80;not null"`
	RowKey      string     `gorm:"size:200;not null;default:''"`
	Changes     []byte     `gorm:"type:jsonb;not null"`
}

func (LogModel) TableName() string { return "audit_logs" }

func AutoMigrate(db *gorm.DB) error { return db.AutoMigrate(&LogModel{}) }

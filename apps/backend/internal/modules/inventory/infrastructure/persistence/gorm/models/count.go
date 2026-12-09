package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// CountModel คือใบตรวจนับ — เลขที่ออกตอนยืนยัน; ยืนยันแล้วต้องมีเลขที่ / ผู้ยืนยัน (CHECK)
type CountModel struct {
	ID           uuid.UUID       `gorm:"type:uuid;primaryKey"`
	CompanyID    uuid.UUID       `gorm:"type:uuid;not null;index:idx_inv_counts_date,priority:1;uniqueIndex:uq_inv_counts_no,priority:1,where:count_no IS NOT NULL"`
	CountNo      *string         `gorm:"size:30;uniqueIndex:uq_inv_counts_no,priority:2,where:count_no IS NOT NULL;check:chk_inv_counts_confirmed,status = 'draft' OR (count_no IS NOT NULL AND confirmed_at IS NOT NULL AND confirmed_by IS NOT NULL)"`
	CountDate    time.Time       `gorm:"type:date;not null;index:idx_inv_counts_date,priority:2"`
	WarehouseID  uuid.UUID       `gorm:"type:uuid;not null;index"`
	Warehouse    *WarehouseModel `gorm:"foreignKey:WarehouseID;constraint:OnDelete:RESTRICT"`
	Description  string          `gorm:"size:500;not null;default:''"`
	Status       string          `gorm:"size:20;not null;check:chk_inv_counts_status,status IN ('draft','confirmed','cancelled')"`
	AdjustmentID *uuid.UUID      `gorm:"type:uuid;index"`
	Adjustment   *DocumentModel  `gorm:"foreignKey:AdjustmentID;constraint:OnDelete:RESTRICT"`
	CreatedBy    uuid.UUID       `gorm:"type:uuid;not null"`
	ConfirmedBy  *uuid.UUID      `gorm:"type:uuid"`
	ConfirmedAt  *time.Time
	CancelledBy  *uuid.UUID `gorm:"type:uuid;check:chk_inv_counts_cancelled,(status = 'cancelled') = (cancelled_at IS NOT NULL AND cancelled_by IS NOT NULL)"`
	CancelledAt  *time.Time
	Lines        []CountLineModel `gorm:"foreignKey:CountID;constraint:OnDelete:CASCADE"`
	CreatedAt    time.Time        `gorm:"not null"`
	UpdatedAt    time.Time        `gorm:"not null"`
}

func (CountModel) TableName() string { return "inventory_counts" }

// CountLineModel: สินค้าหนึ่งตัวต่อบรรทัด (PK count_id + item_id กันซ้ำ)
type CountLineModel struct {
	CountID         uuid.UUID        `gorm:"type:uuid;primaryKey"`
	ItemID          uuid.UUID        `gorm:"type:uuid;primaryKey;index"`
	Item            *ItemModel       `gorm:"foreignKey:ItemID;constraint:OnDelete:RESTRICT"`
	SystemQuantity  decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	CountedQuantity *decimal.Decimal `gorm:"type:numeric(24,6);check:chk_inv_count_lines_counted,counted_quantity IS NULL OR counted_quantity >= 0"`
	UnitCost        *decimal.Decimal `gorm:"type:numeric(24,6);check:chk_inv_count_lines_cost,unit_cost IS NULL OR unit_cost >= 0"`
	Note            string           `gorm:"size:200;not null;default:''"`
}

func (CountLineModel) TableName() string { return "inventory_count_lines" }

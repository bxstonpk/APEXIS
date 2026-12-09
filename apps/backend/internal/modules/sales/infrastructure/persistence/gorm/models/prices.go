package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// PriceGroupModel คือกลุ่มราคาขาย — ลูกค้าอ้างด้วย sales_customers.price_group_id (RESTRICT)
type PriceGroupModel struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	CompanyID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:uq_sal_price_groups_code,priority:1"`
	Code      string    `gorm:"size:30;not null;uniqueIndex:uq_sal_price_groups_code,priority:2"`
	Name      string    `gorm:"size:200;not null"`
	Status    string    `gorm:"size:20;not null;check:chk_sal_price_groups_status,status IN ('active','inactive')"`
	CreatedAt time.Time `gorm:"not null"`
	UpdatedAt time.Time `gorm:"not null"`
}

func (PriceGroupModel) TableName() string { return "sales_price_groups" }

// PriceModel คือราคาขายของสินค้าสำหรับกลุ่มราคา หรือ ลูกค้า ในช่วงวันที่
//
//	ช่วงวันที่ไม่ทับกัน: use case ล็อกแถวกลุ่ม / ลูกค้า (FOR UPDATE) แล้วตรวจ — unique index uq_sal_prices_start (สินค้า, เป้าหมาย, valid_from — สร้างใน Migrate) กันวันเริ่มซ้ำ
//	index idx_sal_prices_lookup ใช้ค้นราคา ณ วันที่ของสินค้า
type PriceModel struct {
	ID               uuid.UUID        `gorm:"type:uuid;primaryKey"`
	CompanyID        uuid.UUID        `gorm:"type:uuid;not null;index:idx_sal_prices_lookup,priority:1"`
	ItemID           uuid.UUID        `gorm:"type:uuid;not null;index:idx_sal_prices_lookup,priority:2"`
	GroupID          *uuid.UUID       `gorm:"type:uuid;index"`
	Group            *PriceGroupModel `gorm:"foreignKey:GroupID;constraint:OnDelete:CASCADE"`
	CustomerID       *uuid.UUID       `gorm:"type:uuid;index;check:chk_sal_prices_target,(group_id IS NULL) <> (customer_id IS NULL)"`
	Customer         *CustomerModel   `gorm:"foreignKey:CustomerID;constraint:OnDelete:CASCADE"`
	UnitPrice        decimal.Decimal  `gorm:"type:numeric(24,6);not null;check:chk_sal_prices_price,unit_price >= 0"`
	PriceIncludesVat bool             `gorm:"not null"`
	ValidFrom        time.Time        `gorm:"type:date;not null"`
	ValidTo          *time.Time       `gorm:"type:date;check:chk_sal_prices_period,valid_to IS NULL OR valid_to >= valid_from"`
	CreatedAt        time.Time        `gorm:"not null"`
	UpdatedAt        time.Time        `gorm:"not null"`
}

func (PriceModel) TableName() string { return "sales_prices" }

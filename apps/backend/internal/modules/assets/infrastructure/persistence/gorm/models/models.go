// Package models คือ "รูปร่างตาราง" ของ assets สำหรับ gorm เท่านั้น — ไม่มี business rule
//
// ข้อตกลง:
//   - ทุกตารางมี company_id — FK เฉพาะภายใน module (หมวด / ทรัพย์สิน / รายการค่าเสื่อม); บัญชี / แผนก / รายการบัญชี ตรวจผ่าน module เจ้าของ
//   - ไม่มี soft delete (ยกเลิกด้วยสถานะ — เลขที่ไม่หาย)
//   - จำนวนเงินเป็น NUMERIC(24,6) — ทศนิยมที่ยอมรับกำหนดต่อบริษัท
package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type SettingsModel struct {
	CompanyID         uuid.UUID  `gorm:"type:uuid;primaryKey"`
	JournalID         *uuid.UUID `gorm:"type:uuid"`
	DisposalAccountID *uuid.UUID `gorm:"type:uuid"`
	UpdatedAt         time.Time  `gorm:"not null"`
}

func (SettingsModel) TableName() string { return "fixed_asset_settings" }

// CategoryModel: หมวดคิดค่าเสื่อม = มีบัญชีค่าเสื่อมสะสม / ค่าเสื่อมราคา และอายุ > 0 (CHECK)
type CategoryModel struct {
	ID               uuid.UUID  `gorm:"type:uuid;primaryKey"`
	CompanyID        uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:uq_fa_categories_code,priority:1"`
	Code             string     `gorm:"size:20;not null;uniqueIndex:uq_fa_categories_code,priority:2"`
	Name             string     `gorm:"size:200;not null"`
	CostAccountID    uuid.UUID  `gorm:"type:uuid;not null"`
	Depreciable      bool       `gorm:"not null;check:chk_fa_categories_dep,depreciable = (accum_account_id IS NOT NULL AND expense_account_id IS NOT NULL AND life_months > 0)"`
	AccumAccountID   *uuid.UUID `gorm:"type:uuid"`
	ExpenseAccountID *uuid.UUID `gorm:"type:uuid"`
	LifeMonths       int        `gorm:"not null;default:0;check:chk_fa_categories_life,life_months >= 0 AND life_months <= 1200"`
	Status           string     `gorm:"size:20;not null;check:chk_fa_categories_status,status IN ('active','inactive')"`
	CreatedAt        time.Time  `gorm:"not null"`
	UpdatedAt        time.Time  `gorm:"not null"`
}

func (CategoryModel) TableName() string { return "fixed_asset_categories" }

// AssetModel: ทรัพย์สินถาวร — accumulated = ยกมา + ค่าเสื่อมประจำเดือนที่ผ่านแล้ว (CHECK ไม่เกินฐานค่าเสื่อม)
type AssetModel struct {
	ID                   uuid.UUID       `gorm:"type:uuid;primaryKey"`
	CompanyID            uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:uq_fa_assets_no,priority:1;index:idx_fa_assets_status,priority:1;index:idx_fa_assets_category,priority:1;index:idx_fa_assets_source,priority:1"`
	AssetNo              string          `gorm:"size:30;not null;uniqueIndex:uq_fa_assets_no,priority:2"`
	Name                 string          `gorm:"size:200;not null"`
	CategoryID           uuid.UUID       `gorm:"type:uuid;not null;index:idx_fa_assets_category,priority:2"`
	Category             *CategoryModel  `gorm:"foreignKey:CategoryID;constraint:OnDelete:RESTRICT"`
	AcquiredOn           time.Time       `gorm:"type:date;not null"`
	InServiceOn          time.Time       `gorm:"type:date;not null;check:chk_fa_assets_dates,in_service_on >= acquired_on"`
	Cost                 decimal.Decimal `gorm:"type:numeric(24,6);not null;check:chk_fa_assets_cost,cost > 0"`
	Salvage              decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0;check:chk_fa_assets_salvage,salvage >= 0 AND salvage < cost"`
	LifeMonths           int             `gorm:"not null;default:0;check:chk_fa_assets_life,(depreciable AND life_months > 0 AND life_months <= 1200) OR (NOT depreciable AND life_months = 0)"`
	Depreciable          bool            `gorm:"not null"`
	CostAccountID        uuid.UUID       `gorm:"type:uuid;not null"`
	AccumAccountID       *uuid.UUID      `gorm:"type:uuid;check:chk_fa_assets_accounts,NOT depreciable OR (accum_account_id IS NOT NULL AND expense_account_id IS NOT NULL)"`
	ExpenseAccountID     *uuid.UUID      `gorm:"type:uuid"`
	DepartmentID         *uuid.UUID      `gorm:"type:uuid"`
	Location             string          `gorm:"size:200;not null;default:''"`
	Note                 string          `gorm:"size:500;not null;default:''"`
	SourceKind           string          `gorm:"size:20;not null;check:chk_fa_assets_source,(source_kind = 'ledger' AND source_entry_id IS NOT NULL AND source_line_no > 0) OR (source_kind = 'opening' AND opening_as_of IS NOT NULL)"`
	SourceEntryID        *uuid.UUID      `gorm:"type:uuid;index:idx_fa_assets_source,priority:2"`
	SourceLineNo         int             `gorm:"not null;default:0;index:idx_fa_assets_source,priority:3"`
	SourceEntryNo        string          `gorm:"size:30;not null;default:''"`
	OpeningAsOf          *time.Time      `gorm:"type:date"`
	OpeningAccumulated   decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0;check:chk_fa_assets_opening,opening_accumulated >= 0 AND opening_accumulated <= accumulated"`
	Accumulated          decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0;check:chk_fa_assets_accumulated,accumulated >= 0 AND accumulated <= cost - salvage"`
	Status               string          `gorm:"size:20;not null;index:idx_fa_assets_status,priority:2;check:chk_fa_assets_status,status IN ('active','disposed','cancelled')"`
	DisposalKind         string          `gorm:"size:20;not null;default:'';check:chk_fa_assets_disposal,(status = 'disposed') = (disposal_kind IN ('sale','write_off') AND disposal_date IS NOT NULL AND disposal_entry_id IS NOT NULL)"`
	DisposalDate         *time.Time      `gorm:"type:date"`
	DisposalReference    string          `gorm:"size:100;not null;default:''"`
	DisposalNote         string          `gorm:"size:500;not null;default:''"`
	DisposalDepreciation decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	DisposalBookValue    decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	DisposalEntryID      *uuid.UUID      `gorm:"type:uuid"`
	DisposalEntryNo      string          `gorm:"size:30;not null;default:''"`
	CreatedBy            uuid.UUID       `gorm:"type:uuid;not null"`
	CreatedAt            time.Time       `gorm:"not null"`
	UpdatedAt            time.Time       `gorm:"not null"`
}

func (AssetModel) TableName() string { return "fixed_assets" }

type TransferModel struct {
	ID               uuid.UUID   `gorm:"type:uuid;primaryKey"`
	CompanyID        uuid.UUID   `gorm:"type:uuid;not null"`
	AssetID          uuid.UUID   `gorm:"type:uuid;not null;index"`
	Asset            *AssetModel `gorm:"foreignKey:AssetID;constraint:OnDelete:RESTRICT"`
	TransferDate     time.Time   `gorm:"type:date;not null"`
	FromDepartmentID *uuid.UUID  `gorm:"type:uuid"`
	ToDepartmentID   *uuid.UUID  `gorm:"type:uuid"`
	FromLocation     string      `gorm:"size:200;not null;default:''"`
	ToLocation       string      `gorm:"size:200;not null;default:''"`
	Note             string      `gorm:"size:500;not null;default:''"`
	CreatedBy        uuid.UUID   `gorm:"type:uuid;not null"`
	CreatedAt        time.Time   `gorm:"not null"`
}

func (TransferModel) TableName() string { return "fixed_asset_transfers" }

// RunModel: รายการค่าเสื่อมประจำเดือน — เดือนละ 1 รายการที่ผ่านแล้ว (unique partial index)
type RunModel struct {
	ID          uuid.UUID       `gorm:"type:uuid;primaryKey"`
	CompanyID   uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:uq_fa_runs_no,priority:1;uniqueIndex:uq_fa_runs_period,priority:1,where:status = 'posted'"`
	DocumentNo  string          `gorm:"size:30;not null;uniqueIndex:uq_fa_runs_no,priority:2"`
	Year        int             `gorm:"not null;uniqueIndex:uq_fa_runs_period,priority:2,where:status = 'posted';check:chk_fa_runs_year,year BETWEEN 1900 AND 9999"`
	Month       int             `gorm:"not null;uniqueIndex:uq_fa_runs_period,priority:3,where:status = 'posted';check:chk_fa_runs_month,month BETWEEN 1 AND 12"`
	RunDate     time.Time       `gorm:"type:date;not null"`
	Total       decimal.Decimal `gorm:"type:numeric(24,6);not null;check:chk_fa_runs_total,total > 0"`
	Status      string          `gorm:"size:20;not null;check:chk_fa_runs_status,status IN ('posted','cancelled')"`
	EntryID     uuid.UUID       `gorm:"type:uuid;not null"`
	EntryNo     string          `gorm:"size:30;not null"`
	CreatedBy   uuid.UUID       `gorm:"type:uuid;not null"`
	CreatedAt   time.Time       `gorm:"not null"`
	CancelledAt *time.Time
	Lines       []RunLineModel `gorm:"foreignKey:RunID;constraint:OnDelete:CASCADE"`
}

func (RunModel) TableName() string { return "fixed_asset_depreciation_runs" }

type RunLineModel struct {
	RunID            uuid.UUID       `gorm:"type:uuid;primaryKey"`
	AssetID          uuid.UUID       `gorm:"type:uuid;primaryKey;index"`
	Asset            *AssetModel     `gorm:"foreignKey:AssetID;constraint:OnDelete:RESTRICT"`
	Amount           decimal.Decimal `gorm:"type:numeric(24,6);not null;check:chk_fa_run_lines_amount,amount > 0"`
	ExpenseAccountID uuid.UUID       `gorm:"type:uuid;not null"`
	AccumAccountID   uuid.UUID       `gorm:"type:uuid;not null"`
	DepartmentID     *uuid.UUID      `gorm:"type:uuid"`
}

func (RunLineModel) TableName() string { return "fixed_asset_depreciation_lines" }

type SequenceModel struct {
	CompanyID uuid.UUID `gorm:"type:uuid;primaryKey"`
	DocType   string    `gorm:"size:50;primaryKey"`
	PeriodKey string    `gorm:"size:20;primaryKey"`
	LastNo    int64     `gorm:"not null"`
}

func (SequenceModel) TableName() string { return "fixed_asset_number_sequences" }

// AutoMigrate สร้าง / อัปเดตตารางของ assets (เรียงตาม FK)
func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(&SettingsModel{}, &CategoryModel{}, &AssetModel{}, &TransferModel{}, &RunModel{}, &RunLineModel{}, &SequenceModel{})
}

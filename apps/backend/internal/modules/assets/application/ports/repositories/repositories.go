// Package repositories คือ interface ของ persistence ที่ use case ของ assets ต้องการ
// implementation อยู่ใน infrastructure/persistence/gorm/repositories — use case ไม่รู้จัก gorm
package repositories

import (
	"context"

	"apexis/backend/internal/modules/assets/application/dto"
	"apexis/backend/internal/modules/assets/domain/entities"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

type SettingsRepository interface {
	Get(ctx context.Context, companyID vo.CompanyID) (entities.Settings, error)
	Save(ctx context.Context, companyID vo.CompanyID, s entities.Settings) error
	// Lock lock แถวค่าตั้งของบริษัทจน commit — ลงค่าเสื่อม / จำหน่าย / ยกเลิก เรียงคิวต่อบริษัท
	Lock(ctx context.Context, companyID vo.CompanyID) (entities.Settings, error)
	// Unprovisioned: บริษัทที่ยังไม่มีค่าตั้งทรัพย์สิน (สร้างก่อนมี module นี้)
	Unprovisioned(ctx context.Context) ([]vo.CompanyID, error)
}

// CategoryRepository: Create / Update คืน domain.ErrCodeExists เมื่อรหัสซ้ำ
type CategoryRepository interface {
	Create(ctx context.Context, c *entities.Category) error
	Update(ctx context.Context, c *entities.Category) error
	Find(ctx context.Context, companyID vo.CompanyID, id vo.CategoryID) (*entities.Category, error)
	// Active: หมวดที่ใช้งานอยู่ทั้งหมด (เรียงตามรหัส)
	Active(ctx context.Context, companyID vo.CompanyID) ([]*entities.Category, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.CategoryID) (dto.Category, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.CategoryFilter) (listing.Result[dto.Category], error)
}

type AssetRepository interface {
	Create(ctx context.Context, a *entities.Asset) error
	Update(ctx context.Context, a *entities.Asset) error
	// UpdateAccumulated บันทึกค่าเสื่อมสะสมของหลายรายการ (statement เดียว)
	UpdateAccumulated(ctx context.Context, assets []*entities.Asset) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.AssetID) (*entities.Asset, error)
	FindManyForUpdate(ctx context.Context, companyID vo.CompanyID, ids []vo.AssetID) ([]*entities.Asset, error)
	// Depreciable: ทรัพย์สิน active ที่คิดค่าเสื่อม (forUpdate = lock จน commit)
	Depreciable(ctx context.Context, companyID vo.CompanyID, forUpdate bool) ([]*entities.Asset, error)
	// LockSource lock บรรทัดที่มา (advisory lock) จน commit — ขึ้นทะเบียนจากบรรทัดเดียวกันพร้อมกันไม่เกินยอด
	LockSource(ctx context.Context, companyID vo.CompanyID, key dto.SourceKey) error
	// SourceUsage: ราคาทุนรวมของทรัพย์สินที่ไม่ถูกยกเลิกต่อบรรทัดที่มา — query เดียว
	SourceUsage(ctx context.Context, companyID vo.CompanyID, keys []dto.SourceKey) (map[dto.SourceKey]vo.Money, error)
	AddTransfer(ctx context.Context, companyID vo.CompanyID, t entities.Transfer) error
	// Get: ทรัพย์สิน + หมวด (JOIN) 1 query, ประวัติค่าเสื่อม 1 query, ประวัติโอนย้าย 1 query (one-to-many แยก query)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.AssetID) (dto.Asset, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.AssetFilter) (listing.Result[dto.AssetSummary], error)
	// Refs: เลขที่ / ชื่อ / หมวดของทรัพย์สิน (แสดงบรรทัดค่าเสื่อม) — query เดียว
	Refs(ctx context.Context, companyID vo.CompanyID, ids []vo.AssetID) (map[vo.AssetID]dto.RunLine, error)
}

type RunRepository interface {
	// Create คืน domain.ErrRunExists เมื่อเดือนนั้นมีรายการที่ผ่านแล้ว (unique index)
	Create(ctx context.Context, r *entities.Run) error
	Cancel(ctx context.Context, r *entities.Run) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.RunID) (*entities.Run, error)
	// Latest: รายการที่ผ่านแล้วของเดือนล่าสุด (nil = ยังไม่เคยลง)
	Latest(ctx context.Context, companyID vo.CompanyID) (*entities.Run, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.RunID) (dto.Run, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.RunFilter) (listing.Result[dto.RunSummary], error)
}

type Sequence interface {
	NextNumber(ctx context.Context, companyID vo.CompanyID, docType vo.DocType, periodKey string) (int64, error)
}

type ReportRepository interface {
	Register(ctx context.Context, companyID vo.CompanyID, f dto.RegisterFilter) (dto.RegisterReport, error)
}

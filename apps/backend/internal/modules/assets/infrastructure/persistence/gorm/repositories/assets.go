package repositories

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"apexis/backend/internal/modules/assets/application/dto"
	"apexis/backend/internal/modules/assets/domain/entities"
	domain "apexis/backend/internal/modules/assets/domain/errors"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
	gp "apexis/backend/internal/modules/assets/infrastructure/persistence/gorm"
	"apexis/backend/internal/modules/assets/infrastructure/persistence/gorm/models"
	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/listing"
)

type AssetRepository struct{ db *gorm.DB }

func NewAssetRepository(db *gorm.DB) *AssetRepository { return &AssetRepository{db: db} }

func (r *AssetRepository) Create(ctx context.Context, a *entities.Asset) error {
	m := gp.AssetToModel(a)
	now := time.Now().UTC()
	m.CreatedAt, m.UpdatedAt = now, now
	return database.Conn(ctx, r.db).Omit("Category").Create(&m).Error
}

// Update — บันทึกทุก column ที่แก้ได้ (statement เดียว)
func (r *AssetRepository) Update(ctx context.Context, a *entities.Asset) error {
	m := gp.AssetToModel(a)
	return database.Conn(ctx, r.db).Model(&models.AssetModel{}).Where("company_id = ? AND id = ?", m.CompanyID, m.ID).
		Updates(map[string]any{"name": m.Name, "category_id": m.CategoryID, "acquired_on": m.AcquiredOn, "in_service_on": m.InServiceOn,
			"cost": m.Cost, "salvage": m.Salvage, "life_months": m.LifeMonths, "depreciable": m.Depreciable, "cost_account_id": m.CostAccountID,
			"accum_account_id": m.AccumAccountID, "expense_account_id": m.ExpenseAccountID, "department_id": m.DepartmentID,
			"location": m.Location, "note": m.Note, "accumulated": m.Accumulated, "status": m.Status, "disposal_kind": m.DisposalKind,
			"disposal_date": m.DisposalDate, "disposal_reference": m.DisposalReference, "disposal_note": m.DisposalNote,
			"disposal_depreciation": m.DisposalDepreciation, "disposal_book_value": m.DisposalBookValue,
			"disposal_entry_id": m.DisposalEntryID, "disposal_entry_no": m.DisposalEntryNo, "updated_at": time.Now().UTC()}).Error
}

// UpdateAccumulated — UPDATE ... FROM (VALUES ...) statement เดียว
func (r *AssetRepository) UpdateAccumulated(ctx context.Context, assets []*entities.Asset) error {
	if len(assets) == 0 {
		return nil
	}
	values := make([]string, len(assets))
	args := []any{time.Now().UTC()}
	for i, a := range assets {
		values[i] = "(?::uuid, ?::numeric)"
		args = append(args, uuidOf(a.ID), a.Accumulated)
	}
	args = append(args, uuidOf(assets[0].CompanyID))
	return database.Conn(ctx, r.db).Exec(`
		UPDATE fixed_assets AS a SET accumulated = v.accumulated, updated_at = ?
		FROM (VALUES `+strings.Join(values, ", ")+`) AS v(id, accumulated)
		WHERE a.id = v.id AND a.company_id = ?`, args...).Error
}

func (r *AssetRepository) FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.AssetID) (*entities.Asset, error) {
	var m models.AssetModel
	err := database.Conn(ctx, r.db).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("company_id = ? AND id = ?", uuidOf(companyID), uuidOf(id)).Take(&m).Error
	if database.IsNotFound(err) {
		return nil, domain.ErrAssetNotFound
	}
	if err != nil {
		return nil, err
	}
	return gp.AssetToEntity(m), nil
}

func (r *AssetRepository) FindManyForUpdate(ctx context.Context, companyID vo.CompanyID, ids []vo.AssetID) ([]*entities.Asset, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []models.AssetModel
	err := database.Conn(ctx, r.db).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("company_id = ? AND id IN ?", uuidOf(companyID), uuids(ids)).Order("id").Find(&rows).Error
	out := make([]*entities.Asset, len(rows))
	for i, m := range rows {
		out[i] = gp.AssetToEntity(m)
	}
	return out, err
}

// Depreciable — ใช้ idx_fa_assets_status
func (r *AssetRepository) Depreciable(ctx context.Context, companyID vo.CompanyID, forUpdate bool) ([]*entities.Asset, error) {
	q := database.Conn(ctx, r.db).Where("company_id = ? AND status = ? AND depreciable", uuidOf(companyID), vo.AssetActive)
	if forUpdate {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var rows []models.AssetModel
	err := q.Order("id").Find(&rows).Error
	out := make([]*entities.Asset, len(rows))
	for i, m := range rows {
		out[i] = gp.AssetToEntity(m)
	}
	return out, err
}

// LockSource — pg_advisory_xact_lock ของคีย์ (บริษัท, รายการ, บรรทัด) — ปล่อยเมื่อ commit / rollback
func (r *AssetRepository) LockSource(ctx context.Context, companyID vo.CompanyID, key dto.SourceKey) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	k := fmt.Sprintf("fixed_asset_source:%s:%s:%d", uuidOf(companyID), uuidOf(key.EntryID), key.LineNo)
	return tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", k).Error
}

// SourceUsage — 1 query (GROUP BY) ใช้ idx_fa_assets_source
func (r *AssetRepository) SourceUsage(ctx context.Context, companyID vo.CompanyID, keys []dto.SourceKey) (map[dto.SourceKey]vo.Money, error) {
	out := make(map[dto.SourceKey]vo.Money, len(keys))
	if len(keys) == 0 {
		return out, nil
	}
	entries := make([]uuid.UUID, 0, len(keys))
	seen := map[uuid.UUID]bool{}
	for _, k := range keys {
		if id := uuidOf(k.EntryID); !seen[id] {
			seen[id] = true
			entries = append(entries, id)
		}
	}
	var rows []struct {
		SourceEntryID uuid.UUID
		SourceLineNo  int
		Used          decimal.Decimal
	}
	err := database.Conn(ctx, r.db).Model(&models.AssetModel{}).Select("source_entry_id, source_line_no, SUM(cost) AS used").
		Where("company_id = ? AND source_entry_id IN ? AND status <> ?", uuidOf(companyID), entries, vo.AssetCancelled).
		Group("source_entry_id, source_line_no").Scan(&rows).Error
	for _, x := range rows {
		out[dto.SourceKey{EntryID: vo.EntryID(x.SourceEntryID), LineNo: x.SourceLineNo}] = x.Used
	}
	return out, err
}

func (r *AssetRepository) AddTransfer(ctx context.Context, companyID vo.CompanyID, t entities.Transfer) error {
	m := gp.TransferToModel(companyID, t)
	m.CreatedAt = time.Now().UTC()
	return database.Conn(ctx, r.db).Omit("Asset").Create(&m).Error
}

// Get — 3 query: ทรัพย์สิน + หมวด (JOIN), ค่าเสื่อมต่อรายการประจำเดือนที่ผ่านแล้ว (JOIN รายการ), ประวัติโอนย้าย
// แยก query เพราะเป็น one-to-many สองชุดที่อิสระกัน (JOIN รวมจะคูณแถว)
func (r *AssetRepository) Get(ctx context.Context, companyID vo.CompanyID, id vo.AssetID) (dto.Asset, error) {
	var row struct {
		models.AssetModel
		CategoryCode string
		CategoryName string
	}
	db := database.Conn(ctx, r.db)
	err := db.Table("fixed_assets AS a").Select("a.*, c.code AS category_code, c.name AS category_name").
		Joins("JOIN fixed_asset_categories c ON c.id = a.category_id").
		Where("a.company_id = ? AND a.id = ?", uuidOf(companyID), uuidOf(id)).Take(&row).Error
	if database.IsNotFound(err) {
		return dto.Asset{}, domain.ErrAssetNotFound
	}
	if err != nil {
		return dto.Asset{}, err
	}
	out := dto.Asset{Asset: gp.AssetToEntity(row.AssetModel), CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		Category: dto.Ref{ID: row.CategoryID.String(), Code: row.CategoryCode, Name: row.CategoryName}}
	var hist []struct {
		RunID      uuid.UUID
		DocumentNo string
		RunDate    time.Time
		Amount     decimal.Decimal
		EntryID    uuid.UUID
		EntryNo    string
	}
	if err := db.Table("fixed_asset_depreciation_lines AS l").
		Select("r.id AS run_id, r.document_no, r.run_date, l.amount, r.entry_id, r.entry_no").
		Joins("JOIN fixed_asset_depreciation_runs r ON r.id = l.run_id").
		Where("l.asset_id = ? AND r.company_id = ? AND r.status = ?", uuidOf(id), uuidOf(companyID), vo.RunPosted).
		Order("r.run_date DESC").Scan(&hist).Error; err != nil {
		return out, err
	}
	out.History = make([]dto.DepreciationRow, len(hist))
	for i, x := range hist {
		out.History[i] = dto.DepreciationRow{RunID: x.RunID.String(), DocumentNo: x.DocumentNo, Date: gp.DateUTC(x.RunDate), Amount: x.Amount,
			EntryID: x.EntryID.String(), EntryNo: x.EntryNo}
	}
	var transfers []models.TransferModel
	if err := db.Where("company_id = ? AND asset_id = ?", uuidOf(companyID), uuidOf(id)).Order("transfer_date DESC, created_at DESC").
		Find(&transfers).Error; err != nil {
		return out, err
	}
	out.Transfers = make([]dto.TransferRow, len(transfers))
	for i, t := range transfers {
		out.Transfers[i] = dto.TransferRow{Date: gp.DateUTC(t.TransferDate), FromDepartment: ref(t.FromDepartmentID), ToDepartment: ref(t.ToDepartmentID),
			FromLocation: t.FromLocation, ToLocation: t.ToLocation, Note: t.Note, CreatedAt: t.CreatedAt}
	}
	return out, nil
}

type assetRow struct {
	ID           uuid.UUID
	AssetNo      string
	Name         string
	CategoryID   uuid.UUID
	CategoryCode string
	CategoryName string
	AcquiredOn   time.Time
	Cost         decimal.Decimal
	Accumulated  decimal.Decimal
	DepartmentID *uuid.UUID
	Location     string
	Status       string
	Total        int64
}

func (x assetRow) dto() dto.AssetSummary {
	return dto.AssetSummary{ID: x.ID.String(), AssetNo: x.AssetNo, Name: x.Name,
		Category: dto.Ref{ID: x.CategoryID.String(), Code: x.CategoryCode, Name: x.CategoryName}, AcquiredOn: gp.DateUTC(x.AcquiredOn),
		Cost: x.Cost, Accumulated: x.Accumulated, Department: ref(x.DepartmentID), Location: x.Location, Status: vo.AssetStatus(x.Status)}
}

const assetColumns = `a.id, a.asset_no, a.name, a.category_id, c.code AS category_code, c.name AS category_name, a.acquired_on, a.cost,
	a.accumulated, a.department_id, a.location, a.status`

var assetSortColumns = map[string]string{"asset_no": "a.asset_no", "name": "a.name", "acquired_on": "a.acquired_on", "cost": "a.cost"}

// List — 1 query (JOIN หมวด, COUNT OVER, LIMIT / OFFSET)
func (r *AssetRepository) List(ctx context.Context, companyID vo.CompanyID, f dto.AssetFilter) (listing.Result[dto.AssetSummary], error) {
	order, err := database.OrderBy(f.Sort, assetSortColumns, "a.id")
	if err != nil {
		return listing.Result[dto.AssetSummary]{}, err
	}
	base := func() *gorm.DB {
		q := database.Conn(ctx, r.db).Table("fixed_assets AS a").Joins("JOIN fixed_asset_categories c ON c.id = a.category_id").
			Where("a.company_id = ?", uuidOf(companyID))
		q = search(q, f.Search, "a.asset_no", "a.name", "a.location", "a.source_entry_no")
		if f.CategoryID != nil {
			q = q.Where("a.category_id = ?", uuidOf(*f.CategoryID))
		}
		if f.DepartmentID != nil {
			q = q.Where("a.department_id = ?", uuidOf(*f.DepartmentID))
		}
		if len(f.Status) > 0 {
			q = q.Where("a.status IN ?", strs(f.Status))
		}
		return q
	}
	rows, total, err := database.FetchPage(base, assetColumns, order, f.Page, func(x assetRow) int64 { return x.Total })
	if err != nil {
		return listing.Result[dto.AssetSummary]{}, err
	}
	return toResult(rows, total, f.Page, assetRow.dto), nil
}

// Refs — 1 query (JOIN หมวด)
func (r *AssetRepository) Refs(ctx context.Context, companyID vo.CompanyID, ids []vo.AssetID) (map[vo.AssetID]dto.RunLine, error) {
	out := make(map[vo.AssetID]dto.RunLine, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID           uuid.UUID
		AssetNo      string
		Name         string
		CategoryID   uuid.UUID
		CategoryCode string
		CategoryName string
	}
	err := database.Conn(ctx, r.db).Table("fixed_assets AS a").
		Select("a.id, a.asset_no, a.name, a.category_id, c.code AS category_code, c.name AS category_name").
		Joins("JOIN fixed_asset_categories c ON c.id = a.category_id").
		Where("a.company_id = ? AND a.id IN ?", uuidOf(companyID), uuids(ids)).Scan(&rows).Error
	for _, x := range rows {
		out[vo.AssetID(x.ID)] = dto.RunLine{Asset: dto.Ref{ID: x.ID.String(), Code: x.AssetNo, Name: x.Name},
			Category: dto.Ref{ID: x.CategoryID.String(), Code: x.CategoryCode, Name: x.CategoryName}}
	}
	return out, err
}

package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"apexis/backend/internal/modules/assets/application/dto"
	"apexis/backend/internal/modules/assets/domain/entities"
	domain "apexis/backend/internal/modules/assets/domain/errors"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
	gp "apexis/backend/internal/modules/assets/infrastructure/persistence/gorm"
	"apexis/backend/internal/modules/assets/infrastructure/persistence/gorm/models"
	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/listing"
)

type CategoryRepository struct{ db *gorm.DB }

func NewCategoryRepository(db *gorm.DB) *CategoryRepository { return &CategoryRepository{db: db} }

func categoryErr(err error) error {
	if database.IsUniqueViolation(err) {
		return domain.ErrCodeExists
	}
	return err
}

func (r *CategoryRepository) Create(ctx context.Context, c *entities.Category) error {
	m := gp.CategoryToModel(c)
	now := time.Now().UTC()
	m.CreatedAt, m.UpdatedAt = now, now
	return categoryErr(database.Conn(ctx, r.db).Create(&m).Error)
}

func (r *CategoryRepository) Update(ctx context.Context, c *entities.Category) error {
	m := gp.CategoryToModel(c)
	return categoryErr(database.Conn(ctx, r.db).Model(&models.CategoryModel{}).Where("company_id = ? AND id = ?", m.CompanyID, m.ID).
		Updates(map[string]any{"name": m.Name, "cost_account_id": m.CostAccountID, "depreciable": m.Depreciable,
			"accum_account_id": m.AccumAccountID, "expense_account_id": m.ExpenseAccountID, "life_months": m.LifeMonths,
			"status": m.Status, "updated_at": time.Now().UTC()}).Error)
}

func (r *CategoryRepository) Find(ctx context.Context, companyID vo.CompanyID, id vo.CategoryID) (*entities.Category, error) {
	var m models.CategoryModel
	err := database.Conn(ctx, r.db).Where("company_id = ? AND id = ?", uuidOf(companyID), uuidOf(id)).Take(&m).Error
	if database.IsNotFound(err) {
		return nil, domain.ErrCategoryNotFound
	}
	if err != nil {
		return nil, err
	}
	return gp.CategoryToEntity(m), nil
}

func (r *CategoryRepository) Active(ctx context.Context, companyID vo.CompanyID) ([]*entities.Category, error) {
	var rows []models.CategoryModel
	err := database.Conn(ctx, r.db).Where("company_id = ? AND status = ?", uuidOf(companyID), vo.StatusActive).Order("code").Find(&rows).Error
	out := make([]*entities.Category, len(rows))
	for i, m := range rows {
		out[i] = gp.CategoryToEntity(m)
	}
	return out, err
}

type categoryRow struct {
	ID               uuid.UUID
	Code             string
	Name             string
	CostAccountID    uuid.UUID
	Depreciable      bool
	AccumAccountID   *uuid.UUID
	ExpenseAccountID *uuid.UUID
	LifeMonths       int
	Status           string
	AssetCount       int64
	UpdatedAt        time.Time
	Total            int64
}

func (x categoryRow) dto() dto.Category {
	return dto.Category{ID: x.ID.String(), Code: x.Code, Name: x.Name, CostAccount: dto.Ref{ID: x.CostAccountID.String()},
		Depreciable: x.Depreciable, AccumAccount: ref(x.AccumAccountID), ExpenseAccount: ref(x.ExpenseAccountID), LifeMonths: x.LifeMonths,
		Status: vo.Status(x.Status), AssetCount: x.AssetCount, UpdatedAt: x.UpdatedAt}
}

// asset_count: ทรัพย์สินที่ไม่ถูกยกเลิก (sub-query ใช้ idx_fa_assets_category)
const categoryColumns = `c.id, c.code, c.name, c.cost_account_id, c.depreciable, c.accum_account_id, c.expense_account_id, c.life_months,
	c.status, c.updated_at,
	(SELECT COUNT(*) FROM fixed_assets a WHERE a.company_id = c.company_id AND a.category_id = c.id AND a.status <> 'cancelled') AS asset_count`

var categorySortColumns = map[string]string{"code": "c.code", "name": "c.name", "updated_at": "c.updated_at"}

func (r *CategoryRepository) Get(ctx context.Context, companyID vo.CompanyID, id vo.CategoryID) (dto.Category, error) {
	var rows []categoryRow
	err := database.Conn(ctx, r.db).Table("fixed_asset_categories AS c").Select(categoryColumns).
		Where("c.company_id = ? AND c.id = ?", uuidOf(companyID), uuidOf(id)).Limit(1).Scan(&rows).Error
	if err != nil {
		return dto.Category{}, err
	}
	if len(rows) == 0 {
		return dto.Category{}, domain.ErrCategoryNotFound
	}
	return rows[0].dto(), nil
}

func (r *CategoryRepository) List(ctx context.Context, companyID vo.CompanyID, f dto.CategoryFilter) (listing.Result[dto.Category], error) {
	order, err := database.OrderBy(f.Sort, categorySortColumns, "c.id")
	if err != nil {
		return listing.Result[dto.Category]{}, err
	}
	base := func() *gorm.DB {
		q := database.Conn(ctx, r.db).Table("fixed_asset_categories AS c").Where("c.company_id = ?", uuidOf(companyID))
		q = search(q, f.Search, "c.code", "c.name")
		if len(f.Status) > 0 {
			q = q.Where("c.status IN ?", strs(f.Status))
		}
		return q
	}
	rows, total, err := database.FetchPage(base, categoryColumns, order, f.Page, func(x categoryRow) int64 { return x.Total })
	if err != nil {
		return listing.Result[dto.Category]{}, err
	}
	return toResult(rows, total, f.Page, categoryRow.dto), nil
}

package repositories

import (
	"context"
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

type RunRepository struct{ db *gorm.DB }

func NewRunRepository(db *gorm.DB) *RunRepository { return &RunRepository{db: db} }

// Create — หัว + บรรทัด (gorm สร้างบรรทัดเป็น batch insert) ใน transaction ของ use case
func (r *RunRepository) Create(ctx context.Context, run *entities.Run) error {
	m := gp.RunToModel(run)
	m.CreatedAt = time.Now().UTC()
	err := database.Conn(ctx, r.db).Omit("Lines.Asset").Create(&m).Error
	if database.IsUniqueViolation(err) && database.UniqueConstraint(err) == "uq_fa_runs_period" {
		return domain.ErrRunExists
	}
	return err
}

func (r *RunRepository) Cancel(ctx context.Context, run *entities.Run) error {
	return database.Conn(ctx, r.db).Model(&models.RunModel{}).Where("company_id = ? AND id = ?", uuidOf(run.CompanyID), uuidOf(run.ID)).
		Updates(map[string]any{"status": string(run.Status), "cancelled_at": run.CancelledAt}).Error
}

func (r *RunRepository) FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.RunID) (*entities.Run, error) {
	var m models.RunModel
	err := database.Conn(ctx, r.db).Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Lines").
		Where("company_id = ? AND id = ?", uuidOf(companyID), uuidOf(id)).Take(&m).Error
	if database.IsNotFound(err) {
		return nil, domain.ErrRunNotFound
	}
	if err != nil {
		return nil, err
	}
	return gp.RunToEntity(m), nil
}

// Latest — 1 query (unique index uq_fa_runs_period)
func (r *RunRepository) Latest(ctx context.Context, companyID vo.CompanyID) (*entities.Run, error) {
	var rows []models.RunModel
	err := database.Conn(ctx, r.db).Where("company_id = ? AND status = ?", uuidOf(companyID), vo.RunPosted).
		Order("year DESC, month DESC").Limit(1).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return gp.RunToEntity(rows[0]), nil
}

type runRow struct {
	ID         uuid.UUID
	DocumentNo string
	Year       int
	Month      int
	RunDate    time.Time
	Total      decimal.Decimal
	Status     string
	EntryID    uuid.UUID
	EntryNo    string
	AssetCount int64
	CreatedAt  time.Time
	Total_     int64 `gorm:"column:total_rows"`
}

func (x runRow) dto() dto.RunSummary {
	return dto.RunSummary{ID: x.ID.String(), DocumentNo: x.DocumentNo, Year: x.Year, Month: x.Month, Date: gp.DateUTC(x.RunDate), Total: x.Total,
		Status: vo.RunStatus(x.Status), EntryID: x.EntryID.String(), EntryNo: x.EntryNo, AssetCount: x.AssetCount, CreatedAt: x.CreatedAt}
}

const runColumns = `r.id, r.document_no, r.year, r.month, r.run_date, r.total, r.status, r.entry_id, r.entry_no, r.created_at,
	(SELECT COUNT(*) FROM fixed_asset_depreciation_lines l WHERE l.run_id = r.id) AS asset_count`

var runSortColumns = map[string]string{"period": "r.run_date", "created_at": "r.created_at"}

// Get — หัว 1 query + บรรทัด 1 query
func (r *RunRepository) Get(ctx context.Context, companyID vo.CompanyID, id vo.RunID) (dto.Run, error) {
	db := database.Conn(ctx, r.db)
	var rows []runRow
	if err := db.Table("fixed_asset_depreciation_runs AS r").Select(runColumns).
		Where("r.company_id = ? AND r.id = ?", uuidOf(companyID), uuidOf(id)).Limit(1).Scan(&rows).Error; err != nil {
		return dto.Run{}, err
	}
	if len(rows) == 0 {
		return dto.Run{}, domain.ErrRunNotFound
	}
	var lines []models.RunLineModel
	if err := db.Where("run_id = ?", uuidOf(id)).Find(&lines).Error; err != nil {
		return dto.Run{}, err
	}
	out := dto.Run{RunSummary: rows[0].dto(), Lines: make([]dto.RunLine, len(lines))}
	for i, l := range lines {
		out.Lines[i] = dto.RunLine{Asset: dto.Ref{ID: l.AssetID.String()}, Amount: l.Amount, Department: ref(l.DepartmentID)}
	}
	return out, nil
}

// List — 1 query (COUNT OVER, LIMIT / OFFSET)
func (r *RunRepository) List(ctx context.Context, companyID vo.CompanyID, f dto.RunFilter) (listing.Result[dto.RunSummary], error) {
	order, err := database.OrderBy(f.Sort, runSortColumns, "r.id")
	if err != nil {
		return listing.Result[dto.RunSummary]{}, err
	}
	base := func() *gorm.DB {
		q := database.Conn(ctx, r.db).Table("fixed_asset_depreciation_runs AS r").Where("r.company_id = ?", uuidOf(companyID))
		if f.Year != nil {
			q = q.Where("r.year = ?", *f.Year)
		}
		if len(f.Status) > 0 {
			q = q.Where("r.status IN ?", strs(f.Status))
		}
		return q
	}
	var rows []runRow
	err = base().Select(runColumns + ", COUNT(*) OVER() AS total_rows").Order(order).Limit(f.Page.Limit()).Offset(f.Page.Offset()).Scan(&rows).Error
	if err != nil {
		return listing.Result[dto.RunSummary]{}, err
	}
	var total int64
	if len(rows) > 0 {
		total = rows[0].Total_
	}
	return toResult(rows, total, f.Page, runRow.dto), nil
}

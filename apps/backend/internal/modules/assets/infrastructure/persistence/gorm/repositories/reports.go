package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"apexis/backend/internal/modules/assets/application/dto"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
	gp "apexis/backend/internal/modules/assets/infrastructure/persistence/gorm"
	"apexis/backend/internal/platform/database"
)

type ReportRepository struct{ db *gorm.DB }

func NewReportRepository(db *gorm.DB) *ReportRepository { return &ReportRepository{db: db} }

// Register — 1 query: ทรัพย์สินที่มีอยู่ ณ วันที่ (ได้มาแล้ว, ไม่ยกเลิก, ยังไม่จำหน่าย ณ วันนั้น)
// ค่าเสื่อมสะสม = ยกมา (ถ้าวันที่ยกมา <= วันที่) + บรรทัดของรายการประจำเดือนที่ผ่านแล้ว (สิ้นเดือน <= วันที่)
// แบ่งหน้า + ยอดรวมทั้งรายงานด้วย window function
func (r *ReportRepository) Register(ctx context.Context, companyID vo.CompanyID, f dto.RegisterFilter) (dto.RegisterReport, error) {
	args := map[string]any{"company": uuidOf(companyID), "as_of": f.AsOf, "limit": f.Page.Limit(), "offset": f.Page.Offset()}
	where := ""
	if f.CategoryID != nil {
		where += " AND a.category_id = @category"
		args["category"] = uuidOf(*f.CategoryID)
	}
	if f.Search != "" {
		where += " AND (LOWER(a.asset_no) LIKE @q OR LOWER(a.name) LIKE @q)"
		args["q"] = database.LikeContains(f.Search)
	}
	var rows []struct {
		ID               uuid.UUID
		AssetNo          string
		Name             string
		CategoryID       uuid.UUID
		CategoryCode     string
		CategoryName     string
		AcquiredOn       time.Time
		Cost             decimal.Decimal
		Accumulated      decimal.Decimal
		TotalRows        int64
		TotalCost        decimal.Decimal
		TotalAccumulated decimal.Decimal
	}
	err := database.Conn(ctx, r.db).Raw(`
		WITH x AS (
			SELECT a.id, a.asset_no, a.name, a.category_id, c.code AS category_code, c.name AS category_name, a.acquired_on, a.cost,
				(CASE WHEN a.source_kind = 'opening' AND a.opening_as_of <= @as_of THEN a.opening_accumulated ELSE 0 END)
				+ COALESCE((SELECT SUM(l.amount) FROM fixed_asset_depreciation_lines l
					JOIN fixed_asset_depreciation_runs r ON r.id = l.run_id
					WHERE l.asset_id = a.id AND r.status = 'posted' AND r.run_date <= @as_of), 0) AS accumulated
			FROM fixed_assets a JOIN fixed_asset_categories c ON c.id = a.category_id
			WHERE a.company_id = @company AND a.status <> 'cancelled' AND a.acquired_on <= @as_of
				AND (a.status = 'active' OR a.disposal_date > @as_of)`+where+`
		)
		SELECT x.*, COUNT(*) OVER() AS total_rows, SUM(x.cost) OVER() AS total_cost, SUM(x.accumulated) OVER() AS total_accumulated
		FROM x ORDER BY x.asset_no, x.id LIMIT @limit OFFSET @offset`, args).Scan(&rows).Error
	if err != nil {
		return dto.RegisterReport{}, err
	}
	out := dto.RegisterReport{AsOf: f.AsOf, Page: f.Page, Rows: make([]dto.RegisterRow, len(rows)), TotalCost: decimal.Zero, TotalAccumulated: decimal.Zero}
	for i, x := range rows {
		out.Rows[i] = dto.RegisterRow{ID: x.ID.String(), AssetNo: x.AssetNo, Name: x.Name, AcquiredOn: gp.DateUTC(x.AcquiredOn), Cost: x.Cost,
			Accumulated: x.Accumulated, Category: dto.Ref{ID: x.CategoryID.String(), Code: x.CategoryCode, Name: x.CategoryName}}
		out.Total, out.TotalCost, out.TotalAccumulated = x.TotalRows, x.TotalCost, x.TotalAccumulated
	}
	return out, nil
}

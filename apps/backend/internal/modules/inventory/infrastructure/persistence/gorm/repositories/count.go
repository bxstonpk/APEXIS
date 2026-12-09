package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"apexis/backend/internal/modules/inventory/application/dto"
	ports "apexis/backend/internal/modules/inventory/application/ports/repositories"
	"apexis/backend/internal/modules/inventory/domain/entities"
	domain "apexis/backend/internal/modules/inventory/domain/errors"
	vo "apexis/backend/internal/modules/inventory/domain/value_objects"
	gp "apexis/backend/internal/modules/inventory/infrastructure/persistence/gorm"
	"apexis/backend/internal/modules/inventory/infrastructure/persistence/gorm/models"
	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/listing"
)

var _ ports.CountRepository = (*CountRepository)(nil)

type CountRepository struct{ db *gorm.DB }

func NewCountRepository(db *gorm.DB) *CountRepository { return &CountRepository{db: db} }

// Create — 2 statement (หัว + บรรทัดแบบ batch)
func (r *CountRepository) Create(ctx context.Context, c *entities.Count) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	m := gp.CountToModel(c)
	if err := tx.Omit(clause.Associations).Create(&m).Error; err != nil {
		return err
	}
	if len(m.Lines) == 0 {
		return nil
	}
	return tx.Omit(clause.Associations).CreateInBatches(&m.Lines, 500).Error
}

// Update แทนที่ draft: คำอธิบาย -> ลบบรรทัดเดิม -> insert บรรทัดใหม่
func (r *CountRepository) Update(ctx context.Context, c *entities.Count) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	m := gp.CountToModel(c)
	res := tx.Model(&models.CountModel{}).
		Where("company_id = ? AND id = ? AND status = ?", m.CompanyID, m.ID, vo.CountDraft).
		Updates(map[string]any{"description": m.Description, "updated_at": time.Now().UTC()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrCountNotDraft
	}
	if err := tx.Where("count_id = ?", m.ID).Delete(&models.CountLineModel{}).Error; err != nil {
		return err
	}
	if len(m.Lines) == 0 {
		return nil
	}
	return tx.Omit(clause.Associations).CreateInBatches(&m.Lines, 500).Error
}

func (r *CountRepository) UpdateStatus(ctx context.Context, c *entities.Count) error {
	m := gp.CountToModel(c)
	res := database.Conn(ctx, r.db).Model(&models.CountModel{}).
		Where("company_id = ? AND id = ?", m.CompanyID, m.ID).
		Updates(map[string]any{
			"status": m.Status, "count_no": m.CountNo, "adjustment_id": m.AdjustmentID,
			"confirmed_by": m.ConfirmedBy, "confirmed_at": m.ConfirmedAt, "cancelled_by": m.CancelledBy, "cancelled_at": m.CancelledAt,
			"updated_at": time.Now().UTC(),
		})
	if res.Error != nil {
		if database.IsUniqueViolation(res.Error) {
			return domain.ErrDocumentNoUsed
		}
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrCountNotFound
	}
	return nil
}

func (r *CountRepository) Delete(ctx context.Context, companyID vo.CompanyID, id vo.CountID) error {
	res := database.Conn(ctx, r.db).
		Where("company_id = ? AND id = ? AND status = ?", uuidOf(companyID), uuidOf(id), vo.CountDraft).
		Delete(&models.CountModel{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrCountNotFound
	}
	return nil
}

// FindForUpdate — 2 query: lock หัว (FOR UPDATE) แล้วโหลดบรรทัด
func (r *CountRepository) FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.CountID) (*entities.Count, error) {
	db := database.Conn(ctx, r.db)
	var m models.CountModel
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("company_id = ? AND id = ?", uuidOf(companyID), uuidOf(id)).Take(&m).Error
	if database.IsNotFound(err) {
		return nil, domain.ErrCountNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := db.Where("count_id = ?", m.ID).Find(&m.Lines).Error; err != nil {
		return nil, err
	}
	return gp.CountToEntity(m), nil
}

type countRow struct {
	ID            uuid.UUID
	CountNo       *string
	CountDate     time.Time
	WarehouseID   uuid.UUID
	WarehouseCode string
	WarehouseName string
	Description   string
	Status        string
	LineCount     int
	CountedCount  int
	DiffCount     int
	AdjustmentID  *uuid.UUID
	AdjustmentNo  *string
	CreatedBy     uuid.UUID
	ConfirmedBy   *uuid.UUID
	ConfirmedAt   *time.Time
	CancelledBy   *uuid.UUID
	CancelledAt   *time.Time
	Total         int64
}

func (r countRow) summary() dto.CountSummary {
	out := dto.CountSummary{
		ID: r.ID.String(), Date: gp.DateUTC(r.CountDate), Warehouse: dto.Ref{ID: r.WarehouseID.String(), Code: r.WarehouseCode, Name: r.WarehouseName},
		Description: r.Description, Status: r.Status, Lines: r.LineCount, Counted: r.CountedCount, Differences: r.DiffCount,
	}
	if r.CountNo != nil {
		out.CountNo = *r.CountNo
	}
	if r.AdjustmentID != nil {
		out.Adjustment = &dto.DocRef{ID: r.AdjustmentID.String()}
		if r.AdjustmentNo != nil {
			out.Adjustment.DocumentNo = *r.AdjustmentNo
		}
	}
	return out
}

// สรุปบรรทัดด้วย LATERAL ต่อหัว (ใช้ PK count_id) — ไม่ต้อง GROUP BY ทั้ง query
const countColumns = `c.id, c.count_no, c.count_date, c.warehouse_id, w.code AS warehouse_code, w.name AS warehouse_name,
	c.description, c.status, s.line_count, s.counted_count, s.diff_count, c.adjustment_id, d.document_no AS adjustment_no`

func (r *CountRepository) base(ctx context.Context, companyID vo.CompanyID) *gorm.DB {
	return database.Conn(ctx, r.db).Table("inventory_counts AS c").
		Joins("JOIN inventory_warehouses AS w ON w.id = c.warehouse_id").
		Joins("LEFT JOIN inventory_documents AS d ON d.id = c.adjustment_id").
		Joins(`CROSS JOIN LATERAL (SELECT COUNT(*) AS line_count,
			COUNT(l.counted_quantity) AS counted_count,
			COUNT(*) FILTER (WHERE l.counted_quantity IS NOT NULL AND l.counted_quantity <> l.system_quantity) AS diff_count
			FROM inventory_count_lines AS l WHERE l.count_id = c.id) AS s`).
		Where("c.company_id = ?", uuidOf(companyID))
}

// Get — 2 query: หัว (JOIN คลัง / ใบปรับปรุง + สรุปบรรทัด) และบรรทัด JOIN สินค้า / หน่วยนับ เรียงรหัสสินค้า
func (r *CountRepository) Get(ctx context.Context, companyID vo.CompanyID, id vo.CountID) (dto.Count, error) {
	var heads []countRow
	err := r.base(ctx, companyID).
		Select(countColumns+", c.created_by, c.confirmed_by, c.confirmed_at, c.cancelled_by, c.cancelled_at").
		Where("c.id = ?", uuidOf(id)).Limit(1).Scan(&heads).Error
	if err != nil {
		return dto.Count{}, err
	}
	if len(heads) == 0 {
		return dto.Count{}, domain.ErrCountNotFound
	}
	h := heads[0]
	var lines []struct {
		ItemID          uuid.UUID
		ItemCode        string
		ItemName        string
		UomCode         string
		SystemQuantity  decimal.Decimal
		CountedQuantity *decimal.Decimal
		UnitCost        *decimal.Decimal
		Note            string
	}
	err = database.Conn(ctx, r.db).Table("inventory_count_lines AS l").
		Select(`l.item_id, i.code AS item_code, i.name AS item_name, u.code AS uom_code,
			l.system_quantity, l.counted_quantity, l.unit_cost, l.note`).
		Joins("JOIN inventory_items AS i ON i.id = l.item_id").
		Joins("JOIN inventory_uoms AS u ON u.id = i.uom_id").
		Where("l.count_id = ?", h.ID).Order("i.code").Scan(&lines).Error
	if err != nil {
		return dto.Count{}, err
	}
	out := dto.Count{
		CountSummary: h.summary(), CreatedBy: h.CreatedBy.String(), ConfirmedBy: optString(h.ConfirmedBy), ConfirmedAt: h.ConfirmedAt,
		CancelledBy: optString(h.CancelledBy), CancelledAt: h.CancelledAt, Lines: make([]dto.CountLine, len(lines)),
	}
	for i, l := range lines {
		x := dto.CountLine{
			Item: dto.Ref{ID: l.ItemID.String(), Code: l.ItemCode, Name: l.ItemName}, UomCode: l.UomCode,
			SystemQuantity: l.SystemQuantity, CountedQuantity: l.CountedQuantity, UnitCost: l.UnitCost, Note: l.Note,
		}
		if l.CountedQuantity != nil {
			d := l.CountedQuantity.Sub(l.SystemQuantity)
			x.Difference = &d
		}
		out.Lines[i] = x
	}
	return out, nil
}

var countSortColumns = map[string]string{"date": "c.count_date", "count_no": "c.count_no", "created_at": "c.created_at"}

// List — 1 query (+1 COUNT เฉพาะกรณีขอหน้าที่เกินข้อมูล)
func (r *CountRepository) List(ctx context.Context, companyID vo.CompanyID, f dto.CountFilter) (listing.Result[dto.CountSummary], error) {
	order, err := database.OrderBy(f.Sort, countSortColumns, "c.id")
	if err != nil {
		return listing.Result[dto.CountSummary]{}, err
	}
	base := func() *gorm.DB {
		q := r.base(ctx, companyID)
		if len(f.Statuses) > 0 {
			q = q.Where("c.status IN ?", f.Statuses)
		}
		if f.WarehouseID != nil {
			q = q.Where("c.warehouse_id = ?", uuidOf(*f.WarehouseID))
		}
		if f.StartDate != nil {
			q = q.Where("c.count_date >= ?", *f.StartDate)
		}
		if f.EndDate != nil {
			q = q.Where("c.count_date <= ?", *f.EndDate)
		}
		return search(q, f.Search, "c.count_no", "c.description")
	}
	rows, total, err := database.FetchPage(base, countColumns, order, f.Page, func(r countRow) int64 { return r.Total })
	return toResult(rows, total, f.Page, countRow.summary), err
}

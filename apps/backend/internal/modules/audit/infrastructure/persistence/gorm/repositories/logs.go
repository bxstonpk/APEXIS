// Package repositories คือการอ่าน audit_logs ด้วย gorm (การเขียนทำโดย trigger)
package repositories

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"apexis/backend/internal/modules/audit/application/dto"
	"apexis/backend/internal/modules/audit/application/ports/repositories"
	ds "apexis/backend/internal/modules/audit/domain/services"
	vo "apexis/backend/internal/modules/audit/domain/value_objects"
	"apexis/backend/internal/platform/database"
)

var _ repositories.LogRepository = (*LogRepository)(nil)

// thai: วันที่ในตัวกรองเป็นวันตามเวลาประเทศไทย (ไม่มี daylight saving)
var thai = time.FixedZone("ICT", 7*60*60)

type LogRepository struct{ db *gorm.DB }

func NewLogRepository(db *gorm.DB) *LogRepository { return &LogRepository{db: db} }

// rankSQL: ชนิดเหตุการณ์ = แถวของตัวรายการ (source_table = entity_type) ที่สำคัญที่สุด — ตรงกับ vo.Action.Rank
const rankSQL = `COALESCE(MIN(CASE action WHEN 'delete' THEN 1 WHEN 'create' THEN 2 WHEN 'status' THEN 3 ELSE 4 END)
	FILTER (WHERE source_table = entity_type), 4)`

var rankAction = map[int]vo.Action{1: vo.ActionDelete, 2: vo.ActionCreate, 3: vo.ActionStatus, 4: vo.ActionUpdate}

// Events: 1 query — กรองแถวด้วย index (company_id, at) / (company_id, entity_type, entity_id) / (company_id, user_id, at)
// แล้ว GROUP BY เหตุการณ์, แบ่งหน้าใน DB, จำนวนทั้งหมดด้วย COUNT(*) OVER ()
func (r *LogRepository) Events(ctx context.Context, companyID vo.CompanyID, f dto.EventFilter) ([]dto.EventHead, int64, error) {
	q := database.Conn(ctx, r.db).Table("audit_logs").
		Select(`tx_id, entity_type, entity_id, MIN(at) AS at, (array_agg(user_id))[1] AS user_id, MIN(module) AS module,
			(array_agg(label ORDER BY id DESC))[1] AS label, `+rankSQL+` AS rank, COUNT(*) OVER () AS total`).
		Where("company_id = ?", uuid.UUID(companyID))
	if f.Module != "" {
		q = q.Where("module = ?", f.Module)
	}
	if f.EntityType != "" {
		q = q.Where("entity_type = ?", f.EntityType)
	}
	if f.EntityID != nil {
		q = q.Where("entity_id = ?", uuid.UUID(*f.EntityID))
	}
	if f.UserID != nil {
		q = q.Where("user_id = ?", uuid.UUID(*f.UserID))
	}
	if f.From != nil {
		q = q.Where("at >= ?", day(*f.From))
	}
	if f.To != nil {
		q = q.Where("at < ?", day(*f.To).AddDate(0, 0, 1))
	}
	if f.Search != "" {
		q = q.Where("LOWER(label) LIKE ?", database.LikeContains(f.Search))
	}
	q = q.Group("tx_id, entity_type, entity_id")
	if f.Action != nil {
		q = q.Having(rankSQL+" = ?", f.Action.Rank())
	}
	var rows []struct {
		TxID       int64
		EntityType string
		EntityID   uuid.UUID
		At         time.Time
		UserID     *uuid.UUID
		Module     string
		Label      string
		Rank       int
		Total      int64
	}
	err := q.Order("MIN(at) DESC, MIN(id) DESC").Limit(f.Page.Limit()).Offset(f.Page.Offset()).Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	out := make([]dto.EventHead, len(rows))
	var total int64
	for i, x := range rows {
		total = x.Total
		h := dto.EventHead{EventKey: dto.EventKey{TxID: x.TxID, EntityType: x.EntityType, EntityID: vo.EntityID(x.EntityID)},
			At: x.At, Module: x.Module, Label: x.Label, Action: rankAction[x.Rank]}
		if x.UserID != nil {
			u := vo.UserID(*x.UserID)
			h.UserID = &u
		}
		out[i] = h
	}
	return out, total, nil
}

// Rows: 1 query — แถวทั้งหมดของเหตุการณ์ในหน้านี้ ตามลำดับที่เกิด
func (r *LogRepository) Rows(ctx context.Context, companyID vo.CompanyID, keys []dto.EventKey) ([]dto.LogRow, error) {
	tuples := make([][]any, len(keys))
	for i, k := range keys {
		tuples[i] = []any{k.TxID, k.EntityType, uuid.UUID(k.EntityID)}
	}
	var rows []struct {
		TxID        int64
		EntityType  string
		EntityID    uuid.UUID
		SourceTable string
		RowKey      string
		Action      string
		Changes     []byte
	}
	err := database.Conn(ctx, r.db).Table("audit_logs").
		Select("tx_id, entity_type, entity_id, source_table, row_key, action, changes").
		Where("company_id = ? AND (tx_id, entity_type, entity_id) IN ?", uuid.UUID(companyID), tuples).
		Order("id").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]dto.LogRow, len(rows))
	for i, x := range rows {
		var raw map[string][2]json.RawMessage
		if err := json.Unmarshal(x.Changes, &raw); err != nil {
			return nil, err
		}
		changes := make(map[string]ds.Pair, len(raw))
		for k, v := range raw {
			changes[k] = ds.Pair{Before: v[0], After: v[1]}
		}
		out[i] = dto.LogRow{
			EventKey: dto.EventKey{TxID: x.TxID, EntityType: x.EntityType, EntityID: vo.EntityID(x.EntityID)},
			Row:      ds.Row{Table: x.SourceTable, Key: x.RowKey, Action: vo.Action(x.Action), Changes: changes},
		}
	}
	return out, nil
}

func day(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, thai)
}

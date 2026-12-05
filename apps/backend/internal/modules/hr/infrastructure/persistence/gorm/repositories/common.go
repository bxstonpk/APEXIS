// Package repositories คือ implementation ของ hr/application/ports/repositories ด้วย gorm
//
// กติกา:
//   - ทุก method ใช้ database.Conn(ctx, db) เพื่อเข้าร่วม transaction ที่ use case (หรือใบจ่ายของการเงิน) เปิดไว้ใน ctx
//   - การเขียนหลายตาราง / หลายแถวใช้ database.TxConn(ctx) — repository ไม่เปิด transaction เอง
//   - ชื่อตาราง / column ใน SQL มาจากค่าคงที่ในโค้ดเท่านั้น ค่าจากผู้ใช้ส่งผ่าน placeholder (?) เสมอ
//   - ข้อมูลของ module อื่น (โครงการ / บัญชี / ผู้ใช้) ไม่ JOIN ข้าม module — use case เติมผ่าน port
package repositories

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	ports "apexis/backend/internal/modules/hr/application/ports/repositories"
	"apexis/backend/internal/modules/hr/domain/entities"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	gp "apexis/backend/internal/modules/hr/infrastructure/persistence/gorm"
	"apexis/backend/internal/modules/hr/infrastructure/persistence/gorm/models"
	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/listing"
)

func uuidOf[T ~[16]byte](id T) uuid.UUID { return uuid.UUID(id) }

// forUpdate: SELECT ... FOR UPDATE (lock แถวจน commit)
var forUpdate = clause.Locking{Strength: "UPDATE"}

func wrapID[T ~[16]byte](err error, id T) error { return fmt.Errorf("%w: %s", err, uuid.UUID(id)) }

func uuids[T ~[16]byte](ids []T) []uuid.UUID {
	out := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		out[i] = uuid.UUID(id)
	}
	return out
}

func strs[T ~string](in []T) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = string(v)
	}
	return out
}

func search(q *gorm.DB, text string, columns ...string) *gorm.DB {
	if text == "" {
		return q
	}
	p := database.LikeContains(text)
	parts := make([]string, len(columns))
	args := make([]any, len(columns))
	for i, c := range columns {
		parts[i] = "LOWER(" + c + ") LIKE ?"
		args[i] = p
	}
	return q.Where("("+strings.Join(parts, " OR ")+")", args...)
}

func toResult[R any, T any](rows []R, total int64, page listing.Page, fn func(R) T) listing.Result[T] {
	items := make([]T, len(rows))
	for i, r := range rows {
		items[i] = fn(r)
	}
	return listing.Result[T]{Items: items, Total: total, Page: page}
}

var dateOnly = gp.DateOnly

func optDate(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	d := dateOnly(*t)
	return &d
}

func idString(u *uuid.UUID) string {
	if u == nil {
		return ""
	}
	return u.String()
}

// ---------- ลำดับเลขที่ ----------

type SequenceRepository struct{}

func NewSequenceRepository() *SequenceRepository { return &SequenceRepository{} }

// NextNumber — statement เดียว: INSERT ... ON CONFLICT DO UPDATE ... RETURNING (lock แถวลำดับจน commit)
func (SequenceRepository) NextNumber(ctx context.Context, companyID vo.CompanyID, docType vo.DocType, periodKey string) (int64, error) {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return 0, err
	}
	var n int64
	err = tx.Raw(`
		INSERT INTO hr_number_sequences (company_id, doc_type, period_key, last_no) VALUES (?, ?, ?, 1)
		ON CONFLICT (company_id, doc_type, period_key) DO UPDATE SET last_no = hr_number_sequences.last_no + 1
		RETURNING last_no`, uuidOf(companyID), string(docType), periodKey).Scan(&n).Error
	return n, err
}

// ---------- ค่าตั้ง ----------

type SettingsRepository struct{ db *gorm.DB }

func NewSettingsRepository(db *gorm.DB) *SettingsRepository { return &SettingsRepository{db: db} }

func (r *SettingsRepository) Get(ctx context.Context, companyID vo.CompanyID) (entities.Settings, error) {
	var m models.SettingsModel
	err := database.Conn(ctx, r.db).Where("company_id = ?", uuidOf(companyID)).Take(&m).Error
	if database.IsNotFound(err) {
		return entities.Settings{}, nil
	}
	if err != nil {
		return entities.Settings{}, err
	}
	return gp.SettingsToEntity(m), nil
}

// Unprovisioned — query เดียว
//
// ข้อยกเว้นของการแยก module (แบบเดียวกับ ledger TopUpDefaultChart): อ่าน organization_companies โดยตรง
// เพราะใช้ครั้งเดียวตอนเริ่มโปรแกรมเพื่อเติมค่าตั้งให้บริษัทที่สร้างก่อนมี module hr — อ่านอย่างเดียว
func (r *SettingsRepository) Unprovisioned(ctx context.Context) ([]ports.UnprovisionedCompany, error) {
	if !r.db.Migrator().HasColumn("organization_companies", "business_type") {
		return nil, nil
	}
	var rows []struct {
		ID           uuid.UUID
		BusinessType string
	}
	err := database.Conn(ctx, r.db).Table("organization_companies AS c").Select("c.id, c.business_type").
		Where("NOT EXISTS (SELECT 1 FROM hr_settings s WHERE s.company_id = c.id)").Order("c.id").Scan(&rows).Error
	out := make([]ports.UnprovisionedCompany, len(rows))
	for i, x := range rows {
		out[i] = ports.UnprovisionedCompany{CompanyID: vo.CompanyID(x.ID), BusinessType: x.BusinessType}
	}
	return out, err
}

func (r *SettingsRepository) WithoutAdvanceAccount(ctx context.Context) ([]vo.CompanyID, error) {
	var ids []uuid.UUID
	err := database.Conn(ctx, r.db).Model(&models.SettingsModel{}).Where("advance_account_id IS NULL").Order("company_id").Pluck("company_id", &ids).Error
	out := make([]vo.CompanyID, len(ids))
	for i, id := range ids {
		out[i] = vo.CompanyID(id)
	}
	return out, err
}

// Save — UPSERT statement เดียว
func (r *SettingsRepository) Save(ctx context.Context, companyID vo.CompanyID, s entities.Settings) error {
	m := gp.SettingsToModel(companyID, s)
	m.UpdatedAt = time.Now().UTC()
	return database.Conn(ctx, r.db).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "company_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"journal_id", "labor_account_id", "payable_account_id", "advance_account_id", "updated_at"}),
	}).Create(&m).Error
}

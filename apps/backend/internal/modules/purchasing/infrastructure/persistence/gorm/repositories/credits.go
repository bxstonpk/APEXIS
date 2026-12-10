package repositories

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"apexis/backend/internal/modules/purchasing/application/dto"
	ports "apexis/backend/internal/modules/purchasing/application/ports/repositories"
	"apexis/backend/internal/modules/purchasing/domain/entities"
	domain "apexis/backend/internal/modules/purchasing/domain/errors"
	vo "apexis/backend/internal/modules/purchasing/domain/value_objects"
	"apexis/backend/internal/modules/purchasing/infrastructure/persistence/gorm/models"
	"apexis/backend/internal/platform/database"
)

// ---------- เครดิตของผู้ขาย ----------

var _ ports.CreditRepository = (*CreditRepository)(nil)

type CreditRepository struct{ db *gorm.DB }

func NewCreditRepository(db *gorm.DB) *CreditRepository { return &CreditRepository{db: db} }

func creditModel(c *entities.Credit) models.CreditModel {
	s := c.State()
	return models.CreditModel{ID: uuid.UUID(s.ID), CompanyID: uuid.UUID(s.CompanyID), SupplierID: uuid.UUID(s.SupplierID), Source: string(s.Source),
		SourceID: s.SourceID, SourceNo: s.SourceNo, CreditDate: s.Date, Amount: s.Amount, Used: s.Used, Status: string(s.Status)}
}

func creditEntity(m models.CreditModel) *entities.Credit {
	return entities.RehydrateCredit(entities.CreditState{ID: vo.CreditID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), SupplierID: vo.SupplierID(m.SupplierID),
		Source: entities.CreditSource(m.Source), SourceID: m.SourceID, SourceNo: m.SourceNo, Date: creditDay(m.CreditDate), Amount: m.Amount, Used: m.Used,
		Status: vo.DocStatus(m.Status)})
}

func (r *CreditRepository) Create(ctx context.Context, c *entities.Credit) error {
	m := creditModel(c)
	m.CreatedAt = time.Now().UTC()
	return database.Conn(ctx, r.db).Omit(clause.Associations).Create(&m).Error
}

func (r *CreditRepository) lock(ctx context.Context, where string, args ...any) ([]*entities.Credit, error) {
	var ms []models.CreditModel
	err := database.Conn(ctx, r.db).Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).Where(where, args...).Order("id").Find(&ms).Error
	out := make([]*entities.Credit, len(ms))
	for i, m := range ms {
		out[i] = creditEntity(m)
	}
	return out, err
}

// LockByIDs — 1 query FOR UPDATE เรียง id
func (r *CreditRepository) LockByIDs(ctx context.Context, companyID vo.CompanyID, ids []vo.CreditID) ([]*entities.Credit, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	raw := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		raw[i] = uuid.UUID(id)
	}
	out, err := r.lock(ctx, "company_id = ? AND id IN ?", uuidOf(companyID), raw)
	if err != nil {
		return nil, err
	}
	found := map[vo.CreditID]bool{}
	for _, c := range out {
		found[c.ID()] = true
	}
	for _, id := range ids {
		if !found[id] {
			return nil, fmt.Errorf("%w: %s", domain.ErrCreditNotFound, uuid.UUID(id))
		}
	}
	return out, nil
}

func (r *CreditRepository) LockBySource(ctx context.Context, companyID vo.CompanyID, sourceID uuid.UUID) ([]*entities.Credit, error) {
	return r.lock(ctx, "company_id = ? AND source_id = ? AND status = 'posted'", uuidOf(companyID), sourceID)
}

// SaveState — UPDATE used / status ต่อแถว (เครดิตที่ lock ไว้ใน transaction เดียวกัน)
func (r *CreditRepository) SaveState(ctx context.Context, credits []*entities.Credit) error {
	conn := database.Conn(ctx, r.db)
	for _, c := range credits {
		s := c.State()
		if err := conn.Model(&models.CreditModel{}).Where("id = ?", uuid.UUID(s.ID)).
			Updates(map[string]any{"used": s.Used, "status": string(s.Status)}).Error; err != nil {
			return err
		}
	}
	return nil
}

// CreateUses — INSERT แบบ batch statement เดียว
func (r *CreditRepository) CreateUses(ctx context.Context, companyID vo.CompanyID, doc dto.SettlementDoc, uses []dto.CreditUse) error {
	if len(uses) == 0 {
		return nil
	}
	now := time.Now().UTC()
	ms := make([]models.CreditUseModel, len(uses))
	for i, u := range uses {
		ms[i] = models.CreditUseModel{ID: uuid.Must(uuid.NewV7()), CompanyID: uuidOf(companyID), DocumentID: doc.ID, DocumentNo: doc.No, UsedOn: doc.Date,
			CreditID: uuid.UUID(u.CreditID), Amount: u.Amount, Status: "posted", CreatedAt: now}
	}
	return database.Conn(ctx, r.db).Omit(clause.Associations).Create(&ms).Error
}

func (r *CreditRepository) LockUses(ctx context.Context, companyID vo.CompanyID, documentID uuid.UUID) ([]dto.CreditUse, error) {
	var ms []models.CreditUseModel
	err := database.Conn(ctx, r.db).Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).
		Where("company_id = ? AND document_id = ? AND status = 'posted'", uuidOf(companyID), documentID).Order("id").Find(&ms).Error
	out := make([]dto.CreditUse, len(ms))
	for i, m := range ms {
		out[i] = dto.CreditUse{CreditID: vo.CreditID(m.CreditID), Amount: m.Amount}
	}
	return out, err
}

func (r *CreditRepository) CancelUses(ctx context.Context, companyID vo.CompanyID, documentID uuid.UUID) error {
	return database.Conn(ctx, r.db).Model(&models.CreditUseModel{}).
		Where("company_id = ? AND document_id = ? AND status = 'posted'", uuidOf(companyID), documentID).Update("status", "cancelled").Error
}

// Open — query เดียว: เครดิตที่ยังเหลือ (amount > used) เรียงตามวันที่
func (r *CreditRepository) Open(ctx context.Context, companyID vo.CompanyID, supplierID *vo.SupplierID) ([]dto.OpenCredit, error) {
	q := database.Conn(ctx, r.db).Model(&models.CreditModel{}).Select("id, source, source_no, credit_date, amount, used").
		Where("company_id = ? AND status = 'posted' AND amount > used", uuidOf(companyID))
	if supplierID != nil {
		q = q.Where("supplier_id = ?", uuid.UUID(*supplierID))
	}
	var ms []models.CreditModel
	err := q.Order("credit_date, source_no").Find(&ms).Error
	out := make([]dto.OpenCredit, len(ms))
	for i, m := range ms {
		out[i] = dto.OpenCredit{ID: vo.CreditID(m.ID), DocumentNo: m.SourceNo, Source: m.Source, Date: creditDay(m.CreditDate), Amount: m.Amount,
			Remaining: m.Amount.Sub(m.Used)}
	}
	return out, err
}

// creditDay: วันที่จาก DB เป็นเที่ยงคืน UTC
func creditDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

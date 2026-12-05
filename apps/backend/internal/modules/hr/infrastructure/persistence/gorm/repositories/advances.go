package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"apexis/backend/internal/modules/hr/application/dto"
	ports "apexis/backend/internal/modules/hr/application/ports/repositories"
	"apexis/backend/internal/modules/hr/domain/entities"
	domain "apexis/backend/internal/modules/hr/domain/errors"
	"apexis/backend/internal/modules/hr/domain/services"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	gp "apexis/backend/internal/modules/hr/infrastructure/persistence/gorm"
	"apexis/backend/internal/modules/hr/infrastructure/persistence/gorm/models"
	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/listing"
)

var _ ports.AdvanceRepository = (*AdvanceRepository)(nil)

type AdvanceRepository struct{ db *gorm.DB }

func NewAdvanceRepository(db *gorm.DB) *AdvanceRepository { return &AdvanceRepository{db: db} }

func (r *AdvanceRepository) Create(ctx context.Context, a *entities.Advance) error {
	m := gp.AdvanceToModel(a)
	m.CreatedAt = time.Now().UTC()
	err := database.Conn(ctx, r.db).Create(&m).Error
	if database.UniqueConstraint(err) == "uq_hr_advances_no" {
		return domain.ErrDocumentNoUsed
	}
	return err
}

func (r *AdvanceRepository) SaveStatus(ctx context.Context, a *entities.Advance) error {
	s := a.State()
	return database.Conn(ctx, r.db).Model(&models.AdvanceModel{}).Where("id = ?", uuidOf(s.ID)).
		Updates(map[string]any{"status": string(s.Status), "cancelled_at": s.CancelledAt}).Error
}

func (r *AdvanceRepository) FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.AdvanceID) (*entities.Advance, error) {
	var m models.AdvanceModel
	err := database.Conn(ctx, r.db).Clauses(forUpdate).Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Take(&m).Error
	if database.IsNotFound(err) {
		return nil, domain.ErrAdvanceNotFound
	}
	if err != nil {
		return nil, err
	}
	return gp.AdvanceToEntity(m), nil
}

func (r *AdvanceRepository) Deducted(ctx context.Context, companyID vo.CompanyID, id vo.AdvanceID) (vo.Money, error) {
	var total decimal.Decimal
	err := database.Conn(ctx, r.db).Table("hr_advance_deductions AS d").Select("COALESCE(SUM(d.amount), 0)").
		Joins("JOIN hr_advances a ON a.id = d.advance_id").Where("a.company_id = ? AND d.advance_id = ?", uuidOf(companyID), uuidOf(id)).
		Scan(&total).Error
	return total, err
}

// Outstanding — query เดียว: เงินเบิกที่ใช้อยู่ - ยอดที่หักแล้ว (sub-select) > 0; lock = FOR UPDATE OF a
func (r *AdvanceRepository) Outstanding(ctx context.Context, companyID vo.CompanyID, contractors []vo.ContractorID, upTo time.Time, lock bool) ([]services.AdvanceRow, error) {
	if len(contractors) == 0 {
		return nil, nil
	}
	sql := `
		SELECT a.id, a.contractor_id, a.document_no, a.doc_date,
		       a.amount - COALESCE((SELECT SUM(d.amount) FROM hr_advance_deductions d WHERE d.advance_id = a.id), 0) AS outstanding
		FROM hr_advances a
		WHERE a.company_id = ? AND a.status = ? AND a.contractor_id IN ? AND a.doc_date <= ?
		ORDER BY a.doc_date, a.document_no`
	if lock {
		sql += " FOR UPDATE OF a"
	}
	var rows []struct {
		ID, ContractorID uuid.UUID
		DocumentNo       string
		DocDate          time.Time
		Outstanding      decimal.Decimal
	}
	if err := database.Conn(ctx, r.db).Raw(sql, uuidOf(companyID), string(vo.AdvanceActive), uuids(contractors), upTo).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]services.AdvanceRow, 0, len(rows))
	for _, x := range rows {
		if x.Outstanding.IsPositive() {
			out = append(out, services.AdvanceRow{ContractorID: vo.ContractorID(x.ContractorID), AdvanceID: vo.AdvanceID(x.ID),
				DocumentNo: x.DocumentNo, Date: dateOnly(x.DocDate), Outstanding: x.Outstanding})
		}
	}
	return out, nil
}

const advanceColumns = `a.id, a.document_no, a.contractor_id, c.code AS contractor_code, c.name AS contractor_name, a.doc_date, a.amount,
	a.fund_id, a.voucher_id, a.voucher_no, a.note, a.status, a.created_at,
	COALESCE((SELECT SUM(d.amount) FROM hr_advance_deductions d WHERE d.advance_id = a.id), 0) AS deducted`

type advanceRow struct {
	ID             uuid.UUID
	DocumentNo     string
	ContractorID   uuid.UUID
	ContractorCode string
	ContractorName string
	DocDate        time.Time
	Amount         decimal.Decimal
	FundID         uuid.UUID
	VoucherID      uuid.UUID
	VoucherNo      string
	Note           string
	Status         string
	CreatedAt      time.Time
	Deducted       decimal.Decimal
	Total          int64
}

func (x advanceRow) dto() dto.Advance {
	out := dto.Advance{ID: x.ID.String(), DocumentNo: x.DocumentNo, Contractor: dto.Ref{ID: x.ContractorID.String(), Code: x.ContractorCode, Name: x.ContractorName},
		Date: dateOnly(x.DocDate), Amount: x.Amount, Deducted: x.Deducted, Outstanding: x.Amount.Sub(x.Deducted), FundID: x.FundID.String(),
		Voucher: dto.Ref{ID: x.VoucherID.String(), Code: x.VoucherNo}, Note: x.Note, Status: vo.AdvanceStatus(x.Status), CreatedAt: x.CreatedAt}
	if out.Status == vo.AdvanceCancelled {
		out.Outstanding = decimal.Zero
	}
	return out
}

func (r *AdvanceRepository) base(ctx context.Context, companyID vo.CompanyID) *gorm.DB {
	return database.Conn(ctx, r.db).Table("hr_advances AS a").Joins("JOIN hr_contractors c ON c.id = a.contractor_id").
		Where("a.company_id = ?", uuidOf(companyID))
}

// Get — query 2: เงินเบิก + ยอดหักแยกใบสรุปค่าแรง
func (r *AdvanceRepository) Get(ctx context.Context, companyID vo.CompanyID, id vo.AdvanceID) (dto.Advance, error) {
	var row advanceRow
	err := r.base(ctx, companyID).Select(advanceColumns).Where("a.id = ?", uuidOf(id)).Take(&row).Error
	if database.IsNotFound(err) {
		return dto.Advance{}, domain.ErrAdvanceNotFound
	}
	if err != nil {
		return dto.Advance{}, err
	}
	out := row.dto()
	var ds []struct {
		PayRunID   uuid.UUID
		DocumentNo string
		Amount     decimal.Decimal
	}
	err = database.Conn(ctx, r.db).Table("hr_advance_deductions AS d").Select("d.pay_run_id, p.document_no, d.amount").
		Joins("JOIN hr_pay_runs p ON p.id = d.pay_run_id").Where("d.advance_id = ?", uuidOf(id)).Order("p.period_start").Scan(&ds).Error
	out.Deductions = make([]dto.AdvanceDeduction, len(ds))
	for i, d := range ds {
		out.Deductions[i] = dto.AdvanceDeduction{PayRun: dto.Ref{ID: d.PayRunID.String(), Code: d.DocumentNo}, Amount: d.Amount}
	}
	return out, err
}

var advanceSort = map[string]string{"date": "a.doc_date", "document_no": "a.document_no", "amount": "a.amount"}

func (r *AdvanceRepository) List(ctx context.Context, companyID vo.CompanyID, f dto.AdvanceFilter) (listing.Result[dto.Advance], error) {
	order, err := database.OrderBy(f.Sort, advanceSort, "a.id")
	if err != nil {
		return listing.Result[dto.Advance]{}, err
	}
	base := func() *gorm.DB {
		q := search(r.base(ctx, companyID), f.Search, "a.document_no", "a.voucher_no", "a.note", "c.code", "c.name")
		if f.ContractorID != nil {
			q = q.Where("a.contractor_id = ?", uuidOf(*f.ContractorID))
		}
		if len(f.Status) > 0 {
			q = q.Where("a.status IN ?", strs(f.Status))
		}
		if f.Outstanding {
			q = q.Where("a.status = ? AND a.amount > COALESCE((SELECT SUM(d.amount) FROM hr_advance_deductions d WHERE d.advance_id = a.id), 0)",
				string(vo.AdvanceActive))
		}
		if f.From != nil {
			q = q.Where("a.doc_date >= ?", *f.From)
		}
		if f.To != nil {
			q = q.Where("a.doc_date <= ?", *f.To)
		}
		return q
	}
	rows, total, err := database.FetchPage(base, advanceColumns, order, f.Page, func(x advanceRow) int64 { return x.Total })
	if err != nil {
		return listing.Result[dto.Advance]{}, err
	}
	return toResult(rows, total, f.Page, advanceRow.dto), nil
}

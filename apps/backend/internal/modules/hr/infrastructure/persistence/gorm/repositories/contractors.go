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

var (
	_ ports.ContractorRepository = (*ContractorRepository)(nil)
	_ ports.RateRepository       = (*RateRepository)(nil)
)

type ContractorRepository struct{ db *gorm.DB }

func NewContractorRepository(db *gorm.DB) *ContractorRepository { return &ContractorRepository{db: db} }

// contractorError: unique index -> error ของ domain
func contractorError(err error) error {
	switch database.UniqueConstraint(err) {
	case "uq_hr_contractors_code":
		return domain.ErrCodeExists
	case "uq_hr_contractors_tax_id":
		return domain.ErrTaxIDExists
	}
	return err
}

func (r *ContractorRepository) Create(ctx context.Context, c *entities.Contractor) error {
	m := gp.ContractorToModel(c)
	now := time.Now().UTC()
	m.CreatedAt, m.UpdatedAt = now, now
	return contractorError(database.Conn(ctx, r.db).Create(&m).Error)
}

func (r *ContractorRepository) Update(ctx context.Context, c *entities.Contractor) error {
	m := gp.ContractorToModel(c)
	err := database.Conn(ctx, r.db).Model(&models.ContractorModel{}).Where("id = ? AND company_id = ?", m.ID, m.CompanyID).
		Updates(map[string]any{"code": m.Code, "name": m.Name, "tax_type": m.TaxType, "tax_id": m.TaxID, "branch_no": m.BranchNo,
			"address": m.Address, "phone": m.Phone, "bank_name": m.BankName, "bank_account_no": m.BankAccountNo,
			"bank_account_name": m.BankAccountName, "wht_rate": m.WhtRate, "note": m.Note, "status": m.Status,
			"updated_at": time.Now().UTC()}).Error
	return contractorError(err)
}

func (r *ContractorRepository) FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.ContractorID) (*entities.Contractor, error) {
	var m models.ContractorModel
	err := database.Conn(ctx, r.db).Clauses(forUpdate).Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Take(&m).Error
	if database.IsNotFound(err) {
		return nil, wrapID(domain.ErrContractorNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	return gp.ContractorToEntity(m), nil
}

func (r *ContractorRepository) States(ctx context.Context, companyID vo.CompanyID, ids []vo.ContractorID) (map[vo.ContractorID]entities.ContractorState, error) {
	out := make(map[vo.ContractorID]entities.ContractorState, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []models.ContractorModel
	if err := database.Conn(ctx, r.db).Where("company_id = ? AND id IN ?", uuidOf(companyID), uuids(ids)).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, m := range rows {
		out[vo.ContractorID(m.ID)] = gp.ContractorState(m)
	}
	return out, nil
}

const contractorColumns = `c.id, c.code, c.name, c.tax_type, c.tax_id, c.branch_no, c.address, c.phone, c.bank_name, c.bank_account_no,
	c.bank_account_name, c.wht_rate, c.note, c.status, c.created_at, c.updated_at`

type contractorRow struct {
	ID              uuid.UUID
	Code            string
	Name            string
	TaxType         string
	TaxID           string
	BranchNo        string
	Address         string
	Phone           string
	BankName        string
	BankAccountNo   string
	BankAccountName string
	WhtRate         decimal.Decimal
	Note            string
	Status          string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Total           int64
}

func (x contractorRow) dto() dto.Contractor {
	return dto.Contractor{ID: x.ID.String(), Code: x.Code, Name: x.Name, TaxType: vo.TaxType(x.TaxType), TaxID: x.TaxID, BranchNo: x.BranchNo,
		Address: x.Address, Phone: x.Phone, Bank: entities.BankAccount{BankName: x.BankName, AccountNo: x.BankAccountNo, AccountName: x.BankAccountName},
		WhtRate: x.WhtRate, Note: x.Note, Status: vo.Status(x.Status), CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt}
}

func (r *ContractorRepository) Get(ctx context.Context, companyID vo.CompanyID, id vo.ContractorID) (dto.Contractor, error) {
	var row contractorRow
	err := database.Conn(ctx, r.db).Table("hr_contractors AS c").Select(contractorColumns).
		Where("c.id = ? AND c.company_id = ?", uuidOf(id), uuidOf(companyID)).Take(&row).Error
	if database.IsNotFound(err) {
		return dto.Contractor{}, wrapID(domain.ErrContractorNotFound, id)
	}
	return row.dto(), err
}

var contractorSort = map[string]string{"code": "c.code", "name": "c.name", "updated_at": "c.updated_at"}

func (r *ContractorRepository) List(ctx context.Context, companyID vo.CompanyID, f dto.ContractorFilter) (listing.Result[dto.Contractor], error) {
	order, err := database.OrderBy(f.Sort, contractorSort, "c.id")
	if err != nil {
		return listing.Result[dto.Contractor]{}, err
	}
	base := func() *gorm.DB {
		q := database.Conn(ctx, r.db).Table("hr_contractors AS c").Where("c.company_id = ?", uuidOf(companyID))
		q = search(q, f.Search, "c.code", "c.name", "c.tax_id", "c.phone")
		if len(f.Status) > 0 {
			q = q.Where("c.status IN ?", strs(f.Status))
		}
		if len(f.TaxType) > 0 {
			q = q.Where("c.tax_type IN ?", strs(f.TaxType))
		}
		return q
	}
	rows, total, err := database.FetchPage(base, contractorColumns, order, f.Page, func(x contractorRow) int64 { return x.Total })
	if err != nil {
		return listing.Result[dto.Contractor]{}, err
	}
	return toResult(rows, total, f.Page, contractorRow.dto), nil
}

// ---------- อัตรา ----------

type RateRepository struct{ db *gorm.DB }

func NewRateRepository(db *gorm.DB) *RateRepository { return &RateRepository{db: db} }

func rateError(err error) error {
	switch database.UniqueConstraint(err) {
	case "uq_hr_rates_general", "uq_hr_rates_project":
		return domain.ErrRateExists
	}
	return err
}

func (r *RateRepository) Create(ctx context.Context, x *entities.Rate) error {
	m := gp.RateToModel(x)
	now := time.Now().UTC()
	m.CreatedAt, m.UpdatedAt = now, now
	return rateError(database.Conn(ctx, r.db).Create(&m).Error)
}

func (r *RateRepository) Update(ctx context.Context, x *entities.Rate) error {
	m := gp.RateToModel(x)
	err := database.Conn(ctx, r.db).Model(&models.RateModel{}).Where("id = ? AND company_id = ?", m.ID, m.CompanyID).
		Updates(map[string]any{"project_site_id": m.ProjectSiteID, "effective_from": m.EffectiveFrom, "daily_rate": m.DailyRate,
			"ot_hourly_rate": m.OtHourlyRate, "note": m.Note, "updated_at": time.Now().UTC()}).Error
	return rateError(err)
}

func (r *RateRepository) Delete(ctx context.Context, companyID vo.CompanyID, contractorID vo.ContractorID, id vo.RateID) error {
	res := database.Conn(ctx, r.db).Where("id = ? AND company_id = ? AND contractor_id = ?", uuidOf(id), uuidOf(companyID), uuidOf(contractorID)).
		Delete(&models.RateModel{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrRateNotFound
	}
	return nil
}

func (r *RateRepository) Find(ctx context.Context, companyID vo.CompanyID, contractorID vo.ContractorID, id vo.RateID) (*entities.Rate, error) {
	var m models.RateModel
	err := database.Conn(ctx, r.db).Clauses(forUpdate).
		Where("id = ? AND company_id = ? AND contractor_id = ?", uuidOf(id), uuidOf(companyID), uuidOf(contractorID)).Take(&m).Error
	if database.IsNotFound(err) {
		return nil, domain.ErrRateNotFound
	}
	if err != nil {
		return nil, err
	}
	return gp.RateToEntity(m), nil
}

func (r *RateRepository) List(ctx context.Context, companyID vo.CompanyID, contractorID vo.ContractorID) ([]dto.Rate, error) {
	var rows []models.RateModel
	err := database.Conn(ctx, r.db).Select("id, project_site_id, effective_from, daily_rate, ot_hourly_rate, note").
		Where("company_id = ? AND contractor_id = ?", uuidOf(companyID), uuidOf(contractorID)).
		Order("effective_from DESC, project_site_id NULLS FIRST, id").Find(&rows).Error
	out := make([]dto.Rate, len(rows))
	for i, m := range rows {
		out[i] = dto.Rate{ID: m.ID.String(), EffectiveFrom: dateOnly(m.EffectiveFrom), DailyRate: m.DailyRate, OtHourlyRate: m.OtHourlyRate, Note: m.Note}
		if m.ProjectSiteID != nil {
			out[i].Project = &dto.Ref{ID: m.ProjectSiteID.String()}
		}
	}
	return out, err
}

func (r *RateRepository) ForContractors(ctx context.Context, companyID vo.CompanyID, ids []vo.ContractorID, upTo time.Time) ([]services.RateRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []models.RateModel
	err := database.Conn(ctx, r.db).Select("contractor_id, project_site_id, effective_from, daily_rate, ot_hourly_rate").
		Where("company_id = ? AND contractor_id IN ? AND effective_from <= ?", uuidOf(companyID), uuids(ids), upTo).Find(&rows).Error
	out := make([]services.RateRow, len(rows))
	for i, m := range rows {
		out[i] = services.RateRow{ContractorID: vo.ContractorID(m.ContractorID), EffectiveFrom: dateOnly(m.EffectiveFrom),
			DailyRate: m.DailyRate, OtHourlyRate: m.OtHourlyRate}
		if m.ProjectSiteID != nil {
			p := vo.ProjectSiteID(*m.ProjectSiteID)
			out[i].ProjectSiteID = &p
		}
	}
	return out, err
}

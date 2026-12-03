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
	_ ports.WorkLogRepository        = (*WorkLogRepository)(nil)
	_ ports.JobRepository            = (*JobRepository)(nil)
	_ ports.AdjustmentTypeRepository = (*AdjustmentTypeRepository)(nil)
)

// ---------- ลงงานรายวัน ----------

type WorkLogRepository struct{ db *gorm.DB }

func NewWorkLogRepository(db *gorm.DB) *WorkLogRepository { return &WorkLogRepository{db: db} }

type entryRow struct {
	ContractorID   uuid.UUID
	ContractorCode string
	ContractorName string
	ProjectSiteID  uuid.UUID
	WorkDate       time.Time
	Days           decimal.Decimal
	OtHours        decimal.Decimal
	Note           string
}

func (x entryRow) dto() dto.TimesheetEntry {
	return dto.TimesheetEntry{Contractor: dto.Ref{ID: x.ContractorID.String(), Code: x.ContractorCode, Name: x.ContractorName},
		Project: dto.Ref{ID: x.ProjectSiteID.String()}, Date: dateOnly(x.WorkDate), Days: x.Days, OtHours: x.OtHours, Note: x.Note}
}

const entryColumns = `w.contractor_id, c.code AS contractor_code, c.name AS contractor_name, w.project_site_id, w.work_date, w.days, w.ot_hours, w.note`

// Timesheet — query 2: ลงงานของโครงการ (JOIN ผู้รับเหมา) + ลงงานโครงการอื่นของผู้รับเหมาเหล่านั้น / ที่ระบุ (ใช้ idx_hr_work_logs_*)
func (r *WorkLogRepository) Timesheet(ctx context.Context, companyID vo.CompanyID, q dto.TimesheetQuery) ([]dto.TimesheetEntry, []dto.TimesheetEntry, error) {
	conn := database.Conn(ctx, r.db)
	var rows []entryRow
	err := conn.Table("hr_work_logs AS w").Select(entryColumns).Joins("JOIN hr_contractors c ON c.id = w.contractor_id").
		Where("w.company_id = ? AND w.project_site_id = ? AND w.work_date BETWEEN ? AND ?", uuidOf(companyID), uuidOf(q.ProjectSiteID), q.From, q.To).
		Order("c.code, w.work_date").Scan(&rows).Error
	if err != nil {
		return nil, nil, err
	}
	entries := make([]dto.TimesheetEntry, len(rows))
	ids := uuids(q.ContractorIDs)
	for i, x := range rows {
		entries[i] = x.dto()
		ids = append(ids, x.ContractorID)
	}
	if len(ids) == 0 {
		return entries, []dto.TimesheetEntry{}, nil
	}
	var other []entryRow
	err = conn.Table("hr_work_logs AS w").Select(entryColumns).Joins("JOIN hr_contractors c ON c.id = w.contractor_id").
		Where("w.company_id = ? AND w.project_site_id <> ? AND w.work_date BETWEEN ? AND ? AND w.contractor_id IN ?",
			uuidOf(companyID), uuidOf(q.ProjectSiteID), q.From, q.To, ids).
		Order("c.code, w.work_date").Scan(&other).Error
	elsewhere := make([]dto.TimesheetEntry, len(other))
	for i, x := range other {
		elsewhere[i] = x.dto()
	}
	return entries, elsewhere, err
}

// Conflicts — query เดียว: ลงงานโครงการอื่นของผู้รับเหมาในช่วง แล้วเทียบวันที่ใน Go (ไม่ส่งคู่ id + วันที่เป็นพารามิเตอร์จำนวนมาก)
func (r *WorkLogRepository) Conflicts(ctx context.Context, companyID vo.CompanyID, ts *entities.Timesheet) ([]entities.WorkLog, error) {
	ids := ts.ContractorIDs()
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []models.WorkLogModel
	err := database.Conn(ctx, r.db).Select("contractor_id, work_date").
		Where("company_id = ? AND project_site_id <> ? AND work_date BETWEEN ? AND ? AND contractor_id IN ?",
			uuidOf(companyID), uuidOf(ts.ProjectSiteID), ts.From, ts.To, uuids(ids)).Order("work_date").Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	type key struct {
		c uuid.UUID
		d time.Time
	}
	taken := make(map[key]bool, len(rows))
	for _, m := range rows {
		taken[key{m.ContractorID, dateOnly(m.WorkDate)}] = true
	}
	var out []entities.WorkLog
	for _, e := range ts.Entries {
		if taken[key{uuid.UUID(e.ContractorID), e.Date}] {
			out = append(out, e)
		}
	}
	return out, nil
}

// Replace — DELETE ช่วงของโครงการ + INSERT เป็นชุด (500 แถว / statement) ใน transaction ของ use case
func (r *WorkLogRepository) Replace(ctx context.Context, companyID vo.CompanyID, ts *entities.Timesheet, by vo.UserID) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	if err := tx.Where("company_id = ? AND project_site_id = ? AND work_date BETWEEN ? AND ?",
		uuidOf(companyID), uuidOf(ts.ProjectSiteID), ts.From, ts.To).Delete(&models.WorkLogModel{}).Error; err != nil {
		return err
	}
	if len(ts.Entries) == 0 {
		return nil
	}
	now := time.Now().UTC()
	rows := make([]models.WorkLogModel, len(ts.Entries))
	for i, e := range ts.Entries {
		rows[i] = models.WorkLogModel{ID: uuidOf(e.ID), CompanyID: uuidOf(companyID), ContractorID: uuidOf(e.ContractorID),
			ProjectSiteID: uuidOf(ts.ProjectSiteID), WorkDate: e.Date, Days: e.Days, OtHours: e.OtHours, Note: e.Note,
			CreatedBy: uuidOf(by), CreatedAt: now}
	}
	err = tx.CreateInBatches(rows, 500).Error
	if database.UniqueConstraint(err) == "uq_hr_work_logs_day" {
		return domain.ErrOtherProjectSameDay
	}
	return err
}

func (r *WorkLogRepository) Rows(ctx context.Context, companyID vo.CompanyID, from, to time.Time) ([]services.WorkRow, error) {
	var rows []models.WorkLogModel
	err := database.Conn(ctx, r.db).Select("contractor_id, project_site_id, work_date, days, ot_hours").
		Where("company_id = ? AND work_date BETWEEN ? AND ?", uuidOf(companyID), from, to).Find(&rows).Error
	out := make([]services.WorkRow, len(rows))
	for i, m := range rows {
		out[i] = services.WorkRow{ContractorID: vo.ContractorID(m.ContractorID), ProjectSiteID: vo.ProjectSiteID(m.ProjectSiteID),
			Date: dateOnly(m.WorkDate), Days: m.Days, OtHours: m.OtHours}
	}
	return out, err
}

// ---------- งานเหมา ----------

type JobRepository struct{ db *gorm.DB }

func NewJobRepository(db *gorm.DB) *JobRepository { return &JobRepository{db: db} }

func (r *JobRepository) Create(ctx context.Context, j *entities.Job) error {
	m := gp.JobToModel(j)
	now := time.Now().UTC()
	m.CreatedAt, m.UpdatedAt = now, now
	return database.Conn(ctx, r.db).Create(&m).Error
}

func (r *JobRepository) Update(ctx context.Context, j *entities.Job) error {
	m := gp.JobToModel(j)
	return database.Conn(ctx, r.db).Model(&models.JobModel{}).Where("id = ? AND company_id = ?", m.ID, m.CompanyID).
		Updates(map[string]any{"contractor_id": m.ContractorID, "project_site_id": m.ProjectSiteID, "work_date": m.WorkDate,
			"description": m.Description, "quantity": m.Quantity, "unit": m.Unit, "unit_price": m.UnitPrice, "amount": m.Amount,
			"updated_at": time.Now().UTC()}).Error
}

func (r *JobRepository) Delete(ctx context.Context, companyID vo.CompanyID, id vo.JobID) error {
	return database.Conn(ctx, r.db).Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Delete(&models.JobModel{}).Error
}

func (r *JobRepository) FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.JobID) (*entities.Job, error) {
	var m models.JobModel
	err := database.Conn(ctx, r.db).Clauses(forUpdate).Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Take(&m).Error
	if database.IsNotFound(err) {
		return nil, domain.ErrJobNotFound
	}
	if err != nil {
		return nil, err
	}
	return gp.JobToEntity(m), nil
}

const jobColumns = `j.id, j.contractor_id, c.code AS contractor_code, c.name AS contractor_name, j.project_site_id, j.work_date,
	j.description, j.quantity, j.unit, j.unit_price, j.amount, j.created_at, j.updated_at`

type jobRow struct {
	ID             uuid.UUID
	ContractorID   uuid.UUID
	ContractorCode string
	ContractorName string
	ProjectSiteID  uuid.UUID
	WorkDate       time.Time
	Description    string
	Quantity       decimal.Decimal
	Unit           string
	UnitPrice      decimal.Decimal
	Amount         decimal.Decimal
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Total          int64
}

func (x jobRow) dto() dto.Job {
	return dto.Job{ID: x.ID.String(), Contractor: dto.Ref{ID: x.ContractorID.String(), Code: x.ContractorCode, Name: x.ContractorName},
		Project: dto.Ref{ID: x.ProjectSiteID.String()}, Date: dateOnly(x.WorkDate), Description: x.Description, Quantity: x.Quantity,
		Unit: x.Unit, UnitPrice: x.UnitPrice, Amount: x.Amount, CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt}
}

func (r *JobRepository) jobs(ctx context.Context, companyID vo.CompanyID) *gorm.DB {
	return database.Conn(ctx, r.db).Table("hr_jobs AS j").Joins("JOIN hr_contractors c ON c.id = j.contractor_id").
		Where("j.company_id = ?", uuidOf(companyID))
}

func (r *JobRepository) Get(ctx context.Context, companyID vo.CompanyID, id vo.JobID) (dto.Job, error) {
	var row jobRow
	err := r.jobs(ctx, companyID).Select(jobColumns).Where("j.id = ?", uuidOf(id)).Take(&row).Error
	if database.IsNotFound(err) {
		return dto.Job{}, domain.ErrJobNotFound
	}
	return row.dto(), err
}

var jobSort = map[string]string{"date": "j.work_date", "amount": "j.amount", "created_at": "j.created_at"}

func (r *JobRepository) List(ctx context.Context, companyID vo.CompanyID, f dto.JobFilter) (listing.Result[dto.Job], error) {
	order, err := database.OrderBy(f.Sort, jobSort, "j.id")
	if err != nil {
		return listing.Result[dto.Job]{}, err
	}
	base := func() *gorm.DB {
		q := search(r.jobs(ctx, companyID), f.Search, "j.description", "c.code", "c.name")
		if f.ContractorID != nil {
			q = q.Where("j.contractor_id = ?", uuidOf(*f.ContractorID))
		}
		if f.ProjectSiteID != nil {
			q = q.Where("j.project_site_id = ?", uuidOf(*f.ProjectSiteID))
		}
		if f.From != nil {
			q = q.Where("j.work_date >= ?", *f.From)
		}
		if f.To != nil {
			q = q.Where("j.work_date <= ?", *f.To)
		}
		return q
	}
	rows, total, err := database.FetchPage(base, jobColumns, order, f.Page, func(x jobRow) int64 { return x.Total })
	if err != nil {
		return listing.Result[dto.Job]{}, err
	}
	return toResult(rows, total, f.Page, jobRow.dto), nil
}

func (r *JobRepository) Rows(ctx context.Context, companyID vo.CompanyID, from, to time.Time) ([]services.JobRow, error) {
	var rows []models.JobModel
	err := database.Conn(ctx, r.db).Select("contractor_id, project_site_id, amount").
		Where("company_id = ? AND work_date BETWEEN ? AND ?", uuidOf(companyID), from, to).Order("work_date, id").Find(&rows).Error
	out := make([]services.JobRow, len(rows))
	for i, m := range rows {
		out[i] = services.JobRow{ContractorID: vo.ContractorID(m.ContractorID), ProjectSiteID: vo.ProjectSiteID(m.ProjectSiteID), Amount: m.Amount}
	}
	return out, err
}

// ---------- ประเภทเงินบวก / หัก ----------

type AdjustmentTypeRepository struct{ db *gorm.DB }

func NewAdjustmentTypeRepository(db *gorm.DB) *AdjustmentTypeRepository {
	return &AdjustmentTypeRepository{db: db}
}

func adjustmentError(err error) error {
	if database.UniqueConstraint(err) == "uq_hr_adjustment_types_code" {
		return domain.ErrCodeExists
	}
	return err
}

func (r *AdjustmentTypeRepository) Create(ctx context.Context, t *entities.AdjustmentType) error {
	m := gp.AdjustmentTypeToModel(t)
	now := time.Now().UTC()
	m.CreatedAt, m.UpdatedAt = now, now
	return adjustmentError(database.Conn(ctx, r.db).Create(&m).Error)
}

func (r *AdjustmentTypeRepository) Update(ctx context.Context, t *entities.AdjustmentType) error {
	m := gp.AdjustmentTypeToModel(t)
	err := database.Conn(ctx, r.db).Model(&models.AdjustmentTypeModel{}).Where("id = ? AND company_id = ?", m.ID, m.CompanyID).
		Updates(map[string]any{"code": m.Code, "name": m.Name, "kind": m.Kind, "account_id": m.AccountID, "status": m.Status,
			"updated_at": time.Now().UTC()}).Error
	return adjustmentError(err)
}

func (r *AdjustmentTypeRepository) Delete(ctx context.Context, companyID vo.CompanyID, id vo.AdjustmentTypeID) error {
	res := database.Conn(ctx, r.db).Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Delete(&models.AdjustmentTypeModel{})
	if database.IsForeignKeyViolation(res.Error) {
		return domain.ErrAdjustmentTypeInUse
	}
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return wrapID(domain.ErrAdjustmentTypeNotFound, id)
	}
	return nil
}

func (r *AdjustmentTypeRepository) FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.AdjustmentTypeID) (*entities.AdjustmentType, error) {
	var m models.AdjustmentTypeModel
	err := database.Conn(ctx, r.db).Clauses(forUpdate).Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Take(&m).Error
	if database.IsNotFound(err) {
		return nil, wrapID(domain.ErrAdjustmentTypeNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	return entities.RehydrateAdjustmentType(gp.AdjustmentTypeState(m)), nil
}

func (r *AdjustmentTypeRepository) States(ctx context.Context, companyID vo.CompanyID, ids []vo.AdjustmentTypeID) (map[vo.AdjustmentTypeID]entities.AdjustmentTypeState, error) {
	out := make(map[vo.AdjustmentTypeID]entities.AdjustmentTypeState, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []models.AdjustmentTypeModel
	if err := database.Conn(ctx, r.db).Where("company_id = ? AND id IN ?", uuidOf(companyID), uuids(ids)).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, m := range rows {
		out[vo.AdjustmentTypeID(m.ID)] = gp.AdjustmentTypeState(m)
	}
	return out, nil
}

type adjustmentTypeRow struct {
	ID        uuid.UUID
	Code      string
	Name      string
	Kind      string
	AccountID uuid.UUID
	Status    string
	Total     int64
}

func (x adjustmentTypeRow) dto() dto.AdjustmentType {
	return dto.AdjustmentType{ID: x.ID.String(), Code: x.Code, Name: x.Name, Kind: vo.AdjustmentKind(x.Kind),
		Account: dto.Ref{ID: x.AccountID.String()}, Status: vo.Status(x.Status)}
}

const adjustmentTypeColumns = "t.id, t.code, t.name, t.kind, t.account_id, t.status"

func (r *AdjustmentTypeRepository) Get(ctx context.Context, companyID vo.CompanyID, id vo.AdjustmentTypeID) (dto.AdjustmentType, error) {
	var row adjustmentTypeRow
	err := database.Conn(ctx, r.db).Table("hr_adjustment_types AS t").Select(adjustmentTypeColumns).
		Where("t.id = ? AND t.company_id = ?", uuidOf(id), uuidOf(companyID)).Take(&row).Error
	if database.IsNotFound(err) {
		return dto.AdjustmentType{}, wrapID(domain.ErrAdjustmentTypeNotFound, id)
	}
	return row.dto(), err
}

var adjustmentTypeSort = map[string]string{"code": "t.code", "name": "t.name"}

func (r *AdjustmentTypeRepository) List(ctx context.Context, companyID vo.CompanyID, f dto.AdjustmentTypeFilter) (listing.Result[dto.AdjustmentType], error) {
	order, err := database.OrderBy(f.Sort, adjustmentTypeSort, "t.id")
	if err != nil {
		return listing.Result[dto.AdjustmentType]{}, err
	}
	base := func() *gorm.DB {
		q := database.Conn(ctx, r.db).Table("hr_adjustment_types AS t").Where("t.company_id = ?", uuidOf(companyID))
		q = search(q, f.Search, "t.code", "t.name")
		if len(f.Kind) > 0 {
			q = q.Where("t.kind IN ?", strs(f.Kind))
		}
		if len(f.Status) > 0 {
			q = q.Where("t.status IN ?", strs(f.Status))
		}
		return q
	}
	rows, total, err := database.FetchPage(base, adjustmentTypeColumns, order, f.Page, func(x adjustmentTypeRow) int64 { return x.Total })
	if err != nil {
		return listing.Result[dto.AdjustmentType]{}, err
	}
	return toResult(rows, total, f.Page, adjustmentTypeRow.dto), nil
}

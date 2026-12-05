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

type dayRow struct {
	ContractorID  uuid.UUID
	Code          string
	Name          string
	Status        string
	Kind          *string
	ProjectSiteID *uuid.UUID
	Days          *decimal.Decimal
	OtHours       *decimal.Decimal
	Note          *string
}

func entry(kind string, project *uuid.UUID, days, ot decimal.Decimal, note string) dto.DayEntry {
	e := dto.DayEntry{Kind: vo.WorkKind(kind), Days: days, OtHours: ot, Note: note}
	if project != nil {
		e.Project = &dto.Ref{ID: project.String()}
	}
	return e
}

// DaySheet — query เดียว: ผู้รับเหมา LEFT JOIN ลงงานของวันนั้น (คนที่ใช้งานอยู่ + คนที่มีรายการ) เรียงตามรหัส
func (r *WorkLogRepository) DaySheet(ctx context.Context, companyID vo.CompanyID, date time.Time) ([]dto.DayRow, error) {
	var rows []dayRow
	err := database.Conn(ctx, r.db).Table("hr_contractors AS c").
		Select("c.id AS contractor_id, c.code, c.name, c.status, w.kind, w.project_site_id, w.days, w.ot_hours, w.note").
		Joins("LEFT JOIN hr_work_logs w ON w.contractor_id = c.id AND w.company_id = c.company_id AND w.work_date = ?", date).
		Where("c.company_id = ? AND (c.status = ? OR w.id IS NOT NULL)", uuidOf(companyID), string(vo.StatusActive)).
		Order("c.code").Scan(&rows).Error
	out := make([]dto.DayRow, len(rows))
	for i, x := range rows {
		out[i] = dto.DayRow{Contractor: dto.Ref{ID: x.ContractorID.String(), Code: x.Code, Name: x.Name}, Status: vo.Status(x.Status)}
		if x.Kind != nil {
			e := entry(*x.Kind, x.ProjectSiteID, *x.Days, *x.OtHours, *x.Note)
			out[i].Entry = &e
		}
	}
	return out, err
}

// Replace — DELETE ทั้งวัน + INSERT เป็นชุด (500 แถว / statement) ใน transaction ของ use case
func (r *WorkLogRepository) Replace(ctx context.Context, companyID vo.CompanyID, sheet *entities.DaySheet, by vo.UserID) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	if err := tx.Where("company_id = ? AND work_date = ?", uuidOf(companyID), sheet.Date).Delete(&models.WorkLogModel{}).Error; err != nil {
		return err
	}
	if len(sheet.Entries) == 0 {
		return nil
	}
	now := time.Now().UTC()
	rows := make([]models.WorkLogModel, len(sheet.Entries))
	for i, e := range sheet.Entries {
		rows[i] = models.WorkLogModel{ID: uuidOf(e.ID), CompanyID: uuidOf(companyID), ContractorID: uuidOf(e.ContractorID), Kind: string(e.Kind),
			WorkDate: sheet.Date, Days: e.Days, OtHours: e.OtHours, Note: e.Note, CreatedBy: uuidOf(by), CreatedAt: now}
		if e.ProjectSiteID != nil {
			p := uuidOf(*e.ProjectSiteID)
			rows[i].ProjectSiteID = &p
		}
	}
	err = tx.CreateInBatches(rows, 500).Error
	if database.UniqueConstraint(err) == "uq_hr_work_logs_day" {
		return domain.ErrDuplicateContractorIn
	}
	return err
}

// Calendar — query เดียว: ลงงานในช่วง JOIN ผู้รับเหมา (ใช้ idx_hr_work_logs_date / _project) เรียงตามรหัส + วันที่
func (r *WorkLogRepository) Calendar(ctx context.Context, companyID vo.CompanyID, q dto.CalendarQuery) ([]dto.CalendarRow, error) {
	type row struct {
		ContractorID  uuid.UUID
		Code, Name    string
		WorkDate      time.Time
		Kind          string
		ProjectSiteID *uuid.UUID
		Days, OtHours decimal.Decimal
		Note          string
	}
	db := database.Conn(ctx, r.db).Table("hr_work_logs AS w").
		Select("w.contractor_id, c.code, c.name, w.work_date, w.kind, w.project_site_id, w.days, w.ot_hours, w.note").
		Joins("JOIN hr_contractors c ON c.id = w.contractor_id").
		Where("w.company_id = ? AND w.work_date BETWEEN ? AND ?", uuidOf(companyID), q.From, q.To)
	if q.ProjectSiteID != nil {
		db = db.Where("w.project_site_id = ?", uuidOf(*q.ProjectSiteID))
	}
	if q.ContractorID != nil {
		db = db.Where("w.contractor_id = ?", uuidOf(*q.ContractorID))
	}
	var rows []row
	if err := db.Order("c.code, w.work_date").Scan(&rows).Error; err != nil {
		return nil, err
	}
	var out []dto.CalendarRow
	for _, x := range rows {
		if len(out) == 0 || out[len(out)-1].Contractor.ID != x.ContractorID.String() {
			out = append(out, dto.CalendarRow{Contractor: dto.Ref{ID: x.ContractorID.String(), Code: x.Code, Name: x.Name}})
		}
		last := &out[len(out)-1]
		last.Days = append(last.Days, dto.CalendarDay{Date: dateOnly(x.WorkDate), DayEntry: entry(x.Kind, x.ProjectSiteID, x.Days, x.OtHours, x.Note)})
	}
	return out, nil
}

// Rows — เฉพาะวันทำงาน (ลา / ขาดไม่ได้ค่าแรง)
func (r *WorkLogRepository) Rows(ctx context.Context, companyID vo.CompanyID, from, to time.Time) ([]services.WorkRow, error) {
	var rows []models.WorkLogModel
	err := database.Conn(ctx, r.db).Select("contractor_id, project_site_id, work_date, days, ot_hours").
		Where("company_id = ? AND kind = ? AND work_date BETWEEN ? AND ?", uuidOf(companyID), string(vo.WorkDay), from, to).Find(&rows).Error
	out := make([]services.WorkRow, len(rows))
	for i, m := range rows {
		out[i] = services.WorkRow{ContractorID: vo.ContractorID(m.ContractorID), ProjectSiteID: vo.ProjectSiteID(*m.ProjectSiteID),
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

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
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	gp "apexis/backend/internal/modules/hr/infrastructure/persistence/gorm"
	"apexis/backend/internal/modules/hr/infrastructure/persistence/gorm/models"
	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/listing"
)

var (
	_ ports.LeaveTypeRepository  = (*LeaveTypeRepository)(nil)
	_ ports.LeaveRepository      = (*LeaveRepository)(nil)
	_ ports.TimeRepository       = (*TimeRepository)(nil)
	_ ports.IncomeTypeRepository = (*IncomeTypeRepository)(nil)
)

// employeeName: คำนำหน้า + ชื่อ + นามสกุล (ตรงกับ EmployeeState.FullName)
const employeeName = "e.title || e.first_name || ' ' || e.last_name"

// ---------- ประเภทลา ----------

type LeaveTypeRepository struct{ db *gorm.DB }

func NewLeaveTypeRepository(db *gorm.DB) *LeaveTypeRepository { return &LeaveTypeRepository{db: db} }

func codeError(err error, index string) error {
	if database.UniqueConstraint(err) == index {
		return domain.ErrCodeExists
	}
	return err
}

func (r *LeaveTypeRepository) Create(ctx context.Context, t entities.LeaveTypeState) error {
	m := gp.LeaveTypeToModel(t)
	return codeError(database.Conn(ctx, r.db).Create(&m).Error, "uq_hr_leave_types_code")
}

func (r *LeaveTypeRepository) Update(ctx context.Context, t entities.LeaveTypeState) error {
	m := gp.LeaveTypeToModel(t)
	err := database.Conn(ctx, r.db).Model(&models.LeaveTypeModel{}).Where("id = ? AND company_id = ?", m.ID, m.CompanyID).
		Updates(map[string]any{"code": m.Code, "name": m.Name, "paid": m.Paid, "quota": m.Quota, "status": m.Status}).Error
	return codeError(err, "uq_hr_leave_types_code")
}

func (r *LeaveTypeRepository) Delete(ctx context.Context, companyID vo.CompanyID, id vo.LeaveTypeID) error {
	res := database.Conn(ctx, r.db).Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Delete(&models.LeaveTypeModel{})
	if database.IsForeignKeyViolation(res.Error) {
		return domain.ErrLeaveTypeInUse
	}
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return wrapID(domain.ErrLeaveTypeNotFound, id)
	}
	return nil
}

func (r *LeaveTypeRepository) Find(ctx context.Context, companyID vo.CompanyID, id vo.LeaveTypeID) (entities.LeaveTypeState, error) {
	var m models.LeaveTypeModel
	err := database.Conn(ctx, r.db).Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Take(&m).Error
	if database.IsNotFound(err) {
		return entities.LeaveTypeState{}, wrapID(domain.ErrLeaveTypeNotFound, id)
	}
	return gp.LeaveTypeState(m), err
}

func (r *LeaveTypeRepository) All(ctx context.Context, companyID vo.CompanyID) ([]entities.LeaveTypeState, error) {
	var rows []models.LeaveTypeModel
	err := database.Conn(ctx, r.db).Where("company_id = ?", uuidOf(companyID)).Order("code").Find(&rows).Error
	out := make([]entities.LeaveTypeState, len(rows))
	for i, m := range rows {
		out[i] = gp.LeaveTypeState(m)
	}
	return out, err
}

// ---------- การลา ----------

type LeaveRepository struct{ db *gorm.DB }

func NewLeaveRepository(db *gorm.DB) *LeaveRepository { return &LeaveRepository{db: db} }

func (r *LeaveRepository) Create(ctx context.Context, l entities.LeaveState) error {
	m := gp.LeaveToModel(l)
	m.CreatedAt = time.Now().UTC()
	return database.Conn(ctx, r.db).Create(&m).Error
}

func (r *LeaveRepository) Update(ctx context.Context, l entities.LeaveState) error {
	m := gp.LeaveToModel(l)
	return database.Conn(ctx, r.db).Model(&models.LeaveModel{}).Where("id = ? AND company_id = ?", m.ID, m.CompanyID).
		Updates(map[string]any{"employee_id": m.EmployeeID, "type_id": m.TypeID, "from_date": m.FromDate, "to_date": m.ToDate, "days": m.Days,
			"note": m.Note, "cancelled_at": m.CancelledAt}).Error
}

func (r *LeaveRepository) FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.LeaveID) (entities.LeaveState, error) {
	var m models.LeaveModel
	err := database.Conn(ctx, r.db).Clauses(forUpdate).Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Take(&m).Error
	if database.IsNotFound(err) {
		return entities.LeaveState{}, wrapID(domain.ErrLeaveNotFound, id)
	}
	return gp.LeaveState(m), err
}

func (r *LeaveRepository) Overlaps(ctx context.Context, companyID vo.CompanyID, employeeID vo.EmployeeID, from, to time.Time, except *vo.LeaveID) (bool, error) {
	q := database.Conn(ctx, r.db).Model(&models.LeaveModel{}).
		Where("company_id = ? AND employee_id = ? AND cancelled_at IS NULL AND from_date <= ? AND to_date >= ?", uuidOf(companyID), uuidOf(employeeID), to, from)
	if except != nil {
		q = q.Where("id <> ?", uuidOf(*except))
	}
	var n int64
	err := q.Count(&n).Error
	return n > 0, err
}

func (r *LeaveRepository) InYear(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, year int, upTo time.Time) ([]entities.LeaveState, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	var rows []models.LeaveModel
	err := database.Conn(ctx, r.db).
		Where("company_id = ? AND employee_id IN ? AND cancelled_at IS NULL AND from_date >= ? AND from_date < ? AND from_date <= ?",
			uuidOf(companyID), uuids(ids), start, start.AddDate(1, 0, 0), upTo).
		Order("from_date, created_at").Find(&rows).Error
	out := make([]entities.LeaveState, len(rows))
	for i, m := range rows {
		out[i] = gp.LeaveState(m)
	}
	return out, err
}

func (r *LeaveRepository) OnDate(ctx context.Context, companyID vo.CompanyID, date time.Time) (map[vo.EmployeeID]vo.LeaveTypeID, error) {
	var rows []models.LeaveModel
	err := database.Conn(ctx, r.db).Select("employee_id, type_id").
		Where("company_id = ? AND cancelled_at IS NULL AND from_date <= ? AND to_date >= ?", uuidOf(companyID), date, date).Find(&rows).Error
	out := make(map[vo.EmployeeID]vo.LeaveTypeID, len(rows))
	for _, m := range rows {
		out[vo.EmployeeID(m.EmployeeID)] = vo.LeaveTypeID(m.TypeID)
	}
	return out, err
}

// leaveColumns: พนักงาน / ประเภท JOIN + ล็อกจากใบเงินเดือนที่อนุมัติแล้วในงวดที่คาบเกี่ยว (EXISTS ใช้ uq_hr_payroll_slips_employee)
const leaveColumns = `l.id, l.employee_id, e.code AS employee_code, ` + employeeName + ` AS employee_name, l.type_id, t.code AS type_code,
	t.name AS type_name, t.paid, l.from_date, l.to_date, l.days, l.note, l.cancelled_at, l.created_at,
	EXISTS (SELECT 1 FROM hr_payroll_slips ps JOIN hr_payroll_runs pr ON pr.id = ps.run_id
	        WHERE ps.employee_id = l.employee_id AND pr.status = 'approved' AND pr.period_start <= l.to_date AND pr.period_end >= l.from_date) AS locked`

type leaveRow struct {
	ID           uuid.UUID
	EmployeeID   uuid.UUID
	EmployeeCode string
	EmployeeName string
	TypeID       uuid.UUID
	TypeCode     string
	TypeName     string
	Paid         bool
	FromDate     time.Time
	ToDate       time.Time
	Days         decimal.Decimal
	Note         string
	CancelledAt  *time.Time
	CreatedAt    time.Time
	Locked       bool
	Total        int64
}

func (x leaveRow) dto() dto.Leave {
	status := vo.AdvanceActive
	if x.CancelledAt != nil {
		status = vo.AdvanceCancelled
	}
	return dto.Leave{ID: x.ID.String(), Employee: dto.Ref{ID: x.EmployeeID.String(), Code: x.EmployeeCode, Name: x.EmployeeName},
		Type: dto.Ref{ID: x.TypeID.String(), Code: x.TypeCode, Name: x.TypeName}, Paid: x.Paid, From: dateOnly(x.FromDate), To: dateOnly(x.ToDate),
		Days: x.Days, Note: x.Note, Status: status, Locked: x.Locked, CreatedAt: x.CreatedAt}
}

func (r *LeaveRepository) base(ctx context.Context, companyID vo.CompanyID) *gorm.DB {
	return database.Conn(ctx, r.db).Table("hr_leaves AS l").Joins("JOIN hr_employees e ON e.id = l.employee_id").
		Joins("JOIN hr_leave_types t ON t.id = l.type_id").Where("l.company_id = ?", uuidOf(companyID))
}

func (r *LeaveRepository) Get(ctx context.Context, companyID vo.CompanyID, id vo.LeaveID) (dto.Leave, error) {
	var row leaveRow
	err := r.base(ctx, companyID).Select(leaveColumns).Where("l.id = ?", uuidOf(id)).Take(&row).Error
	if database.IsNotFound(err) {
		return dto.Leave{}, wrapID(domain.ErrLeaveNotFound, id)
	}
	return row.dto(), err
}

var leaveSort = map[string]string{"from": "l.from_date", "created_at": "l.created_at"}

func (r *LeaveRepository) List(ctx context.Context, companyID vo.CompanyID, f dto.LeaveFilter) (listing.Result[dto.Leave], error) {
	order, err := database.OrderBy(f.Sort, leaveSort, "l.id")
	if err != nil {
		return listing.Result[dto.Leave]{}, err
	}
	base := func() *gorm.DB {
		q := search(r.base(ctx, companyID), f.Search, "e.code", "e.first_name", "e.last_name", "l.note")
		if f.EmployeeID != nil {
			q = q.Where("l.employee_id = ?", uuidOf(*f.EmployeeID))
		}
		if f.TypeID != nil {
			q = q.Where("l.type_id = ?", uuidOf(*f.TypeID))
		}
		if f.From != nil {
			q = q.Where("l.to_date >= ?", *f.From)
		}
		if f.To != nil {
			q = q.Where("l.from_date <= ?", *f.To)
		}
		if len(f.Status) == 1 {
			if f.Status[0] == vo.AdvanceCancelled {
				q = q.Where("l.cancelled_at IS NOT NULL")
			} else {
				q = q.Where("l.cancelled_at IS NULL")
			}
		}
		return q
	}
	rows, total, err := database.FetchPage(base, leaveColumns, order, f.Page, func(x leaveRow) int64 { return x.Total })
	if err != nil {
		return listing.Result[dto.Leave]{}, err
	}
	return toResult(rows, total, f.Page, leaveRow.dto), nil
}

// ---------- ลงเวลา ----------

type TimeRepository struct{ db *gorm.DB }

func NewTimeRepository(db *gorm.DB) *TimeRepository { return &TimeRepository{db: db} }

func (r *TimeRepository) OnDate(ctx context.Context, companyID vo.CompanyID, date time.Time) (map[vo.EmployeeID]entities.TimeRecord, error) {
	var rows []models.TimeRecordModel
	err := database.Conn(ctx, r.db).Where("company_id = ? AND work_date = ?", uuidOf(companyID), date).Find(&rows).Error
	out := make(map[vo.EmployeeID]entities.TimeRecord, len(rows))
	for _, m := range rows {
		out[vo.EmployeeID(m.EmployeeID)] = gp.TimeRecordToEntity(m)
	}
	return out, err
}

// Replace — DELETE ทั้งวัน + INSERT ชุดใหม่ (transaction ของ use case)
func (r *TimeRepository) Replace(ctx context.Context, companyID vo.CompanyID, sheet *entities.TimeSheet, by vo.UserID) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	if err := tx.Where("company_id = ? AND work_date = ?", uuidOf(companyID), sheet.Date).Delete(&models.TimeRecordModel{}).Error; err != nil {
		return err
	}
	if len(sheet.Entries) == 0 {
		return nil
	}
	now := time.Now().UTC()
	rows := make([]models.TimeRecordModel, len(sheet.Entries))
	for i, e := range sheet.Entries {
		rows[i] = gp.TimeRecordToModel(companyID, e, by)
		rows[i].CreatedAt = now
	}
	return tx.CreateInBatches(rows, 500).Error
}

func (r *TimeRepository) InRange(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, from, to time.Time) ([]entities.TimeRecord, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []models.TimeRecordModel
	err := database.Conn(ctx, r.db).Select("id, employee_id, work_date, check_in, check_out, late_minutes, ot_hours, ot_multiplier, note").
		Where("company_id = ? AND employee_id IN ? AND work_date BETWEEN ? AND ?", uuidOf(companyID), uuids(ids), from, to).
		Order("work_date").Find(&rows).Error
	out := make([]entities.TimeRecord, len(rows))
	for i, m := range rows {
		out[i] = gp.TimeRecordToEntity(m)
	}
	return out, err
}

// ---------- ประเภทเงินได้ / เงินหัก ----------

type IncomeTypeRepository struct{ db *gorm.DB }

func NewIncomeTypeRepository(db *gorm.DB) *IncomeTypeRepository { return &IncomeTypeRepository{db: db} }

func (r *IncomeTypeRepository) Create(ctx context.Context, t entities.IncomeTypeState) error {
	m := gp.IncomeTypeToModel(t)
	return codeError(database.Conn(ctx, r.db).Create(&m).Error, "uq_hr_income_types_code")
}

func (r *IncomeTypeRepository) Update(ctx context.Context, t entities.IncomeTypeState) error {
	m := gp.IncomeTypeToModel(t)
	err := database.Conn(ctx, r.db).Model(&models.IncomeTypeModel{}).Where("id = ? AND company_id = ?", m.ID, m.CompanyID).
		Updates(map[string]any{"code": m.Code, "name": m.Name, "kind": m.Kind, "taxable": m.Taxable, "sso": m.SSO, "irregular": m.Irregular,
			"account_id": m.AccountID, "status": m.Status}).Error
	return codeError(err, "uq_hr_income_types_code")
}

func (r *IncomeTypeRepository) Delete(ctx context.Context, companyID vo.CompanyID, id vo.IncomeTypeID) error {
	res := database.Conn(ctx, r.db).Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Delete(&models.IncomeTypeModel{})
	if database.IsForeignKeyViolation(res.Error) {
		return domain.ErrIncomeTypeInUse
	}
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return wrapID(domain.ErrIncomeTypeNotFound, id)
	}
	return nil
}

func (r *IncomeTypeRepository) Find(ctx context.Context, companyID vo.CompanyID, id vo.IncomeTypeID) (entities.IncomeTypeState, error) {
	var m models.IncomeTypeModel
	err := database.Conn(ctx, r.db).Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Take(&m).Error
	if database.IsNotFound(err) {
		return entities.IncomeTypeState{}, wrapID(domain.ErrIncomeTypeNotFound, id)
	}
	return gp.IncomeTypeState(m), err
}

func (r *IncomeTypeRepository) States(ctx context.Context, companyID vo.CompanyID, ids []vo.IncomeTypeID) (map[vo.IncomeTypeID]entities.IncomeTypeState, error) {
	out := make(map[vo.IncomeTypeID]entities.IncomeTypeState, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []models.IncomeTypeModel
	err := database.Conn(ctx, r.db).Where("company_id = ? AND id IN ?", uuidOf(companyID), uuids(ids)).Find(&rows).Error
	for _, m := range rows {
		out[vo.IncomeTypeID(m.ID)] = gp.IncomeTypeState(m)
	}
	return out, err
}

func (r *IncomeTypeRepository) All(ctx context.Context, companyID vo.CompanyID) ([]entities.IncomeTypeState, error) {
	var rows []models.IncomeTypeModel
	err := database.Conn(ctx, r.db).Where("company_id = ?", uuidOf(companyID)).Order("kind, code").Find(&rows).Error
	out := make([]entities.IncomeTypeState, len(rows))
	for i, m := range rows {
		out[i] = gp.IncomeTypeState(m)
	}
	return out, err
}

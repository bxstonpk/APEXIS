package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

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
	_ ports.PayrollSettingsRepository = (*PayrollSettingsRepository)(nil)
	_ ports.EmployeeRepository        = (*EmployeeRepository)(nil)
	_ ports.SalaryRepository          = (*SalaryRepository)(nil)
	_ ports.AllowanceRepository       = (*AllowanceRepository)(nil)
)

// ---------- ค่าตั้งเงินเดือน ----------

type PayrollSettingsRepository struct{ db *gorm.DB }

func NewPayrollSettingsRepository(db *gorm.DB) *PayrollSettingsRepository {
	return &PayrollSettingsRepository{db: db}
}

func (r *PayrollSettingsRepository) Get(ctx context.Context, companyID vo.CompanyID) (entities.PayrollSettings, bool, error) {
	var m models.PayrollSettingsModel
	err := database.Conn(ctx, r.db).Where("company_id = ?", uuidOf(companyID)).Take(&m).Error
	if database.IsNotFound(err) {
		return entities.PayrollSettings{}, false, nil
	}
	if err != nil {
		return entities.PayrollSettings{}, false, err
	}
	return gp.PayrollSettingsToEntity(m), true, nil
}

// Save — UPSERT statement เดียว
func (r *PayrollSettingsRepository) Save(ctx context.Context, companyID vo.CompanyID, s entities.PayrollSettings) error {
	m := gp.PayrollSettingsToModel(companyID, s)
	m.UpdatedAt = time.Now().UTC()
	return database.Conn(ctx, r.db).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "company_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"salary_account_id", "ot_account_id", "sso_expense_account_id", "sso_payable_account_id",
			"tax_payable_account_id", "pf_expense_account_id", "pf_payable_account_id", "loan_account_id", "salary_payable_account_id",
			"sso_rate", "sso_floor", "sso_ceiling", "sso_account_no", "sso_branch_no", "work_start", "late_deduction", "updated_at"}),
	}).Create(&m).Error
}

// Unprovisioned — query เดียว: บริษัทที่มีค่าตั้ง HR แล้วแต่ยังไม่มีค่าตั้งเงินเดือน
func (r *PayrollSettingsRepository) Unprovisioned(ctx context.Context) ([]ports.UnprovisionedCompany, error) {
	var ids []uuid.UUID
	err := database.Conn(ctx, r.db).Table("hr_settings AS s").
		Where("NOT EXISTS (SELECT 1 FROM hr_payroll_settings p WHERE p.company_id = s.company_id)").Order("s.company_id").Pluck("s.company_id", &ids).Error
	out := make([]ports.UnprovisionedCompany, len(ids))
	for i, id := range ids {
		out[i] = ports.UnprovisionedCompany{CompanyID: vo.CompanyID(id)}
	}
	return out, err
}

// ---------- พนักงาน ----------

type EmployeeRepository struct{ db *gorm.DB }

func NewEmployeeRepository(db *gorm.DB) *EmployeeRepository { return &EmployeeRepository{db: db} }

func employeeError(err error) error {
	switch database.UniqueConstraint(err) {
	case "uq_hr_employees_code":
		return domain.ErrCodeExists
	case "uq_hr_employees_nid":
		return domain.ErrNationalIDExists
	}
	return err
}

func (r *EmployeeRepository) Create(ctx context.Context, e *entities.Employee) error {
	m := gp.EmployeeToModel(e)
	now := time.Now().UTC()
	m.CreatedAt, m.UpdatedAt = now, now
	return employeeError(database.Conn(ctx, r.db).Create(&m).Error)
}

func (r *EmployeeRepository) Update(ctx context.Context, e *entities.Employee) error {
	m := gp.EmployeeToModel(e)
	err := database.Conn(ctx, r.db).Model(&models.EmployeeModel{}).Where("id = ? AND company_id = ?", m.ID, m.CompanyID).
		Updates(map[string]any{"code": m.Code, "title": m.Title, "first_name": m.FirstName, "last_name": m.LastName, "national_id": m.NationalID,
			"address": m.Address, "phone": m.Phone, "department_id": m.DepartmentID, "position": m.Position, "start_date": m.StartDate,
			"end_date": m.EndDate, "schedule": m.Schedule, "sso_enrolled": m.SSOEnrolled, "pf_rate": m.PFRate, "pf_employer": m.PFEmployer,
			"bank_name": m.BankName, "bank_account_no": m.BankAccountNo, "bank_account_name": m.BankAccountName, "status": m.Status,
			"updated_at": time.Now().UTC()}).Error
	return employeeError(err)
}

func (r *EmployeeRepository) FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.EmployeeID) (*entities.Employee, error) {
	var m models.EmployeeModel
	err := database.Conn(ctx, r.db).Clauses(forUpdate).Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Take(&m).Error
	if database.IsNotFound(err) {
		return nil, wrapID(domain.ErrEmployeeNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	return gp.EmployeeToEntity(m), nil
}

func employeeStates(rows []models.EmployeeModel) []entities.EmployeeState {
	out := make([]entities.EmployeeState, len(rows))
	for i, m := range rows {
		out[i] = gp.EmployeeState(m)
	}
	return out
}

func (r *EmployeeRepository) States(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID) (map[vo.EmployeeID]entities.EmployeeState, error) {
	out := make(map[vo.EmployeeID]entities.EmployeeState, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []models.EmployeeModel
	if err := database.Conn(ctx, r.db).Where("company_id = ? AND id IN ?", uuidOf(companyID), uuids(ids)).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, s := range employeeStates(rows) {
		out[s.ID] = s
	}
	return out, nil
}

// InPeriod — query เดียว: ใช้งานอยู่ (หรือพ้นสภาพในช่วง) ตามรอบจ่าย, เข้างานไม่หลัง to, พ้นสภาพไม่ก่อน from
func (r *EmployeeRepository) InPeriod(ctx context.Context, companyID vo.CompanyID, schedule vo.PaySchedule, from, to time.Time) ([]entities.EmployeeState, error) {
	var rows []models.EmployeeModel
	err := database.Conn(ctx, r.db).
		Where("company_id = ? AND schedule = ? AND start_date <= ? AND (end_date IS NULL OR end_date >= ?)", uuidOf(companyID), string(schedule), to, from).
		Where("(status = ? OR end_date IS NOT NULL)", string(vo.StatusActive)).
		Order("code").Find(&rows).Error
	return employeeStates(rows), err
}

func (r *EmployeeRepository) Working(ctx context.Context, companyID vo.CompanyID, date time.Time, include []vo.EmployeeID) ([]entities.EmployeeState, error) {
	q := database.Conn(ctx, r.db).Where("company_id = ?", uuidOf(companyID))
	working := "(status = 'active' AND start_date <= ? AND (end_date IS NULL OR end_date >= ?))"
	if len(include) > 0 {
		q = q.Where("("+working+" OR id IN ?)", date, date, uuids(include))
	} else {
		q = q.Where(working, date, date)
	}
	var rows []models.EmployeeModel
	err := q.Order("code").Find(&rows).Error
	return employeeStates(rows), err
}

// employeeColumns: เงินเดือนปัจจุบันจาก sub-select ที่ใช้ uq_hr_salaries_date (ไม่ N+1)
const employeeColumns = `e.id, e.code, e.title, e.first_name, e.last_name, e.national_id, e.address, e.phone, e.department_id, e.position,
	e.start_date, e.end_date, e.schedule, e.sso_enrolled, e.pf_rate, e.pf_employer, e.bank_name, e.bank_account_no, e.bank_account_name,
	e.status, e.created_at, e.updated_at,
	(SELECT s.amount FROM hr_employee_salaries s WHERE s.employee_id = e.id AND s.effective_from <= CURRENT_DATE
	 ORDER BY s.effective_from DESC LIMIT 1) AS salary`

type employeeRow struct {
	models.EmployeeModel
	Salary *decimal.Decimal
	Total  int64
}

func (x employeeRow) dto() dto.Employee {
	s := gp.EmployeeState(x.EmployeeModel)
	out := dto.Employee{ID: x.ID.String(), Code: s.Code, Title: s.Title, FirstName: s.FirstName, LastName: s.LastName, NationalID: s.NationalID,
		Address: s.Address, Phone: s.Phone, Position: s.Position, StartDate: s.StartDate, EndDate: s.EndDate, Schedule: s.Schedule,
		SSOEnrolled: s.SSOEnrolled, PFRate: s.PFRate, PFEmployer: s.PFEmployer, Bank: s.Bank, Status: s.Status, Salary: x.Salary,
		CreatedAt: x.CreatedAt, UpdatedAt: x.UpdatedAt}
	if x.DepartmentID != nil {
		out.Department = &dto.Ref{ID: x.DepartmentID.String()}
	}
	return out
}

func (r *EmployeeRepository) Get(ctx context.Context, companyID vo.CompanyID, id vo.EmployeeID) (dto.Employee, error) {
	var row employeeRow
	err := database.Conn(ctx, r.db).Table("hr_employees AS e").Select(employeeColumns).
		Where("e.id = ? AND e.company_id = ?", uuidOf(id), uuidOf(companyID)).Take(&row).Error
	if database.IsNotFound(err) {
		return dto.Employee{}, wrapID(domain.ErrEmployeeNotFound, id)
	}
	return row.dto(), err
}

var employeeSort = map[string]string{"code": "e.code", "name": "e.first_name", "start_date": "e.start_date"}

func (r *EmployeeRepository) List(ctx context.Context, companyID vo.CompanyID, f dto.EmployeeFilter) (listing.Result[dto.Employee], error) {
	order, err := database.OrderBy(f.Sort, employeeSort, "e.id")
	if err != nil {
		return listing.Result[dto.Employee]{}, err
	}
	base := func() *gorm.DB {
		q := database.Conn(ctx, r.db).Table("hr_employees AS e").Where("e.company_id = ?", uuidOf(companyID))
		q = search(q, f.Search, "e.code", "e.first_name", "e.last_name", "e.national_id", "e.position", "e.phone")
		if len(f.Status) > 0 {
			q = q.Where("e.status IN ?", strs(f.Status))
		}
		if len(f.Schedule) > 0 {
			q = q.Where("e.schedule IN ?", strs(f.Schedule))
		}
		if f.DepartmentID != nil {
			q = q.Where("e.department_id = ?", uuidOf(*f.DepartmentID))
		}
		return q
	}
	rows, total, err := database.FetchPage(base, employeeColumns, order, f.Page, func(x employeeRow) int64 { return x.Total })
	if err != nil {
		return listing.Result[dto.Employee]{}, err
	}
	return toResult(rows, total, f.Page, employeeRow.dto), nil
}

// ---------- เงินเดือน ----------

type SalaryRepository struct{ db *gorm.DB }

func NewSalaryRepository(db *gorm.DB) *SalaryRepository { return &SalaryRepository{db: db} }

func salaryError(err error) error {
	if database.UniqueConstraint(err) == "uq_hr_salaries_date" {
		return domain.ErrSalaryExists
	}
	return err
}

func (r *SalaryRepository) Create(ctx context.Context, s entities.SalaryState) error {
	now := time.Now().UTC()
	m := models.SalaryModel{ID: uuidOf(s.ID), CompanyID: uuidOf(s.CompanyID), EmployeeID: uuidOf(s.EmployeeID), EffectiveFrom: s.EffectiveFrom,
		Amount: s.Amount, Note: s.Note, CreatedAt: now, UpdatedAt: now}
	return salaryError(database.Conn(ctx, r.db).Create(&m).Error)
}

func (r *SalaryRepository) Update(ctx context.Context, s entities.SalaryState) error {
	err := database.Conn(ctx, r.db).Model(&models.SalaryModel{}).
		Where("id = ? AND company_id = ? AND employee_id = ?", uuidOf(s.ID), uuidOf(s.CompanyID), uuidOf(s.EmployeeID)).
		Updates(map[string]any{"effective_from": s.EffectiveFrom, "amount": s.Amount, "note": s.Note, "updated_at": time.Now().UTC()}).Error
	return salaryError(err)
}

func (r *SalaryRepository) Delete(ctx context.Context, companyID vo.CompanyID, employeeID vo.EmployeeID, id vo.RateID) error {
	res := database.Conn(ctx, r.db).Where("id = ? AND company_id = ? AND employee_id = ?", uuidOf(id), uuidOf(companyID), uuidOf(employeeID)).
		Delete(&models.SalaryModel{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrRateNotFound
	}
	return nil
}

func (r *SalaryRepository) Find(ctx context.Context, companyID vo.CompanyID, employeeID vo.EmployeeID, id vo.RateID) (entities.SalaryState, error) {
	var m models.SalaryModel
	err := database.Conn(ctx, r.db).Clauses(forUpdate).
		Where("id = ? AND company_id = ? AND employee_id = ?", uuidOf(id), uuidOf(companyID), uuidOf(employeeID)).Take(&m).Error
	if database.IsNotFound(err) {
		return entities.SalaryState{}, domain.ErrRateNotFound
	}
	return entities.SalaryState{ID: vo.RateID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), EmployeeID: vo.EmployeeID(m.EmployeeID),
		EffectiveFrom: dateOnly(m.EffectiveFrom), Amount: m.Amount, Note: m.Note}, err
}

func (r *SalaryRepository) List(ctx context.Context, companyID vo.CompanyID, employeeID vo.EmployeeID) ([]dto.Salary, error) {
	var rows []models.SalaryModel
	err := database.Conn(ctx, r.db).Select("id, effective_from, amount, note").
		Where("company_id = ? AND employee_id = ?", uuidOf(companyID), uuidOf(employeeID)).Order("effective_from DESC").Find(&rows).Error
	out := make([]dto.Salary, len(rows))
	for i, m := range rows {
		out[i] = dto.Salary{ID: m.ID.String(), EffectiveFrom: dateOnly(m.EffectiveFrom), Amount: m.Amount, Note: m.Note}
	}
	return out, err
}

// At — query เดียว: DISTINCT ON (employee_id) เงินเดือนล่าสุดที่เริ่มใช้ไม่เกินวันที่
func (r *SalaryRepository) At(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, date time.Time) (map[vo.EmployeeID]vo.Money, error) {
	out := make(map[vo.EmployeeID]vo.Money, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID uuid.UUID
		Amount     decimal.Decimal
	}
	err := database.Conn(ctx, r.db).Raw(`
		SELECT DISTINCT ON (employee_id) employee_id, amount FROM hr_employee_salaries
		WHERE company_id = ? AND employee_id IN ? AND effective_from <= ?
		ORDER BY employee_id, effective_from DESC`, uuidOf(companyID), uuids(ids), date).Scan(&rows).Error
	for _, x := range rows {
		out[vo.EmployeeID(x.EmployeeID)] = x.Amount
	}
	return out, err
}

// ---------- ค่าลดหย่อน ----------

type AllowanceRepository struct{ db *gorm.DB }

func NewAllowanceRepository(db *gorm.DB) *AllowanceRepository { return &AllowanceRepository{db: db} }

func allowanceOf(m models.AllowanceModel) entities.TaxAllowance {
	return entities.TaxAllowance{Year: m.Year, Spouse: m.Spouse, Children: m.Children, Parents: m.Parents, LifeInsurance: m.LifeInsurance,
		HealthInsurance: m.HealthInsurance, HomeLoanInterest: m.HomeLoanInterest, Other: m.Other,
		Opening: entities.YTDOpening{Month: m.OpeningMonth, Income: m.OpeningIncome, Tax: m.OpeningTax, SSO: m.OpeningSSO, PF: m.OpeningPF}}
}

// Get: ยังไม่กรอก = ค่าลดหย่อนว่างของปี
func (r *AllowanceRepository) Get(ctx context.Context, companyID vo.CompanyID, employeeID vo.EmployeeID, year int) (entities.TaxAllowance, error) {
	var m models.AllowanceModel
	err := database.Conn(ctx, r.db).Where("company_id = ? AND employee_id = ? AND year = ?", uuidOf(companyID), uuidOf(employeeID), year).Take(&m).Error
	if database.IsNotFound(err) {
		z := decimal.Zero
		return entities.TaxAllowance{Year: year, LifeInsurance: z, HealthInsurance: z, HomeLoanInterest: z, Other: z,
			Opening: entities.YTDOpening{Income: z, Tax: z, SSO: z, PF: z}}, nil
	}
	return allowanceOf(m), err
}

func (r *AllowanceRepository) Save(ctx context.Context, companyID vo.CompanyID, employeeID vo.EmployeeID, a entities.TaxAllowance) error {
	m := models.AllowanceModel{EmployeeID: uuidOf(employeeID), Year: a.Year, CompanyID: uuidOf(companyID), Spouse: a.Spouse, Children: a.Children,
		Parents: a.Parents, LifeInsurance: a.LifeInsurance, HealthInsurance: a.HealthInsurance, HomeLoanInterest: a.HomeLoanInterest, Other: a.Other,
		OpeningMonth: a.Opening.Month, OpeningIncome: a.Opening.Income, OpeningTax: a.Opening.Tax, OpeningSSO: a.Opening.SSO, OpeningPF: a.Opening.PF,
		UpdatedAt: time.Now().UTC()}
	return database.Conn(ctx, r.db).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "employee_id"}, {Name: "year"}},
		DoUpdates: clause.AssignmentColumns([]string{"spouse", "children", "parents", "life_insurance", "health_insurance", "home_loan_interest",
			"other", "opening_month", "opening_income", "opening_tax", "opening_sso", "opening_pf", "updated_at"}),
	}).Create(&m).Error
}

func (r *AllowanceRepository) ForEmployees(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, year int) (map[vo.EmployeeID]entities.TaxAllowance, error) {
	out := make(map[vo.EmployeeID]entities.TaxAllowance, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []models.AllowanceModel
	err := database.Conn(ctx, r.db).Where("company_id = ? AND employee_id IN ? AND year = ?", uuidOf(companyID), uuids(ids), year).Find(&rows).Error
	for _, m := range rows {
		out[vo.EmployeeID(m.EmployeeID)] = allowanceOf(m)
	}
	return out, err
}

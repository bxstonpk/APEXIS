package repositories

import (
	"context"
	"fmt"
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
	_ ports.LoanRepository          = (*LoanRepository)(nil)
	_ ports.PayrollRepository       = (*PayrollRepository)(nil)
	_ ports.PayrollReportRepository = (*PayrollReportRepository)(nil)
)

const approved = string(vo.PayRunApproved)

// ---------- เงินกู้ / เบิกล่วงหน้าพนักงาน ----------

type LoanRepository struct{ db *gorm.DB }

func NewLoanRepository(db *gorm.DB) *LoanRepository { return &LoanRepository{db: db} }

func (r *LoanRepository) Create(ctx context.Context, l entities.LoanState) error {
	m := gp.LoanToModel(l)
	m.CreatedAt = time.Now().UTC()
	err := database.Conn(ctx, r.db).Create(&m).Error
	if database.UniqueConstraint(err) == "uq_hr_loans_no" {
		return domain.ErrDocumentNoUsed
	}
	return err
}

func (r *LoanRepository) SaveStatus(ctx context.Context, l entities.LoanState) error {
	return database.Conn(ctx, r.db).Model(&models.LoanModel{}).Where("id = ?", uuidOf(l.ID)).
		Updates(map[string]any{"status": string(l.Status), "cancelled_at": l.CancelledAt}).Error
}

func (r *LoanRepository) FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.LoanID) (entities.LoanState, error) {
	var m models.LoanModel
	err := database.Conn(ctx, r.db).Clauses(forUpdate).Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Take(&m).Error
	if database.IsNotFound(err) {
		return entities.LoanState{}, wrapID(domain.ErrLoanNotFound, id)
	}
	return gp.LoanState(m), err
}

func (r *LoanRepository) Deducted(ctx context.Context, companyID vo.CompanyID, id vo.LoanID) (vo.Money, error) {
	var total decimal.Decimal
	err := database.Conn(ctx, r.db).Table("hr_loan_deductions AS d").Select("COALESCE(SUM(d.amount), 0)").
		Joins("JOIN hr_employee_loans l ON l.id = d.loan_id").Where("l.company_id = ? AND d.loan_id = ?", uuidOf(companyID), uuidOf(id)).
		Scan(&total).Error
	return total, err
}

// Outstanding — query เดียว: ยอดเงินกู้ - ยอดที่หักแล้ว (sub-select) > 0; lock = FOR UPDATE OF l
func (r *LoanRepository) Outstanding(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, upTo time.Time, lock bool) (map[vo.EmployeeID][]services.LoanRow, error) {
	out := map[vo.EmployeeID][]services.LoanRow{}
	if len(ids) == 0 {
		return out, nil
	}
	sql := `
		SELECT l.id, l.employee_id, l.document_no, l.doc_date, l.installment,
		       l.amount - COALESCE((SELECT SUM(d.amount) FROM hr_loan_deductions d WHERE d.loan_id = l.id), 0) AS outstanding
		FROM hr_employee_loans l
		WHERE l.company_id = ? AND l.status = ? AND l.employee_id IN ? AND l.doc_date <= ?
		ORDER BY l.doc_date, l.document_no`
	if lock {
		sql += " FOR UPDATE OF l"
	}
	var rows []struct {
		ID, EmployeeID           uuid.UUID
		DocumentNo               string
		DocDate                  time.Time
		Installment, Outstanding decimal.Decimal
	}
	if err := database.Conn(ctx, r.db).Raw(sql, uuidOf(companyID), string(vo.AdvanceActive), uuids(ids), upTo).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, x := range rows {
		if x.Outstanding.IsPositive() {
			e := vo.EmployeeID(x.EmployeeID)
			out[e] = append(out[e], services.LoanRow{LoanID: vo.LoanID(x.ID), DocumentNo: x.DocumentNo, Date: dateOnly(x.DocDate), Outstanding: x.Outstanding, Installment: x.Installment})
		}
	}
	return out, nil
}

const loanDeducted = "COALESCE((SELECT SUM(d.amount) FROM hr_loan_deductions d WHERE d.loan_id = l.id), 0)"

const loanColumns = `l.id, l.document_no, l.employee_id, e.code AS employee_code, ` + employeeName + ` AS employee_name, l.doc_date, l.amount,
	l.installment, ` + loanDeducted + ` AS deducted, l.voucher_id, l.voucher_no, l.note, l.status, l.created_at`

type loanRow struct {
	ID           uuid.UUID
	DocumentNo   string
	EmployeeID   uuid.UUID
	EmployeeCode string
	EmployeeName string
	DocDate      time.Time
	Amount       decimal.Decimal
	Installment  decimal.Decimal
	Deducted     decimal.Decimal
	VoucherID    uuid.UUID
	VoucherNo    string
	Note         string
	Status       string
	CreatedAt    time.Time
	Total        int64
}

func (x loanRow) dto() dto.Loan {
	out := dto.Loan{ID: x.ID.String(), DocumentNo: x.DocumentNo, Employee: dto.Ref{ID: x.EmployeeID.String(), Code: x.EmployeeCode, Name: x.EmployeeName},
		Date: dateOnly(x.DocDate), Amount: x.Amount, Installment: x.Installment, Deducted: x.Deducted, Outstanding: decimal.Zero,
		Voucher: dto.Ref{ID: x.VoucherID.String(), Code: x.VoucherNo}, Note: x.Note, Status: vo.AdvanceStatus(x.Status),
		Deductions: []dto.AdvanceDeduction{}, CreatedAt: x.CreatedAt}
	if x.Status == string(vo.AdvanceActive) {
		out.Outstanding = x.Amount.Sub(x.Deducted)
	}
	return out
}

func (r *LoanRepository) base(ctx context.Context, companyID vo.CompanyID) *gorm.DB {
	return database.Conn(ctx, r.db).Table("hr_employee_loans AS l").Joins("JOIN hr_employees e ON e.id = l.employee_id").
		Where("l.company_id = ?", uuidOf(companyID))
}

// Get — query 2: เงินกู้ + ยอดหักแยกงวดเงินเดือน
func (r *LoanRepository) Get(ctx context.Context, companyID vo.CompanyID, id vo.LoanID) (dto.Loan, error) {
	var row loanRow
	err := r.base(ctx, companyID).Select(loanColumns).Where("l.id = ?", uuidOf(id)).Take(&row).Error
	if database.IsNotFound(err) {
		return dto.Loan{}, wrapID(domain.ErrLoanNotFound, id)
	}
	if err != nil {
		return dto.Loan{}, err
	}
	out := row.dto()
	var ds []struct {
		RunID      uuid.UUID
		DocumentNo string
		Amount     decimal.Decimal
	}
	err = database.Conn(ctx, r.db).Table("hr_loan_deductions AS d").Select("d.run_id, p.document_no, d.amount").
		Joins("JOIN hr_payroll_runs p ON p.id = d.run_id").Where("d.loan_id = ?", uuidOf(id)).Order("p.period_start").Scan(&ds).Error
	for _, d := range ds {
		out.Deductions = append(out.Deductions, dto.AdvanceDeduction{PayRun: dto.Ref{ID: d.RunID.String(), Code: d.DocumentNo}, Amount: d.Amount})
	}
	return out, err
}

var loanSort = map[string]string{"date": "l.doc_date", "document_no": "l.document_no", "amount": "l.amount"}

func (r *LoanRepository) List(ctx context.Context, companyID vo.CompanyID, f dto.LoanFilter) (listing.Result[dto.Loan], error) {
	order, err := database.OrderBy(f.Sort, loanSort, "l.id")
	if err != nil {
		return listing.Result[dto.Loan]{}, err
	}
	base := func() *gorm.DB {
		q := search(r.base(ctx, companyID), f.Search, "l.document_no", "l.voucher_no", "l.note", "e.code", "e.first_name", "e.last_name")
		if f.EmployeeID != nil {
			q = q.Where("l.employee_id = ?", uuidOf(*f.EmployeeID))
		}
		if len(f.Status) > 0 {
			q = q.Where("l.status IN ?", strs(f.Status))
		}
		if f.Outstanding {
			q = q.Where("l.status = ? AND l.amount > "+loanDeducted, string(vo.AdvanceActive))
		}
		return q
	}
	rows, total, err := database.FetchPage(base, loanColumns, order, f.Page, func(x loanRow) int64 { return x.Total })
	if err != nil {
		return listing.Result[dto.Loan]{}, err
	}
	return toResult(rows, total, f.Page, loanRow.dto), nil
}

// ---------- งวดเงินเดือน ----------

type PayrollRepository struct{ db *gorm.DB }

func NewPayrollRepository(db *gorm.DB) *PayrollRepository { return &PayrollRepository{db: db} }

func (r *PayrollRepository) Create(ctx context.Context, x *entities.PayrollRun) error {
	m := gp.PayrollRunToModel(x)
	now := time.Now().UTC()
	m.CreatedAt, m.UpdatedAt = now, now
	err := database.Conn(ctx, r.db).Create(&m).Error
	switch database.UniqueConstraint(err) {
	case "uq_hr_payroll_period":
		return domain.ErrPayrollRunExists
	case "uq_hr_payroll_no":
		return domain.ErrDocumentNoUsed
	}
	return err
}

// SaveDraft — UPDATE หัว + DELETE / INSERT เงินได้-เงินหัก (transaction ของ use case)
func (r *PayrollRepository) SaveDraft(ctx context.Context, x *entities.PayrollRun) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	s := x.State()
	id := uuidOf(s.ID)
	if err := tx.Model(&models.PayrollRunModel{}).Where("id = ?", id).
		Updates(map[string]any{"description": s.Description, "updated_at": time.Now().UTC()}).Error; err != nil {
		return err
	}
	if err := tx.Where("run_id = ?", id).Delete(&models.PayrollLineModel{}).Error; err != nil {
		return err
	}
	if rows := gp.PayrollLineRows(id, s.Lines); len(rows) > 0 {
		return tx.CreateInBatches(rows, 500).Error
	}
	return nil
}

// SaveApproval — UPDATE หัว + INSERT ใบรายคน / เงินได้-เงินหักรายคน / ยอดหักเงินกู้ เป็นชุด
func (r *PayrollRepository) SaveApproval(ctx context.Context, x *entities.PayrollRun) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	m := gp.PayrollRunToModel(x)
	if err := tx.Model(&models.PayrollRunModel{}).Where("id = ?", m.ID).Updates(map[string]any{
		"status": m.Status, "payable_account_id": m.PayableAccountID, "entry_id": m.EntryID, "entry_no": m.EntryNo, "gross": m.Gross, "net": m.Net,
		"approved_by": m.ApprovedBy, "approved_at": m.ApprovedAt, "updated_at": time.Now().UTC(),
	}).Error; err != nil {
		return err
	}
	var slips []models.PayrollSlipModel
	var lines []models.PayrollSlipLineModel
	var loans []models.LoanDeductionModel
	for i, sl := range x.State().Slips {
		slipID := uuidOf(sl.ID)
		p := sl.SalaryPay
		slips = append(slips, models.PayrollSlipModel{ID: slipID, RunID: m.ID, CompanyID: m.CompanyID, EmployeeID: uuidOf(sl.EmployeeID), LineNo: i + 1,
			Code: sl.Code, Name: sl.Name, NationalID: sl.NationalID, DepartmentID: optUUID(sl.DepartmentID), MonthSalary: sl.MonthSalary,
			UnpaidDays: sl.UnpaidDays, LateMinutes: sl.LateMinutes, Salary: p.Salary, Unpaid: p.Unpaid, Late: p.Late, OtHours: p.OtHours, Ot: p.Ot,
			Earnings: p.Earnings, Deductions: p.Deductions, Gross: p.Gross, Taxable: p.Taxable, Irregular: p.Irregular, SSOWage: p.SSOWage,
			PFWage: p.PFWage, SSO: p.SSO, SSOEmployer: p.SSOEmployer, PF: p.PF, PFEmployer: p.PFEmployer, Tax: p.Tax, Loan: p.Loan, Net: p.Net})
		for j, l := range sl.Lines {
			lines = append(lines, models.PayrollSlipLineModel{SlipID: slipID, LineNo: j + 1, TypeID: uuidOf(l.TypeID), Kind: string(l.Kind),
				Taxable: l.Taxable, SSO: l.SSO, Irregular: l.Irregular, AccountID: uuidOf(l.AccountID), Amount: l.Amount, Note: l.Note})
		}
		for _, l := range p.Loans {
			loans = append(loans, models.LoanDeductionModel{RunID: m.ID, LoanID: uuidOf(l.LoanID), SlipID: slipID, Amount: l.Amount})
		}
	}
	if len(slips) > 0 {
		if err := tx.CreateInBatches(slips, 500).Error; err != nil {
			return err
		}
	}
	if len(lines) > 0 {
		if err := tx.CreateInBatches(lines, 500).Error; err != nil {
			return err
		}
	}
	if len(loans) > 0 {
		return tx.CreateInBatches(loans, 500).Error
	}
	return nil
}

func optUUID[T ~[16]byte](id *T) *uuid.UUID {
	if id == nil {
		return nil
	}
	u := uuid.UUID(*id)
	return &u
}

// SaveStatus — ยกเลิก: คืนยอดเงินกู้ที่หักในงวดนี้ (ลบแถวหัก) ใน transaction เดียวกัน
func (r *PayrollRepository) SaveStatus(ctx context.Context, x *entities.PayrollRun) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	m := gp.PayrollRunToModel(x)
	if err := tx.Model(&models.PayrollRunModel{}).Where("id = ?", m.ID).Updates(map[string]any{
		"status": m.Status, "cancelled_by": m.CancelledBy, "cancelled_at": m.CancelledAt, "updated_at": time.Now().UTC()}).Error; err != nil {
		return err
	}
	if m.Status == string(vo.PayRunCancelled) {
		return tx.Where("run_id = ?", m.ID).Delete(&models.LoanDeductionModel{}).Error
	}
	return nil
}

func (r *PayrollRepository) SavePayment(ctx context.Context, x *entities.PayrollRun) error {
	m := gp.PayrollRunToModel(x)
	return database.Conn(ctx, r.db).Model(&models.PayrollRunModel{}).Where("id = ?", m.ID).Updates(map[string]any{
		"payment_document_id": m.PaymentDocumentID, "payment_document_no": m.PaymentDocumentNo, "payment_date": m.PaymentDate,
		"updated_at": time.Now().UTC()}).Error
}

// find — query 2: หัว (FOR UPDATE) + เงินได้-เงินหักที่กรอก
func (r *PayrollRepository) find(ctx context.Context, where string, args ...any) (*entities.PayrollRun, error) {
	conn := database.Conn(ctx, r.db)
	var m models.PayrollRunModel
	err := conn.Clauses(forUpdate).Where(where, args...).Take(&m).Error
	if database.IsNotFound(err) {
		return nil, domain.ErrPayrollRunNotFound
	}
	if err != nil {
		return nil, err
	}
	var lines []models.PayrollLineModel
	if err := conn.Where("run_id = ?", m.ID).Order("line_no").Find(&lines).Error; err != nil {
		return nil, err
	}
	return gp.PayrollRunToEntity(m, lines), nil
}

func (r *PayrollRepository) FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.PayrollRunID) (*entities.PayrollRun, error) {
	return r.find(ctx, "id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID))
}

func (r *PayrollRepository) FindByPaymentForUpdate(ctx context.Context, companyID vo.CompanyID, documentID uuid.UUID) (*entities.PayrollRun, error) {
	return r.find(ctx, "company_id = ? AND payment_document_id = ?", uuidOf(companyID), documentID)
}

// Get — ร่าง: หัว + เงินได้-เงินหักที่กรอก (query 2); อนุมัติ / ยกเลิก: หัว + ใบรายคน + เงินได้-เงินหักรายคน + ยอดหักเงินกู้ (query 4 — one-to-many แต่ละชุด)
func (r *PayrollRepository) Get(ctx context.Context, companyID vo.CompanyID, id vo.PayrollRunID) (dto.PayrollRun, error) {
	conn := database.Conn(ctx, r.db)
	var m models.PayrollRunModel
	err := conn.Where("id = ? AND company_id = ?", uuidOf(id), uuidOf(companyID)).Take(&m).Error
	if database.IsNotFound(err) {
		return dto.PayrollRun{}, domain.ErrPayrollRunNotFound
	}
	if err != nil {
		return dto.PayrollRun{}, err
	}
	out := dto.PayrollRun{ID: m.ID.String(), DocumentNo: m.DocumentNo, Schedule: vo.PaySchedule(m.Schedule), Part: vo.PayrollPart(m.Part),
		From: dateOnly(m.PeriodStart), To: dateOnly(m.PeriodEnd), Description: m.Description, Status: vo.PayRunStatus(m.Status),
		Totals: entities.SumPayroll(nil), Slips: []dto.PayrollSlip{}, Lines: []entities.PayrollLine{}, CreatedBy: dto.Ref{ID: m.CreatedBy.String()},
		CreatedAt: m.CreatedAt, ApprovedAt: m.ApprovedAt}
	if m.ApprovedBy != nil {
		out.ApprovedBy = &dto.Ref{ID: m.ApprovedBy.String()}
	}
	if m.EntryID != nil {
		out.Entry = &dto.Ref{ID: m.EntryID.String(), Code: m.EntryNo}
	}
	if m.PaymentDocumentID != nil && m.PaymentDate != nil {
		out.Payment = &dto.Ref{ID: m.PaymentDocumentID.String(), Code: m.PaymentDocumentNo, Name: m.PaymentDate.Format(time.DateOnly)}
	}
	if m.Status == string(vo.PayRunDraft) {
		var lines []models.PayrollLineModel
		err := conn.Where("run_id = ?", m.ID).Order("line_no").Find(&lines).Error
		out.Lines = gp.PayrollLines(lines)
		return out, err
	}
	var slips []models.PayrollSlipModel
	if err := conn.Where("run_id = ?", m.ID).Order("line_no").Find(&slips).Error; err != nil || len(slips) == 0 {
		return out, err
	}
	var lines []struct {
		models.PayrollSlipLineModel
		TypeCode, TypeName string
	}
	if err := conn.Table("hr_payroll_slip_lines AS l").
		Select("l.slip_id, l.line_no, l.type_id, l.kind, l.amount, l.note, t.code AS type_code, t.name AS type_name").
		Joins("JOIN hr_payroll_slips s ON s.id = l.slip_id").Joins("JOIN hr_income_types t ON t.id = l.type_id").
		Where("s.run_id = ?", m.ID).Order("l.slip_id, l.line_no").Scan(&lines).Error; err != nil {
		return out, err
	}
	var loans []struct {
		SlipID, LoanID uuid.UUID
		DocumentNo     string
		DocDate        time.Time
		Amount         decimal.Decimal
	}
	if err := conn.Table("hr_loan_deductions AS d").Select("d.slip_id, d.loan_id, l.document_no, l.doc_date, d.amount").
		Joins("JOIN hr_employee_loans l ON l.id = d.loan_id").Where("d.run_id = ?", m.ID).Order("l.doc_date, l.document_no").
		Scan(&loans).Error; err != nil {
		return out, err
	}
	states := make([]entities.PayrollSlip, len(slips))
	out.Slips = make([]dto.PayrollSlip, len(slips))
	for i, s := range slips {
		pay := services.SalaryPay{Salary: s.Salary, Unpaid: s.Unpaid, Late: s.Late, OtHours: s.OtHours, Ot: s.Ot, Earnings: s.Earnings,
			Deductions: s.Deductions, Gross: s.Gross, Taxable: s.Taxable, Irregular: s.Irregular, SSOWage: s.SSOWage, PFWage: s.PFWage, SSO: s.SSO,
			SSOEmployer: s.SSOEmployer, PF: s.PF, PFEmployer: s.PFEmployer, Tax: s.Tax, Loan: s.Loan, Net: s.Net}
		states[i] = entities.PayrollSlip{SalaryPay: pay}
		sl := dto.PayrollSlip{ID: s.ID.String(), Employee: dto.Ref{ID: s.EmployeeID.String(), Code: s.Code, Name: s.Name}, NationalID: s.NationalID,
			MonthSalary: s.MonthSalary, UnpaidDays: s.UnpaidDays, LateMinutes: s.LateMinutes, Salary: s.Salary, Unpaid: s.Unpaid, Late: s.Late,
			OtHours: s.OtHours, Ot: s.Ot, Earnings: s.Earnings, Deductions: s.Deductions, Gross: s.Gross, Taxable: s.Taxable, Irregular: s.Irregular,
			SSOWage: s.SSOWage, SSO: s.SSO, SSOEmployer: s.SSOEmployer, PF: s.PF, PFEmployer: s.PFEmployer, Tax: s.Tax, Loan: s.Loan, Net: s.Net,
			Lines: []dto.PayrollLineView{}, Loans: []dto.SlipAdvance{}}
		if s.DepartmentID != nil {
			sl.Department = &dto.Ref{ID: s.DepartmentID.String()}
		}
		for _, l := range lines {
			if l.SlipID == s.ID {
				sl.Lines = append(sl.Lines, dto.PayrollLineView{Type: dto.Ref{ID: l.TypeID.String(), Code: l.TypeCode, Name: l.TypeName},
					Kind: vo.IncomeKind(l.Kind), Amount: l.Amount, Note: l.Note})
			}
		}
		for _, l := range loans {
			if l.SlipID == s.ID {
				sl.Loans = append(sl.Loans, dto.SlipAdvance{ID: l.LoanID.String(), DocumentNo: l.DocumentNo, Date: dateOnly(l.DocDate), Amount: l.Amount})
			}
		}
		out.Slips[i] = sl
	}
	out.Totals = entities.SumPayroll(states)
	return out, nil
}

type payrollRow struct {
	ID          uuid.UUID
	DocumentNo  string
	Schedule    string
	Part        string
	PeriodStart time.Time
	PeriodEnd   time.Time
	Description string
	Status      string
	Net         decimal.Decimal
	Employees   int
	Paid        bool
	CreatedAt   time.Time
	Total       int64
}

func (x payrollRow) dto() dto.PayrollRunSummary {
	out := dto.PayrollRunSummary{ID: x.ID.String(), DocumentNo: x.DocumentNo, Schedule: vo.PaySchedule(x.Schedule), Part: vo.PayrollPart(x.Part),
		From: dateOnly(x.PeriodStart), To: dateOnly(x.PeriodEnd), Description: x.Description, Status: vo.PayRunStatus(x.Status),
		Employees: x.Employees, Paid: x.Paid, CreatedAt: x.CreatedAt}
	if x.Status != string(vo.PayRunDraft) {
		net := x.Net
		out.Net = &net
	}
	return out
}

// payrollColumns: จำนวนคนจาก sub-select ที่ใช้ uq_hr_payroll_slips_employee (ไม่ N+1)
const payrollColumns = `r.id, r.document_no, r.schedule, r.part, r.period_start, r.period_end, r.description, r.status, r.net, r.created_at,
	(SELECT COUNT(*) FROM hr_payroll_slips s WHERE s.run_id = r.id) AS employees, r.payment_document_id IS NOT NULL AS paid`

var payrollSort = map[string]string{"period": "r.period_start", "document_no": "r.document_no", "created_at": "r.created_at"}

func (r *PayrollRepository) List(ctx context.Context, companyID vo.CompanyID, f dto.PayrollFilter) (listing.Result[dto.PayrollRunSummary], error) {
	order, err := database.OrderBy(f.Sort, payrollSort, "r.id")
	if err != nil {
		return listing.Result[dto.PayrollRunSummary]{}, err
	}
	base := func() *gorm.DB {
		q := database.Conn(ctx, r.db).Table("hr_payroll_runs AS r").Where("r.company_id = ?", uuidOf(companyID))
		q = search(q, f.Search, "r.document_no", "r.description")
		if len(f.Schedule) > 0 {
			q = q.Where("r.schedule IN ?", strs(f.Schedule))
		}
		if len(f.Status) > 0 {
			q = q.Where("r.status IN ?", strs(f.Status))
		}
		return q
	}
	rows, total, err := database.FetchPage(base, payrollColumns, order, f.Page, func(x payrollRow) int64 { return x.Total })
	if err != nil {
		return listing.Result[dto.PayrollRunSummary]{}, err
	}
	return toResult(rows, total, f.Page, payrollRow.dto), nil
}

// FirstHalf — query เดียว: ใบรายคนของรอบ 1–15 ที่อนุมัติแล้วของเดือน
func (r *PayrollRepository) FirstHalf(ctx context.Context, companyID vo.CompanyID, monthStart time.Time) (map[vo.EmployeeID]services.FirstHalf, error) {
	var rows []models.PayrollSlipModel
	err := database.Conn(ctx, r.db).Table("hr_payroll_slips AS s").Select("s.employee_id, s.salary, s.taxable, s.irregular, s.sso_wage, s.pf_wage").
		Joins("JOIN hr_payroll_runs r ON r.id = s.run_id").
		Where("r.company_id = ? AND r.status = ? AND r.schedule = ? AND r.part = ? AND r.period_start = ?",
			uuidOf(companyID), approved, string(vo.ScheduleSemiMonthly), string(vo.PartFirst), monthStart).Scan(&rows).Error
	out := make(map[vo.EmployeeID]services.FirstHalf, len(rows))
	for _, s := range rows {
		out[vo.EmployeeID(s.EmployeeID)] = services.FirstHalf{Salary: s.Salary, Taxable: s.Taxable, Irregular: s.Irregular, SSOWage: s.SSOWage, PFWage: s.PFWage}
	}
	return out, err
}

// YTD — query เดียว: ยอดสะสมตั้งแต่ต้นปีถึงก่อน monthStart (เงินได้ประจำ + ไม่ประจำ / ภาษี / ประกันสังคม / กองทุน)
func (r *PayrollRepository) YTD(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, monthStart time.Time) (map[vo.EmployeeID]services.YTD, error) {
	out := make(map[vo.EmployeeID]services.YTD, len(ids))
	if len(ids) == 0 || monthStart.Month() == time.January {
		return out, nil
	}
	yearStart := time.Date(monthStart.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	var rows []struct {
		EmployeeID            uuid.UUID
		Taxable, Tax, SSO, PF decimal.Decimal
	}
	err := database.Conn(ctx, r.db).Table("hr_payroll_slips AS s").
		Select("s.employee_id, SUM(s.taxable + s.irregular) AS taxable, SUM(s.tax) AS tax, SUM(s.sso) AS sso, SUM(s.pf) AS pf").
		Joins("JOIN hr_payroll_runs r ON r.id = s.run_id").
		Where("s.company_id = ? AND s.employee_id IN ? AND r.status = ? AND r.period_end >= ? AND r.period_end < ?",
			uuidOf(companyID), uuids(ids), approved, yearStart, monthStart).
		Group("s.employee_id").Scan(&rows).Error
	for _, x := range rows {
		out[vo.EmployeeID(x.EmployeeID)] = services.YTD{Taxable: x.Taxable, Tax: x.Tax, SSO: x.SSO, PF: x.PF}
	}
	return out, err
}

func (r *PayrollRepository) Locked(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, from, to time.Time) (map[vo.EmployeeID]string, error) {
	out := map[vo.EmployeeID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		EmployeeID uuid.UUID
		DocumentNo string
	}
	err := database.Conn(ctx, r.db).Table("hr_payroll_slips AS s").Select("s.employee_id, r.document_no").
		Joins("JOIN hr_payroll_runs r ON r.id = s.run_id").
		Where("s.company_id = ? AND s.employee_id IN ? AND r.status = ? AND r.period_start <= ? AND r.period_end >= ?",
			uuidOf(companyID), uuids(ids), approved, to, from).Order("r.period_start").Scan(&rows).Error
	for _, x := range rows {
		out[vo.EmployeeID(x.EmployeeID)] = x.DocumentNo
	}
	return out, err
}

func (r *PayrollRepository) Open(ctx context.Context, companyID vo.CompanyID) ([]dto.OpenPayroll, error) {
	var rows []payrollRow
	err := database.Conn(ctx, r.db).Table("hr_payroll_runs AS r").Select(payrollColumns+", 0 AS total").
		Where("r.company_id = ? AND r.status = ? AND r.payment_document_id IS NULL", uuidOf(companyID), approved).
		Order("r.period_end, r.document_no").Scan(&rows).Error
	out := make([]dto.OpenPayroll, len(rows))
	for i, x := range rows {
		out[i] = dto.OpenPayroll{ID: vo.PayrollRunID(x.ID), DocumentNo: x.DocumentNo, Description: x.Description, PeriodEnd: dateOnly(x.PeriodEnd),
			Employees: x.Employees, Amount: x.Net}
	}
	return out, err
}

// Lock — pg_advisory_xact_lock ต่องวด ปลดเองเมื่อ transaction จบ
func (r *PayrollRepository) Lock(ctx context.Context, companyID vo.CompanyID, schedule vo.PaySchedule, from time.Time) error {
	tx, err := database.TxConn(ctx)
	if err != nil {
		return err
	}
	key := fmt.Sprintf("hr.payroll:%s:%s:%s", uuidOf(companyID), schedule, from.Format(time.DateOnly))
	return tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", key).Error
}

// ---------- รายงานเงินเดือน ----------

type PayrollReportRepository struct{ db *gorm.DB }

func NewPayrollReportRepository(db *gorm.DB) *PayrollReportRepository {
	return &PayrollReportRepository{db: db}
}

// Tax — query เดียว: ใบรายคนของงวดที่อนุมัติแล้ว (วันสิ้นงวดในช่วง) [+ ยอดยกมาของปี (UNION ALL)] รวมต่อพนักงาน JOIN ข้อมูลพนักงานปัจจุบัน
func (r *PayrollReportRepository) Tax(ctx context.Context, companyID vo.CompanyID, from, to time.Time, employeeID *vo.EmployeeID, withOpening bool) ([]dto.TaxRow, error) {
	src := `SELECT s.employee_id, COALESCE(r.payment_date, r.period_end) AS paid_date, s.taxable + s.irregular AS income, s.tax, s.sso, s.pf
		FROM hr_payroll_slips s JOIN hr_payroll_runs r ON r.id = s.run_id
		WHERE s.company_id = ? AND r.status = ? AND r.period_end BETWEEN ? AND ?`
	args := []any{uuidOf(companyID), approved, from, to}
	if withOpening {
		src += `
		UNION ALL SELECT a.employee_id, NULL, a.opening_income, a.opening_tax, a.opening_sso, a.opening_pf
		FROM hr_tax_allowances a WHERE a.company_id = ? AND a.year = ? AND a.opening_month > 0`
		args = append(args, uuidOf(companyID), from.Year())
	}
	q := database.Conn(ctx, r.db).Table("(?) AS s", gorm.Expr(src, args...)).
		Select(`s.employee_id, e.code, ` + employeeName + ` AS name, e.title, e.first_name, e.last_name, e.national_id, e.address,
			MAX(s.paid_date) AS paid_date, SUM(s.income) AS income, SUM(s.tax) AS tax, SUM(s.sso) AS sso, SUM(s.pf) AS pf`).
		Joins("JOIN hr_employees e ON e.id = s.employee_id")
	if employeeID != nil {
		q = q.Where("s.employee_id = ?", uuidOf(*employeeID))
	}
	var rows []struct {
		EmployeeID                                         uuid.UUID
		Code, Name, Title, FirstName, LastName, NationalID string
		Address                                            string
		PaidDate                                           *time.Time
		Income, Tax, SSO, PF                               decimal.Decimal
	}
	err := q.Group("s.employee_id, e.code, e.title, e.first_name, e.last_name, e.national_id, e.address").
		Having("SUM(s.income) > 0 OR SUM(s.tax) > 0").Order("e.code").Scan(&rows).Error
	out := make([]dto.TaxRow, len(rows))
	for i, x := range rows {
		out[i] = dto.TaxRow{Employee: dto.Ref{ID: x.EmployeeID.String(), Code: x.Code, Name: x.Name}, Title: x.Title, FirstName: x.FirstName,
			LastName: x.LastName, NationalID: x.NationalID, Address: x.Address, PaidDate: optDate(x.PaidDate), Income: x.Income, Tax: x.Tax, SSO: x.SSO, PF: x.PF}
	}
	return out, err
}

// SSO — query เดียว: ค่าจ้างของเดือน (ตามวันสิ้นงวด) รวมต่อพนักงาน ปรับด้วยขั้นต่ำ / เพดานในค่าตั้ง
func (r *PayrollReportRepository) SSO(ctx context.Context, companyID vo.CompanyID, monthStart time.Time) ([]dto.SSORow, error) {
	var rows []struct {
		EmployeeID                                         uuid.UUID
		Code, Name, Title, FirstName, LastName, NationalID string
		Wage, Employee, Employer                           decimal.Decimal
	}
	err := database.Conn(ctx, r.db).Table("hr_payroll_slips AS s").
		Select(`s.employee_id, e.code, `+employeeName+` AS name, e.title, e.first_name, e.last_name, e.national_id,
			LEAST(GREATEST(SUM(s.sso_wage), MAX(p.sso_floor)), MAX(p.sso_ceiling)) AS wage, SUM(s.sso) AS employee, SUM(s.sso_employer) AS employer`).
		Joins("JOIN hr_payroll_runs r ON r.id = s.run_id").Joins("JOIN hr_employees e ON e.id = s.employee_id").
		Joins("JOIN hr_payroll_settings p ON p.company_id = s.company_id").
		Where("s.company_id = ? AND r.status = ? AND r.period_end BETWEEN ? AND ?", uuidOf(companyID), approved, monthStart, monthStart.AddDate(0, 1, -1)).
		Group("s.employee_id, e.code, e.title, e.first_name, e.last_name, e.national_id").Having("SUM(s.sso) > 0").Order("e.code").Scan(&rows).Error
	out := make([]dto.SSORow, len(rows))
	for i, x := range rows {
		out[i] = dto.SSORow{Employee: dto.Ref{ID: x.EmployeeID.String(), Code: x.Code, Name: x.Name}, Title: x.Title, FirstName: x.FirstName,
			LastName: x.LastName, NationalID: x.NationalID, Wage: x.Wage, Employee5: x.Employee, EmployerAmt: x.Employer}
	}
	return out, err
}

// Register — query เดียว: ใบรายคนของงวดที่อนุมัติแล้ว (วันสิ้นงวดในช่วง)
func (r *PayrollReportRepository) Register(ctx context.Context, companyID vo.CompanyID, from, to time.Time) ([]dto.PayrollRegisterRow, error) {
	var rows []struct {
		RunID, EmployeeID                          uuid.UUID
		DocumentNo, Code, Name                     string
		PeriodStart, PeriodEnd                     time.Time
		DepartmentID                               *uuid.UUID
		Gross, SSO, PF, Tax, Loan, Deductions, Net decimal.Decimal
	}
	err := database.Conn(ctx, r.db).Table("hr_payroll_slips AS s").
		Select(`r.id AS run_id, r.document_no, r.period_start, r.period_end, s.employee_id, s.code, s.name, s.department_id,
			s.gross, s.sso, s.pf, s.tax, s.loan, s.deductions, s.net`).
		Joins("JOIN hr_payroll_runs r ON r.id = s.run_id").
		Where("s.company_id = ? AND r.status = ? AND r.period_end BETWEEN ? AND ?", uuidOf(companyID), approved, from, to).
		Order("r.period_start, r.document_no, s.line_no").Scan(&rows).Error
	out := make([]dto.PayrollRegisterRow, len(rows))
	for i, x := range rows {
		out[i] = dto.PayrollRegisterRow{Run: dto.Ref{ID: x.RunID.String(), Code: x.DocumentNo}, From: dateOnly(x.PeriodStart), To: dateOnly(x.PeriodEnd),
			Employee: dto.Ref{ID: x.EmployeeID.String(), Code: x.Code, Name: x.Name}, Gross: x.Gross, SSO: x.SSO, PF: x.PF, Tax: x.Tax, Loan: x.Loan,
			Deductions: x.Deductions, Net: x.Net}
		if x.DepartmentID != nil {
			out[i].Department = &dto.Ref{ID: x.DepartmentID.String()}
		}
	}
	return out, err
}

// LeaveBalances — query เดียว: พนักงาน × ประเภทลา LEFT JOIN วันลาที่ใช้ของปี (รวมใน sub-query)
func (r *PayrollReportRepository) LeaveBalances(ctx context.Context, companyID vo.CompanyID, year int, employeeID *vo.EmployeeID) ([]dto.LeaveBalance, error) {
	start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	q := database.Conn(ctx, r.db).Table("hr_employees AS e").
		Select(`e.id AS employee_id, e.code AS employee_code, `+employeeName+` AS employee_name, t.id AS type_id, t.code AS type_code,
			t.name AS type_name, t.paid, t.quota, COALESCE(u.days, 0) AS used`).
		Joins("JOIN hr_leave_types t ON t.company_id = e.company_id").
		Joins(`LEFT JOIN (SELECT employee_id, type_id, SUM(days) AS days FROM hr_leaves
			WHERE company_id = ? AND cancelled_at IS NULL AND from_date >= ? AND from_date < ? GROUP BY employee_id, type_id) u
			ON u.employee_id = e.id AND u.type_id = t.id`, uuidOf(companyID), start, start.AddDate(1, 0, 0)).
		Where("e.company_id = ? AND ((e.status = 'active' AND t.status = 'active') OR u.days IS NOT NULL)", uuidOf(companyID))
	if employeeID != nil {
		q = q.Where("e.id = ?", uuidOf(*employeeID))
	}
	var rows []struct {
		EmployeeID, TypeID                             uuid.UUID
		EmployeeCode, EmployeeName, TypeCode, TypeName string
		Paid                                           bool
		Quota, Used                                    decimal.Decimal
	}
	err := q.Order("e.code, t.code").Scan(&rows).Error
	out := make([]dto.LeaveBalance, len(rows))
	for i, x := range rows {
		remain := decimal.Zero
		if x.Quota.IsPositive() {
			remain = x.Quota.Sub(x.Used)
		}
		out[i] = dto.LeaveBalance{Employee: dto.Ref{ID: x.EmployeeID.String(), Code: x.EmployeeCode, Name: x.EmployeeName},
			Type: dto.Ref{ID: x.TypeID.String(), Code: x.TypeCode, Name: x.TypeName}, Paid: x.Paid, Quota: x.Quota, Used: x.Used, Remain: remain}
	}
	return out, err
}

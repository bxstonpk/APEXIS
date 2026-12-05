package gormpersistence

import (
	"github.com/google/uuid"

	"apexis/backend/internal/modules/hr/domain/entities"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/modules/hr/infrastructure/persistence/gorm/models"
)

// ---------- ค่าตั้งเงินเดือน ----------

func PayrollSettingsToModel(companyID vo.CompanyID, s entities.PayrollSettings) models.PayrollSettingsModel {
	return models.PayrollSettingsModel{CompanyID: uuid.UUID(companyID), SalaryAccountID: optUUID(s.SalaryAccountID), OtAccountID: optUUID(s.OtAccountID),
		SSOExpenseAccountID: optUUID(s.SSOExpenseAccountID), SSOPayableAccountID: optUUID(s.SSOPayableAccountID),
		TaxPayableAccountID: optUUID(s.TaxPayableAccountID), PFExpenseAccountID: optUUID(s.PFExpenseAccountID),
		PFPayableAccountID: optUUID(s.PFPayableAccountID), LoanAccountID: optUUID(s.LoanAccountID), SalaryPayableAccount: optUUID(s.SalaryPayableAccount),
		SSORate: s.SSORate, SSOFloor: s.SSOFloor, SSOCeiling: s.SSOCeiling, SSOAccountNo: s.SSOAccountNo, SSOBranchNo: s.SSOBranchNo,
		WorkStart: s.WorkStart, LateDeduction: s.LateDeduction}
}

func PayrollSettingsToEntity(m models.PayrollSettingsModel) entities.PayrollSettings {
	return entities.PayrollSettings{SalaryAccountID: optID[vo.AccountID](m.SalaryAccountID), OtAccountID: optID[vo.AccountID](m.OtAccountID),
		SSOExpenseAccountID: optID[vo.AccountID](m.SSOExpenseAccountID), SSOPayableAccountID: optID[vo.AccountID](m.SSOPayableAccountID),
		TaxPayableAccountID: optID[vo.AccountID](m.TaxPayableAccountID), PFExpenseAccountID: optID[vo.AccountID](m.PFExpenseAccountID),
		PFPayableAccountID: optID[vo.AccountID](m.PFPayableAccountID), LoanAccountID: optID[vo.AccountID](m.LoanAccountID),
		SalaryPayableAccount: optID[vo.AccountID](m.SalaryPayableAccount), SSORate: m.SSORate, SSOFloor: m.SSOFloor, SSOCeiling: m.SSOCeiling,
		SSOAccountNo: m.SSOAccountNo, SSOBranchNo: m.SSOBranchNo, WorkStart: m.WorkStart, LateDeduction: m.LateDeduction}
}

// ---------- พนักงาน ----------

func EmployeeToModel(e *entities.Employee) models.EmployeeModel {
	s := e.State()
	return models.EmployeeModel{ID: uuid.UUID(s.ID), CompanyID: uuid.UUID(s.CompanyID), Code: s.Code, Title: s.Title, FirstName: s.FirstName,
		LastName: s.LastName, NationalID: s.NationalID, Address: s.Address, Phone: s.Phone, DepartmentID: optUUID(s.DepartmentID), Position: s.Position,
		StartDate: s.StartDate, EndDate: s.EndDate, Schedule: string(s.Schedule), SSOEnrolled: s.SSOEnrolled, PFRate: s.PFRate, PFEmployer: s.PFEmployer,
		BankName: s.Bank.BankName, BankAccountNo: s.Bank.AccountNo, BankAccountName: s.Bank.AccountName, Status: string(s.Status)}
}

func EmployeeState(m models.EmployeeModel) entities.EmployeeState {
	var end = m.EndDate
	if end != nil {
		d := DateOnly(*end)
		end = &d
	}
	return entities.EmployeeState{ID: vo.EmployeeID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), EmployeeData: entities.EmployeeData{
		Code: m.Code, Title: m.Title, FirstName: m.FirstName, LastName: m.LastName, NationalID: m.NationalID, Address: m.Address, Phone: m.Phone,
		DepartmentID: optID[vo.DepartmentID](m.DepartmentID), Position: m.Position, StartDate: DateOnly(m.StartDate), EndDate: end,
		Schedule: vo.PaySchedule(m.Schedule), SSOEnrolled: m.SSOEnrolled, PFRate: m.PFRate, PFEmployer: m.PFEmployer,
		Bank:   entities.BankAccount{BankName: m.BankName, AccountNo: m.BankAccountNo, AccountName: m.BankAccountName},
		Status: vo.Status(m.Status)}}
}

func EmployeeToEntity(m models.EmployeeModel) *entities.Employee {
	return entities.RehydrateEmployee(EmployeeState(m))
}

// ---------- ลา / ลงเวลา ----------

func LeaveTypeToModel(t entities.LeaveTypeState) models.LeaveTypeModel {
	return models.LeaveTypeModel{ID: uuid.UUID(t.ID), CompanyID: uuid.UUID(t.CompanyID), Code: t.Code, Name: t.Name, Paid: t.Paid, Quota: t.Quota,
		Status: string(t.Status)}
}

func LeaveTypeState(m models.LeaveTypeModel) entities.LeaveTypeState {
	return entities.LeaveTypeState{ID: vo.LeaveTypeID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), Code: m.Code, Name: m.Name, Paid: m.Paid,
		Quota: m.Quota, Status: vo.Status(m.Status)}
}

func LeaveToModel(l entities.LeaveState) models.LeaveModel {
	return models.LeaveModel{ID: uuid.UUID(l.ID), CompanyID: uuid.UUID(l.CompanyID), EmployeeID: uuid.UUID(l.EmployeeID), TypeID: uuid.UUID(l.TypeID),
		FromDate: l.From, ToDate: l.To, Days: l.Days, Note: l.Note, CreatedBy: uuid.UUID(l.CreatedBy), CancelledAt: l.CancelledAt}
}

func LeaveState(m models.LeaveModel) entities.LeaveState {
	return entities.LeaveState{ID: vo.LeaveID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), EmployeeID: vo.EmployeeID(m.EmployeeID),
		TypeID: vo.LeaveTypeID(m.TypeID), From: DateOnly(m.FromDate), To: DateOnly(m.ToDate), Days: m.Days, Note: m.Note,
		CreatedBy: vo.UserID(m.CreatedBy), CancelledAt: m.CancelledAt}
}

func TimeRecordToModel(companyID vo.CompanyID, r entities.TimeRecord, by vo.UserID) models.TimeRecordModel {
	return models.TimeRecordModel{ID: uuid.UUID(r.ID), CompanyID: uuid.UUID(companyID), EmployeeID: uuid.UUID(r.EmployeeID), WorkDate: r.Date,
		CheckIn: r.CheckIn, CheckOut: r.CheckOut, LateMinutes: r.LateMinutes, OtHours: r.OtHours, OtMultiplier: r.OtMultiplier, Note: r.Note,
		CreatedBy: uuid.UUID(by)}
}

func TimeRecordToEntity(m models.TimeRecordModel) entities.TimeRecord {
	return entities.TimeRecord{ID: vo.TimeRecordID(m.ID), EmployeeID: vo.EmployeeID(m.EmployeeID), Date: DateOnly(m.WorkDate), CheckIn: m.CheckIn,
		CheckOut: m.CheckOut, LateMinutes: m.LateMinutes, OtHours: m.OtHours, OtMultiplier: m.OtMultiplier, Note: m.Note}
}

// ---------- ประเภทเงินได้ / เงินหัก ----------

func IncomeTypeToModel(t entities.IncomeTypeState) models.IncomeTypeModel {
	return models.IncomeTypeModel{ID: uuid.UUID(t.ID), CompanyID: uuid.UUID(t.CompanyID), Code: t.Code, Name: t.Name, Kind: string(t.Kind),
		Taxable: t.Taxable, SSO: t.SSO, Irregular: t.Irregular, AccountID: uuid.UUID(t.AccountID), Status: string(t.Status)}
}

func IncomeTypeState(m models.IncomeTypeModel) entities.IncomeTypeState {
	return entities.IncomeTypeState{ID: vo.IncomeTypeID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), Code: m.Code, Name: m.Name,
		Kind: vo.IncomeKind(m.Kind), Taxable: m.Taxable, SSO: m.SSO, Irregular: m.Irregular, AccountID: vo.AccountID(m.AccountID), Status: vo.Status(m.Status)}
}

// ---------- เงินกู้ ----------

func LoanToModel(l entities.LoanState) models.LoanModel {
	return models.LoanModel{ID: uuid.UUID(l.ID), CompanyID: uuid.UUID(l.CompanyID), DocumentNo: l.DocumentNo, EmployeeID: uuid.UUID(l.EmployeeID),
		DocDate: l.Date, Amount: l.Amount, Installment: l.Installment, FundID: uuid.UUID(l.FundID), VoucherID: uuid.UUID(l.VoucherID),
		VoucherNo: l.VoucherNo, Note: l.Note, Status: string(l.Status), CreatedBy: uuid.UUID(l.CreatedBy), CancelledAt: l.CancelledAt}
}

func LoanState(m models.LoanModel) entities.LoanState {
	return entities.LoanState{ID: vo.LoanID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), DocumentNo: m.DocumentNo, EmployeeID: vo.EmployeeID(m.EmployeeID),
		Date: DateOnly(m.DocDate), Amount: m.Amount, Installment: m.Installment, FundID: vo.FundID(m.FundID), VoucherID: vo.VoucherID(m.VoucherID),
		VoucherNo: m.VoucherNo, Note: m.Note, Status: vo.AdvanceStatus(m.Status), CreatedBy: vo.UserID(m.CreatedBy), CancelledAt: m.CancelledAt}
}

// ---------- งวดเงินเดือน ----------

// PayrollRunToModel: หัวเอกสาร (เงินได้ / เงินหักที่กรอก + ใบรายคนบันทึกแยกใน repository)
func PayrollRunToModel(r *entities.PayrollRun) models.PayrollRunModel {
	s := r.State()
	m := models.PayrollRunModel{ID: uuid.UUID(s.ID), CompanyID: uuid.UUID(s.CompanyID), DocumentNo: s.DocumentNo, Schedule: string(s.Period.Schedule),
		Part: string(s.Period.Part), PeriodStart: s.Period.From, PeriodEnd: s.Period.To, Description: s.Description, Status: string(s.Status),
		PayableAccountID: optUUID(s.PayableID), EntryID: optUUID(s.EntryID), EntryNo: s.EntryNo, Gross: s.Totals.Gross, Net: s.Totals.Net,
		CreatedBy: uuid.UUID(s.CreatedBy), ApprovedBy: optUUID(s.ApprovedBy), ApprovedAt: s.ApprovedAt, CancelledBy: optUUID(s.CancelledBy),
		CancelledAt: s.CancelledAt}
	if p := s.Payment; p != nil {
		id, d := uuid.UUID(p.DocumentID), p.Date
		m.PaymentDocumentID, m.PaymentDocumentNo, m.PaymentDate = &id, p.DocumentNo, &d
	}
	return m
}

func PayrollLineRows(runID uuid.UUID, lines []entities.PayrollLine) []models.PayrollLineModel {
	rows := make([]models.PayrollLineModel, len(lines))
	for i, l := range lines {
		rows[i] = models.PayrollLineModel{RunID: runID, LineNo: i + 1, EmployeeID: uuid.UUID(l.EmployeeID), TypeID: uuid.UUID(l.TypeID),
			Amount: l.Amount, Note: l.Note}
	}
	return rows
}

func PayrollLines(rows []models.PayrollLineModel) []entities.PayrollLine {
	out := make([]entities.PayrollLine, len(rows))
	for i, l := range rows {
		out[i] = entities.PayrollLine{EmployeeID: vo.EmployeeID(l.EmployeeID), TypeID: vo.IncomeTypeID(l.TypeID), Amount: l.Amount, Note: l.Note}
	}
	return out
}

// PayrollRunToEntity: หัว + เงินได้ / เงินหักที่กรอก (ใบรายคนไม่จำเป็นต่อการแก้ร่าง / ยกเลิก / จ่าย)
func PayrollRunToEntity(m models.PayrollRunModel, lines []models.PayrollLineModel) *entities.PayrollRun {
	s := entities.PayrollRunState{ID: vo.PayrollRunID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), DocumentNo: m.DocumentNo,
		Period: entities.PayrollPeriod{Schedule: vo.PaySchedule(m.Schedule), Part: vo.PayrollPart(m.Part), From: DateOnly(m.PeriodStart),
			To: DateOnly(m.PeriodEnd)},
		Description: m.Description, Status: vo.PayRunStatus(m.Status), Lines: PayrollLines(lines), Totals: entities.SumPayroll(nil),
		PayableID: optID[vo.AccountID](m.PayableAccountID), EntryID: optID[vo.EntryID](m.EntryID), EntryNo: m.EntryNo,
		CreatedBy: vo.UserID(m.CreatedBy), ApprovedBy: optID[vo.UserID](m.ApprovedBy), ApprovedAt: m.ApprovedAt,
		CancelledBy: optID[vo.UserID](m.CancelledBy), CancelledAt: m.CancelledAt}
	s.Totals.Gross, s.Totals.Net = m.Gross, m.Net
	if m.PaymentDocumentID != nil && m.PaymentDate != nil {
		s.Payment = &entities.PayrollPayment{DocumentID: *m.PaymentDocumentID, DocumentNo: m.PaymentDocumentNo, Date: DateOnly(*m.PaymentDate)}
	}
	return entities.RehydratePayrollRun(s)
}

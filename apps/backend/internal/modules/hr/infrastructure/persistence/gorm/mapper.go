package gormpersistence

import (
	"time"

	"github.com/google/uuid"

	"apexis/backend/internal/modules/hr/domain/entities"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/modules/hr/infrastructure/persistence/gorm/models"
)

func optUUID[T ~[16]byte](id *T) *uuid.UUID {
	if id == nil {
		return nil
	}
	u := uuid.UUID(*id)
	return &u
}

func optID[T ~[16]byte](u *uuid.UUID) *T {
	if u == nil {
		return nil
	}
	v := T(*u)
	return &v
}

// DateOnly: วันที่จาก DB เป็นเที่ยงคืน UTC (domain ต้องการ)
func DateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// ---------- ค่าตั้ง ----------

func SettingsToEntity(m models.SettingsModel) entities.Settings {
	return entities.Settings{JournalID: optID[vo.JournalID](m.JournalID), LaborAccountID: optID[vo.AccountID](m.LaborAccountID),
		PayableAccountID: optID[vo.AccountID](m.PayableAccountID), AdvanceAccountID: optID[vo.AccountID](m.AdvanceAccountID)}
}

func SettingsToModel(companyID vo.CompanyID, s entities.Settings) models.SettingsModel {
	return models.SettingsModel{CompanyID: uuid.UUID(companyID), JournalID: optUUID(s.JournalID), LaborAccountID: optUUID(s.LaborAccountID),
		PayableAccountID: optUUID(s.PayableAccountID), AdvanceAccountID: optUUID(s.AdvanceAccountID)}
}

// ---------- ผู้รับเหมา ----------

func ContractorToModel(c *entities.Contractor) models.ContractorModel {
	s := c.State()
	return models.ContractorModel{ID: uuid.UUID(s.ID), CompanyID: uuid.UUID(s.CompanyID), Code: s.Code, Name: s.Name,
		TaxType: string(s.TaxType), TaxID: s.TaxID, BranchNo: s.BranchNo, Address: s.Address, Phone: s.Phone,
		BankName: s.Bank.BankName, BankAccountNo: s.Bank.AccountNo, BankAccountName: s.Bank.AccountName,
		WhtRate: s.WhtRate, Note: s.Note, Status: string(s.Status)}
}

func ContractorState(m models.ContractorModel) entities.ContractorState {
	return entities.ContractorState{ID: vo.ContractorID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), ContractorData: entities.ContractorData{
		Code: m.Code, Name: m.Name, TaxType: vo.TaxType(m.TaxType), TaxID: m.TaxID, BranchNo: m.BranchNo, Address: m.Address,
		Phone: m.Phone, Bank: entities.BankAccount{BankName: m.BankName, AccountNo: m.BankAccountNo, AccountName: m.BankAccountName},
		WhtRate: m.WhtRate, Note: m.Note, Status: vo.Status(m.Status)}}
}

func ContractorToEntity(m models.ContractorModel) *entities.Contractor {
	return entities.RehydrateContractor(ContractorState(m))
}

// ---------- อัตรา ----------

func RateToModel(r *entities.Rate) models.RateModel {
	s := r.State()
	return models.RateModel{ID: uuid.UUID(s.ID), CompanyID: uuid.UUID(s.CompanyID), ContractorID: uuid.UUID(s.ContractorID),
		ProjectSiteID: optUUID(s.ProjectSiteID), EffectiveFrom: s.EffectiveFrom, DailyRate: s.DailyRate, OtHourlyRate: s.OtHourlyRate, Note: s.Note}
}

func RateToEntity(m models.RateModel) *entities.Rate {
	return entities.RehydrateRate(entities.RateState{ID: vo.RateID(m.ID), CompanyID: vo.CompanyID(m.CompanyID),
		ContractorID: vo.ContractorID(m.ContractorID), RateData: entities.RateData{ProjectSiteID: optID[vo.ProjectSiteID](m.ProjectSiteID),
			EffectiveFrom: DateOnly(m.EffectiveFrom), DailyRate: m.DailyRate, OtHourlyRate: m.OtHourlyRate, Note: m.Note}})
}

// ---------- งานเหมา ----------

func JobToModel(j *entities.Job) models.JobModel {
	s := j.State()
	return models.JobModel{ID: uuid.UUID(s.ID), CompanyID: uuid.UUID(s.CompanyID), ContractorID: uuid.UUID(s.ContractorID),
		ProjectSiteID: uuid.UUID(s.ProjectSiteID), WorkDate: s.Date, Description: s.Description, Quantity: s.Quantity, Unit: s.Unit,
		UnitPrice: s.UnitPrice, Amount: s.Amount}
}

func JobToEntity(m models.JobModel) *entities.Job {
	return entities.RehydrateJob(entities.JobState{ID: vo.JobID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), Amount: m.Amount,
		JobData: entities.JobData{ContractorID: vo.ContractorID(m.ContractorID), ProjectSiteID: vo.ProjectSiteID(m.ProjectSiteID),
			Date: DateOnly(m.WorkDate), Description: m.Description, Quantity: m.Quantity, Unit: m.Unit, UnitPrice: m.UnitPrice}})
}

// ---------- ประเภทเงินบวก / หัก ----------

func AdjustmentTypeToModel(t *entities.AdjustmentType) models.AdjustmentTypeModel {
	s := t.State()
	return models.AdjustmentTypeModel{ID: uuid.UUID(s.ID), CompanyID: uuid.UUID(s.CompanyID), Code: s.Code, Name: s.Name,
		Kind: string(s.Kind), AccountID: uuid.UUID(s.AccountID), Status: string(s.Status)}
}

func AdjustmentTypeState(m models.AdjustmentTypeModel) entities.AdjustmentTypeState {
	return entities.AdjustmentTypeState{ID: vo.AdjustmentTypeID(m.ID), CompanyID: vo.CompanyID(m.CompanyID),
		AdjustmentTypeData: entities.AdjustmentTypeData{Code: m.Code, Name: m.Name, Kind: vo.AdjustmentKind(m.Kind),
			AccountID: vo.AccountID(m.AccountID), Status: vo.Status(m.Status)}}
}

// ---------- ใบสรุปค่าแรง ----------

// PayRunToModel: หัวเอกสาร (ใบรายคน / เงินบวก-หัก บันทึกแยกใน repository)
func PayRunToModel(r *entities.PayRun) models.PayRunModel {
	s := r.State()
	t := s.Totals
	m := models.PayRunModel{ID: uuid.UUID(s.ID), CompanyID: uuid.UUID(s.CompanyID), DocumentNo: s.DocumentNo,
		PeriodStart: s.Period.Start(), PeriodEnd: s.Period.End(), Description: s.Description, Status: string(s.Status),
		Days: t.Days, OtHours: t.OtHours, Labor: t.Labor, Ot: t.Ot, LumpSum: t.LumpSum, Additions: t.Additions, Deductions: t.Deductions,
		Advance: t.Advance, Net: t.Net,
		CreatedBy: uuid.UUID(s.CreatedBy), ApprovedBy: optUUID(s.ApprovedBy), ApprovedAt: s.ApprovedAt,
		CancelledBy: optUUID(s.CancelledBy), CancelledAt: s.CancelledAt}
	if p := s.Posting; p != nil {
		j, l, a := uuid.UUID(p.JournalID), uuid.UUID(p.LaborAccountID), uuid.UUID(p.PayableAccountID)
		m.JournalID, m.LaborAccountID, m.PayableAccountID, m.EntryID, m.EntryNo = &j, &l, &a, optUUID(p.EntryID), p.EntryNo
	}
	return m
}

// PayRunToEntity: หัว + เงินบวก / หักที่กรอก + ใบรายคน (เฉพาะยอดจ่าย — ใช้ตอนยกเลิก)
func PayRunToEntity(m models.PayRunModel, adjustments []models.PayRunAdjustmentModel, slips []models.PaySlipModel) *entities.PayRun {
	s := entities.PayRunState{ID: vo.PayRunID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), DocumentNo: m.DocumentNo,
		Period: vo.PayPeriodOf(DateOnly(m.PeriodStart)), Description: m.Description, Status: vo.PayRunStatus(m.Status),
		Totals: entities.Totals{Days: m.Days, OtHours: m.OtHours, Labor: m.Labor, Ot: m.Ot, LumpSum: m.LumpSum, Additions: m.Additions,
			Deductions: m.Deductions, Advance: m.Advance, Net: m.Net},
		CreatedBy: vo.UserID(m.CreatedBy), ApprovedBy: optID[vo.UserID](m.ApprovedBy), ApprovedAt: m.ApprovedAt,
		CancelledBy: optID[vo.UserID](m.CancelledBy), CancelledAt: m.CancelledAt}
	if m.PayableAccountID != nil && m.JournalID != nil && m.LaborAccountID != nil {
		s.Posting = &entities.Posting{JournalID: vo.JournalID(*m.JournalID), LaborAccountID: vo.AccountID(*m.LaborAccountID),
			PayableAccountID: vo.AccountID(*m.PayableAccountID), EntryID: optID[vo.EntryID](m.EntryID), EntryNo: m.EntryNo}
	}
	for _, a := range adjustments {
		s.Adjustments = append(s.Adjustments, entities.Adjustment{ContractorID: vo.ContractorID(a.ContractorID),
			TypeID: vo.AdjustmentTypeID(a.TypeID), Amount: a.Amount, Note: a.Note})
	}
	for _, x := range slips {
		var sl entities.PaySlip
		sl.ID, sl.ContractorID, sl.Paid = vo.PaySlipID(x.ID), vo.ContractorID(x.ContractorID), x.Paid
		sl.Net = x.Net
		s.Slips = append(s.Slips, sl)
	}
	return entities.RehydratePayRun(s)
}

// ---------- เงินเบิก ----------

func AdvanceToModel(a *entities.Advance) models.AdvanceModel {
	s := a.State()
	return models.AdvanceModel{ID: uuid.UUID(s.ID), CompanyID: uuid.UUID(s.CompanyID), DocumentNo: s.DocumentNo, ContractorID: uuid.UUID(s.ContractorID),
		DocDate: s.Date, Amount: s.Amount, FundID: uuid.UUID(s.FundID), VoucherID: uuid.UUID(s.VoucherID), VoucherNo: s.VoucherNo, Note: s.Note,
		Status: string(s.Status), CreatedBy: uuid.UUID(s.CreatedBy), CancelledAt: s.CancelledAt}
}

func AdvanceToEntity(m models.AdvanceModel) *entities.Advance {
	return entities.RehydrateAdvance(entities.AdvanceState{ID: vo.AdvanceID(m.ID), CompanyID: vo.CompanyID(m.CompanyID), DocumentNo: m.DocumentNo,
		AdvanceData: entities.AdvanceData{ContractorID: vo.ContractorID(m.ContractorID), Date: DateOnly(m.DocDate), Amount: m.Amount,
			FundID: vo.FundID(m.FundID), Note: m.Note},
		VoucherID: vo.VoucherID(m.VoucherID), VoucherNo: m.VoucherNo, Status: vo.AdvanceStatus(m.Status), CreatedBy: vo.UserID(m.CreatedBy),
		CancelledAt: m.CancelledAt})
}

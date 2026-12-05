package usecases

import (
	"context"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/domain/entities"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
)

// ---------- ค่าตั้งเงินเดือน ----------

func (uc *PayrollUseCases) Settings(ctx context.Context, a dto.Actor) (dto.PayrollSettings, error) {
	return read(ctx, uc.base, a, vo.PermSettingsRead, func() (dto.PayrollSettings, error) {
		s, err := uc.payrollSettings(ctx, a.CompanyID)
		if err != nil {
			return dto.PayrollSettings{}, err
		}
		ref := func(id *vo.AccountID) *dto.Ref {
			if id == nil {
				return nil
			}
			return &dto.Ref{ID: id.String()}
		}
		out := dto.PayrollSettings{SalaryAccount: ref(s.SalaryAccountID), OtAccount: ref(s.OtAccountID), SSOExpenseAccount: ref(s.SSOExpenseAccountID),
			SSOPayableAccount: ref(s.SSOPayableAccountID), TaxPayableAccount: ref(s.TaxPayableAccountID), PFExpenseAccount: ref(s.PFExpenseAccountID),
			PFPayableAccount: ref(s.PFPayableAccountID), LoanAccount: ref(s.LoanAccountID), SalaryPayableAccount: ref(s.SalaryPayableAccount),
			SSORate: s.SSORate, SSOFloor: s.SSOFloor, SSOCeiling: s.SSOCeiling, SSOAccountNo: s.SSOAccountNo, SSOBranchNo: s.SSOBranchNo,
			WorkStart: s.WorkStart, LateDeduction: s.LateDeduction}
		return out, uc.accountRefs(ctx, a.CompanyID, []*dto.Ref{out.SalaryAccount, out.OtAccount, out.SSOExpenseAccount, out.SSOPayableAccount,
			out.TaxPayableAccount, out.PFExpenseAccount, out.PFPayableAccount, out.LoanAccount, out.SalaryPayableAccount})
	})
}

func (uc *PayrollUseCases) SaveSettings(ctx context.Context, in dto.PayrollSettingsInput) (dto.PayrollSettings, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermSettingsManage, func(ctx context.Context, _ int) error {
		s := in.Settings
		if err := s.Validate(); err != nil {
			return err
		}
		var ids []vo.AccountID
		for _, id := range []*vo.AccountID{s.SalaryAccountID, s.OtAccountID, s.SSOExpenseAccountID, s.SSOPayableAccountID, s.TaxPayableAccountID,
			s.PFExpenseAccountID, s.PFPayableAccountID, s.LoanAccountID, s.SalaryPayableAccount} {
			if id != nil {
				ids = append(ids, *id)
			}
		}
		if err := uc.checkAccounts(ctx, in.CompanyID, ids); err != nil {
			return err
		}
		return uc.paySettings.Save(ctx, in.CompanyID, s)
	})
	if err != nil {
		return dto.PayrollSettings{}, err
	}
	return uc.Settings(ctx, in.Actor)
}

// รหัสผังบัญชีมาตรฐานของค่าตั้งเงินเดือน
const (
	codeSalary        = "5301000000" // เงินเดือนและค่าแรงพนักงานบริหาร
	codeOt            = "5303000000"
	codeSSOExpense    = "5304000000"
	codeSSOPayable    = "2102020400"
	codeTaxPND1       = "2102021300"
	codePFExpense     = "5305000000"
	codePFPayable     = "2102021400"
	codeEmployeeLoan  = "1104020000"
	codeSalaryPayable = "2102021200"
	codeMiscIncome    = "4206000000"
)

// provisionPayroll ตั้งค่าเงินเดือน + ประเภทลา / เงินได้-เงินหักมาตรฐาน (ใน transaction ของผู้เรียก)
func (b base) provisionPayroll(ctx context.Context, companyID vo.CompanyID) error {
	accounts, err := b.ledger.AccountsByCode(ctx, companyID, []string{codeSalary, codeOt, codeSSOExpense, codeSSOPayable, codeTaxPND1,
		codePFExpense, codePFPayable, codeEmployeeLoan, codeSalaryPayable, codeMiscIncome})
	if err != nil {
		return err
	}
	s := entities.DefaultPayrollSettings()
	s.SalaryAccountID, s.OtAccountID = pick(accounts, codeSalary), pick(accounts, codeOt)
	s.SSOExpenseAccountID, s.SSOPayableAccountID = pick(accounts, codeSSOExpense), pick(accounts, codeSSOPayable)
	s.TaxPayableAccountID, s.PFExpenseAccountID, s.PFPayableAccountID = pick(accounts, codeTaxPND1), pick(accounts, codePFExpense), pick(accounts, codePFPayable)
	s.LoanAccountID, s.SalaryPayableAccount = pick(accounts, codeEmployeeLoan), pick(accounts, codeSalaryPayable)
	if err := b.paySettings.Save(ctx, companyID, s); err != nil {
		return err
	}
	for _, t := range []entities.LeaveTypeState{
		{Code: "SICK", Name: "ลาป่วย", Paid: true, Quota: decimal.NewFromInt(30)},
		{Code: "PERSONAL", Name: "ลากิจ", Paid: true, Quota: decimal.NewFromInt(3)},
		{Code: "VACATION", Name: "ลาพักร้อน", Paid: true, Quota: decimal.NewFromInt(6)},
		{Code: "UNPAID", Name: "ลาไม่รับค่าจ้าง", Paid: false, Quota: decimal.Zero},
	} {
		t.ID, t.CompanyID = vo.NewID[vo.LeaveTypeID](), companyID
		if err := t.Validate(); err != nil {
			return err
		}
		if err := b.leaveTypes.Create(ctx, t); err != nil {
			return err
		}
	}
	if s.SalaryAccountID == nil {
		return nil
	}
	misc := s.SalaryAccountID
	if m := pick(accounts, codeMiscIncome); m != nil {
		misc = m
	}
	for _, t := range []entities.IncomeTypeState{
		{Code: "POSITION", Name: "ค่าตำแหน่ง", Kind: vo.IncomeEarning, Taxable: true, SSO: true, AccountID: *s.SalaryAccountID},
		{Code: "DILIGENCE", Name: "เบี้ยขยัน", Kind: vo.IncomeEarning, Taxable: true, SSO: true, AccountID: *s.SalaryAccountID},
		{Code: "COMMISSION", Name: "ค่าคอมมิชชั่น", Kind: vo.IncomeEarning, Taxable: true, SSO: true, AccountID: *s.SalaryAccountID},
		{Code: "BONUS", Name: "โบนัส", Kind: vo.IncomeEarning, Taxable: true, Irregular: true, AccountID: *s.SalaryAccountID},
		{Code: "FINE", Name: "หักค่าปรับ", Kind: vo.IncomeDeduction, AccountID: *misc},
	} {
		t.ID, t.CompanyID = vo.NewID[vo.IncomeTypeID](), companyID
		if err := t.Validate(); err != nil {
			return err
		}
		if err := b.incomeTypes.Create(ctx, t); err != nil {
			return err
		}
	}
	return nil
}

// ---------- ประเภทเงินได้ / เงินหัก ----------

func (uc *PayrollUseCases) incomeTypeView(ctx context.Context, companyID vo.CompanyID, rows []entities.IncomeTypeState) ([]dto.IncomeType, error) {
	out := make([]dto.IncomeType, len(rows))
	refs := make([]*dto.Ref, len(rows))
	for i, t := range rows {
		out[i] = dto.IncomeType{ID: t.ID.String(), Code: t.Code, Name: t.Name, Kind: t.Kind, Taxable: t.Taxable, SSO: t.SSO, Irregular: t.Irregular,
			Account: dto.Ref{ID: t.AccountID.String()}, Status: t.Status}
		refs[i] = &out[i].Account
	}
	return out, uc.accountRefs(ctx, companyID, refs)
}

func (uc *PayrollUseCases) IncomeTypes(ctx context.Context, a dto.Actor) ([]dto.IncomeType, error) {
	return read(ctx, uc.base, a, vo.PermPayrollRead, func() ([]dto.IncomeType, error) {
		rows, err := uc.incomeTypes.All(ctx, a.CompanyID)
		if err != nil {
			return nil, err
		}
		return uc.incomeTypeView(ctx, a.CompanyID, rows)
	})
}

func (uc *PayrollUseCases) SaveIncomeType(ctx context.Context, in dto.IncomeTypeInput, id *vo.IncomeTypeID) (dto.IncomeType, error) {
	t := in.Data
	t.CompanyID = in.CompanyID
	err := uc.writeWith(ctx, in.Actor, vo.PermSettingsManage, func(ctx context.Context, _ int) error {
		if err := t.Validate(); err != nil {
			return err
		}
		if err := uc.checkAccounts(ctx, in.CompanyID, []vo.AccountID{t.AccountID}); err != nil {
			return err
		}
		if id == nil {
			t.ID = vo.NewID[vo.IncomeTypeID]()
			return uc.incomeTypes.Create(ctx, t)
		}
		if _, err := uc.incomeTypes.Find(ctx, in.CompanyID, *id); err != nil {
			return err
		}
		t.ID = *id
		return uc.incomeTypes.Update(ctx, t)
	})
	if err != nil {
		return dto.IncomeType{}, err
	}
	out, err := uc.incomeTypeView(ctx, in.CompanyID, []entities.IncomeTypeState{t})
	if err != nil {
		return dto.IncomeType{}, err
	}
	return out[0], nil
}

func (uc *PayrollUseCases) DeleteIncomeType(ctx context.Context, a dto.Actor, id vo.IncomeTypeID) error {
	return uc.writeWith(ctx, a, vo.PermSettingsManage, func(ctx context.Context, _ int) error { return uc.incomeTypes.Delete(ctx, a.CompanyID, id) })
}

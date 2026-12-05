package usecases

import (
	"context"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/application/ports"
	domain "apexis/backend/internal/modules/hr/domain/errors"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// ---------- เงินกู้ / เบิกล่วงหน้าพนักงาน (จ่ายจากเงินสดย่อย, ผ่อนหักในงวดเงินเดือน) ----------

func (uc *PayrollUseCases) Loans(ctx context.Context, a dto.Actor, f dto.LoanFilter) (listing.Result[dto.Loan], error) {
	return read(ctx, uc.base, a, vo.PermPayrollRead, func() (listing.Result[dto.Loan], error) { return uc.loans.List(ctx, a.CompanyID, f) })
}

func (uc *PayrollUseCases) Loan(ctx context.Context, a dto.Actor, id vo.LoanID) (dto.Loan, error) {
	return read(ctx, uc.base, a, vo.PermPayrollRead, func() (dto.Loan, error) { return uc.loans.Get(ctx, a.CompanyID, id) })
}

// CreateLoan ใน transaction เดียว: บัญชีเงินให้กู้ยืม -> พนักงาน active -> เลขที่ (LN) -> ใบสำคัญจ่ายเงินสดย่อย -> บันทึก
func (uc *PayrollUseCases) CreateLoan(ctx context.Context, in dto.LoanInput) (dto.Loan, error) {
	l := in.Data
	err := uc.writeWith(ctx, in.Actor, vo.PermPayrollManage, func(ctx context.Context, dec int) error {
		if err := l.Validate(dec); err != nil {
			return err
		}
		s, err := uc.payrollSettings(ctx, in.CompanyID)
		if err != nil {
			return err
		}
		if s.LoanAccountID == nil {
			return wrap(domain.ErrSettingsMissing, "loan_account_id")
		}
		found, err := uc.employees.States(ctx, in.CompanyID, []vo.EmployeeID{l.EmployeeID})
		if err != nil {
			return err
		}
		e, ok := found[l.EmployeeID]
		if !ok {
			return wrap(domain.ErrEmployeeNotFound, l.EmployeeID.String())
		}
		if e.Status != vo.StatusActive {
			return wrap(domain.ErrEmployeeInactive, e.Code)
		}
		if l.DocumentNo, err = uc.number(ctx, in.CompanyID, vo.DocLoan, l.Date); err != nil {
			return err
		}
		l.ID, l.CompanyID, l.Status, l.CreatedBy = vo.NewID[vo.LoanID](), in.CompanyID, vo.AdvanceActive, in.UserID
		desc := "เงินกู้ / เบิกล่วงหน้าพนักงาน " + l.DocumentNo + " " + e.Code + " " + e.FullName()
		if l.Note != "" {
			desc += " — " + l.Note
		}
		if l.VoucherID, l.VoucherNo, err = uc.pettyCash.Issue(ctx, in.CompanyID, in.UserID, ports.PettyCashVoucher{FundID: l.FundID, Date: l.Date,
			PayeeName: e.FullName(), PayeeTaxID: e.NationalID, AccountID: *s.LoanAccountID, Description: desc, Amount: l.Amount}); err != nil {
			return err
		}
		return uc.loans.Create(ctx, l)
	})
	if err != nil {
		return dto.Loan{}, err
	}
	return uc.loans.Get(ctx, in.CompanyID, l.ID)
}

// CancelLoan: ยังไม่ถูกหักในงวดที่อนุมัติ + ยกเลิกใบสำคัญจ่ายเงินสดย่อย
func (uc *PayrollUseCases) CancelLoan(ctx context.Context, a dto.Actor, id vo.LoanID) (dto.Loan, error) {
	err := uc.writeWith(ctx, a, vo.PermPayrollManage, func(ctx context.Context, _ int) error {
		l, err := uc.loans.FindForUpdate(ctx, a.CompanyID, id)
		if err != nil {
			return err
		}
		if l.Status == vo.AdvanceCancelled {
			return domain.ErrAlreadyCancelled
		}
		deducted, err := uc.loans.Deducted(ctx, a.CompanyID, id)
		if err != nil {
			return err
		}
		if deducted.IsPositive() {
			return domain.ErrLoanDeducted
		}
		if err := uc.pettyCash.Cancel(ctx, a.CompanyID, l.VoucherID); err != nil {
			return err
		}
		now := uc.now()
		l.Status, l.CancelledAt = vo.AdvanceCancelled, &now
		return uc.loans.SaveStatus(ctx, l)
	})
	if err != nil {
		return dto.Loan{}, err
	}
	return uc.loans.Get(ctx, a.CompanyID, id)
}

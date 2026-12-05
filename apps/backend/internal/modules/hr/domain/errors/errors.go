// Package domainerrors เก็บ error ของ hr ไว้เป็น package ล่างสุด
// ทุกที่ import ด้วย alias "domain" — error ที่ระบุว่า "detailed" ถูก wrap ด้วยรายละเอียดที่ปลอดภัยต่อการแสดง
package domainerrors

import "errors"

// รูปแบบข้อมูลไม่ถูกต้อง (400)
var (
	ErrInvalidID      = errors.New("invalid id")
	ErrInvalidCode    = errors.New("invalid code")
	ErrInvalidName    = errors.New("invalid name")
	ErrInvalidText    = errors.New("text is too long")
	ErrInvalidStatus  = errors.New("invalid status")
	ErrInvalidKind    = errors.New("invalid kind")
	ErrInvalidDate    = errors.New("invalid date")
	ErrInvalidTaxID   = errors.New("tax id must be 13 digits")
	ErrInvalidBranch  = errors.New("branch number must be 5 digits")
	ErrInvalidAmount  = errors.New("invalid amount")          // detailed
	ErrInvalidEntry   = errors.New("invalid timesheet entry") // detailed
	ErrInvalidPeriod  = errors.New("a pay period starts on day 1 or 16 of a month")
	ErrInvalidRange   = errors.New("date range must be 1 to 31 days")
	ErrInvalidWhtRate = errors.New("withholding tax rate must be 0 to 100")
)

// ไม่พบ (404)
var (
	ErrContractorNotFound     = errors.New("contractor not found") // detailed
	ErrRateNotFound           = errors.New("rate not found")
	ErrJobNotFound            = errors.New("lump-sum job not found")
	ErrAdjustmentTypeNotFound = errors.New("adjustment type not found") // detailed
	ErrPayRunNotFound         = errors.New("pay run not found")
	ErrPaySlipNotFound        = errors.New("pay slip not found") // detailed
	ErrAdvanceNotFound        = errors.New("advance not found")
)

// ขัดแย้งกับข้อมูลที่มีอยู่ (409)
var (
	ErrCodeExists            = errors.New("code already exists")
	ErrTaxIDExists           = errors.New("another contractor has this tax id")
	ErrRateExists            = errors.New("a rate with the same project and effective date already exists")
	ErrOtherProjectSameDay   = errors.New("contractor already works at another project on this date") // detailed
	ErrPayRunExists          = errors.New("this pay period already has a pay run")
	ErrDocumentNoUsed        = errors.New("document number already used")
	ErrAdjustmentTypeInUse   = errors.New("adjustment type is used by pay runs")
	ErrDuplicateContractorIn = errors.New("contractor appears more than once on the same date") // detailed
)

// ผิดกฎธุรกิจ (422)
var (
	ErrCompanyInactive        = errors.New("company is inactive")
	ErrContractorInactive     = errors.New("contractor is inactive")                          // detailed
	ErrProjectNotFound        = errors.New("project site not found")                          // detailed
	ErrProjectNotActive       = errors.New("project site is not active")                      // detailed
	ErrDateOutsideProject     = errors.New("date is outside the project period")              // detailed
	ErrPeriodLocked           = errors.New("the pay period of this date is already approved") // detailed
	ErrAdjustmentTypeInactive = errors.New("adjustment type is inactive")                     // detailed
	ErrContractorNotInRun     = errors.New("contractor has no work in this pay period")       // detailed
	ErrRateMissing            = errors.New("no wage rate covers the work date")               // detailed
	ErrNegativeNet            = errors.New("net pay is negative")                             // detailed
	ErrPayRunEmpty            = errors.New("the pay period has no work to pay")
	ErrPayRunNotDraft         = errors.New("pay run is not a draft")
	ErrPayRunNotApproved      = errors.New("pay run is not approved") // detailed
	ErrAlreadyCancelled       = errors.New("pay run is already cancelled")
	ErrPayRunPaid             = errors.New("pay run has payments; cancel the payments in finance first")
	ErrOverpaid               = errors.New("amount exceeds the outstanding pay")               // detailed
	ErrSlipOtherContractor    = errors.New("pay slip belongs to a different contractor")       // detailed
	ErrPaymentBeforePeriodEnd = errors.New("payment date is before the end of the pay period") // detailed
	ErrMixedPayableAccounts   = errors.New("pay slips use different payable accounts; pay them separately")
	ErrNoFiscalPeriod         = errors.New("no fiscal period covers the date")
	ErrSettingsMissing        = errors.New("hr settings are incomplete")               // detailed
	ErrAccountInvalid         = errors.New("account is not a postable active account") // detailed
	ErrJournalInvalid         = errors.New("journal is not usable")
	ErrAdvanceDeducted        = errors.New("advance has been deducted in a pay run; cancel the pay run first")
)

// เงินเดือนพนักงาน
var (
	ErrInvalidTime          = errors.New("time must be HH:MM")                                   // 400
	ErrInvalidLeave         = errors.New("invalid leave")                                        // 400 detailed
	ErrInvalidAllowance     = errors.New("invalid tax allowance")                                // 400 detailed
	ErrEmployeeNotFound     = errors.New("employee not found")                                   // 404 detailed
	ErrLeaveTypeNotFound    = errors.New("leave type not found")                                 // 404 detailed
	ErrLeaveNotFound        = errors.New("leave not found")                                      // 404
	ErrIncomeTypeNotFound   = errors.New("income type not found")                                // 404 detailed
	ErrLoanNotFound         = errors.New("loan not found")                                       // 404
	ErrPayrollRunNotFound   = errors.New("payroll run not found")                                // 404
	ErrDepartmentNotFound   = errors.New("department not found")                                 // 422 detailed
	ErrNationalIDExists     = errors.New("another employee has this national id")                // 409
	ErrSalaryExists         = errors.New("a salary with the same effective date already exists") // 409
	ErrLeaveOverlap         = errors.New("leave overlaps another leave of the employee")         // 409 detailed
	ErrPayrollRunExists     = errors.New("this payroll period already has a payroll run")        // 409
	ErrIncomeTypeInUse      = errors.New("income type is used by payroll runs")                  // 409
	ErrLeaveTypeInUse       = errors.New("leave type is used by leaves")                         // 409
	ErrEmployeeInactive     = errors.New("employee is inactive")                                 // 422 detailed
	ErrSalaryMissing        = errors.New("no salary covers the payroll period")                  // 422 detailed
	ErrPayrollLocked        = errors.New("the payroll period of this date is already approved")  // 422 detailed
	ErrPayrollNotDraft      = errors.New("payroll run is not a draft")
	ErrPayrollNotApproved   = errors.New("payroll run is not approved")
	ErrPayrollPaid          = errors.New("payroll run has been paid; cancel the payment in finance first")
	ErrPayrollEmpty         = errors.New("no employee to pay in this period")
	ErrPayrollNegative      = errors.New("net pay of an employee is negative") // detailed
	ErrLoanDeducted         = errors.New("loan has been deducted in a payroll run; cancel the payroll run first")
	ErrEmployeeNotInRun     = errors.New("employee is not paid in this payroll run") // detailed
	ErrPaymentBeforePayroll = errors.New("payment date is before the end of the payroll period")
)

var ErrForbidden = errors.New("permission denied")

var all = []error{
	ErrInvalidID, ErrInvalidCode, ErrInvalidName, ErrInvalidText, ErrInvalidStatus, ErrInvalidKind, ErrInvalidDate,
	ErrInvalidTaxID, ErrInvalidBranch, ErrInvalidAmount, ErrInvalidEntry, ErrInvalidPeriod, ErrInvalidRange, ErrInvalidWhtRate,
	ErrContractorNotFound, ErrRateNotFound, ErrJobNotFound, ErrAdjustmentTypeNotFound, ErrPayRunNotFound, ErrPaySlipNotFound,
	ErrAdvanceNotFound, ErrAdvanceDeducted,
	ErrInvalidTime, ErrInvalidLeave, ErrInvalidAllowance, ErrEmployeeNotFound, ErrLeaveTypeNotFound, ErrLeaveNotFound,
	ErrIncomeTypeNotFound, ErrLoanNotFound, ErrPayrollRunNotFound, ErrDepartmentNotFound, ErrNationalIDExists, ErrSalaryExists, ErrLeaveOverlap,
	ErrPayrollRunExists, ErrIncomeTypeInUse, ErrLeaveTypeInUse, ErrEmployeeInactive, ErrSalaryMissing, ErrPayrollLocked,
	ErrPayrollNotDraft, ErrPayrollNotApproved, ErrPayrollPaid, ErrPayrollEmpty, ErrPayrollNegative, ErrLoanDeducted,
	ErrEmployeeNotInRun, ErrPaymentBeforePayroll,
	ErrCodeExists, ErrTaxIDExists, ErrRateExists, ErrOtherProjectSameDay, ErrPayRunExists, ErrDocumentNoUsed,
	ErrAdjustmentTypeInUse, ErrDuplicateContractorIn,
	ErrCompanyInactive, ErrContractorInactive, ErrProjectNotFound, ErrProjectNotActive, ErrDateOutsideProject, ErrPeriodLocked,
	ErrAdjustmentTypeInactive, ErrContractorNotInRun, ErrRateMissing, ErrNegativeNet, ErrPayRunEmpty, ErrPayRunNotDraft,
	ErrPayRunNotApproved, ErrAlreadyCancelled, ErrPayRunPaid, ErrOverpaid, ErrSlipOtherContractor, ErrPaymentBeforePeriodEnd,
	ErrMixedPayableAccounts, ErrNoFiscalPeriod, ErrSettingsMissing, ErrAccountInvalid, ErrJournalInvalid, ErrForbidden,
}

// IsBusiness: err เป็นการปฏิเสธด้วยกฎธุรกิจของ module นี้ (public API ใช้แปลงเป็น integration.ErrRejected)
func IsBusiness(err error) bool {
	for _, e := range all {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

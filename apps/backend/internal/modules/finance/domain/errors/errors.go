// Package domainerrors เก็บ error ของ finance — import ด้วย alias "domain"
package domainerrors

import "errors"

// 400
var (
	ErrInvalidID             = errors.New("invalid id")
	ErrInvalidCode           = errors.New("invalid code")
	ErrInvalidName           = errors.New("invalid name")
	ErrInvalidText           = errors.New("text is too long")
	ErrInvalidStatus         = errors.New("invalid status")
	ErrInvalidType           = errors.New("type must be cash or bank")
	ErrInvalidAccountNo      = errors.New("bank account number may contain only digits and - (up to 30)")
	ErrBankDetails           = errors.New("bank accounts require bank_name and account_no")
	ErrInvalidDate           = errors.New("invalid date")
	ErrInvalidKind           = errors.New("invalid document kind")
	ErrInvalidTaxType        = errors.New("tax_type must be individual or juristic")
	ErrInvalidWhtRate        = errors.New("withholding tax rate must be more than 0 and at most 100 with at most 2 decimal places")
	ErrInvalidIncomeType     = errors.New("income_type must be one of 40_1, 40_2, 40_3, 40_4a, 40_4b, 3_tres, other")
	ErrInvalidReceipt        = errors.New("invalid receipt")  // detailed
	ErrInvalidPayment        = errors.New("invalid payment")  // detailed
	ErrInvalidTransfer       = errors.New("invalid transfer") // detailed
	ErrInvalidTaxForm        = errors.New("form must be pnd3, pnd53 or pp30")
	ErrInvalidMonth          = errors.New("month must be YYYY-MM")
	ErrInvalidTaxFiling      = errors.New("invalid tax filing")                          // detailed
	ErrInvalidStatement      = errors.New("invalid statement line")                      // detailed
	ErrInvalidMatch          = errors.New("invalid match")                               // detailed
	ErrInvalidStatementEntry = errors.New("invalid ledger entry for the statement line") // detailed
	ErrInvalidPeriod         = errors.New("invalid period")
	ErrInvalidOpening        = errors.New("invalid reconciliation opening") // detailed
)

// 404
var (
	ErrCashAccountNotFound = errors.New("cash / bank account not found") // detailed
	ErrReceiptNotFound     = errors.New("receipt not found")
	ErrPaymentNotFound     = errors.New("payment not found")
	ErrTransferNotFound    = errors.New("transfer not found")
	ErrWhtTypeNotFound     = errors.New("withholding tax type not found") // detailed
	ErrTaxFilingNotFound   = errors.New("tax filing not found")
	ErrStatementNotFound   = errors.New("statement line not found") // detailed
	ErrImportNotFound      = errors.New("statement import not found")
	ErrMatchNotFound       = errors.New("match not found")
	ErrReconcileNotFound   = errors.New("bank reconciliation not found")
	ErrBookLineNotFound    = errors.New("ledger line not found on the bank account") // detailed
	ErrOpeningNotFound     = errors.New("reconciliation opening not found")
	ErrOpeningItemNotFound = errors.New("opening item not found") // detailed
)

// 409
var (
	ErrCodeExists      = errors.New("code already exists")
	ErrDocumentNoUsed  = errors.New("document number is already used (check the document number format)")
	ErrTaxFilingExists = errors.New("this form is already filed for the month (cancel the filing first)")
	ErrLineMatched     = errors.New("line is already matched") // detailed
	ErrOpeningMatched  = errors.New("an opening item is matched (unmatch it first)")
)

// 422
var (
	ErrCompanyInactive    = errors.New("company is inactive (read-only)")
	ErrAccountInvalid     = errors.New("GL account cannot be used for posting (not found, header or inactive)") // detailed
	ErrJournalInvalid     = errors.New("journal cannot be used (not found or inactive)")
	ErrSettingsMissing    = errors.New("finance settings are incomplete") // detailed
	ErrInactiveRef        = errors.New("referenced record is inactive")   // detailed
	ErrAlreadyCancelled   = errors.New("document is already cancelled")
	ErrNoFiscalPeriod     = errors.New("no fiscal period covers the date")
	ErrPeriodClosed       = errors.New("fiscal period is closed")
	ErrPayeeTaxIDRequired = errors.New("withholding tax requires the payee tax id and tax type")

	ErrNotBankAccount           = errors.New("bank reconciliation needs a bank account")
	ErrMatchUnbalanced          = errors.New("statement and ledger amounts of the match are not equal")
	ErrMonthReconciled          = errors.New("the month is already reconciled (reopen it first)")
	ErrMonthNotNext             = errors.New("reconcile the month after the latest reconciled month") // detailed
	ErrStatementBalance         = errors.New("statement balance does not equal the statement lines")  // detailed
	ErrReconcileNotLatest       = errors.New("only the latest reconciliation can be reopened")
	ErrReconcileUnbalanced      = errors.New("reconciliation does not balance — refresh and try again")
	ErrImportHasMatches         = errors.New("lines of the import are matched or reconciled")
	ErrStatementEntryUnbalanced = errors.New("ledger entry does not balance with the statement line") // detailed

	ErrOpeningMismatch    = errors.New("opening does not match the book balance")
	ErrOpeningReconciled  = errors.New("a reconciliation after the opening date is closed (reopen it first)")
	ErrOpeningSplitsMatch = errors.New("a match has lines on both sides of the opening date (unmatch it first)")
	ErrMonthBeforeOpening = errors.New("the month ends on or before the reconciliation opening date")
	ErrLineBeforeOpening  = errors.New("line is on or before the reconciliation opening date")
)

var ErrForbidden = errors.New("permission denied")

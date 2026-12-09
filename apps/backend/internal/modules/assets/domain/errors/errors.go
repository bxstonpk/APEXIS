// Package domainerrors เก็บ error ของ assets (ทรัพย์สินถาวร) ไว้เป็น package ล่างสุด
// ทุกที่ import ด้วย alias "domain" — error ที่ระบุว่า "detailed" ถูก wrap ด้วยรายละเอียดที่ปลอดภัยต่อการแสดง
package domainerrors

import "errors"

// รูปแบบข้อมูลไม่ถูกต้อง (400)
var (
	ErrInvalidID     = errors.New("invalid id")
	ErrInvalidCode   = errors.New("invalid code")
	ErrInvalidName   = errors.New("invalid name")
	ErrInvalidText   = errors.New("text is too long")
	ErrInvalidStatus = errors.New("invalid status")
	ErrInvalidKind   = errors.New("invalid kind")
	ErrInvalidDate   = errors.New("invalid date")   // detailed
	ErrInvalidAmount = errors.New("invalid amount") // detailed
	ErrInvalidLife   = errors.New("invalid useful life")
	ErrInvalidPeriod = errors.New("invalid period")
)

// ไม่พบ (404)
var (
	ErrCategoryNotFound = errors.New("asset category not found")
	ErrAssetNotFound    = errors.New("fixed asset not found")
	ErrRunNotFound      = errors.New("depreciation run not found")
	ErrSourceNotFound   = errors.New("ledger line not found or not usable") // detailed
)

// ขัดแย้งกับข้อมูลที่มีอยู่ (409)
var (
	ErrCodeExists = errors.New("code already exists")
	ErrRunExists  = errors.New("the month already has a depreciation run")
)

// ผิดกฎธุรกิจ (422)
var (
	ErrCompanyInactive     = errors.New("company is inactive")
	ErrNoFiscalPeriod      = errors.New("no fiscal period covers the date")
	ErrSettingsMissing     = errors.New("fixed asset settings are incomplete")      // detailed
	ErrAccountInvalid      = errors.New("account is not a postable active account") // detailed
	ErrJournalInvalid      = errors.New("journal is not active")
	ErrDepartmentNotFound  = errors.New("department not found")
	ErrCategoryInactive    = errors.New("asset category is inactive")
	ErrCategoryAccounts    = errors.New("a depreciable category needs accumulated depreciation and expense accounts and a useful life")
	ErrSourceAccount       = errors.New("the ledger line is not on the category's cost account")
	ErrOverSource          = errors.New("cost is more than the unregistered amount of the ledger line") // detailed
	ErrSalvageTooHigh      = errors.New("salvage value must be less than cost")
	ErrOpeningTooHigh      = errors.New("opening accumulated depreciation is more than the depreciable amount")
	ErrInServiceBefore     = errors.New("in-service date is before the acquisition date")
	ErrAssetNotActive      = errors.New("fixed asset is not active")
	ErrAssetNotDisposed    = errors.New("fixed asset is not disposed")
	ErrAssetDepreciated    = errors.New("fixed asset already has posted depreciation")
	ErrRunCoversDate       = errors.New("a posted depreciation run covers the date") // detailed
	ErrDisposalBeforeStart = errors.New("disposal date is before the acquisition date")
	ErrRunNotLatest        = errors.New("only the latest depreciation run can be cancelled")
	ErrRunHasDisposals     = errors.New("assets in the run were disposed later — cancel the disposals first")
	ErrRunNotPosted        = errors.New("depreciation run is not posted")
	ErrRunBeforeLatest     = errors.New("the month is before the latest depreciation run") // detailed
	ErrNothingToDepreciate = errors.New("no depreciation for the month")
	ErrTransferUnchanged   = errors.New("department and location are unchanged")
)

var ErrForbidden = errors.New("permission denied")

var all = []error{
	ErrInvalidID, ErrInvalidCode, ErrInvalidName, ErrInvalidText, ErrInvalidStatus, ErrInvalidKind, ErrInvalidDate, ErrInvalidAmount,
	ErrInvalidLife, ErrInvalidPeriod,
	ErrCategoryNotFound, ErrAssetNotFound, ErrRunNotFound, ErrSourceNotFound,
	ErrCodeExists, ErrRunExists,
	ErrCompanyInactive, ErrNoFiscalPeriod, ErrSettingsMissing, ErrAccountInvalid, ErrJournalInvalid, ErrDepartmentNotFound,
	ErrCategoryInactive, ErrCategoryAccounts, ErrSourceAccount, ErrOverSource, ErrSalvageTooHigh, ErrOpeningTooHigh,
	ErrInServiceBefore, ErrAssetNotActive, ErrAssetNotDisposed, ErrAssetDepreciated, ErrRunCoversDate, ErrDisposalBeforeStart,
	ErrRunNotLatest, ErrRunHasDisposals, ErrRunNotPosted, ErrRunBeforeLatest, ErrNothingToDepreciate, ErrTransferUnchanged,
	ErrForbidden,
}

// IsBusiness: err เป็นการปฏิเสธด้วยกฎธุรกิจของ module นี้
func IsBusiness(err error) bool {
	for _, e := range all {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

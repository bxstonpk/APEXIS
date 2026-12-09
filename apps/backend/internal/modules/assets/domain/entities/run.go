package entities

import (
	"fmt"
	"slices"
	"time"

	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/assets/domain/errors"
	ds "apexis/backend/internal/modules/assets/domain/services"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
)

// RunLine คือค่าเสื่อมของทรัพย์สินหนึ่งรายการในรายการประจำเดือน (บัญชี / แผนก ณ วันที่ลง)
type RunLine struct {
	AssetID          vo.AssetID
	Amount           vo.Money
	ExpenseAccountID vo.AccountID
	AccumAccountID   vo.AccountID
	DepartmentID     *vo.DepartmentID
}

// Run คือรายการค่าเสื่อมราคาประจำเดือน (ลงบัญชีวันสิ้นเดือน) — เดือนละ 1 รายการที่ผ่านแล้ว, ลงเรียงเดือน
// ทรัพย์สินที่ขึ้นทะเบียนย้อนหลังได้ค่าเสื่อมสะสมที่ค้างในรายการเดือนถัดไป (catch-up)
type Run struct {
	ID          vo.RunID
	CompanyID   vo.CompanyID
	DocumentNo  string
	Year        int
	Month       int
	Date        time.Time
	Total       vo.Money
	Status      vo.RunStatus
	EntryID     vo.EntryID
	EntryNo     string
	Lines       []RunLine
	CreatedBy   vo.UserID
	CancelledAt *time.Time
}

// RunDate คือวันสิ้นเดือนของ (year, month) — เดือน 1-12, ปี 1900-9999
func RunDate(year, month int) (time.Time, error) {
	if month < 1 || month > 12 || year < 1900 || year > 9999 {
		return time.Time{}, domain.ErrInvalidPeriod
	}
	return vo.MonthEnd(year, time.Month(month)), nil
}

// PlanRun คำนวณค่าเสื่อมของเดือนจากทรัพย์สินที่ active (ไม่ลงบัญชี) — บรรทัดเรียงตามเลขที่ทรัพย์สิน
func PlanRun(year, month int, assets []*Asset, decimals int) ([]RunLine, vo.Money, error) {
	date, err := RunDate(year, month)
	if err != nil {
		return nil, decimal.Zero, err
	}
	sorted := slices.Clone(assets)
	slices.SortFunc(sorted, func(a, b *Asset) int {
		if a.AssetNo < b.AssetNo {
			return -1
		}
		if a.AssetNo > b.AssetNo {
			return 1
		}
		return 0
	})
	var lines []RunLine
	total := decimal.Zero
	for _, a := range sorted {
		due := a.DueThrough(date, decimals)
		if !due.IsPositive() || a.Accounts.Expense == nil || a.Accounts.Accum == nil {
			continue
		}
		lines = append(lines, RunLine{AssetID: a.ID, Amount: due, ExpenseAccountID: *a.Accounts.Expense, AccumAccountID: *a.Accounts.Accum,
			DepartmentID: a.Data.DepartmentID})
		total = total.Add(due)
	}
	return lines, total, nil
}

func NewRun(companyID vo.CompanyID, userID vo.UserID, documentNo string, year, month int, lines []RunLine, total vo.Money) (*Run, error) {
	date, err := RunDate(year, month)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, domain.ErrNothingToDepreciate
	}
	return &Run{ID: vo.NewID[vo.RunID](), CompanyID: companyID, DocumentNo: documentNo, Year: year, Month: month, Date: date,
		Total: total, Status: vo.RunPosted, Lines: lines, CreatedBy: userID}, nil
}

// JournalLines รวมบรรทัดตาม (บัญชีค่าเสื่อม, แผนก) ฝั่งเดบิต และบัญชีค่าเสื่อมสะสมฝั่งเครดิต
func (r *Run) JournalLines() []ds.JournalLine {
	type key struct {
		account vo.AccountID
		dept    vo.DepartmentID
		hasDept bool
	}
	debit := map[key]vo.Money{}
	var debitOrder []key
	credit := map[vo.AccountID]vo.Money{}
	var creditOrder []vo.AccountID
	for _, l := range r.Lines {
		k := key{account: l.ExpenseAccountID}
		if l.DepartmentID != nil {
			k.dept, k.hasDept = *l.DepartmentID, true
		}
		if _, ok := debit[k]; !ok {
			debitOrder = append(debitOrder, k)
			debit[k] = decimal.Zero
		}
		debit[k] = debit[k].Add(l.Amount)
		if _, ok := credit[l.AccumAccountID]; !ok {
			creditOrder = append(creditOrder, l.AccumAccountID)
			credit[l.AccumAccountID] = decimal.Zero
		}
		credit[l.AccumAccountID] = credit[l.AccumAccountID].Add(l.Amount)
	}
	desc := fmt.Sprintf("ค่าเสื่อมราคา %02d/%d", r.Month, r.Year)
	out := make([]ds.JournalLine, 0, len(debit)+len(credit))
	for _, k := range debitOrder {
		l := ds.JournalLine{AccountID: k.account, Debit: debit[k], Credit: decimal.Zero, Description: desc}
		if k.hasDept {
			d := k.dept
			l.DepartmentID = &d
		}
		out = append(out, l)
	}
	for _, a := range creditOrder {
		out = append(out, ds.JournalLine{AccountID: a, Debit: decimal.Zero, Credit: credit[a], Description: desc})
	}
	return out
}

func (r *Run) Cancel(now time.Time) error {
	if r.Status != vo.RunPosted {
		return domain.ErrRunNotPosted
	}
	r.Status, r.CancelledAt = vo.RunCancelled, &now
	return nil
}

// Package entities คือ entity ของ assets: ค่าตั้ง, หมวดทรัพย์สิน, ทรัพย์สินถาวร, รายการค่าเสื่อมราคาประจำเดือน
package entities

import (
	"fmt"

	domain "apexis/backend/internal/modules/assets/domain/errors"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
)

// Settings คือค่าตั้งการลงบัญชีของทรัพย์สินถาวร
//   - JournalID: สมุดรายวันของรายการค่าเสื่อม / การจำหน่าย (ตั้งอัตโนมัติ = สมุดรายวันทั่วไป GEN)
//   - DisposalAccountID: กำไร (ขาดทุน) จากการจำหน่ายสินทรัพย์ (ตั้งอัตโนมัติจากผังมาตรฐาน 6100000000)
//     ใบกำกับภาษีขายทรัพย์สินในระบบขายเครดิตบัญชีเดียวกัน — ผลต่างกับมูลค่าตามบัญชีคือกำไร / ขาดทุน
type Settings struct {
	JournalID         *vo.JournalID
	DisposalAccountID *vo.AccountID
}

func (s Settings) RequireJournal() (vo.JournalID, error) {
	if s.JournalID == nil {
		return vo.JournalID{}, fmt.Errorf("%w: journal_id", domain.ErrSettingsMissing)
	}
	return *s.JournalID, nil
}

func (s Settings) RequireDisposalAccount() (vo.AccountID, error) {
	if s.DisposalAccountID == nil {
		return vo.AccountID{}, fmt.Errorf("%w: disposal_account_id", domain.ErrSettingsMissing)
	}
	return *s.DisposalAccountID, nil
}

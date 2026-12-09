package entities

import (
	domain "apexis/backend/internal/modules/assets/domain/errors"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
)

// CategoryData คือหมวดทรัพย์สิน: บัญชีราคาทุน + (คิดค่าเสื่อม) บัญชีค่าเสื่อมสะสม / ค่าเสื่อมราคา และอายุการใช้งานเริ่มต้น
type CategoryData struct {
	Code             string
	Name             string
	CostAccountID    vo.AccountID
	Depreciable      bool
	AccumAccountID   *vo.AccountID
	ExpenseAccountID *vo.AccountID
	LifeMonths       int
	Status           vo.Status
}

type Category struct {
	ID        vo.CategoryID
	CompanyID vo.CompanyID
	Data      CategoryData
}

func normalizeCategory(d CategoryData) (CategoryData, error) {
	var err error
	if d.Code, err = vo.NewCode(d.Code); err != nil {
		return d, err
	}
	if d.Name, err = vo.NewName(d.Name, 200); err != nil {
		return d, err
	}
	if d.Status == "" {
		d.Status = vo.StatusActive
	}
	if !d.Depreciable {
		d.AccumAccountID, d.ExpenseAccountID, d.LifeMonths = nil, nil, 0
		return d, nil
	}
	if d.AccumAccountID == nil || d.ExpenseAccountID == nil || d.LifeMonths <= 0 {
		return d, domain.ErrCategoryAccounts
	}
	if d.LifeMonths > vo.MaxLifeMonths {
		return d, domain.ErrInvalidLife
	}
	return d, nil
}

func NewCategory(companyID vo.CompanyID, d CategoryData) (*Category, error) {
	d, err := normalizeCategory(d)
	if err != nil {
		return nil, err
	}
	return &Category{ID: vo.NewID[vo.CategoryID](), CompanyID: companyID, Data: d}, nil
}

// Update แก้หมวด (รหัสเดิม) — ทรัพย์สินที่ขึ้นทะเบียนแล้วเก็บบัญชีของตัวเองไว้ ไม่เปลี่ยนตาม
func (c *Category) Update(d CategoryData) error {
	d.Code = c.Data.Code
	d, err := normalizeCategory(d)
	if err != nil {
		return err
	}
	c.Data = d
	return nil
}

// AccountIDs คือบัญชีทั้งหมดของหมวด (ตรวจกับ ledger)
func (c *Category) AccountIDs() []vo.AccountID {
	out := []vo.AccountID{c.Data.CostAccountID}
	if c.Data.AccumAccountID != nil {
		out = append(out, *c.Data.AccumAccountID, *c.Data.ExpenseAccountID)
	}
	return out
}

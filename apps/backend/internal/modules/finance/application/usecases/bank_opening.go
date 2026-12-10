package usecases

import (
	"context"
	"time"

	"apexis/backend/internal/modules/finance/application/dto"
	"apexis/backend/internal/modules/finance/application/ports"
	"apexis/backend/internal/modules/finance/domain/entities"
	domain "apexis/backend/internal/modules/finance/domain/errors"
	vo "apexis/backend/internal/modules/finance/domain/value_objects"
)

// ---------- ยอดยกมาสำหรับกระทบยอด ----------
//
// บันทึก / แทนที่ / ลบ (ใน transaction เดียว ล็อกทะเบียนธนาคาร):
//   - ยอดตาม statement + รายการค้าง ต้องเท่ายอดบัญชีแยกประเภทของทะเบียน ณ วันที่ยกมา (ledger.Balances — บรรทัดที่ผ่านแล้วถึงวันที่)
//   - ไม่ได้เมื่อมีเดือนที่ปิดหลังวันที่ยกมา (เดิม / ใหม่) หรือรายการค้างถูกจับคู่แล้ว
//   - ไม่ได้เมื่อมีการจับคู่ที่คร่อมวันที่ยกมา (บรรทัดถึงวันที่ยกมาอยู่ในการจับคู่ที่ลงวันที่หลังวันที่ยกมา)

// latestPeriod: เดือนล่าสุดที่ปิดของทะเบียน (nil = ไม่มี)
func (u *ReconcileUseCases) latestPeriod(ctx context.Context, companyID vo.CompanyID, account vo.CashAccountID) (*vo.Period, error) {
	latest, err := u.bank.LatestClosed(ctx, companyID, account)
	if err != nil || latest == nil {
		return nil, err
	}
	return &latest.Period, nil
}

func (u *ReconcileUseCases) bookBalance(ctx context.Context, companyID vo.CompanyID, acct *entities.CashAccount, date time.Time) (vo.Money, error) {
	gl := acct.Data().GLAccountID
	b, err := u.ledger.Balances(ctx, companyID, []vo.GLAccountID{gl}, date)
	if err != nil {
		return vo.Money{}, err
	}
	return b[gl], nil
}

// Opening: ยังไม่มี = nil — ยอดตามบัญชีคำนวณ ณ เวลาที่อ่าน (รายการลงย้อนหลังทำให้ผลต่างไม่เป็น 0)
func (u *ReconcileUseCases) Opening(ctx context.Context, a dto.Actor, account vo.CashAccountID) (*dto.BankOpening, error) {
	return read(ctx, u.base, a, vo.PermReconciliationRead, func() (*dto.BankOpening, error) {
		acct, err := u.bankAccount(ctx, a.CompanyID, account, false)
		if err != nil {
			return nil, err
		}
		o, matched, err := u.bank.Opening(ctx, a.CompanyID, account)
		if err != nil || o == nil {
			return nil, err
		}
		latest, err := u.latestPeriod(ctx, a.CompanyID, account)
		if err != nil {
			return nil, err
		}
		book, err := u.bookBalance(ctx, a.CompanyID, acct, o.Date)
		if err != nil {
			return nil, err
		}
		d := o.Data()
		out := &dto.BankOpening{ID: o.ID.String(), Account: accountRef(acct), Date: o.Date, StatementBalance: o.StatementBalance,
			Items: make([]dto.OpeningItemRow, len(o.Items)), ItemsTotal: d.ItemsTotal(), BookBalance: book, Difference: book.Sub(d.Total()),
			Editable: entities.CheckOpeningEditable(latest, len(matched) > 0, o.Date) == nil, CreatedBy: o.CreatedBy, CreatedAt: o.CreatedAt,
			UpdatedBy: o.UpdatedBy, UpdatedAt: o.UpdatedAt}
		for i, it := range o.Items {
			out.Items[i] = dto.OpeningItemRow{ID: it.ID, Date: it.Data.Date, Description: it.Data.Description, Reference: it.Data.Reference,
				Amount: it.Data.Amount}
			if m, ok := matched[it.ID]; ok {
				out.Items[i].Match = &m
			}
		}
		return out, nil
	})
}

// BookBalance: ยอดบัญชีแยกประเภทของทะเบียน ณ วันที่ (ช่วยกรอกยอดยกมา)
func (u *ReconcileUseCases) BookBalance(ctx context.Context, a dto.Actor, account vo.CashAccountID, date time.Time) (dto.BookBalance, error) {
	return read(ctx, u.base, a, vo.PermReconciliationRead, func() (dto.BookBalance, error) {
		acct, err := u.bankAccount(ctx, a.CompanyID, account, false)
		if err != nil {
			return dto.BookBalance{}, err
		}
		b, err := u.bookBalance(ctx, a.CompanyID, acct, date)
		return dto.BookBalance{Date: date, Balance: b}, err
	})
}

// SaveOpening สร้าง หรือแทนที่ยอดยกมาทั้งก้อน (รายการค้างเดิมถูกแทนที่ทั้งหมด)
func (u *ReconcileUseCases) SaveOpening(ctx context.Context, in dto.OpeningInput) error {
	return u.writeWith(ctx, in.Actor, vo.PermReconciliationManage, func(ctx context.Context, s ports.CompanySettings) error {
		acct, err := u.bankAccount(ctx, in.CompanyID, in.CashAccountID, true)
		if err != nil {
			return err
		}
		data, err := entities.NormalizeOpening(in.Data, s.AmountDecimals)
		if err != nil {
			return err
		}
		existing, matched, err := u.bank.Opening(ctx, in.CompanyID, in.CashAccountID)
		if err != nil {
			return err
		}
		latest, err := u.latestPeriod(ctx, in.CompanyID, in.CashAccountID)
		if err != nil {
			return err
		}
		dates := []time.Time{data.Date}
		if existing != nil {
			dates = append(dates, existing.Date)
		}
		if err := entities.CheckOpeningEditable(latest, len(matched) > 0, dates...); err != nil {
			return err
		}
		split, err := u.bank.MatchSplits(ctx, in.CompanyID, in.CashAccountID, data.Date)
		if err != nil {
			return err
		}
		if split {
			return domain.ErrOpeningSplitsMatch
		}
		book, err := u.bookBalance(ctx, in.CompanyID, acct, data.Date)
		if err != nil {
			return err
		}
		if existing == nil {
			o, err := entities.NewBankOpening(in.CompanyID, in.CashAccountID, data, book, s.AmountDecimals, in.UserID, u.now())
			if err != nil {
				return err
			}
			return u.bank.CreateOpening(ctx, o)
		}
		if err := existing.Replace(data, book, s.AmountDecimals, in.UserID, u.now()); err != nil {
			return err
		}
		return u.bank.ReplaceOpening(ctx, existing)
	})
}

func (u *ReconcileUseCases) DeleteOpening(ctx context.Context, a dto.Actor, account vo.CashAccountID) error {
	return u.write(ctx, a, vo.PermReconciliationManage, func(ctx context.Context) error {
		if _, err := u.bankAccount(ctx, a.CompanyID, account, true); err != nil {
			return err
		}
		existing, matched, err := u.bank.Opening(ctx, a.CompanyID, account)
		if err != nil {
			return err
		}
		if existing == nil {
			return domain.ErrOpeningNotFound
		}
		latest, err := u.latestPeriod(ctx, a.CompanyID, account)
		if err != nil {
			return err
		}
		if err := entities.CheckOpeningEditable(latest, len(matched) > 0, existing.Date); err != nil {
			return err
		}
		return u.bank.DeleteOpening(ctx, a.CompanyID, existing.ID)
	})
}

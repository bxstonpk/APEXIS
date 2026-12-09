// Package usecases คือ business operation ของ assets (ทรัพย์สินถาวร / ค่าเสื่อมราคาวิธีเส้นตรง)
//
// กติกา:
//   - เขียนทุกอย่างใน tx.WithinTransaction พร้อมตรวจสิทธิ์ + สถานะบริษัท (inactive = อ่านอย่างเดียว)
//   - ขึ้นทะเบียนจากบรรทัดเดบิตบัญชีราคาทุนของรายการบัญชีที่ผ่านแล้ว (ไม่ลงบัญชีซ้ำ) หรือยกมา (ไม่ลงบัญชี)
//   - ค่าเสื่อมลงเป็นรายการประจำเดือน (เรียงเดือน) — การจำหน่ายลงค่าเสื่อมถึงวันจำหน่ายในรายการเดียวกัน
//   - ลงค่าเสื่อม / จำหน่าย / ยกเลิก lock แถวค่าตั้งของบริษัทก่อน (เรียงคิวต่อบริษัท)
package usecases

import (
	"context"
	"fmt"
	"time"

	"apexis/backend/internal/modules/assets/application/dto"
	"apexis/backend/internal/modules/assets/application/ports"
	"apexis/backend/internal/modules/assets/application/ports/repositories"
	domain "apexis/backend/internal/modules/assets/domain/errors"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
	"apexis/backend/internal/platform/numbering"
)

type Deps struct {
	Tx         ports.TransactionManager
	Auth       ports.Authorizer
	Org        ports.Organization
	Ledger     ports.Ledger
	Purchasing ports.Purchasing
	Settings   repositories.SettingsRepository
	Categories repositories.CategoryRepository
	Assets     repositories.AssetRepository
	Runs       repositories.RunRepository
	Sequence   repositories.Sequence
	Reports    repositories.ReportRepository
	Clock      func() time.Time // optional
}

type UseCases struct {
	Settings   *SettingsUseCases
	Categories *CategoryUseCases
	Assets     *AssetUseCases
	Runs       *RunUseCases
	Reports    *ReportUseCases
}

func New(d Deps) *UseCases {
	if d.Clock == nil {
		d.Clock = func() time.Time { return time.Now().UTC() }
	}
	b := base{tx: d.Tx, auth: d.Auth, org: d.Org, ledger: d.Ledger, purchasing: d.Purchasing, settings: d.Settings, categories: d.Categories, assets: d.Assets,
		runs: d.Runs, seq: d.Sequence, now: d.Clock}
	return &UseCases{
		Settings:   &SettingsUseCases{base: b},
		Categories: &CategoryUseCases{base: b},
		Assets:     &AssetUseCases{base: b},
		Runs:       &RunUseCases{base: b},
		Reports:    &ReportUseCases{base: b, reports: d.Reports},
	}
}

type base struct {
	tx         ports.TransactionManager
	auth       ports.Authorizer
	org        ports.Organization
	ledger     ports.Ledger
	purchasing ports.Purchasing
	settings   repositories.SettingsRepository
	categories repositories.CategoryRepository
	assets     repositories.AssetRepository
	runs       repositories.RunRepository
	seq        repositories.Sequence
	now        func() time.Time
}

func wrap(err error, detail string) error { return fmt.Errorf("%w: %s", err, detail) }

func (b base) today() time.Time {
	n := b.now()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// writeWith: transaction -> ตรวจสิทธิ์ -> บริษัทต้อง active -> fn(ทศนิยมของเงิน)
func (b base) writeWith(ctx context.Context, a dto.Actor, p vo.Permission, fn func(ctx context.Context, dec int) error) error {
	return b.tx.WithinTransaction(ctx, func(ctx context.Context) error {
		if err := b.auth.Authorize(ctx, a.UserID, a.CompanyID, p); err != nil {
			return err
		}
		s, err := b.org.CompanySettings(ctx, a.CompanyID)
		if err != nil {
			return err
		}
		if !s.Active {
			return domain.ErrCompanyInactive
		}
		return fn(ctx, s.AmountDecimals)
	})
}

func read[T any](ctx context.Context, b base, a dto.Actor, p vo.Permission, fn func() (T, error)) (T, error) {
	if err := b.auth.Authorize(ctx, a.UserID, a.CompanyID, p); err != nil {
		var zero T
		return zero, err
	}
	return fn()
}

// number ออกเลขที่ถัดไปตามรูปแบบที่บริษัทตั้ง — วันที่ต้องอยู่ในปีบัญชี
func (b base) number(ctx context.Context, companyID vo.CompanyID, t vo.DocType, date time.Time) (string, error) {
	p, err := b.org.PeriodAt(ctx, companyID, date)
	if err != nil {
		return "", err
	}
	f, err := b.org.DocumentFormat(ctx, companyID, t)
	if err != nil {
		return "", err
	}
	nc := numbering.Context{Date: date, FiscalYear: p.FiscalYear}
	n, err := b.seq.NextNumber(ctx, companyID, t, f.PeriodKey(nc))
	if err != nil {
		return "", err
	}
	return f.Render(nc, n), nil
}

// checkAccounts: บัญชีต้องลงรายการได้และใช้งานอยู่ (query เดียว)
func (b base) checkAccounts(ctx context.Context, companyID vo.CompanyID, ids []vo.AccountID) error {
	if len(ids) == 0 {
		return nil
	}
	bad, err := b.ledger.InvalidAccounts(ctx, companyID, ids)
	if err != nil {
		return err
	}
	if len(bad) > 0 {
		return wrap(domain.ErrAccountInvalid, bad[0].String())
	}
	return nil
}

// checkDepartment: แผนกต้องมีอยู่ในบริษัท
func (b base) checkDepartment(ctx context.Context, companyID vo.CompanyID, id *vo.DepartmentID) error {
	if id == nil {
		return nil
	}
	found, err := b.org.Departments(ctx, companyID, []vo.DepartmentID{*id})
	if err != nil {
		return err
	}
	if _, ok := found[*id]; !ok {
		return domain.ErrDepartmentNotFound
	}
	return nil
}

func ids[T ~[16]byte](refs []*dto.Ref) []T {
	out := make([]T, 0, len(refs))
	seen := map[T]bool{}
	for _, r := range refs {
		if r == nil {
			continue
		}
		if id, err := vo.ParseID[T](r.ID); err == nil && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func fill[T ~[16]byte](refs []*dto.Ref, found map[T]ports.Ref) {
	for _, r := range refs {
		if r == nil {
			continue
		}
		if id, err := vo.ParseID[T](r.ID); err == nil {
			if x, ok := found[id]; ok {
				r.Code, r.Name = x.Code, x.Name
			}
		}
	}
}

// accountRefs / journalRefs / departmentRefs เติมรหัส / ชื่อจาก module เจ้าของ — 1 query ต่อชนิดต่อ request
func (b base) accountRefs(ctx context.Context, companyID vo.CompanyID, refs []*dto.Ref) error {
	list := ids[vo.AccountID](refs)
	if len(list) == 0 {
		return nil
	}
	found, err := b.ledger.AccountRefs(ctx, companyID, list)
	fill(refs, found)
	return err
}

func (b base) journalRefs(ctx context.Context, companyID vo.CompanyID, refs []*dto.Ref) error {
	list := ids[vo.JournalID](refs)
	if len(list) == 0 {
		return nil
	}
	found, err := b.ledger.JournalRefs(ctx, companyID, list)
	fill(refs, found)
	return err
}

func (b base) departmentRefs(ctx context.Context, companyID vo.CompanyID, refs []*dto.Ref) error {
	list := ids[vo.DepartmentID](refs)
	if len(list) == 0 {
		return nil
	}
	found, err := b.org.Departments(ctx, companyID, list)
	fill(refs, found)
	return err
}

func optRef[T interface{ String() string }](id *T) *dto.Ref {
	if id == nil {
		return nil
	}
	return &dto.Ref{ID: (*id).String()}
}

package usecases

import (
	"context"
	"time"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/assets/application/dto"
	"apexis/backend/internal/modules/assets/domain/entities"
	domain "apexis/backend/internal/modules/assets/domain/errors"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

type AssetUseCases struct{ base }

// maxSourceLines: บรรทัดที่มาที่แสดงต่อครั้ง (ล่าสุดก่อน — กรองช่วงวันที่เพื่อดูเก่ากว่า)
const maxSourceLines = 200

// Get — ทรัพย์สิน 3 query (ดู AssetRepository.Get) + ชื่อบัญชี 1 + ชื่อแผนก 1
func (uc *AssetUseCases) Get(ctx context.Context, a dto.Actor, id vo.AssetID) (dto.Asset, error) {
	return read(ctx, uc.base, a, vo.PermAssetRead, func() (dto.Asset, error) {
		out, err := uc.assets.Get(ctx, a.CompanyID, id)
		if err != nil {
			return out, err
		}
		s, err := uc.org.CompanySettings(ctx, a.CompanyID)
		if err != nil {
			return out, err
		}
		x := out.Asset
		b := x.Basis()
		out.Monthly, out.FullyDepreciatedOn = b.Monthly(int32(s.AmountDecimals)), b.FullyDepreciatedOn(int32(s.AmountDecimals))
		out.CostAccount = dto.Ref{ID: x.Accounts.Cost.String()}
		out.AccumAccount, out.ExpenseAccount = optRef(x.Accounts.Accum), optRef(x.Accounts.Expense)
		if err := uc.accountRefs(ctx, a.CompanyID, []*dto.Ref{&out.CostAccount, out.AccumAccount, out.ExpenseAccount}); err != nil {
			return out, err
		}
		out.Department = optRef(x.Data.DepartmentID)
		depts := []*dto.Ref{out.Department}
		for i := range out.Transfers {
			depts = append(depts, out.Transfers[i].FromDepartment, out.Transfers[i].ToDepartment)
		}
		return out, uc.departmentRefs(ctx, a.CompanyID, depts)
	})
}

// List — หน้า 1 query (JOIN หมวด, COUNT OVER) + ชื่อแผนก 1 query
func (uc *AssetUseCases) List(ctx context.Context, a dto.Actor, f dto.AssetFilter) (listing.Result[dto.AssetSummary], error) {
	return read(ctx, uc.base, a, vo.PermAssetRead, func() (listing.Result[dto.AssetSummary], error) {
		res, err := uc.assets.List(ctx, a.CompanyID, f)
		if err != nil {
			return res, err
		}
		refs := make([]*dto.Ref, len(res.Items))
		for i := range res.Items {
			refs[i] = res.Items[i].Department
		}
		return res, uc.departmentRefs(ctx, a.CompanyID, refs)
	})
}

// Sources: บรรทัดเดบิตบัญชีราคาทุนของหมวดที่ใช้งาน ที่ยังขึ้นทะเบียนไม่ครบ
// query: หมวด 1 + บรรทัดของ ledger 1 + ยอดที่ขึ้นทะเบียนแล้ว 1 + ชื่อบัญชี 1 + ชื่อแผนก 1 + เอกสารซื้อ 2 (จัดซื้อ: เอกสาร + ชื่อสินค้า)
func (uc *AssetUseCases) Sources(ctx context.Context, a dto.Actor, f dto.SourceFilter) ([]dto.SourceLine, error) {
	return read(ctx, uc.base, a, vo.PermAssetManage, func() ([]dto.SourceLine, error) {
		cats, err := uc.categories.Active(ctx, a.CompanyID)
		if err != nil {
			return nil, err
		}
		byAccount := map[vo.AccountID]*entities.Category{}
		var accounts []vo.AccountID
		for _, c := range cats {
			if f.CategoryID != nil && c.ID != *f.CategoryID {
				continue
			}
			if _, ok := byAccount[c.Data.CostAccountID]; !ok {
				byAccount[c.Data.CostAccountID] = c
				accounts = append(accounts, c.Data.CostAccountID)
			}
		}
		if len(accounts) == 0 {
			return []dto.SourceLine{}, nil
		}
		lines, err := uc.ledger.DebitLines(ctx, a.CompanyID, accounts, f.From, f.To, maxSourceLines)
		if err != nil {
			return nil, err
		}
		keys := make([]dto.SourceKey, len(lines))
		for i, l := range lines {
			keys[i] = dto.SourceKey{EntryID: l.EntryID, LineNo: l.LineNo}
		}
		used, err := uc.assets.SourceUsage(ctx, a.CompanyID, keys)
		if err != nil {
			return nil, err
		}
		out := make([]dto.SourceLine, 0, len(lines))
		for i, l := range lines {
			registered := used[keys[i]]
			if registered.IsZero() {
				registered = decimal.Zero
			}
			remaining := l.Amount.Sub(registered)
			if !remaining.IsPositive() {
				continue
			}
			c := byAccount[l.AccountID]
			out = append(out, dto.SourceLine{EntryID: l.EntryID.String(), EntryNo: l.EntryNo, LineNo: l.LineNo, Date: l.Date, Reference: l.Reference,
				Description: l.Description, Account: dto.Ref{ID: l.AccountID.String()}, Category: dto.Ref{ID: c.ID.String(), Code: c.Data.Code, Name: c.Data.Name},
				Amount: l.Amount, Registered: registered, Remaining: remaining, Department: optRef(l.DepartmentID)})
		}
		accRefs := make([]*dto.Ref, len(out))
		deptRefs := make([]*dto.Ref, len(out))
		for i := range out {
			accRefs[i], deptRefs[i] = &out[i].Account, out[i].Department
		}
		if err := uc.accountRefs(ctx, a.CompanyID, accRefs); err != nil {
			return nil, err
		}
		if err := uc.departmentRefs(ctx, a.CompanyID, deptRefs); err != nil {
			return nil, err
		}
		return out, uc.purchaseDocs(ctx, a.CompanyID, out)
	})
}

// purchaseDocs เติมเอกสารซื้อของบรรทัดที่มา (ผู้ขาย / เลขที่ / บรรทัดสินค้าที่ลงบัญชีราคาทุนเดียวกัน)
func (uc *AssetUseCases) purchaseDocs(ctx context.Context, companyID vo.CompanyID, lines []dto.SourceLine) error {
	if uc.purchasing == nil || len(lines) == 0 {
		return nil
	}
	seen := map[vo.EntryID]bool{}
	var ids []vo.EntryID
	for _, l := range lines {
		id, err := vo.ParseID[vo.EntryID](l.EntryID)
		if err == nil && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	docs, err := uc.purchasing.Documents(ctx, companyID, ids)
	if err != nil {
		return err
	}
	for i := range lines {
		id, _ := vo.ParseID[vo.EntryID](lines[i].EntryID)
		d, ok := docs[id]
		if !ok {
			continue
		}
		sd := &dto.SourceDocument{Type: d.Type, ID: d.ID, DocumentNo: d.DocumentNo, Supplier: dto.Ref{Code: d.Supplier.Code, Name: d.Supplier.Name},
			Items: []dto.SourceItem{}}
		for _, x := range d.Items {
			if x.AccountID.String() == lines[i].Account.ID {
				sd.Items = append(sd.Items, dto.SourceItem{Item: dto.Ref{Code: x.Item.Code, Name: x.Item.Name}, Description: x.Description,
					Quantity: x.Quantity, Amount: x.Amount})
			}
		}
		lines[i].Document = sd
	}
	return nil
}

// checkSource: บรรทัดที่มาต้องเป็นเดบิตบัญชีราคาทุนของหมวด และราคาทุนไม่เกินยอดที่ยังไม่ขึ้นทะเบียน
// (lock บรรทัดก่อนอ่านยอดที่ใช้ — ขึ้นทะเบียนพร้อมกันไม่เกิน); own = ราคาทุนเดิมของทรัพย์สินที่กำลังแก้
func (uc *AssetUseCases) checkSource(ctx context.Context, companyID vo.CompanyID, src *entities.Source, cat *entities.Category,
	d *entities.AssetData, own vo.Money) error {
	key := dto.SourceKey{EntryID: *src.EntryID, LineNo: src.LineNo}
	if err := uc.assets.LockSource(ctx, companyID, key); err != nil {
		return err
	}
	line, found, err := uc.ledger.DebitLine(ctx, companyID, key.EntryID, key.LineNo)
	if err != nil {
		return err
	}
	if !found {
		return wrap(domain.ErrSourceNotFound, key.EntryID.String())
	}
	if line.AccountID != cat.Data.CostAccountID {
		return domain.ErrSourceAccount
	}
	used, err := uc.assets.SourceUsage(ctx, companyID, []dto.SourceKey{key})
	if err != nil {
		return err
	}
	remaining := line.Amount.Sub(used[key]).Add(own)
	if d.Cost.IsZero() {
		d.Cost = remaining
	}
	if d.AcquiredOn.IsZero() {
		d.AcquiredOn = line.Date
	}
	if d.InServiceOn.IsZero() {
		d.InServiceOn = d.AcquiredOn
	}
	if d.DepartmentID == nil {
		d.DepartmentID = line.DepartmentID
	}
	if d.Cost.GreaterThan(remaining) {
		return wrap(domain.ErrOverSource, remaining.String())
	}
	src.EntryNo = line.EntryNo
	return nil
}

// Create ขึ้นทะเบียน — ledger: ไม่ส่งราคาทุน / วันที่ / แผนก = ตามบรรทัดที่มา (ยอดที่ยังไม่ขึ้นทะเบียน)
func (uc *AssetUseCases) Create(ctx context.Context, in dto.AssetInput) (dto.Asset, error) {
	var id vo.AssetID
	err := uc.writeWith(ctx, in.Actor, vo.PermAssetManage, func(ctx context.Context, dec int) error {
		cat, err := uc.categories.Find(ctx, in.CompanyID, in.Data.CategoryID)
		if err != nil {
			return err
		}
		d, src := in.Data, in.Source
		if src.Kind == vo.SourceLedger {
			if src.EntryID == nil {
				return wrap(domain.ErrSourceNotFound, "source")
			}
			if err := uc.checkSource(ctx, in.CompanyID, &src, cat, &d, decimal.Zero); err != nil {
				return err
			}
		} else if d.InServiceOn.IsZero() {
			d.InServiceOn = d.AcquiredOn
		}
		if err := uc.checkDepartment(ctx, in.CompanyID, d.DepartmentID); err != nil {
			return err
		}
		no, err := uc.number(ctx, in.CompanyID, vo.DocAsset, uc.today())
		if err != nil {
			return err
		}
		x, err := entities.NewAsset(in.CompanyID, in.UserID, no, d, cat, src, dec)
		if err != nil {
			return err
		}
		id = x.ID
		return uc.assets.Create(ctx, x)
	})
	if err != nil {
		return dto.Asset{}, err
	}
	return uc.Get(ctx, in.Actor, id)
}

// Update แก้ข้อมูล — ข้อมูลที่มีผลต่อค่าเสื่อมแก้ได้เมื่อยังไม่มีค่าเสื่อมที่ผ่านแล้ว
func (uc *AssetUseCases) Update(ctx context.Context, in dto.AssetInput) (dto.Asset, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermAssetManage, func(ctx context.Context, dec int) error {
		x, err := uc.assets.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		cat, err := uc.categories.Find(ctx, in.CompanyID, in.Data.CategoryID)
		if err != nil {
			return err
		}
		d := in.Data
		if d.InServiceOn.IsZero() {
			d.InServiceOn = d.AcquiredOn
		}
		if x.Source.Kind == vo.SourceLedger && x.Status == vo.AssetActive && (!d.Cost.Equal(x.Data.Cost) || d.CategoryID != x.Data.CategoryID) {
			src := x.Source
			d.DepartmentID = x.Data.DepartmentID
			if err := uc.checkSource(ctx, in.CompanyID, &src, cat, &d, x.Data.Cost); err != nil {
				return err
			}
		}
		if err := x.Update(d, cat, dec); err != nil {
			return err
		}
		return uc.assets.Update(ctx, x)
	})
	if err != nil {
		return dto.Asset{}, err
	}
	return uc.Get(ctx, in.Actor, in.ID)
}

// Cancel ยกเลิกการขึ้นทะเบียน (ยังไม่มีค่าเสื่อมที่ผ่านแล้ว) — ยอดของบรรทัดที่มากลับมาขึ้นทะเบียนได้
func (uc *AssetUseCases) Cancel(ctx context.Context, a dto.Actor, id vo.AssetID) (dto.Asset, error) {
	err := uc.writeWith(ctx, a, vo.PermAssetManage, func(ctx context.Context, _ int) error {
		x, err := uc.assets.FindForUpdate(ctx, a.CompanyID, id)
		if err != nil {
			return err
		}
		if err := x.Cancel(); err != nil {
			return err
		}
		return uc.assets.Update(ctx, x)
	})
	if err != nil {
		return dto.Asset{}, err
	}
	return uc.Get(ctx, a, id)
}

// Transfer โอนย้ายแผนก / สถานที่ (บันทึกประวัติ) — ไม่ลงบัญชี; ค่าเสื่อมรายการถัดไปลงมิติแผนกใหม่
func (uc *AssetUseCases) Transfer(ctx context.Context, in dto.TransferInput) (dto.Asset, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermAssetManage, func(ctx context.Context, _ int) error {
		x, err := uc.assets.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if err := uc.checkDepartment(ctx, in.CompanyID, in.DepartmentID); err != nil {
			return err
		}
		t, err := x.TransferTo(in.UserID, in.Date, in.DepartmentID, in.Location, in.Note)
		if err != nil {
			return err
		}
		if err := uc.assets.Update(ctx, x); err != nil {
			return err
		}
		return uc.assets.AddTransfer(ctx, in.CompanyID, t)
	})
	if err != nil {
		return dto.Asset{}, err
	}
	return uc.Get(ctx, in.Actor, in.ID)
}

// checkRunCovers: รายการค่าเสื่อมที่ผ่านแล้วต้องไม่เลยวันที่ (ต้องยกเลิกรายการเดือนหลังก่อน)
func (b base) checkRunCovers(ctx context.Context, companyID vo.CompanyID, date time.Time) error {
	latest, err := b.runs.Latest(ctx, companyID)
	if err != nil {
		return err
	}
	if latest != nil && latest.Date.After(date) {
		return wrap(domain.ErrRunCoversDate, latest.DocumentNo)
	}
	return nil
}

// Dispose ขาย / ตัดจำหน่าย — ลงบัญชีรายการเดียว: ค่าเสื่อมถึงวันจำหน่าย + ล้างราคาทุน / ค่าเสื่อมสะสม
// มูลค่าตามบัญชีเข้าบัญชีกำไร (ขาดทุน) จากการจำหน่าย (รายได้จากการขายออกใบกำกับภาษีในระบบขาย)
func (uc *AssetUseCases) Dispose(ctx context.Context, in dto.DisposeInput) (dto.Asset, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermAssetDispose, func(ctx context.Context, dec int) error {
		s, err := uc.settings.Lock(ctx, in.CompanyID)
		if err != nil {
			return err
		}
		journal, err := s.RequireJournal()
		if err != nil {
			return err
		}
		account, err := s.RequireDisposalAccount()
		if err != nil {
			return err
		}
		x, err := uc.assets.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if vo.IsDateOnly(in.Data.Date) {
			if err := uc.checkRunCovers(ctx, in.CompanyID, in.Data.Date); err != nil {
				return err
			}
		}
		lines, err := x.Dispose(in.Data, account, dec)
		if err != nil {
			return err
		}
		desc := "จำหน่ายทรัพย์สิน " + x.AssetNo + " " + x.Data.Name
		if in.Data.Kind == vo.DisposalWriteOff {
			desc = "ตัดจำหน่ายทรัพย์สิน " + x.AssetNo + " " + x.Data.Name
		}
		entryID, entryNo, err := uc.ledger.Post(ctx, in.CompanyID, in.UserID, journal, in.Data.Date, desc, x.AssetNo, lines)
		if err != nil {
			return err
		}
		x.SetDisposalEntry(entryID, entryNo)
		return uc.assets.Update(ctx, x)
	})
	if err != nil {
		return dto.Asset{}, err
	}
	return uc.Get(ctx, in.Actor, in.ID)
}

// CancelDisposal ยกเลิกการจำหน่าย — กลับรายการบัญชี ณ วันที่จำหน่าย (ต้องไม่มีรายการค่าเสื่อมที่เลยวันจำหน่าย)
func (uc *AssetUseCases) CancelDisposal(ctx context.Context, a dto.Actor, id vo.AssetID) (dto.Asset, error) {
	err := uc.writeWith(ctx, a, vo.PermAssetDispose, func(ctx context.Context, _ int) error {
		if _, err := uc.settings.Lock(ctx, a.CompanyID); err != nil {
			return err
		}
		x, err := uc.assets.FindForUpdate(ctx, a.CompanyID, id)
		if err != nil {
			return err
		}
		if x.Disposal == nil {
			return domain.ErrAssetNotDisposed
		}
		if err := uc.checkRunCovers(ctx, a.CompanyID, x.Disposal.Date); err != nil {
			return err
		}
		d, err := x.CancelDisposal()
		if err != nil {
			return err
		}
		if err := uc.ledger.Reverse(ctx, a.CompanyID, a.UserID, d.EntryID, d.Date, "ยกเลิกการจำหน่ายทรัพย์สิน "+x.AssetNo); err != nil {
			return err
		}
		return uc.assets.Update(ctx, x)
	})
	if err != nil {
		return dto.Asset{}, err
	}
	return uc.Get(ctx, a, id)
}

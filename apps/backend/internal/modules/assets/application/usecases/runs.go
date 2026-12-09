package usecases

import (
	"context"
	"fmt"

	"apexis/backend/internal/modules/assets/application/dto"
	"apexis/backend/internal/modules/assets/domain/entities"
	domain "apexis/backend/internal/modules/assets/domain/errors"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

type RunUseCases struct{ base }

// checkOrder: ลงเรียงเดือน — เดือนเดียวกับรายการล่าสุด = มีแล้ว, ก่อนรายการล่าสุด = ลงไม่ได้
func (uc *RunUseCases) checkOrder(ctx context.Context, companyID vo.CompanyID, year, month int) error {
	latest, err := uc.runs.Latest(ctx, companyID)
	if err != nil || latest == nil {
		return err
	}
	if latest.Year == year && latest.Month == month {
		return domain.ErrRunExists
	}
	if latest.Year > year || (latest.Year == year && latest.Month > month) {
		return wrap(domain.ErrRunBeforeLatest, fmt.Sprintf("%02d/%d", latest.Month, latest.Year))
	}
	return nil
}

// lineRefs เติมเลขที่ / ชื่อ / หมวดของทรัพย์สิน (1 query) และชื่อแผนก (1 query)
func (uc *RunUseCases) lineRefs(ctx context.Context, companyID vo.CompanyID, lines []dto.RunLine) error {
	assetIDs := make([]vo.AssetID, 0, len(lines))
	for _, l := range lines {
		if id, err := vo.ParseID[vo.AssetID](l.Asset.ID); err == nil {
			assetIDs = append(assetIDs, id)
		}
	}
	found, err := uc.assets.Refs(ctx, companyID, assetIDs)
	if err != nil {
		return err
	}
	depts := make([]*dto.Ref, len(lines))
	for i := range lines {
		if id, err := vo.ParseID[vo.AssetID](lines[i].Asset.ID); err == nil {
			if x, ok := found[id]; ok {
				lines[i].Asset, lines[i].Category = x.Asset, x.Category
			}
		}
		depts[i] = lines[i].Department
	}
	return uc.departmentRefs(ctx, companyID, depts)
}

func toLines(lines []entities.RunLine) []dto.RunLine {
	out := make([]dto.RunLine, len(lines))
	for i, l := range lines {
		out[i] = dto.RunLine{Asset: dto.Ref{ID: l.AssetID.String()}, Amount: l.Amount, Department: optRef(l.DepartmentID)}
	}
	return out
}

// Preview คำนวณค่าเสื่อมของเดือน (ไม่ลงบัญชี) — ทรัพย์สิน 1 query + อ้างอิง 2 query
func (uc *RunUseCases) Preview(ctx context.Context, a dto.Actor, year, month int) (dto.RunPreview, error) {
	return read(ctx, uc.base, a, vo.PermAssetRead, func() (dto.RunPreview, error) {
		date, err := entities.RunDate(year, month)
		if err != nil {
			return dto.RunPreview{}, err
		}
		if err := uc.checkOrder(ctx, a.CompanyID, year, month); err != nil {
			return dto.RunPreview{}, err
		}
		s, err := uc.org.CompanySettings(ctx, a.CompanyID)
		if err != nil {
			return dto.RunPreview{}, err
		}
		assets, err := uc.assets.Depreciable(ctx, a.CompanyID, false)
		if err != nil {
			return dto.RunPreview{}, err
		}
		lines, total, err := entities.PlanRun(year, month, assets, s.AmountDecimals)
		if err != nil {
			return dto.RunPreview{}, err
		}
		out := dto.RunPreview{Year: year, Month: month, Date: date, Total: total, Lines: toLines(lines)}
		return out, uc.lineRefs(ctx, a.CompanyID, out.Lines)
	})
}

// Post ลงค่าเสื่อมของเดือน: รายการบัญชีเดียววันสิ้นเดือน (Dr ค่าเสื่อมราคา ตามบัญชี / แผนก, Cr ค่าเสื่อมสะสม ตามบัญชี)
// แล้วเพิ่มค่าเสื่อมสะสมของทรัพย์สิน — ทั้งหมดใน transaction เดียว
func (uc *RunUseCases) Post(ctx context.Context, in dto.RunInput) (dto.Run, error) {
	var id vo.RunID
	err := uc.writeWith(ctx, in.Actor, vo.PermDepreciationPost, func(ctx context.Context, dec int) error {
		s, err := uc.settings.Lock(ctx, in.CompanyID)
		if err != nil {
			return err
		}
		journal, err := s.RequireJournal()
		if err != nil {
			return err
		}
		date, err := entities.RunDate(in.Year, in.Month)
		if err != nil {
			return err
		}
		if err := uc.checkOrder(ctx, in.CompanyID, in.Year, in.Month); err != nil {
			return err
		}
		assets, err := uc.assets.Depreciable(ctx, in.CompanyID, true)
		if err != nil {
			return err
		}
		lines, total, err := entities.PlanRun(in.Year, in.Month, assets, dec)
		if err != nil {
			return err
		}
		if len(lines) == 0 {
			return domain.ErrNothingToDepreciate
		}
		no, err := uc.number(ctx, in.CompanyID, vo.DocDepreciation, date)
		if err != nil {
			return err
		}
		r, err := entities.NewRun(in.CompanyID, in.UserID, no, in.Year, in.Month, lines, total)
		if err != nil {
			return err
		}
		desc := fmt.Sprintf("ค่าเสื่อมราคาประจำเดือน %02d/%d", in.Month, in.Year)
		if r.EntryID, r.EntryNo, err = uc.ledger.Post(ctx, in.CompanyID, in.UserID, journal, date, desc, no, r.JournalLines()); err != nil {
			return err
		}
		if err := uc.runs.Create(ctx, r); err != nil {
			return err
		}
		byID := make(map[vo.AssetID]*entities.Asset, len(assets))
		for _, x := range assets {
			byID[x.ID] = x
		}
		changed := make([]*entities.Asset, 0, len(lines))
		for _, l := range lines {
			x := byID[l.AssetID]
			x.AddDepreciation(l.Amount)
			changed = append(changed, x)
		}
		id = r.ID
		return uc.assets.UpdateAccumulated(ctx, changed)
	})
	if err != nil {
		return dto.Run{}, err
	}
	return uc.Get(ctx, in.Actor, id)
}

// Cancel ยกเลิกรายการเดือนล่าสุด — กลับรายการบัญชี ณ วันสิ้นเดือนเดิม แล้วลดค่าเสื่อมสะสมของทรัพย์สิน
func (uc *RunUseCases) Cancel(ctx context.Context, a dto.Actor, id vo.RunID) (dto.Run, error) {
	err := uc.writeWith(ctx, a, vo.PermDepreciationPost, func(ctx context.Context, _ int) error {
		if _, err := uc.settings.Lock(ctx, a.CompanyID); err != nil {
			return err
		}
		r, err := uc.runs.FindForUpdate(ctx, a.CompanyID, id)
		if err != nil {
			return err
		}
		if r.Status != vo.RunPosted {
			return domain.ErrRunNotPosted
		}
		latest, err := uc.runs.Latest(ctx, a.CompanyID)
		if err != nil {
			return err
		}
		if latest == nil || latest.ID != r.ID {
			return domain.ErrRunNotLatest
		}
		ids := make([]vo.AssetID, len(r.Lines))
		for i, l := range r.Lines {
			ids[i] = l.AssetID
		}
		assets, err := uc.assets.FindManyForUpdate(ctx, a.CompanyID, ids)
		if err != nil {
			return err
		}
		byID := make(map[vo.AssetID]*entities.Asset, len(assets))
		for _, x := range assets {
			if x.Status == vo.AssetDisposed {
				return domain.ErrRunHasDisposals
			}
			byID[x.ID] = x
		}
		for _, l := range r.Lines {
			if x, ok := byID[l.AssetID]; ok {
				x.RemoveDepreciation(l.Amount)
			}
		}
		if err := uc.ledger.Reverse(ctx, a.CompanyID, a.UserID, r.EntryID, r.Date, "ยกเลิก "+r.DocumentNo); err != nil {
			return err
		}
		if err := r.Cancel(uc.now()); err != nil {
			return err
		}
		if err := uc.runs.Cancel(ctx, r); err != nil {
			return err
		}
		return uc.assets.UpdateAccumulated(ctx, assets)
	})
	if err != nil {
		return dto.Run{}, err
	}
	return uc.Get(ctx, a, id)
}

// Get — หัว 1 query + บรรทัด 1 query (ในรีโพ) + อ้างอิง 2 query
func (uc *RunUseCases) Get(ctx context.Context, a dto.Actor, id vo.RunID) (dto.Run, error) {
	return read(ctx, uc.base, a, vo.PermAssetRead, func() (dto.Run, error) {
		r, err := uc.runs.Get(ctx, a.CompanyID, id)
		if err != nil {
			return r, err
		}
		return r, uc.lineRefs(ctx, a.CompanyID, r.Lines)
	})
}

func (uc *RunUseCases) List(ctx context.Context, a dto.Actor, f dto.RunFilter) (listing.Result[dto.RunSummary], error) {
	return read(ctx, uc.base, a, vo.PermAssetRead, func() (listing.Result[dto.RunSummary], error) { return uc.runs.List(ctx, a.CompanyID, f) })
}

package usecases

import (
	"context"
	"errors"
	"fmt"

	"apexis/backend/internal/modules/sales/application/dto"
	"apexis/backend/internal/modules/sales/application/ports/repositories"
	"apexis/backend/internal/modules/sales/domain/entities"
	domain "apexis/backend/internal/modules/sales/domain/errors"
	vo "apexis/backend/internal/modules/sales/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

// ---------- กลุ่มราคา / ราคาขาย ----------
//
// ราคาที่ใช้กับเอกสาร: ราคาเฉพาะลูกค้า > ราคาของกลุ่มราคาที่ลูกค้าอยู่ (กลุ่มใช้งาน) — ไม่มี = หน้าจอใช้ราคาที่ผู้ใช้กรอก
// ราคาของสินค้า + กลุ่ม/ลูกค้าเดียวกันช่วงวันที่ต้องไม่ทับกัน: ล็อกแถวกลุ่ม/ลูกค้าก่อนตรวจ (บันทึกพร้อมกันไม่ทับ)

type PriceUseCases struct {
	base
	groups repositories.PriceGroupRepository
	prices repositories.PriceRepository
}

func (uc *PriceUseCases) GetGroup(ctx context.Context, in dto.ByID[vo.PriceGroupID]) (dto.PriceGroup, error) {
	return read(ctx, uc.base, in.Actor, vo.PermPriceRead, func() (dto.PriceGroup, error) { return uc.groups.Get(ctx, in.CompanyID, in.ID) })
}

func (uc *PriceUseCases) ListGroups(ctx context.Context, in dto.List[dto.PriceGroupFilter]) (listing.Result[dto.PriceGroup], error) {
	return read(ctx, uc.base, in.Actor, vo.PermPriceRead, func() (listing.Result[dto.PriceGroup], error) {
		return uc.groups.List(ctx, in.CompanyID, in.Filter)
	})
}

func (uc *PriceUseCases) CreateGroup(ctx context.Context, in dto.Create[entities.PriceGroupData]) (dto.PriceGroup, error) {
	var id vo.PriceGroupID
	err := uc.write(ctx, in.Actor, vo.PermPriceManage, func(ctx context.Context) error {
		g, err := entities.NewPriceGroup(in.CompanyID, in.Data)
		if err != nil {
			return err
		}
		id = g.ID()
		return uc.groups.Create(ctx, g)
	})
	if err != nil {
		return dto.PriceGroup{}, err
	}
	return uc.groups.Get(ctx, in.CompanyID, id)
}

func (uc *PriceUseCases) UpdateGroup(ctx context.Context, in dto.Update[vo.PriceGroupID, entities.PriceGroupData]) (dto.PriceGroup, error) {
	err := uc.write(ctx, in.Actor, vo.PermPriceManage, func(ctx context.Context) error {
		g, err := uc.groups.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if err := g.Update(in.Data); err != nil {
			return err
		}
		return uc.groups.Update(ctx, g)
	})
	if err != nil {
		return dto.PriceGroup{}, err
	}
	return uc.groups.Get(ctx, in.CompanyID, in.ID)
}

// DeleteGroup: กลุ่มที่มีลูกค้าอยู่ลบไม่ได้ (ปิดใช้งานแทน) — ราคาของกลุ่มถูกลบตาม
func (uc *PriceUseCases) DeleteGroup(ctx context.Context, in dto.ByID[vo.PriceGroupID]) error {
	return uc.write(ctx, in.Actor, vo.PermPriceManage, func(ctx context.Context) error {
		if _, err := uc.groups.FindForUpdate(ctx, in.CompanyID, in.ID); err != nil {
			return err
		}
		used, err := uc.groups.HasCustomers(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if err := entities.EnsureUnused(used); err != nil {
			return err
		}
		return uc.groups.Delete(ctx, in.CompanyID, in.ID)
	})
}

func (uc *PriceUseCases) Get(ctx context.Context, in dto.ByID[vo.PriceID]) (dto.Price, error) {
	return read(ctx, uc.base, in.Actor, vo.PermPriceRead, func() (dto.Price, error) {
		p, err := uc.prices.Get(ctx, in.CompanyID, in.ID)
		if err != nil {
			return p, err
		}
		return p, uc.itemRefs(ctx, in.CompanyID, []*dto.Ref{&p.Item})
	})
}

func (uc *PriceUseCases) List(ctx context.Context, in dto.List[dto.PriceFilter]) (listing.Result[dto.Price], error) {
	return read(ctx, uc.base, in.Actor, vo.PermPriceRead, func() (listing.Result[dto.Price], error) {
		res, err := uc.prices.List(ctx, in.CompanyID, in.Filter)
		if err != nil {
			return res, err
		}
		refs := make([]*dto.Ref, len(res.Items))
		for i := range res.Items {
			refs[i] = &res.Items[i].Item
		}
		return res, uc.itemRefs(ctx, in.CompanyID, refs)
	})
}

func (uc *PriceUseCases) Create(ctx context.Context, in dto.Create[entities.PriceData]) (dto.Price, error) {
	var id vo.PriceID
	err := uc.write(ctx, in.Actor, vo.PermPriceManage, func(ctx context.Context) error {
		p, err := entities.NewPrice(in.CompanyID, in.Data)
		if err != nil {
			return err
		}
		if err := uc.requireItems(ctx, in.CompanyID, []vo.ItemID{in.Data.ItemID}); err != nil {
			return err
		}
		if err := uc.checkTarget(ctx, in.CompanyID, p.Data(), nil); err != nil {
			return err
		}
		id = p.ID()
		return uc.prices.Create(ctx, p)
	})
	if err != nil {
		return dto.Price{}, err
	}
	return uc.Get(ctx, dto.ByID[vo.PriceID]{Actor: in.Actor, ID: id})
}

func (uc *PriceUseCases) Update(ctx context.Context, in dto.Update[vo.PriceID, entities.PriceData]) (dto.Price, error) {
	err := uc.write(ctx, in.Actor, vo.PermPriceManage, func(ctx context.Context) error {
		p, err := uc.prices.FindByID(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if err := p.Update(in.Data); err != nil {
			return err
		}
		id := p.ID()
		if err := uc.checkTarget(ctx, in.CompanyID, p.Data(), &id); err != nil {
			return err
		}
		return uc.prices.Update(ctx, p)
	})
	if err != nil {
		return dto.Price{}, err
	}
	return uc.Get(ctx, dto.ByID[vo.PriceID]{Actor: in.Actor, ID: in.ID})
}

func (uc *PriceUseCases) Delete(ctx context.Context, in dto.ByID[vo.PriceID]) error {
	return uc.write(ctx, in.Actor, vo.PermPriceManage, func(ctx context.Context) error {
		return uc.prices.Delete(ctx, in.CompanyID, in.ID)
	})
}

// checkTarget: ล็อกกลุ่ม / ลูกค้า (ต้องมีอยู่และใช้งาน) แล้วตรวจช่วงวันที่ไม่ทับราคาอื่น
func (uc *PriceUseCases) checkTarget(ctx context.Context, companyID vo.CompanyID, d entities.PriceData, except *vo.PriceID) error {
	active, err := uc.prices.LockTarget(ctx, companyID, d)
	if err != nil {
		return err
	}
	if !active {
		if d.GroupID != nil {
			return domain.ErrPriceGroupInactive
		}
		return domain.ErrCustomerInactive
	}
	from, err := uc.prices.Overlap(ctx, companyID, d, except)
	if err != nil {
		return err
	}
	if from != nil {
		return fmt.Errorf("%w: price from %s", domain.ErrPriceOverlap, from.Format("2006-01-02"))
	}
	return nil
}

// Lookup: ราคาของสินค้าสำหรับเอกสารของลูกค้า ณ วันที่ — ผู้ที่ออกใบเสนอราคา / ใบสั่งขาย / เอกสารขาย หรือดูราคาได้
// แปลงราคารวม / ไม่รวม VAT ให้ตรงกับเอกสาร (ปัดตามทศนิยมยอดเงินของบริษัท); สินค้าที่ไม่มีราคาไม่อยู่ในผลลัพธ์
func (uc *PriceUseCases) Lookup(ctx context.Context, a dto.Actor, in dto.PriceLookupInput) ([]dto.PriceQuote, error) {
	if err := uc.authorizeAny(ctx, a, vo.PermPriceRead, vo.PermQuotationManage, vo.PermOrderManage, vo.PermInvoicePost); err != nil {
		return nil, err
	}
	if !vo.IsDateOnly(in.Date) {
		return nil, domain.ErrInvalidDate
	}
	if len(in.ItemIDs) > entities.MaxLines {
		return nil, fmt.Errorf("%w: at most %d items", domain.ErrInvalidLine, entities.MaxLines)
	}
	settings, err := uc.settings.Get(ctx, a.CompanyID)
	if err != nil {
		return nil, err
	}
	vat, err := saleVat(settings, in.PriceIncludesVat, in.VatRate)
	if err != nil {
		return nil, err
	}
	company, err := uc.org.CompanySettings(ctx, a.CompanyID)
	if err != nil {
		return nil, err
	}
	rules, err := uc.prices.Lookup(ctx, a.CompanyID, in.CustomerID, in.Date, in.ItemIDs)
	if err != nil {
		return nil, err
	}
	out := make([]dto.PriceQuote, len(rules))
	for i, r := range rules {
		out[i] = dto.PriceQuote{ItemID: r.ItemID.String(), UnitPrice: entities.ConvertPrice(r.UnitPrice, r.PriceIncludesVat, vat, company.AmountDecimals),
			Source: r.Source}
	}
	return out, nil
}

// authorizeAny: ผ่านเมื่อมีสิทธิ์ใดสิทธิ์หนึ่ง (error อื่นที่ไม่ใช่ไม่มีสิทธิ์คืนทันที)
func (b base) authorizeAny(ctx context.Context, a dto.Actor, perms ...vo.Permission) error {
	var err error
	for _, p := range perms {
		if err = b.authorize(ctx, a, p); err == nil || !errors.Is(err, domain.ErrForbidden) {
			return err
		}
	}
	return err
}

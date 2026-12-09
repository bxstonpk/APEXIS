package usecases

import (
	"context"
	"fmt"

	"apexis/backend/internal/modules/inventory/application/dto"
	"apexis/backend/internal/modules/inventory/application/ports"
	"apexis/backend/internal/modules/inventory/application/ports/repositories"
	"apexis/backend/internal/modules/inventory/domain/entities"
	domain "apexis/backend/internal/modules/inventory/domain/errors"
	"apexis/backend/internal/modules/inventory/domain/services"
	vo "apexis/backend/internal/modules/inventory/domain/value_objects"
	"apexis/backend/internal/platform/listing"
	"apexis/backend/internal/platform/numbering"
)

// CountUseCases จัดการใบตรวจนับ: draft (บันทึกยอดนับ) -> confirmed (ออกใบปรับปรุงสต็อกส่วนต่าง) -> cancelled
type CountUseCases struct {
	base
	counts     repositories.CountRepository
	stock      repositories.StockRepository
	items      repositories.ItemRepository
	warehouses repositories.WarehouseRepository
	categories repositories.CategoryRepository
	docRepo    repositories.DocumentRepository
	docs       *DocumentUseCases
}

func (uc *CountUseCases) Get(ctx context.Context, in dto.ByID[vo.CountID]) (dto.Count, error) {
	return read(ctx, uc.base, in.Actor, vo.PermCountRead, func() (dto.Count, error) {
		return uc.counts.Get(ctx, in.CompanyID, in.ID)
	})
}

func (uc *CountUseCases) List(ctx context.Context, in dto.List[dto.CountFilter]) (listing.Result[dto.CountSummary], error) {
	return read(ctx, uc.base, in.Actor, vo.PermCountRead, func() (listing.Result[dto.CountSummary], error) {
		return uc.counts.List(ctx, in.CompanyID, in.Filter)
	})
}

// Create สร้าง draft พร้อมรายการสินค้าของคลัง (ยอดตามระบบ ณ สิ้นวันที่นับ) — เกิน MaxLines = ให้แยกตามหมวด
func (uc *CountUseCases) Create(ctx context.Context, in dto.Create[dto.CountCreate]) (dto.Count, error) {
	var c *entities.Count
	err := uc.writeWith(ctx, in.Actor, vo.PermCountManage, func(ctx context.Context, s ports.CompanySettings) error {
		d := in.Data
		if err := uc.checkWarehouse(ctx, in.CompanyID, d.WarehouseID); err != nil {
			return err
		}
		if d.CategoryID != nil {
			if _, err := uc.categories.FindByID(ctx, in.CompanyID, *d.CategoryID); err != nil {
				return err
			}
		}
		ids, err := uc.stock.CountItems(ctx, in.CompanyID, d.WarehouseID, d.Date, d.CategoryID, d.AllItems, entities.MaxLines+1)
		if err != nil {
			return err
		}
		if len(ids) > entities.MaxLines {
			return fmt.Errorf("%w: more than %d items to count (filter by category)", domain.ErrInvalidLine, entities.MaxLines)
		}
		lines := make([]entities.CountLine, len(ids))
		for i, id := range ids {
			lines[i] = entities.CountLine{ItemID: id}
		}
		data := entities.CountData{WarehouseID: d.WarehouseID, Date: d.Date, Description: d.Description, Lines: lines}
		if c, err = entities.NewCount(in.CompanyID, in.UserID, data, s.QuantityDecimals); err != nil {
			return err
		}
		if err := uc.refresh(ctx, in.CompanyID, c); err != nil {
			return err
		}
		return uc.counts.Create(ctx, c)
	})
	if err != nil {
		return dto.Count{}, err
	}
	return uc.counts.Get(ctx, in.CompanyID, c.ID())
}

// Update บันทึกยอดนับ (แทนที่บรรทัดทั้งชุด — เพิ่มสินค้าได้) แล้วคำนวณยอดตามระบบใหม่
func (uc *CountUseCases) Update(ctx context.Context, in dto.Update[vo.CountID, dto.CountUpdate]) (dto.Count, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermCountManage, func(ctx context.Context, s ports.CompanySettings) error {
		c, err := uc.counts.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if err := c.Update(in.Data.Description, in.Data.Lines, s.QuantityDecimals); err != nil {
			return err
		}
		if _, err := uc.checkItems(ctx, in.CompanyID, c.ItemIDs(), false); err != nil {
			return err
		}
		if err := uc.refresh(ctx, in.CompanyID, c); err != nil {
			return err
		}
		return uc.counts.Update(ctx, c)
	})
	if err != nil {
		return dto.Count{}, err
	}
	return uc.counts.Get(ctx, in.CompanyID, in.ID)
}

// Delete ลบ draft (ไม่มีผลต่อสต็อก)
func (uc *CountUseCases) Delete(ctx context.Context, in dto.ByID[vo.CountID]) error {
	return uc.write(ctx, in.Actor, vo.PermCountManage, func(ctx context.Context) error {
		c, err := uc.counts.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if err := c.EnsureDraft(); err != nil {
			return err
		}
		return uc.counts.Delete(ctx, in.CompanyID, in.ID)
	})
}

// Confirm: lock ใบนับ -> คลัง / สินค้าต้อง active -> งวดเปิด -> lock ชั้นต้นทุนของสินค้าในคลัง (กันตัดสต็อกพร้อมกัน)
// -> ยอดตามระบบล่าสุด -> ออกเลขที่ -> ใบปรับปรุงส่วนต่าง (ผ่านทันที, เลขอ้างอิง = เลขที่ใบนับ) — transaction เดียว
func (uc *CountUseCases) Confirm(ctx context.Context, in dto.ByID[vo.CountID]) (dto.Count, error) {
	err := uc.writeWith(ctx, in.Actor, vo.PermCountManage, func(ctx context.Context, s ports.CompanySettings) error {
		if err := uc.authorize(ctx, in.Actor, vo.PermDocumentPost); err != nil {
			return err
		}
		c, err := uc.counts.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if err := c.EnsureDraft(); err != nil {
			return err
		}
		data := c.Data()
		if err := uc.checkWarehouse(ctx, in.CompanyID, data.WarehouseID); err != nil {
			return err
		}
		codes, err := uc.checkItems(ctx, in.CompanyID, c.ItemIDs(), true)
		if err != nil {
			return err
		}
		period, err := uc.docs.openPeriodAt(ctx, in.CompanyID, data.Date)
		if err != nil {
			return err
		}
		if len(data.Lines) > 0 {
			keys := make([]services.StockKey, len(data.Lines))
			for i, l := range data.Lines {
				keys[i] = services.StockKey{ItemID: l.ItemID, WarehouseID: data.WarehouseID}
			}
			if _, err := uc.stock.LockLayers(ctx, in.CompanyID, keys, data.Date); err != nil {
				return err
			}
		}
		if err := uc.refresh(ctx, in.CompanyID, c); err != nil {
			return err
		}
		costs, err := uc.stock.LastCosts(ctx, in.CompanyID, data.WarehouseID, data.Date, c.ItemIDs())
		if err != nil {
			return err
		}
		adj, err := c.Adjustments(costs, codes)
		if err != nil {
			return err
		}
		format, err := uc.org.DocumentFormat(ctx, in.CompanyID, vo.CountNumberingKey)
		if err != nil {
			return err
		}
		nc := numbering.Context{Date: data.Date, FiscalYear: period.FiscalYear}
		n, err := uc.docRepo.NextNumber(ctx, in.CompanyID, vo.CountSequence, format.PeriodKey(nc))
		if err != nil {
			return err
		}
		conf := entities.CountConfirmation{CountNo: format.Render(nc, n), By: in.UserID, At: uc.now()}
		if len(adj) > 0 {
			doc, err := entities.NewDocument(in.CompanyID, in.UserID, entities.DocumentData{
				Type: vo.DocAdjustment, Date: data.Date, WarehouseID: data.WarehouseID, Reference: conf.CountNo,
				Description: "ปรับปรุงตามใบตรวจนับ " + conf.CountNo, Lines: adj,
			}, s.QuantityDecimals)
			if err != nil {
				return err
			}
			if err := uc.docRepo.Create(ctx, doc); err != nil {
				return err
			}
			if err := uc.docs.post(ctx, in.Actor, s, doc); err != nil {
				return err
			}
			id := doc.ID()
			conf.AdjustmentID = &id
		}
		if err := uc.counts.Update(ctx, c); err != nil { // ยอดตามระบบล่าสุดที่ใช้คำนวณส่วนต่าง
			return err
		}
		if err := c.Confirm(conf); err != nil {
			return err
		}
		return uc.counts.UpdateStatus(ctx, c)
	})
	if err != nil {
		return dto.Count{}, err
	}
	return uc.counts.Get(ctx, in.CompanyID, in.ID)
}

// Cancel ยกเลิกใบนับที่ยืนยันแล้ว พร้อมยกเลิกใบปรับปรุง (คืนชั้นต้นทุน — ของที่นับเกินถูกใช้ไปแล้วยกเลิกไม่ได้)
func (uc *CountUseCases) Cancel(ctx context.Context, in dto.ByID[vo.CountID]) (dto.Count, error) {
	err := uc.write(ctx, in.Actor, vo.PermCountManage, func(ctx context.Context) error {
		if err := uc.authorize(ctx, in.Actor, vo.PermDocumentPost); err != nil {
			return err
		}
		c, err := uc.counts.FindForUpdate(ctx, in.CompanyID, in.ID)
		if err != nil {
			return err
		}
		if c.Status() != vo.CountConfirmed {
			return domain.ErrCountNotConfirmed
		}
		if adj := c.AdjustmentID(); adj != nil {
			if err := uc.docs.cancel(ctx, in.Actor, *adj); err != nil {
				return err
			}
		}
		if err := c.Cancel(in.UserID, uc.now()); err != nil {
			return err
		}
		return uc.counts.UpdateStatus(ctx, c)
	})
	if err != nil {
		return dto.Count{}, err
	}
	return uc.counts.Get(ctx, in.CompanyID, in.ID)
}

// refresh: ยอดตามระบบของทุกบรรทัด ณ สิ้นวันที่นับ (query เดียว)
func (uc *CountUseCases) refresh(ctx context.Context, companyID vo.CompanyID, c *entities.Count) error {
	q, err := uc.stock.Balances(ctx, companyID, c.Data().WarehouseID, c.Data().Date, c.ItemIDs())
	if err != nil {
		return err
	}
	c.SetSystemQuantities(q)
	return nil
}

func (uc *CountUseCases) checkWarehouse(ctx context.Context, companyID vo.CompanyID, id vo.WarehouseID) error {
	whs, err := uc.warehouses.FindByIDs(ctx, companyID, []vo.WarehouseID{id})
	if err != nil {
		return err
	}
	if len(whs) == 0 {
		return domain.ErrWarehouseNotFound
	}
	if !whs[0].IsActive() {
		return domain.ErrWarehouseInactive
	}
	return nil
}

// checkItems: สินค้าต้องมีอยู่และเป็นชนิด stock (forPosting: active ด้วย) — คืนรหัสสินค้าไว้ใช้ในข้อความ error
func (uc *CountUseCases) checkItems(ctx context.Context, companyID vo.CompanyID, ids []vo.ItemID, forPosting bool) (map[vo.ItemID]string, error) {
	codes := make(map[vo.ItemID]string, len(ids))
	if len(ids) == 0 {
		return codes, nil
	}
	items, err := uc.items.FindByIDs(ctx, companyID, ids)
	if err != nil {
		return nil, err
	}
	for _, i := range items {
		if i.Data().Type != vo.ItemStock || (forPosting && !i.IsStockable()) {
			return nil, fmt.Errorf("%w: item %s", domain.ErrItemNotStocked, i.Data().Code)
		}
		codes[i.ID()] = i.Data().Code
	}
	if len(items) != len(ids) {
		return nil, domain.ErrItemNotFound
	}
	return codes, nil
}

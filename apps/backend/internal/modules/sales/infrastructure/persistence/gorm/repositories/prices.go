package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"apexis/backend/internal/modules/sales/application/dto"
	ports "apexis/backend/internal/modules/sales/application/ports/repositories"
	"apexis/backend/internal/modules/sales/domain/entities"
	domain "apexis/backend/internal/modules/sales/domain/errors"
	vo "apexis/backend/internal/modules/sales/domain/value_objects"
	gp "apexis/backend/internal/modules/sales/infrastructure/persistence/gorm"
	"apexis/backend/internal/modules/sales/infrastructure/persistence/gorm/models"
	"apexis/backend/internal/platform/database"
	"apexis/backend/internal/platform/listing"
)

// ---------- กลุ่มราคา ----------

var _ ports.PriceGroupRepository = (*PriceGroupRepository)(nil)

type PriceGroupRepository struct{ db *gorm.DB }

func NewPriceGroupRepository(db *gorm.DB) *PriceGroupRepository { return &PriceGroupRepository{db: db} }

func (r *PriceGroupRepository) Create(ctx context.Context, g *entities.PriceGroup) error {
	m := gp.PriceGroupToModel(g)
	now := time.Now().UTC()
	m.CreatedAt, m.UpdatedAt = now, now
	if err := database.Conn(ctx, r.db).Create(&m).Error; err != nil {
		if database.IsUniqueViolation(err) {
			return domain.ErrCodeExists
		}
		return err
	}
	return nil
}

func (r *PriceGroupRepository) Update(ctx context.Context, g *entities.PriceGroup) error {
	m := gp.PriceGroupToModel(g)
	m.UpdatedAt = time.Now().UTC()
	res := database.Conn(ctx, r.db).Model(&m).Where("company_id = ?", m.CompanyID).Select("code", "name", "status", "updated_at").Updates(&m)
	if res.Error != nil {
		if database.IsUniqueViolation(res.Error) {
			return domain.ErrCodeExists
		}
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrPriceGroupNotFound
	}
	return nil
}

// Delete: ราคาของกลุ่มถูกลบตาม (FK CASCADE); ลูกค้าที่อ้างกลุ่มกันด้วย FK RESTRICT
func (r *PriceGroupRepository) Delete(ctx context.Context, companyID vo.CompanyID, id vo.PriceGroupID) error {
	res := database.Conn(ctx, r.db).Where("company_id = ? AND id = ?", uuidOf(companyID), uuidOf(id)).Delete(&models.PriceGroupModel{})
	if res.Error != nil {
		if database.IsForeignKeyViolation(res.Error) {
			return domain.ErrInUse
		}
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrPriceGroupNotFound
	}
	return nil
}

func (r *PriceGroupRepository) FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.PriceGroupID) (*entities.PriceGroup, error) {
	var m models.PriceGroupModel
	err := database.Conn(ctx, r.db).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("company_id = ? AND id = ?", uuidOf(companyID), uuidOf(id)).Take(&m).Error
	if database.IsNotFound(err) {
		return nil, domain.ErrPriceGroupNotFound
	}
	if err != nil {
		return nil, err
	}
	return gp.PriceGroupToEntity(m), nil
}

// HasCustomers: ลูกค้า (ที่ยังไม่ถูกลบ) อยู่ในกลุ่ม
func (r *PriceGroupRepository) HasCustomers(ctx context.Context, companyID vo.CompanyID, id vo.PriceGroupID) (bool, error) {
	return exists(ctx, r.db, []string{"SELECT 1 FROM sales_customers WHERE company_id = ? AND price_group_id = ? AND deleted_at IS NULL"},
		uuidOf(companyID), uuidOf(id))
}

type priceGroupRow struct {
	ID        uuid.UUID
	Code      string
	Name      string
	Status    string
	Customers int
	Prices    int
	Total     int64
}

func (r priceGroupRow) dto() dto.PriceGroup {
	return dto.PriceGroup{ID: r.ID.String(), Code: r.Code, Name: r.Name, Status: r.Status, Customers: r.Customers, Prices: r.Prices}
}

// จำนวนลูกค้า / ราคา เป็น subquery ต่อแถว (index: sales_customers.price_group_id, sales_prices.group_id)
const priceGroupColumns = `g.id, g.code, g.name, g.status,
	(SELECT COUNT(*) FROM sales_customers AS c WHERE c.price_group_id = g.id AND c.deleted_at IS NULL) AS customers,
	(SELECT COUNT(*) FROM sales_prices AS p WHERE p.group_id = g.id) AS prices`

func (r *PriceGroupRepository) base(ctx context.Context, companyID vo.CompanyID) *gorm.DB {
	return database.Conn(ctx, r.db).Table("sales_price_groups AS g").Where("g.company_id = ?", uuidOf(companyID))
}

func (r *PriceGroupRepository) Get(ctx context.Context, companyID vo.CompanyID, id vo.PriceGroupID) (dto.PriceGroup, error) {
	var rows []priceGroupRow
	if err := r.base(ctx, companyID).Select(priceGroupColumns).Where("g.id = ?", uuidOf(id)).Limit(1).Scan(&rows).Error; err != nil {
		return dto.PriceGroup{}, err
	}
	if len(rows) == 0 {
		return dto.PriceGroup{}, domain.ErrPriceGroupNotFound
	}
	return rows[0].dto(), nil
}

func (r *PriceGroupRepository) List(ctx context.Context, companyID vo.CompanyID, f dto.PriceGroupFilter) (listing.Result[dto.PriceGroup], error) {
	order, err := database.OrderBy(f.Sort, map[string]string{"code": "g.code", "name": "g.name"}, "g.id")
	if err != nil {
		return listing.Result[dto.PriceGroup]{}, err
	}
	base := func() *gorm.DB {
		q := r.base(ctx, companyID)
		if len(f.Statuses) > 0 {
			q = q.Where("g.status IN ?", f.Statuses)
		}
		return search(q, f.Search, "g.code", "g.name")
	}
	rows, total, err := database.FetchPage(base, priceGroupColumns, order, f.Page, func(r priceGroupRow) int64 { return r.Total })
	return toResult(rows, total, f.Page, priceGroupRow.dto), err
}

// ---------- ราคาขาย ----------

var _ ports.PriceRepository = (*PriceRepository)(nil)

type PriceRepository struct{ db *gorm.DB }

func NewPriceRepository(db *gorm.DB) *PriceRepository { return &PriceRepository{db: db} }

func priceWriteErr(err error) error {
	if database.IsUniqueViolation(err) {
		return domain.ErrPriceOverlap
	}
	return err
}

func (r *PriceRepository) Create(ctx context.Context, p *entities.Price) error {
	m := gp.PriceToModel(p)
	now := time.Now().UTC()
	m.CreatedAt, m.UpdatedAt = now, now
	return priceWriteErr(database.Conn(ctx, r.db).Omit(clause.Associations).Create(&m).Error)
}

func (r *PriceRepository) Update(ctx context.Context, p *entities.Price) error {
	m := gp.PriceToModel(p)
	m.UpdatedAt = time.Now().UTC()
	res := database.Conn(ctx, r.db).Model(&m).Where("company_id = ?", m.CompanyID).
		Select("unit_price", "price_includes_vat", "valid_from", "valid_to", "updated_at").Updates(&m)
	if res.Error != nil {
		return priceWriteErr(res.Error)
	}
	if res.RowsAffected == 0 {
		return domain.ErrPriceNotFound
	}
	return nil
}

func (r *PriceRepository) Delete(ctx context.Context, companyID vo.CompanyID, id vo.PriceID) error {
	res := database.Conn(ctx, r.db).Where("company_id = ? AND id = ?", uuidOf(companyID), uuidOf(id)).Delete(&models.PriceModel{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrPriceNotFound
	}
	return nil
}

func (r *PriceRepository) FindByID(ctx context.Context, companyID vo.CompanyID, id vo.PriceID) (*entities.Price, error) {
	var m models.PriceModel
	err := database.Conn(ctx, r.db).Where("company_id = ? AND id = ?", uuidOf(companyID), uuidOf(id)).Take(&m).Error
	if database.IsNotFound(err) {
		return nil, domain.ErrPriceNotFound
	}
	if err != nil {
		return nil, err
	}
	return gp.PriceToEntity(m), nil
}

func (r *PriceRepository) LockTarget(ctx context.Context, companyID vo.CompanyID, d entities.PriceData) (bool, error) {
	table, id, notFound := "sales_price_groups", uuid.Nil, domain.ErrPriceGroupNotFound
	if d.GroupID != nil {
		id = uuidOf(*d.GroupID)
	} else if d.CustomerID != nil {
		table, id, notFound = "sales_customers", uuidOf(*d.CustomerID), domain.ErrCustomerNotFound
	}
	q := database.Conn(ctx, r.db).Table(table).Select("status").Where("company_id = ? AND id = ?", uuidOf(companyID), id)
	if table == "sales_customers" {
		q = q.Where("deleted_at IS NULL")
	}
	var statuses []string
	if err := q.Clauses(clause.Locking{Strength: "UPDATE"}).Limit(1).Pluck("status", &statuses).Error; err != nil {
		return false, err
	}
	if len(statuses) == 0 {
		return false, notFound
	}
	return statuses[0] == string(vo.StatusActive), nil
}

func (r *PriceRepository) Overlap(ctx context.Context, companyID vo.CompanyID, d entities.PriceData, except *vo.PriceID) (*time.Time, error) {
	q := database.Conn(ctx, r.db).Model(&models.PriceModel{}).Select("valid_from").
		Where("company_id = ? AND item_id = ?", uuidOf(companyID), uuidOf(d.ItemID)).
		Where("(valid_to IS NULL OR valid_to >= ?)", d.ValidFrom)
	if d.ValidTo != nil {
		q = q.Where("valid_from <= ?", *d.ValidTo)
	}
	if d.GroupID != nil {
		q = q.Where("group_id = ?", uuidOf(*d.GroupID))
	} else {
		q = q.Where("customer_id = ?", uuidOf(*d.CustomerID))
	}
	if except != nil {
		q = q.Where("id <> ?", uuidOf(*except))
	}
	var starts []time.Time
	if err := q.Order("valid_from").Limit(1).Pluck("valid_from", &starts).Error; err != nil || len(starts) == 0 {
		return nil, err
	}
	s := dateUTC(starts[0])
	return &s, nil
}

type priceRow struct {
	ID               uuid.UUID
	ItemID           uuid.UUID
	GroupID          *uuid.UUID
	GroupCode        *string
	GroupName        *string
	CustomerID       *uuid.UUID
	CustomerCode     *string
	CustomerName     *string
	UnitPrice        decimal.Decimal
	PriceIncludesVat bool
	ValidFrom        time.Time
	ValidTo          *time.Time
	Total            int64
}

func (r priceRow) dto() dto.Price {
	out := dto.Price{ID: r.ID.String(), Item: dto.Ref{ID: r.ItemID.String()}, UnitPrice: r.UnitPrice, PriceIncludesVat: r.PriceIncludesVat,
		ValidFrom: dateUTC(r.ValidFrom), ValidTo: dateOpt(r.ValidTo)}
	if r.GroupID != nil {
		out.Group = &dto.Ref{ID: r.GroupID.String(), Code: deref(r.GroupCode), Name: deref(r.GroupName)}
	}
	if r.CustomerID != nil {
		out.Customer = &dto.Ref{ID: r.CustomerID.String(), Code: deref(r.CustomerCode), Name: deref(r.CustomerName)}
	}
	return out
}

const priceColumns = `p.id, p.item_id, p.group_id, g.code AS group_code, g.name AS group_name,
	p.customer_id, c.code AS customer_code, c.name AS customer_name, p.unit_price, p.price_includes_vat, p.valid_from, p.valid_to`

// base: JOIN กลุ่มราคา / ลูกค้า (ชื่อในรายการ) — query เดียว
func (r *PriceRepository) base(ctx context.Context, companyID vo.CompanyID) *gorm.DB {
	return database.Conn(ctx, r.db).Table("sales_prices AS p").
		Joins("LEFT JOIN sales_price_groups AS g ON g.id = p.group_id").
		Joins("LEFT JOIN sales_customers AS c ON c.id = p.customer_id").
		Where("p.company_id = ?", uuidOf(companyID))
}

func (r *PriceRepository) Get(ctx context.Context, companyID vo.CompanyID, id vo.PriceID) (dto.Price, error) {
	var rows []priceRow
	if err := r.base(ctx, companyID).Select(priceColumns).Where("p.id = ?", uuidOf(id)).Limit(1).Scan(&rows).Error; err != nil {
		return dto.Price{}, err
	}
	if len(rows) == 0 {
		return dto.Price{}, domain.ErrPriceNotFound
	}
	return rows[0].dto(), nil
}

func (r *PriceRepository) List(ctx context.Context, companyID vo.CompanyID, f dto.PriceFilter) (listing.Result[dto.Price], error) {
	order, err := database.OrderBy(f.Sort, map[string]string{"valid_from": "p.valid_from", "created_at": "p.created_at"}, "p.id")
	if err != nil {
		return listing.Result[dto.Price]{}, err
	}
	base := func() *gorm.DB {
		q := r.base(ctx, companyID)
		if f.ItemID != nil {
			q = q.Where("p.item_id = ?", uuidOf(*f.ItemID))
		}
		if f.GroupID != nil {
			q = q.Where("p.group_id = ?", uuidOf(*f.GroupID))
		}
		if f.CustomerID != nil {
			q = q.Where("p.customer_id = ?", uuidOf(*f.CustomerID))
		}
		if f.Date != nil {
			q = q.Where("p.valid_from <= ? AND (p.valid_to IS NULL OR p.valid_to >= ?)", *f.Date, *f.Date)
		}
		return search(q, f.Search, "g.code", "g.name", "c.code", "c.name")
	}
	rows, total, err := database.FetchPage(base, priceColumns, order, f.Page, func(r priceRow) int64 { return r.Total })
	return toResult(rows, total, f.Page, priceRow.dto), err
}

// Lookup — 1 query: ราคาของลูกค้า หรือของกลุ่มที่ลูกค้าอยู่ (กลุ่มต้องใช้งาน) ที่มีผล ณ วันที่;
// ต่อสินค้าเลือก ราคาเฉพาะลูกค้าก่อน แล้ววันเริ่มล่าสุด (DISTINCT ON)
func (r *PriceRepository) Lookup(ctx context.Context, companyID vo.CompanyID, customerID vo.CustomerID, date time.Time, items []vo.ItemID) ([]dto.PriceRule, error) {
	if len(items) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, len(items))
	for i, it := range items {
		ids[i] = uuidOf(it)
	}
	var rows []struct {
		ItemID           uuid.UUID
		UnitPrice        decimal.Decimal
		PriceIncludesVat bool
		Source           string
	}
	err := database.Conn(ctx, r.db).Raw(`SELECT DISTINCT ON (p.item_id) p.item_id, p.unit_price, p.price_includes_vat,
			CASE WHEN p.customer_id IS NOT NULL THEN 'customer' ELSE 'group' END AS source
		FROM sales_prices AS p
		JOIN sales_customers AS c ON c.id = ? AND c.company_id = p.company_id AND c.deleted_at IS NULL
		LEFT JOIN sales_price_groups AS g ON g.id = c.price_group_id AND g.status = 'active'
		WHERE p.company_id = ? AND p.item_id IN ? AND p.valid_from <= ? AND (p.valid_to IS NULL OR p.valid_to >= ?)
			AND (p.customer_id = c.id OR (g.id IS NOT NULL AND p.group_id = g.id))
		ORDER BY p.item_id, (p.customer_id IS NOT NULL) DESC, p.valid_from DESC`,
		uuidOf(customerID), uuidOf(companyID), ids, date, date).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]dto.PriceRule, len(rows))
	for i, x := range rows {
		out[i] = dto.PriceRule{ItemID: vo.ItemID(x.ItemID), UnitPrice: x.UnitPrice, PriceIncludesVat: x.PriceIncludesVat, Source: x.Source}
	}
	return out, nil
}

// Package requests คือ JSON / URL query ขาเข้าของ sales และการแปลงเป็น input ของ use case
// presentation validation: field ที่ต้องมี, UUID / วันที่ / ตัวเลข / enum — กฎธุรกิจอยู่ใน domain / use case
package requests

import (
	"apexis/backend/internal/platform/thaiaddress"
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"apexis/backend/internal/modules/sales/application/dto"
	"apexis/backend/internal/modules/sales/domain/entities"
	"apexis/backend/internal/modules/sales/domain/services"
	vo "apexis/backend/internal/modules/sales/domain/value_objects"
	"apexis/backend/internal/platform/listing"
	"apexis/backend/internal/platform/numeric"
)

var ErrValidation = errors.New("validation failed")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrValidation}, args...)...)
}

func Invalid(msg string) error { return invalid("%s", msg) }

func required(fields map[string]string) error {
	var missing []string
	for name, val := range fields {
		if strings.TrimSpace(val) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	slices.Sort(missing)
	return invalid("%s is required", strings.Join(missing, ", "))
}

func id[T ~[16]byte](field, raw string) (T, error) {
	v, err := vo.ParseID[T](raw)
	if err != nil {
		return T{}, invalid("%s must be a UUID", field)
	}
	return v, nil
}

func optionalID[T ~[16]byte](field string, raw *string) (*T, error) {
	if raw == nil || *raw == "" {
		return nil, nil
	}
	v, err := id[T](field, *raw)
	return &v, err
}

func date(field, raw string) (time.Time, error) {
	d, err := listing.ParseDate(raw)
	if err != nil {
		return time.Time{}, invalid("%s must be YYYY-MM-DD", field)
	}
	return d, nil
}

func optionalDate(field string, raw *string) (*time.Time, error) {
	if raw == nil || *raw == "" {
		return nil, nil
	}
	d, err := date(field, *raw)
	return &d, err
}

func status(raw string, isCreate bool) (vo.Status, error) {
	if raw == "" {
		if isCreate {
			return vo.StatusActive, nil
		}
		return "", invalid("status is required")
	}
	s, err := vo.ParseStatus(raw)
	if err != nil {
		return "", invalid("status has an invalid value %q", raw)
	}
	return s, nil
}

// Decimal รับตัวเลขเป็น string หรือ number — แปลงแบบไม่ผ่าน float
type Decimal string

func (d *Decimal) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '"' {
		*d = Decimal(bytes.Trim(b, `"`))
	} else {
		*d = Decimal(b)
	}
	return nil
}

func (d *Decimal) parse(field string) (*decimal.Decimal, error) {
	if d == nil || *d == "" || *d == "null" {
		return nil, nil
	}
	v, ok := numeric.Parse(strings.TrimSpace(string(*d)))
	if !ok {
		return nil, invalid("%s must be a decimal number (up to 18 integer digits and 6 decimal places)", field)
	}
	return &v, nil
}

func (d *Decimal) required(field string) (decimal.Decimal, error) {
	v, err := d.parse(field)
	if err != nil {
		return decimal.Zero, err
	}
	if v == nil {
		return decimal.Zero, invalid("%s is required", field)
	}
	return *v, nil
}

func (d *Decimal) orZero(field string) (decimal.Decimal, error) {
	v, err := d.parse(field)
	if err != nil || v == nil {
		return decimal.Zero, err
	}
	return *v, nil
}

// ---------- ค่าตั้ง / ลูกค้า ----------

// Settings: PUT /sales-settings — แทนที่ทั้งก้อน
type Settings struct {
	VatRegistered      *bool    `json:"vat_registered"`
	VatRate            *Decimal `json:"vat_rate"`
	JournalID          *string  `json:"journal_id"`
	ARAccountID        *string  `json:"ar_account_id"`
	OutputVatAccountID *string  `json:"output_vat_account_id"`
	RevenueAccountID   *string  `json:"revenue_account_id"`
	CogsAccountID      *string  `json:"cogs_account_id"`
	// SalesReturnsAccountID: บัญชีรับคืนสินค้าและส่วนลดจ่าย (ใบลดหนี้) — null = ลดบัญชีรายได้ของบรรทัด
	SalesReturnsAccountID *string `json:"sales_returns_account_id"`
	// UndueOutputVatAccountID: ภาษีขายยังไม่ถึงกำหนด (ขายบริการ); DepositAccountID: เงินมัดจำรับ
	UndueOutputVatAccountID *string `json:"undue_output_vat_account_id"`
	DepositAccountID        *string `json:"deposit_account_id"`
}

func (r Settings) ToSettings() (entities.Settings, error) {
	if r.VatRegistered == nil {
		return entities.Settings{}, invalid("vat_registered is required")
	}
	rate, err := r.VatRate.orZero("vat_rate")
	if err != nil {
		return entities.Settings{}, err
	}
	out := entities.Settings{VatRegistered: *r.VatRegistered, VatRate: rate}
	if out.JournalID, err = optionalID[vo.JournalID]("journal_id", r.JournalID); err != nil {
		return entities.Settings{}, err
	}
	for _, f := range []struct {
		name string
		raw  *string
		dst  **vo.AccountID
	}{
		{"ar_account_id", r.ARAccountID, &out.ARAccountID}, {"output_vat_account_id", r.OutputVatAccountID, &out.OutputVatAccountID},
		{"revenue_account_id", r.RevenueAccountID, &out.RevenueAccountID}, {"cogs_account_id", r.CogsAccountID, &out.CogsAccountID},
		{"sales_returns_account_id", r.SalesReturnsAccountID, &out.SalesReturnsAccountID},
		{"undue_output_vat_account_id", r.UndueOutputVatAccountID, &out.UndueOutputVatAccountID},
		{"deposit_account_id", r.DepositAccountID, &out.DepositAccountID},
	} {
		if *f.dst, err = optionalID[vo.AccountID](f.name, f.raw); err != nil {
			return entities.Settings{}, err
		}
	}
	return out, nil
}

// Customer: POST / PUT /customers — credit_limit ไม่ส่ง / null = ไม่จำกัด
type Customer struct {
	Code            string            `json:"code"`
	Name            string            `json:"name"`
	TaxID           string            `json:"tax_id"`
	BranchNo        string            `json:"branch_no"`
	AddressDetail   *thaiaddress.JSON `json:"address_detail"` // ที่อยู่ตามแบบสรรพากร (ไม่ส่ง = ว่าง)
	PaymentTermDays int               `json:"payment_term_days"`
	TaxType         string            `json:"tax_type"`
	CreditLimit     *Decimal          `json:"credit_limit"`
	PriceGroupID    *string           `json:"price_group_id"` // null / ว่าง = ไม่มีกลุ่มราคา
	Status          string            `json:"status"`
	Branches        []Branch          `json:"branches"` // สาขาเพิ่มเติม (แทนที่ทั้งชุด; ไม่ส่ง = ไม่มี)
}

func (r Customer) ToData(isCreate bool) (entities.CustomerData, error) {
	if err := required(map[string]string{"code": r.Code, "name": r.Name, "tax_type": r.TaxType}); err != nil {
		return entities.CustomerData{}, err
	}
	limit, err := r.CreditLimit.parse("credit_limit")
	if err != nil {
		return entities.CustomerData{}, err
	}
	st, err := status(r.Status, isCreate)
	if err != nil {
		return entities.CustomerData{}, err
	}
	group, err := optionalID[vo.PriceGroupID]("price_group_id", r.PriceGroupID)
	if err != nil {
		return entities.CustomerData{}, err
	}
	return entities.CustomerData{
		PriceGroupID: group,
		Code:         r.Code, Name: r.Name, TaxID: r.TaxID, BranchNo: r.BranchNo, AddressDetail: r.AddressDetail.Address(), PaymentTermDays: r.PaymentTermDays,
		TaxType: vo.TaxType(r.TaxType), CreditLimit: limit, Status: st, Branches: branches(r.Branches),
	}, nil
}

// Branch คือสาขาเพิ่มเติมของลูกค้า
type Branch struct {
	BranchNo      string            `json:"branch_no"`
	Name          string            `json:"name"`
	AddressDetail *thaiaddress.JSON `json:"address_detail"`
}

func branches(in []Branch) []entities.CustomerBranch {
	out := make([]entities.CustomerBranch, len(in))
	for i, b := range in {
		out[i] = entities.CustomerBranch{BranchNo: b.BranchNo, Name: b.Name, AddressDetail: b.AddressDetail.Address()}
	}
	return out
}

// ---------- ใบเสนอราคา / ใบสั่งขาย ----------

type Line struct {
	ItemID      string   `json:"item_id"`
	Description string   `json:"description"`
	Quantity    *Decimal `json:"quantity"`
	UnitPrice   *Decimal `json:"unit_price"`
}

func lines(in []Line) ([]entities.LineData, error) {
	out := make([]entities.LineData, len(in))
	for i, l := range in {
		n := i + 1
		if l.ItemID == "" {
			return nil, invalid("lines[%d].item_id is required", n)
		}
		item, err := id[vo.ItemID](fmt.Sprintf("lines[%d].item_id", n), l.ItemID)
		if err != nil {
			return nil, err
		}
		qty, err := l.Quantity.required(fmt.Sprintf("lines[%d].quantity", n))
		if err != nil {
			return nil, err
		}
		price, err := l.UnitPrice.required(fmt.Sprintf("lines[%d].unit_price", n))
		if err != nil {
			return nil, err
		}
		out[i] = entities.LineData{ItemID: item, Description: l.Description, Quantity: qty, UnitPrice: price}
	}
	return out, nil
}

// Discount: ส่วนลดท้ายบิล — discount_kind none | percent | amount (ว่าง = none), discount_value = ร้อยละ / ยอดเงิน
type Discount struct {
	DiscountKind  string   `json:"discount_kind"`
	DiscountValue *Decimal `json:"discount_value"`
}

func (r Discount) toDiscount() (services.Discount, error) {
	kind, err := services.ParseDiscountKind(r.DiscountKind)
	if err != nil {
		return services.Discount{}, err
	}
	v, err := r.DiscountValue.orZero("discount_value")
	if err != nil {
		return services.Discount{}, err
	}
	return services.Discount{Kind: kind, Value: v}, nil
}

// Quotation: POST / PUT /quotations
type Quotation struct {
	Discount
	CustomerID       string `json:"customer_id"`
	CustomerBranchNo string `json:"customer_branch_no"` // ว่าง = สาขาหลัก
	Date             string `json:"date"`
	ValidUntil       string `json:"valid_until"`
	Reference        string `json:"reference"`
	Description      string `json:"description"`
	PriceIncludesVat bool   `json:"price_includes_vat"`
	Lines            []Line `json:"lines"`
}

func (r Quotation) ToData() (entities.QuotationData, error) {
	if err := required(map[string]string{"customer_id": r.CustomerID, "date": r.Date, "valid_until": r.ValidUntil}); err != nil {
		return entities.QuotationData{}, err
	}
	customer, err := id[vo.CustomerID]("customer_id", r.CustomerID)
	if err != nil {
		return entities.QuotationData{}, err
	}
	d, err := date("date", r.Date)
	if err != nil {
		return entities.QuotationData{}, err
	}
	valid, err := date("valid_until", r.ValidUntil)
	if err != nil {
		return entities.QuotationData{}, err
	}
	ls, err := lines(r.Lines)
	if err != nil {
		return entities.QuotationData{}, err
	}
	disc, err := r.toDiscount()
	if err != nil {
		return entities.QuotationData{}, err
	}
	return entities.QuotationData{
		CustomerID: customer, CustomerBranchNo: r.CustomerBranchNo, Date: d, ValidUntil: valid, Reference: r.Reference, Description: r.Description,
		PriceIncludesVat: r.PriceIncludesVat, Discount: disc, Lines: ls,
	}, nil
}

// Order: POST / PUT /sales-orders — POST ส่ง quotation_id ได้ (ไม่ต้องส่งลูกค้า / บรรทัด: คัดลอกจากใบเสนอราคา)
type Order struct {
	Discount
	QuotationID      *string `json:"quotation_id"`
	CustomerID       string  `json:"customer_id"`
	CustomerBranchNo string  `json:"customer_branch_no"` // ว่าง = สาขาหลัก (มาจากใบเสนอราคา = ตามใบเสนอราคา)
	Date             string  `json:"date"`
	DeliveryDate     *string `json:"delivery_date"`
	Reference        string  `json:"reference"`
	Description      string  `json:"description"`
	PriceIncludesVat bool    `json:"price_includes_vat"`
	Lines            []Line  `json:"lines"`
}

func (r Order) ToData(allowQuotation bool) (entities.OrderData, error) {
	if err := required(map[string]string{"date": r.Date}); err != nil {
		return entities.OrderData{}, err
	}
	d, err := date("date", r.Date)
	if err != nil {
		return entities.OrderData{}, err
	}
	delivery, err := optionalDate("delivery_date", r.DeliveryDate)
	if err != nil {
		return entities.OrderData{}, err
	}
	out := entities.OrderData{CustomerBranchNo: r.CustomerBranchNo, Date: d, DeliveryDate: delivery, Reference: r.Reference, Description: r.Description, PriceIncludesVat: r.PriceIncludesVat}
	if r.QuotationID != nil && *r.QuotationID != "" {
		if !allowQuotation {
			return entities.OrderData{}, invalid("quotation_id can only be set when creating a sales order")
		}
		if out.QuotationID, err = optionalID[vo.QuotationID]("quotation_id", r.QuotationID); err != nil {
			return entities.OrderData{}, err
		}
		if len(r.Lines) > 0 || r.CustomerID != "" {
			return entities.OrderData{}, invalid("customer_id and lines come from the quotation (do not send them with quotation_id)")
		}
		return out, nil
	}
	if out.Discount, err = r.toDiscount(); err != nil {
		return entities.OrderData{}, err
	}
	if err := required(map[string]string{"customer_id": r.CustomerID}); err != nil {
		return entities.OrderData{}, err
	}
	if out.CustomerID, err = id[vo.CustomerID]("customer_id", r.CustomerID); err != nil {
		return entities.OrderData{}, err
	}
	out.Lines, err = lines(r.Lines)
	return out, err
}

// Status: PATCH เอกสาร — {"status": "..."}
type Status struct {
	Status string `json:"status"`
}

// ---------- เอกสารขาย ----------

type Shipment struct {
	OrderLineNo int      `json:"order_line_no"`
	Quantity    *Decimal `json:"quantity"`
}

func shipments(in []Shipment) ([]dto.ShipmentInput, error) {
	out := make([]dto.ShipmentInput, len(in))
	for i, l := range in {
		if l.OrderLineNo < 1 {
			return nil, invalid("lines[%d].order_line_no is required", i+1)
		}
		q, err := l.Quantity.required(fmt.Sprintf("lines[%d].quantity", i+1))
		if err != nil {
			return nil, err
		}
		out[i] = dto.ShipmentInput{OrderLineNo: l.OrderLineNo, Quantity: q}
	}
	return out, nil
}

// SaleLine: บรรทัดเอกสารขาย — อ้างใบสั่งขายใช้ order_line_no + quantity; ออกตรงใช้ item_id / description / quantity / unit_price
type SaleLine struct {
	OrderLineNo int      `json:"order_line_no"`
	ItemID      string   `json:"item_id"`
	Description string   `json:"description"`
	Quantity    *Decimal `json:"quantity"`
	UnitPrice   *Decimal `json:"unit_price"`
}

type DepositUse struct {
	DepositID string   `json:"deposit_id"`
	Amount    *Decimal `json:"amount"`
}

func depositUses(in []DepositUse) ([]dto.DepositInput, error) {
	out := make([]dto.DepositInput, len(in))
	for i, d := range in {
		dep, err := id[vo.InvoiceID](fmt.Sprintf("deposits[%d].deposit_id", i+1), d.DepositID)
		if err != nil {
			return nil, err
		}
		amt, err := d.Amount.required(fmt.Sprintf("deposits[%d].amount", i+1))
		if err != nil {
			return nil, err
		}
		out[i] = dto.DepositInput{DepositID: dep, Amount: amt}
	}
	return out, nil
}

// Sale: POST /sales-invoices (ขายสินค้า) / POST /service-invoices (ขายบริการ)
//
//	อ้างใบสั่งขาย: order_id + lines[{order_line_no, quantity}] (ลูกค้า / ราคา / VAT ตามใบสั่งขาย)
//	ออกตรง: customer_id (+ customer_branch_no) + price_includes_vat (+ vat_rate) + lines[{item_id, description, quantity, unit_price}]
//	warehouse_id บังคับเมื่อมีสินค้า stock (ขายสินค้า); deposits = มัดจำที่หัก (ฐานก่อน VAT)
type Sale struct {
	Discount
	OrderID          string       `json:"order_id"`
	CustomerID       string       `json:"customer_id"`
	CustomerBranchNo string       `json:"customer_branch_no"`
	PriceIncludesVat bool         `json:"price_includes_vat"`
	VatRate          *Decimal     `json:"vat_rate"`
	Date             string       `json:"date"`
	WarehouseID      *string      `json:"warehouse_id"`
	Reference        string       `json:"reference"`
	Description      string       `json:"description"`
	Lines            []SaleLine   `json:"lines"`
	Deposits         []DepositUse `json:"deposits"`
}

func (r Sale) ToInput(kind vo.InvoiceKind) (dto.SaleInput, error) {
	if err := required(map[string]string{"date": r.Date}); err != nil {
		return dto.SaleInput{}, err
	}
	out := dto.SaleInput{Kind: kind, CustomerBranchNo: r.CustomerBranchNo, PriceIncludesVat: r.PriceIncludesVat, Reference: r.Reference, Description: r.Description}
	var err error
	if out.Date, err = date("date", r.Date); err != nil {
		return out, err
	}
	if out.Discount, err = r.toDiscount(); err != nil {
		return out, err
	}
	if out.WarehouseID, err = optionalID[vo.WarehouseID]("warehouse_id", r.WarehouseID); err != nil {
		return out, err
	}
	if kind == vo.KindServiceInvoice && out.WarehouseID != nil {
		return out, invalid("warehouse_id is not used by a service invoice")
	}
	if out.Deposits, err = depositUses(r.Deposits); err != nil {
		return out, err
	}
	if len(r.Lines) == 0 {
		return out, invalid("lines is required")
	}
	if r.OrderID != "" {
		order, err := id[vo.OrderID]("order_id", r.OrderID)
		if err != nil {
			return out, err
		}
		if r.CustomerID != "" || r.VatRate != nil {
			return out, invalid("customer_id and vat_rate come from the sales order (do not send them with order_id)")
		}
		out.OrderID = &order
		out.OrderLines = make([]dto.ShipmentInput, len(r.Lines))
		for i, l := range r.Lines {
			if l.OrderLineNo < 1 {
				return out, invalid("lines[%d].order_line_no is required", i+1)
			}
			q, err := l.Quantity.required(fmt.Sprintf("lines[%d].quantity", i+1))
			if err != nil {
				return out, err
			}
			out.OrderLines[i] = dto.ShipmentInput{OrderLineNo: l.OrderLineNo, Quantity: q}
		}
		return out, nil
	}
	if err := required(map[string]string{"customer_id": r.CustomerID}); err != nil {
		return out, err
	}
	if out.CustomerID, err = id[vo.CustomerID]("customer_id", r.CustomerID); err != nil {
		return out, err
	}
	if r.VatRate != nil {
		rate, err := r.VatRate.required("vat_rate")
		if err != nil {
			return out, err
		}
		out.VatRate = &rate
	}
	out.Lines = make([]dto.SaleLineInput, len(r.Lines))
	for i, l := range r.Lines {
		item, err := id[vo.ItemID](fmt.Sprintf("lines[%d].item_id", i+1), l.ItemID)
		if err != nil {
			return out, err
		}
		q, err := l.Quantity.required(fmt.Sprintf("lines[%d].quantity", i+1))
		if err != nil {
			return out, err
		}
		price, err := l.UnitPrice.required(fmt.Sprintf("lines[%d].unit_price", i+1))
		if err != nil {
			return out, err
		}
		out.Lines[i] = dto.SaleLineInput{ItemID: item, Description: l.Description, Quantity: q, UnitPrice: price}
	}
	return out, nil
}

// Deposit: POST /sales-deposits — amount รวม / ไม่รวม VAT ตาม price_includes_vat
type Deposit struct {
	CustomerID       string   `json:"customer_id"`
	CustomerBranchNo string   `json:"customer_branch_no"`
	OrderID          *string  `json:"order_id"`
	Date             string   `json:"date"`
	Description      string   `json:"description"`
	Reference        string   `json:"reference"`
	Amount           *Decimal `json:"amount"`
	PriceIncludesVat bool     `json:"price_includes_vat"`
	VatRate          *Decimal `json:"vat_rate"`
}

func (r Deposit) ToInput() (dto.DepositDocInput, error) {
	if err := required(map[string]string{"date": r.Date}); err != nil {
		return dto.DepositDocInput{}, err
	}
	out := dto.DepositDocInput{CustomerBranchNo: r.CustomerBranchNo, Description: r.Description, Reference: r.Reference, PriceIncludesVat: r.PriceIncludesVat}
	var err error
	if out.Date, err = date("date", r.Date); err != nil {
		return out, err
	}
	if out.OrderID, err = optionalID[vo.OrderID]("order_id", r.OrderID); err != nil {
		return out, err
	}
	if out.OrderID == nil {
		if err := required(map[string]string{"customer_id": r.CustomerID}); err != nil {
			return out, err
		}
		if out.CustomerID, err = id[vo.CustomerID]("customer_id", r.CustomerID); err != nil {
			return out, err
		}
	}
	if out.Amount, err = r.Amount.required("amount"); err != nil {
		return out, err
	}
	if r.VatRate != nil {
		rate, err := r.VatRate.required("vat_rate")
		if err != nil {
			return out, err
		}
		out.VatRate = &rate
	}
	return out, nil
}

// TaxInvoice: POST /service-invoices/{id}/tax-invoice
type TaxInvoice struct {
	Date string `json:"date"`
}

func (r TaxInvoice) ToInput(invoiceID vo.InvoiceID) (dto.TaxInvoiceInput, error) {
	if err := required(map[string]string{"date": r.Date}); err != nil {
		return dto.TaxInvoiceInput{}, err
	}
	d, err := date("date", r.Date)
	return dto.TaxInvoiceInput{InvoiceID: invoiceID, Date: d}, err
}

// BillingNote: POST /billing-notes
type BillingNote struct {
	CustomerID  string   `json:"customer_id"`
	Date        string   `json:"date"`
	DueDate     string   `json:"due_date"`
	Description string   `json:"description"`
	InvoiceIDs  []string `json:"invoice_ids"`
}

func (r BillingNote) ToInput() (dto.BillingNoteInput, error) {
	if err := required(map[string]string{"customer_id": r.CustomerID, "date": r.Date, "due_date": r.DueDate}); err != nil {
		return dto.BillingNoteInput{}, err
	}
	out := dto.BillingNoteInput{Description: r.Description}
	var err error
	if out.CustomerID, err = id[vo.CustomerID]("customer_id", r.CustomerID); err != nil {
		return out, err
	}
	if out.Date, err = date("date", r.Date); err != nil {
		return out, err
	}
	if out.DueDate, err = date("due_date", r.DueDate); err != nil {
		return out, err
	}
	if len(r.InvoiceIDs) == 0 {
		return out, invalid("invoice_ids is required")
	}
	out.InvoiceIDs = make([]vo.InvoiceID, len(r.InvoiceIDs))
	for i, raw := range r.InvoiceIDs {
		if out.InvoiceIDs[i], err = id[vo.InvoiceID](fmt.Sprintf("invoice_ids[%d]", i+1), raw); err != nil {
			return out, err
		}
	}
	return out, nil
}

// ParseUndueVatFilter: ?end_date=&customer_id=&page=&page_size=
func ParseUndueVatFilter(v url.Values) (dto.UndueVatFilter, error) {
	end, err := requiredDate(v, "end_date")
	if err != nil {
		return dto.UndueVatFilter{}, err
	}
	q := &query{v: v}
	f := dto.UndueVatFilter{End: end, CustomerID: optionalIDParam[vo.CustomerID](q, "customer_id"),
		Page: parse(q, func() (listing.Page, error) { return listing.ParsePage(v) })}
	return f, q.err
}

// ---------- ใบลดหนี้ ----------

// CreditNoteLine: return ส่ง quantity (+ unit_price ไม่ส่ง = ราคาในใบแจ้งหนี้); allowance ส่ง amount
type CreditNoteLine struct {
	InvoiceLineNo int      `json:"invoice_line_no"`
	Quantity      *Decimal `json:"quantity"`
	UnitPrice     *Decimal `json:"unit_price"`
	Amount        *Decimal `json:"amount"`
}

// CreditNote: POST /sales-credit-notes — warehouse_id บังคับเมื่อรับคืนสินค้า stock (kind = return)
type CreditNote struct {
	InvoiceID   string           `json:"invoice_id"`
	Date        string           `json:"date"`
	Kind        string           `json:"kind"`
	Reason      string           `json:"reason"`
	Description string           `json:"description"`
	WarehouseID *string          `json:"warehouse_id"`
	Lines       []CreditNoteLine `json:"lines"`
}

func (r CreditNote) ToInput() (dto.CreditNoteInput, error) {
	if err := required(map[string]string{"invoice_id": r.InvoiceID, "date": r.Date, "kind": r.Kind, "reason": r.Reason}); err != nil {
		return dto.CreditNoteInput{}, err
	}
	inv, err := id[vo.InvoiceID]("invoice_id", r.InvoiceID)
	if err != nil {
		return dto.CreditNoteInput{}, err
	}
	d, err := date("date", r.Date)
	if err != nil {
		return dto.CreditNoteInput{}, err
	}
	kind, err := vo.ParseCreditNoteKind(r.Kind)
	if err != nil {
		return dto.CreditNoteInput{}, invalid("kind must be return or allowance")
	}
	wh, err := optionalID[vo.WarehouseID]("warehouse_id", r.WarehouseID)
	if err != nil {
		return dto.CreditNoteInput{}, err
	}
	if kind == vo.CreditAllowance && wh != nil {
		return dto.CreditNoteInput{}, invalid("warehouse_id is only used with kind return")
	}
	if len(r.Lines) == 0 {
		return dto.CreditNoteInput{}, invalid("lines is required")
	}
	lines := make([]dto.CreditNoteLineInput, len(r.Lines))
	for i, l := range r.Lines {
		if l.InvoiceLineNo < 1 {
			return dto.CreditNoteInput{}, invalid("lines[%d].invoice_line_no is required", i+1)
		}
		line := dto.CreditNoteLineInput{InvoiceLineNo: l.InvoiceLineNo}
		if kind == vo.CreditReturn {
			if line.Quantity, err = l.Quantity.required(fmt.Sprintf("lines[%d].quantity", i+1)); err != nil {
				return dto.CreditNoteInput{}, err
			}
			if line.UnitPrice, err = l.UnitPrice.parse(fmt.Sprintf("lines[%d].unit_price", i+1)); err != nil {
				return dto.CreditNoteInput{}, err
			}
			if l.Amount != nil && *l.Amount != "" {
				return dto.CreditNoteInput{}, invalid("lines[%d].amount is only used with kind allowance", i+1)
			}
		} else {
			if line.Amount, err = l.Amount.required(fmt.Sprintf("lines[%d].amount", i+1)); err != nil {
				return dto.CreditNoteInput{}, err
			}
			if (l.Quantity != nil && *l.Quantity != "") || (l.UnitPrice != nil && *l.UnitPrice != "") {
				return dto.CreditNoteInput{}, invalid("lines[%d].quantity / unit_price are only used with kind return", i+1)
			}
		}
		lines[i] = line
	}
	return dto.CreditNoteInput{InvoiceID: inv, Date: d, Kind: kind, Reason: r.Reason, Description: r.Description, WarehouseID: wh, Lines: lines}, nil
}

// ---------- URL query ----------

type query struct {
	v   url.Values
	err error
}

func parse[T any](q *query, fn func() (T, error)) T {
	var zero T
	if q.err != nil {
		return zero
	}
	v, err := fn()
	if err != nil {
		q.err = err
	}
	return v
}

func optionalIDParam[T ~[16]byte](q *query, key string) *T {
	return parse(q, func() (*T, error) { return listing.ParseOptional(q.v, key, vo.ParseID[T]) })
}

func strs[T ~string](in []T, err error) ([]string, error) {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = string(s)
	}
	return out, err
}

// GET /customers?q=&status=&sort=code|name&page=&page_size=
func ParseCustomerFilter(v url.Values) (dto.CustomerFilter, error) {
	q := &query{v: v}
	f := dto.CustomerFilter{
		Search:       parse(q, func() (string, error) { return listing.ParseSearch(v) }),
		Statuses:     parse(q, func() ([]vo.Status, error) { return listing.ParseList(v, "status", vo.ParseStatus) }),
		PriceGroupID: optionalIDParam[vo.PriceGroupID](q, "price_group_id"),
		Sort: parse(q, func() ([]listing.Sort, error) {
			return listing.ParseSort(v, dto.CustomerSortKeys, dto.DefaultCustomerSort)
		}),
		Page: parse(q, func() (listing.Page, error) { return listing.ParsePage(v) }),
	}
	return f, q.err
}

// DocKind กำหนดค่า status ที่รับของรายการเอกสาร
type DocKind int

const (
	KindQuotation DocKind = iota
	KindOrder
	KindPosted
	KindBilling
)

// ParseDocumentFilter: ?q=&status=&customer_id=&order_id=&invoice_id=&item_id=&start_date=&end_date=&sort=date|document_no|created_at&page=&page_size=
func ParseDocumentFilter(v url.Values, kind DocKind) (dto.DocumentFilter, error) {
	q := &query{v: v}
	f := dto.DocumentFilter{
		Search: parse(q, func() (string, error) { return listing.ParseSearch(v) }),
		Statuses: parse(q, func() ([]string, error) {
			switch kind {
			case KindQuotation:
				return strs(listing.ParseList(v, "status", vo.ParseQuotationStatus))
			case KindOrder:
				return strs(listing.ParseList(v, "status", vo.ParseOrderStatus))
			case KindBilling:
				return strs(listing.ParseList(v, "status", vo.ParseBillingStatus))
			default:
				return strs(listing.ParseList(v, "status", vo.ParseDocStatus))
			}
		}),
		CustomerID: optionalIDParam[vo.CustomerID](q, "customer_id"),
		OrderID:    optionalIDParam[vo.OrderID](q, "order_id"),
		InvoiceID:  optionalIDParam[vo.InvoiceID](q, "invoice_id"),
		ItemID:     optionalIDParam[vo.ItemID](q, "item_id"),
		Sort: parse(q, func() ([]listing.Sort, error) {
			return listing.ParseSort(v, dto.DocumentSortKeys, dto.DefaultDocumentSort)
		}),
		Page: parse(q, func() (listing.Page, error) { return listing.ParsePage(v) }),
	}
	if q.err == nil {
		f.StartDate, f.EndDate, q.err = listing.ParseDateRange(v, "start_date", "end_date")
	}
	return f, q.err
}

// GET /reports?book=outstanding-sales-orders&customer_id=&item_id=&q=&sort=&page=&page_size=
func ParseOutstanding(v url.Values) (dto.OutstandingFilter, error) {
	q := &query{v: v}
	f := dto.OutstandingFilter{
		Search:     parse(q, func() (string, error) { return listing.ParseSearch(v) }),
		CustomerID: optionalIDParam[vo.CustomerID](q, "customer_id"),
		ItemID:     optionalIDParam[vo.ItemID](q, "item_id"),
		Sort: parse(q, func() ([]listing.Sort, error) {
			return listing.ParseSort(v, dto.OutstandingSortKeys, dto.DefaultOutstandingSort)
		}),
		Page: parse(q, func() (listing.Page, error) { return listing.ParsePage(v) }),
	}
	return f, q.err
}

func requiredDate(v url.Values, key string) (time.Time, error) {
	raw := v.Get(key)
	t, err := listing.ParseDate(raw)
	if raw == "" || err != nil {
		return time.Time{}, fmt.Errorf("%w: %s is required (YYYY-MM-DD)", listing.ErrInvalidQuery, key)
	}
	return t, nil
}

// GET /reports?book=ar-aging&end_date=&customer_id=&q=&page=&page_size=
func ParseAging(v url.Values) (dto.AgingFilter, error) {
	q := &query{v: v}
	f := dto.AgingFilter{
		Search:     parse(q, func() (string, error) { return listing.ParseSearch(v) }),
		CustomerID: optionalIDParam[vo.CustomerID](q, "customer_id"),
		Page:       parse(q, func() (listing.Page, error) { return listing.ParsePage(v) }),
	}
	if q.err != nil {
		return f, q.err
	}
	var err error
	f.AsOf, err = requiredDate(v, "end_date")
	return f, err
}

// GET /reports?book=output-vat | withholding-tax-received &start_date=&end_date=&customer_id=&sort=&page=&page_size=
func ParseTax(v url.Values) (dto.TaxFilter, error) {
	q := &query{v: v}
	f := dto.TaxFilter{
		CustomerID: optionalIDParam[vo.CustomerID](q, "customer_id"),
		Sort:       parse(q, func() ([]listing.Sort, error) { return listing.ParseSort(v, dto.TaxSortKeys, dto.DefaultTaxSort) }),
		Page:       parse(q, func() (listing.Page, error) { return listing.ParsePage(v) }),
	}
	if q.err != nil {
		return f, q.err
	}
	var err error
	if f.Start, err = requiredDate(v, "start_date"); err != nil {
		return f, err
	}
	if f.End, err = requiredDate(v, "end_date"); err != nil {
		return f, err
	}
	if f.Start.After(f.End) {
		return f, fmt.Errorf("%w: start_date must not be after end_date", listing.ErrInvalidQuery)
	}
	return f, nil
}

// ---------- ลูกหนี้ยกมา ----------

// Opening: POST /sales-openings {customer_id, date, due_date, reference, description, amount, undue_vat?, offset_account_id}
type Opening struct {
	CustomerID      string   `json:"customer_id"`
	CustomerCode    string   `json:"customer_code"` // นำเข้าเท่านั้น: แทน customer_id
	Date            string   `json:"date"`
	DueDate         string   `json:"due_date"`
	Reference       string   `json:"reference"`
	Description     string   `json:"description"`
	Amount          *Decimal `json:"amount"`
	UndueVat        *Decimal `json:"undue_vat"`
	OffsetAccountID string   `json:"offset_account_id"`
}

func (r Opening) ToInput() (dto.OpeningInput, error) {
	if err := required(map[string]string{"offset_account_id": r.OffsetAccountID}); err != nil {
		return dto.OpeningInput{}, err
	}
	if err := required(map[string]string{"customer_id": r.CustomerID}); err != nil {
		return dto.OpeningInput{}, err
	}
	out, err := r.item("")
	if err != nil {
		return out, err
	}
	out.OffsetAccountID, err = id[vo.AccountID]("offset_account_id", r.OffsetAccountID)
	return out, err
}

// item: ฟิลด์ของใบ (prefix = ตำแหน่งในการนำเข้า เช่น "items[3].")
func (r Opening) item(prefix string) (dto.OpeningInput, error) {
	if err := required(map[string]string{prefix + "date": r.Date, prefix + "due_date": r.DueDate}); err != nil {
		return dto.OpeningInput{}, err
	}
	out := dto.OpeningInput{Reference: r.Reference, Description: r.Description, CustomerCode: strings.TrimSpace(r.CustomerCode)}
	var err error
	switch {
	case r.CustomerID != "":
		if out.CustomerID, err = id[vo.CustomerID](prefix+"customer_id", r.CustomerID); err != nil {
			return out, err
		}
		out.CustomerCode = ""
	case out.CustomerCode == "":
		return out, invalid("%scustomer_id or %scustomer_code is required", prefix, prefix)
	}
	if out.Date, err = date(prefix+"date", r.Date); err != nil {
		return out, err
	}
	if out.DueDate, err = date(prefix+"due_date", r.DueDate); err != nil {
		return out, err
	}
	if out.Amount, err = r.Amount.required(prefix + "amount"); err != nil {
		return out, err
	}
	if out.UndueVat, err = r.UndueVat.orZero(prefix + "undue_vat"); err != nil {
		return out, err
	}
	return out, nil
}

// OpeningImport: POST /sales-openings/import {offset_account_id, items: [Opening ไม่มี offset_account_id]}
type OpeningImport struct {
	OffsetAccountID string    `json:"offset_account_id"`
	Items           []Opening `json:"items"`
}

func (r OpeningImport) ToInput() (dto.OpeningImportInput, error) {
	if err := required(map[string]string{"offset_account_id": r.OffsetAccountID}); err != nil {
		return dto.OpeningImportInput{}, err
	}
	account, err := id[vo.AccountID]("offset_account_id", r.OffsetAccountID)
	if err != nil {
		return dto.OpeningImportInput{}, err
	}
	out := dto.OpeningImportInput{OffsetAccountID: account, Items: make([]dto.OpeningInput, len(r.Items))}
	for i, it := range r.Items {
		if out.Items[i], err = it.item(fmt.Sprintf("items[%d].", i+1)); err != nil {
			return out, err
		}
	}
	return out, nil
}

// Package entities คือ entity ของ purchasing
//
// รูปแบบร่วม: รับข้อมูลดิบผ่าน *Data struct แล้ว validate / normalize เก็บไว้
// Data() / State() คืนข้อมูลที่ผ่านการตรวจแล้ว — Rehydrate* ใช้โดย repository เท่านั้น
package entities

import (
	"apexis/backend/internal/platform/thaiaddress"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/purchasing/domain/errors"
	vo "apexis/backend/internal/modules/purchasing/domain/value_objects"
	"apexis/backend/internal/platform/numeric"
)

// ---------- ค่าตั้งจัดซื้อ ----------

// DefaultVatRate คืออัตรา VAT เริ่มต้น (%) เมื่อบริษัทยังไม่ได้ตั้ง
var DefaultVatRate = decimal.NewFromInt(7)

// Settings คือค่าตั้งจัดซื้อของบริษัท: อัตรา VAT และบัญชีที่ใช้ลงรายการ (nil = ไม่ได้ตั้ง)
type Settings struct {
	VatRate                decimal.Decimal
	JournalID              *vo.JournalID
	GRIRAccountID          *vo.AccountID // รับสินค้ายังไม่ได้รับใบแจ้งหนี้
	APAccountID            *vo.AccountID // เจ้าหนี้การค้า
	InputVatAccountID      *vo.AccountID // ภาษีซื้อ
	PriceVarianceAccountID *vo.AccountID // ผลต่างราคา (perpetual: ราคาใบแจ้งหนี้ต่างจากราคารับสินค้า)
	// PurchaseReturnsAccountID: ส่งคืนสินค้าและส่วนลดรับ (ใบลดหนี้ผู้ขาย) — ไม่ตั้ง = บัญชีซื้อของสินค้า
	PurchaseReturnsAccountID *vo.AccountID
	// UndueInputVatAccountID: ภาษีซื้อยังไม่ถึงกำหนด — ซื้อบริการที่ยังไม่ได้รับใบกำกับภาษี (ม.82/3: ใช้สิทธิเมื่อได้รับใบกำกับ)
	UndueInputVatAccountID *vo.AccountID
	// ServiceExpenseAccountID: บัญชีค่าใช้จ่ายเริ่มต้นของซื้อบริการ (บรรทัดไม่ระบุบัญชีเอง)
	ServiceExpenseAccountID *vo.AccountID
	// DepositAccountID: เงินมัดจำจ่ายล่วงหน้า (มัดจำผู้ขาย — หักในเอกสารซื้อภายหลัง)
	DepositAccountID *vo.AccountID
}

func DefaultSettings() Settings { return Settings{VatRate: DefaultVatRate} }

func NewSettings(s Settings) (Settings, error) {
	if s.VatRate.IsNegative() || s.VatRate.GreaterThan(decimal.NewFromInt(100)) || !numeric.FitsScale(s.VatRate, 2) {
		return Settings{}, domain.ErrInvalidVatRate
	}
	return s, nil
}

// AccountIDs คือบัญชีทั้งหมดที่ตั้งไว้ (ใช้ตรวจกับ ledger)
func (s Settings) AccountIDs() []vo.AccountID {
	var out []vo.AccountID
	for _, p := range []*vo.AccountID{s.GRIRAccountID, s.APAccountID, s.InputVatAccountID, s.PriceVarianceAccountID, s.PurchaseReturnsAccountID, s.UndueInputVatAccountID, s.ServiceExpenseAccountID, s.DepositAccountID} {
		if p != nil {
			out = append(out, *p)
		}
	}
	return out
}

// Require: ค่าตั้งที่ต้องมีก่อนลงบัญชี — คืน ErrSettingsMissing พร้อมชื่อที่ขาด
func (s Settings) Require(fields ...string) error {
	set := map[string]bool{
		"journal_id": s.JournalID != nil, "grir_account_id": s.GRIRAccountID != nil, "ap_account_id": s.APAccountID != nil,
		"input_vat_account_id": s.InputVatAccountID != nil, "price_variance_account_id": s.PriceVarianceAccountID != nil,
		"purchase_returns_account_id": s.PurchaseReturnsAccountID != nil,
		"undue_input_vat_account_id":  s.UndueInputVatAccountID != nil,
		"service_expense_account_id":  s.ServiceExpenseAccountID != nil,
		"deposit_account_id":          s.DepositAccountID != nil,
	}
	var missing []string
	for _, f := range fields {
		if !set[f] {
			missing = append(missing, f)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: %s not set", domain.ErrSettingsMissing, strings.Join(missing, ", "))
	}
	return nil
}

// ---------- ผู้ขาย ----------

type SupplierData struct {
	Code            string
	Name            string
	TaxID           string
	BranchNo        string // เลขสาขาตามใบกำกับภาษี (00000 = สำนักงานใหญ่)
	Address         string
	AddressDetail   thaiaddress.Address // ที่อยู่ตามแบบสรรพากร — Address = ข้อความที่ประกอบจากช่องเหล่านี้
	PaymentTermDays int
	VatRegistered   bool       // จด VAT: ใบสั่งซื้อที่สร้างหลังจากนี้คิด VAT ตามอัตราที่ตั้ง
	TaxType         vo.TaxType // บุคคลธรรมดา (ภ.ง.ด.3) / นิติบุคคล (ภ.ง.ด.53)
	Status          vo.Status
	Branches        []SupplierBranch // สาขาเพิ่มเติม (ไม่รวมสาขาหลัก)
}

// Supplier คือผู้ขาย — แก้สถานะจด VAT ได้ มีผลกับใบสั่งซื้อที่สร้างหลังจากแก้เท่านั้น
type Supplier struct {
	id        vo.SupplierID
	companyID vo.CompanyID
	data      SupplierData
}

func NewSupplier(companyID vo.CompanyID, d SupplierData) (*Supplier, error) {
	n, err := normalizeSupplier(d)
	if err != nil {
		return nil, err
	}
	return &Supplier{id: vo.NewID[vo.SupplierID](), companyID: companyID, data: n}, nil
}

func RehydrateSupplier(id vo.SupplierID, companyID vo.CompanyID, d SupplierData) *Supplier {
	return &Supplier{id: id, companyID: companyID, data: d}
}

func (s *Supplier) ID() vo.SupplierID       { return s.id }
func (s *Supplier) CompanyID() vo.CompanyID { return s.companyID }
func (s *Supplier) Data() SupplierData      { return s.data }
func (s *Supplier) IsActive() bool          { return s.data.Status == vo.StatusActive }

func (s *Supplier) Update(d SupplierData) error {
	n, err := normalizeSupplier(d)
	if err != nil {
		return err
	}
	s.data = n
	return nil
}

// EnsureActive: ใช้กับเอกสารใหม่ได้
func (s *Supplier) EnsureActive() error {
	if !s.IsActive() {
		return domain.ErrSupplierInactive
	}
	return nil
}

func normalizeSupplier(d SupplierData) (SupplierData, error) {
	var err error
	out := SupplierData{VatRegistered: d.VatRegistered}
	if out.Code, err = vo.NewCode(d.Code); err != nil {
		return SupplierData{}, err
	}
	if out.Name, err = vo.NewName(d.Name, 200); err != nil {
		return SupplierData{}, err
	}
	if out.TaxID, err = vo.TaxID(d.TaxID); err != nil {
		return SupplierData{}, err
	}
	if out.BranchNo, err = vo.BranchNo(d.BranchNo); err != nil {
		return SupplierData{}, err
	}
	if out.AddressDetail, err = thaiaddress.New(d.AddressDetail); err != nil {
		return SupplierData{}, err
	}
	out.Address = out.AddressDetail.Format()
	if d.PaymentTermDays < 0 || d.PaymentTermDays > 365 {
		return SupplierData{}, domain.ErrInvalidTerm
	}
	out.PaymentTermDays = d.PaymentTermDays
	if out.TaxType, err = vo.ParseTaxType(string(d.TaxType)); err != nil {
		return SupplierData{}, err
	}
	if out.Status, err = vo.ParseStatus(string(d.Status)); err != nil {
		return SupplierData{}, err
	}
	if out.Branches, err = normalizeBranches(out.BranchNo, d.Branches); err != nil {
		return SupplierData{}, err
	}
	return out, nil
}

// EnsureUnused: ลบไม่ได้ถ้ายังถูกใช้อยู่
func EnsureUnused(used bool) error {
	if used {
		return domain.ErrInUse
	}
	return nil
}

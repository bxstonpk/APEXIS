package entities

import (
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	domain "apexis/backend/internal/modules/assets/domain/errors"
	ds "apexis/backend/internal/modules/assets/domain/services"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
)

// AssetData คือข้อมูลที่ผู้ใช้กรอกของทรัพย์สิน
//   - LifeMonths: 0 = ใช้อายุของหมวด; หมวดที่ไม่คิดค่าเสื่อม (เช่นที่ดิน) อายุ / ราคาซากเป็น 0 เสมอ
type AssetData struct {
	Name         string
	CategoryID   vo.CategoryID
	AcquiredOn   time.Time
	InServiceOn  time.Time
	Cost         vo.Money
	Salvage      vo.Money
	LifeMonths   int
	DepartmentID *vo.DepartmentID
	Location     string
	Note         string
}

// Source คือที่มาของทรัพย์สิน
//   - ledger: บรรทัดเดบิตบัญชีราคาทุน (EntryID, LineNo) ของรายการที่ผ่านแล้ว — ไม่ลงบัญชีซ้ำ
//   - opening: ทรัพย์สินยกมา — ค่าเสื่อมสะสม ณ OpeningAsOf อยู่ในยอดยกมาของบัญชีแล้ว (ไม่ลงบัญชี)
type Source struct {
	Kind               vo.SourceKind
	EntryID            *vo.EntryID
	LineNo             int
	EntryNo            string
	OpeningAsOf        *time.Time
	OpeningAccumulated vo.Money
}

// Accounts คือบัญชีของทรัพย์สิน (คัดลอกจากหมวดตอนขึ้นทะเบียน / เปลี่ยนหมวด)
type Accounts struct {
	Cost    vo.AccountID
	Accum   *vo.AccountID
	Expense *vo.AccountID
}

// Disposal คือการขาย / ตัดจำหน่าย
//   - Depreciation: ค่าเสื่อมตั้งแต่รายการประจำเดือนล่าสุดถึงวันที่จำหน่าย (ลงในรายการจำหน่าย)
//   - BookValue: มูลค่าตามบัญชี ณ วันที่จำหน่าย (เดบิตบัญชีกำไร / ขาดทุนจากการจำหน่าย)
type Disposal struct {
	Kind         vo.DisposalKind
	Date         time.Time
	Reference    string
	Note         string
	Depreciation vo.Money
	BookValue    vo.Money
	EntryID      vo.EntryID
	EntryNo      string
}

type DisposalData struct {
	Kind      vo.DisposalKind
	Date      time.Time
	Reference string
	Note      string
}

type Asset struct {
	ID          vo.AssetID
	CompanyID   vo.CompanyID
	AssetNo     string
	Data        AssetData
	Source      Source
	Accounts    Accounts
	Depreciable bool
	// Accumulated: ค่าเสื่อมสะสม = ยกมา + รายการประจำเดือนที่ผ่านแล้ว (ไม่รวมค่าเสื่อมในรายการจำหน่าย)
	Accumulated vo.Money
	Status      vo.AssetStatus
	Disposal    *Disposal
	CreatedBy   vo.UserID
}

func checkMoney(field string, v vo.Money, decimals int, positive bool) error {
	if v.IsNegative() || (positive && v.IsZero()) || !vo.FitsCompany(v, decimals) {
		return fmt.Errorf("%w: %s", domain.ErrInvalidAmount, field)
	}
	return nil
}

func checkDate(field string, t time.Time) error {
	if !vo.IsDateOnly(t) {
		return fmt.Errorf("%w: %s", domain.ErrInvalidDate, field)
	}
	return nil
}

// normalize ตรวจข้อมูลกับหมวด — หมวดที่ไม่คิดค่าเสื่อม: ราคาซาก / อายุเป็น 0
func normalizeAsset(d AssetData, cat *Category, decimals int) (AssetData, error) {
	var err error
	if d.Name, err = vo.NewName(d.Name, 200); err != nil {
		return d, err
	}
	if d.Location, err = vo.OptionalText(d.Location, 200); err != nil {
		return d, err
	}
	if d.Note, err = vo.OptionalText(d.Note, 500); err != nil {
		return d, err
	}
	if err := checkDate("acquired_on", d.AcquiredOn); err != nil {
		return d, err
	}
	if err := checkDate("in_service_on", d.InServiceOn); err != nil {
		return d, err
	}
	if d.InServiceOn.Before(d.AcquiredOn) {
		return d, domain.ErrInServiceBefore
	}
	if err := checkMoney("cost", d.Cost, decimals, true); err != nil {
		return d, err
	}
	if !cat.Data.Depreciable {
		d.Salvage, d.LifeMonths = decimal.Zero, 0
		return d, nil
	}
	if err := checkMoney("salvage_value", d.Salvage, decimals, false); err != nil {
		return d, err
	}
	if d.Salvage.GreaterThanOrEqual(d.Cost) {
		return d, domain.ErrSalvageTooHigh
	}
	if d.LifeMonths == 0 {
		d.LifeMonths = cat.Data.LifeMonths
	}
	if d.LifeMonths <= 0 || d.LifeMonths > vo.MaxLifeMonths {
		return d, domain.ErrInvalidLife
	}
	return d, nil
}

func accountsOf(cat *Category) Accounts {
	return Accounts{Cost: cat.Data.CostAccountID, Accum: cat.Data.AccumAccountID, Expense: cat.Data.ExpenseAccountID}
}

// NewAsset ขึ้นทะเบียนทรัพย์สิน — หมวดต้อง active; ยกมาต้องมีวันที่ของยอดยกมาและค่าเสื่อมสะสมไม่เกินฐานค่าเสื่อม
func NewAsset(companyID vo.CompanyID, userID vo.UserID, assetNo string, d AssetData, cat *Category, src Source, decimals int) (*Asset, error) {
	if cat.Data.Status != vo.StatusActive {
		return nil, domain.ErrCategoryInactive
	}
	d, err := normalizeAsset(d, cat, decimals)
	if err != nil {
		return nil, err
	}
	switch src.Kind {
	case vo.SourceLedger:
		if src.EntryID == nil || src.LineNo <= 0 {
			return nil, fmt.Errorf("%w: source", domain.ErrSourceNotFound)
		}
		src.OpeningAsOf, src.OpeningAccumulated = nil, decimal.Zero
	case vo.SourceOpening:
		src.EntryID, src.LineNo, src.EntryNo = nil, 0, ""
		if src.OpeningAsOf == nil {
			return nil, fmt.Errorf("%w: opening_as_of", domain.ErrInvalidDate)
		}
		if err := checkDate("opening_as_of", *src.OpeningAsOf); err != nil {
			return nil, err
		}
		if !cat.Data.Depreciable {
			src.OpeningAccumulated = decimal.Zero
		}
		if err := checkMoney("opening_accumulated", src.OpeningAccumulated, decimals, false); err != nil {
			return nil, err
		}
		if src.OpeningAccumulated.GreaterThan(d.Cost.Sub(d.Salvage)) {
			return nil, domain.ErrOpeningTooHigh
		}
	default:
		return nil, domain.ErrInvalidKind
	}
	return &Asset{ID: vo.NewID[vo.AssetID](), CompanyID: companyID, AssetNo: assetNo, Data: d, Source: src, Accounts: accountsOf(cat),
		Depreciable: cat.Data.Depreciable, Accumulated: src.OpeningAccumulated, Status: vo.AssetActive, CreatedBy: userID}, nil
}

// HasDepreciation: มีค่าเสื่อมจากรายการประจำเดือนแล้ว
func (a *Asset) HasDepreciation() bool { return !a.Accumulated.Equal(a.Source.OpeningAccumulated) }

// Update แก้ข้อมูล — ข้อมูลที่มีผลต่อค่าเสื่อม (หมวด / วันที่ / ราคาทุน / ราคาซาก / อายุ) แก้ได้เมื่อยังไม่มีค่าเสื่อมที่ผ่านแล้ว
// แผนก / สถานที่เปลี่ยนด้วยการโอนย้าย (มีประวัติ) เท่านั้น
func (a *Asset) Update(d AssetData, cat *Category, decimals int) error {
	if a.Status != vo.AssetActive {
		return domain.ErrAssetNotActive
	}
	d.DepartmentID, d.Location = a.Data.DepartmentID, a.Data.Location
	if d.CategoryID != a.Data.CategoryID && cat.Data.Status != vo.StatusActive {
		return domain.ErrCategoryInactive
	}
	d, err := normalizeAsset(d, cat, decimals)
	if err != nil {
		return err
	}
	changed := d.CategoryID != a.Data.CategoryID || !d.AcquiredOn.Equal(a.Data.AcquiredOn) || !d.InServiceOn.Equal(a.Data.InServiceOn) ||
		!d.Cost.Equal(a.Data.Cost) || !d.Salvage.Equal(a.Data.Salvage) || d.LifeMonths != a.Data.LifeMonths
	if changed && a.HasDepreciation() {
		return domain.ErrAssetDepreciated
	}
	if a.Source.OpeningAccumulated.GreaterThan(d.Cost.Sub(d.Salvage)) {
		return domain.ErrOpeningTooHigh
	}
	a.Data = d
	if changed {
		a.Accounts, a.Depreciable = accountsOf(cat), cat.Data.Depreciable
	}
	return nil
}

// Transfer โอนย้ายแผนก / สถานที่ — ค่าเสื่อมเดือนถัดไปลงมิติแผนกใหม่
func (a *Asset) Transfer(department *vo.DepartmentID, location string) error {
	if a.Status != vo.AssetActive {
		return domain.ErrAssetNotActive
	}
	loc, err := vo.OptionalText(location, 200)
	if err != nil {
		return err
	}
	same := (department == nil) == (a.Data.DepartmentID == nil) && (department == nil || *department == *a.Data.DepartmentID)
	if same && loc == a.Data.Location {
		return domain.ErrTransferUnchanged
	}
	a.Data.DepartmentID, a.Data.Location = department, loc
	return nil
}

// Cancel ยกเลิกการขึ้นทะเบียน (บรรทัดบัญชีที่มาใช้ขึ้นทะเบียนใหม่ได้) — ต้องยังไม่มีค่าเสื่อมที่ผ่านแล้ว
func (a *Asset) Cancel() error {
	if a.Status != vo.AssetActive {
		return domain.ErrAssetNotActive
	}
	if a.HasDepreciation() {
		return domain.ErrAssetDepreciated
	}
	a.Status = vo.AssetCancelled
	return nil
}

// Basis คือฐานค่าเสื่อมวิธีเส้นตรงของทรัพย์สิน
func (a *Asset) Basis() ds.Basis {
	if !a.Depreciable {
		return ds.Basis{Start: a.Data.InServiceOn, Opening: decimal.Zero, Base: decimal.Zero, Life: decimal.Zero}
	}
	b := ds.Basis{Start: a.Data.InServiceOn, Opening: decimal.Zero, Base: a.Data.Cost.Sub(a.Data.Salvage), Life: decimal.NewFromInt(int64(a.Data.LifeMonths))}
	if a.Source.Kind == vo.SourceOpening && a.Source.OpeningAsOf != nil {
		b.Opening = a.Source.OpeningAccumulated
		if next := a.Source.OpeningAsOf.AddDate(0, 0, 1); next.After(b.Start) {
			b.Life = b.Life.Sub(ds.Units(a.Data.InServiceOn, *a.Source.OpeningAsOf))
			b.Start = next
		}
	}
	return b
}

// DueThrough คือค่าเสื่อมที่ยังไม่ได้ลงถึงสิ้นวัน t (ตามตาราง - ที่ลงแล้ว; ไม่ติดลบ)
func (a *Asset) DueThrough(t time.Time, decimals int) vo.Money {
	if a.Status != vo.AssetActive || !a.Depreciable {
		return decimal.Zero
	}
	due := a.Basis().AccumulatedAt(t, int32(decimals)).Sub(a.Accumulated)
	if due.IsNegative() {
		return decimal.Zero
	}
	return due
}

func (a *Asset) AddDepreciation(amount vo.Money)    { a.Accumulated = a.Accumulated.Add(amount) }
func (a *Asset) RemoveDepreciation(amount vo.Money) { a.Accumulated = a.Accumulated.Sub(amount) }

// Dispose ขาย / ตัดจำหน่าย ณ วันที่ — คิดค่าเสื่อมถึงวันที่จำหน่าย แล้วคืนบรรทัดรายการบัญชี:
//
//	Dr ค่าเสื่อมราคา (ค่าเสื่อมถึงวันจำหน่าย) / Dr ค่าเสื่อมสะสม (ที่ลงไว้แล้ว) / Dr กำไร (ขาดทุน) จากการจำหน่าย (มูลค่าตามบัญชี) / Cr ราคาทุน
//
// รายได้จากการขาย (ถ้ามี) ออกใบกำกับภาษีในระบบขาย เครดิตบัญชีกำไร (ขาดทุน) จากการจำหน่ายบัญชีเดียวกัน
func (a *Asset) Dispose(d DisposalData, disposalAccount vo.AccountID, decimals int) ([]ds.JournalLine, error) {
	if a.Status != vo.AssetActive {
		return nil, domain.ErrAssetNotActive
	}
	if err := checkDate("date", d.Date); err != nil {
		return nil, err
	}
	if d.Date.Before(a.Data.AcquiredOn) {
		return nil, domain.ErrDisposalBeforeStart
	}
	ref, err := vo.OptionalText(d.Reference, 100)
	if err != nil {
		return nil, err
	}
	note, err := vo.OptionalText(d.Note, 500)
	if err != nil {
		return nil, err
	}
	if _, err := vo.ParseDisposalKind(string(d.Kind)); err != nil {
		return nil, err
	}
	dep := a.DueThrough(d.Date, decimals)
	book := a.Data.Cost.Sub(a.Accumulated).Sub(dep)
	desc := a.AssetNo + " " + a.Data.Name
	var lines []ds.JournalLine
	if dep.IsPositive() {
		lines = append(lines, ds.JournalLine{AccountID: *a.Accounts.Expense, Debit: dep, Credit: decimal.Zero, Description: desc, DepartmentID: a.Data.DepartmentID})
	}
	// ค่าเสื่อมถึงวันจำหน่าย (Dr ค่าเสื่อม / Cr ค่าเสื่อมสะสม) หักล้างกับการล้างค่าเสื่อมสะสม — เหลือ Dr ค่าเสื่อมสะสมที่ลงไว้แล้ว
	if a.Accumulated.IsPositive() && a.Accounts.Accum != nil {
		lines = append(lines, ds.JournalLine{AccountID: *a.Accounts.Accum, Debit: a.Accumulated, Credit: decimal.Zero, Description: desc})
	}
	if book.IsPositive() {
		lines = append(lines, ds.JournalLine{AccountID: disposalAccount, Debit: book, Credit: decimal.Zero, Description: desc})
	}
	lines = append(lines, ds.JournalLine{AccountID: a.Accounts.Cost, Debit: decimal.Zero, Credit: a.Data.Cost, Description: desc})
	a.Status = vo.AssetDisposed
	a.Disposal = &Disposal{Kind: d.Kind, Date: d.Date, Reference: ref, Note: note, Depreciation: dep, BookValue: book}
	return lines, nil
}

// SetDisposalEntry บันทึกรายการบัญชีของการจำหน่าย
func (a *Asset) SetDisposalEntry(id vo.EntryID, no string) {
	if a.Disposal != nil {
		a.Disposal.EntryID, a.Disposal.EntryNo = id, no
	}
}

// CancelDisposal ยกเลิกการจำหน่าย — คืนรายการบัญชีที่ต้องกลับรายการ
func (a *Asset) CancelDisposal() (Disposal, error) {
	if a.Status != vo.AssetDisposed || a.Disposal == nil {
		return Disposal{}, domain.ErrAssetNotDisposed
	}
	d := *a.Disposal
	a.Status, a.Disposal = vo.AssetActive, nil
	return d, nil
}

// Transfer คือประวัติการโอนย้ายแผนก / สถานที่
type Transfer struct {
	AssetID          vo.AssetID
	Date             time.Time
	FromDepartmentID *vo.DepartmentID
	ToDepartmentID   *vo.DepartmentID
	FromLocation     string
	ToLocation       string
	Note             string
	CreatedBy        vo.UserID
}

// TransferTo โอนย้ายทรัพย์สิน ณ วันที่ — คืนประวัติที่ต้องบันทึก
func (a *Asset) TransferTo(userID vo.UserID, date time.Time, department *vo.DepartmentID, location, note string) (Transfer, error) {
	if err := checkDate("date", date); err != nil {
		return Transfer{}, err
	}
	if date.Before(a.Data.AcquiredOn) {
		return Transfer{}, fmt.Errorf("%w: date", domain.ErrInvalidDate)
	}
	n, err := vo.OptionalText(note, 500)
	if err != nil {
		return Transfer{}, err
	}
	t := Transfer{AssetID: a.ID, Date: date, FromDepartmentID: a.Data.DepartmentID, FromLocation: a.Data.Location, Note: n, CreatedBy: userID}
	if err := a.Transfer(department, location); err != nil {
		return Transfer{}, err
	}
	t.ToDepartmentID, t.ToLocation = a.Data.DepartmentID, a.Data.Location
	return t, nil
}

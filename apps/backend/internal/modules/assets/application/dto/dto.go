// Package dto คือ input / output ของ use case ของ assets (read model ไม่ใช่ gorm model)
package dto

import (
	"time"

	"apexis/backend/internal/modules/assets/domain/entities"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

type Actor struct {
	UserID    vo.UserID
	CompanyID vo.CompanyID
}

// Ref คือรหัส / ชื่อของข้อมูลอ้างอิง (บัญชี / สมุด / แผนก / หมวด / เอกสาร) — Code ว่างได้
type Ref struct {
	ID   string
	Code string
	Name string
}

// ---------- ค่าตั้ง ----------

type Settings struct {
	Journal         *Ref
	DisposalAccount *Ref
}

type SettingsInput struct {
	Actor
	Settings entities.Settings
}

// ---------- หมวด ----------

type Category struct {
	ID             string
	Code           string
	Name           string
	CostAccount    Ref
	Depreciable    bool
	AccumAccount   *Ref
	ExpenseAccount *Ref
	LifeMonths     int
	Status         vo.Status
	AssetCount     int64
	UpdatedAt      time.Time
}

type CategoryInput struct {
	Actor
	ID   vo.CategoryID
	Data entities.CategoryData
}

var (
	CategorySortKeys    = []string{"code", "name", "updated_at"}
	DefaultCategorySort = []listing.Sort{{Key: "code"}}
)

type CategoryFilter struct {
	Search string
	Status []vo.Status
	Sort   []listing.Sort
	Page   listing.Page
}

// ---------- ทรัพย์สิน ----------

type AssetSummary struct {
	ID          string
	AssetNo     string
	Name        string
	Category    Ref
	AcquiredOn  time.Time
	Cost        vo.Money
	Accumulated vo.Money
	Department  *Ref
	Location    string
	Status      vo.AssetStatus
}

// DepreciationRow คือค่าเสื่อมของทรัพย์สินในรายการประจำเดือนที่ผ่านแล้ว
type DepreciationRow struct {
	RunID      string
	DocumentNo string
	Date       time.Time
	Amount     vo.Money
	EntryID    string
	EntryNo    string
}

type TransferRow struct {
	Date           time.Time
	FromDepartment *Ref
	ToDepartment   *Ref
	FromLocation   string
	ToLocation     string
	Note           string
	CreatedAt      time.Time
}

// Asset คือรายละเอียดทรัพย์สิน: entity + หมวด + ประวัติค่าเสื่อม / การโอนย้าย + ค่าที่คำนวณ
type Asset struct {
	Asset              *entities.Asset
	Category           Ref
	CostAccount        Ref
	AccumAccount       *Ref
	ExpenseAccount     *Ref
	Department         *Ref
	Monthly            vo.Money
	FullyDepreciatedOn *time.Time
	History            []DepreciationRow
	Transfers          []TransferRow
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// AssetInput: Source ใช้ตอนขึ้นทะเบียนเท่านั้น
type AssetInput struct {
	Actor
	ID     vo.AssetID
	Data   entities.AssetData
	Source entities.Source
}

type TransferInput struct {
	Actor
	ID           vo.AssetID
	Date         time.Time
	DepartmentID *vo.DepartmentID
	Location     string
	Note         string
}

type DisposeInput struct {
	Actor
	ID   vo.AssetID
	Data entities.DisposalData
}

var (
	AssetSortKeys    = []string{"asset_no", "name", "acquired_on", "cost"}
	DefaultAssetSort = []listing.Sort{{Key: "asset_no", Desc: true}}
)

type AssetFilter struct {
	Search       string
	CategoryID   *vo.CategoryID
	DepartmentID *vo.DepartmentID
	Status       []vo.AssetStatus
	Sort         []listing.Sort
	Page         listing.Page
}

// SourceKey คือบรรทัดของรายการบัญชีที่เป็นที่มาของทรัพย์สิน
type SourceKey struct {
	EntryID vo.EntryID
	LineNo  int
}

// SourceLine คือบรรทัดเดบิตบัญชีราคาทุนที่ยังขึ้นทะเบียนไม่ครบ
type SourceLine struct {
	EntryID     string
	EntryNo     string
	LineNo      int
	Date        time.Time
	Reference   string
	Description string
	Account     Ref
	Category    Ref
	Amount      vo.Money
	Registered  vo.Money
	Remaining   vo.Money
	Department  *Ref
	Document    *SourceDocument
}

// SourceDocument: เอกสารซื้อของบรรทัดที่มา — Items เฉพาะบรรทัดที่ลงบัญชีราคาทุนเดียวกับบรรทัดที่มา
type SourceDocument struct {
	Type       string
	ID         string
	DocumentNo string
	Supplier   Ref
	Items      []SourceItem
}

type SourceItem struct {
	Item        Ref
	Description string
	Quantity    vo.Money
	Amount      vo.Money
}

type SourceFilter struct {
	CategoryID *vo.CategoryID
	From, To   *time.Time
}

// ---------- ค่าเสื่อมประจำเดือน ----------

type RunSummary struct {
	ID         string
	DocumentNo string
	Year       int
	Month      int
	Date       time.Time
	Total      vo.Money
	Status     vo.RunStatus
	EntryID    string
	EntryNo    string
	AssetCount int64
	CreatedAt  time.Time
}

type RunLine struct {
	Asset      Ref // Code = เลขที่ทรัพย์สิน
	Category   Ref
	Amount     vo.Money
	Department *Ref
}

type Run struct {
	RunSummary
	Lines []RunLine
}

// RunPreview คือค่าเสื่อมของเดือนที่จะลง (ยังไม่ลงบัญชี)
type RunPreview struct {
	Year  int
	Month int
	Date  time.Time
	Total vo.Money
	Lines []RunLine
}

type RunInput struct {
	Actor
	Year  int
	Month int
}

var (
	RunSortKeys    = []string{"period", "created_at"}
	DefaultRunSort = []listing.Sort{{Key: "period", Desc: true}}
)

type RunFilter struct {
	Year   *int
	Status []vo.RunStatus
	Sort   []listing.Sort
	Page   listing.Page
}

// ---------- รายงาน ----------

type RegisterFilter struct {
	AsOf       time.Time
	CategoryID *vo.CategoryID
	Search     string
	Page       listing.Page
}

type RegisterRow struct {
	ID          string
	AssetNo     string
	Name        string
	Category    Ref
	AcquiredOn  time.Time
	Cost        vo.Money
	Accumulated vo.Money
}

type RegisterReport struct {
	AsOf             time.Time
	Rows             []RegisterRow
	Total            int64
	Page             listing.Page
	TotalCost        vo.Money
	TotalAccumulated vo.Money
}

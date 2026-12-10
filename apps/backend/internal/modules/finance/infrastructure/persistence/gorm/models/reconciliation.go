package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ---------- กระทบยอดธนาคาร ----------
// entry_id / line_no ของฝั่งบัญชีเป็นบรรทัดรายการของ ledger (อ้างอิงโดยไม่มี FK ข้าม module)

// BankImportModel: ไฟล์ statement ที่นำเข้า — ลบไฟล์ = ลบบรรทัดของไฟล์ (CASCADE)
type BankImportModel struct {
	ID            uuid.UUID            `gorm:"type:uuid;primaryKey"`
	CompanyID     uuid.UUID            `gorm:"type:uuid;not null;index:idx_fin_bank_imports_account,priority:1"`
	CashAccountID uuid.UUID            `gorm:"type:uuid;not null;index:idx_fin_bank_imports_account,priority:2"`
	CashAccount   *CashAccountModel    `gorm:"foreignKey:CashAccountID;constraint:OnDelete:RESTRICT"`
	FileName      string               `gorm:"size:255;not null;default:''"`
	Lines         int                  `gorm:"not null;check:chk_fin_bank_imports_lines,lines > 0"`
	Skipped       int                  `gorm:"not null;default:0;check:chk_fin_bank_imports_skipped,skipped >= 0"`
	CreatedBy     uuid.UUID            `gorm:"type:uuid;not null"`
	CreatedAt     time.Time            `gorm:"not null"`
	Statement     []BankStatementModel `gorm:"foreignKey:ImportID;constraint:OnDelete:CASCADE"`
}

func (BankImportModel) TableName() string { return "finance_bank_statement_imports" }

// BankStatementModel: บรรทัด statement — amount + เงินเข้า / − เงินออก
type BankStatementModel struct {
	ID            uuid.UUID         `gorm:"type:uuid;primaryKey"`
	CompanyID     uuid.UUID         `gorm:"type:uuid;not null;index:idx_fin_bank_stmt_date,priority:1"`
	CashAccountID uuid.UUID         `gorm:"type:uuid;not null;index:idx_fin_bank_stmt_date,priority:2"`
	CashAccount   *CashAccountModel `gorm:"foreignKey:CashAccountID;constraint:OnDelete:RESTRICT"`
	ImportID      *uuid.UUID        `gorm:"type:uuid;index"`
	Date          time.Time         `gorm:"type:date;not null;index:idx_fin_bank_stmt_date,priority:3"`
	Description   string            `gorm:"size:500;not null;default:''"`
	Reference     string            `gorm:"size:100;not null;default:''"`
	Amount        decimal.Decimal   `gorm:"type:numeric(24,6);not null;check:chk_fin_bank_stmt_amount,amount <> 0"`
	Balance       *decimal.Decimal  `gorm:"type:numeric(24,6)"`
	RowNo         int               `gorm:"not null;default:0"` // ลำดับในไฟล์ / ในคำขอ (เรียงบรรทัดวันเดียวกัน)
	CreatedBy     uuid.UUID         `gorm:"type:uuid;not null"`
	CreatedAt     time.Time         `gorm:"not null"`
}

func (BankStatementModel) TableName() string { return "finance_bank_statement_lines" }

// BankFormatModel: รูปแบบไฟล์ CSV ของทะเบียน (คอลัมน์นับจาก 0, -1 = ไม่มี)
type BankFormatModel struct {
	CompanyID         uuid.UUID         `gorm:"type:uuid;primaryKey"`
	CashAccountID     uuid.UUID         `gorm:"type:uuid;primaryKey"`
	CashAccount       *CashAccountModel `gorm:"foreignKey:CashAccountID;constraint:OnDelete:CASCADE"`
	Encoding          string            `gorm:"size:20;not null"`
	Delimiter         string            `gorm:"size:5;not null"`
	SkipRows          int               `gorm:"not null;default:0"`
	DateColumn        int               `gorm:"not null"`
	DateFormat        string            `gorm:"size:20;not null"`
	DescriptionColumn int               `gorm:"not null;default:-1"`
	ReferenceColumn   int               `gorm:"not null;default:-1"`
	AmountMode        string            `gorm:"size:10;not null;check:chk_fin_bank_formats_mode,amount_mode IN ('split','signed')"`
	WithdrawalColumn  int               `gorm:"not null;default:-1"`
	DepositColumn     int               `gorm:"not null;default:-1"`
	AmountColumn      int               `gorm:"not null;default:-1"`
	BalanceColumn     int               `gorm:"not null;default:-1"`
	UpdatedAt         time.Time         `gorm:"not null"`
}

func (BankFormatModel) TableName() string { return "finance_bank_import_formats" }

// BankMatchModel: การจับคู่ — date = วันที่ล่าสุดของบรรทัด (นับเป็นจับคู่เสร็จ ณ สิ้นเดือนเมื่อ date <= สิ้นเดือน)
type BankMatchModel struct {
	ID            uuid.UUID               `gorm:"type:uuid;primaryKey"`
	CompanyID     uuid.UUID               `gorm:"type:uuid;not null;index:idx_fin_bank_matches_date,priority:1"`
	CashAccountID uuid.UUID               `gorm:"type:uuid;not null;index:idx_fin_bank_matches_date,priority:2"`
	CashAccount   *CashAccountModel       `gorm:"foreignKey:CashAccountID;constraint:OnDelete:RESTRICT"`
	Date          time.Time               `gorm:"type:date;not null;index:idx_fin_bank_matches_date,priority:3"`
	Auto          bool                    `gorm:"not null;default:false"`
	EntryID       *uuid.UUID              `gorm:"type:uuid"` // รายการบัญชีที่สร้างจากบรรทัด statement
	CreatedBy     uuid.UUID               `gorm:"type:uuid;not null"`
	CreatedAt     time.Time               `gorm:"not null"`
	Statement     []BankMatchStmtModel    `gorm:"foreignKey:MatchID;constraint:OnDelete:CASCADE"`
	Book          []BankMatchBookModel    `gorm:"foreignKey:MatchID;constraint:OnDelete:CASCADE"`
	Opening       []BankMatchOpeningModel `gorm:"foreignKey:MatchID;constraint:OnDelete:CASCADE"`
}

func (BankMatchModel) TableName() string { return "finance_bank_matches" }

// BankMatchStmtModel: PK = บรรทัด statement — บรรทัดหนึ่งอยู่ได้ในการจับคู่เดียว (กันจับคู่ซ้ำพร้อมกัน)
type BankMatchStmtModel struct {
	StatementLineID uuid.UUID           `gorm:"type:uuid;primaryKey"`
	StatementLine   *BankStatementModel `gorm:"foreignKey:StatementLineID;constraint:OnDelete:RESTRICT"`
	MatchID         uuid.UUID           `gorm:"type:uuid;not null;index"`
}

func (BankMatchStmtModel) TableName() string { return "finance_bank_match_statement_lines" }

// BankMatchBookModel: PK (company, entry, line) — บรรทัดบัญชีหนึ่งอยู่ได้ในการจับคู่เดียว; เก็บรายละเอียด ณ ตอนจับคู่ไว้แสดง
type BankMatchBookModel struct {
	CompanyID   uuid.UUID       `gorm:"type:uuid;primaryKey"`
	EntryID     uuid.UUID       `gorm:"type:uuid;primaryKey"`
	LineNo      int             `gorm:"primaryKey;autoIncrement:false"`
	MatchID     uuid.UUID       `gorm:"type:uuid;not null;index"`
	EntryNo     string          `gorm:"size:30;not null;default:''"`
	Date        time.Time       `gorm:"type:date;not null"`
	Reference   string          `gorm:"size:100;not null;default:''"`
	Description string          `gorm:"size:500;not null;default:''"`
	Amount      decimal.Decimal `gorm:"type:numeric(24,6);not null"`
}

func (BankMatchBookModel) TableName() string { return "finance_bank_match_book_lines" }

// BankReconModel: เอกสารกระทบยอดรายเดือน — เดือนหนึ่งปิดได้ครั้งเดียว (partial unique เฉพาะ closed)
// CHECK: ยอดตาม statement ที่ปรับแล้ว = ยอดตามบัญชีที่ปรับแล้ว
type BankReconModel struct {
	ID                  uuid.UUID         `gorm:"type:uuid;primaryKey"`
	CompanyID           uuid.UUID         `gorm:"type:uuid;not null;uniqueIndex:uq_fin_bank_recon_month,priority:1,where:status = 'closed';index:idx_fin_bank_recon_account,priority:1"`
	CashAccountID       uuid.UUID         `gorm:"type:uuid;not null;uniqueIndex:uq_fin_bank_recon_month,priority:2;index:idx_fin_bank_recon_account,priority:2"`
	CashAccount         *CashAccountModel `gorm:"foreignKey:CashAccountID;constraint:OnDelete:RESTRICT"`
	Year                int               `gorm:"not null;uniqueIndex:uq_fin_bank_recon_month,priority:3;index:idx_fin_bank_recon_account,priority:3"`
	Month               int               `gorm:"not null;uniqueIndex:uq_fin_bank_recon_month,priority:4;index:idx_fin_bank_recon_account,priority:4;check:chk_fin_bank_recon_month,month BETWEEN 1 AND 12"`
	Status              string            `gorm:"size:20;not null;check:chk_fin_bank_recon_status,status IN ('closed','reopened')"`
	StatementBalance    decimal.Decimal   `gorm:"type:numeric(24,6);not null"`
	BookBalance         decimal.Decimal   `gorm:"type:numeric(24,6);not null"`
	DepositsInTransit   decimal.Decimal   `gorm:"type:numeric(24,6);not null;check:deposits_in_transit >= 0"`
	PaymentsOutstanding decimal.Decimal   `gorm:"type:numeric(24,6);not null;check:payments_outstanding >= 0"`
	BankCredits         decimal.Decimal   `gorm:"type:numeric(24,6);not null;check:bank_credits >= 0"`
	BankDebits          decimal.Decimal   `gorm:"type:numeric(24,6);not null;check:chk_fin_bank_recon_balance,bank_debits >= 0 AND statement_balance + deposits_in_transit - payments_outstanding = book_balance + bank_credits - bank_debits"`
	ClosedBy            uuid.UUID         `gorm:"type:uuid;not null"`
	ClosedAt            time.Time         `gorm:"not null"`
	ReopenedBy          *uuid.UUID        `gorm:"type:uuid"`
	ReopenedAt          *time.Time
	Items               []BankReconItemModel `gorm:"foreignKey:ReconciliationID;constraint:OnDelete:CASCADE"`
}

func (BankReconModel) TableName() string { return "finance_bank_reconciliations" }

// BankReconItemModel: รายการค้าง ณ สิ้นเดือน (side book = entry_id + line_no หรือ opening_item_id, statement = statement_line_id)
// opening_item_id ไม่มี FK — เอกสารที่เปิดใหม่แล้วเก็บไว้เป็นประวัติแม้ยอดยกมาถูกแทนที่
type BankReconItemModel struct {
	ReconciliationID uuid.UUID  `gorm:"type:uuid;primaryKey"`
	Seq              int        `gorm:"primaryKey;autoIncrement:false"`
	Side             string     `gorm:"size:10;not null;check:chk_fin_bank_recon_items_side,side IN ('book','statement')"`
	EntryID          *uuid.UUID `gorm:"type:uuid"`
	LineNo           *int
	StatementLineID  *uuid.UUID      `gorm:"type:uuid"`
	OpeningItemID    *uuid.UUID      `gorm:"type:uuid"`
	Date             time.Time       `gorm:"type:date;not null"`
	EntryNo          string          `gorm:"size:30;not null;default:''"`
	Description      string          `gorm:"size:500;not null;default:''"`
	Reference        string          `gorm:"size:100;not null;default:''"`
	Amount           decimal.Decimal `gorm:"type:numeric(24,6);not null"`
}

func (BankReconItemModel) TableName() string { return "finance_bank_reconciliation_items" }

// BankOpeningModel: ยอดยกมาสำหรับกระทบยอด — ทะเบียนหนึ่งมีได้ 1 รายการ (unique); ลบ = ลบรายการค้าง (CASCADE)
type BankOpeningModel struct {
	ID               uuid.UUID              `gorm:"type:uuid;primaryKey"`
	CompanyID        uuid.UUID              `gorm:"type:uuid;not null;uniqueIndex:uq_fin_bank_openings_account,priority:1"`
	CashAccountID    uuid.UUID              `gorm:"type:uuid;not null;uniqueIndex:uq_fin_bank_openings_account,priority:2"`
	CashAccount      *CashAccountModel      `gorm:"foreignKey:CashAccountID;constraint:OnDelete:RESTRICT"`
	Date             time.Time              `gorm:"type:date;not null"`
	StatementBalance decimal.Decimal        `gorm:"type:numeric(24,6);not null"`
	CreatedBy        uuid.UUID              `gorm:"type:uuid;not null"`
	CreatedAt        time.Time              `gorm:"not null"`
	UpdatedBy        uuid.UUID              `gorm:"type:uuid;not null"`
	UpdatedAt        time.Time              `gorm:"not null"`
	Items            []BankOpeningItemModel `gorm:"foreignKey:OpeningID;constraint:OnDelete:CASCADE"`
}

func (BankOpeningModel) TableName() string { return "finance_bank_openings" }

// BankOpeningItemModel: รายการค้างฝั่งบัญชี ณ วันที่ยกมา — amount = เดบิต − เครดิต (+ เงินฝากระหว่างทาง / − เช็คจ่ายค้าง)
type BankOpeningItemModel struct {
	ID          uuid.UUID       `gorm:"type:uuid;primaryKey"`
	OpeningID   uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:uq_fin_bank_opening_items_seq,priority:1"`
	Seq         int             `gorm:"not null;uniqueIndex:uq_fin_bank_opening_items_seq,priority:2;check:chk_fin_bank_opening_items_seq,seq > 0"`
	Date        time.Time       `gorm:"type:date;not null"`
	Description string          `gorm:"size:500;not null;default:''"`
	Reference   string          `gorm:"size:100;not null;default:''"`
	Amount      decimal.Decimal `gorm:"type:numeric(24,6);not null;check:chk_fin_bank_opening_items_amount,amount <> 0"`
}

func (BankOpeningItemModel) TableName() string { return "finance_bank_opening_items" }

// BankMatchOpeningModel: PK = รายการค้างของยอดยกมา — อยู่ได้ในการจับคู่เดียว; RESTRICT = ลบ / แทนที่รายการที่จับคู่แล้วไม่ได้
type BankMatchOpeningModel struct {
	OpeningItemID uuid.UUID             `gorm:"type:uuid;primaryKey"`
	OpeningItem   *BankOpeningItemModel `gorm:"foreignKey:OpeningItemID;constraint:OnDelete:RESTRICT"`
	MatchID       uuid.UUID             `gorm:"type:uuid;not null;index"`
}

func (BankMatchOpeningModel) TableName() string { return "finance_bank_match_opening_items" }

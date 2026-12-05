// Package models คือ "รูปร่างตาราง" ของ hr สำหรับ gorm เท่านั้น — ไม่มี business rule
//
// ข้อตกลง:
//   - ทุกตารางมี company_id — FK เฉพาะภายใน module; โครงการ / บัญชี / สมุด / ผู้ใช้ ตรวจผ่าน module เจ้าของ
//   - ไม่มี soft delete: ผู้รับเหมาปิดใช้งาน, ใบสรุปค่าแรงยกเลิกด้วยสถานะ (เลขที่ไม่หาย)
//   - จำนวนเงินเป็น NUMERIC(24,6) — ทศนิยมที่ยอมรับกำหนดต่อบริษัท
//   - กฎ 1 คน 1 วัน 1 โครงการ = unique index (company_id, contractor_id, work_date) ของ hr_work_logs
package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type SettingsModel struct {
	CompanyID        uuid.UUID  `gorm:"type:uuid;primaryKey"`
	JournalID        *uuid.UUID `gorm:"type:uuid"`
	LaborAccountID   *uuid.UUID `gorm:"type:uuid"`
	PayableAccountID *uuid.UUID `gorm:"type:uuid"`
	AdvanceAccountID *uuid.UUID `gorm:"type:uuid"`
	UpdatedAt        time.Time  `gorm:"not null"`
}

func (SettingsModel) TableName() string { return "hr_settings" }

type ContractorModel struct {
	ID              uuid.UUID       `gorm:"type:uuid;primaryKey"`
	CompanyID       uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:uq_hr_contractors_code,priority:1;uniqueIndex:uq_hr_contractors_tax_id,priority:1,where:tax_id <> ''"`
	Code            string          `gorm:"size:20;not null;uniqueIndex:uq_hr_contractors_code,priority:2"`
	Name            string          `gorm:"size:200;not null"`
	TaxType         string          `gorm:"size:20;not null;check:chk_hr_contractors_tax_type,tax_type IN ('individual','juristic')"`
	TaxID           string          `gorm:"size:13;not null;default:'';uniqueIndex:uq_hr_contractors_tax_id,priority:2,where:tax_id <> ''"`
	BranchNo        string          `gorm:"size:5;not null;default:''"`
	Address         string          `gorm:"size:500;not null;default:''"`
	Phone           string          `gorm:"size:50;not null;default:''"`
	BankName        string          `gorm:"size:100;not null;default:''"`
	BankAccountNo   string          `gorm:"size:50;not null;default:''"`
	BankAccountName string          `gorm:"size:200;not null;default:''"`
	WhtRate         decimal.Decimal `gorm:"type:numeric(5,2);not null;default:0;check:chk_hr_contractors_wht,wht_rate >= 0 AND wht_rate <= 100"`
	Note            string          `gorm:"size:500;not null;default:''"`
	Status          string          `gorm:"size:20;not null;check:chk_hr_contractors_status,status IN ('active','inactive')"`
	CreatedAt       time.Time       `gorm:"not null"`
	UpdatedAt       time.Time       `gorm:"not null"`
}

func (ContractorModel) TableName() string { return "hr_contractors" }

// RateModel: อัตราทั่วไป (project_site_id NULL) / เฉพาะโครงการ — ไม่ซ้ำวันที่เริ่มใช้ (partial unique index 2 ตัว)
type RateModel struct {
	ID            uuid.UUID        `gorm:"type:uuid;primaryKey"`
	CompanyID     uuid.UUID        `gorm:"type:uuid;not null;index:idx_hr_rates_contractor,priority:1"`
	ContractorID  uuid.UUID        `gorm:"type:uuid;not null;index:idx_hr_rates_contractor,priority:2;uniqueIndex:uq_hr_rates_general,priority:1,where:project_site_id IS NULL;uniqueIndex:uq_hr_rates_project,priority:1,where:project_site_id IS NOT NULL"`
	Contractor    *ContractorModel `gorm:"foreignKey:ContractorID;constraint:OnDelete:RESTRICT"`
	ProjectSiteID *uuid.UUID       `gorm:"type:uuid;uniqueIndex:uq_hr_rates_project,priority:2,where:project_site_id IS NOT NULL"`
	EffectiveFrom time.Time        `gorm:"type:date;not null;uniqueIndex:uq_hr_rates_general,priority:2,where:project_site_id IS NULL;uniqueIndex:uq_hr_rates_project,priority:3,where:project_site_id IS NOT NULL"`
	DailyRate     decimal.Decimal  `gorm:"type:numeric(24,6);not null;check:chk_hr_rates_daily,daily_rate > 0"`
	OtHourlyRate  decimal.Decimal  `gorm:"type:numeric(24,6);not null;check:chk_hr_rates_ot,ot_hourly_rate >= 0"`
	Note          string           `gorm:"size:300;not null;default:''"`
	CreatedAt     time.Time        `gorm:"not null"`
	UpdatedAt     time.Time        `gorm:"not null"`
}

func (RateModel) TableName() string { return "hr_contractor_rates" }

// WorkLogModel: ลงงาน 1 คน 1 วัน (uq_hr_work_logs_day) — ทำงาน (มีโครงการ) / ลา / ขาด (ไม่มีโครงการ)
type WorkLogModel struct {
	ID            uuid.UUID        `gorm:"type:uuid;primaryKey"`
	CompanyID     uuid.UUID        `gorm:"type:uuid;not null;uniqueIndex:uq_hr_work_logs_day,priority:1;index:idx_hr_work_logs_project,priority:1;index:idx_hr_work_logs_date,priority:1"`
	ContractorID  uuid.UUID        `gorm:"type:uuid;not null;uniqueIndex:uq_hr_work_logs_day,priority:2"`
	Contractor    *ContractorModel `gorm:"foreignKey:ContractorID;constraint:OnDelete:RESTRICT"`
	Kind          string           `gorm:"size:10;not null;default:'work';check:chk_hr_work_logs_kind,kind IN ('work','leave','absent')"`
	ProjectSiteID *uuid.UUID       `gorm:"type:uuid;index:idx_hr_work_logs_project,priority:2;check:chk_hr_work_logs_project,(kind = 'work') = (project_site_id IS NOT NULL)"`
	WorkDate      time.Time        `gorm:"type:date;not null;uniqueIndex:uq_hr_work_logs_day,priority:3;index:idx_hr_work_logs_project,priority:3;index:idx_hr_work_logs_date,priority:2"`
	Days          decimal.Decimal  `gorm:"type:numeric(3,1);not null;check:chk_hr_work_logs_days,days IN (0.5, 1)"`
	OtHours       decimal.Decimal  `gorm:"type:numeric(5,2);not null;default:0;check:chk_hr_work_logs_ot,ot_hours >= 0 AND ot_hours <= 24"`
	Note          string           `gorm:"size:200;not null;default:''"`
	CreatedBy     uuid.UUID        `gorm:"type:uuid;not null"`
	CreatedAt     time.Time        `gorm:"not null"`
}

func (WorkLogModel) TableName() string { return "hr_work_logs" }

// JobModel: งานเหมา — amount = quantity × unit_price ปัดตามทศนิยมบริษัท (คำนวณใน domain)
type JobModel struct {
	ID            uuid.UUID        `gorm:"type:uuid;primaryKey"`
	CompanyID     uuid.UUID        `gorm:"type:uuid;not null;index:idx_hr_jobs_date,priority:1;index:idx_hr_jobs_contractor,priority:1"`
	ContractorID  uuid.UUID        `gorm:"type:uuid;not null;index:idx_hr_jobs_contractor,priority:2"`
	Contractor    *ContractorModel `gorm:"foreignKey:ContractorID;constraint:OnDelete:RESTRICT"`
	ProjectSiteID uuid.UUID        `gorm:"type:uuid;not null;index"`
	WorkDate      time.Time        `gorm:"type:date;not null;index:idx_hr_jobs_date,priority:2"`
	Description   string           `gorm:"size:300;not null"`
	Quantity      decimal.Decimal  `gorm:"type:numeric(24,6);not null;check:chk_hr_jobs_qty,quantity > 0"`
	Unit          string           `gorm:"size:30;not null;default:''"`
	UnitPrice     decimal.Decimal  `gorm:"type:numeric(24,6);not null;check:chk_hr_jobs_price,unit_price > 0"`
	Amount        decimal.Decimal  `gorm:"type:numeric(24,6);not null;check:chk_hr_jobs_amount,amount > 0"`
	CreatedAt     time.Time        `gorm:"not null"`
	UpdatedAt     time.Time        `gorm:"not null"`
}

func (JobModel) TableName() string { return "hr_jobs" }

type AdjustmentTypeModel struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
	CompanyID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:uq_hr_adjustment_types_code,priority:1"`
	Code      string    `gorm:"size:20;not null;uniqueIndex:uq_hr_adjustment_types_code,priority:2"`
	Name      string    `gorm:"size:100;not null"`
	Kind      string    `gorm:"size:20;not null;check:chk_hr_adjustment_types_kind,kind IN ('addition','deduction')"`
	AccountID uuid.UUID `gorm:"type:uuid;not null"`
	Status    string    `gorm:"size:20;not null;check:chk_hr_adjustment_types_status,status IN ('active','inactive')"`
	CreatedAt time.Time `gorm:"not null"`
	UpdatedAt time.Time `gorm:"not null"`
}

func (AdjustmentTypeModel) TableName() string { return "hr_adjustment_types" }

// PayRunModel: 1 รอบมีใบที่ไม่ยกเลิกได้ใบเดียว (uq_hr_pay_runs_period); ยอดรวม = ของใบที่อนุมัติแล้ว (ร่าง = 0)
type PayRunModel struct {
	ID               uuid.UUID       `gorm:"type:uuid;primaryKey"`
	CompanyID        uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex:uq_hr_pay_runs_no,priority:1;uniqueIndex:uq_hr_pay_runs_period,priority:1,where:status <> 'cancelled';index:idx_hr_pay_runs_period,priority:1"`
	DocumentNo       string          `gorm:"size:30;not null;uniqueIndex:uq_hr_pay_runs_no,priority:2"`
	PeriodStart      time.Time       `gorm:"type:date;not null;uniqueIndex:uq_hr_pay_runs_period,priority:2,where:status <> 'cancelled';index:idx_hr_pay_runs_period,priority:2;check:chk_hr_pay_runs_start,EXTRACT(DAY FROM period_start) IN (1, 16)"`
	PeriodEnd        time.Time       `gorm:"type:date;not null;check:chk_hr_pay_runs_end,period_end >= period_start"`
	Description      string          `gorm:"size:500;not null;default:''"`
	Status           string          `gorm:"size:20;not null;check:chk_hr_pay_runs_status,status IN ('draft','approved','cancelled')"`
	JournalID        *uuid.UUID      `gorm:"type:uuid"`
	LaborAccountID   *uuid.UUID      `gorm:"type:uuid"`
	PayableAccountID *uuid.UUID      `gorm:"type:uuid;check:chk_hr_pay_runs_posting,status = 'draft' OR (status = 'cancelled' AND approved_at IS NULL) OR payable_account_id IS NOT NULL"`
	EntryID          *uuid.UUID      `gorm:"type:uuid"`
	EntryNo          string          `gorm:"size:30;not null;default:''"`
	Days             decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	OtHours          decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	Labor            decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	Ot               decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	LumpSum          decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	Additions        decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	Deductions       decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	Advance          decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0"`
	Net              decimal.Decimal `gorm:"type:numeric(24,6);not null;default:0;check:chk_hr_pay_runs_net_adv,net = labor + ot + lump_sum + additions - deductions - advance"`
	CreatedBy        uuid.UUID       `gorm:"type:uuid;not null"`
	ApprovedBy       *uuid.UUID      `gorm:"type:uuid"`
	ApprovedAt       *time.Time
	CancelledBy      *uuid.UUID `gorm:"type:uuid"`
	CancelledAt      *time.Time
	CreatedAt        time.Time `gorm:"not null"`
	UpdatedAt        time.Time `gorm:"not null"`
}

func (PayRunModel) TableName() string { return "hr_pay_runs" }

// PayRunAdjustmentModel: เงินบวก / หักรายคนที่กรอก (ร่าง) — คงไว้หลังอนุมัติเป็นรายละเอียดของใบรายคน
type PayRunAdjustmentModel struct {
	PayRunID     uuid.UUID            `gorm:"type:uuid;primaryKey"`
	PayRun       *PayRunModel         `gorm:"foreignKey:PayRunID;constraint:OnDelete:CASCADE"`
	LineNo       int                  `gorm:"primaryKey;check:chk_hr_pay_run_adj_no,line_no > 0"`
	ContractorID uuid.UUID            `gorm:"type:uuid;not null;index"`
	Contractor   *ContractorModel     `gorm:"foreignKey:ContractorID;constraint:OnDelete:RESTRICT"`
	TypeID       uuid.UUID            `gorm:"type:uuid;not null;index"`
	Type         *AdjustmentTypeModel `gorm:"foreignKey:TypeID;constraint:OnDelete:RESTRICT"`
	Kind         string               `gorm:"size:20;not null;default:''"` // แช่ชนิดตอนอนุมัติ (ร่าง = '')
	AccountID    *uuid.UUID           `gorm:"type:uuid"`                   // แช่บัญชีตอนอนุมัติ
	Amount       decimal.Decimal      `gorm:"type:numeric(24,6);not null;check:chk_hr_pay_run_adj_amount,amount > 0"`
	Note         string               `gorm:"size:200;not null;default:''"`
}

func (PayRunAdjustmentModel) TableName() string { return "hr_pay_run_adjustments" }

// PaySlipModel: ใบรายคน (แช่ยอดตอนอนุมัติ) — paid ≤ net (การเงินตัดยอดเกินไม่ได้แม้ race)
type PaySlipModel struct {
	ID           uuid.UUID        `gorm:"type:uuid;primaryKey"`
	PayRunID     uuid.UUID        `gorm:"type:uuid;not null;uniqueIndex:uq_hr_pay_slips_contractor,priority:1"`
	PayRun       *PayRunModel     `gorm:"foreignKey:PayRunID;constraint:OnDelete:CASCADE"`
	CompanyID    uuid.UUID        `gorm:"type:uuid;not null;index:idx_hr_pay_slips_contractor,priority:1"`
	ContractorID uuid.UUID        `gorm:"type:uuid;not null;uniqueIndex:uq_hr_pay_slips_contractor,priority:2;index:idx_hr_pay_slips_contractor,priority:2"`
	Contractor   *ContractorModel `gorm:"foreignKey:ContractorID;constraint:OnDelete:RESTRICT"`
	LineNo       int              `gorm:"not null"`
	PayeeCode    string           `gorm:"size:20;not null"`
	PayeeName    string           `gorm:"size:200;not null"`
	TaxType      string           `gorm:"size:20;not null"`
	TaxID        string           `gorm:"size:13;not null;default:''"`
	BranchNo     string           `gorm:"size:5;not null;default:''"`
	Address      string           `gorm:"size:500;not null;default:''"`
	Days         decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	OtHours      decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	Labor        decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	Ot           decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	LumpSum      decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	Additions    decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	Deductions   decimal.Decimal  `gorm:"type:numeric(24,6);not null"`
	Advance      decimal.Decimal  `gorm:"type:numeric(24,6);not null;default:0;check:chk_hr_pay_slips_advance,advance >= 0"`
	Net          decimal.Decimal  `gorm:"type:numeric(24,6);not null;check:chk_hr_pay_slips_net_adv,net >= 0 AND net = labor + ot + lump_sum + additions - deductions - advance"`
	WhtRate      decimal.Decimal  `gorm:"type:numeric(5,2);not null;default:0"`
	WhtEstimate  decimal.Decimal  `gorm:"type:numeric(24,6);not null;default:0"`
	Paid         decimal.Decimal  `gorm:"type:numeric(24,6);not null;default:0;check:chk_hr_pay_slips_paid,paid >= 0 AND paid <= net"`
}

func (PaySlipModel) TableName() string { return "hr_pay_slips" }

type PaySlipProjectModel struct {
	SlipID        uuid.UUID       `gorm:"type:uuid;primaryKey"`
	Slip          *PaySlipModel   `gorm:"foreignKey:SlipID;constraint:OnDelete:CASCADE"`
	ProjectSiteID uuid.UUID       `gorm:"type:uuid;primaryKey;index"`
	LineNo        int             `gorm:"not null"`
	Days          decimal.Decimal `gorm:"type:numeric(24,6);not null"`
	OtHours       decimal.Decimal `gorm:"type:numeric(24,6);not null"`
	Labor         decimal.Decimal `gorm:"type:numeric(24,6);not null"`
	Ot            decimal.Decimal `gorm:"type:numeric(24,6);not null"`
	LumpSum       decimal.Decimal `gorm:"type:numeric(24,6);not null"`
}

func (PaySlipProjectModel) TableName() string { return "hr_pay_slip_projects" }

// SettlementModel: ประวัติการตัดยอดใบรายคนโดยใบจ่ายของการเงิน (ยกเลิกใบจ่าย = ลบตาม document_id)
type SettlementModel struct {
	ID         uuid.UUID       `gorm:"type:uuid;primaryKey"`
	CompanyID  uuid.UUID       `gorm:"type:uuid;not null;index:idx_hr_settlements_doc,priority:1"`
	DocumentID uuid.UUID       `gorm:"type:uuid;not null;index:idx_hr_settlements_doc,priority:2"`
	DocumentNo string          `gorm:"size:30;not null"`
	DocDate    time.Time       `gorm:"type:date;not null"`
	SlipID     uuid.UUID       `gorm:"type:uuid;not null;index"`
	Slip       *PaySlipModel   `gorm:"foreignKey:SlipID;constraint:OnDelete:RESTRICT"`
	Amount     decimal.Decimal `gorm:"type:numeric(24,6);not null;check:chk_hr_settlements_amount,amount > 0"`
	CreatedAt  time.Time       `gorm:"not null"`
}

func (SettlementModel) TableName() string { return "hr_pay_slip_settlements" }

// AdvanceModel: เงินเบิกล่วงหน้า — voucher_* = ใบสำคัญจ่ายเงินสดย่อยที่ออกพร้อมกัน (pettycash, ไม่มี FK ข้าม module)
type AdvanceModel struct {
	ID           uuid.UUID        `gorm:"type:uuid;primaryKey"`
	CompanyID    uuid.UUID        `gorm:"type:uuid;not null;uniqueIndex:uq_hr_advances_no,priority:1;index:idx_hr_advances_contractor,priority:1"`
	DocumentNo   string           `gorm:"size:30;not null;uniqueIndex:uq_hr_advances_no,priority:2"`
	ContractorID uuid.UUID        `gorm:"type:uuid;not null;index:idx_hr_advances_contractor,priority:2"`
	Contractor   *ContractorModel `gorm:"foreignKey:ContractorID;constraint:OnDelete:RESTRICT"`
	DocDate      time.Time        `gorm:"type:date;not null;index:idx_hr_advances_contractor,priority:3"`
	Amount       decimal.Decimal  `gorm:"type:numeric(24,6);not null;check:chk_hr_advances_amount,amount > 0"`
	FundID       uuid.UUID        `gorm:"type:uuid;not null"`
	VoucherID    uuid.UUID        `gorm:"type:uuid;not null"`
	VoucherNo    string           `gorm:"size:30;not null"`
	Note         string           `gorm:"size:300;not null;default:''"`
	Status       string           `gorm:"size:20;not null;check:chk_hr_advances_status,status IN ('active','cancelled')"`
	CreatedBy    uuid.UUID        `gorm:"type:uuid;not null"`
	CreatedAt    time.Time        `gorm:"not null"`
	CancelledAt  *time.Time
}

func (AdvanceModel) TableName() string { return "hr_advances" }

// AdvanceDeductionModel: ยอดเงินเบิกที่หักในใบสรุปค่าแรงที่อนุมัติ (ยกเลิกใบสรุปค่าแรง = ลบแถว)
type AdvanceDeductionModel struct {
	PayRunID  uuid.UUID       `gorm:"type:uuid;primaryKey"`
	PayRun    *PayRunModel    `gorm:"foreignKey:PayRunID;constraint:OnDelete:CASCADE"`
	AdvanceID uuid.UUID       `gorm:"type:uuid;primaryKey;index"`
	Advance   *AdvanceModel   `gorm:"foreignKey:AdvanceID;constraint:OnDelete:RESTRICT"`
	SlipID    uuid.UUID       `gorm:"type:uuid;not null;index"`
	Amount    decimal.Decimal `gorm:"type:numeric(24,6);not null;check:chk_hr_advance_deductions_amount,amount > 0"`
}

func (AdvanceDeductionModel) TableName() string { return "hr_advance_deductions" }

type SequenceModel struct {
	CompanyID uuid.UUID `gorm:"type:uuid;primaryKey"`
	DocType   string    `gorm:"size:50;primaryKey"`
	PeriodKey string    `gorm:"size:20;primaryKey"`
	LastNo    int64     `gorm:"not null"`
}

func (SequenceModel) TableName() string { return "hr_number_sequences" }

// AutoMigrate สร้าง / อัปเดตตารางของ hr (เรียงตาม FK) — production แนะนำ versioned migration
//
// ลงงานเพิ่มลา / ขาด: project_site_id เป็น NULL ได้ (ลา / ขาด) — ตารางเดิมต้องปลด NOT NULL เอง
func AutoMigrate(db *gorm.DB) error {
	if m := db.Migrator(); m.HasTable(&WorkLogModel{}) && !m.HasColumn(&WorkLogModel{}, "kind") {
		if err := db.Exec("ALTER TABLE hr_work_logs ALTER COLUMN project_site_id DROP NOT NULL").Error; err != nil {
			return err
		}
	}
	if err := db.AutoMigrate(&SettingsModel{}, &ContractorModel{}, &RateModel{}, &WorkLogModel{}, &JobModel{}, &AdjustmentTypeModel{},
		&PayRunModel{}, &PayRunAdjustmentModel{}, &PaySlipModel{}, &PaySlipProjectModel{}, &SettlementModel{}, &AdvanceModel{},
		&AdvanceDeductionModel{}, &SequenceModel{}); err != nil {
		return err
	}
	if err := db.AutoMigrate(PayrollModels()...); err != nil {
		return err
	}
	// CHECK สูตรยอดสุทธิเดิม (ก่อนมีเงินเบิก) — ตัวใหม่ชื่อ *_net_adv; AutoMigrate ไม่ลบตัวเดิมให้
	for _, q := range []string{
		"ALTER TABLE hr_pay_runs DROP CONSTRAINT IF EXISTS chk_hr_pay_runs_net",
		"ALTER TABLE hr_pay_slips DROP CONSTRAINT IF EXISTS chk_hr_pay_slips_net",
	} {
		if err := db.Exec(q).Error; err != nil {
			return err
		}
	}
	return nil
}

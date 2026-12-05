// Package repositories คือ interface ของ persistence ที่ use case ของ hr ต้องการ
// implementation อยู่ใน infrastructure/persistence/gorm/repositories — use case ไม่รู้จัก gorm
package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/domain/entities"
	"apexis/backend/internal/modules/hr/domain/services"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/platform/listing"
)

type SettingsRepository interface {
	Get(ctx context.Context, companyID vo.CompanyID) (entities.Settings, error)
	Save(ctx context.Context, companyID vo.CompanyID, s entities.Settings) error
	// Unprovisioned: บริษัทที่ยังไม่มีค่าตั้ง HR (สร้างก่อนมี module hr) พร้อมประเภทธุรกิจ
	Unprovisioned(ctx context.Context) ([]UnprovisionedCompany, error)
	// WithoutAdvanceAccount: บริษัทที่มีค่าตั้งแล้วแต่ยังไม่มีบัญชีเงินทดรองจ่าย (ตั้งค่าก่อนมีเงินเบิก)
	WithoutAdvanceAccount(ctx context.Context) ([]vo.CompanyID, error)
}

type UnprovisionedCompany struct {
	CompanyID    vo.CompanyID
	BusinessType string
}

// ContractorRepository: Create / Update คืน domain.ErrCodeExists / ErrTaxIDExists เมื่อซ้ำ (unique index)
type ContractorRepository interface {
	Create(ctx context.Context, c *entities.Contractor) error
	Update(ctx context.Context, c *entities.Contractor) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.ContractorID) (*entities.Contractor, error)
	// States: ผู้รับเหมาตาม id (ไม่พบ = ไม่อยู่ในผล) — query เดียว
	States(ctx context.Context, companyID vo.CompanyID, ids []vo.ContractorID) (map[vo.ContractorID]entities.ContractorState, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.ContractorID) (dto.Contractor, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.ContractorFilter) (listing.Result[dto.Contractor], error)
}

// RateRepository: Create / Update คืน domain.ErrRateExists เมื่อผู้รับเหมา + โครงการ + วันที่เริ่มใช้ซ้ำ
type RateRepository interface {
	Create(ctx context.Context, r *entities.Rate) error
	Update(ctx context.Context, r *entities.Rate) error
	Delete(ctx context.Context, companyID vo.CompanyID, contractorID vo.ContractorID, id vo.RateID) error
	Find(ctx context.Context, companyID vo.CompanyID, contractorID vo.ContractorID, id vo.RateID) (*entities.Rate, error)
	// List: อัตราของผู้รับเหมา (ใหม่สุดก่อน) — id โครงการใน Ref.ID, use case เติมรหัส / ชื่อ
	List(ctx context.Context, companyID vo.CompanyID, contractorID vo.ContractorID) ([]dto.Rate, error)
	// ForContractors: อัตราที่เริ่มใช้ไม่เกิน upTo ของผู้รับเหมาที่ระบุ — query เดียว
	ForContractors(ctx context.Context, companyID vo.CompanyID, ids []vo.ContractorID, upTo time.Time) ([]services.RateRow, error)
}

// WorkLogRepository: ลงงานรายวัน (1 คน 1 วัน 1 รายการ — unique index)
type WorkLogRepository interface {
	// DaySheet: ผู้รับเหมาที่ใช้งานอยู่ + คนที่มีลงงานวันนั้น พร้อมรายการ (JOIN เดียว) — Ref ของโครงการมีแค่ ID
	DaySheet(ctx context.Context, companyID vo.CompanyID, date time.Time) ([]dto.DayRow, error)
	// Replace ลบลงงานทั้งวันแล้วเพิ่มรายการใหม่ (ต้องอยู่ใน transaction)
	Replace(ctx context.Context, companyID vo.CompanyID, sheet *entities.DaySheet, by vo.UserID) error
	// Calendar: ลงงานในช่วงวันที่ (เรียงผู้รับเหมา + วันที่) — query เดียว
	Calendar(ctx context.Context, companyID vo.CompanyID, q dto.CalendarQuery) ([]dto.CalendarRow, error)
	// Rows: เฉพาะวันทำงานของรอบ (คำนวณค่าแรง) — query เดียว
	Rows(ctx context.Context, companyID vo.CompanyID, from, to time.Time) ([]services.WorkRow, error)
}

// AdvanceRepository: เงินเบิกล่วงหน้า + ยอดที่หักในใบสรุปค่าแรง
type AdvanceRepository interface {
	Create(ctx context.Context, a *entities.Advance) error
	SaveStatus(ctx context.Context, a *entities.Advance) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.AdvanceID) (*entities.Advance, error)
	// Deducted: ยอดที่หักไปแล้วในใบสรุปค่าแรงที่อนุมัติ
	Deducted(ctx context.Context, companyID vo.CompanyID, id vo.AdvanceID) (vo.Money, error)
	// Outstanding: เงินเบิกที่ยังหักไม่หมดของผู้รับเหมา (วันเบิกไม่เกิน upTo) เรียงตามวันที่ — lock = FOR UPDATE (ตอนอนุมัติ)
	Outstanding(ctx context.Context, companyID vo.CompanyID, contractors []vo.ContractorID, upTo time.Time, lock bool) ([]services.AdvanceRow, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.AdvanceID) (dto.Advance, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.AdvanceFilter) (listing.Result[dto.Advance], error)
}

type JobRepository interface {
	Create(ctx context.Context, j *entities.Job) error
	Update(ctx context.Context, j *entities.Job) error
	Delete(ctx context.Context, companyID vo.CompanyID, id vo.JobID) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.JobID) (*entities.Job, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.JobID) (dto.Job, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.JobFilter) (listing.Result[dto.Job], error)
	Rows(ctx context.Context, companyID vo.CompanyID, from, to time.Time) ([]services.JobRow, error)
}

// AdjustmentTypeRepository: Delete คืน domain.ErrAdjustmentTypeInUse เมื่อถูกใช้ (FK)
type AdjustmentTypeRepository interface {
	Create(ctx context.Context, t *entities.AdjustmentType) error
	Update(ctx context.Context, t *entities.AdjustmentType) error
	Delete(ctx context.Context, companyID vo.CompanyID, id vo.AdjustmentTypeID) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.AdjustmentTypeID) (*entities.AdjustmentType, error)
	States(ctx context.Context, companyID vo.CompanyID, ids []vo.AdjustmentTypeID) (map[vo.AdjustmentTypeID]entities.AdjustmentTypeState, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.AdjustmentTypeID) (dto.AdjustmentType, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.AdjustmentTypeFilter) (listing.Result[dto.AdjustmentType], error)
}

// PayRunRepository: Create คืน domain.ErrPayRunExists เมื่อรอบมีใบที่ไม่ยกเลิกแล้ว (partial unique index)
type PayRunRepository interface {
	Create(ctx context.Context, r *entities.PayRun) error
	// SaveDraft: คำอธิบาย + เงินบวก / หัก (แทนที่ทั้งชุด)
	SaveDraft(ctx context.Context, r *entities.PayRun) error
	// SaveApproval: สถานะ + รายการบัญชี + ใบรายคน / ยอดแยกโครงการ / เงินบวก-หักของใบ
	SaveApproval(ctx context.Context, r *entities.PayRun) error
	SaveStatus(ctx context.Context, r *entities.PayRun) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.PayRunID) (*entities.PayRun, error)
	// Get: หัวเอกสาร + เงินบวก / หักที่กรอก (ร่าง) หรือใบรายคนที่แช่ยอด (อนุมัติแล้ว / ยกเลิก) — id ผู้ใช้ / โครงการใน Ref.ID
	Get(ctx context.Context, companyID vo.CompanyID, id vo.PayRunID) (dto.PayRun, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.PayRunFilter) (listing.Result[dto.PayRunSummary], error)
	// Locked: รอบที่อนุมัติแล้วที่คาบเกี่ยวช่วงวันที่
	Locked(ctx context.Context, companyID vo.CompanyID, from, to time.Time) ([]dto.LockedPeriod, error)
	// LockPeriods: advisory lock ต่อบริษัท + วันเริ่มรอบ จน commit (อนุมัติ vs แก้ลงงานในรอบเดียวกันเรียงคิว)
	LockPeriods(ctx context.Context, companyID vo.CompanyID, starts []time.Time) error
}

// SlipRepository: การตัดยอดใบรายคนโดยการเงิน
type SlipRepository interface {
	// BalancesForUpdate lock ใบรายคนตามลำดับ ids; ไม่พบ = domain.ErrPaySlipNotFound (wrap id)
	BalancesForUpdate(ctx context.Context, companyID vo.CompanyID, ids []vo.PaySlipID) ([]*entities.SlipBalance, error)
	// Settle: บันทึกยอดจ่ายของแต่ละใบ + ประวัติการตัดยอดของเอกสารการเงิน
	Settle(ctx context.Context, companyID vo.CompanyID, doc dto.SettlementDoc, balances []*entities.SlipBalance, amounts []vo.Money) error
	// Unsettle: คืนยอดของเอกสารการเงิน (ลบประวัติ + ลดยอดจ่าย)
	Unsettle(ctx context.Context, companyID vo.CompanyID, documentID uuid.UUID) error
	Open(ctx context.Context, companyID vo.CompanyID, contractorID vo.ContractorID) ([]dto.OpenSlip, error)
}

type Sequence interface {
	NextNumber(ctx context.Context, companyID vo.CompanyID, docType vo.DocType, periodKey string) (int64, error)
}

// ReportRepository: รายงานของ hr — Ref ของโครงการมีแค่ ID (use case เติมรหัส / ชื่อจาก organization)
type ReportRepository interface {
	Attendance(ctx context.Context, companyID vo.CompanyID, f dto.ReportFilter) ([]dto.AttendanceRow, error)
	ProjectLabor(ctx context.Context, companyID vo.CompanyID, f dto.ReportFilter) ([]dto.ProjectLaborRow, error)
	ContractorSummary(ctx context.Context, companyID vo.CompanyID, f dto.ReportFilter) ([]dto.ContractorSummaryRow, error)
	Outstanding(ctx context.Context, companyID vo.CompanyID, f dto.ReportFilter) ([]dto.OutstandingRow, error)
}

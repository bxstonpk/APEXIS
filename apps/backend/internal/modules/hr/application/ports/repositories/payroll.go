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

type PayrollSettingsRepository interface {
	// Get: ไม่มีแถว = ok false
	Get(ctx context.Context, companyID vo.CompanyID) (entities.PayrollSettings, bool, error)
	Save(ctx context.Context, companyID vo.CompanyID, s entities.PayrollSettings) error
	// Unprovisioned: บริษัทที่ยังไม่มีค่าตั้งเงินเดือน (สร้างก่อนมีเงินเดือน)
	Unprovisioned(ctx context.Context) ([]UnprovisionedCompany, error)
}

// EmployeeRepository: Create / Update คืน domain.ErrCodeExists / ErrNationalIDExists เมื่อซ้ำ
type EmployeeRepository interface {
	Create(ctx context.Context, e *entities.Employee) error
	Update(ctx context.Context, e *entities.Employee) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.EmployeeID) (*entities.Employee, error)
	States(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID) (map[vo.EmployeeID]entities.EmployeeState, error)
	// InPeriod: พนักงานตามรอบจ่ายที่เป็นพนักงานอยู่ในช่วง (เข้างานไม่หลัง to, พ้นสภาพไม่ก่อน from) เรียงตามรหัส
	InPeriod(ctx context.Context, companyID vo.CompanyID, schedule vo.PaySchedule, from, to time.Time) ([]entities.EmployeeState, error)
	// Working: พนักงานที่ใช้งานอยู่ ณ วันที่ (หน้าลงเวลา) + คนที่ระบุ — เรียงตามรหัส
	Working(ctx context.Context, companyID vo.CompanyID, date time.Time, include []vo.EmployeeID) ([]entities.EmployeeState, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.EmployeeID) (dto.Employee, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.EmployeeFilter) (listing.Result[dto.Employee], error)
}

type SalaryRepository interface {
	Create(ctx context.Context, s entities.SalaryState) error
	Update(ctx context.Context, s entities.SalaryState) error
	Delete(ctx context.Context, companyID vo.CompanyID, employeeID vo.EmployeeID, id vo.RateID) error
	Find(ctx context.Context, companyID vo.CompanyID, employeeID vo.EmployeeID, id vo.RateID) (entities.SalaryState, error)
	List(ctx context.Context, companyID vo.CompanyID, employeeID vo.EmployeeID) ([]dto.Salary, error)
	// At: เงินเดือนที่มีผล ณ วันที่ของพนักงานหลายคน (ล่าสุดที่เริ่มใช้ไม่เกินวันที่) — query เดียว
	At(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, date time.Time) (map[vo.EmployeeID]vo.Money, error)
}

type AllowanceRepository interface {
	Get(ctx context.Context, companyID vo.CompanyID, employeeID vo.EmployeeID, year int) (entities.TaxAllowance, error)
	Save(ctx context.Context, companyID vo.CompanyID, employeeID vo.EmployeeID, a entities.TaxAllowance) error
	// ForEmployees: ค่าลดหย่อน + ยอดยกมาของปีต่อพนักงาน (ไม่กรอก = ไม่มีในผลลัพธ์) — query เดียว
	ForEmployees(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, year int) (map[vo.EmployeeID]entities.TaxAllowance, error)
}

type LeaveTypeRepository interface {
	Create(ctx context.Context, t entities.LeaveTypeState) error
	Update(ctx context.Context, t entities.LeaveTypeState) error
	Delete(ctx context.Context, companyID vo.CompanyID, id vo.LeaveTypeID) error
	Find(ctx context.Context, companyID vo.CompanyID, id vo.LeaveTypeID) (entities.LeaveTypeState, error)
	All(ctx context.Context, companyID vo.CompanyID) ([]entities.LeaveTypeState, error)
}

type LeaveRepository interface {
	Create(ctx context.Context, l entities.LeaveState) error
	Update(ctx context.Context, l entities.LeaveState) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.LeaveID) (entities.LeaveState, error)
	// Overlaps: การลาอื่นที่ยังไม่ยกเลิกของพนักงานคาบเกี่ยวช่วง (ยกเว้น except)
	Overlaps(ctx context.Context, companyID vo.CompanyID, employeeID vo.EmployeeID, from, to time.Time, except *vo.LeaveID) (bool, error)
	// InYear: การลาที่ยังไม่ยกเลิกของพนักงานในปีปฏิทิน (เริ่มไม่หลัง upTo) เรียงตามวันเริ่ม — ใช้คิดสิทธิ์ / ลาเกินสิทธิ์
	InYear(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, year int, upTo time.Time) ([]entities.LeaveState, error)
	OnDate(ctx context.Context, companyID vo.CompanyID, date time.Time) (map[vo.EmployeeID]vo.LeaveTypeID, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.LeaveID) (dto.Leave, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.LeaveFilter) (listing.Result[dto.Leave], error)
}

type TimeRepository interface {
	OnDate(ctx context.Context, companyID vo.CompanyID, date time.Time) (map[vo.EmployeeID]entities.TimeRecord, error)
	Replace(ctx context.Context, companyID vo.CompanyID, sheet *entities.TimeSheet, by vo.UserID) error
	InRange(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, from, to time.Time) ([]entities.TimeRecord, error)
}

type IncomeTypeRepository interface {
	Create(ctx context.Context, t entities.IncomeTypeState) error
	Update(ctx context.Context, t entities.IncomeTypeState) error
	Delete(ctx context.Context, companyID vo.CompanyID, id vo.IncomeTypeID) error
	Find(ctx context.Context, companyID vo.CompanyID, id vo.IncomeTypeID) (entities.IncomeTypeState, error)
	States(ctx context.Context, companyID vo.CompanyID, ids []vo.IncomeTypeID) (map[vo.IncomeTypeID]entities.IncomeTypeState, error)
	All(ctx context.Context, companyID vo.CompanyID) ([]entities.IncomeTypeState, error)
}

type LoanRepository interface {
	Create(ctx context.Context, l entities.LoanState) error
	SaveStatus(ctx context.Context, l entities.LoanState) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.LoanID) (entities.LoanState, error)
	Deducted(ctx context.Context, companyID vo.CompanyID, id vo.LoanID) (vo.Money, error)
	// Outstanding: เงินกู้ที่ยังผ่อนไม่หมด (วันที่ไม่เกิน upTo) ต่อพนักงาน เรียงตามวันที่ — lock = FOR UPDATE
	Outstanding(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, upTo time.Time, lock bool) (map[vo.EmployeeID][]services.LoanRow, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.LoanID) (dto.Loan, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.LoanFilter) (listing.Result[dto.Loan], error)
}

// PayrollRepository: Create คืน domain.ErrPayrollRunExists เมื่องวด (รอบจ่าย + วันเริ่ม) มีใบที่ไม่ยกเลิกแล้ว
type PayrollRepository interface {
	Create(ctx context.Context, r *entities.PayrollRun) error
	SaveDraft(ctx context.Context, r *entities.PayrollRun) error
	SaveApproval(ctx context.Context, r *entities.PayrollRun) error
	SaveStatus(ctx context.Context, r *entities.PayrollRun) error
	SavePayment(ctx context.Context, r *entities.PayrollRun) error
	FindForUpdate(ctx context.Context, companyID vo.CompanyID, id vo.PayrollRunID) (*entities.PayrollRun, error)
	FindByPaymentForUpdate(ctx context.Context, companyID vo.CompanyID, documentID uuid.UUID) (*entities.PayrollRun, error)
	Get(ctx context.Context, companyID vo.CompanyID, id vo.PayrollRunID) (dto.PayrollRun, error)
	List(ctx context.Context, companyID vo.CompanyID, f dto.PayrollFilter) (listing.Result[dto.PayrollRunSummary], error)
	// FirstHalf: ยอดรอบ 1–15 ที่อนุมัติแล้วของเดือน (เงินเดือน 2 รอบ) ต่อพนักงาน
	FirstHalf(ctx context.Context, companyID vo.CompanyID, monthStart time.Time) (map[vo.EmployeeID]services.FirstHalf, error)
	// YTD: ยอดสะสมของปีภาษีก่อนเดือน monthStart จากงวดที่อนุมัติแล้ว
	YTD(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, monthStart time.Time) (map[vo.EmployeeID]services.YTD, error)
	// Locked: พนักงานมีใบเงินเดือนที่อนุมัติแล้วในงวดที่คาบเกี่ยวช่วงวันที่ (ลงเวลา / ลาแก้ไม่ได้)
	Locked(ctx context.Context, companyID vo.CompanyID, ids []vo.EmployeeID, from, to time.Time) (map[vo.EmployeeID]string, error)
	Open(ctx context.Context, companyID vo.CompanyID) ([]dto.OpenPayroll, error)
	// Lock: advisory lock ต่องวด (อนุมัติ vs แก้ลงเวลา / ลา)
	Lock(ctx context.Context, companyID vo.CompanyID, schedule vo.PaySchedule, from time.Time) error
}

// PayrollReportRepository: รายงานเงินเดือนจากงวดที่อนุมัติแล้ว — query เดียวต่อรายงาน
type PayrollReportRepository interface {
	// Tax: ภ.ง.ด.1 (from–to = เดือน) / ภ.ง.ด.1ก + 50 ทวิ (ทั้งปี) — เงินได้ที่คิดภาษี + ภาษี + ประกันสังคม + กองทุนต่อพนักงาน (งวดตามวันสิ้นงวด)
	// withOpening = รวมยอดยกมาของปี from (ภ.ง.ด.1ก / 50 ทวิ ทั้งปี)
	Tax(ctx context.Context, companyID vo.CompanyID, from, to time.Time, employeeID *vo.EmployeeID, withOpening bool) ([]dto.TaxRow, error)
	// SSO: ค่าจ้าง / เงินสมทบของเดือน ต่อพนักงาน
	SSO(ctx context.Context, companyID vo.CompanyID, monthStart time.Time) ([]dto.SSORow, error)
	Register(ctx context.Context, companyID vo.CompanyID, from, to time.Time) ([]dto.PayrollRegisterRow, error)
	// LeaveBalances: สิทธิ์ / ใช้แล้วของปีต่อพนักงาน × ประเภทลา
	LeaveBalances(ctx context.Context, companyID vo.CompanyID, year int, employeeID *vo.EmployeeID) ([]dto.LeaveBalance, error)
}

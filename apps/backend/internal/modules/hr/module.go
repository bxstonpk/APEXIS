// Package hr คือบุคคล — ผู้รับเหมารายคน (ค่าจ้างรายวัน + OT + งานเหมา ตัดรอบครึ่งเดือน) และพนักงานประจำ (เงินเดือน)
//
//   - ผู้รับเหมา + อัตราค่าจ้าง (ทั่วไป / เฉพาะโครงการ มีวันที่เริ่มใช้)
//   - ลงงานรายวัน: 1 คน 1 วัน 1 โครงการ (unique index), ครึ่งวันได้; งานเหมาตามวันที่ตรวจรับ
//   - ใบสรุปค่าแรง (1–15 / 16–สิ้นเดือน): อนุมัติ = แช่ยอดรายคน + ลงบัญชีตั้งค้างจ่าย
//     Dr ค่าแรง (แยกตามโครงการ) + Dr เงินบวก / Cr เงินหัก / Cr ค่าแรงค้างจ่าย
//   - จ่ายเงินที่การเงินเท่านั้น: finance เรียก SettleWages / UnsettleWages ใน transaction ของใบจ่าย (ภาษีหัก ณ ที่จ่าย ภ.ง.ด.3 / 53 ที่การเงิน)
//   - พนักงานประจำ: เงินเดือน (เดือนละครั้ง / 2 รอบ), ลา + สิทธิ์, ลงเวลา / OT, ประกันสังคม, ภาษี ภ.ง.ด.1, กองทุนสำรองเลี้ยงชีพ,
//     เงินกู้พนักงาน (จ่ายจากเงินสดย่อย ผ่อนหักในงวด); อนุมัติงวด = ลงบัญชีตั้งเงินเดือนค้างจ่าย (มิติแผนก);
//     การเงินจ่ายทั้งงวดในใบเดียว: OpenPayroll / SettlePayroll / UnsettlePayroll
//
// พึ่งพา module อื่นผ่าน interface เท่านั้น: identity (สิทธิ์ / ชื่อ), organization (บริษัท / งวด / เลขที่ / โครงการ), ledger (ลงบัญชี)
package hr

import (
	"context"
	"fmt"
	nethttp "net/http"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/application/usecases"
	"apexis/backend/internal/modules/hr/domain/entities"
	domain "apexis/backend/internal/modules/hr/domain/errors"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	gp "apexis/backend/internal/modules/hr/infrastructure/persistence/gorm"
	gormrepo "apexis/backend/internal/modules/hr/infrastructure/persistence/gorm/repositories"
	"apexis/backend/internal/modules/hr/infrastructure/services"
	hrhttp "apexis/backend/internal/modules/hr/presentation/http"
	"apexis/backend/internal/modules/hr/presentation/http/handlers"
	"apexis/backend/internal/platform/integration"
	"apexis/backend/internal/platform/reports"
)

// Identity คือสิ่งที่ hr ต้องการจาก identity module (*identity.Module implement)
type Identity interface {
	Authenticate(next nethttp.Handler) nethttp.Handler
	CurrentUserID(ctx context.Context) (uuid.UUID, bool)
	Authorize(ctx context.Context, userID, companyID uuid.UUID, permission string) (bool, error)
	MemberNames(ctx context.Context, companyID uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID]string, error)
}

type (
	Organization = services.OrganizationAccess
	Ledger       = services.LedgerAccess
	PettyCash    = services.PettyCashAccess
)

type Module struct {
	UseCases *usecases.UseCases
	identity Identity
	handler  *handlers.Handler
}

// New: pettyCash = ออกใบสำคัญจ่ายเงินสดย่อยของเงินเบิกล่วงหน้า
func New(db *gorm.DB, identity Identity, org Organization, ledger Ledger, pettyCash PettyCash) *Module {
	org.RegisterDocumentTypes(DocumentTypes()...)
	idAdapter := services.NewIdentity(identity)
	uc := usecases.New(usecases.Deps{
		Tx:              gp.NewTransactionManager(db),
		Auth:            idAdapter,
		Members:         idAdapter,
		Org:             services.NewOrganization(org),
		Ledger:          services.NewLedger(ledger),
		Settings:        gormrepo.NewSettingsRepository(db),
		Contractors:     gormrepo.NewContractorRepository(db),
		Rates:           gormrepo.NewRateRepository(db),
		WorkLogs:        gormrepo.NewWorkLogRepository(db),
		Jobs:            gormrepo.NewJobRepository(db),
		AdjustmentTypes: gormrepo.NewAdjustmentTypeRepository(db),
		PayRuns:         gormrepo.NewPayRunRepository(db),
		Slips:           gormrepo.NewSlipRepository(db),
		Advances:        gormrepo.NewAdvanceRepository(db),
		PettyCash:       services.NewPettyCash(pettyCash),
		PayrollSettings: gormrepo.NewPayrollSettingsRepository(db),
		Employees:       gormrepo.NewEmployeeRepository(db),
		Salaries:        gormrepo.NewSalaryRepository(db),
		Allowances:      gormrepo.NewAllowanceRepository(db),
		LeaveTypes:      gormrepo.NewLeaveTypeRepository(db),
		Leaves:          gormrepo.NewLeaveRepository(db),
		Times:           gormrepo.NewTimeRepository(db),
		IncomeTypes:     gormrepo.NewIncomeTypeRepository(db),
		Loans:           gormrepo.NewLoanRepository(db),
		Payrolls:        gormrepo.NewPayrollRepository(db),
		PayrollReports:  gormrepo.NewPayrollReportRepository(db),
		Sequence:        gormrepo.NewSequenceRepository(),
		Reports:         gormrepo.NewReportRepository(db),
	})
	return &Module{UseCases: uc, identity: identity, handler: handlers.NewHandler(uc, identity.CurrentUserID)}
}

func (m *Module) RegisterRoutes(mux *nethttp.ServeMux) {
	hrhttp.RegisterRoutes(mux, m.handler, m.identity.Authenticate)
}

// RegisterReports ลงทะเบียน book ของ HR กับ GET /reports?book=
func (m *Module) RegisterReports(reg *reports.Registry) { hrhttp.RegisterReports(reg, m.handler) }

// DocumentTypes คือชนิดเอกสารของ HR ที่ตั้งรูปแบบเลขที่ได้ (ลงทะเบียนกับ organization ตอน New)
func DocumentTypes() []integration.DocumentType {
	out := make([]integration.DocumentType, len(vo.DocTypes))
	for i, t := range vo.DocTypes {
		out[i] = integration.DocumentType{Key: string(t), Name: t.Name(), DefaultPrefix: t.Prefix()}
	}
	return out
}

// Migrate สร้างตารางของ hr
func Migrate(db *gorm.DB) error { return gp.Migrate(db) }

// ProvisionCompany ตั้งค่า HR เริ่มต้นของบริษัทใหม่ (สมุด / บัญชีค่าแรงตามประเภทธุรกิจ / ค้างจ่าย + ประเภทเงินบวก / หัก)
// ลงทะเบียนเป็น hook ของ organization.Module.OnCompanyCreated หลัง ledger — ทำงานใน transaction ของการสร้างบริษัท
func (m *Module) ProvisionCompany(ctx context.Context, c integration.NewCompany) error {
	return m.UseCases.Settings.Provision(ctx, vo.CompanyID(c.ID), string(c.BusinessType))
}

// ProvisionExisting เติมค่าตั้ง HR + ประเภทเงินบวก / หักให้บริษัทที่สร้างก่อนมี module hr (เรียกตอนเริ่มโปรแกรม — ทำซ้ำได้)
func (m *Module) ProvisionExisting(ctx context.Context) (int, error) {
	return m.UseCases.Settings.ProvisionExisting(ctx)
}

// Permissions คือรหัสสิทธิ์ทั้งหมดของ module นี้ — main.go ลงทะเบียนกับ platform/permissions
func (m *Module) Permissions() []string {
	out := make([]string, len(vo.AllPermissions))
	for i, p := range vo.AllPermissions {
		out[i] = string(p)
	}
	return out
}

// ---------- public API ของการเงิน (เรียกภายใน transaction ของใบจ่าย) ----------

func reject(err error) error {
	if err != nil && domain.IsBusiness(err) {
		return integration.Reject("hr", err)
	}
	return err
}

// SettleWages ตัดยอดใบรายคน (lines.InvoiceID = id ใบรายคน) ตามใบจ่ายของการเงิน — คืนผู้รับเหมา + บัญชีค่าแรงค้างจ่าย
// กฎของ HR (เกินค้าง, ใบไม่ได้อนุมัติ, คนละผู้รับเหมา, จ่ายก่อนสิ้นรอบ) ถูกห่อเป็น integration.ErrRejected
func (m *Module) SettleWages(ctx context.Context, companyID, contractorID uuid.UUID, doc integration.SettlementDoc, lines []integration.Settlement) (integration.SettlementResult, error) {
	in := make([]dto.SettlementLine, len(lines))
	for i, l := range lines {
		in[i] = dto.SettlementLine{SlipID: vo.PaySlipID(l.InvoiceID), Amount: l.Amount}
	}
	res, err := m.UseCases.Finance.Settle(ctx, vo.CompanyID(companyID), vo.ContractorID(contractorID),
		dto.SettlementDoc{ID: doc.DocumentID, No: doc.DocumentNo, Date: doc.Date}, in)
	if err != nil {
		return integration.SettlementResult{}, reject(err)
	}
	p := res.Payee
	out := integration.SettlementResult{
		Party: integration.Counterparty{ID: contractorID, Code: p.Code, Name: p.Name, TaxID: p.TaxID, BranchNo: p.BranchNo,
			Address: p.Address, TaxType: string(p.TaxType)},
		ControlAccountID: uuid.UUID(res.PayableAccountID), Invoices: make([]integration.SettledInvoice, len(res.Slips)),
	}
	for i, s := range res.Slips {
		out.Invoices[i] = integration.SettledInvoice{InvoiceID: uuid.UUID(s.ID), DocumentNo: s.DocumentNo, Net: s.Net, Gross: s.Net}
	}
	return out, nil
}

// UnsettleWages คืนยอดค้างของใบจ่าย documentID (การเงินยกเลิกใบจ่าย)
func (m *Module) UnsettleWages(ctx context.Context, companyID, documentID uuid.UUID) error {
	return reject(m.UseCases.Finance.Unsettle(ctx, vo.CompanyID(companyID), documentID))
}

// OpenWages: ใบรายคนค้างจ่ายของผู้รับเหมา (ไม่ตรวจสิทธิ์ — finance ตรวจ finance.payment:read แล้ว)
// WhtRate = อัตราภาษีหัก ณ ที่จ่ายที่แนะนำ (ของผู้รับเหมา ณ วันอนุมัติ)
func (m *Module) OpenWages(ctx context.Context, companyID, contractorID uuid.UUID) ([]integration.OpenInvoice, error) {
	rows, err := m.UseCases.Finance.Open(ctx, vo.CompanyID(companyID), vo.ContractorID(contractorID))
	if err != nil {
		return nil, err
	}
	out := make([]integration.OpenInvoice, len(rows))
	for i, r := range rows {
		out[i] = integration.OpenInvoice{ID: uuid.UUID(r.ID), DocumentNo: r.DocumentNo, Date: r.PeriodEnd, DueDate: r.PeriodEnd,
			Net: r.Net, Gross: r.Net, Outstanding: r.Outstanding, Kind: "wages", WhtRate: r.WhtRate}
	}
	return out, nil
}

// ---------- public API ของการเงิน: เงินเดือนพนักงาน (จ่ายทั้งงวดในใบเดียว — รูปแบบเดียวกับ SettleWages) ----------

// OpenPayroll: งวดเงินเดือนที่อนุมัติแล้วรอจ่าย (partyID ไม่ใช้; ไม่ตรวจสิทธิ์ — finance ตรวจ finance.payment:read แล้ว)
func (m *Module) OpenPayroll(ctx context.Context, companyID, _ uuid.UUID) ([]integration.OpenInvoice, error) {
	rows, err := m.UseCases.PayrollFinance.Open(ctx, vo.CompanyID(companyID))
	if err != nil {
		return nil, err
	}
	out := make([]integration.OpenInvoice, len(rows))
	for i, r := range rows {
		out[i] = integration.OpenInvoice{ID: uuid.UUID(r.ID), DocumentNo: r.DocumentNo, PartnerRef: r.Description, Date: r.PeriodEnd,
			DueDate: r.PeriodEnd, Net: r.Amount, Gross: r.Amount, Outstanding: r.Amount, Kind: "payroll"}
	}
	return out, nil
}

// SettlePayroll: ใบจ่าย 1 บรรทัด = 1 งวด (lines[0].InvoiceID = id งวด, ยอด = สุทธิทั้งงวด) — คืนบัญชีเงินเดือนค้างจ่าย
// กฎของ HR (ไม่ได้อนุมัติ, จ่ายแล้ว, ยอดไม่เต็มงวด, จ่ายก่อนสิ้นงวด) ถูกห่อเป็น integration.ErrRejected
func (m *Module) SettlePayroll(ctx context.Context, companyID, _ uuid.UUID, doc integration.SettlementDoc, lines []integration.Settlement) (integration.SettlementResult, error) {
	if len(lines) != 1 {
		return integration.SettlementResult{}, reject(fmt.Errorf("%w: a payroll payment must have exactly one line", domain.ErrInvalidAmount))
	}
	l := lines[0]
	res, err := m.UseCases.PayrollFinance.Pay(ctx, vo.CompanyID(companyID), vo.PayrollRunID(l.InvoiceID),
		entities.PayrollPayment{DocumentID: doc.DocumentID, DocumentNo: doc.DocumentNo, Date: doc.Date}, l.Amount)
	if err != nil {
		return integration.SettlementResult{}, reject(err)
	}
	return integration.SettlementResult{
		Party:            integration.Counterparty{ID: l.InvoiceID, Code: res.DocumentNo, Name: res.Name, TaxType: "individual"},
		ControlAccountID: uuid.UUID(res.AccountID),
		Invoices:         []integration.SettledInvoice{{InvoiceID: l.InvoiceID, DocumentNo: res.DocumentNo, Net: res.Amount, Gross: res.Amount}},
	}, nil
}

// UnsettlePayroll: การเงินยกเลิกใบจ่าย documentID — งวดกลับเป็นรอจ่าย
func (m *Module) UnsettlePayroll(ctx context.Context, companyID, documentID uuid.UUID) error {
	return reject(m.UseCases.PayrollFinance.Unpay(ctx, vo.CompanyID(companyID), documentID))
}

// AuditTables: ตารางของ hr ที่บันทึก audit log (module audit ติดตั้ง trigger ให้ — ดู integration.AuditTable)
func AuditTables() []integration.AuditTable {
	r, c, k := integration.AuditRoot, integration.AuditChild, integration.AuditCompany
	return []integration.AuditTable{
		k("hr", "hr_settings", ""),
		r("hr", "hr_contractors", "code"),
		r("hr", "hr_contractor_rates", ""),
		r("hr", "hr_work_logs", ""),
		r("hr", "hr_jobs", ""),
		r("hr", "hr_adjustment_types", "code"),
		r("hr", "hr_pay_runs", "document_no"),
		c("hr", "hr_pay_run_adjustments", "hr_pay_runs", "pay_run_id", "document_no", "line_no"),
		r("hr", "hr_advances", "document_no"),
		k("hr", "hr_payroll_settings", ""),
		r("hr", "hr_employees", "code"),
		r("hr", "hr_employee_salaries", ""),
		c("hr", "hr_tax_allowances", "hr_employees", "employee_id", "code", "year"),
		r("hr", "hr_leave_types", "code"),
		r("hr", "hr_leaves", ""),
		r("hr", "hr_time_records", ""),
		r("hr", "hr_income_types", "code"),
		r("hr", "hr_employee_loans", "document_no"),
		r("hr", "hr_payroll_runs", "document_no"),
		c("hr", "hr_payroll_lines", "hr_payroll_runs", "run_id", "document_no", "line_no"),
	}
}

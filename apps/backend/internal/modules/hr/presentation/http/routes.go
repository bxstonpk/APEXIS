// Package http ผูก route ของ hr
package http

import (
	nethttp "net/http"

	"apexis/backend/internal/modules/hr/presentation/http/handlers"
	"apexis/backend/internal/platform/reports"
)

// RegisterRoutes ผูก route ของ HR (RESTful) — ทุก route อยู่ใต้บริษัท และต้อง Authenticate
// สิทธิ์ตรวจภายใน use case; การค้นหาใช้ URL query ของ GET เท่านั้น
func RegisterRoutes(mux *nethttp.ServeMux, h *handlers.Handler, authenticate func(nethttp.Handler) nethttp.Handler) {
	const base = "/api/v1/companies/{companyID}"
	handle := func(pattern string, fn nethttp.HandlerFunc) { mux.Handle(pattern, authenticate(fn)) }

	handle("GET "+base+"/hr-settings", h.GetSettings)
	handle("PUT "+base+"/hr-settings", h.UpdateSettings)

	handle("GET "+base+"/hr-contractors", h.ListContractors)
	handle("POST "+base+"/hr-contractors", h.CreateContractor)
	handle("GET "+base+"/hr-contractors/{contractorID}", h.GetContractor)
	handle("PUT "+base+"/hr-contractors/{contractorID}", h.UpdateContractor)
	handle("GET "+base+"/hr-contractors/{contractorID}/rates", h.ListRates)
	handle("POST "+base+"/hr-contractors/{contractorID}/rates", h.CreateRate)
	handle("PUT "+base+"/hr-contractors/{contractorID}/rates/{rateID}", h.UpdateRate)
	handle("DELETE "+base+"/hr-contractors/{contractorID}/rates/{rateID}", h.DeleteRate)

	// ลงงานรายวัน: ทุกคนในวันเดียว (ทำงานที่โครงการ / ลา / ขาด) — GET อ่าน / PUT แทนที่ทั้งวัน; ปฏิทินช่วง ≤ 31 วัน
	handle("GET "+base+"/hr-day-sheets", h.GetDay)
	handle("PUT "+base+"/hr-day-sheets", h.SaveDay)
	handle("GET "+base+"/hr-calendar", h.Calendar)

	// เงินเบิกล่วงหน้า: จ่ายจากเงินสดย่อยทันที, หักคืนในใบสรุปค่าแรง
	handle("GET "+base+"/hr-advances", h.ListAdvances)
	handle("POST "+base+"/hr-advances", h.CreateAdvance)
	handle("GET "+base+"/hr-advances/{advanceID}", h.GetAdvance)
	handle("POST "+base+"/hr-advances/{advanceID}/cancel", h.CancelAdvance)

	handle("GET "+base+"/hr-jobs", h.ListJobs)
	handle("POST "+base+"/hr-jobs", h.CreateJob)
	handle("GET "+base+"/hr-jobs/{jobID}", h.GetJob)
	handle("PUT "+base+"/hr-jobs/{jobID}", h.UpdateJob)
	handle("DELETE "+base+"/hr-jobs/{jobID}", h.DeleteJob)

	handle("GET "+base+"/hr-adjustment-types", h.ListAdjustmentTypes)
	handle("POST "+base+"/hr-adjustment-types", h.CreateAdjustmentType)
	handle("GET "+base+"/hr-adjustment-types/{typeID}", h.GetAdjustmentType)
	handle("PUT "+base+"/hr-adjustment-types/{typeID}", h.UpdateAdjustmentType)
	handle("DELETE "+base+"/hr-adjustment-types/{typeID}", h.DeleteAdjustmentType)

	// ใบสรุปค่าแรง: draft -> approve (ตั้งค้างจ่าย) -> การเงินจ่าย (POST /payments kind=contractor); draft / approved -> cancel
	handle("GET "+base+"/hr-pay-runs", h.ListPayRuns)
	handle("POST "+base+"/hr-pay-runs", h.CreatePayRun)
	handle("GET "+base+"/hr-pay-runs/{payRunID}", h.GetPayRun)
	handle("PUT "+base+"/hr-pay-runs/{payRunID}", h.UpdatePayRun)
	handle("POST "+base+"/hr-pay-runs/{payRunID}/approve", h.ApprovePayRun)
	handle("POST "+base+"/hr-pay-runs/{payRunID}/cancel", h.CancelPayRun)

	// ---------- พนักงานประจำ (เงินเดือน) ----------
	handle("GET "+base+"/hr-payroll-settings", h.GetPayrollSettings)
	handle("PUT "+base+"/hr-payroll-settings", h.UpdatePayrollSettings)

	handle("GET "+base+"/hr-employees", h.ListEmployees)
	handle("POST "+base+"/hr-employees", h.CreateEmployee)
	handle("GET "+base+"/hr-employees/{employeeID}", h.GetEmployee)
	handle("PUT "+base+"/hr-employees/{employeeID}", h.UpdateEmployee)
	handle("GET "+base+"/hr-employees/{employeeID}/salaries", h.ListSalaries)
	handle("POST "+base+"/hr-employees/{employeeID}/salaries", h.CreateSalary)
	handle("PUT "+base+"/hr-employees/{employeeID}/salaries/{salaryID}", h.UpdateSalary)
	handle("DELETE "+base+"/hr-employees/{employeeID}/salaries/{salaryID}", h.DeleteSalary)
	handle("GET "+base+"/hr-employees/{employeeID}/allowances/{year}", h.GetAllowance)
	handle("PUT "+base+"/hr-employees/{employeeID}/allowances/{year}", h.SaveAllowance)

	// ลงเวลาเข้า-ออก / OT: ทุกคนในวันเดียว — GET อ่าน / PUT แทนที่ทั้งวัน
	handle("GET "+base+"/hr-time-sheets", h.GetTimeSheet)
	handle("PUT "+base+"/hr-time-sheets", h.SaveTimeSheet)

	handle("GET "+base+"/hr-leaves", h.ListLeaves)
	handle("POST "+base+"/hr-leaves", h.CreateLeave)
	handle("GET "+base+"/hr-leaves/{leaveID}", h.GetLeave)
	handle("PUT "+base+"/hr-leaves/{leaveID}", h.UpdateLeave)
	handle("POST "+base+"/hr-leaves/{leaveID}/cancel", h.CancelLeave)

	handle("GET "+base+"/hr-leave-types", h.ListLeaveTypes)
	handle("POST "+base+"/hr-leave-types", h.CreateLeaveType)
	handle("PUT "+base+"/hr-leave-types/{typeID}", h.UpdateLeaveType)
	handle("DELETE "+base+"/hr-leave-types/{typeID}", h.DeleteLeaveType)

	handle("GET "+base+"/hr-income-types", h.ListIncomeTypes)
	handle("POST "+base+"/hr-income-types", h.CreateIncomeType)
	handle("PUT "+base+"/hr-income-types/{typeID}", h.UpdateIncomeType)
	handle("DELETE "+base+"/hr-income-types/{typeID}", h.DeleteIncomeType)

	// เงินกู้ / เบิกล่วงหน้าพนักงาน: จ่ายจากเงินสดย่อยทันที, ผ่อนหักในงวดเงินเดือน
	handle("GET "+base+"/hr-loans", h.ListLoans)
	handle("POST "+base+"/hr-loans", h.CreateLoan)
	handle("GET "+base+"/hr-loans/{loanID}", h.GetLoan)
	handle("POST "+base+"/hr-loans/{loanID}/cancel", h.CancelLoan)

	// งวดเงินเดือน: draft -> approve (ตั้งค้างจ่าย) -> การเงินจ่ายทั้งงวด (POST /payments kind=payroll); draft / approved -> cancel
	handle("GET "+base+"/hr-payrolls", h.ListPayrolls)
	handle("POST "+base+"/hr-payrolls", h.CreatePayroll)
	handle("GET "+base+"/hr-payrolls/{payrollID}", h.GetPayroll)
	handle("PUT "+base+"/hr-payrolls/{payrollID}", h.UpdatePayroll)
	handle("POST "+base+"/hr-payrolls/{payrollID}/approve", h.ApprovePayroll)
	handle("POST "+base+"/hr-payrolls/{payrollID}/cancel", h.CancelPayroll)

	// ไฟล์ยื่นแบบ: ภ.ง.ด.1 (ข้อความคั่นด้วย |) / สปส.1-10 (ความยาวคงที่ TIS-620)
	handle("GET "+base+"/hr-payroll-exports/pnd1", h.ExportPND1)
	handle("GET "+base+"/hr-payroll-exports/sso", h.ExportSSO)
}

// RegisterReports ลงทะเบียนรายงานของ HR กับ GET /reports?book=
func RegisterReports(reg *reports.Registry, h *handlers.Handler) {
	reg.Register(handlers.BookAttendance, nethttp.HandlerFunc(h.Attendance))
	reg.Register(handlers.BookProjectLabor, nethttp.HandlerFunc(h.ProjectLabor))
	reg.Register(handlers.BookContractorSummary, nethttp.HandlerFunc(h.ContractorSummary))
	reg.Register(handlers.BookOutstanding, nethttp.HandlerFunc(h.Outstanding))
	reg.Register(handlers.BookPND1, nethttp.HandlerFunc(h.PND1))
	reg.Register(handlers.BookPND1A, nethttp.HandlerFunc(h.PND1A))
	reg.Register(handlers.BookSSO, nethttp.HandlerFunc(h.SSO))
	reg.Register(handlers.BookPayrollRegister, nethttp.HandlerFunc(h.PayrollRegister))
	reg.Register(handlers.BookLeaveBalances, nethttp.HandlerFunc(h.LeaveBalances))
}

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
}

// RegisterReports ลงทะเบียนรายงานของ HR กับ GET /reports?book=
func RegisterReports(reg *reports.Registry, h *handlers.Handler) {
	reg.Register(handlers.BookAttendance, nethttp.HandlerFunc(h.Attendance))
	reg.Register(handlers.BookProjectLabor, nethttp.HandlerFunc(h.ProjectLabor))
	reg.Register(handlers.BookContractorSummary, nethttp.HandlerFunc(h.ContractorSummary))
	reg.Register(handlers.BookOutstanding, nethttp.HandlerFunc(h.Outstanding))
}

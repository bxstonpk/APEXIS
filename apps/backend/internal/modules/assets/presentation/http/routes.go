// Package http ผูก route ของ assets
package http

import (
	nethttp "net/http"

	"apexis/backend/internal/modules/assets/presentation/http/handlers"
	"apexis/backend/internal/platform/reports"
)

// RegisterRoutes ผูก route ของทรัพย์สินถาวร (RESTful) — ทุก route อยู่ใต้บริษัท และต้อง Authenticate
// สิทธิ์ตรวจภายใน use case; การค้นหาใช้ URL query ของ GET เท่านั้น
func RegisterRoutes(mux *nethttp.ServeMux, h *handlers.Handler, authenticate func(nethttp.Handler) nethttp.Handler) {
	const base = "/api/v1/companies/{companyID}"
	handle := func(pattern string, fn nethttp.HandlerFunc) { mux.Handle(pattern, authenticate(fn)) }

	handle("GET "+base+"/fixed-asset-settings", h.GetSettings)
	handle("PUT "+base+"/fixed-asset-settings", h.UpdateSettings)

	handle("GET "+base+"/fixed-asset-categories", h.ListCategories)
	handle("POST "+base+"/fixed-asset-categories", h.CreateCategory)
	handle("GET "+base+"/fixed-asset-categories/{categoryID}", h.GetCategory)
	handle("PUT "+base+"/fixed-asset-categories/{categoryID}", h.UpdateCategory)

	// บรรทัดเดบิตบัญชีราคาทุนที่ยังขึ้นทะเบียนไม่ครบ (เลือกตอนขึ้นทะเบียน)
	handle("GET "+base+"/fixed-asset-sources", h.ListSources)

	// ทรัพย์สิน: active -> dispose (ขาย / ตัดจำหน่าย) -> cancel-disposal; active -> cancel (ยังไม่มีค่าเสื่อม)
	handle("GET "+base+"/fixed-assets", h.ListAssets)
	handle("POST "+base+"/fixed-assets", h.CreateAsset)
	handle("GET "+base+"/fixed-assets/{assetID}", h.GetAsset)
	handle("PUT "+base+"/fixed-assets/{assetID}", h.UpdateAsset)
	handle("POST "+base+"/fixed-assets/{assetID}/cancel", h.CancelAsset)
	handle("POST "+base+"/fixed-assets/{assetID}/transfer", h.TransferAsset)
	handle("POST "+base+"/fixed-assets/{assetID}/dispose", h.DisposeAsset)
	handle("POST "+base+"/fixed-assets/{assetID}/cancel-disposal", h.CancelDisposal)

	// ค่าเสื่อมประจำเดือน: preview -> post (ลงบัญชีวันสิ้นเดือน) -> cancel (เฉพาะเดือนล่าสุด)
	handle("GET "+base+"/depreciation-runs", h.ListRuns)
	handle("GET "+base+"/depreciation-runs/preview", h.PreviewRun)
	handle("POST "+base+"/depreciation-runs", h.PostRun)
	handle("GET "+base+"/depreciation-runs/{runID}", h.GetRun)
	handle("POST "+base+"/depreciation-runs/{runID}/cancel", h.CancelRun)
}

// RegisterReports ลงทะเบียนรายงานของทรัพย์สินกับ GET /reports?book=
func RegisterReports(reg *reports.Registry, h *handlers.Handler) {
	reg.Register(handlers.BookRegister, nethttp.HandlerFunc(h.Register))
}

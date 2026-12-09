// Package http ผูก route ของ audit
package http

import (
	nethttp "net/http"

	"apexis/backend/internal/modules/audit/presentation/http/handlers"
)

// RegisterRoutes: อ่านอย่างเดียว — การบันทึกทำโดย trigger ของฐานข้อมูล
func RegisterRoutes(mux *nethttp.ServeMux, h *handlers.Handler, authenticate func(nethttp.Handler) nethttp.Handler) {
	mux.Handle("GET /api/v1/companies/{companyID}/audit-events", authenticate(nethttp.HandlerFunc(h.ListEvents)))
}

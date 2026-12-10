package handlers

import (
	"net/http"

	"apexis/backend/internal/modules/ledger/application/dto"
	"apexis/backend/internal/modules/ledger/presentation/http/requests"
	"apexis/backend/internal/modules/ledger/presentation/http/responses"
)

// GET /api/v1/companies/{companyID}/opening-balances — งบทดลองยกมาที่ผ่านแล้ว + บัญชีพักที่ยังมียอด
func (h *Handler) GetOpeningBalances(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		o, err := h.uc.Openings.Get(r.Context(), a)
		return one(responses.FromOpeningBalances(o), err)
	})
}

// POST /api/v1/companies/{companyID}/opening-balances — ลงงบทดลองยกมา (สร้างแล้วผ่านรายการทันที)
func (h *Handler) CreateOpeningBalances(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.Opening](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		e, err := h.uc.Openings.Create(r.Context(), in)
		return one(responses.FromEntry(e), err)
	})
}

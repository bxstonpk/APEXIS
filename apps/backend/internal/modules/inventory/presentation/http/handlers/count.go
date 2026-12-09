package handlers

import (
	"net/http"

	"apexis/backend/internal/modules/inventory/application/dto"
	vo "apexis/backend/internal/modules/inventory/domain/value_objects"
	"apexis/backend/internal/modules/inventory/presentation/http/requests"
	"apexis/backend/internal/modules/inventory/presentation/http/responses"
	"apexis/backend/internal/platform/httpx"
)

// GET /api/v1/companies/{companyID}/stock-counts?q=&status=&warehouse_id=&start_date=&end_date=&sort=&page=&page_size=
func (h *Handler) ListCounts(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		f, err := requests.ParseCountFilter(r.URL.Query())
		if err != nil {
			return nil, err
		}
		res, err := h.uc.Counts.List(r.Context(), dto.List[dto.CountFilter]{Actor: a, Filter: f})
		return httpx.ToList(res, responses.FromCountSummary), err
	})
}

func (h *Handler) GetCount(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.CountID](r, "countID")
		if err != nil {
			return nil, err
		}
		c, err := h.uc.Counts.Get(r.Context(), dto.ByID[vo.CountID]{Actor: a, ID: id})
		return one(responses.FromCount(c), err)
	})
}

// POST /stock-counts — สร้าง draft พร้อมรายการสินค้าและยอดตามระบบ ณ วันที่นับ
func (h *Handler) CreateCount(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.CountCreate](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput()
		if err != nil {
			return nil, err
		}
		c, err := h.uc.Counts.Create(r.Context(), dto.Create[dto.CountCreate]{Actor: a, Data: in})
		return one(responses.FromCount(c), err)
	})
}

// PUT /stock-counts/{countID} — บันทึกยอดนับ (แทนที่บรรทัดทั้งชุด)
func (h *Handler) UpdateCount(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.CountID](r, "countID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.CountUpdate](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput()
		if err != nil {
			return nil, err
		}
		c, err := h.uc.Counts.Update(r.Context(), dto.Update[vo.CountID, dto.CountUpdate]{Actor: a, ID: id, Data: in})
		return one(responses.FromCount(c), err)
	})
}

// PATCH /stock-counts/{countID} {"status": "confirmed" | "cancelled"}
func (h *Handler) UpdateCountStatus(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.CountID](r, "countID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.CountStatus](w, r)
		if err != nil {
			return nil, err
		}
		st, err := req.Parse()
		if err != nil {
			return nil, err
		}
		in := dto.ByID[vo.CountID]{Actor: a, ID: id}
		var c dto.Count
		if st == vo.CountConfirmed {
			c, err = h.uc.Counts.Confirm(r.Context(), in)
		} else {
			c, err = h.uc.Counts.Cancel(r.Context(), in)
		}
		return one(responses.FromCount(c), err)
	})
}

// DELETE /stock-counts/{countID} — เฉพาะ draft
func (h *Handler) DeleteCount(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusNoContent, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.CountID](r, "countID")
		if err != nil {
			return nil, err
		}
		return nil, h.uc.Counts.Delete(r.Context(), dto.ByID[vo.CountID]{Actor: a, ID: id})
	})
}

// Reorder: book=reorder
func (h *Handler) Reorder(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		f, err := requests.ParseReorder(r.URL.Query())
		if err != nil {
			return nil, err
		}
		res, err := h.uc.Reports.Reorder(r.Context(), dto.List[dto.ReorderFilter]{Actor: a, Filter: f})
		if err != nil {
			return nil, err
		}
		return responses.FromReorder(BookReorder, res), nil
	})
}

const BookReorder = "reorder"

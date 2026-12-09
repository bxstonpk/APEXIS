package handlers

import (
	"net/http"

	"apexis/backend/internal/modules/sales/application/dto"
	"apexis/backend/internal/modules/sales/domain/entities"
	vo "apexis/backend/internal/modules/sales/domain/value_objects"
	"apexis/backend/internal/modules/sales/presentation/http/requests"
	"apexis/backend/internal/modules/sales/presentation/http/responses"
	"apexis/backend/internal/platform/httpx"
)

// ---------- กลุ่มราคา / ราคาขาย ----------

func registerPriceRoutes(handle func(string, http.HandlerFunc), base string, h *Handler) {
	uc := h.uc.Prices
	handle("GET "+base+"/price-groups", list(h, func(r *http.Request) (dto.PriceGroupFilter, error) {
		return requests.ParsePriceGroupFilter(r.URL.Query())
	},
		uc.ListGroups, responses.FromPriceGroup))
	handle("POST "+base+"/price-groups", h.CreatePriceGroup)
	handle("GET "+base+"/price-groups/{groupID}", getOne(h, "groupID", uc.GetGroup, responses.FromPriceGroup))
	handle("PUT "+base+"/price-groups/{groupID}", h.UpdatePriceGroup)
	handle("DELETE "+base+"/price-groups/{groupID}", h.DeletePriceGroup)

	// ราคาที่ใช้กับเอกสาร (หน้าจอเรียกเมื่อเลือกลูกค้า / สินค้า / วันที่)
	handle("GET "+base+"/prices/lookup", h.LookupPrices)
	handle("GET "+base+"/prices", list(h, func(r *http.Request) (dto.PriceFilter, error) { return requests.ParsePriceFilter(r.URL.Query()) },
		uc.List, responses.FromPrice))
	handle("POST "+base+"/prices", h.CreatePrice)
	handle("GET "+base+"/prices/{priceID}", getOne(h, "priceID", uc.Get, responses.FromPrice))
	handle("PUT "+base+"/prices/{priceID}", h.UpdatePrice)
	handle("DELETE "+base+"/prices/{priceID}", h.DeletePrice)
}

func (h *Handler) CreatePriceGroup(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.PriceGroup](w, r)
		if err != nil {
			return nil, err
		}
		data, err := req.ToData(true)
		if err != nil {
			return nil, err
		}
		g, err := h.uc.Prices.CreateGroup(r.Context(), dto.Create[entities.PriceGroupData]{Actor: a, Data: data})
		return one(responses.FromPriceGroup(g), err)
	})
}

func (h *Handler) UpdatePriceGroup(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		in, err := byID[vo.PriceGroupID](r, a, "groupID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.PriceGroup](w, r)
		if err != nil {
			return nil, err
		}
		data, err := req.ToData(false)
		if err != nil {
			return nil, err
		}
		g, err := h.uc.Prices.UpdateGroup(r.Context(), dto.Update[vo.PriceGroupID, entities.PriceGroupData]{Actor: a, ID: in.ID, Data: data})
		return one(responses.FromPriceGroup(g), err)
	})
}

func (h *Handler) DeletePriceGroup(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusNoContent, func(a dto.Actor) (any, error) {
		in, err := byID[vo.PriceGroupID](r, a, "groupID")
		if err != nil {
			return nil, err
		}
		return nil, h.uc.Prices.DeleteGroup(r.Context(), in)
	})
}

func (h *Handler) CreatePrice(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.Price](w, r)
		if err != nil {
			return nil, err
		}
		data, err := req.ToData(true)
		if err != nil {
			return nil, err
		}
		p, err := h.uc.Prices.Create(r.Context(), dto.Create[entities.PriceData]{Actor: a, Data: data})
		return one(responses.FromPrice(p), err)
	})
}

func (h *Handler) UpdatePrice(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		in, err := byID[vo.PriceID](r, a, "priceID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.Price](w, r)
		if err != nil {
			return nil, err
		}
		data, err := req.ToData(false)
		if err != nil {
			return nil, err
		}
		p, err := h.uc.Prices.Update(r.Context(), dto.Update[vo.PriceID, entities.PriceData]{Actor: a, ID: in.ID, Data: data})
		return one(responses.FromPrice(p), err)
	})
}

func (h *Handler) DeletePrice(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusNoContent, func(a dto.Actor) (any, error) {
		in, err := byID[vo.PriceID](r, a, "priceID")
		if err != nil {
			return nil, err
		}
		return nil, h.uc.Prices.Delete(r.Context(), in)
	})
}

func (h *Handler) LookupPrices(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		in, err := requests.ParsePriceLookup(r.URL.Query())
		if err != nil {
			return nil, err
		}
		quotes, err := h.uc.Prices.Lookup(r.Context(), a, in)
		if err != nil {
			return nil, err
		}
		return httpx.Data[[]responses.PriceQuote]{Data: responses.FromPriceQuotes(quotes)}, nil
	})
}

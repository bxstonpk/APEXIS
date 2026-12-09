// Package handlers คือ HTTP handler ของ audit — แปลง request -> use case -> response
package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"apexis/backend/internal/modules/audit/application/dto"
	"apexis/backend/internal/modules/audit/application/usecases"
	domain "apexis/backend/internal/modules/audit/domain/errors"
	vo "apexis/backend/internal/modules/audit/domain/value_objects"
	"apexis/backend/internal/modules/audit/presentation/http/requests"
	"apexis/backend/internal/modules/audit/presentation/http/responses"
	"apexis/backend/internal/platform/httpx"
	"apexis/backend/internal/platform/listing"
)

type CurrentUser func(ctx context.Context) (uuid.UUID, bool)

type Handler struct {
	uc          *usecases.UseCases
	currentUser CurrentUser
}

func NewHandler(uc *usecases.UseCases, currentUser CurrentUser) *Handler {
	return &Handler{uc: uc, currentUser: currentUser}
}

var errUnauthenticated = errors.New("unauthenticated")

var errorMapper = httpx.NewErrorMapper([]httpx.ErrorRule{
	{Err: requests.ErrValidation, Status: http.StatusBadRequest},
	{Err: listing.ErrInvalidQuery, Status: http.StatusBadRequest},
	{Err: domain.ErrInvalidID, Status: http.StatusBadRequest},
	{Err: domain.ErrInvalidQuery, Status: http.StatusBadRequest},
	{Err: errUnauthenticated, Status: http.StatusUnauthorized},
	{Err: domain.ErrForbidden, Status: http.StatusForbidden},
}, requests.ErrValidation, listing.ErrInvalidQuery, domain.ErrInvalidQuery)

// ListEvents: GET /companies/{companyID}/audit-events — ประวัติการเปลี่ยนแปลง ล่าสุดก่อน
func (h *Handler) ListEvents(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.currentUser(r.Context())
	if !ok {
		errorMapper.Write(w, r, errUnauthenticated)
		return
	}
	companyID, err := vo.ParseID[vo.CompanyID](r.PathValue("companyID"))
	if err != nil {
		errorMapper.Write(w, r, err)
		return
	}
	f, err := requests.ParseEventFilter(r.URL.Query())
	if err != nil {
		errorMapper.Write(w, r, err)
		return
	}
	res, err := h.uc.Events.List(r.Context(), dto.Actor{UserID: vo.UserID(userID), CompanyID: companyID}, f)
	if err != nil {
		errorMapper.Write(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.ToList(res, responses.FromEvent))
}

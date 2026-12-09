// Package handlers คือ HTTP handler ของ assets — แปลง request -> use case input -> response
// ไม่มี business logic, ไม่เรียก repository และไม่เปิด transaction
package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"apexis/backend/internal/modules/assets/application/dto"
	"apexis/backend/internal/modules/assets/application/usecases"
	domain "apexis/backend/internal/modules/assets/domain/errors"
	vo "apexis/backend/internal/modules/assets/domain/value_objects"
	"apexis/backend/internal/modules/assets/presentation/http/requests"
	"apexis/backend/internal/modules/assets/presentation/http/responses"
	"apexis/backend/internal/platform/httpx"
	"apexis/backend/internal/platform/integration"
)

type CurrentUser func(ctx context.Context) (uuid.UUID, bool)

type Handler struct {
	uc          *usecases.UseCases
	currentUser CurrentUser
}

func NewHandler(uc *usecases.UseCases, currentUser CurrentUser) *Handler {
	return &Handler{uc: uc, currentUser: currentUser}
}

// BookRegister คือชื่อ book ของทะเบียนทรัพย์สิน (GET /reports?book=fixed-asset-register)
const BookRegister = "fixed-asset-register"

var errUnauthenticated = errors.New("unauthenticated")

const (
	badRequest = http.StatusBadRequest
	notFound   = http.StatusNotFound
	conflict   = http.StatusConflict
	rejected   = http.StatusUnprocessableEntity
)

var errorMapper = httpx.NewErrorMapper([]httpx.ErrorRule{
	{Err: requests.ErrValidation, Status: badRequest},
	{Err: domain.ErrInvalidID, Status: badRequest},
	{Err: domain.ErrInvalidCode, Status: badRequest},
	{Err: domain.ErrInvalidName, Status: badRequest},
	{Err: domain.ErrInvalidText, Status: badRequest},
	{Err: domain.ErrInvalidStatus, Status: badRequest},
	{Err: domain.ErrInvalidKind, Status: badRequest},
	{Err: domain.ErrInvalidDate, Status: badRequest},
	{Err: domain.ErrInvalidAmount, Status: badRequest},
	{Err: domain.ErrInvalidLife, Status: badRequest},
	{Err: domain.ErrInvalidPeriod, Status: badRequest},
	{Err: errUnauthenticated, Status: http.StatusUnauthorized},
	{Err: domain.ErrForbidden, Status: http.StatusForbidden},
	{Err: domain.ErrCategoryNotFound, Status: notFound},
	{Err: domain.ErrAssetNotFound, Status: notFound},
	{Err: domain.ErrRunNotFound, Status: notFound},
	{Err: domain.ErrSourceNotFound, Status: notFound},
	{Err: domain.ErrCodeExists, Status: conflict},
	{Err: domain.ErrRunExists, Status: conflict},
	{Err: domain.ErrCompanyInactive, Status: rejected},
	{Err: domain.ErrNoFiscalPeriod, Status: rejected},
	{Err: domain.ErrSettingsMissing, Status: rejected},
	{Err: domain.ErrAccountInvalid, Status: rejected},
	{Err: domain.ErrJournalInvalid, Status: rejected},
	{Err: domain.ErrDepartmentNotFound, Status: rejected},
	{Err: domain.ErrCategoryInactive, Status: rejected},
	{Err: domain.ErrCategoryAccounts, Status: rejected},
	{Err: domain.ErrSourceAccount, Status: rejected},
	{Err: domain.ErrOverSource, Status: rejected},
	{Err: domain.ErrSalvageTooHigh, Status: rejected},
	{Err: domain.ErrOpeningTooHigh, Status: rejected},
	{Err: domain.ErrInServiceBefore, Status: rejected},
	{Err: domain.ErrAssetNotActive, Status: rejected},
	{Err: domain.ErrAssetNotDisposed, Status: rejected},
	{Err: domain.ErrAssetDepreciated, Status: rejected},
	{Err: domain.ErrRunCoversDate, Status: rejected},
	{Err: domain.ErrDisposalBeforeStart, Status: rejected},
	{Err: domain.ErrRunNotLatest, Status: rejected},
	{Err: domain.ErrRunHasDisposals, Status: rejected},
	{Err: domain.ErrRunNotPosted, Status: rejected},
	{Err: domain.ErrRunBeforeLatest, Status: rejected},
	{Err: domain.ErrNothingToDepreciate, Status: rejected},
	{Err: domain.ErrTransferUnchanged, Status: rejected},
	{Err: integration.ErrRejected, Status: rejected},
}, requests.ErrValidation, domain.ErrInvalidDate, domain.ErrInvalidAmount, domain.ErrSourceNotFound, domain.ErrSettingsMissing,
	domain.ErrAccountInvalid, domain.ErrOverSource, domain.ErrRunCoversDate, domain.ErrRunBeforeLatest, integration.ErrRejected)

// serve: อ่าน actor (user + {companyID}) -> fn -> เขียน response
func (h *Handler) serve(w http.ResponseWriter, r *http.Request, status int, fn func(a dto.Actor) (any, error)) {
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
	body, err := fn(dto.Actor{UserID: vo.UserID(userID), CompanyID: companyID})
	if err != nil {
		errorMapper.Write(w, r, err)
		return
	}
	httpx.WriteJSON(w, status, body)
}

func one[T any](v T, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return httpx.Data[T]{Data: v}, nil
}

func pathID[T ~[16]byte](r *http.Request, name string) (T, error) {
	return vo.ParseID[T](r.PathValue(name))
}

func decode[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var req T
	err := httpx.DecodeJSON(w, r, &req)
	return req, err
}

// ---------- ค่าตั้ง ----------

func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		s, err := h.uc.Settings.Get(r.Context(), a)
		return one(responses.FromSettings(s), err)
	})
}

func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		req, err := decode[requests.Settings](w, r)
		if err != nil {
			return nil, err
		}
		s, err := req.ToSettings()
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Settings.Update(r.Context(), dto.SettingsInput{Actor: a, Settings: s})
		return one(responses.FromSettings(out), err)
	})
}

// ---------- หมวด ----------

func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		f, err := requests.ParseCategoryFilter(r.URL.Query())
		if err != nil {
			return nil, err
		}
		res, err := h.uc.Categories.List(r.Context(), a, f)
		if err != nil {
			return nil, err
		}
		return httpx.ToList(res, responses.FromCategory), nil
	})
}

func (h *Handler) GetCategory(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.CategoryID](r, "categoryID")
		if err != nil {
			return nil, err
		}
		c, err := h.uc.Categories.Get(r.Context(), a, id)
		return one(responses.FromCategory(c), err)
	})
}

func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.Category](w, r)
		if err != nil {
			return nil, err
		}
		d, err := req.ToData(true)
		if err != nil {
			return nil, err
		}
		c, err := h.uc.Categories.Create(r.Context(), dto.CategoryInput{Actor: a, Data: d})
		return one(responses.FromCategory(c), err)
	})
}

func (h *Handler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.CategoryID](r, "categoryID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.Category](w, r)
		if err != nil {
			return nil, err
		}
		d, err := req.ToData(false)
		if err != nil {
			return nil, err
		}
		c, err := h.uc.Categories.Update(r.Context(), dto.CategoryInput{Actor: a, ID: id, Data: d})
		return one(responses.FromCategory(c), err)
	})
}

// ---------- ทรัพย์สิน ----------

func (h *Handler) ListAssets(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		f, err := requests.ParseAssetFilter(r.URL.Query())
		if err != nil {
			return nil, err
		}
		res, err := h.uc.Assets.List(r.Context(), a, f)
		if err != nil {
			return nil, err
		}
		return httpx.ToList(res, responses.FromAssetRow), nil
	})
}

func (h *Handler) ListSources(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		f, err := requests.ParseSourceFilter(r.URL.Query())
		if err != nil {
			return nil, err
		}
		rows, err := h.uc.Assets.Sources(r.Context(), a, f)
		if err != nil {
			return nil, err
		}
		return responses.FromSources(rows), nil
	})
}

func (h *Handler) GetAsset(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.AssetID](r, "assetID")
		if err != nil {
			return nil, err
		}
		x, err := h.uc.Assets.Get(r.Context(), a, id)
		return one(responses.FromAsset(x), err)
	})
}

func (h *Handler) CreateAsset(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.Asset](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToCreate(a)
		if err != nil {
			return nil, err
		}
		x, err := h.uc.Assets.Create(r.Context(), in)
		return one(responses.FromAsset(x), err)
	})
}

func (h *Handler) UpdateAsset(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.AssetID](r, "assetID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.Asset](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToUpdate(a, id)
		if err != nil {
			return nil, err
		}
		x, err := h.uc.Assets.Update(r.Context(), in)
		return one(responses.FromAsset(x), err)
	})
}

func (h *Handler) CancelAsset(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.AssetID](r, "assetID")
		if err != nil {
			return nil, err
		}
		x, err := h.uc.Assets.Cancel(r.Context(), a, id)
		return one(responses.FromAsset(x), err)
	})
}

func (h *Handler) TransferAsset(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.AssetID](r, "assetID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.Transfer](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a, id)
		if err != nil {
			return nil, err
		}
		x, err := h.uc.Assets.Transfer(r.Context(), in)
		return one(responses.FromAsset(x), err)
	})
}

func (h *Handler) DisposeAsset(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.AssetID](r, "assetID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.Dispose](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a, id)
		if err != nil {
			return nil, err
		}
		x, err := h.uc.Assets.Dispose(r.Context(), in)
		return one(responses.FromAsset(x), err)
	})
}

func (h *Handler) CancelDisposal(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.AssetID](r, "assetID")
		if err != nil {
			return nil, err
		}
		x, err := h.uc.Assets.CancelDisposal(r.Context(), a, id)
		return one(responses.FromAsset(x), err)
	})
}

// ---------- ค่าเสื่อมประจำเดือน ----------

func (h *Handler) ListRuns(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		f, err := requests.ParseRunFilter(r.URL.Query())
		if err != nil {
			return nil, err
		}
		res, err := h.uc.Runs.List(r.Context(), a, f)
		if err != nil {
			return nil, err
		}
		return httpx.ToList(res, responses.FromRunRow), nil
	})
}

func (h *Handler) PreviewRun(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		y, m, err := requests.ParsePeriod(r.URL.Query())
		if err != nil {
			return nil, err
		}
		p, err := h.uc.Runs.Preview(r.Context(), a, y, m)
		return one(responses.FromPreview(p), err)
	})
}

func (h *Handler) GetRun(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.RunID](r, "runID")
		if err != nil {
			return nil, err
		}
		run, err := h.uc.Runs.Get(r.Context(), a, id)
		return one(responses.FromRun(run), err)
	})
}

func (h *Handler) PostRun(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.Run](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		run, err := h.uc.Runs.Post(r.Context(), in)
		return one(responses.FromRun(run), err)
	})
}

func (h *Handler) CancelRun(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.RunID](r, "runID")
		if err != nil {
			return nil, err
		}
		run, err := h.uc.Runs.Cancel(r.Context(), a, id)
		return one(responses.FromRun(run), err)
	})
}

// ---------- รายงาน ----------

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		now := time.Now().UTC()
		f, err := requests.ParseRegisterFilter(r.URL.Query(), time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC))
		if err != nil {
			return nil, err
		}
		res, err := h.uc.Reports.Register(r.Context(), a, f)
		if err != nil {
			return nil, err
		}
		return responses.FromRegister(BookRegister, res), nil
	})
}

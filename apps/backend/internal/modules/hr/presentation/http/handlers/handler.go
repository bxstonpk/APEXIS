// Package handlers คือ HTTP handler ของ hr — แปลง request -> use case input -> response
// ไม่มี business logic, ไม่เรียก repository และไม่เปิด transaction
package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"apexis/backend/internal/modules/hr/application/dto"
	"apexis/backend/internal/modules/hr/application/usecases"
	domain "apexis/backend/internal/modules/hr/domain/errors"
	vo "apexis/backend/internal/modules/hr/domain/value_objects"
	"apexis/backend/internal/modules/hr/presentation/http/requests"
	"apexis/backend/internal/modules/hr/presentation/http/responses"
	"apexis/backend/internal/platform/httpx"
	"apexis/backend/internal/platform/integration"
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

// ชื่อ book ของรายงาน hr (GET /reports?book=...)
const (
	BookAttendance        = "hr-attendance"
	BookProjectLabor      = "hr-project-labor"
	BookContractorSummary = "hr-contractor-summary"
	BookOutstanding       = "hr-outstanding"
)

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
	{Err: domain.ErrInvalidTaxID, Status: badRequest},
	{Err: domain.ErrInvalidBranch, Status: badRequest},
	{Err: domain.ErrInvalidAmount, Status: badRequest},
	{Err: domain.ErrInvalidEntry, Status: badRequest},
	{Err: domain.ErrInvalidPeriod, Status: badRequest},
	{Err: domain.ErrInvalidRange, Status: badRequest},
	{Err: domain.ErrInvalidWhtRate, Status: badRequest},
	{Err: errUnauthenticated, Status: http.StatusUnauthorized},
	{Err: domain.ErrForbidden, Status: http.StatusForbidden},
	{Err: domain.ErrContractorNotFound, Status: notFound},
	{Err: domain.ErrRateNotFound, Status: notFound},
	{Err: domain.ErrJobNotFound, Status: notFound},
	{Err: domain.ErrAdjustmentTypeNotFound, Status: notFound},
	{Err: domain.ErrPayRunNotFound, Status: notFound},
	{Err: domain.ErrPaySlipNotFound, Status: notFound},
	{Err: domain.ErrAdvanceNotFound, Status: notFound},
	{Err: domain.ErrCodeExists, Status: conflict},
	{Err: domain.ErrTaxIDExists, Status: conflict},
	{Err: domain.ErrRateExists, Status: conflict},
	{Err: domain.ErrOtherProjectSameDay, Status: conflict},
	{Err: domain.ErrPayRunExists, Status: conflict},
	{Err: domain.ErrDocumentNoUsed, Status: conflict},
	{Err: domain.ErrAdjustmentTypeInUse, Status: conflict},
	{Err: domain.ErrDuplicateContractorIn, Status: conflict},
	{Err: domain.ErrCompanyInactive, Status: rejected},
	{Err: domain.ErrContractorInactive, Status: rejected},
	{Err: domain.ErrProjectNotFound, Status: rejected},
	{Err: domain.ErrProjectNotActive, Status: rejected},
	{Err: domain.ErrDateOutsideProject, Status: rejected},
	{Err: domain.ErrPeriodLocked, Status: rejected},
	{Err: domain.ErrAdjustmentTypeInactive, Status: rejected},
	{Err: domain.ErrContractorNotInRun, Status: rejected},
	{Err: domain.ErrRateMissing, Status: rejected},
	{Err: domain.ErrNegativeNet, Status: rejected},
	{Err: domain.ErrPayRunEmpty, Status: rejected},
	{Err: domain.ErrPayRunNotDraft, Status: rejected},
	{Err: domain.ErrPayRunNotApproved, Status: rejected},
	{Err: domain.ErrAlreadyCancelled, Status: rejected},
	{Err: domain.ErrPayRunPaid, Status: rejected},
	{Err: domain.ErrOverpaid, Status: rejected},
	{Err: domain.ErrSlipOtherContractor, Status: rejected},
	{Err: domain.ErrPaymentBeforePeriodEnd, Status: rejected},
	{Err: domain.ErrMixedPayableAccounts, Status: rejected},
	{Err: domain.ErrNoFiscalPeriod, Status: rejected},
	{Err: domain.ErrSettingsMissing, Status: rejected},
	{Err: domain.ErrAccountInvalid, Status: rejected},
	{Err: domain.ErrJournalInvalid, Status: rejected},
	{Err: domain.ErrAdvanceDeducted, Status: rejected},
	{Err: domain.ErrInvalidTime, Status: badRequest},
	{Err: domain.ErrInvalidLeave, Status: badRequest},
	{Err: domain.ErrInvalidAllowance, Status: badRequest},
	{Err: domain.ErrEmployeeNotFound, Status: notFound},
	{Err: domain.ErrLeaveTypeNotFound, Status: notFound},
	{Err: domain.ErrLeaveNotFound, Status: notFound},
	{Err: domain.ErrIncomeTypeNotFound, Status: notFound},
	{Err: domain.ErrLoanNotFound, Status: notFound},
	{Err: domain.ErrPayrollRunNotFound, Status: notFound},
	{Err: domain.ErrNationalIDExists, Status: conflict},
	{Err: domain.ErrSalaryExists, Status: conflict},
	{Err: domain.ErrLeaveOverlap, Status: conflict},
	{Err: domain.ErrPayrollRunExists, Status: conflict},
	{Err: domain.ErrIncomeTypeInUse, Status: conflict},
	{Err: domain.ErrLeaveTypeInUse, Status: conflict},
	{Err: domain.ErrDepartmentNotFound, Status: rejected},
	{Err: domain.ErrEmployeeInactive, Status: rejected},
	{Err: domain.ErrSalaryMissing, Status: rejected},
	{Err: domain.ErrPayrollLocked, Status: rejected},
	{Err: domain.ErrPayrollNotDraft, Status: rejected},
	{Err: domain.ErrPayrollNotApproved, Status: rejected},
	{Err: domain.ErrPayrollPaid, Status: rejected},
	{Err: domain.ErrPayrollEmpty, Status: rejected},
	{Err: domain.ErrPayrollNegative, Status: rejected},
	{Err: domain.ErrLoanDeducted, Status: rejected},
	{Err: domain.ErrEmployeeNotInRun, Status: rejected},
	{Err: domain.ErrPaymentBeforePayroll, Status: rejected},
	{Err: integration.ErrRejected, Status: rejected},
}, requests.ErrValidation, domain.ErrInvalidAmount, domain.ErrInvalidEntry, domain.ErrContractorNotFound, domain.ErrAdjustmentTypeNotFound,
	domain.ErrPaySlipNotFound, domain.ErrOtherProjectSameDay, domain.ErrDuplicateContractorIn, domain.ErrContractorInactive,
	domain.ErrProjectNotFound, domain.ErrProjectNotActive, domain.ErrDateOutsideProject, domain.ErrPeriodLocked,
	domain.ErrAdjustmentTypeInactive, domain.ErrContractorNotInRun, domain.ErrRateMissing, domain.ErrNegativeNet,
	domain.ErrPayRunNotApproved, domain.ErrOverpaid, domain.ErrSlipOtherContractor, domain.ErrPaymentBeforePeriodEnd,
	domain.ErrSettingsMissing, domain.ErrAccountInvalid, integration.ErrRejected, domain.ErrInvalidLeave, domain.ErrInvalidAllowance,
	domain.ErrEmployeeNotFound, domain.ErrIncomeTypeNotFound, domain.ErrEmployeeInactive, domain.ErrSalaryMissing, domain.ErrPayrollLocked,
	domain.ErrPayrollNegative, domain.ErrEmployeeNotInRun, domain.ErrDepartmentNotFound)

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
	if status == http.StatusNoContent {
		w.WriteHeader(status)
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

func many[D any, T any](res listing.Result[D], err error, fn func(D) T) (any, error) {
	if err != nil {
		return nil, err
	}
	return httpx.ToList(res, fn), nil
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

// ---------- ผู้รับเหมา ----------

func (h *Handler) ListContractors(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		f, err := requests.ParseContractorFilter(r.URL.Query())
		if err != nil {
			return nil, err
		}
		res, err := h.uc.Contractors.List(r.Context(), a, f)
		return many(res, err, responses.FromContractor)
	})
}

func (h *Handler) GetContractor(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.ContractorID](r, "contractorID")
		if err != nil {
			return nil, err
		}
		c, err := h.uc.Contractors.Get(r.Context(), a, id)
		return one(responses.FromContractor(c), err)
	})
}

func (h *Handler) CreateContractor(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.Contractor](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		c, err := h.uc.Contractors.Create(r.Context(), in)
		return one(responses.FromContractor(c), err)
	})
}

func (h *Handler) UpdateContractor(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.ContractorID](r, "contractorID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.Contractor](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		c, err := h.uc.Contractors.Update(r.Context(), in, id)
		return one(responses.FromContractor(c), err)
	})
}

func (h *Handler) ListRates(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.ContractorID](r, "contractorID")
		if err != nil {
			return nil, err
		}
		rows, err := h.uc.Contractors.Rates(r.Context(), a, id)
		return one(responses.FromRates(rows), err)
	})
}

func (h *Handler) CreateRate(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.ContractorID](r, "contractorID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.Rate](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a, id)
		if err != nil {
			return nil, err
		}
		rows, err := h.uc.Contractors.CreateRate(r.Context(), in)
		return one(responses.FromRates(rows), err)
	})
}

func (h *Handler) UpdateRate(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		cid, err := pathID[vo.ContractorID](r, "contractorID")
		if err != nil {
			return nil, err
		}
		rid, err := pathID[vo.RateID](r, "rateID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.Rate](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a, cid)
		if err != nil {
			return nil, err
		}
		rows, err := h.uc.Contractors.UpdateRate(r.Context(), in, rid)
		return one(responses.FromRates(rows), err)
	})
}

func (h *Handler) DeleteRate(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusNoContent, func(a dto.Actor) (any, error) {
		cid, err := pathID[vo.ContractorID](r, "contractorID")
		if err != nil {
			return nil, err
		}
		rid, err := pathID[vo.RateID](r, "rateID")
		if err != nil {
			return nil, err
		}
		return nil, h.uc.Contractors.DeleteRate(r.Context(), a, cid, rid)
	})
}

// ---------- ลงงาน ----------

func (h *Handler) GetDay(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		d, err := requests.ParseDay(r.URL.Query())
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Timesheets.Day(r.Context(), a, d)
		return one(responses.FromDaySheet(out), err)
	})
}

func (h *Handler) SaveDay(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		req, err := decode[requests.DaySheet](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Timesheets.SaveDay(r.Context(), in)
		return one(responses.FromDaySheet(out), err)
	})
}

func (h *Handler) Calendar(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		q, err := requests.ParseCalendarQuery(r.URL.Query())
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Timesheets.Calendar(r.Context(), a, q)
		return one(responses.FromCalendar(out), err)
	})
}

// ---------- เงินเบิก ----------

func (h *Handler) ListAdvances(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		f, err := requests.ParseAdvanceFilter(r.URL.Query())
		if err != nil {
			return nil, err
		}
		res, err := h.uc.Advances.List(r.Context(), a, f)
		return many(res, err, responses.FromAdvance)
	})
}

func (h *Handler) GetAdvance(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.AdvanceID](r, "advanceID")
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Advances.Get(r.Context(), a, id)
		return one(responses.FromAdvance(out), err)
	})
}

func (h *Handler) CreateAdvance(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.Advance](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Advances.Create(r.Context(), in)
		return one(responses.FromAdvance(out), err)
	})
}

func (h *Handler) CancelAdvance(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.AdvanceID](r, "advanceID")
		if err != nil {
			return nil, err
		}
		out, err := h.uc.Advances.Cancel(r.Context(), a, id)
		return one(responses.FromAdvance(out), err)
	})
}

// ---------- งานเหมา ----------

func (h *Handler) ListJobs(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		f, err := requests.ParseJobFilter(r.URL.Query())
		if err != nil {
			return nil, err
		}
		res, err := h.uc.Jobs.List(r.Context(), a, f)
		return many(res, err, responses.FromJob)
	})
}

func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.JobID](r, "jobID")
		if err != nil {
			return nil, err
		}
		j, err := h.uc.Jobs.Get(r.Context(), a, id)
		return one(responses.FromJob(j), err)
	})
}

func (h *Handler) CreateJob(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.Job](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		j, err := h.uc.Jobs.Create(r.Context(), in)
		return one(responses.FromJob(j), err)
	})
}

func (h *Handler) UpdateJob(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.JobID](r, "jobID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.Job](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		j, err := h.uc.Jobs.Update(r.Context(), in, id)
		return one(responses.FromJob(j), err)
	})
}

func (h *Handler) DeleteJob(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusNoContent, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.JobID](r, "jobID")
		if err != nil {
			return nil, err
		}
		return nil, h.uc.Jobs.Delete(r.Context(), a, id)
	})
}

// ---------- ประเภทเงินบวก / หัก ----------

func (h *Handler) ListAdjustmentTypes(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		f, err := requests.ParseAdjustmentTypeFilter(r.URL.Query())
		if err != nil {
			return nil, err
		}
		res, err := h.uc.AdjustmentTypes.List(r.Context(), a, f)
		return many(res, err, responses.FromAdjustmentType)
	})
}

func (h *Handler) GetAdjustmentType(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.AdjustmentTypeID](r, "typeID")
		if err != nil {
			return nil, err
		}
		t, err := h.uc.AdjustmentTypes.Get(r.Context(), a, id)
		return one(responses.FromAdjustmentType(t), err)
	})
}

func (h *Handler) CreateAdjustmentType(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.AdjustmentType](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		t, err := h.uc.AdjustmentTypes.Create(r.Context(), in)
		return one(responses.FromAdjustmentType(t), err)
	})
}

func (h *Handler) UpdateAdjustmentType(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.AdjustmentTypeID](r, "typeID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.AdjustmentType](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		t, err := h.uc.AdjustmentTypes.Update(r.Context(), in, id)
		return one(responses.FromAdjustmentType(t), err)
	})
}

func (h *Handler) DeleteAdjustmentType(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusNoContent, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.AdjustmentTypeID](r, "typeID")
		if err != nil {
			return nil, err
		}
		return nil, h.uc.AdjustmentTypes.Delete(r.Context(), a, id)
	})
}

// ---------- ใบสรุปค่าแรง ----------

func (h *Handler) ListPayRuns(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		f, err := requests.ParsePayRunFilter(r.URL.Query())
		if err != nil {
			return nil, err
		}
		res, err := h.uc.PayRuns.List(r.Context(), a, f)
		return many(res, err, responses.FromPayRunSummary)
	})
}

func (h *Handler) GetPayRun(w http.ResponseWriter, r *http.Request) {
	h.payRunAction(http.StatusOK, h.uc.PayRuns.Get)(w, r)
}

func (h *Handler) CreatePayRun(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
		req, err := decode[requests.PayRun](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a)
		if err != nil {
			return nil, err
		}
		p, err := h.uc.PayRuns.Create(r.Context(), in)
		return one(responses.FromPayRun(p), err)
	})
}

func (h *Handler) UpdatePayRun(w http.ResponseWriter, r *http.Request) {
	h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
		id, err := pathID[vo.PayRunID](r, "payRunID")
		if err != nil {
			return nil, err
		}
		req, err := decode[requests.PayRunUpdate](w, r)
		if err != nil {
			return nil, err
		}
		in, err := req.ToInput(a, id)
		if err != nil {
			return nil, err
		}
		p, err := h.uc.PayRuns.Update(r.Context(), in)
		return one(responses.FromPayRun(p), err)
	})
}

func (h *Handler) payRunAction(status int, fn func(ctx context.Context, in dto.ByPayRun) (dto.PayRun, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, status, func(a dto.Actor) (any, error) {
			id, err := pathID[vo.PayRunID](r, "payRunID")
			if err != nil {
				return nil, err
			}
			p, err := fn(r.Context(), dto.ByPayRun{Actor: a, ID: id})
			return one(responses.FromPayRun(p), err)
		})
	}
}

func (h *Handler) ApprovePayRun(w http.ResponseWriter, r *http.Request) {
	h.payRunAction(http.StatusOK, h.uc.PayRuns.Approve)(w, r)
}

func (h *Handler) CancelPayRun(w http.ResponseWriter, r *http.Request) {
	h.payRunAction(http.StatusOK, h.uc.PayRuns.Cancel)(w, r)
}

// ---------- รายงาน ----------

func report[T any, R any](h *Handler, needRange bool, fn func(ctx context.Context, a dto.Actor, f dto.ReportFilter) (T, error), view func(T) R) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
			f, err := requests.ParseReportFilter(r.URL.Query(), needRange)
			if err != nil {
				return nil, err
			}
			out, err := fn(r.Context(), a, f)
			if err != nil {
				return nil, err
			}
			return one(view(out), nil)
		})
	}
}

func (h *Handler) Attendance(w http.ResponseWriter, r *http.Request) {
	report(h, true, h.uc.Reports.Attendance, responses.FromAttendance)(w, r)
}

func (h *Handler) ProjectLabor(w http.ResponseWriter, r *http.Request) {
	report(h, true, h.uc.Reports.ProjectLabor, responses.FromProjectLabor)(w, r)
}

func (h *Handler) ContractorSummary(w http.ResponseWriter, r *http.Request) {
	report(h, true, h.uc.Reports.ContractorSummary, responses.FromContractorSummary)(w, r)
}

func (h *Handler) Outstanding(w http.ResponseWriter, r *http.Request) {
	report(h, false, h.uc.Reports.Outstanding, responses.FromOutstanding)(w, r)
}

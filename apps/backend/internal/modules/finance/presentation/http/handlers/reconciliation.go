package handlers

import (
	"net/http"

	"apexis/backend/internal/modules/finance/application/dto"
	vo "apexis/backend/internal/modules/finance/domain/value_objects"
	"apexis/backend/internal/modules/finance/presentation/http/requests"
	"apexis/backend/internal/modules/finance/presentation/http/responses"
	"apexis/backend/internal/platform/httpx"
)

type created struct {
	ID string `json:"id"`
}

// registerReconRoutes: กระทบยอดธนาคาร — บรรทัด statement / นำเข้าไฟล์ / จับคู่ / เอกสารกระทบยอดรายเดือน
func registerReconRoutes(handle func(string, http.HandlerFunc), base string, h *Handler) {
	uc := h.uc.Reconcile

	// body JSON -> input -> use case
	decode := func(w http.ResponseWriter, r *http.Request, req any) error { return httpx.DecodeJSON(w, r, req) }

	handle("POST "+base+"/bank-statement-lines", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
			var req requests.StatementLine
			if err := decode(w, r, &req); err != nil {
				return nil, err
			}
			in, err := req.ToInput(a)
			if err != nil {
				return nil, err
			}
			id, err := uc.AddStatementLine(r.Context(), in)
			return one(created{ID: id.String()}, err)
		})
	})
	handle("PUT "+base+"/bank-statement-lines/{lineID}", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusNoContent, func(a dto.Actor) (any, error) {
			id, err := vo.ParseID[vo.StatementLineID](r.PathValue("lineID"))
			if err != nil {
				return nil, err
			}
			var req requests.StatementLine
			if err := decode(w, r, &req); err != nil {
				return nil, err
			}
			in, err := req.ToUpdate(a, id)
			if err != nil {
				return nil, err
			}
			return nil, uc.UpdateStatementLine(r.Context(), in)
		})
	})
	handle("DELETE "+base+"/bank-statement-lines/{lineID}", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusNoContent, func(a dto.Actor) (any, error) {
			id, err := vo.ParseID[vo.StatementLineID](r.PathValue("lineID"))
			if err != nil {
				return nil, err
			}
			return nil, uc.DeleteStatementLine(r.Context(), a, id)
		})
	})

	handle("GET "+base+"/bank-statement-imports", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
			acct, err := requests.AccountParam(r.URL.Query())
			if err != nil {
				return nil, err
			}
			rows, err := uc.Imports(r.Context(), a, acct)
			return one(responses.FromImports(rows), err)
		})
	})
	handle("POST "+base+"/bank-statement-imports", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
			var req requests.StatementImport
			if err := decode(w, r, &req); err != nil {
				return nil, err
			}
			in, err := req.ToInput(a)
			if err != nil {
				return nil, err
			}
			res, err := uc.Import(r.Context(), in)
			return one(responses.FromImportResult(res), err)
		})
	})
	handle("DELETE "+base+"/bank-statement-imports/{importID}", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusNoContent, func(a dto.Actor) (any, error) {
			id, err := vo.ParseID[vo.StatementImportID](r.PathValue("importID"))
			if err != nil {
				return nil, err
			}
			return nil, uc.DeleteImport(r.Context(), a, id)
		})
	})
	handle("GET "+base+"/bank-import-formats/{cashAccountID}", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
			id, err := vo.ParseID[vo.CashAccountID](r.PathValue("cashAccountID"))
			if err != nil {
				return nil, err
			}
			f, found, err := uc.Format(r.Context(), a, id)
			return one(responses.FromImportFormat(f, found), err)
		})
	})

	handle("POST "+base+"/bank-statement-lines/{lineID}/entries", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
			id, err := vo.ParseID[vo.StatementLineID](r.PathValue("lineID"))
			if err != nil {
				return nil, err
			}
			var req requests.StatementEntry
			if err := decode(w, r, &req); err != nil {
				return nil, err
			}
			in, err := req.ToInput(a, id)
			if err != nil {
				return nil, err
			}
			res, err := uc.CreateStatementEntry(r.Context(), in)
			return one(responses.FromStatementEntry(res), err)
		})
	})
	handle("POST "+base+"/bank-matches", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
			var req requests.Match
			if err := decode(w, r, &req); err != nil {
				return nil, err
			}
			in, err := req.ToInput(a)
			if err != nil {
				return nil, err
			}
			id, err := uc.CreateMatch(r.Context(), in)
			return one(created{ID: id.String()}, err)
		})
	})
	handle("DELETE "+base+"/bank-matches/{matchID}", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusNoContent, func(a dto.Actor) (any, error) {
			id, err := vo.ParseID[vo.BankMatchID](r.PathValue("matchID"))
			if err != nil {
				return nil, err
			}
			return nil, uc.DeleteMatch(r.Context(), a, id)
		})
	})

	// ยอดยกมาสำหรับกระทบยอด (1 รายการต่อทะเบียนธนาคาร) — GET ไม่มี = data null; PUT สร้าง / แทนที่ทั้งก้อน
	openingAccount := func(r *http.Request) (vo.CashAccountID, error) {
		return vo.ParseID[vo.CashAccountID](r.PathValue("cashAccountID"))
	}
	handle("GET "+base+"/bank-reconciliation-openings/{cashAccountID}", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
			id, err := openingAccount(r)
			if err != nil {
				return nil, err
			}
			o, err := uc.Opening(r.Context(), a, id)
			return one(responses.FromBankOpening(o), err)
		})
	})
	handle("GET "+base+"/bank-reconciliation-openings/{cashAccountID}/book-balance", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
			id, err := openingAccount(r)
			if err != nil {
				return nil, err
			}
			d, err := requests.DateParam(r.URL.Query())
			if err != nil {
				return nil, err
			}
			b, err := uc.BookBalance(r.Context(), a, id, d)
			return one(responses.FromBookBalance(b), err)
		})
	})
	handle("PUT "+base+"/bank-reconciliation-openings/{cashAccountID}", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
			id, err := openingAccount(r)
			if err != nil {
				return nil, err
			}
			var req requests.BankOpening
			if err := decode(w, r, &req); err != nil {
				return nil, err
			}
			in, err := req.ToInput(a, id)
			if err != nil {
				return nil, err
			}
			if err := uc.SaveOpening(r.Context(), in); err != nil {
				return nil, err
			}
			o, err := uc.Opening(r.Context(), a, id)
			return one(responses.FromBankOpening(o), err)
		})
	})
	handle("DELETE "+base+"/bank-reconciliation-openings/{cashAccountID}", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusNoContent, func(a dto.Actor) (any, error) {
			id, err := openingAccount(r)
			if err != nil {
				return nil, err
			}
			return nil, uc.DeleteOpening(r.Context(), a, id)
		})
	})

	handle("GET "+base+"/bank-reconciliations", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
			f, err := requests.ParseReconFilter(r.URL.Query())
			if err != nil {
				return nil, err
			}
			res, err := uc.List(r.Context(), a, f)
			return responses.FromReconList(res), err
		})
	})
	handle("GET "+base+"/bank-reconciliations/workspace", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
			acct, p, err := requests.Workspace(r.URL.Query())
			if err != nil {
				return nil, err
			}
			ws, err := uc.Workspace(r.Context(), a, acct, p)
			return one(responses.FromWorkspace(ws), err)
		})
	})
	handle("POST "+base+"/bank-reconciliations/auto-match", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
			var req requests.PeriodBody
			if err := decode(w, r, &req); err != nil {
				return nil, err
			}
			in, err := req.ToInput(a)
			if err != nil {
				return nil, err
			}
			n, err := uc.AutoMatch(r.Context(), in)
			return one(struct {
				Matched int `json:"matched"`
			}{n}, err)
		})
	})
	handle("POST "+base+"/bank-reconciliations", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusCreated, func(a dto.Actor) (any, error) {
			var req requests.CloseReconciliation
			if err := decode(w, r, &req); err != nil {
				return nil, err
			}
			in, err := req.ToInput(a)
			if err != nil {
				return nil, err
			}
			id, err := uc.Close(r.Context(), in)
			if err != nil {
				return nil, err
			}
			rec, err := uc.Get(r.Context(), a, id)
			return one(responses.FromReconciliation(rec), err)
		})
	})
	handle("GET "+base+"/bank-reconciliations/{reconciliationID}", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
			id, err := vo.ParseID[vo.ReconciliationID](r.PathValue("reconciliationID"))
			if err != nil {
				return nil, err
			}
			rec, err := uc.Get(r.Context(), a, id)
			return one(responses.FromReconciliation(rec), err)
		})
	})
	handle("POST "+base+"/bank-reconciliations/{reconciliationID}/reopen", func(w http.ResponseWriter, r *http.Request) {
		h.serve(w, r, http.StatusOK, func(a dto.Actor) (any, error) {
			id, err := vo.ParseID[vo.ReconciliationID](r.PathValue("reconciliationID"))
			if err != nil {
				return nil, err
			}
			if err := uc.Reopen(r.Context(), a, id); err != nil {
				return nil, err
			}
			rec, err := uc.Get(r.Context(), a, id)
			return one(responses.FromReconciliation(rec), err)
		})
	})
}

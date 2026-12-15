package ledger

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func reply[T any](w http.ResponseWriter, v T, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, v)
}

func qInt(r *http.Request, k string) int {
	n, err := strconv.Atoi(r.URL.Query().Get(k))
	if err != nil {
		return 0 // 0 ditolak validasi layanan (tahun/bulan di luar rentang)
	}
	return n
}

func (h *Handler) w36Routes(r chi.Router) {
	r.Get("/api/cost-centers", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.svc.CostCenters(r.Context(), claims(r))
		reply(w, v, err)
	})
	r.Post("/api/cost-centers", func(w http.ResponseWriter, r *http.Request) {
		var in CostCenterInput
		if body(w, r, &in) {
			id, err := h.svc.CreateCostCenter(r.Context(), claims(r), in)
			created(w, id, err)
		}
	})
	r.Put("/api/cost-centers/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in CostCenterInput
		if id, ok := pathID(w, r); ok && body(w, r, &in) {
			done(w, h.svc.UpdateCostCenter(r.Context(), claims(r), id, in))
		}
	})
	r.Delete("/api/cost-centers/{id}", func(w http.ResponseWriter, r *http.Request) {
		if id, ok := pathID(w, r); ok {
			done(w, h.svc.DeleteCostCenter(r.Context(), claims(r), id))
		}
	})

	r.Get("/api/budgets", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.svc.Budget(r.Context(), claims(r), qInt(r, "year"))
		reply(w, v, err)
	})
	r.Put("/api/budgets", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Year int           `json:"year"`
			Rows []BudgetRowIn `json:"rows"`
		}
		if body(w, r, &in) {
			done(w, h.svc.SaveBudget(r.Context(), claims(r), in.Year, in.Rows))
		}
	})
	r.Get("/api/reports/budget", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.svc.BudgetVariance(r.Context(), claims(r), qInt(r, "year"), qInt(r, "through"))
		reply(w, v, err)
	})

	r.Post("/api/reports/custom/run", func(w http.ResponseWriter, r *http.Request) {
		var in ReportConfig
		if body(w, r, &in) {
			v, err := h.svc.RunReport(r.Context(), claims(r), in)
			reply(w, v, err)
		}
	})
	r.Get("/api/reports/saved", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.svc.SavedReports(r.Context(), claims(r))
		reply(w, v, err)
	})
	r.Post("/api/reports/saved", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Name   string       `json:"name"`
			Config ReportConfig `json:"config"`
		}
		if body(w, r, &in) {
			id, err := h.svc.SaveReport(r.Context(), claims(r), in.Name, in.Config)
			created(w, id, err)
		}
	})
	r.Delete("/api/reports/saved/{id}", func(w http.ResponseWriter, r *http.Request) {
		if id, ok := pathID(w, r); ok {
			done(w, h.svc.DeleteSavedReport(r.Context(), claims(r), id))
		}
	})
	r.Get("/api/reports/saved/{id}/run", func(w http.ResponseWriter, r *http.Request) {
		if id, ok := pathID(w, r); ok {
			v, err := h.svc.RunSavedReport(r.Context(), claims(r), id, r.URL.Query().Get("from"), r.URL.Query().Get("to"))
			reply(w, v, err)
		}
	})

	r.Get("/api/financing/loans", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.svc.Loans(r.Context(), claims(r))
		reply(w, v, err)
	})
	r.Post("/api/financing/loans", func(w http.ResponseWriter, r *http.Request) {
		var in LoanInput
		if body(w, r, &in) {
			id, err := h.svc.CreateLoan(r.Context(), claims(r), in)
			created(w, id, err)
		}
	})
	r.Get("/api/financing/loans/{id}/schedule", func(w http.ResponseWriter, r *http.Request) {
		if id, ok := pathID(w, r); ok {
			lo, sch, err := h.svc.LoanSchedule(r.Context(), claims(r), id)
			reply(w, map[string]any{"loan": lo, "schedule": sch}, err)
		}
	})
	r.Post("/api/financing/loans/{id}/pay", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Date          string    `json:"date"`
			CashAccountID uuid.UUID `json:"cash_account_id"`
		}
		if id, ok := pathID(w, r); ok && body(w, r, &in) {
			n, err := h.svc.PayLoan(r.Context(), claims(r), id, in.Date, in.CashAccountID)
			reply(w, map[string]string{"journal_number": n}, err)
		}
	})

	r.Get("/api/reports/equity-changes", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.svc.EquityChanges(r.Context(), claims(r), r.URL.Query().Get("from"), r.URL.Query().Get("to"))
		reply(w, v, err)
	})
}

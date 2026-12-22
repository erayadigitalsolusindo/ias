package fx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
)

// OperatorCheck = cukup satu metode agar paket fx tidak mengimpor operator (menghindari siklus).
type OperatorCheck interface {
	IsOperator(context.Context, uuid.UUID) (bool, error)
}

type Handler struct {
	svc  *Service
	auth *auth.Handler
	ops  OperatorCheck
}

func NewHandler(svc *Service, a *auth.Handler, ops OperatorCheck) *Handler {
	return &Handler{svc: svc, auth: a, ops: ops}
}

func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(h.auth.RequireAuth)
		r.Get("/api/fx/currencies", h.currencies)
		r.Put("/api/fx/currencies/{code}", h.setCurrency)
		r.Get("/api/fx/rates", h.rates)
		r.Post("/api/fx/rates", h.putRate)
		r.Post("/api/fx/rates/import", h.importRates)
		r.Get("/api/fx/rate", h.rate)
		r.Get("/api/fx/settings", h.settings)
		r.Put("/api/fx/settings", h.saveSettings)
		r.Get("/api/fx/tax-rates", h.taxRates)
		r.Get("/api/fx/differences", h.differences)

		r.Get("/api/operator/fx", h.opStatus)
		r.Post("/api/operator/fx/fetch", h.opFetch)
		r.Post("/api/operator/fx/tax/import", h.opImportTax)
	})
}

func (h *Handler) isOp(w http.ResponseWriter, r *http.Request) bool {
	if h.ops == nil {
		fail(w, ErrForbidden)
		return false
	}
	ok, err := h.ops.IsOperator(r.Context(), claims(r).Account)
	if err != nil {
		fail(w, err)
		return false
	}
	if !ok {
		fail(w, ErrForbidden)
		return false
	}
	return true
}

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	code, msg := http.StatusInternalServerError, "server_error"
	switch {
	case errors.Is(err, ErrInvalid):
		code, msg = http.StatusBadRequest, "invalid_input"
	case errors.Is(err, ErrForbidden):
		code, msg = http.StatusForbidden, "forbidden"
	case errors.Is(err, ErrNotFound):
		code, msg = http.StatusNotFound, "not_found"
	case errors.Is(err, ErrProviderNotSet):
		code, msg = http.StatusConflict, "FX_PROVIDER_NOT_CONFIGURED"
	case isDomain(err):
		code, msg = http.StatusUnprocessableEntity, err.Error()
	default:
		code, msg = http.StatusBadGateway, "FX_PROVIDER_FAILED"
	}
	write(w, code, map[string]string{"error": msg})
}

func isDomain(err error) bool {
	for _, e := range []error{ErrRateMissing, ErrCurrency, ErrSettings, ErrImportEmpty, ErrImportInvalid} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

func claims(r *http.Request) auth.Claims { return auth.FromContext(r.Context()) }

func body(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, ErrInvalid)
		return false
	}
	return true
}

func (h *Handler) currencies(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Currencies(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"currencies": l})
}

func (h *Handler) setCurrency(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Active bool `json:"active"`
	}
	if !body(w, r, &in) {
		return
	}
	if err := h.svc.SetCurrencyActive(r.Context(), claims(r), chi.URLParam(r, "code"), in.Active); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) rates(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	l, err := h.svc.Rates(r.Context(), claims(r), q.Get("currency"), q.Get("from"), q.Get("to"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"rates": l})
}

func (h *Handler) putRate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Currency string `json:"currency"`
		Date     string `json:"date"`
		Rate     string `json:"rate"`
		Note     string `json:"note"`
	}
	if !body(w, r, &in) {
		return
	}
	if err := h.svc.PutManualRate(r.Context(), claims(r), in.Currency, in.Date, in.Rate, in.Note, false); err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"ok": true})
}

func (h *Handler) importRates(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Content string `json:"content"`
	}
	if !body(w, r, &in) {
		return
	}
	n, err := h.svc.ImportRatesCSV(r.Context(), claims(r), in.Content)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"imported": n})
}

func (h *Handler) rate(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	code := q.Get("currency")
	date := q.Get("date")
	if date == "" {
		h.svc.RefreshIfStale(r.Context())
		date = time.Now().In(WIB).Format("2006-01-02")
	}
	d, ok := dateOf(date)
	if !ok || len(code) != 3 {
		fail(w, ErrInvalid)
		return
	}
	res, err := RateFor(r.Context(), h.svc.pool, code, d, time.Now())
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, res)
}

func (h *Handler) settings(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Settings(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

func (h *Handler) saveSettings(w http.ResponseWriter, r *http.Request) {
	var in Settings
	if !body(w, r, &in) {
		return
	}
	if err := h.svc.SaveSettings(r.Context(), claims(r), in); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) taxRates(w http.ResponseWriter, r *http.Request) {
	weeks, _ := strconv.Atoi(r.URL.Query().Get("weeks"))
	l, err := h.svc.TaxRates(r.Context(), r.URL.Query().Get("currency"), weeks)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"rates": l})
}

// differences = daftar selisih kurs terealisasi dari alokasi pelunasan.
func (h *Handler) differences(w http.ResponseWriter, r *http.Request) {
	type row struct {
		Kind     string `json:"kind"`
		Number   string `json:"number"`
		Date     string `json:"date"`
		Currency string `json:"currency"`
		Foreign  string `json:"amount_foreign"`
		Diff     string `json:"fx_diff"`
	}
	var out []row
	err := h.svc.co.Do(r.Context(), claims(r), "reports", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(r.Context(), `
			SELECT 'sales', i.number, to_char(a.alloc_date,'YYYY-MM-DD'), i.currency,
				a.amount_foreign::text, (a.fx_diff)::text
			FROM sales_allocations a JOIN sales_invoices i ON i.id = a.invoice_id
			WHERE a.fx_diff <> 0
			UNION ALL
			SELECT 'purchase', b.number, to_char(a.alloc_date,'YYYY-MM-DD'), b.currency,
				a.amount_foreign::text, (a.fx_diff)::text
			FROM purchase_allocations a JOIN purchase_bills b ON b.id = a.bill_id
			WHERE a.fx_diff <> 0
			ORDER BY 3 DESC LIMIT 500`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (x row, err error) {
			err = r.Scan(&x.Kind, &x.Number, &x.Date, &x.Currency, &x.Foreign, &x.Diff)
			return
		})
		return err
	})
	if err != nil {
		fail(w, err)
		return
	}
	if out == nil {
		out = []row{}
	}
	write(w, 200, map[string]any{"differences": out})
}

func (h *Handler) opStatus(w http.ResponseWriter, r *http.Request) {
	if !h.isOp(w, r) {
		return
	}
	var last, taxLast *string
	_ = h.svc.pool.QueryRow(r.Context(), `SELECT to_char(max(rate_date),'YYYY-MM-DD') FROM fx_rates WHERE source='provider'`).Scan(&last)
	_ = h.svc.pool.QueryRow(r.Context(), `SELECT to_char(max(week_start),'YYYY-MM-DD') FROM fx_tax_rates`).Scan(&taxLast)
	logs, err := h.svc.FetchLog(r.Context(), 30)
	if err != nil {
		fail(w, err)
		return
	}
	q := Quota{Provider: "—"}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	if p := h.svc.Provider(); p != nil {
		if v, err := p.Quota(ctx); err == nil || v.Provider != "" {
			q = v
		}
	}
	write(w, 200, map[string]any{
		"provider": nameOf(h.svc.Provider()), "quota": q, "last_rate_date": last,
		"last_tax_week": taxLast, "log": logs, "slots": Slots,
	})
}

func (h *Handler) opFetch(w http.ResponseWriter, r *http.Request) {
	if !h.isOp(w, r) {
		return
	}
	var in struct {
		Date string `json:"date"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in) // body opsional
	if err := h.svc.Fetch(r.Context(), in.Date, "manual"); err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"ok": true})
}

func (h *Handler) opImportTax(w http.ResponseWriter, r *http.Request) {
	if !h.isOp(w, r) {
		return
	}
	var in struct {
		Content   string `json:"content"`
		WeekStart string `json:"week_start"`
		Source    string `json:"source"`
	}
	if !body(w, r, &in) {
		return
	}
	rows, err := ImportTax(in.Content, in.WeekStart)
	if err != nil {
		fail(w, err)
		return
	}
	n, err := h.svc.SaveTaxRates(r.Context(), rows, in.Source, claims(r).Account)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"saved": n, "rows": rows})
}

func nameOf(p RateProvider) string {
	if p == nil {
		return "off"
	}
	return p.Name()
}

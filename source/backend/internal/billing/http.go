package billing

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"siak/internal/auth"
)

type Handler struct {
	svc  *Service
	auth *auth.Handler
}

func NewHandler(svc *Service, a *auth.Handler) *Handler { return &Handler{svc: svc, auth: a} }

func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(h.auth.RequireAuth)
		r.Get("/api/billing", h.overview)
		r.Get("/api/billing/invoices", h.invoices)
		r.Post("/api/billing/subscribe", h.subscribe)
		r.Post("/api/billing/invoices/{id}/pay", h.pay)
		r.Post("/api/billing/invoices/{id}/simulate-paid", h.simulatePaid)
	})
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
	case errors.Is(err, ErrNoCompany):
		code, msg = http.StatusConflict, "no_company"
	case errors.Is(err, ErrSandboxOnly):
		code, msg = http.StatusUnprocessableEntity, "SANDBOX_ONLY"
	default:
		slog.Error("billing", "err", err)
	}
	write(w, code, map[string]string{"error": msg})
}

func claims(r *http.Request) auth.Claims { return auth.FromContext(r.Context()) }

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, ErrInvalid)
		return false
	}
	return true
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	o, err := h.svc.Overview(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, o)
}

func (h *Handler) invoices(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Invoices(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"invoices": l})
}

func (h *Handler) subscribe(w http.ResponseWriter, r *http.Request) {
	var in SubscribeInput
	if !decode(w, r, &in) {
		return
	}
	inv, err := h.svc.Subscribe(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, inv)
}

func invoiceID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		fail(w, ErrInvalid)
	}
	return id, err == nil
}

func (h *Handler) pay(w http.ResponseWriter, r *http.Request) {
	if id, ok := invoiceID(w, r); ok {
		inv, err := h.svc.Pay(r.Context(), claims(r), id)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 200, inv)
	}
}

func (h *Handler) simulatePaid(w http.ResponseWriter, r *http.Request) {
	if id, ok := invoiceID(w, r); ok {
		inv, err := h.svc.SimulatePaid(r.Context(), claims(r), id)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 200, inv)
	}
}

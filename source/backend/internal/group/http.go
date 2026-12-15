package group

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
		r.Get("/api/group/accounts", h.accounts)
		r.Post("/api/group/accounts", h.createAccount)
		r.Delete("/api/group/accounts/{id}", h.deleteAccount)
		r.Get("/api/group/company-accounts", h.companyAccounts)
		r.Put("/api/group/map", h.setMap)
		r.Get("/api/group/reports", h.reports)
		r.Get("/api/group/reports/owners", h.owners)
		r.Post("/api/group/auto-map", h.autoMap)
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
	case errors.Is(err, ErrClassMismatch):
		code, msg = http.StatusUnprocessableEntity, err.Error()
	default:
		slog.Error("group", "err", err)
	}
	write(w, code, map[string]string{"error": msg})
}

func claims(r *http.Request) auth.Claims { return auth.FromContext(r.Context()) }

func (h *Handler) accounts(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Accounts(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"accounts": l})
}

func (h *Handler) createAccount(w http.ResponseWriter, r *http.Request) {
	var in AccountInput
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if json.NewDecoder(r.Body).Decode(&in) != nil {
		fail(w, ErrInvalid)
		return
	}
	id, err := h.svc.CreateAccount(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"id": id})
}

func (h *Handler) companyAccounts(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.CompanyAccounts(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"accounts": l})
}

func (h *Handler) setMap(w http.ResponseWriter, r *http.Request) {
	var in MapInput
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if json.NewDecoder(r.Body).Decode(&in) != nil || in.CompanyID == uuid.Nil || in.AccountID == uuid.Nil {
		fail(w, ErrInvalid)
		return
	}
	if err := h.svc.SetMapping(r.Context(), claims(r), in); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) reports(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Consolidated(r.Context(), claims(r), r.URL.Query().Get("from"), r.URL.Query().Get("to"), onlyIDs(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, out)
}

func (h *Handler) deleteAccount(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err == nil {
		err = h.svc.DeleteAccount(r.Context(), claims(r), id)
	} else {
		err = ErrInvalid
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

package company

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"siak/internal/auth"
	"siak/internal/rbac"
)

type Handler struct {
	svc  *Service
	auth *auth.Handler
}

func NewHandler(svc *Service, a *auth.Handler) *Handler { return &Handler{svc: svc, auth: a} }

func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(h.auth.RequireAuth)
		r.Get("/api/companies", h.list)
		r.Post("/api/companies", h.create)
		r.Post("/api/session/company", h.switchCompany)
		r.Post("/api/invitations/accept", h.accept)

		r.Post("/api/support/enter", h.enterSupport)
		r.Post("/api/support/leave", h.leaveSupport)
		r.Get("/api/company/support", h.supportNotice)

		r.Get("/api/company", h.get)
		r.Patch("/api/company", h.update)
		r.Delete("/api/company", h.remove)
		r.Get("/api/company/letterhead", h.letterhead)
		r.Put("/api/company/letterhead", h.saveLetterhead)
		r.Get("/api/company/members", h.members)
		r.Post("/api/company/invitations", h.invite)
		r.Delete("/api/company/invitations/{id}", h.revokeInvite)
		r.Patch("/api/company/members/{id}", h.changeRole)
		r.Put("/api/company/members/{id}/platforms", h.setPlatforms)
		r.Delete("/api/company/members/{id}", h.removeMember)
		r.Get("/api/company/roles", h.roles)
		r.Put("/api/company/roles/{id}/permissions", h.setPerms)
		r.Get("/api/company/activity", h.activity)
		r.Get("/api/company/activity/facets", h.activityFacets)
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
	case errors.Is(err, ErrForbidden), errors.Is(err, auth.ErrForbidden):
		code, msg = http.StatusForbidden, "forbidden"
	case errors.Is(err, auth.ErrPlatform):
		code, msg = http.StatusForbidden, err.Error()
	case errors.Is(err, ErrSuspended):
		code, msg = http.StatusForbidden, "COMPANY_SUSPENDED"
	case errors.Is(err, ErrNotFound):
		code, msg = http.StatusNotFound, "not_found"
	case errors.Is(err, ErrConflict), IsUniqueViolation(err):
		code, msg = http.StatusConflict, "conflict"
	case errors.Is(err, ErrWebhookPending):
		code, msg = http.StatusConflict, "WEBHOOK_UNDELIVERED"
	case errors.Is(err, ErrHRManaged):
		code, msg = http.StatusConflict, err.Error()
	case errors.Is(err, ErrNoCompany):
		code, msg = http.StatusConflict, "no_company"
	case errors.Is(err, ErrPlanLimit), errors.Is(err, ErrPlanExpired):
		code, msg = http.StatusUnprocessableEntity, err.Error()
	default:
		slog.Error("company", "err", err)
	}
	write(w, code, map[string]string{"error": msg})
}

func body(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, ErrInvalid)
		return false
	}
	return true
}

func claims(r *http.Request) auth.Claims { return auth.FromContext(r.Context()) }

func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		fail(w, ErrInvalid)
	}
	return id, err == nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.List(r.Context(), claims(r).Account)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"companies": l, "active": claims(r).Company})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in CompanyInput
	if !body(w, r, &in) {
		return
	}
	c, access, err := h.svc.Create(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"company": c, "access_token": access})
}

// remove menghapus perusahaan aktif (owner saja). confirm_name harus sama persis dengan nama perusahaan.
func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ConfirmName string `json:"confirm_name"`
		Force       bool   `json:"force"`
	}
	if !body(w, r, &in) {
		return
	}
	access, err := h.svc.Delete(r.Context(), claims(r), in.ConfirmName, in.Force)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]string{"access_token": access})
}

func (h *Handler) switchCompany(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CompanyID uuid.UUID `json:"company_id"`
	}
	if !body(w, r, &in) {
		return
	}
	access, err := h.svc.auth.SwitchCompany(r.Context(), claims(r), in.CompanyID)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]string{"access_token": access})
}

func (h *Handler) accept(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !body(w, r, &in) {
		return
	}
	cid, err := h.svc.Accept(r.Context(), claims(r), in.Token)
	if err != nil {
		fail(w, err)
		return
	}
	access, err := h.svc.auth.SwitchCompany(r.Context(), claims(r), cid)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"company_id": cid, "access_token": access})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	c, steps, err := h.svc.Get(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"company": c, "onboarding": steps})
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var in CompanyInput
	if !body(w, r, &in) {
		return
	}
	c, err := h.svc.Update(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, c)
}

func (h *Handler) members(w http.ResponseWriter, r *http.Request) {
	m, inv, err := h.svc.Members(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"members": m, "invitations": inv})
}

func (h *Handler) invite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email  string    `json:"email"`
		RoleID uuid.UUID `json:"role_id"`
	}
	if !body(w, r, &in) {
		return
	}
	if err := h.svc.Invite(r.Context(), claims(r), in.Email, in.RoleID); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (h *Handler) revokeInvite(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		if err := h.svc.RevokeInvite(r.Context(), claims(r), id); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) changeRole(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		RoleID uuid.UUID `json:"role_id"`
	}
	if !ok || !body(w, r, &in) {
		return
	}
	if err := h.svc.ChangeRole(r.Context(), claims(r), id, in.RoleID); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setPlatforms(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		Platforms []string `json:"platforms"`
	}
	if !ok || !body(w, r, &in) {
		return
	}
	if err := h.svc.SetPlatforms(r.Context(), claims(r), id, in.Platforms); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) removeMember(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		if err := h.svc.RemoveMember(r.Context(), claims(r), id); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (h *Handler) roles(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Roles(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"roles": l, "tree": rbac.Tree, "actions": rbac.Actions})
}

func (h *Handler) setPerms(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		Permissions []rbac.Perm2 `json:"permissions"`
	}
	if !ok || !body(w, r, &in) {
		return
	}
	if err := h.svc.SetPermissions(r.Context(), claims(r), id, in.Permissions); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) activity(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := ActivityFilter{Q: strings.TrimSpace(q.Get("q")), User: q.Get("user"), Actions: q["action"], Entities: q["entity"]}
	f.Limit, _ = strconv.Atoi(q.Get("limit"))
	f.Before, _ = strconv.ParseInt(q.Get("before"), 10, 64)
	day := func(k string) *time.Time {
		if t, err := time.Parse("2006-01-02", q.Get(k)); err == nil {
			return &t
		}
		return nil
	}
	f.From = day("from")
	if t := day("to"); t != nil {
		e := t.AddDate(0, 0, 1)
		f.To = &e
	}
	l, err := h.svc.Activity(r.Context(), claims(r), f)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"activity": l})
}

func (h *Handler) activityFacets(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.ActivityFacets(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

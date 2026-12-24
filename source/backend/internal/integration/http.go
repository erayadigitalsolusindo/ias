package integration

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/ledger"
	"siak/internal/operator"
)

// pathParam mengembalikan parameter path yang sudah di-decode (mis. ref berisi "/").
func pathParam(r *http.Request, name string) string {
	v := chi.URLParam(r, name)
	if u, err := url.PathUnescape(v); err == nil {
		v = u
	}
	return v
}

type Handler struct {
	svc  *Service
	auth *auth.Handler
}

func NewHandler(svc *Service, a *auth.Handler) *Handler { return &Handler{svc: svc, auth: a} }

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	code, msg := ledger.ErrStatus(err)
	switch {
	case errors.Is(err, ErrInvalid):
		code, msg = http.StatusBadRequest, "invalid_input"
	case errors.Is(err, ErrNotFound):
		code, msg = http.StatusNotFound, "not_found"
	case errors.Is(err, ErrLimit):
		code, msg = http.StatusConflict, "limit_reached"
	case errors.Is(err, company.ErrInvalid), errors.Is(err, operator.ErrInvalid):
		code, msg = http.StatusBadRequest, "invalid_input"
	case errors.Is(err, company.ErrOwnerProtected):
		code, msg = http.StatusForbidden, err.Error()
	case errors.Is(err, company.ErrNotFound):
		code, msg = http.StatusNotFound, "not_found"
	case errors.Is(err, company.ErrIssuerMismatch), errors.Is(err, company.ErrHRLinked), errors.Is(err, auth.ErrIdentityTaken), errors.Is(err, auth.ErrAccountDisabled):
		code, msg = http.StatusConflict, err.Error()
	case errors.Is(err, company.ErrRoleNotFound), errors.Is(err, company.ErrPlanLimit), errors.Is(err, company.ErrPlanExpired):
		code, msg = http.StatusUnprocessableEntity, err.Error()
	}
	write(w, code, map[string]string{"error": msg})
}

func reply(w http.ResponseWriter, code int, v any, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	write(w, code, v)
}

func done(w http.ResponseWriter, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func body(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, ErrInvalid)
		return false
	}
	return true
}

func id(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	v, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		fail(w, ErrInvalid)
	}
	return v, err == nil
}

func cl(r *http.Request) auth.Claims { return auth.FromContext(r.Context()) }

func (h *Handler) Routes(r chi.Router) {
	// Pengaturan (login pengguna): kunci API, webhook, log pengiriman.
	r.Group(func(r chi.Router) {
		r.Use(h.auth.RequireAuth)
		r.Get("/api/settings/api-keys", func(w http.ResponseWriter, r *http.Request) {
			v, err := h.svc.Keys(r.Context(), cl(r))
			reply(w, 200, v, err)
		})
		r.Post("/api/settings/api-keys", func(w http.ResponseWriter, r *http.Request) {
			var in KeyInput
			if body(w, r, &in) {
				v, err := h.svc.CreateKey(r.Context(), cl(r), in)
				reply(w, 201, v, err)
			}
		})
		r.Put("/api/settings/api-keys/{id}", func(w http.ResponseWriter, r *http.Request) {
			var in KeyInput
			if k, ok := id(w, r); ok && body(w, r, &in) {
				done(w, h.svc.UpdateKey(r.Context(), cl(r), k, in))
			}
		})
		r.Delete("/api/settings/api-keys/{id}", func(w http.ResponseWriter, r *http.Request) {
			if k, ok := id(w, r); ok {
				done(w, h.svc.RevokeKey(r.Context(), cl(r), k))
			}
		})
		r.Get("/api/settings/webhooks", func(w http.ResponseWriter, r *http.Request) {
			v, err := h.svc.Endpoints(r.Context(), cl(r))
			reply(w, 200, v, err)
		})
		r.Post("/api/settings/webhooks", func(w http.ResponseWriter, r *http.Request) {
			var in EndpointInput
			if body(w, r, &in) {
				v, err := h.svc.CreateEndpoint(r.Context(), cl(r), in)
				reply(w, 201, v, err)
			}
		})
		r.Put("/api/settings/webhooks/{id}", func(w http.ResponseWriter, r *http.Request) {
			var in EndpointInput
			if k, ok := id(w, r); ok && body(w, r, &in) {
				done(w, h.svc.UpdateEndpoint(r.Context(), cl(r), k, in))
			}
		})
		r.Delete("/api/settings/webhooks/{id}", func(w http.ResponseWriter, r *http.Request) {
			if k, ok := id(w, r); ok {
				done(w, h.svc.DeleteEndpoint(r.Context(), cl(r), k))
			}
		})
		r.Post("/api/settings/webhooks/{id}/test", func(w http.ResponseWriter, r *http.Request) {
			if k, ok := id(w, r); ok {
				done(w, h.svc.TestEndpoint(r.Context(), cl(r), k))
			}
		})
		r.Get("/api/settings/webhook-deliveries", func(w http.ResponseWriter, r *http.Request) {
			v, err := h.svc.Deliveries(r.Context(), cl(r))
			reply(w, 200, v, err)
		})
	})

	h.public(r)
}

// public: API publik (kunci API + HMAC), bukan login pengguna.
func (h *Handler) public(r chi.Router) {
	ledger.NewHandler(h.svc.led, nil).APIRoutes(r, h.svc.RequireKey)
	r.With(h.svc.RequireKey("master:read")).Get("/api/v1/company", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.svc.KeyCompany(r.Context(), fromCtx(r.Context()).Company)
		reply(w, 200, v, err)
	})
	r.With(h.svc.RequireKey("journal:write")).Post("/api/v1/journals", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.ExtJournalInput
		if !body(w, r, &in) {
			return
		}
		k := fromCtx(r.Context())
		j, created, err := h.svc.led.ExternalJournal(r.Context(), k.Company, k.Key, in)
		code := http.StatusOK // sudah pernah masuk: kirim ulang aman
		if created {
			code = http.StatusCreated
		}
		reply(w, code, j, err)
	})
	r.With(h.svc.RequireKey("journal:write")).Put("/api/v1/journals/{source}/{ref}", func(w http.ResponseWriter, r *http.Request) {
		var in ledger.ExtJournalUpdate
		if !body(w, r, &in) {
			return
		}
		k := fromCtx(r.Context())
		j, err := h.svc.led.UpdateExternalJournal(r.Context(), k.Company, k.Key, pathParam(r, "source"), pathParam(r, "ref"), in)
		reply(w, 200, j, err)
	})
	r.With(h.svc.RequireKey("journal:write")).Delete("/api/v1/journals/{source}/{ref}", func(w http.ResponseWriter, r *http.Request) {
		k := fromCtx(r.Context())
		done(w, h.svc.led.DeleteExternalJournal(r.Context(), k.Company, k.Key, pathParam(r, "source"), pathParam(r, "ref")))
	})
	// Bukan kunci API perusahaan: ditandatangani HR dengan SSO_CLIENT_SECRET, karena perusahaannya bisa belum ada.
	r.With(h.svc.requireHR).Put("/api/v1/hr/companies/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in company.APICompanyInput
		if hrID, ok := id(w, r); ok && body(w, r, &in) {
			v, err := h.svc.PutHRCompany(r.Context(), hrID, in)
			reply(w, 200, v, err)
		}
	})
	// Whitelabel satu instalasi, disimpan di HR lalu dikirim ke sini. Badannya bisa lebih dari 1 MB (gambar), jadi tidak lewat body().
	r.With(h.svc.requireHR).Put("/api/v1/hr/brand", func(w http.ResponseWriter, r *http.Request) {
		var in operator.BrandInput
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			fail(w, ErrInvalid)
			return
		}
		done(w, operator.New(h.svc.pool).SaveBrand(r.Context(), uuid.Nil, in))
	})
	r.With(h.svc.RequireKey("members:write")).Get("/api/v1/roles", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.svc.co.APIRoles(r.Context(), fromCtx(r.Context()).Company)
		reply(w, 200, v, err)
	})
	r.With(h.svc.RequireKey("roles:write")).Get("/api/v1/role-permissions", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.svc.co.APIRolePerms(r.Context(), fromCtx(r.Context()).Company)
		reply(w, 200, v, err)
	})
	r.With(h.svc.RequireKey("roles:write")).Put("/api/v1/role-permissions/{key}", func(w http.ResponseWriter, r *http.Request) {
		var in company.APIPermissionsInput
		if !body(w, r, &in) {
			return
		}
		k := fromCtx(r.Context())
		done(w, h.svc.co.SetAPIRolePerms(r.Context(), k.Company, k.Key, pathParam(r, "key"), in.Permissions))
	})
	r.With(h.svc.RequireKey("members:write")).Put("/api/v1/members/{sub}", func(w http.ResponseWriter, r *http.Request) {
		var in company.APIMemberInput
		if !body(w, r, &in) {
			return
		}
		k := fromCtx(r.Context())
		v, err := h.svc.co.PutAPIMember(r.Context(), k.Company, k.Key, pathParam(r, "sub"), in)
		reply(w, 200, v, err)
	})
	r.With(h.svc.RequireKey("members:write")).Delete("/api/v1/members/{sub}", func(w http.ResponseWriter, r *http.Request) {
		k := fromCtx(r.Context())
		done(w, h.svc.co.RemoveAPIMember(r.Context(), k.Company, k.Key, pathParam(r, "sub"), r.URL.Query().Get("issuer")))
	})
	r.With(h.svc.RequireKey("members:write")).Post("/api/v1/members/{sub}/logout", func(w http.ResponseWriter, r *http.Request) {
		var in company.APILogoutInput
		if !body(w, r, &in) {
			return
		}
		k := fromCtx(r.Context())
		done(w, h.svc.co.LogoutAPIMember(r.Context(), k.Company, k.Key, pathParam(r, "sub"), in))
	})
	r.With(h.svc.RequireKey("journal:read")).Get("/api/v1/journals/{source}/{ref}", func(w http.ResponseWriter, r *http.Request) {
		j, err := h.svc.led.ExternalJournalStatus(r.Context(), fromCtx(r.Context()).Company, pathParam(r, "source"), pathParam(r, "ref"))
		reply(w, 200, j, err)
	})
}

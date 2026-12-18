// Package httpx builds the HTTP router and shared middleware.
package httpx

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"siak/internal/rbac"
)

// Pinger is satisfied by *pgxpool.Pool.
type Pinger interface{ Ping(context.Context) error }

func NewRouter(db Pinger, mounts ...func(chi.Router)) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer)
	// Jalur permintaan dibawa di konteks agar izin dicek per submenu (rbac.Candidates), begitu juga perangkatnya (company_members.platforms).
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(rbac.WithPlatform(rbac.WithPath(req.Context(), req.URL.Path), req.UserAgent())))
		})
	})
	r.Get("/healthz", func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), 2*time.Second)
		defer cancel()
		status, body := http.StatusOK, map[string]string{"status": "ok"}
		if err := db.Ping(ctx); err != nil {
			status, body = http.StatusServiceUnavailable, map[string]string{"status": "db_unavailable"}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	})
	for _, m := range mounts {
		m(r)
	}
	return r
}

// Ready mounts /readyz: 200 only when every check passes. The body never names the failing dependency
// (public endpoint); the cause goes to the log.
func Ready(checks map[string]func(context.Context) error) func(chi.Router) {
	return func(r chi.Router) {
		r.Get("/readyz", func(w http.ResponseWriter, req *http.Request) {
			ctx, cancel := context.WithTimeout(req.Context(), 3*time.Second)
			defer cancel()
			status, body := http.StatusOK, map[string]string{"status": "ready"}
			for name, check := range checks {
				if err := check(ctx); err != nil {
					slog.Error("readyz", "check", name, "err", err)
					status, body = http.StatusServiceUnavailable, map[string]string{"status": "not_ready"}
				}
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(body)
		})
	}
}

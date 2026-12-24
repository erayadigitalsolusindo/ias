// Package operator: panel operator platform. Operator = akun platform (bukan anggota perusahaan).
// Panel hanya menampilkan metadata dan hitungan; isi pembukuan tidak dibaca dan RLS tidak dilonggarkan:
// hitungan per perusahaan diambil lewat db.WithCompany, satu transaksi tiap perusahaan.
package operator

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"siak/internal/auth"
	"siak/internal/db"
	"siak/internal/ledger"
)

type ledgerMoney = ledger.Money

// isUnique reports a duplicate-key error (plan key).
func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

var (
	ErrForbidden = errors.New("forbidden")
	ErrNotFound  = errors.New("not_found")
	ErrInvalid   = errors.New("invalid_input")
	ErrConflict  = errors.New("conflict")
	ErrHRManaged = errors.New("managed_by_hr") // whitelabel diubah di Eraya HR
)

// Money = sen (int64), sama dengan ledger.Money: harga paket memakai bentuk JSON desimal yang sama.
type Money = ledgerMoney

const maxCompanies = 500

type Service struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// IsOperator: akses ke seluruh instalasi (super atau platform); pengelola organisasi tidak termasuk.
func (s *Service) IsOperator(ctx context.Context, account uuid.UUID) (ok bool, err error) {
	level, _, err := auth.OperatorAccess(ctx, s.pool, account)
	return level == "super" || level == "platform", err
}

type CompanyRow struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	Organization string     `json:"organization"`
	CreatedAt    time.Time  `json:"created_at"`
	Members      int        `json:"members"`
	Journals     int        `json:"journals"`
	LastActivity *time.Time `json:"last_activity"`
	SuspendedAt  *time.Time `json:"suspended_at"`
}

// Companies: org nil = semua organisasi.
func (s *Service) Companies(ctx context.Context, org *uuid.UUID) ([]CompanyRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT c.id, c.name, o.name, c.created_at, c.suspended_at,
		(SELECT count(*) FROM company_members m WHERE m.company_id = c.id)
		FROM companies c JOIN organizations o ON o.id = c.organization_id
		WHERE $2::uuid IS NULL OR c.organization_id = $2 ORDER BY c.created_at DESC LIMIT $1`, maxCompanies, org)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (c CompanyRow, err error) {
		err = r.Scan(&c.ID, &c.Name, &c.Organization, &c.CreatedAt, &c.SuspendedAt, &c.Members)
		return
	})
	if err != nil {
		return nil, err
	}
	for i := range out {
		c := &out[i]
		if err := db.WithCompany(ctx, s.pool, c.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM journals), (SELECT max(at) FROM activity_log)`).Scan(&c.Journals, &c.LastActivity)
		}); err != nil {
			return nil, err
		}
	}
	if out == nil {
		out = []CompanyRow{}
	}
	return out, nil
}

// SetSuspended suspends or reactivates a company; the audit row is written in the same transaction.
// org terisi = pengelola organisasi: hanya perusahaan di organisasinya, dan tidak bisa membuka penangguhan oleh platform.
func (s *Service) SetSuspended(ctx context.Context, op uuid.UUID, org *uuid.UUID, company uuid.UUID, suspend bool, reason string) error {
	reason = strings.TrimSpace(reason)
	if suspend && (reason == "" || len(reason) > 500) {
		return ErrInvalid
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var byPlatform bool
	err = tx.QueryRow(ctx, `SELECT suspended_at IS NOT NULL AND NOT suspended_by_org FROM companies
		WHERE id = $1 AND ($2::uuid IS NULL OR organization_id = $2) FOR UPDATE`, company, org).Scan(&byPlatform)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if org != nil && byPlatform {
		return ErrForbidden
	}
	if _, err = tx.Exec(ctx, `UPDATE companies SET suspended_at = CASE WHEN $2 THEN COALESCE(suspended_at, now()) END, suspended_by_org = $3 WHERE id = $1`,
		company, suspend, suspend && org != nil); err != nil {
		return err
	}
	action := "company.activate"
	if suspend {
		action = "company.suspend"
	}
	if _, err = tx.Exec(ctx, `INSERT INTO operator_audit (account_id, action, target, detail) VALUES ($1,$2,$3,$4)`,
		op, action, company.String(), mustJSON(map[string]any{"reason": reason})); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func authAccount(r *http.Request) uuid.UUID { return auth.AccountID(r.Context()) }

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

// ---- Paket langganan (W9) ----

type PlanRow struct {
	ID           uuid.UUID `json:"id"`
	Key          string    `json:"key"`
	Name         string    `json:"name"`
	Price        Money     `json:"price"`
	PeriodMonths int       `json:"period_months"`
	MaxCompanies int       `json:"max_companies"`
	MaxUsers     int       `json:"max_users"`
	Features     []string  `json:"features"`
	Active       bool      `json:"active"`
	Sort         int       `json:"sort"`
	Subscribers  int       `json:"subscribers"`
}

type PlanInput struct {
	ID           *uuid.UUID `json:"id"`
	Key          string     `json:"key"`
	Name         string     `json:"name"`
	Price        Money      `json:"price"`
	PeriodMonths int        `json:"period_months"`
	MaxCompanies int        `json:"max_companies"`
	MaxUsers     int        `json:"max_users"`
	Features     []string   `json:"features"`
	Active       *bool      `json:"active"`
	Sort         int        `json:"sort"`
}

var planKeyRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,19}$`)

func (in *PlanInput) normalize() error {
	in.Key, in.Name = strings.TrimSpace(strings.ToLower(in.Key)), strings.TrimSpace(in.Name)
	if !planKeyRe.MatchString(in.Key) || in.Name == "" || len(in.Name) > 100 {
		return ErrInvalid
	}
	if in.Price < 0 || in.PeriodMonths < 1 || in.PeriodMonths > 120 || in.MaxCompanies < 0 || in.MaxUsers < 0 {
		return ErrInvalid
	}
	if len(in.Features) > 20 {
		return ErrInvalid
	}
	out := make([]string, 0, len(in.Features))
	for _, f := range in.Features {
		f = strings.TrimSpace(f)
		if f == "" || len(f) > 60 {
			return ErrInvalid
		}
		out = append(out, f)
	}
	in.Features = out
	return nil
}

func (s *Service) Plans(ctx context.Context) (out []PlanRow, err error) {
	rows, err := s.pool.Query(ctx, `SELECT p.id, p.key, p.name, (p.price*100)::bigint, p.period_months, p.max_companies, p.max_users,
		p.features, p.active, p.sort, (SELECT count(*) FROM subscriptions s WHERE s.plan_id = p.id)
		FROM plans p ORDER BY p.sort, p.name`)
	if err != nil {
		return nil, err
	}
	out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (p PlanRow, err error) {
		err = r.Scan(&p.ID, &p.Key, &p.Name, &p.Price, &p.PeriodMonths, &p.MaxCompanies, &p.MaxUsers, &p.Features, &p.Active, &p.Sort, &p.Subscribers)
		if p.Features == nil {
			p.Features = []string{}
		}
		return
	})
	if out == nil {
		out = []PlanRow{}
	}
	return out, err
}

// SavePlan creates or updates a plan; the audit row is written in the same transaction.
func (s *Service) SavePlan(ctx context.Context, op uuid.UUID, in PlanInput) (id uuid.UUID, err error) {
	if err = in.normalize(); err != nil {
		return uuid.Nil, err
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	features, _ := json.Marshal(in.Features)
	action := "plan.update"
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if in.ID == nil {
		action = "plan.create"
		err = tx.QueryRow(ctx, `INSERT INTO plans (key, name, price, period_months, max_companies, max_users, features, active, sort)
			VALUES ($1,$2,$3::numeric,$4,$5,$6,$7,$8,$9) RETURNING id`,
			in.Key, in.Name, in.Price.String(), in.PeriodMonths, in.MaxCompanies, in.MaxUsers, features, active, in.Sort).Scan(&id)
	} else {
		id = *in.ID
		var tag pgconn.CommandTag
		tag, err = tx.Exec(ctx, `UPDATE plans SET key=$2, name=$3, price=$4::numeric, period_months=$5, max_companies=$6,
			max_users=$7, features=$8, active=$9, sort=$10 WHERE id=$1`,
			id, in.Key, in.Name, in.Price.String(), in.PeriodMonths, in.MaxCompanies, in.MaxUsers, features, active, in.Sort)
		if err == nil && tag.RowsAffected() == 0 {
			return uuid.Nil, ErrNotFound
		}
	}
	if err != nil {
		if isUnique(err) {
			return uuid.Nil, ErrConflict
		}
		return uuid.Nil, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO operator_audit (account_id, action, target, detail) VALUES ($1,$2,$3,$4)`,
		op, action, in.Key, mustJSON(map[string]any{"name": in.Name, "price": in.Price.String(), "active": active})); err != nil {
		return uuid.Nil, err
	}
	return id, tx.Commit(ctx)
}

type TenantRow struct {
	OrganizationID uuid.UUID  `json:"organization_id"`
	Name           string     `json:"name"`
	CreatedAt      time.Time  `json:"created_at"`
	Companies      int        `json:"companies"`
	Members        int        `json:"members"`
	PlanName       *string    `json:"plan_name"`
	Status         *string    `json:"status"`
	TrialEndsAt    *time.Time `json:"trial_ends_at"`
	PeriodEnd      *string    `json:"period_end"`
}

// Tenants lists organizations with their subscription and usage counts (metadata only).
func (s *Service) Tenants(ctx context.Context, org *uuid.UUID) (out []TenantRow, err error) {
	rows, err := s.pool.Query(ctx, `SELECT o.id, o.name, o.created_at,
		(SELECT count(*) FROM companies c WHERE c.organization_id = o.id),
		(SELECT count(*) FROM memberships m WHERE m.organization_id = o.id),
		p.name, s.status, s.trial_ends_at, to_char(s.period_end,'YYYY-MM-DD')
		FROM organizations o
		LEFT JOIN subscriptions s ON s.organization_id = o.id
		LEFT JOIN plans p ON p.id = s.plan_id
		WHERE $2::uuid IS NULL OR o.id = $2 ORDER BY o.created_at DESC LIMIT $1`, maxCompanies, org)
	if err != nil {
		return nil, err
	}
	out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[TenantRow])
	if out == nil {
		out = []TenantRow{}
	}
	return out, err
}

type AuditRow struct {
	ID      int64           `json:"id"`
	Account *string         `json:"account"`
	Action  string          `json:"action"`
	Target  string          `json:"target"`
	Detail  json.RawMessage `json:"detail"`
	At      time.Time       `json:"at"`
}

// Audit: pengelola organisasi hanya melihat tindakan atas perusahaan di organisasinya.
func (s *Service) Audit(ctx context.Context, org *uuid.UUID, limit int) (out []AuditRow, err error) {
	if limit < 1 || limit > 200 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `SELECT l.id, a.email, l.action, l.target, l.detail, l.at FROM operator_audit l
		LEFT JOIN accounts a ON a.id = l.account_id
		WHERE $2::uuid IS NULL OR l.target IN (SELECT id::text FROM companies WHERE organization_id = $2) ORDER BY l.id DESC LIMIT $1`, limit, org)
	if err != nil {
		return nil, err
	}
	out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[AuditRow])
	if out == nil {
		out = []AuditRow{}
	}
	return out, err
}

// ---- HTTP ----

type Handler struct {
	svc  *Service
	auth *auth.Handler
	hr   bool // whitelabel diatur di Eraya HR
}

func NewHandler(svc *Service, a *auth.Handler) *Handler { return &Handler{svc: svc, auth: a} }

// EnableHR: whitelabel hanya diubah lewat Eraya HR (PUT /api/v1/hr/brand di paket integration).
func (h *Handler) EnableHR() { h.hr = true }

func (h *Handler) Routes(r chi.Router) {
	r.Get("/api/brand", h.brand)
	r.Get("/api/brand/logo", func(w http.ResponseWriter, r *http.Request) { h.brandImage(w, r, "logo") })
	r.Get("/api/brand/favicon", func(w http.ResponseWriter, r *http.Request) { h.brandImage(w, r, "favicon") })
	r.Get("/api/brand/login-bg", func(w http.ResponseWriter, r *http.Request) { h.brandImage(w, r, "login_bg") })
	r.Route("/api/operator", func(r chi.Router) {
		r.Use(h.auth.RequireAuth, h.requireAccess)
		r.Get("/companies", h.companies)
		r.Post("/companies/{id}/suspend", func(w http.ResponseWriter, r *http.Request) { h.suspend(w, r, true) })
		r.Post("/companies/{id}/activate", func(w http.ResponseWriter, r *http.Request) { h.suspend(w, r, false) })
		r.Get("/tenants", h.tenants)
		r.Get("/audit", h.audit)
		r.Group(func(r chi.Router) { // seluruh instalasi: pengelola organisasi ditolak
			r.Use(requireWhole)
			r.Get("/me", func(w http.ResponseWriter, _ *http.Request) { write(w, 200, map[string]bool{"operator": true}) })
			r.Get("/plans", h.plans)
			r.Post("/plans", h.savePlan)
			r.Put("/plans/{id}", h.savePlan)
			r.Put("/brand", h.saveBrand)
			r.Get("/tax", h.taxRows)
			r.Post("/tax/{table}/{id}/verification", h.taxVerify)
			r.Get("/access", h.accessList)
			r.Post("/access", h.grantAccess)
			r.Delete("/access/{id}", h.revokeAccess)
		})
	})
}

type accessKey struct{}

type access struct {
	level string
	org   *uuid.UUID // nil = seluruh instalasi
}

func accessOf(r *http.Request) access { a, _ := r.Context().Value(accessKey{}).(access); return a }

func requireWhole(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if l := accessOf(r).level; l != "super" && l != "platform" {
			write(w, 403, map[string]string{"error": "forbidden"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireAccess must run after RequireAuth. The role is checked in the DB on every request (revocation is immediate).
func (h *Handler) requireAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		level, org, err := auth.OperatorAccess(r.Context(), h.svc.pool, auth.AccountID(r.Context()))
		if err != nil {
			slog.Error("operator", "err", err)
			write(w, 500, map[string]string{"error": "server_error"})
			return
		}
		if level == "" {
			write(w, 403, map[string]string{"error": "forbidden"})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), accessKey{}, access{level, org})))
	})
}

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (h *Handler) companies(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Companies(r.Context(), accessOf(r).org)
	if err != nil {
		slog.Error("operator", "err", err)
		write(w, 500, map[string]string{"error": "server_error"})
		return
	}
	write(w, 200, map[string]any{"companies": l})
}

func (h *Handler) plans(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Plans(r.Context())
	if err != nil {
		slog.Error("operator", "err", err)
		write(w, 500, map[string]string{"error": "server_error"})
		return
	}
	write(w, 200, map[string]any{"plans": l})
}

func (h *Handler) savePlan(w http.ResponseWriter, r *http.Request) {
	var in PlanInput
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in)
	if id := chi.URLParam(r, "id"); id != "" {
		var pid uuid.UUID
		if pid, err = uuid.Parse(id); err == nil {
			in.ID = &pid
		}
	}
	if err != nil {
		h.planErr(w, ErrInvalid)
		return
	}
	id, err := h.svc.SavePlan(r.Context(), auth.AccountID(r.Context()), in)
	if err != nil {
		h.planErr(w, err)
		return
	}
	write(w, 200, map[string]any{"id": id})
}

func (h *Handler) planErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		write(w, 404, map[string]string{"error": "not_found"})
	case errors.Is(err, ErrInvalid):
		write(w, 400, map[string]string{"error": "invalid_input"})
	case errors.Is(err, ErrForbidden):
		write(w, 403, map[string]string{"error": "forbidden"})
	case errors.Is(err, ErrNoAccount):
		write(w, 422, map[string]string{"error": "ACCOUNT_NOT_REGISTERED"})
	case errors.Is(err, ErrNotMember):
		write(w, 422, map[string]string{"error": "NOT_IN_ORGANIZATION"})
	case errors.Is(err, ErrConflict):
		write(w, 409, map[string]string{"error": "conflict"})
	case errors.Is(err, ErrHRManaged):
		write(w, 409, map[string]string{"error": "BRAND_MANAGED_BY_HR"})
	default:
		slog.Error("operator", "err", err)
		write(w, 500, map[string]string{"error": "server_error"})
	}
}

func (h *Handler) tenants(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Tenants(r.Context(), accessOf(r).org)
	if err != nil {
		slog.Error("operator", "err", err)
		write(w, 500, map[string]string{"error": "server_error"})
		return
	}
	write(w, 200, map[string]any{"tenants": l})
}

func (h *Handler) audit(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Audit(r.Context(), accessOf(r).org, 200)
	if err != nil {
		slog.Error("operator", "err", err)
		write(w, 500, map[string]string{"error": "server_error"})
		return
	}
	write(w, 200, map[string]any{"audit": l})
}

func (h *Handler) suspend(w http.ResponseWriter, r *http.Request, suspend bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	var in struct {
		Reason string `json:"reason"`
	}
	if err != nil || suspend && json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in) != nil {
		err = ErrInvalid
	} else {
		err = h.svc.SetSuspended(r.Context(), auth.AccountID(r.Context()), accessOf(r).org, id, suspend, in.Reason)
	}
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrNotFound):
		write(w, 404, map[string]string{"error": "not_found"})
	case errors.Is(err, ErrForbidden):
		write(w, 403, map[string]string{"error": "forbidden"})
	case errors.Is(err, ErrInvalid):
		write(w, 400, map[string]string{"error": "invalid_input"})
	default:
		slog.Error("operator", "err", err)
		write(w, 500, map[string]string{"error": "server_error"})
	}
}

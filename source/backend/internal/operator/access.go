package operator

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Akses platform: super mengangkat dan mencabut platform maupun org; platform hanya org. Super user hanya dibuat lewat SQL pemilik (dijaga RLS).

var (
	ErrNoAccount = errors.New("ACCOUNT_NOT_REGISTERED")
	ErrNotMember = errors.New("NOT_IN_ORGANIZATION")
)

type AccessRow struct {
	AccountID    uuid.UUID `json:"account_id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	Level        string    `json:"level"` // super | platform | org
	Organization *string   `json:"organization"`
	CreatedAt    time.Time `json:"created_at"`
}

type AccessInput struct {
	Email          string     `json:"email"`
	Level          string     `json:"level"`           // platform | org
	OrganizationID *uuid.UUID `json:"organization_id"` // wajib untuk org, harus kosong untuk platform
}

// canManage: siapa boleh mengangkat atau mencabut tingkat target.
func canManage(actor, target string) bool {
	return target == "org" && (actor == "super" || actor == "platform") || target == "platform" && actor == "super"
}

func (s *Service) AccessList(ctx context.Context) ([]AccessRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT a.id, a.email, a.name, p.level, o.name, p.created_at FROM platform_operators p
		JOIN accounts a ON a.id = p.account_id LEFT JOIN organizations o ON o.id = p.organization_id
		ORDER BY array_position(ARRAY['super','platform','org'], p.level), lower(a.email)`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[AccessRow])
	if out == nil {
		out = []AccessRow{}
	}
	return out, err
}

func (s *Service) GrantAccess(ctx context.Context, op uuid.UUID, actor string, in AccessInput) error {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if in.Email == "" || in.Level != "platform" && in.Level != "org" || (in.Level == "org") != (in.OrganizationID != nil) {
		return ErrInvalid
	}
	if !canManage(actor, in.Level) {
		return ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var target uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id FROM accounts WHERE lower(email) = $1 AND status = 'active' AND email_verified_at IS NOT NULL`, in.Email).Scan(&target)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoAccount
	} else if err != nil {
		return err
	}
	if in.OrganizationID != nil {
		var member bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM memberships WHERE organization_id = $1 AND account_id = $2)
			OR EXISTS (SELECT 1 FROM company_members m JOIN companies c ON c.id = m.company_id WHERE c.organization_id = $1 AND m.account_id = $2)`,
			*in.OrganizationID, target).Scan(&member); err != nil {
			return err
		}
		if !member {
			return ErrNotMember
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO platform_operators (account_id, level, organization_id) VALUES ($1,$2,$3)`, target, in.Level, in.OrganizationID); err != nil {
		if isUnique(err) {
			return ErrConflict
		}
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO operator_audit (account_id, action, target, detail) VALUES ($1,'access.grant',$2,$3)`,
		op, in.Email, mustJSON(map[string]any{"level": in.Level, "organization_id": in.OrganizationID})); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) RevokeAccess(ctx context.Context, op uuid.UUID, actor string, target uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var level, email string
	err = tx.QueryRow(ctx, `SELECT p.level, a.email FROM platform_operators p JOIN accounts a ON a.id = p.account_id WHERE p.account_id = $1`, target).Scan(&level, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if !canManage(actor, level) {
		return ErrForbidden
	}
	tag, err := tx.Exec(ctx, `DELETE FROM platform_operators WHERE account_id = $1 AND level = $2`, target, level)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 { // tingkatnya baru saja berubah
		return ErrConflict
	}
	if _, err = tx.Exec(ctx, `INSERT INTO operator_audit (account_id, action, target, detail) VALUES ($1,'access.revoke',$2,$3)`,
		op, email, mustJSON(map[string]any{"level": level})); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (h *Handler) accessList(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.AccessList(r.Context())
	if err != nil {
		h.planErr(w, err)
		return
	}
	write(w, 200, map[string]any{"access": l})
}

func (h *Handler) grantAccess(w http.ResponseWriter, r *http.Request) {
	var in AccessInput
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in) != nil {
		h.planErr(w, ErrInvalid)
		return
	}
	if err := h.svc.GrantAccess(r.Context(), authAccount(r), accessOf(r).level, in); err != nil {
		h.planErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) revokeAccess(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.planErr(w, ErrInvalid)
		return
	}
	if err := h.svc.RevokeAccess(r.Context(), authAccount(r), accessOf(r).level, id); err != nil {
		h.planErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

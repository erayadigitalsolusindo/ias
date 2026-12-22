package company

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/brand"
	"siak/internal/db"
)

// Akses dukungan: super user masuk ke perusahaan klien tanpa kata sandi klien, sebagai admin sementara.
// Alasan wajib; tercatat di log perusahaan dan audit operator; pemilik diberi tahu lewat email dan pita di aplikasi.
const supportTTL = 2 * time.Hour

type SupportInput struct {
	CompanyID uuid.UUID `json:"company_id"`
	Reason    string    `json:"reason"`
}

// EnterSupport mengembalikan token akses dengan perusahaan itu sebagai perusahaan aktif. Masuk lagi = waktu diperpanjang dan dicatat lagi.
func (s *Service) EnterSupport(ctx context.Context, cl auth.Claims, in SupportInput) (string, error) {
	level, _, err := auth.OperatorAccess(ctx, s.pool, cl.Account)
	if err != nil {
		return "", err
	}
	if level != "super" {
		return "", ErrForbidden
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.CompanyID == uuid.Nil || in.Reason == "" || len(in.Reason) > 500 {
		return "", ErrInvalid
	}
	until := time.Now().Add(supportTTL)
	var name, who string
	var owners []string
	err = db.WithCompany(ctx, s.pool, in.CompanyID, func(tx pgx.Tx) error {
		var suspended bool
		err := tx.QueryRow(ctx, `SELECT c.name, c.suspended_at IS NOT NULL, a.email FROM companies c, accounts a WHERE c.id = $1 AND a.id = $2`, in.CompanyID, cl.Account).Scan(&name, &suspended, &who)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if suspended {
			return ErrSuspended
		}
		if _, err = tx.Exec(ctx, `SELECT purge_support($1)`, cl.Account); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id, support_until)
			SELECT $1, $2, id, $3 FROM roles WHERE company_id = $1 AND key = 'admin'
			ON CONFLICT (company_id, account_id) DO UPDATE SET support_until = EXCLUDED.support_until WHERE company_members.support_until IS NOT NULL`,
			in.CompanyID, cl.Account, until)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 { // sudah anggota biasa: cukup pindah perusahaan
			return nil
		}
		rows, err := tx.Query(ctx, `SELECT a.email FROM company_members m JOIN roles r ON r.id = m.role_id JOIN accounts a ON a.id = m.account_id
			WHERE m.company_id = $1 AND r.key = 'owner' AND m.support_until IS NULL`, in.CompanyID)
		if err != nil {
			return err
		}
		if owners, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO operator_audit (account_id, action, target, detail) VALUES ($1,'support.enter',$2,jsonb_build_object('reason',$3::text))`,
			cl.Account, in.CompanyID.String(), in.Reason); err != nil {
			return err
		}
		return activity.Log(ctx, tx, in.CompanyID, cl.Account, "support.enter", "support", cl.Account.String(), map[string]any{"reason": in.Reason, "until": until.UTC().Format(time.RFC3339)})
	})
	if err != nil {
		return "", err
	}
	if len(owners) > 0 {
		app := brand.Name(ctx, s.pool)
		body := fmt.Sprintf("Tim dukungan %s (%s) masuk ke perusahaan %q.\n\nAlasan: %s\nBerlaku sampai: %s WIB\n\nPerubahan yang dibuat tercatat di Pengaturan > Log Aktivitas. Untuk menghentikan akses ini lebih awal, buka Pengaturan > Anggota lalu keluarkan akun tersebut.\n",
			app, who, name, in.Reason, until.In(time.FixedZone("WIB", 7*3600)).Format("02-01-2006 15:04"))
		for _, to := range owners {
			if err := s.mail.Send(ctx, to, "Akses dukungan "+app, body); err != nil {
				slog.Error("send support notice", "err", err) // setelah commit; pita di aplikasi dan log tetap ada
			}
		}
	}
	return s.auth.SwitchCompany(ctx, cl, in.CompanyID)
}

// LeaveSupport mengakhiri akses dukungan di perusahaan aktif. Token berikutnya jatuh ke perusahaan sendiri (auth.Refresh).
func (s *Service) LeaveSupport(ctx context.Context, cl auth.Claims) error {
	if cl.Company == uuid.Nil {
		return ErrNoCompany
	}
	return db.WithCompany(ctx, s.pool, cl.Company, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM company_members WHERE company_id = $1 AND account_id = $2 AND support_until IS NOT NULL`, cl.Company, cl.Account)
		if err != nil || tag.RowsAffected() == 0 { // sudah lewat waktu atau dikeluarkan klien
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "support.leave", "support", cl.Account.String(), map[string]any{})
	})
}

type SupportNotice struct {
	ID     int64     `json:"id"`
	Email  string    `json:"email"`
	Name   string    `json:"name"`
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
	Until  time.Time `json:"until"`
	Active bool      `json:"active"`
}

// SupportNotice: akses dukungan terakhir dalam 7 hari, untuk semua anggota (bukan hanya yang boleh membuka log); nil bila tidak ada.
func (s *Service) SupportNotice(ctx context.Context, cl auth.Claims) (out *SupportNotice, err error) {
	err = s.Do(ctx, cl, "company", "view", func(tx pgx.Tx) error {
		var n SupportNotice
		err := tx.QueryRow(ctx, `SELECT l.id, a.email, a.name, l.detail->>'reason', l.at, (l.detail->>'until')::timestamptz,
			EXISTS (SELECT 1 FROM company_members m WHERE m.company_id = l.company_id AND m.account_id = l.account_id AND m.support_until IS NOT NULL)
			FROM activity_log l JOIN accounts a ON a.id = l.account_id
			WHERE l.company_id = $1 AND l.action = 'support.enter' AND l.at > now() - interval '7 days' ORDER BY l.id DESC LIMIT 1`, cl.Company).
			Scan(&n.ID, &n.Email, &n.Name, &n.Reason, &n.At, &n.Until, &n.Active)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		out = &n
		return err
	})
	return
}

func (h *Handler) enterSupport(w http.ResponseWriter, r *http.Request) {
	var in SupportInput
	if !body(w, r, &in) {
		return
	}
	access, err := h.svc.EnterSupport(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]string{"access_token": access})
}

func (h *Handler) leaveSupport(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.LeaveSupport(r.Context(), claims(r)); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) supportNotice(w http.ResponseWriter, r *http.Request) {
	n, err := h.svc.SupportNotice(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"notice": n})
}

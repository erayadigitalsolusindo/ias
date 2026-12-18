package company

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/db"
	"siak/internal/rbac"
)

// ErrWebhookPending: peristiwa company.deleted belum diterima semua endpoint webhook; ulangi dengan force untuk tetap menghapus.
var ErrWebhookPending = errors.New("WEBHOOK_UNDELIVERED")

// webhookWait: batas menunggu worker mengirim company.deleted sebelum perusahaan dihapus (variabel supaya uji bisa memendekkannya).
var webhookWait = 20 * time.Second

// Delete menghapus perusahaan aktif beserta SELURUH datanya (hanya owner perusahaan; kunci API ditolak). Perusahaan lain,
// organisasi, dan akun tidak tersentuh. Webhook company.deleted dikirim lebih dulu lewat outbox biasa, karena outbox ikut
// terhapus bersama perusahaan. Mengembalikan access token untuk perusahaan lain milik akun ("" bila tak ada lagi).
// shortcut: log+outbox dan penghapusan beda transaksi; bila penghapusan gagal, webhook sudah terkirim. Cukup untuk satu DELETE berantai.
func (s *Service) Delete(ctx context.Context, cl auth.Claims, confirmName string, force bool) (string, error) {
	if cl.Company == uuid.Nil {
		return "", ErrNoCompany
	}
	if cl.Scopes != "" {
		return "", ErrForbidden
	}
	err := db.WithCompany(ctx, s.pool, cl.Company, func(tx pgx.Tx) error {
		var name, code, role string
		err := tx.QueryRow(ctx, `SELECT c.name, c.code, r.key FROM companies c
			JOIN company_members m ON m.company_id = c.id AND m.account_id = $2 JOIN roles r ON r.id = m.role_id
			WHERE c.id = $1 AND ($3::text = '' OR $3 = ANY(m.platforms))`, cl.Company, cl.Account, rbac.PlatformCtx(ctx)).Scan(&name, &code, &role)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && role != "owner" {
			return ErrForbidden
		} else if err != nil {
			return err
		}
		if strings.TrimSpace(confirmName) != name {
			return ErrInvalid
		}
		var sent int // percobaan ulang tidak membuat peristiwa kedua
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM webhook_deliveries WHERE event = 'company.deleted'`).Scan(&sent); err != nil || sent > 0 {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "company.delete", "company", cl.Company.String(),
			map[string]any{"id": cl.Company, "name": name, "code": code})
	})
	if err != nil {
		return "", err
	}
	for deadline := time.Now().Add(webhookWait); ; {
		var open int
		if err = db.WithCompany(ctx, s.pool, cl.Company, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM webhook_deliveries WHERE event = 'company.deleted' AND status <> 'delivered'`).Scan(&open)
		}); err != nil {
			return "", err
		}
		if open == 0 {
			break
		}
		if time.Now().After(deadline) {
			if !force {
				return "", ErrWebhookPending
			}
			break
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Second):
		}
	}
	// Semua tabel data memakai ON DELETE CASCADE ke companies; cascade berjalan sebagai pemilik tabel (RLS tak menghalangi).
	err = db.WithCompany(ctx, s.pool, cl.Company, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM companies WHERE id = $1`, cl.Company)
		if err == nil && tag.RowsAffected() != 1 {
			err = ErrNotFound
		}
		return err
	})
	if err != nil {
		return "", err
	}
	var next uuid.UUID
	err = s.pool.QueryRow(ctx, `SELECT company_id FROM company_members WHERE account_id = $1
		AND ($2::text = '' OR $2 = ANY(platforms)) ORDER BY created_at LIMIT 1`, cl.Account, rbac.PlatformCtx(ctx)).Scan(&next)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	return s.auth.SwitchCompany(ctx, cl, next)
}

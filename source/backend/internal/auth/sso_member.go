package auth

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrAccountDisabled = errors.New("account_disabled")

// ResolveSSO mencari akun untuk identitas (issuer, sub), lalu lewat email, atau membuatnya. Satu akun hanya bisa
// ditemukan lewat email oleh satu sub per issuer: email bekas orang lain di server SSO tidak membuka akun lamanya.
//
// proven = sub dan email dibuktikan id_token. Tanpa bukti (API anggota), tautan ke akun yang SUDAH ada berstatus
// pending: baru berlaku bila login SSO pertama membawa email akun itu. Tanpa ini pemegang kunci API satu perusahaan
// bisa menautkan sub miliknya ke email orang lain lalu masuk sebagai orang itu.
func ResolveSSO(ctx context.Context, tx pgx.Tx, issuer, sub, email, name string, proven bool) (id uuid.UUID, err error) {
	if email, err = normEmail(email); err != nil {
		return
	}
	// Permintaan bersamaan untuk identitas yang sama diproses bergantian.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('sso-sub:' || $1 || ' ' || $2, 0))`, issuer, sub); err != nil {
		return
	}
	var active, pending, sameEmail bool
	err = tx.QueryRow(ctx, `SELECT a.id, a.status = 'active', i.pending, lower(a.email) = $3 FROM account_identities i JOIN accounts a ON a.id = i.account_id
		WHERE i.issuer = $1 AND i.sub = $2`, issuer, sub, email).Scan(&id, &active, &pending, &sameEmail)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return
	}
	found := err == nil
	if found && pending {
		if !sameEmail { // email di server SSO sudah berganti: tautan yang belum terbukti tidak dipakai lagi
			_, err = tx.Exec(ctx, `DELETE FROM account_identities WHERE issuer = $1 AND sub = $2`, issuer, sub)
			found = false
		} else if proven {
			_, err = tx.Exec(ctx, `UPDATE account_identities SET pending = false WHERE issuer = $1 AND sub = $2`, issuer, sub)
		}
		if err != nil {
			return
		}
	}
	if !found {
		if name = strings.TrimSpace(name); name == "" {
			name = email
		}
		created := true
		err = tx.QueryRow(ctx, `INSERT INTO accounts (email, name) VALUES ($1,$2) ON CONFLICT DO NOTHING RETURNING id`, email, name).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			created = false
			err = tx.QueryRow(ctx, `SELECT id, status = 'active' FROM accounts WHERE lower(email) = $1 FOR UPDATE`, email).Scan(&id, &active)
		} else {
			active = true
		}
		if err != nil {
			return
		}
		if proven {
			if _, err = tx.Exec(ctx, `DELETE FROM account_identities WHERE account_id = $1 AND issuer = $2 AND pending`, id, issuer); err != nil {
				return
			}
		}
		var taken bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM account_identities WHERE account_id = $1 AND issuer = $2)`, id, issuer).Scan(&taken); err != nil {
			return
		}
		if taken {
			return id, ErrIdentityTaken
		}
		if _, err = tx.Exec(ctx, `INSERT INTO account_identities (issuer, sub, account_id, pending) VALUES ($1,$2,$3,$4)`, issuer, sub, id, !proven && !created); err != nil {
			return
		}
	}
	if !active {
		return id, ErrAccountDisabled
	}
	// Sandi lokal akun yang emailnya belum terverifikasi bisa milik orang yang mendaftar dengan email itu lebih dulu.
	_, err = tx.Exec(ctx, `UPDATE accounts SET password_hash = NULL, email_verified_at = CASE WHEN $3 THEN now() END
		WHERE id = $1 AND email_verified_at IS NULL AND lower(email) = $2`, id, email, proven)
	return
}

func lockSID(ctx context.Context, tx pgx.Tx, account uuid.UUID, issuer, sid string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('sso-sid:' || $1 || ' ' || $2 || ' ' || $3, 0))`, account.String(), issuer, sid)
	return err
}

// EndSSO mengakhiri sesi SSO akun dari issuer. sid terisi = sesi server SSO itu sudah berakhir: hanya sesi tersebut, dan
// sid itu tidak bisa membuka sesi baru. sid kosong = semua sesi SSO; login SSO berikutnya tetap boleh.
// Sesi sandi lokal tidak disentuh.
func EndSSO(ctx context.Context, tx pgx.Tx, account uuid.UUID, issuer, sid string) (int64, error) {
	if sid != "" {
		if err := lockSID(ctx, tx, account, issuer, sid); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO sso_ended_sessions (account_id, issuer, sid) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, account, issuer, sid); err != nil {
			return 0, err
		}
		// id_token hanya berlaku beberapa menit, jadi catatan lama tidak dibutuhkan lagi.
		if _, err := tx.Exec(ctx, `DELETE FROM sso_ended_sessions WHERE account_id = $1 AND ended_at < now() - interval '1 day'`, account); err != nil {
			return 0, err
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at = now() WHERE account_id = $1 AND method = 'eraya' AND sso_issuer = $2
		AND ($3 = '' OR sso_sid = $3) AND revoked_at IS NULL`, account, issuer, sid)
	return tag.RowsAffected(), err
}

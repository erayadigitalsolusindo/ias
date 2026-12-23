package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/jpeg"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/db"
	"siak/internal/rbac"
)

// Permissions returns the caller's role key and effective permissions in the active company.
func (s *Service) Permissions(ctx context.Context, c Claims) (role string, perms []map[string]string, err error) {
	perms = []map[string]string{}
	var support bool
	if c.Company == uuid.Nil {
		return "", perms, nil
	}
	// roles/role_permissions are tenant tables (RLS): read inside the company transaction.
	err = db.WithCompany(ctx, s.pool, c.Company, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.key, p.module, p.action, m.support_until IS NOT NULL FROM company_members m JOIN roles r ON r.id = m.role_id
			LEFT JOIN role_permissions p ON p.role_id = r.id WHERE m.company_id = $1 AND m.account_id = $2
			AND ($3::text = '' OR $3 = ANY(m.platforms))`, c.Company, c.Account, rbac.PlatformCtx(ctx))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var mod, act *string
			if err = rows.Scan(&role, &mod, &act, &support); err != nil {
				return err
			}
			if mod != nil {
				perms = append(perms, map[string]string{"module": *mod, "action": *act})
			}
		}
		return rows.Err()
	})
	var raw []rbac.Perm2
	for _, m := range perms {
		raw = append(raw, rbac.Perm2{Module: m["module"], Action: m["action"]})
	}
	perms = perms[:0]
	for _, p := range rbac.Effective(raw) {
		if p.Module == "settings.billing" && s.cfg.BillingOff() {
			continue // menu langganan disembunyikan
		}
		if support && rbac.SupportDenied(p.Module, p.Action) {
			continue
		}
		perms = append(perms, map[string]string{"module": p.Module, "action": p.Action})
	}
	return role, perms, err
}

func (s *Service) UpdateName(ctx context.Context, acct uuid.UUID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return ErrInvalidInput
	}
	_, err := s.pool.Exec(ctx, `UPDATE accounts SET name = $2 WHERE id = $1`, acct, name)
	return err
}

const (
	avatarMaxPx    = 512
	avatarMaxBytes = 200 << 10
)

// SetAvatar stores the profile photo: a square JPEG already cropped by the browser. It travels inside /api/me, so it must stay small.
func (s *Service) SetAvatar(ctx context.Context, acct uuid.UUID, img []byte) error {
	if len(img) > avatarMaxBytes {
		return ErrInvalidInput
	}
	// Ukuran dibaca dari header dulu: gambar raksasa ditolak sebelum didekode.
	c, err := jpeg.DecodeConfig(bytes.NewReader(img))
	if err != nil || c.Width != c.Height || c.Width > avatarMaxPx {
		return ErrInvalidInput
	}
	if _, err = jpeg.Decode(bytes.NewReader(img)); err != nil {
		return ErrInvalidInput
	}
	_, err = s.pool.Exec(ctx, `UPDATE accounts SET avatar = $2 WHERE id = $1`, acct, img)
	return err
}

func (s *Service) RemoveAvatar(ctx context.Context, acct uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `UPDATE accounts SET avatar = NULL WHERE id = $1`, acct)
	return err
}

type linkClaim struct {
	Acct uuid.UUID
	Exp  int64
}

// LinkToken is a short-lived sealed token that lets the browser start the Eraya flow in "link" mode
// (a plain navigation carries no Authorization header).
func (s *Service) LinkToken(acct uuid.UUID) string {
	raw, _ := json.Marshal(linkClaim{acct, time.Now().Add(5 * time.Minute).Unix()})
	sealed, _ := seal(s.cfg.SecretKey, raw)
	return b64(sealed)
}

func (s *Service) parseLinkToken(tok string) (uuid.UUID, error) {
	var lc linkClaim
	sealed, err := unb64(tok)
	if err == nil {
		var raw []byte
		if raw, err = open(s.cfg.SecretKey, sealed); err == nil {
			err = json.Unmarshal(raw, &lc)
		}
	}
	if err != nil || lc.Exp < time.Now().Unix() {
		return uuid.Nil, ErrInvalidToken
	}
	return lc.Acct, nil
}

// LinkEraya attaches an Eraya identity to the signed-in account. An identity belongs to one account only.
func (s *Service) LinkEraya(ctx context.Context, acct uuid.UUID, issuer, sub string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO account_identities (issuer, sub, account_id) VALUES ($1,$2,$3) 
		ON CONFLICT (issuer, sub) DO UPDATE SET account_id = EXCLUDED.account_id, pending = false WHERE account_identities.pending`, issuer, sub, acct)
	if err != nil {
		return err
	}
	var owner uuid.UUID
	if err = s.pool.QueryRow(ctx, `SELECT account_id FROM account_identities WHERE issuer=$1 AND sub=$2`, issuer, sub).Scan(&owner); err != nil {
		return err
	}
	if owner != acct {
		return ErrIdentityTaken
	}
	return nil
}

// UnlinkEraya removes the SSO login; refused when it is the account's only way in.
func (s *Service) UnlinkEraya(ctx context.Context, acct uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if managed, err := s.hrManaged(ctx, tx, acct, true); err != nil {
			return err
		} else if managed {
			return ErrHRManaged // tanpa tautan, HR tidak bisa lagi mencabut aksesnya
		}
		var hasPW bool
		if err := tx.QueryRow(ctx, `SELECT password_hash IS NOT NULL FROM accounts WHERE id = $1 FOR UPDATE`, acct).Scan(&hasPW); err != nil {
			return err
		}
		if !hasPW {
			return ErrNeedSecondLogin
		}
		_, err := tx.Exec(ctx, `DELETE FROM account_identities WHERE account_id = $1`, acct)
		return err
	})
}

// RemovePassword drops the SIAK password login (and its MFA); refused when no Eraya identity is linked.
func (s *Service) RemovePassword(ctx context.Context, acct uuid.UUID, pw string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var h *string
		var linked bool
		if err := tx.QueryRow(ctx, `SELECT password_hash, EXISTS (SELECT 1 FROM account_identities WHERE account_id = $1 AND NOT pending AND ($2 = '' OR issuer = $2)) FROM accounts WHERE id = $1 FOR UPDATE`, acct, s.hrIssuer()).Scan(&h, &linked); err != nil {
			return err
		}
		if h == nil || !checkPassword(pw, *h) {
			return ErrCredentials
		}
		if !linked {
			return ErrNeedSecondLogin
		}
		if _, err := tx.Exec(ctx, `DELETE FROM recovery_codes WHERE account_id = $1`, acct); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE accounts SET password_hash = NULL, totp_secret = NULL, totp_enabled_at = NULL WHERE id = $1`, acct)
		return err
	})
}

var ErrIdentityTaken = errors.New("identity_taken")

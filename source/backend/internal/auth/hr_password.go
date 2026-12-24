package auth

import (
	"context"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// SSO_PROVIDER=hr: sandi dan MFA akun yang tertaut ke Eraya HR diatur di HR. Pemilik perusahaan dan pengelola platform
// dikecualikan (keeps_local_password) supaya masih bisa masuk bila HR mati.

// hrIssuer: issuer Eraya HR; kosong = aturan ini tidak berlaku.
func (s *Service) hrIssuer() string {
	if s.cfg.SSOProvider == "hr" {
		return s.cfg.SSOIssuer
	}
	return ""
}

// portalURL: halaman pilih aplikasi di Eraya HR, untuk berpindah dari IAS. Issuer HR selalu <alamat web HR>/api/oidc.
func (s *Service) portalURL() string {
	if base, ok := strings.CutSuffix(s.hrIssuer(), "/api/oidc"); ok {
		return base + "/portal"
	}
	return ""
}

// openHRCompany memindahkan sesi yang baru dibuka ke perusahaan yang tertaut dengan perusahaan aktif di Eraya HR.
// Belum tertaut atau bukan anggota = tetap di perusahaan bawaan.
func (s *Service) openHRCompany(ctx context.Context, refresh, hrCompany string) error {
	id, err := uuid.Parse(hrCompany)
	if err != nil || s.hrIssuer() == "" {
		return nil
	}
	_, err = s.pool.Exec(ctx, `UPDATE auth_sessions s SET company_id = c.id FROM companies c JOIN company_members m ON m.company_id = c.id
		WHERE s.refresh_hash = $1 AND c.hr_company_id = $2 AND m.account_id = s.account_id`, sha256Hex(refresh), id)
	return err
}

// hrManaged: akun ini tidak boleh punya jalan masuk lokal. Peran dibaca saat itu juga, jadi pemilik yang diturunkan langsung
// kehilangan login sandi, dan anggota yang menjadi pemilik langsung boleh membuatnya. pending ikut dihitung bila withPending.
func (s *Service) hrManaged(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, acct uuid.UUID, withPending bool) (managed bool, err error) {
	if s.hrIssuer() == "" {
		return false, nil
	}
	err = q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM account_identities WHERE account_id = $1 AND issuer = $2 AND (NOT pending OR $3))
		AND NOT keeps_local_password($1)`, acct, s.hrIssuer(), withPending).Scan(&managed)
	return
}

// HRManaged: akun anggota yang diatur Eraya HR, termasuk yang belum pernah masuk lewat HR (tautan pending).
func (s *Service) HRManaged(ctx context.Context, acct uuid.UUID) (bool, error) {
	return s.hrManaged(ctx, s.pool, acct, true)
}

// dropLocalLogin menghapus sandi dan MFA lokal akun yang diatur HR, beserta sesi yang dibuka dengan sandi itu.
func (s *Service) dropLocalLogin(ctx context.Context, tx pgx.Tx, acct uuid.UUID) error {
	if managed, err := s.hrManaged(ctx, tx, acct, false); err != nil || !managed {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at = now() WHERE account_id = $1 AND method = 'password' AND revoked_at IS NULL`, acct); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM recovery_codes WHERE account_id = $1`, acct); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE accounts SET password_hash = NULL, totp_secret = NULL, totp_enabled_at = NULL
		WHERE id = $1 AND (password_hash IS NOT NULL OR totp_secret IS NOT NULL)`, acct)
	if err == nil && tag.RowsAffected() > 0 {
		slog.Info("local password removed, account is managed by Eraya HR", "account", acct)
	}
	return err
}

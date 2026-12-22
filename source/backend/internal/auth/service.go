// Package auth: akun SIAK sendiri (email+password, verifikasi, reset, MFA TOTP), sesi, dan login Eraya.
package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp/totp"

	"siak/internal/brand"
	"siak/internal/config"
	siakmail "siak/internal/mail"
	"siak/internal/rbac"
)

var (
	ErrInvalidInput    = errors.New("invalid_input")
	ErrCredentials     = errors.New("invalid_credentials")
	ErrNotVerified     = errors.New("email_not_verified")
	ErrMFARequired     = errors.New("mfa_required")
	ErrMFAInvalid      = errors.New("mfa_invalid")
	ErrInvalidToken    = errors.New("invalid_token")
	ErrNeedSecondLogin = errors.New("last_login_method")
	ErrForbidden       = errors.New("forbidden")
	// ErrPlatform: perangkat ini (desktop/web/mobile) tidak diizinkan untuk anggota tersebut.
	ErrPlatform = errors.New("PLATFORM_NOT_ALLOWED")
)

const (
	accessTTL  = 15 * time.Minute
	refreshTTL = 30 * 24 * time.Hour
	// refreshGrace: lama refresh token yang baru diganti masih diterima (tab/iframe yang kalah cepat).
	refreshGrace = time.Minute
)

type Service struct {
	pool *pgxpool.Pool
	mail siakmail.Sender
	cfg  config.Config
}

func New(pool *pgxpool.Pool, m siakmail.Sender, cfg config.Config) *Service {
	return &Service{pool: pool, mail: m, cfg: cfg}
}

type Account struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	Name        string    `json:"name"`
	HasPassword bool      `json:"has_password"`
	ErayaLinked bool      `json:"eraya_linked"`
	MFAEnabled  bool      `json:"mfa_enabled"`
	HasPIN      bool      `json:"has_pin"`
	IdleAction  string    `json:"idle_action"` // lock atau logout
	IdleMinutes int       `json:"idle_minutes"`
	CreatedAt   time.Time `json:"created_at"`
	Avatar      []byte    `json:"avatar"` // JPEG base64; null = belum ada foto
}

func normEmail(e string) (string, error) {
	a, err := mail.ParseAddress(strings.TrimSpace(e))
	if err != nil || a.Name != "" {
		return "", ErrInvalidInput
	}
	return strings.ToLower(a.Address), nil
}

func checkPolicy(pw string) error {
	if n := len([]rune(pw)); n < minPass || n > maxPass {
		return ErrInvalidInput
	}
	return nil
}

// Register creates an unverified account. An existing email is silently ignored
// (no account enumeration); the owner gets no mail either.
func (s *Service) Register(ctx context.Context, email, name, pw string) error {
	email, err := normEmail(email)
	name = strings.TrimSpace(name)
	if err != nil || name == "" || len(name) > 120 || checkPolicy(pw) != nil {
		return ErrInvalidInput
	}
	var id uuid.UUID
	err = s.pool.QueryRow(ctx, `INSERT INTO accounts (email, name, password_hash) VALUES ($1,$2,$3)
		ON CONFLICT DO NOTHING RETURNING id`, email, name, hashPassword(pw)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	return s.sendToken(ctx, id, email, "verify", 24*time.Hour)
}

func (s *Service) sendToken(ctx context.Context, id uuid.UUID, email, purpose string, ttl time.Duration) error {
	tok := randToken()
	if _, err := s.pool.Exec(ctx, `INSERT INTO email_tokens (token_hash, account_id, purpose, expires_at) VALUES ($1,$2,$3,$4)`,
		sha256Hex(tok), id, purpose, time.Now().Add(ttl)); err != nil {
		return err
	}
	// Mail goes out after the DB write is committed (NFR-04); failure is logged, user can request again.
	path, subj := "/verify-email", "Verifikasi email "+brand.Name(ctx, s.pool)
	if purpose == "reset" {
		path, subj = "/reset-password", "Atur ulang kata sandi "+brand.Name(ctx, s.pool)
	}
	body := fmt.Sprintf("Buka tautan berikut (berlaku %s):\n\n%s%s?token=%s\n\nAbaikan email ini bila Anda tidak memintanya.", ttl, s.cfg.WebBaseURL, path, tok)
	if err := s.mail.Send(ctx, email, subj, body); err != nil {
		slog.Error("send mail", "purpose", purpose, "err", err)
	}
	return nil
}

// consumeToken marks a valid, unused token as used and returns its account.
func (s *Service) consumeToken(ctx context.Context, tx pgx.Tx, tok, purpose string) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `UPDATE email_tokens SET used_at = now() WHERE token_hash = $1 AND purpose = $2
		AND used_at IS NULL AND expires_at > now() RETURNING account_id`, sha256Hex(tok), purpose).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return id, ErrInvalidToken
	}
	return id, err
}

func (s *Service) VerifyEmail(ctx context.Context, tok string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		id, err := s.consumeToken(ctx, tx, tok, "verify")
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE accounts SET email_verified_at = coalesce(email_verified_at, now()) WHERE id = $1`, id)
		return err
	})
}

func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	email, err := normEmail(email)
	if err != nil {
		return nil // same answer as success
	}
	var id uuid.UUID
	err = s.pool.QueryRow(ctx, `SELECT id FROM accounts WHERE lower(email) = $1 AND status = 'active' AND email_verified_at IS NOT NULL`, email).Scan(&id)
	if err != nil {
		return nil
	}
	return s.sendToken(ctx, id, email, "reset", time.Hour)
}

func (s *Service) ResetPassword(ctx context.Context, tok, pw string) error {
	if checkPolicy(pw) != nil {
		return ErrInvalidInput
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		id, err := s.consumeToken(ctx, tx, tok, "reset")
		if err != nil {
			return err
		}
		// A reset also proves email ownership, and signs out every session.
		if _, err = tx.Exec(ctx, `UPDATE accounts SET password_hash = $2, email_verified_at = coalesce(email_verified_at, now()) WHERE id = $1`, id, hashPassword(pw)); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at = now() WHERE account_id = $1 AND revoked_at IS NULL`, id)
		return err
	})
}

func (s *Service) ChangePassword(ctx context.Context, id uuid.UUID, oldPW, newPW string) error {
	if checkPolicy(newPW) != nil {
		return ErrInvalidInput
	}
	var h *string
	if err := s.pool.QueryRow(ctx, `SELECT password_hash FROM accounts WHERE id = $1`, id).Scan(&h); err != nil {
		return err
	}
	if h != nil && !checkPassword(oldPW, *h) { // account without password (SSO only) may set one
		return ErrCredentials
	}
	_, err := s.pool.Exec(ctx, `UPDATE accounts SET password_hash = $2 WHERE id = $1`, id, hashPassword(newPW))
	return err
}

// Login checks email+password (+ TOTP or recovery code when MFA is on) and opens a session.
func (s *Service) Login(ctx context.Context, email, pw, code string) (Tokens, error) {
	email, err := normEmail(email)
	if err != nil {
		return Tokens{}, ErrCredentials
	}
	var (
		id       uuid.UUID
		hash     *string
		verified bool
		secret   []byte
		mfa      bool
	)
	err = s.pool.QueryRow(ctx, `SELECT id, password_hash, email_verified_at IS NOT NULL, totp_secret, totp_enabled_at IS NOT NULL
		FROM accounts WHERE lower(email) = $1 AND status = 'active'`, email).Scan(&id, &hash, &verified, &secret, &mfa)
	switch {
	case errors.Is(err, pgx.ErrNoRows) || (err == nil && hash == nil):
		checkPassword(pw, dummyHash)
		return Tokens{}, ErrCredentials
	case err != nil:
		return Tokens{}, err
	case !checkPassword(pw, *hash):
		return Tokens{}, ErrCredentials
	case !verified:
		return Tokens{}, ErrNotVerified
	}
	if mfa {
		if code == "" {
			return Tokens{}, ErrMFARequired
		}
		if !s.checkSecondFactor(ctx, id, secret, code) {
			return Tokens{}, ErrMFAInvalid
		}
	}
	return s.openSession(ctx, id, "password")
}

// checkSecondFactor accepts a TOTP code or a single-use recovery code.
// shortcut: TOTP code replay inside its 30s window is not blocked; add a Redis "used code" key if needed.
func (s *Service) checkSecondFactor(ctx context.Context, id uuid.UUID, secret []byte, code string) bool {
	code = strings.TrimSpace(code)
	if plain, err := open(s.cfg.SecretKey, secret); err == nil && totp.Validate(code, string(plain)) {
		return true
	}
	tag, err := s.pool.Exec(ctx, `UPDATE recovery_codes SET used_at = now()
		WHERE account_id = $1 AND code_hash = $2 AND used_at IS NULL`, id, sha256Hex(strings.ToLower(code)))
	return err == nil && tag.RowsAffected() == 1
}

type Tokens struct {
	Access  string
	Refresh string
	Method  string
}

// checkPlatform menolak akun yang punya perusahaan tetapi tidak satu pun boleh dibuka dari perangkat ini.
func (s *Service) checkPlatform(ctx context.Context, id uuid.UUID) error {
	var blocked bool
	if err := s.pool.QueryRow(ctx, `SELECT $2::text <> '' AND count(*) > 0 AND NOT coalesce(bool_or($2 = ANY(platforms)), false)
		FROM company_members WHERE account_id = $1`, id, rbac.PlatformCtx(ctx)).Scan(&blocked); err != nil {
		return err
	}
	if blocked {
		return ErrPlatform
	}
	return nil
}

func (s *Service) openSession(ctx context.Context, id uuid.UUID, method string) (Tokens, error) {
	if err := s.checkPlatform(ctx, id); err != nil {
		return Tokens{}, err
	}
	rt := randToken()
	var sid uuid.UUID
	var cid *uuid.UUID // perusahaan aktif awal = keanggotaan tertua
	err := s.pool.QueryRow(ctx, `INSERT INTO auth_sessions (account_id, refresh_hash, method, expires_at, company_id)
		VALUES ($1,$2,$3,$4, (SELECT company_id FROM company_members WHERE account_id = $1
			AND ($5::text = '' OR $5 = ANY(platforms)) ORDER BY created_at LIMIT 1)) RETURNING id, company_id`,
		id, sha256Hex(rt), method, time.Now().Add(refreshTTL), rbac.PlatformCtx(ctx)).Scan(&sid, &cid)
	if err != nil {
		return Tokens{}, err
	}
	return Tokens{Access: s.signAccess(id, sid, cid), Refresh: rt, Method: method}, nil
}

func (s *Service) accessKey() []byte { return []byte(sha256Hex("access:" + string(s.cfg.SecretKey))) }

// Claims = identitas dari token. Company = perusahaan aktif sesi (uuid.Nil bila belum punya).
type Claims struct {
	Account, Session, Company uuid.UUID
	// Scopes terisi hanya untuk kunci API (dipisah spasi): Account = pembuat kunci, izin ditentukan scope, bukan peran.
	Scopes string
}

type accessClaims struct {
	jwt.RegisteredClaims
	Cid string `json:"cid,omitempty"`
}

func (s *Service) signAccess(acct, sid uuid.UUID, cid *uuid.UUID) string {
	c := accessClaims{RegisteredClaims: jwt.RegisteredClaims{
		Subject: acct.String(), ID: sid.String(), Issuer: "siak",
		IssuedAt: jwt.NewNumericDate(time.Now()), ExpiresAt: jwt.NewNumericDate(time.Now().Add(accessTTL)),
	}}
	if cid != nil {
		c.Cid = cid.String()
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
	out, _ := t.SignedString(s.accessKey())
	return out
}

// ParseAccess returns the identity from a valid access token.
// shortcut: revoked sessions stay valid until the 15-min access token expires
// (company membership itself is re-checked on every request by the company service).
func (s *Service) ParseAccess(tok string) (Claims, error) {
	var c accessClaims
	_, err := jwt.ParseWithClaims(tok, &c, func(*jwt.Token) (any, error) { return s.accessKey(), nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("siak"), jwt.WithExpirationRequired())
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	acct, e1 := uuid.Parse(c.Subject)
	sid, e2 := uuid.Parse(c.ID)
	if e1 != nil || e2 != nil {
		return Claims{}, ErrInvalidToken
	}
	cid, _ := uuid.Parse(c.Cid) // Nil bila kosong
	return Claims{Account: acct, Session: sid, Company: cid}, nil
}

// SwitchCompany sets the session's active company (membership required) and returns a new access token.
func (s *Service) SwitchCompany(ctx context.Context, c Claims, companyID uuid.UUID) (string, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE auth_sessions SET company_id = $3 WHERE id = $1 AND account_id = $2 AND revoked_at IS NULL
		AND EXISTS (SELECT 1 FROM company_members WHERE company_id = $3 AND account_id = $2
			AND ($4::text = '' OR $4 = ANY(platforms)))`, c.Session, c.Account, companyID, rbac.PlatformCtx(ctx))
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		var member bool
		if err = s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM company_members WHERE company_id = $1 AND account_id = $2
			AND $3::text <> '' AND $3 <> ALL(platforms))`, companyID, c.Account, rbac.PlatformCtx(ctx)).Scan(&member); err != nil {
			return "", err
		}
		if member {
			return "", ErrPlatform
		}
		return "", ErrForbidden
	}
	return s.signAccess(c.Account, c.Session, &companyID), nil
}

// Refresh rotates the refresh token and returns a new access token.
// A token rotated less than refreshGrace ago still yields an access token, with Refresh empty: the winner already set the new cookie.
// shortcut: no reuse detection of rotated tokens; add family revocation like the SSO does.
func (s *Service) Refresh(ctx context.Context, old string) (Tokens, error) {
	rt := randToken()
	var acct, sid uuid.UUID
	var cid *uuid.UUID
	var method string
	// Perusahaan aktif dipertahankan hanya bila masih anggota; dan perangkat ini diizinkan; jika tidak, jatuh ke keanggotaan tertua.
	err := s.pool.QueryRow(ctx, `UPDATE auth_sessions s SET refresh_hash = $2, prev_refresh_hash = s.refresh_hash, rotated_at = now(),
		company_id = coalesce((SELECT m.company_id FROM company_members m WHERE m.company_id = s.company_id AND m.account_id = s.account_id AND ($3::text = '' OR $3 = ANY(m.platforms))),
		                      (SELECT m.company_id FROM company_members m WHERE m.account_id = s.account_id AND ($3 = '' OR $3 = ANY(m.platforms)) ORDER BY m.created_at LIMIT 1))
		FROM accounts a
		WHERE s.refresh_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > now() AND a.id = s.account_id AND a.status = 'active'
		RETURNING s.account_id, s.id, s.method, s.company_id`, sha256Hex(old), sha256Hex(rt), rbac.PlatformCtx(ctx)).Scan(&acct, &sid, &method, &cid)
	if errors.Is(err, pgx.ErrNoRows) {
		rt = ""
		err = s.pool.QueryRow(ctx, `SELECT s.account_id, s.id, s.method, s.company_id FROM auth_sessions s JOIN accounts a ON a.id = s.account_id
			WHERE s.prev_refresh_hash = $1 AND s.rotated_at > now() - make_interval(secs => $2)
			AND s.revoked_at IS NULL AND s.expires_at > now() AND a.status = 'active'`, sha256Hex(old), refreshGrace.Seconds()).Scan(&acct, &sid, &method, &cid)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Tokens{}, ErrInvalidToken
	} else if err != nil {
		return Tokens{}, err
	}
	if err := s.checkPlatform(ctx, acct); err != nil {
		return Tokens{}, err
	}
	return Tokens{Access: s.signAccess(acct, sid, cid), Refresh: rt, Method: method}, nil
}

// Logout revokes the session and reports how it was opened (for the SSO logout redirect).
func (s *Service) Logout(ctx context.Context, rt string) (method string) {
	_ = s.pool.QueryRow(ctx, `UPDATE auth_sessions SET revoked_at = now() WHERE refresh_hash = $1 AND revoked_at IS NULL RETURNING method`, sha256Hex(rt)).Scan(&method)
	return method
}

func (s *Service) Me(ctx context.Context, id uuid.UUID) (Account, error) {
	var a Account
	err := s.pool.QueryRow(ctx, `SELECT id, email, name, password_hash IS NOT NULL,
		EXISTS (SELECT 1 FROM account_identities WHERE account_id = accounts.id), totp_enabled_at IS NOT NULL, pin_hash IS NOT NULL, idle_action, idle_minutes, created_at, avatar
		FROM accounts WHERE id = $1 AND status = 'active'`, id).Scan(&a.ID, &a.Email, &a.Name, &a.HasPassword, &a.ErayaLinked, &a.MFAEnabled, &a.HasPIN, &a.IdleAction, &a.IdleMinutes, &a.CreatedAt, &a.Avatar)
	return a, err
}

// MFASetup stores a fresh (not yet enabled) TOTP secret and returns it with the otpauth URL.
func (s *Service) MFASetup(ctx context.Context, id uuid.UUID) (secret, url string, err error) {
	a, err := s.Me(ctx, id)
	if err != nil {
		return "", "", err
	}
	if a.MFAEnabled || !a.HasPassword { // MFA hanya untuk akun SIAK berpassword; login Eraya mengikuti SSO
		return "", "", ErrInvalidInput
	}
	k, err := totp.Generate(totp.GenerateOpts{Issuer: strings.ReplaceAll(brand.Name(ctx, s.pool), ":", " "), AccountName: a.Email})
	if err != nil {
		return "", "", err
	}
	sealed, err := seal(s.cfg.SecretKey, []byte(k.Secret()))
	if err != nil {
		return "", "", err
	}
	_, err = s.pool.Exec(ctx, `UPDATE accounts SET totp_secret = $2 WHERE id = $1`, id, sealed)
	return k.Secret(), k.URL(), err
}

// MFAEnable confirms a TOTP code and returns 8 recovery codes (shown once).
func (s *Service) MFAEnable(ctx context.Context, id uuid.UUID, code string) ([]string, error) {
	var sealed []byte
	var enabled bool
	if err := s.pool.QueryRow(ctx, `SELECT totp_secret, totp_enabled_at IS NOT NULL FROM accounts WHERE id = $1`, id).Scan(&sealed, &enabled); err != nil {
		return nil, err
	}
	plain, err := open(s.cfg.SecretKey, sealed)
	if err != nil || enabled || !totp.Validate(strings.TrimSpace(code), string(plain)) {
		return nil, ErrMFAInvalid
	}
	codes := make([]string, 8)
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE accounts SET totp_enabled_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM recovery_codes WHERE account_id = $1`, id); err != nil {
			return err
		}
		for i := range codes {
			codes[i] = recoveryCode()
			if _, err := tx.Exec(ctx, `INSERT INTO recovery_codes (account_id, code_hash) VALUES ($1,$2)`, id, sha256Hex(codes[i])); err != nil {
				return err
			}
		}
		return nil
	})
	return codes, err
}

// MFADisable needs the password (or, for SSO-only accounts, a valid second factor).
func (s *Service) MFADisable(ctx context.Context, id uuid.UUID, pw, code string) error {
	var hash *string
	var secret []byte
	if err := s.pool.QueryRow(ctx, `SELECT password_hash, totp_secret FROM accounts WHERE id = $1 AND totp_enabled_at IS NOT NULL`, id).Scan(&hash, &secret); err != nil {
		return ErrInvalidInput
	}
	if hash == nil || !checkPassword(pw, *hash) || !s.checkSecondFactor(ctx, id, secret, code) {
		return ErrCredentials
	}
	_, err := s.pool.Exec(ctx, `UPDATE accounts SET totp_secret = NULL, totp_enabled_at = NULL WHERE id = $1`, id)
	return err
}

// LoginEraya resolves an SSO identity to an account, linking by verified email on first use.
func (s *Service) LoginEraya(ctx context.Context, issuer, sub, email, name string, emailVerified bool) (Tokens, error) {
	email, err := normEmail(email)
	if err != nil || !emailVerified {
		return Tokens{}, ErrNotVerified
	}
	var id uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT a.id FROM account_identities i JOIN accounts a ON a.id = i.account_id
			WHERE i.issuer = $1 AND i.sub = $2 AND a.status = 'active'`, issuer, sub).Scan(&id)
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var verified bool
		err = tx.QueryRow(ctx, `SELECT id, email_verified_at IS NOT NULL FROM accounts WHERE lower(email) = $1 AND status = 'active'`, email).Scan(&id, &verified)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if name = strings.TrimSpace(name); name == "" {
				name = email
			}
			err = tx.QueryRow(ctx, `INSERT INTO accounts (email, name, email_verified_at) VALUES ($1,$2,now()) RETURNING id`, email, name).Scan(&id)
		case err == nil && !verified:
			// SSO proved the mailbox; the unverified local password may belong to a squatter, so drop it.
			_, err = tx.Exec(ctx, `UPDATE accounts SET email_verified_at = now(), password_hash = NULL WHERE id = $1`, id)
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO account_identities (issuer, sub, account_id) VALUES ($1,$2,$3)`, issuer, sub, id)
		return err
	})
	if err != nil {
		return Tokens{}, err
	}
	return s.openSession(ctx, id, "eraya")
}

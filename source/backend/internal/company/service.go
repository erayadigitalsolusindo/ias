// Package company: organisasi, perusahaan, anggota, peran (matriks hak akses), undangan, onboarding.
package company

import (
	"encoding/json"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/brand"
	"siak/internal/config"
	"siak/internal/db"
	siakmail "siak/internal/mail"
	"siak/internal/period"
	"siak/internal/rbac"
)

var (
	ErrInvalid   = errors.New("invalid_input")
	ErrForbidden = errors.New("forbidden")
	ErrNotFound  = errors.New("not_found")
	ErrConflict  = errors.New("conflict")
	ErrNoCompany = errors.New("no_company")
	// ErrSuspended: perusahaan ditangguhkan operator; semua akses data ditolak.
	ErrSuspended = errors.New("COMPANY_SUSPENDED")
	// ErrPlanLimit / ErrPlanExpired: batas paket langganan organisasi (W9).
	ErrPlanLimit   = errors.New("PLAN_LIMIT")
	ErrPlanExpired = errors.New("PLAN_EXPIRED")
)

type Service struct {
	pool *pgxpool.Pool
	auth *auth.Service
	mail siakmail.Sender
	cfg  config.Config
}

func New(pool *pgxpool.Pool, a *auth.Service, m siakmail.Sender, cfg config.Config) *Service {
	return &Service{pool: pool, auth: a, mail: m, cfg: cfg}
}

type Company struct {
	ID                   uuid.UUID `json:"id"`
	Name                 string    `json:"name"`
	Code                 string    `json:"code"`
	NPWP                 *string   `json:"npwp"`
	TaxEnabled           bool      `json:"tax_enabled"` // modul pajak aktif hanya bila NPWP terisi (gerbang W11+)
	IsPKP                bool      `json:"is_pkp"`
	FiscalYearStartMonth int       `json:"fiscal_year_start_month"`
	Role                 string    `json:"role,omitempty"`
	OrganizationID       uuid.UUID `json:"organization_id"`
	CompanyType          string    `json:"company_type"` // single | group
	GroupCompanyName     *string   `json:"group_company_name"`
	HRManaged            bool      `json:"hr_managed"` // nama, kode, dan NPWP diubah di Eraya HR
	// Hanya diisi Get (halaman profil).
	CreatedAt  *time.Time `json:"created_at,omitempty"`
	BooksStart *string    `json:"books_start,omitempty"` // awal periode akuntansi pertama
}

type CompanyInput struct {
	Name                 string  `json:"name"`
	Code                 string  `json:"code"` // opsional; kosong = inisial nama (Create) atau tidak diubah (Update)
	NPWP                 *string `json:"npwp"`
	IsPKP                bool    `json:"is_pkp"`
	FiscalYearStartMonth int     `json:"fiscal_year_start_month"`
	CompanyType          string  `json:"company_type"`       // kosong = single; hanya dipakai saat Create (tak bisa diganti)
	GroupCompanyName     string  `json:"group_company_name"` // wajib untuk group, harus kosong untuk single
}

var digitsOnly = regexp.MustCompile(`\D`)
var legalForm = regexp.MustCompile(`(?i)^(PT|CV|UD|PD|Fa)$`)
var codeOK = regexp.MustCompile(`^[A-Z0-9-]{1,10}$`)

// initials: kode bawaan dari nama, tanpa badan usaha di depan ("PT Nusantara Niaga Sejahtera" -> "NNS").
func initials(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) > 1 && legalForm.MatchString(words[0]) {
		words = words[1:]
	}
	var out []rune
	for _, w := range words[:min(len(words), 10)] {
		out = append(out, unicode.ToUpper([]rune(w)[0]))
	}
	return string(out)
}

// normalize validates and cleans input. NPWP is optional; when present it must be 15 or 16 digits.
func (in *CompanyInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 150 {
		return ErrInvalid
	}
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	if in.Code != "" && !codeOK.MatchString(in.Code) {
		return ErrInvalid
	}
	if in.NPWP != nil {
		d := digitsOnly.ReplaceAllString(*in.NPWP, "")
		if d == "" {
			in.NPWP = nil
		} else if len(d) != 15 && len(d) != 16 {
			return ErrInvalid
		} else {
			in.NPWP = &d
		}
	}
	if in.IsPKP && in.NPWP == nil {
		return ErrInvalid
	}
	in.GroupCompanyName = strings.TrimSpace(in.GroupCompanyName)
	switch in.CompanyType {
	case "", "single":
		in.CompanyType = "single"
		if in.GroupCompanyName != "" {
			return ErrInvalid
		}
	case "group":
		if in.GroupCompanyName == "" || len(in.GroupCompanyName) > 150 {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	if in.FiscalYearStartMonth == 0 {
		in.FiscalYearStartMonth = 1
	}
	if in.FiscalYearStartMonth < 1 || in.FiscalYearStartMonth > 12 {
		return ErrInvalid
	}
	return nil
}

// Create makes a company (and the owner's organization on first use) in one transaction.
func (s *Service) Create(ctx context.Context, cl auth.Claims, in CompanyInput) (Company, string, error) {
	if err := in.normalize(); err != nil {
		return Company{}, "", err
	}
	// Pembuat perusahaan menjadi pemilik, dan pemilik boleh punya sandi lokal: tanpa ini anggota bisa lepas dari kendali HR.
	if managed, err := s.auth.HRManaged(ctx, cl.Account); err != nil {
		return Company{}, "", err
	} else if managed {
		return Company{}, "", ErrForbidden
	}
	if in.Code == "" {
		in.Code = initials(in.Name)
	}
	id := uuid.New() // dibuat di muka agar RLS (app.company_id) berlaku untuk tabel bertenant di transaksi yang sama
	err := db.WithCompany(ctx, s.pool, id, func(tx pgx.Tx) error {
		orgID, err := ownOrg(ctx, tx, cl.Account, in.Name)
		if err != nil {
			return err
		}
		return s.insert(ctx, tx, id, orgID, cl.Account, in)
	})
	if err != nil {
		return Company{}, "", err
	}
	// Buat perusahaan = langsung aktif di sesi ini.
	access, err := s.auth.SwitchCompany(ctx, cl, id)
	co := Company{ID: id, Name: in.Name, Code: in.Code, NPWP: in.NPWP, TaxEnabled: in.NPWP != nil, IsPKP: in.IsPKP, FiscalYearStartMonth: in.FiscalYearStartMonth, Role: "owner", CompanyType: in.CompanyType}
	if in.CompanyType == "group" {
		co.GroupCompanyName = &in.GroupCompanyName
	}
	return co, access, err
}

// ownOrg: organisasi milik akun; dibuat bila belum punya.
func ownOrg(ctx context.Context, tx pgx.Tx, acct uuid.UUID, name string) (orgID uuid.UUID, err error) {
	err = tx.QueryRow(ctx, `SELECT organization_id FROM memberships WHERE account_id = $1 AND role = 'owner' ORDER BY organization_id LIMIT 1`, acct).Scan(&orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		if err = tx.QueryRow(ctx, `INSERT INTO organizations (name) VALUES ($1) RETURNING id`, name).Scan(&orgID); err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO memberships (organization_id, account_id, role) VALUES ($1,$2,'owner')`, orgID, acct)
		}
	}
	return
}

// insert menulis perusahaan baru beserta langganan uji coba, peran, pemilik, onboarding, dan periode pertamanya.
func (s *Service) insert(ctx context.Context, tx pgx.Tx, id, orgID, acct uuid.UUID, in CompanyInput) (err error) {
	if err = s.checkPlanLimit(ctx, tx, orgID, "companies"); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO companies (id, organization_id, name, npwp, is_pkp, fiscal_year_start_month, company_type, group_company_name, code)
		VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),$9)`,
		id, orgID, in.Name, in.NPWP, in.IsPKP, in.FiscalYearStartMonth, in.CompanyType, in.GroupCompanyName, in.Code); err != nil {
		return err
	}
	// Organisasi baru langsung mendapat uji coba 30 hari (W9); organisasi yang sudah punya langganan tidak berubah.
	if _, err = tx.Exec(ctx, `INSERT INTO subscriptions (organization_id, plan_id, status, trial_ends_at)
		SELECT $1, id, 'trial', now() + interval '30 days' FROM plans WHERE key = 'trial'
		ON CONFLICT (organization_id) DO NOTHING`, orgID); err != nil {
		return err
	}
	var ownerRole uuid.UUID
	for _, key := range rbac.RoleKeys {
		var rid uuid.UUID
		if err = tx.QueryRow(ctx, `INSERT INTO roles (company_id, key, system) VALUES ($1,$2,$3) RETURNING id`, id, key, key == "owner").Scan(&rid); err != nil {
			return err
		}
		if key == "owner" {
			ownerRole = rid
		}
		for _, p := range rbac.Defaults(key) {
			if _, err = tx.Exec(ctx, `INSERT INTO role_permissions (role_id, company_id, module, action) VALUES ($1,$2,$3,$4)`, rid, id, p.Module, p.Action); err != nil {
				return err
			}
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1,$2,$3)`, id, acct, ownerRole); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO company_onboarding (company_id, step, done_at) VALUES
		($1,'business',now()), ($1,'coa',NULL), ($1,'bank',NULL), ($1,'period',NULL)`, id); err != nil {
		return err
	}
	if err = period.Generate(ctx, tx, id, in.FiscalYearStartMonth, period.FiscalYearOf(time.Now(), in.FiscalYearStartMonth)); err != nil {
		return err
	}
	return activity.Log(ctx, tx, id, acct, "company.create", "company", id.String(), map[string]any{"name": in.Name})
}

// List returns the companies the account belongs to, with the account's role key in each.
func (s *Service) List(ctx context.Context, account uuid.UUID) ([]Company, error) {
	return s.listWithRoles(ctx, account)
}

// roles are tenant rows (RLS), so each role key is read inside its own company transaction.
func (s *Service) listWithRoles(ctx context.Context, account uuid.UUID) ([]Company, error) {
	rows, err := s.pool.Query(ctx, `SELECT c.id, c.name, c.code, c.npwp, c.is_pkp, c.fiscal_year_start_month, m.role_id, c.organization_id, c.company_type, c.group_company_name, c.hr_company_id IS NOT NULL AND $2
		FROM company_members m JOIN companies c ON c.id = m.company_id WHERE m.account_id = $1 ORDER BY m.created_at`, account, s.cfg.SSOProvider == "hr")
	if err != nil {
		return nil, err
	}
	type row struct {
		c    Company
		role uuid.UUID
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		err := r.Scan(&x.c.ID, &x.c.Name, &x.c.Code, &x.c.NPWP, &x.c.IsPKP, &x.c.FiscalYearStartMonth, &x.role, &x.c.OrganizationID, &x.c.CompanyType, &x.c.GroupCompanyName, &x.c.HRManaged)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	out := make([]Company, 0, len(list))
	for _, x := range list {
		_ = db.WithCompany(ctx, s.pool, x.c.ID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT key FROM roles WHERE id = $1`, x.role).Scan(&x.c.Role)
		})
		out = append(out, x.c)
	}
	return out, nil
}

// Do runs fn in a company transaction after checking the caller's membership and permission.
// Company id comes from the token (never the request). Membership is re-checked on every call.
func (s *Service) Do(ctx context.Context, cl auth.Claims, module, action string, fn func(tx pgx.Tx) error) (err error) {
	if cl.Company == uuid.Nil {
		return ErrNoCompany
	}
	if q, _ := ctx.Value(idemCtx{}).(*idemReq); q != nil && action != "view" && !q.done {
		run := fn
		fn = func(tx pgx.Tx) error {
			if err := q.claim(ctx, tx, cl); err != nil {
				return err
			}
			return run(tx)
		}
		defer func() { q.done = err == nil }()
	}
	if cl.Scopes != "" {
		if !apiAllowed(cl.Scopes, module, action) {
			return ErrForbidden
		}
		return s.System(ctx, cl.Company, fn)
	}
	return db.WithCompany(ctx, s.pool, cl.Company, func(tx pgx.Tx) error {
		cand := rbac.CandidatesCtx(ctx, module)
		var ok, suspended, support bool
		err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM company_members m JOIN role_permissions p ON p.role_id = m.role_id
			WHERE m.company_id = $1 AND m.account_id = $2 AND p.module = ANY($3) AND p.action = $4
			AND ($5::text = '' OR $5 = ANY(m.platforms))),
			(SELECT suspended_at IS NOT NULL FROM companies WHERE id = $1),
			EXISTS (SELECT 1 FROM company_members WHERE company_id = $1 AND account_id = $2 AND support_until IS NOT NULL)`,
			cl.Company, cl.Account, cand, action, rbac.PlatformCtx(ctx)).Scan(&ok, &suspended, &support)
		if err != nil {
			return err
		}
		if !ok || support && (rbac.SupportDenied(module, action) || len(cand) == 2 && rbac.SupportDenied(cand[1], action)) {
			return ErrForbidden
		}
		if suspended {
			return ErrSuspended
		}
		return fn(tx)
	})
}

// apiAllowed: scope kunci API → izin modul. "<modul>:read" = view, "<modul>:write" = create/edit, "master:read" = view COA/data perusahaan.
// Hapus dan setujui tidak pernah boleh lewat kunci API; satu-satunya pengecualian adalah mencabut anggota (api_members.go).
func apiAllowed(scopes, module, action string) bool {
	has := func(sc string) bool { return slices.Contains(strings.Fields(scopes), sc) }
	switch action {
	case "view":
		return has(module+":read") || ((module == "coa" || module == "company") && has("master:read"))
	case "create", "edit":
		return has(module + ":write")
	}
	return false
}

// System menjalankan fn atas nama perusahaan tanpa akun (kunci API): RLS tetap berlaku, perusahaan ditangguhkan ditolak.
func (s *Service) System(ctx context.Context, companyID uuid.UUID, fn func(tx pgx.Tx) error) error {
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		var suspended bool
		if err := tx.QueryRow(ctx, `SELECT suspended_at IS NOT NULL FROM companies WHERE id = $1`, companyID).Scan(&suspended); err != nil {
			return err
		}
		if suspended {
			return ErrSuspended
		}
		return fn(tx)
	})
}

type Step struct {
	Step      string     `json:"step"`
	DoneAt    *time.Time `json:"done_at"`
	Available bool       `json:"available"` // langkah COA/bank/periode aktif saat modulnya dibuat (R1)
}

// available steps grow as modules ship.
var availableSteps = map[string]bool{"business": true, "coa": true, "bank": true, "period": true}

func (s *Service) Get(ctx context.Context, cl auth.Claims) (c Company, steps []Step, err error) {
	err = s.Do(ctx, cl, "company", "view", func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT id, name, code, npwp, is_pkp, fiscal_year_start_month, company_type, group_company_name, created_at,
			(SELECT to_char(min(start_date), 'YYYY-MM-DD') FROM accounting_periods WHERE company_id = $1) FROM companies WHERE id = $1`, cl.Company).
			Scan(&c.ID, &c.Name, &c.Code, &c.NPWP, &c.IsPKP, &c.FiscalYearStartMonth, &c.CompanyType, &c.GroupCompanyName, &c.CreatedAt, &c.BooksStart); err != nil {
			return err
		}
		c.TaxEnabled = c.NPWP != nil
		rows, err := tx.Query(ctx, `SELECT step, done_at FROM company_onboarding WHERE company_id = $1
			ORDER BY array_position(ARRAY['business','coa','bank','period'], step)`, cl.Company)
		if err != nil {
			return err
		}
		steps, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (st Step, err error) {
			err = r.Scan(&st.Step, &st.DoneAt)
			st.Available = availableSteps[st.Step]
			return
		})
		return err
	})
	return
}

func (s *Service) Update(ctx context.Context, cl auth.Claims, in CompanyInput) (Company, error) {
	if err := in.normalize(); err != nil {
		return Company{}, err
	}
	err := s.Do(ctx, cl, "company", "edit", func(tx pgx.Tx) error {
		if s.cfg.SSOProvider == "hr" {
			var changed bool
			if err := tx.QueryRow(ctx, `SELECT hr_company_id IS NOT NULL AND (name <> $2 OR npwp IS DISTINCT FROM $3 OR $4 NOT IN ('', code)) FROM companies WHERE id = $1 FOR UPDATE`,
				cl.Company, in.Name, in.NPWP, in.Code).Scan(&changed); err != nil {
				return err
			}
			if changed {
				return ErrHRManaged
			}
		}
		if err := tx.QueryRow(ctx, `UPDATE companies SET name=$2, npwp=$3, is_pkp=$4, fiscal_year_start_month=$5, code=COALESCE(NULLIF($6,''), code) WHERE id=$1 RETURNING code`,
			cl.Company, in.Name, in.NPWP, in.IsPKP, in.FiscalYearStartMonth, in.Code).Scan(&in.Code); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "company.update", "company", cl.Company.String(), map[string]any{"name": in.Name, "code": in.Code})
	})
	return Company{ID: cl.Company, Name: in.Name, Code: in.Code, NPWP: in.NPWP, TaxEnabled: in.NPWP != nil, IsPKP: in.IsPKP, FiscalYearStartMonth: in.FiscalYearStartMonth}, err
}

type Member struct {
	AccountID uuid.UUID `json:"account_id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	RoleID    uuid.UUID `json:"role_id"`
	Role      string    `json:"role"`
	Platforms []string  `json:"platforms"` // desktop, web, mobile
}

type Invitation struct {
	ID        uuid.UUID `json:"id"`
	Email     string    `json:"email"`
	RoleID    uuid.UUID `json:"role_id"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (s *Service) Members(ctx context.Context, cl auth.Claims) (members []Member, invites []Invitation, err error) {
	err = s.Do(ctx, cl, "members", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.id, a.email, a.name, r.id, r.key, m.platforms FROM company_members m
			JOIN accounts a ON a.id = m.account_id JOIN roles r ON r.id = m.role_id WHERE m.company_id = $1 ORDER BY m.created_at`, cl.Company)
		if err != nil {
			return err
		}
		if members, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Member]); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `SELECT id, email, role_id, expires_at FROM invitations
			WHERE company_id = $1 AND accepted_at IS NULL AND expires_at > now() ORDER BY created_at`, cl.Company)
		if err != nil {
			return err
		}
		invites, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Invitation])
		return err
	})
	return
}

func (s *Service) roleOf(ctx context.Context, tx pgx.Tx, company, roleID uuid.UUID) (key string, err error) {
	err = tx.QueryRow(ctx, `SELECT key FROM roles WHERE id = $1 AND company_id = $2`, roleID, company).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrInvalid
	}
	return key, err
}

// Invite emails a single-use link. Only an owner may grant the owner role.
func (s *Service) Invite(ctx context.Context, cl auth.Claims, email string, roleID uuid.UUID) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if !strings.Contains(email, "@") || len(email) > 254 {
		return ErrInvalid
	}
	tok := uuid.NewString() + uuid.NewString()
	var company string
	err := s.Do(ctx, cl, "members", "create", func(tx pgx.Tx) error {
		key, err := s.roleOf(ctx, tx, cl.Company, roleID)
		if err != nil {
			return err
		}
		if key == "owner" && !s.isOwner(ctx, tx, cl) {
			return ErrForbidden
		}
		var org uuid.UUID
		if err = tx.QueryRow(ctx, `SELECT organization_id FROM companies WHERE id = $1`, cl.Company).Scan(&org); err != nil {
			return err
		}
		if err = s.checkPlanLimit(ctx, tx, org, "users"); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO invitations (company_id, email, role_id, token_hash, invited_by, expires_at) VALUES ($1,$2,$3,$4,$5,$6)`,
			cl.Company, email, roleID, hash(tok), cl.Account, time.Now().Add(7*24*time.Hour)); err != nil {
			return err
		}
		_ = tx.QueryRow(ctx, `SELECT name FROM companies WHERE id = $1`, cl.Company).Scan(&company)
		return activity.Log(ctx, tx, cl.Company, cl.Account, "member.invite", "invitation", email, map[string]any{"role": key})
	})
	if err != nil {
		return err
	}
	app := brand.Name(ctx, s.pool)
	body := fmt.Sprintf("Anda diundang ke perusahaan %q di %s.\nBuka tautan ini (berlaku 7 hari), masuk dengan email ini, lalu terima undangan:\n\n%s/accept-invite?token=%s\n", company, app, s.cfg.WebBaseURL, tok)
	if err := s.mail.Send(ctx, email, "Undangan "+app, body); err != nil {
		slog.Error("send invite", "err", err) // setelah commit; undangan bisa dikirim ulang
	}
	return nil
}

func (s *Service) isOwner(ctx context.Context, tx pgx.Tx, cl auth.Claims) bool {
	var ok bool
	_ = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM company_members m JOIN roles r ON r.id = m.role_id
		WHERE m.company_id = $1 AND m.account_id = $2 AND r.key = 'owner')`, cl.Company, cl.Account).Scan(&ok)
	return ok
}

func (s *Service) RevokeInvite(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.Do(ctx, cl, "members", "delete", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM invitations WHERE id = $1 AND company_id = $2 AND accepted_at IS NULL`, id, cl.Company)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "member.invite_revoke", "invitation", id.String(), map[string]any{})
	})
}

// Accept joins the caller to the invited company. The invite is bound to a verified email match.
func (s *Service) Accept(ctx context.Context, cl auth.Claims, token string) (uuid.UUID, error) {
	var companyID, roleID, inviteID uuid.UUID
	var email string
	err := s.pool.QueryRow(ctx, `SELECT id, company_id, role_id, email FROM invitations
		WHERE token_hash = $1 AND accepted_at IS NULL AND expires_at > now()`, hash(token)).Scan(&inviteID, &companyID, &roleID, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	} else if err != nil {
		return uuid.Nil, err
	}
	var mine string
	var verified bool
	if err := s.pool.QueryRow(ctx, `SELECT lower(email), email_verified_at IS NOT NULL FROM accounts WHERE id = $1`, cl.Account).Scan(&mine, &verified); err != nil {
		return uuid.Nil, err
	}
	if !verified || mine != email {
		return uuid.Nil, ErrForbidden
	}
	err = db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE invitations SET accepted_at = now() WHERE id = $1 AND accepted_at IS NULL`, inviteID)
		if err != nil || tag.RowsAffected() != 1 {
			return errors.Join(err, ErrNotFound)
		}
		if _, err = tx.Exec(ctx, `SELECT purge_support($1)`, cl.Account); err != nil {
			return err
		}
		// Undangan mengubah akses dukungan yang sedang berjalan menjadi anggota tetap.
		if _, err = tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1,$2,$3)
			ON CONFLICT (company_id, account_id) DO UPDATE SET role_id = EXCLUDED.role_id, support_until = NULL WHERE company_members.support_until IS NOT NULL`, companyID, cl.Account, roleID); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, cl.Account, "member.join", "member", cl.Account.String(), map[string]any{})
	})
	return companyID, err
}

func (s *Service) ChangeRole(ctx context.Context, cl auth.Claims, target, roleID uuid.UUID) error {
	return s.Do(ctx, cl, "members", "edit", func(tx pgx.Tx) error {
		newKey, err := s.roleOf(ctx, tx, cl.Company, roleID)
		if err != nil {
			return err
		}
		var oldKey string
		if err = tx.QueryRow(ctx, `SELECT r.key FROM company_members m JOIN roles r ON r.id = m.role_id WHERE m.company_id=$1 AND m.account_id=$2`, cl.Company, target).Scan(&oldKey); err != nil {
			return ErrNotFound
		}
		if (newKey == "owner" || oldKey == "owner") && !s.isOwner(ctx, tx, cl) {
			return ErrForbidden
		}
		if oldKey == "owner" && newKey != "owner" {
			if err = s.ensureAnotherOwner(ctx, tx, cl.Company, target); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, `UPDATE company_members SET role_id = $3,
			platforms = CASE WHEN $4 THEN $5::text[] ELSE platforms END WHERE company_id = $1 AND account_id = $2`, cl.Company, target, roleID, newKey == "owner", rbac.Platforms); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "member.role", "member", target.String(), map[string]any{"from": oldKey, "to": newKey})
	})
}

// SetPlatforms membatasi perangkat masuk seorang anggota. Pemilik selalu boleh dari semua perangkat agar tidak terkunci.
func (s *Service) SetPlatforms(ctx context.Context, cl auth.Claims, target uuid.UUID, platforms []string) error {
	slices.Sort(platforms)
	platforms = slices.Compact(platforms)
	if len(platforms) == 0 || slices.ContainsFunc(platforms, func(p string) bool { return !slices.Contains(rbac.Platforms, p) }) {
		return ErrInvalid
	}
	return s.Do(ctx, cl, "members", "edit", func(tx pgx.Tx) error {
		var key string
		if err := tx.QueryRow(ctx, `SELECT r.key FROM company_members m JOIN roles r ON r.id = m.role_id
			WHERE m.company_id = $1 AND m.account_id = $2 FOR UPDATE OF m`, cl.Company, target).Scan(&key); err != nil {
			return ErrNotFound
		}
		if key == "owner" {
			return ErrForbidden
		}
		if _, err := tx.Exec(ctx, `UPDATE company_members SET platforms = $3 WHERE company_id = $1 AND account_id = $2`, cl.Company, target, platforms); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "member.platforms", "member", target.String(), map[string]any{"platforms": platforms})
	})
}

func (s *Service) ensureAnotherOwner(ctx context.Context, tx pgx.Tx, company, leaving uuid.UUID) error {
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM company_members m JOIN roles r ON r.id = m.role_id
		WHERE m.company_id = $1 AND r.key = 'owner' AND m.account_id <> $2 AND m.support_until IS NULL`, company, leaving).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrConflict // perusahaan tidak boleh tanpa pemilik
	}
	return nil
}

func (s *Service) RemoveMember(ctx context.Context, cl auth.Claims, target uuid.UUID) error {
	return s.Do(ctx, cl, "members", "delete", func(tx pgx.Tx) error {
		var key string
		if err := tx.QueryRow(ctx, `SELECT r.key FROM company_members m JOIN roles r ON r.id = m.role_id WHERE m.company_id=$1 AND m.account_id=$2`, cl.Company, target).Scan(&key); err != nil {
			return ErrNotFound
		}
		if key == "owner" {
			if !s.isOwner(ctx, tx, cl) {
				return ErrForbidden
			}
			if err := s.ensureAnotherOwner(ctx, tx, cl.Company, target); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM company_members WHERE company_id=$1 AND account_id=$2`, cl.Company, target); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "member.remove", "member", target.String(), map[string]any{"role": key})
	})
}

type Role struct {
	ID          uuid.UUID    `json:"id"`
	Key         string       `json:"key"`
	System      bool         `json:"system"`
	Permissions []rbac.Perm2 `json:"permissions"`
}

func (s *Service) Roles(ctx context.Context, cl auth.Claims) (roles []Role, err error) {
	err = s.Do(ctx, cl, "members", "view", func(tx pgx.Tx) (err error) {
		roles, err = listRoles(ctx, tx, cl.Company)
		return err
	})
	return
}

func listRoles(ctx context.Context, tx pgx.Tx, companyID uuid.UUID) (roles []Role, err error) {
	rows, err := tx.Query(ctx, `SELECT id, key, system FROM roles WHERE company_id = $1 ORDER BY array_position($2::text[], key)`, companyID, rbac.RoleKeys)
	if err != nil {
		return nil, err
	}
	if roles, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (x Role, err error) {
		err = r.Scan(&x.ID, &x.Key, &x.System)
		x.Permissions = []rbac.Perm2{}
		return
	}); err != nil {
		return nil, err
	}
	prow, err := tx.Query(ctx, `SELECT role_id, module, action FROM role_permissions WHERE company_id = $1`, companyID)
	if err != nil {
		return nil, err
	}
	defer prow.Close()
	for prow.Next() {
		var rid uuid.UUID
		var p rbac.Perm2
		if err := prow.Scan(&rid, &p.Module, &p.Action); err != nil {
			return nil, err
		}
		for i := range roles {
			if roles[i].ID == rid {
				roles[i].Permissions = append(roles[i].Permissions, p)
			}
		}
	}
	for i := range roles {
		roles[i].Permissions = rbac.Effective(roles[i].Permissions)
	}
	return roles, prow.Err()
}

// SetPermissions replaces a role's permission set. The owner role is immutable.
func (s *Service) SetPermissions(ctx context.Context, cl auth.Claims, roleID uuid.UUID, perms []rbac.Perm2) error {
	for _, p := range perms {
		if !rbac.Valid(rbac.Perm(p)) {
			return ErrInvalid
		}
	}
	return s.Do(ctx, cl, "members", "edit", func(tx pgx.Tx) error {
		var key string
		var system bool
		if err := tx.QueryRow(ctx, `SELECT key, system FROM roles WHERE id = $1 AND company_id = $2`, roleID, cl.Company).Scan(&key, &system); err != nil {
			return ErrNotFound
		}
		if system {
			return ErrForbidden
		}
		if err := replacePerms(ctx, tx, cl.Company, roleID, perms); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "role.permissions", "role", key, map[string]any{"count": len(perms)})
	})
}

func replacePerms(ctx context.Context, tx pgx.Tx, companyID, roleID uuid.UUID, perms []rbac.Perm2) error {
	if _, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE role_id = $1`, roleID); err != nil {
		return err
	}
	for _, p := range perms {
		if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, company_id, module, action) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, roleID, companyID, p.Module, p.Action); err != nil {
			return err
		}
	}
	return nil
}

type Activity struct {
	ID       int64           `json:"id"`
	Account  *string         `json:"account"`
	Action   string          `json:"action"`
	Entity   string          `json:"entity"`
	EntityID string          `json:"entity_id"`
	Detail   json.RawMessage `json:"detail"`
	At       time.Time       `json:"at"`
}

// ActivityFilter: semua kolom opsional. Actions/Entities cocok persis atau berawalan "x." (mis. "journal.").
type ActivityFilter struct {
	Q                string
	User             string
	Actions, Entities []string
	From, To         *time.Time // To eksklusif
	Before           int64      // kursor: hanya id < Before
	Limit            int
}

func (s *Service) Activity(ctx context.Context, cl auth.Claims, f ActivityFilter) (out []Activity, err error) {
	if f.Limit < 1 || f.Limit > 500 {
		f.Limit = 100
	}
	err = s.Do(ctx, cl, "audit", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT l.id, a.email, l.action, l.entity, l.entity_id, l.detail, l.at FROM activity_log l
			LEFT JOIN accounts a ON a.id = l.account_id WHERE l.company_id = $1
			AND ($2 = '' OR l.action ILIKE '%'||$2||'%' OR l.entity ILIKE '%'||$2||'%' OR l.entity_id ILIKE '%'||$2||'%' OR l.detail::text ILIKE '%'||$2||'%' OR a.email ILIKE '%'||$2||'%')
			AND ($3 = '' OR a.email = $3)
			AND (cardinality($4::text[]) = 0 OR EXISTS (SELECT 1 FROM unnest($4::text[]) x WHERE l.action = x OR (right(x,1) = '.' AND l.action LIKE x||'%')))
			AND (cardinality($5::text[]) = 0 OR l.entity = ANY($5))
			AND ($6::timestamptz IS NULL OR l.at >= $6) AND ($7::timestamptz IS NULL OR l.at < $7)
			AND ($8 = 0 OR l.id < $8)
			ORDER BY l.id DESC LIMIT $9`, cl.Company, f.Q, f.User, nz(f.Actions), nz(f.Entities), f.From, f.To, f.Before, f.Limit)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Activity])
		return err
	})
	if out == nil {
		out = []Activity{}
	}
	return
}

func nz(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

type ActivityFacets struct {
	Actions  []Facet `json:"actions"`
	Entities []Facet `json:"entities"`
	Users    []Facet `json:"users"`
}
type Facet struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// ActivityFacets: nilai yang ada di log beserta jumlahnya, untuk mengisi filter.
func (s *Service) ActivityFacets(ctx context.Context, cl auth.Claims) (out ActivityFacets, err error) {
	out = ActivityFacets{[]Facet{}, []Facet{}, []Facet{}}
	err = s.Do(ctx, cl, "audit", "view", func(tx pgx.Tx) error {
		for col, dst := range map[string]*[]Facet{"l.action": &out.Actions, "l.entity": &out.Entities, "a.email": &out.Users} {
			rows, err := tx.Query(ctx, `SELECT COALESCE(`+col+`,'-'), count(*)::int FROM activity_log l LEFT JOIN accounts a ON a.id = l.account_id
				WHERE l.company_id = $1 GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 300`, cl.Company)
			if err != nil {
				return err
			}
			if *dst, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Facet]); err != nil {
				return err
			}
		}
		return nil
	})
	return
}

// checkPlanLimit enforces the subscription limits of the organization. Organizations without a
// subscription (older data) stay unrestricted. max_* = 0 means unlimited.
func (s *Service) checkPlanLimit(ctx context.Context, tx pgx.Tx, org uuid.UUID, kind string) error {
	if s.cfg.BillingOff() {
		return nil
	}
	var maxCompanies, maxUsers int
	var status string
	var expired bool
	err := tx.QueryRow(ctx, `SELECT p.max_companies, p.max_users, s.status,
		CASE WHEN s.status = 'trial' THEN COALESCE(s.trial_ends_at < now(), false)
		     WHEN s.status = 'active' THEN COALESCE(s.period_end < current_date, false)
		     ELSE false END
		FROM subscriptions s JOIN plans p ON p.id = s.plan_id WHERE s.organization_id = $1`, org).Scan(&maxCompanies, &maxUsers, &status, &expired)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if status == "canceled" || expired {
		return ErrPlanExpired
	}
	limit, table := maxCompanies, "companies"
	if kind == "users" {
		limit, table = maxUsers, "memberships"
	}
	if limit == 0 {
		return nil
	}
	var n int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM `+table+` WHERE organization_id = $1`, org).Scan(&n); err != nil {
		return err
	}
	if n >= limit {
		return ErrPlanLimit
	}
	return nil
}

func hash(tok string) string { return auth.Sha256Hex(tok) }

// IsUniqueViolation reports a duplicate-key error.
func IsUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

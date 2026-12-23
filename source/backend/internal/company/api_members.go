package company

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/db"
	"siak/internal/rbac"
)

// Anggota lewat API publik (scope members:write): sistem yang menjadi server SSO instalasi ini memberi dan mencabut akses.
// Pengecualian sadar dari "hapus tidak pernah boleh lewat kunci API" (apiAllowed): mencabut anggota tidak menghapus akun atau data.
var (
	ErrIssuerMismatch = errors.New("issuer_mismatch")
	ErrOwnerProtected = errors.New("owner_protected")
	ErrRoleNotFound   = errors.New("role_not_found")
)

type APIMemberInput struct {
	Issuer string `json:"issuer"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	Role   string `json:"role"`
}

type APIMember struct {
	Sub  string `json:"sub"`
	Role string `json:"role"`
}

type APIRole struct {
	Key string `json:"key"`
}

type APILogoutInput struct {
	Issuer string `json:"issuer"`
	SID    string `json:"sid"`
}

// APIRoles: peran yang bisa diberikan lewat API (tanpa owner).
func (s *Service) APIRoles(ctx context.Context, companyID uuid.UUID) (out []APIRole, err error) {
	err = s.System(ctx, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT key FROM roles WHERE company_id = $1 AND key <> 'owner' ORDER BY array_position($2::text[], key)`, companyID, rbac.RoleKeys)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[APIRole])
		return err
	})
	return
}

type APIRolePermissions struct {
	Key         string       `json:"key"`
	Permissions []rbac.Perm2 `json:"permissions"`
}

type APIPermissions struct {
	Roles []APIRolePermissions `json:"roles"`
	Tree  []rbac.Group         `json:"tree"`
}

type APIPermissionsInput struct {
	Permissions []rbac.Perm2 `json:"permissions"`
}

// APIRolePerms: izin tiap peran (tanpa owner) dan pohon izin yang tersedia (scope roles:write).
func (s *Service) APIRolePerms(ctx context.Context, companyID uuid.UUID) (APIPermissions, error) {
	out := APIPermissions{Roles: []APIRolePermissions{}, Tree: rbac.Tree}
	err := s.System(ctx, companyID, func(tx pgx.Tx) error {
		roles, err := listRoles(ctx, tx, companyID)
		for _, r := range roles {
			if !r.System {
				out.Roles = append(out.Roles, APIRolePermissions{Key: r.Key, Permissions: r.Permissions})
			}
		}
		return err
	})
	return out, err
}

// SetAPIRolePerms mengganti seluruh izin satu peran. Peran owner tidak bisa diubah.
func (s *Service) SetAPIRolePerms(ctx context.Context, companyID, keyID uuid.UUID, key string, perms []rbac.Perm2) error {
	if perms == nil { // isian tidak dikirim, bukan "hapus semua izin"
		return ErrInvalid
	}
	for _, p := range perms {
		if !rbac.Valid(rbac.Perm(p)) {
			return ErrInvalid
		}
	}
	return s.System(ctx, companyID, func(tx pgx.Tx) error {
		var id uuid.UUID
		var system bool
		err := tx.QueryRow(ctx, `SELECT id, system FROM roles WHERE company_id = $1 AND key = $2 FOR UPDATE`, companyID, key).Scan(&id, &system)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRoleNotFound
		} else if err != nil {
			return err
		}
		if system {
			return ErrOwnerProtected
		}
		if err := replacePerms(ctx, tx, companyID, id, perms); err != nil {
			return err
		}
		return logAPI(ctx, tx, companyID, keyID, "role.permissions", "role", key, map[string]any{"count": len(perms)})
	})
}

// logAPI mencatat log tanpa akun: pelakunya kunci API.
func logAPI(ctx context.Context, tx pgx.Tx, companyID, keyID uuid.UUID, action, entity, entityID string, detail map[string]any) error {
	var name string
	if err := tx.QueryRow(ctx, `SELECT name FROM api_keys WHERE id = $1 AND company_id = $2`, keyID, companyID).Scan(&name); err != nil {
		return err
	}
	detail["api_key"], detail["api_key_name"] = keyID, name
	return activity.Log(ctx, tx, companyID, uuid.Nil, action, entity, entityID, detail)
}

func (s *Service) checkIssuer(issuer string) error {
	if s.cfg.SSOIssuer == "" || issuer != s.cfg.SSOIssuer {
		return ErrIssuerMismatch
	}
	return nil
}

func validSub(sub string) bool { return strings.TrimSpace(sub) == sub && sub != "" && len(sub) <= 255 }

// PutAPIMember memberi akses atau mengubah peran pemilik identitas SSO (SSO_ISSUER, sub). Aman diulang.
func (s *Service) PutAPIMember(ctx context.Context, companyID, keyID uuid.UUID, sub string, in APIMemberInput) (APIMember, error) {
	if !validSub(sub) || len(in.Email) > 254 || len(in.Name) > 200 {
		return APIMember{}, ErrInvalid
	}
	if err := s.checkIssuer(in.Issuer); err != nil {
		return APIMember{}, err
	}
	if in.Role == "owner" {
		return APIMember{}, ErrOwnerProtected
	}
	err := s.System(ctx, companyID, func(tx pgx.Tx) error {
		var role uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM roles WHERE company_id = $1 AND key = $2`, companyID, in.Role).Scan(&role)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRoleNotFound
		} else if err != nil {
			return err
		}
		acct, err := auth.ResolveSSO(ctx, tx, in.Issuer, sub, in.Email, in.Name, false)
		if errors.Is(err, auth.ErrInvalidInput) {
			return ErrInvalid
		} else if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `SELECT purge_support($1)`, acct); err != nil {
			return err
		}
		var old string
		var support bool
		err = tx.QueryRow(ctx, `SELECT r.key, m.support_until IS NOT NULL FROM company_members m JOIN roles r ON r.id = m.role_id
			WHERE m.company_id = $1 AND m.account_id = $2 FOR UPDATE OF m`, companyID, acct).Scan(&old, &support)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if err != nil || support { // anggota baru; akses dukungan yang sedang berjalan menjadi anggota tetap (sama dengan Accept)
			var org uuid.UUID
			if err = tx.QueryRow(ctx, `SELECT organization_id FROM companies WHERE id = $1`, companyID).Scan(&org); err != nil {
				return err
			}
			if err = s.checkPlanLimit(ctx, tx, org, "users"); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1,$2,$3)
				ON CONFLICT (company_id, account_id) DO UPDATE SET role_id = EXCLUDED.role_id, support_until = NULL`, companyID, acct, role); err != nil {
				return err
			}
			return logAPI(ctx, tx, companyID, keyID, "member.join", "member", acct.String(), map[string]any{"role": in.Role, "sub": sub})
		}
		if old == "owner" {
			return ErrOwnerProtected
		}
		if old == in.Role {
			return nil
		}
		if _, err = tx.Exec(ctx, `UPDATE company_members SET role_id = $3 WHERE company_id = $1 AND account_id = $2`, companyID, acct, role); err != nil {
			return err
		}
		return logAPI(ctx, tx, companyID, keyID, "member.role", "member", acct.String(), map[string]any{"from": old, "to": in.Role, "sub": sub})
	})
	return APIMember{Sub: sub, Role: in.Role}, err
}

// apiAccount: akun pemilik identitas SSO; uuid.Nil bila belum pernah ada.
func (s *Service) apiAccount(ctx context.Context, tx pgx.Tx, sub string) (id uuid.UUID, err error) {
	err = tx.QueryRow(ctx, `SELECT account_id FROM account_identities WHERE issuer = $1 AND sub = $2`, s.cfg.SSOIssuer, sub).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, nil
	}
	return
}

// RemoveAPIMember mencabut keanggotaan di perusahaan pemilik kunci dan mengakhiri sesi SSO akun itu. Bukan anggota = berhasil.
// Akses dukungan bukan pemberian sistem luar, jadi tidak ikut dicabut. Berlaku juga bila perusahaan ditangguhkan.
func (s *Service) RemoveAPIMember(ctx context.Context, companyID, keyID uuid.UUID, sub, issuer string) error {
	if !validSub(sub) {
		return ErrInvalid
	}
	if err := s.checkIssuer(issuer); err != nil {
		return err
	}
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		acct, err := s.apiAccount(ctx, tx, sub)
		if err != nil || acct == uuid.Nil {
			return err
		}
		var key string
		err = tx.QueryRow(ctx, `SELECT r.key FROM company_members m JOIN roles r ON r.id = m.role_id
			WHERE m.company_id = $1 AND m.account_id = $2 AND m.support_until IS NULL FOR UPDATE OF m`, companyID, acct).Scan(&key)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		if key == "owner" {
			return ErrOwnerProtected
		}
		if _, err = tx.Exec(ctx, `DELETE FROM company_members WHERE company_id = $1 AND account_id = $2`, companyID, acct); err != nil {
			return err
		}
		n, err := auth.EndSSO(ctx, tx, acct, issuer, "")
		if err != nil {
			return err
		}
		return logAPI(ctx, tx, companyID, keyID, "member.remove", "member", acct.String(), map[string]any{"role": key, "sub": sub, "sessions": n})
	})
}

// LogoutAPIMember mengakhiri sesi SSO: hanya yang ber-sid itu, atau semuanya bila sid kosong. Hanya untuk akun yang menjadi
// anggota perusahaan pemilik kunci, atau dikeluarkan dari sana selama sesinya masih mungkin hidup (30 hari).
// Akun lain dijawab sama (berhasil, tanpa perubahan).
func (s *Service) LogoutAPIMember(ctx context.Context, companyID, keyID uuid.UUID, sub string, in APILogoutInput) error {
	if !validSub(sub) || len(in.SID) > 255 {
		return ErrInvalid
	}
	if err := s.checkIssuer(in.Issuer); err != nil {
		return err
	}
	return db.WithCompany(ctx, s.pool, companyID, func(tx pgx.Tx) error {
		acct, err := s.apiAccount(ctx, tx, sub)
		if err != nil || acct == uuid.Nil {
			return err
		}
		var related bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM company_members WHERE company_id = $1 AND account_id = $2 AND support_until IS NULL)
			OR EXISTS (SELECT 1 FROM activity_log WHERE company_id = $1 AND action = 'member.remove' AND entity_id = $2::text AND at > now() - interval '30 days')`,
			companyID, acct).Scan(&related); err != nil || !related {
			return err
		}
		n, err := auth.EndSSO(ctx, tx, acct, in.Issuer, in.SID)
		if err != nil || n == 0 {
			return err
		}
		return logAPI(ctx, tx, companyID, keyID, "member.sso_logout", "member", acct.String(), map[string]any{"sub": sub, "sessions": n})
	})
}

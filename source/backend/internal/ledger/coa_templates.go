package ledger

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/company"
)

// Templat COA: salinan COA milik satu perusahaan, bisa diterapkan ke COA kosong di perusahaan mana pun dalam organisasi yang sama
// asalkan akunnya juga berhak melihat COA perusahaan asalnya.
type COATemplate struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Accounts    int       `json:"accounts"` // jumlah akun
	CreatedAt   time.Time `json:"created_at"`
	CompanyID   uuid.UUID `json:"company_id"` // perusahaan asal
	CompanyName string    `json:"company_name"`
}

// eachOrgCompany menjalankan fn di tiap perusahaan seorganisasi yang COA-nya boleh dilihat akun ini, perusahaan aktif lebih dulu.
// Tiap perusahaan diperiksa lewat Do (keanggotaan, izin, RLS); yang tidak berhak atau ditangguhkan dilewati.
func (s *Service) eachOrgCompany(ctx context.Context, cl auth.Claims, fn func(tx pgx.Tx, id uuid.UUID, name string) error) error {
	type org struct {
		ID   uuid.UUID
		Name string
	}
	var list []org
	err := s.co.Do(ctx, cl, "coa", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT c.id, c.name FROM companies c WHERE c.organization_id = (SELECT organization_id FROM companies WHERE id = $1)
			AND (c.id = $1 OR EXISTS (SELECT 1 FROM company_members m WHERE m.company_id = c.id AND m.account_id = $2)) ORDER BY c.id <> $1, c.name`, cl.Company, cl.Account)
		if err != nil {
			return err
		}
		list, err = pgx.CollectRows(rows, pgx.RowToStructByPos[org])
		return err
	})
	if err != nil {
		return err
	}
	for _, c := range list {
		at := cl
		at.Company = c.ID
		err := s.co.Do(ctx, at, "coa", "view", func(tx pgx.Tx) error { return fn(tx, c.ID, c.Name) })
		if err != nil && !errors.Is(err, company.ErrForbidden) && !errors.Is(err, company.ErrSuspended) {
			return err
		}
	}
	return nil
}

func (s *Service) COATemplates(ctx context.Context, cl auth.Claims) (out []COATemplate, err error) {
	out = []COATemplate{}
	err = s.eachOrgCompany(ctx, cl, func(tx pgx.Tx, id uuid.UUID, name string) error {
		rows, err := tx.Query(ctx, `SELECT id, name, jsonb_array_length(accounts), created_at, $1::uuid, $2::text FROM coa_templates ORDER BY name`, id, name)
		if err != nil {
			return err
		}
		l, err := pgx.CollectRows(rows, pgx.RowToStructByPos[COATemplate])
		out = append(out, l...)
		return err
	})
	return
}

func (s *Service) SaveCOATemplate(ctx context.Context, cl auth.Claims, name string) (id uuid.UUID, err error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return uuid.Nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "coa", "create", func(tx pgx.Tx) error {
		var n int
		err := tx.QueryRow(ctx, `INSERT INTO coa_templates (company_id, name, accounts)
			SELECT $1, $2, jsonb_agg(to_jsonb(a) - 'id' - 'company_id' - 'parent_id' - 'created_at' - 'locked' || jsonb_build_object('parent', p.code) ORDER BY a.code)
			FROM gl_accounts a LEFT JOIN gl_accounts p ON p.id = a.parent_id HAVING count(*) > 0
			RETURNING id, jsonb_array_length(accounts)`, cl.Company, name).Scan(&id, &n)
		if errors.Is(err, pgx.ErrNoRows) { // COA kosong: tak ada yang disimpan
			return ErrInvalid
		} else if err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "coa.template_save", "coa", name, map[string]any{"id": id, "accounts": n})
	})
	return
}

func (s *Service) DeleteCOATemplate(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "coa", "delete", func(tx pgx.Tx) error {
		var name string
		if err := tx.QueryRow(ctx, `DELETE FROM coa_templates WHERE id = $1 RETURNING name`, id).Scan(&name); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "coa.template_delete", "coa", name, map[string]any{"id": id})
	})
}

// ApplyCOATemplate mengisi COA kosong dari templat tersimpan; aturannya sama dengan templat bawaan.
func (s *Service) ApplyCOATemplate(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	var name, accounts string
	var from uuid.UUID
	err := s.eachOrgCompany(ctx, cl, func(tx pgx.Tx, _ uuid.UUID, _ string) error {
		err := tx.QueryRow(ctx, `SELECT name, accounts::text, company_id FROM coa_templates WHERE id = $1`, id).Scan(&name, &accounts, &from)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	if err != nil {
		return err
	}
	if name == "" {
		return ErrNotFound
	}
	return s.co.Do(ctx, cl, "coa", "create", func(tx pgx.Tx) error {
		locked, err := emptyCOA(ctx, tx, cl.Company)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `INSERT INTO gl_accounts (company_id, code, name, class, is_group, is_cash_bank, active, currency, pl_section, is_contra, must_have, sys_key, subledger, depr_method, locked, noncurrent)
			SELECT $1, x.code, x.name, x.class, x.is_group, x.is_cash_bank, x.active, x.currency, x.pl_section, x.is_contra, x.must_have, x.sys_key, x.subledger, x.depr_method, $3, COALESCE(x.noncurrent, false)
			FROM jsonb_to_recordset($2::jsonb) AS x(code text, name text, class text, is_group bool, is_cash_bank bool, active bool, currency text, pl_section text,
				is_contra bool, must_have bool, sys_key text, subledger text, depr_method text, noncurrent bool) RETURNING currency`, cl.Company, accounts, locked)
		if err != nil {
			return err
		}
		curs, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, c := range curs {
			if err := enableCurrencyTx(ctx, tx, cl.Company, c); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE gl_accounts a SET parent_id = p.id FROM jsonb_to_recordset($1::jsonb) AS x(code text, parent text), gl_accounts p
			WHERE a.code = x.code AND p.code = x.parent`, accounts); err != nil {
			return err
		}
		if err := markCOA(ctx, tx, cl.Company); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "coa.template", "coa", name, map[string]any{"id": id, "accounts": len(curs), "from_company": from})
	})
}

// emptyCOA menolak COA yang sudah berisi dan memberi tahu apakah akun baru harus terkunci
// (anggota grup mewarisi COA dalam keadaan terkunci: tak bisa diubah/dihapus).
func emptyCOA(ctx context.Context, tx pgx.Tx, company uuid.UUID) (locked bool, err error) {
	var used bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM gl_accounts), company_type = 'group' FROM companies WHERE id = $1`, company).Scan(&used, &locked); err == nil && used {
		err = ErrCOANotEmpty
	}
	return
}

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
)

// Templat COA milik perusahaan: salinan COA yang bisa diterapkan lagi ke COA kosong (mis. setelah dibersihkan).
type COATemplate struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Accounts  int       `json:"accounts"` // jumlah akun
	CreatedAt time.Time `json:"created_at"`
}

func (s *Service) COATemplates(ctx context.Context, cl auth.Claims) (out []COATemplate, err error) {
	err = s.co.Do(ctx, cl, "coa", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, name, jsonb_array_length(accounts), created_at FROM coa_templates ORDER BY name`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[COATemplate])
		return err
	})
	if out == nil {
		out = []COATemplate{}
	}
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
	return s.co.Do(ctx, cl, "coa", "create", func(tx pgx.Tx) error {
		var name string
		if err := tx.QueryRow(ctx, `SELECT name FROM coa_templates WHERE id = $1`, id).Scan(&name); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		locked, err := emptyCOA(ctx, tx, cl.Company)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `INSERT INTO gl_accounts (company_id, code, name, class, is_group, is_cash_bank, active, currency, pl_section, is_contra, must_have, sys_key, subledger, depr_method, locked)
			SELECT $1, x.code, x.name, x.class, x.is_group, x.is_cash_bank, x.active, x.currency, x.pl_section, x.is_contra, x.must_have, x.sys_key, x.subledger, x.depr_method, $3
			FROM coa_templates t, jsonb_to_recordset(t.accounts) AS x(code text, name text, class text, is_group bool, is_cash_bank bool, active bool, currency text, pl_section text,
				is_contra bool, must_have bool, sys_key text, subledger text, depr_method text) WHERE t.id = $2 RETURNING currency`, cl.Company, id, locked)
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
		if _, err := tx.Exec(ctx, `UPDATE gl_accounts a SET parent_id = p.id FROM coa_templates t, jsonb_to_recordset(t.accounts) AS x(code text, parent text), gl_accounts p
			WHERE t.id = $1 AND a.code = x.code AND p.code = x.parent`, id); err != nil {
			return err
		}
		if err := markCOA(ctx, tx, cl.Company); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "coa.template", "coa", name, map[string]any{"id": id, "accounts": len(curs)})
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

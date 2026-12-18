// Package group: COA grup, pemetaan akun perusahaan ke akun grup, dan laporan gabungan satu organisasi (FR-CO-09…11).
// Tabel grup adalah tabel direktori (tanpa RLS), dijaga di sini: pemanggil harus owner/admin organisasi DAN
// anggota perusahaan yang disentuh dengan izin yang sesuai. Data buku tetap dibaca lewat db.WithCompany (RLS utuh).
package group

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/rbac"
	"siak/internal/db"
	"siak/internal/ledger"
)

var (
	ErrInvalid       = errors.New("invalid_input")
	ErrForbidden     = errors.New("forbidden")
	ErrNotFound      = errors.New("not_found")
	ErrNoCompany     = errors.New("no_company")
	ErrClassMismatch = errors.New("GROUP_CLASS_MISMATCH")
)

type Service struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

type orgCompany struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// scope resolves the organization of the active company, requires org owner/admin, and lists its companies.
func (s *Service) scope(ctx context.Context, cl auth.Claims) (org uuid.UUID, cos []orgCompany, err error) {
	return s.orgScope(ctx, cl, true)
}

// orgScope: adminOnly=false untuk laporan baca-saja (semua anggota organisasi; izin reports:view dicek per perusahaan).
func (s *Service) orgScope(ctx context.Context, cl auth.Claims, adminOnly bool) (org uuid.UUID, cos []orgCompany, err error) {
	if cl.Company == uuid.Nil {
		return org, nil, ErrNoCompany
	}
	var role string
	err = s.pool.QueryRow(ctx, `SELECT c.organization_id, COALESCE(m.role, '') FROM companies c
		LEFT JOIN memberships m ON m.organization_id = c.organization_id AND m.account_id = $2 WHERE c.id = $1`, cl.Company, cl.Account).Scan(&org, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return org, nil, ErrNoCompany
	}
	if err != nil {
		return
	}
	if role == "" || (adminOnly && role != "owner" && role != "admin") {
		return org, nil, ErrForbidden
	}
	rows, err := s.pool.Query(ctx, `SELECT id, name FROM companies WHERE organization_id = $1 ORDER BY name, id`, org)
	if err != nil {
		return
	}
	cos, err = pgx.CollectRows(rows, pgx.RowToStructByPos[orgCompany])
	return
}

// can checks company membership + permission inside that company's RLS transaction.
func (s *Service) can(ctx context.Context, cl auth.Claims, company uuid.UUID, module, action string, fn func(tx pgx.Tx) error) error {
	return db.WithCompany(ctx, s.pool, company, func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM company_members m JOIN role_permissions p ON p.role_id = m.role_id
			WHERE m.company_id = $1 AND m.account_id = $2 AND p.module = ANY($3) AND p.action = $4
			AND ($5::text = '' OR $5 = ANY(m.platforms)))`, company, cl.Account, rbac.CandidatesCtx(ctx, module), action, rbac.PlatformCtx(ctx)).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ErrForbidden
		}
		if fn == nil {
			return nil
		}
		return fn(tx)
	})
}

type Account struct {
	ID    uuid.UUID `json:"id"`
	Code  string    `json:"code"`
	Name  string    `json:"name"`
	Class string    `json:"class"`
}

type AccountInput struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Class     string `json:"class"`
	PlSection string `json:"pl_section"` // kosong: revenue/opex menurut kelas
}

func (s *Service) Accounts(ctx context.Context, cl auth.Claims) (out []Account, err error) {
	org, _, err := s.scope(ctx, cl)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT id, code, name, class FROM group_accounts WHERE organization_id = $1 ORDER BY code`, org)
	if err != nil {
		return nil, err
	}
	out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Account])
	if out == nil {
		out = []Account{}
	}
	return
}

func (s *Service) CreateAccount(ctx context.Context, cl auth.Claims, in AccountInput) (id uuid.UUID, err error) {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	valid := false
	for _, c := range ledger.Classes {
		valid = valid || c == in.Class
	}
	pl, plOK := ledger.PLSection(in.Class, in.PlSection)
	if in.Code == "" || len(in.Code) > 20 || in.Name == "" || len(in.Name) > 150 || !valid || !plOK {
		return uuid.Nil, ErrInvalid
	}
	org, _, err := s.scope(ctx, cl)
	if err != nil {
		return uuid.Nil, err
	}
	id = uuid.New()
	_, err = s.pool.Exec(ctx, `INSERT INTO group_accounts (id, organization_id, code, name, class, pl_section) VALUES ($1,$2,$3,$4,$5,NULLIF($6,''))`, id, org, in.Code, in.Name, in.Class, pl)
	return
}

// DeleteAccount menghapus akun grup milik organisasi pemanggil; pemetaannya ikut terlepas (akun perusahaan kembali "belum dipetakan").
func (s *Service) DeleteAccount(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	org, _, err := s.scope(ctx, cl)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM group_accounts WHERE id = $1 AND organization_id = $2`, id, org)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// CompanyAccount = akun satu perusahaan beserta pemetaannya (FR-CO-09: daftar akun semua perusahaan).
type CompanyAccount struct {
	CompanyID      uuid.UUID  `json:"company_id"`
	CompanyName    string     `json:"company_name"`
	ID             uuid.UUID  `json:"id"`
	Code           string     `json:"code"`
	Name           string     `json:"name"`
	Class          string     `json:"class"`
	GroupAccountID *uuid.UUID `json:"group_account_id"`
}

func (s *Service) CompanyAccounts(ctx context.Context, cl auth.Claims) ([]CompanyAccount, error) {
	_, cos, err := s.scope(ctx, cl)
	if err != nil {
		return nil, err
	}
	out := []CompanyAccount{}
	for _, c := range cos {
		err := s.can(ctx, cl, c.ID, "coa", "view", func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT a.id, a.code, a.name, a.class, m.group_account_id
				FROM gl_accounts a LEFT JOIN group_account_map m ON m.account_id = a.id
				WHERE NOT a.is_group AND a.active ORDER BY a.code`)
			if err != nil {
				return err
			}
			list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (x CompanyAccount, err error) {
				x.CompanyID, x.CompanyName = c.ID, c.Name
				err = r.Scan(&x.ID, &x.Code, &x.Name, &x.Class, &x.GroupAccountID)
				return
			})
			out = append(out, list...)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

type MapInput struct {
	CompanyID      uuid.UUID  `json:"company_id"`
	AccountID      uuid.UUID  `json:"account_id"`
	GroupAccountID *uuid.UUID `json:"group_account_id"` // nil = hapus pemetaan
}

// SetMapping maps (or unmaps) one company account. The class of both accounts must match.
func (s *Service) SetMapping(ctx context.Context, cl auth.Claims, in MapInput) error {
	org, cos, err := s.scope(ctx, cl)
	if err != nil {
		return err
	}
	in2 := false
	for _, c := range cos {
		in2 = in2 || c.ID == in.CompanyID
	}
	if !in2 {
		return ErrNotFound
	}
	if in.GroupAccountID != nil {
		var gclass string
		if err := s.pool.QueryRow(ctx, `SELECT class FROM group_accounts WHERE id = $1 AND organization_id = $2`, *in.GroupAccountID, org).Scan(&gclass); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		return s.can(ctx, cl, in.CompanyID, "settings", "edit", func(tx pgx.Tx) error {
			var class string
			if err := tx.QueryRow(ctx, `SELECT class FROM gl_accounts WHERE id = $1 AND NOT is_group`, in.AccountID).Scan(&class); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
			if class != gclass {
				return ErrClassMismatch
			}
			if _, err := tx.Exec(ctx, `INSERT INTO group_account_map (account_id, group_account_id) VALUES ($1,$2)
				ON CONFLICT (account_id) DO UPDATE SET group_account_id = EXCLUDED.group_account_id`, in.AccountID, *in.GroupAccountID); err != nil {
				return err
			}
			return activity.Log(ctx, tx, in.CompanyID, cl.Account, "group.map", "account", in.AccountID.String(), map[string]any{"group_account": in.GroupAccountID})
		})
	}
	return s.can(ctx, cl, in.CompanyID, "settings", "edit", func(tx pgx.Tx) error {
		var one int
		if err := tx.QueryRow(ctx, `SELECT 1 FROM gl_accounts WHERE id = $1`, in.AccountID).Scan(&one); err != nil { // lewat RLS
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM group_account_map WHERE account_id = $1`, in.AccountID); err != nil {
			return err
		}
		return activity.Log(ctx, tx, in.CompanyID, cl.Account, "group.unmap", "account", in.AccountID.String(), map[string]any{})
	})
}

// ---- Laporan gabungan ----

type CompanyAmount struct {
	CompanyID uuid.UUID    `json:"company_id"`
	Amount    ledger.Money `json:"amount"`
}

// Row = satu akun grup (atau kelompok "belum dipetakan" per kelas). Amount = debit - kredit (debit positif).
type Row struct {
	GroupAccountID *uuid.UUID      `json:"group_account_id"`
	Code           string          `json:"code"`
	Name           string          `json:"name"`
	Class          string          `json:"class"`
	Amount         ledger.Money    `json:"amount"`
	ByCompany      []CompanyAmount `json:"by_company"`
}

type Consolidated struct {
	From            string        `json:"from"`
	To              string        `json:"to"`
	Companies       []orgCompany  `json:"companies"`
	TrialBalance    []Row         `json:"trial_balance"` // semua akun, saldo kumulatif s/d `to`
	Income          []Row         `json:"income"`        // akun nominal, mutasi from..to, tanpa jurnal penutup
	TotalDebit      ledger.Money  `json:"total_debit"`
	TotalCredit     ledger.Money  `json:"total_credit"`
	Assets          ledger.Money  `json:"assets"`
	Liabilities     ledger.Money  `json:"liabilities"`
	Equity          ledger.Money  `json:"equity"` // akun ekuitas + laba berjalan
	CurrentEarnings ledger.Money  `json:"current_earnings"`
	NetProfit       ledger.Money  `json:"net_profit"` // laba bersih from..to
	Balanced        bool          `json:"balanced"`
	Unmapped        int           `json:"unmapped"`     // jumlah akun bersaldo yang belum dipetakan
	Eliminations    []Elimination `json:"eliminations"` // FR-CO-12; angka laporan di atas sudah setelah eliminasi
}

const q = `SELECT m.group_account_id, COALESCE(g.code, ''), COALESCE(g.name, ''), a.class, a.id,
	COALESCE(SUM(((l.debit - l.credit)*100)::bigint), 0)::bigint
	FROM journal_lines l JOIN journals j ON j.id = l.journal_id AND j.status = 'posted'
	JOIN gl_accounts a ON a.id = l.account_id
	LEFT JOIN group_account_map m ON m.account_id = a.id
	LEFT JOIN group_accounts g ON g.id = m.group_account_id
	WHERE NOT a.is_group AND `

func (s *Service) Consolidated(ctx context.Context, cl auth.Claims, from, to string, only []uuid.UUID) (out Consolidated, err error) {
	f, e1 := parseDate(from)
	t, e2 := parseDate(to)
	if e1 != nil || e2 != nil || t.Before(f) || f.Year() < 2000 || t.Year() > 2100 {
		return out, ErrInvalid
	}
	cos, err := s.readable(ctx, cl, only)
	if err != nil {
		return out, err
	}
	out.From, out.To, out.Companies = from, to, cos
	type key struct {
		group uuid.UUID
		class string
	}
	build := func() (map[key]*Row, func(c uuid.UUID, gid *uuid.UUID, code, name, class string, amt int64, unm map[uuid.UUID]bool, acct uuid.UUID)) {
		m := map[key]*Row{}
		return m, func(c uuid.UUID, gid *uuid.UUID, code, name, class string, amt int64, unm map[uuid.UUID]bool, acct uuid.UUID) {
			k := key{class: class}
			if gid != nil {
				k.group = *gid
			} else {
				code, name = "—", "Belum dipetakan ("+class+")"
				if amt != 0 {
					unm[acct] = true
				}
			}
			r := m[k]
			if r == nil {
				r = &Row{GroupAccountID: gid, Code: code, Name: name, Class: class}
				m[k] = r
			}
			r.Amount += ledger.Money(amt)
			for i := range r.ByCompany {
				if r.ByCompany[i].CompanyID == c {
					r.ByCompany[i].Amount += ledger.Money(amt)
					return
				}
			}
			r.ByCompany = append(r.ByCompany, CompanyAmount{c, ledger.Money(amt)})
		}
	}
	tbMap, addTB := build()
	incMap, addInc := build()
	unmapped := map[uuid.UUID]bool{}
	ics := map[uuid.UUID]icData{}
	for _, c := range cos {
		err = s.can(ctx, cl, c.ID, "reports", "view", func(tx pgx.Tx) error {
			scan := func(sql string, args []any, add func(uuid.UUID, *uuid.UUID, string, string, string, int64, map[uuid.UUID]bool, uuid.UUID)) error {
				rows, err := tx.Query(ctx, sql, args...)
				if err != nil {
					return err
				}
				defer rows.Close()
				for rows.Next() {
					var gid *uuid.UUID
					var code, name, class string
					var acct uuid.UUID
					var amt int64
					if err := rows.Scan(&gid, &code, &name, &class, &acct, &amt); err != nil {
						return err
					}
					add(c.ID, gid, code, name, class, amt, unmapped, acct)
				}
				return rows.Err()
			}
			// neraca saldo: kumulatif s/d `to`, termasuk jurnal penutup (saldo nominal tahun lalu nol, laba di ekuitas)
			if err := scan(q+`j.journal_date <= $1 GROUP BY m.group_account_id, g.code, g.name, a.class, a.id`, []any{t}, addTB); err != nil {
				return err
			}
			if d, err := collectIC(ctx, tx, f, t); err != nil {
				return err
			} else {
				ics[c.ID] = d
			}
			return scan(q+`a.class IN ('revenue','cogs','expense','other_revenue','other_expense') AND j.journal_date BETWEEN $1 AND $2
				AND j.kind <> 'closing' AND NOT EXISTS (SELECT 1 FROM journals c WHERE c.id = j.reverses_id AND c.kind = 'closing')
				GROUP BY m.group_account_id, g.code, g.name, a.class, a.id`, []any{f, t}, addInc)
		})
		if err != nil {
			return out, err
		}
	}
	out.Eliminations = eliminate(cos, ics)
	if out.Eliminations == nil {
		out.Eliminations = []Elimination{}
	}
	for _, e := range out.Eliminations {
		for _, l := range e.Lines {
			addTB(l.CompanyID, l.GroupAccountID, l.Code, l.Name, l.Class, int64(l.Amount), unmapped, l.acct)
			if l.Class != "asset" && l.Class != "liability" && l.Class != "equity" { // akun nominal juga masuk laba rugi
				addInc(l.CompanyID, l.GroupAccountID, l.Code, l.Name, l.Class, int64(l.Amount), unmapped, l.acct)
			}
		}
	}
	flat := func(m map[key]*Row) []Row {
		rows := make([]Row, 0, len(m))
		for _, r := range m {
			if r.Amount != 0 {
				rows = append(rows, *r)
			}
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Class != rows[j].Class {
				return classOrder(rows[i].Class) < classOrder(rows[j].Class)
			}
			return rows[i].Code < rows[j].Code
		})
		return rows
	}
	out.TrialBalance, out.Income = flat(tbMap), flat(incMap)
	for _, r := range out.TrialBalance {
		if r.Amount > 0 {
			out.TotalDebit += r.Amount
		} else {
			out.TotalCredit += -r.Amount
		}
		switch r.Class {
		case "asset":
			out.Assets += r.Amount
		case "liability":
			out.Liabilities += -r.Amount
		case "equity":
			out.Equity += -r.Amount
		default:
			out.CurrentEarnings += -r.Amount
		}
	}
	for _, r := range out.Income {
		out.NetProfit += -r.Amount
	}
	out.Equity += out.CurrentEarnings
	out.Balanced = out.TotalDebit == out.TotalCredit && out.Assets == out.Liabilities+out.Equity
	out.Unmapped = len(unmapped)
	return out, nil
}

func classOrder(c string) int {
	for i, x := range ledger.Classes {
		if x == c {
			return i
		}
	}
	return 99
}

func parseDate(s string) (time.Time, error) { return time.Parse("2006-01-02", s) }

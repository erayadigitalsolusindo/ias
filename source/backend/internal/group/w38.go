package group

import (
	"context"
	"net/http"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/ledger"
)

// readable: perusahaan organisasi yang boleh dibaca pemanggil (izin reports:view per perusahaan), opsional dipersempit `only`.
// Perusahaan tanpa izin dilewati; daftar yang dikembalikan menunjukkan apa yang benar-benar tergabung.
func (s *Service) readable(ctx context.Context, cl auth.Claims, only []uuid.UUID) ([]orgCompany, error) {
	_, cos, err := s.orgScope(ctx, cl, false)
	if err != nil {
		return nil, err
	}
	out := []orgCompany{}
	for _, c := range cos {
		if len(only) > 0 && !contains(only, c.ID) {
			continue
		}
		if s.can(ctx, cl, c.ID, "reports", "view", nil) == nil {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return nil, ErrForbidden
	}
	return out, nil
}

func contains(l []uuid.UUID, id uuid.UUID) bool {
	for _, x := range l {
		if x == id {
			return true
		}
	}
	return false
}

func onlyIDs(r *http.Request) (ids []uuid.UUID) {
	for _, p := range strings.Split(r.URL.Query().Get("companies"), ",") {
		if id, err := uuid.Parse(strings.TrimSpace(p)); err == nil {
			ids = append(ids, id)
		}
	}
	return
}

type OwnerByCompany struct {
	CompanyID  uuid.UUID    `json:"company_id"`
	Revenue    ledger.Money `json:"revenue"`
	Cost       ledger.Money `json:"cost"`
	StockValue ledger.Money `json:"stock_value"`
}

// OwnerRow = satu pemilik barang (atau barang milik sendiri) di seluruh perusahaan yang digabung.
// Margin = penjualan − bagian pemilik (titipan) atau HPP (milik sendiri): selisih yang menjadi hak perusahaan.
type OwnerRow struct {
	Key        string           `json:"key"`
	Name       string           `json:"name"`
	Own        bool             `json:"own"`
	SoldQty    float64          `json:"sold_qty"`
	Revenue    ledger.Money     `json:"revenue"`
	Cost       ledger.Money     `json:"cost"`
	Margin     ledger.Money     `json:"margin"`
	StockValue ledger.Money     `json:"stock_value"`
	ByCompany  []OwnerByCompany `json:"by_company"`
}

type OwnerReport struct {
	From, To  string       `json:"-"`
	Companies []orgCompany `json:"companies"`
	Rows      []OwnerRow   `json:"rows"`
	Revenue   ledger.Money `json:"revenue"`
	Cost      ledger.Money `json:"cost"`
	Margin    ledger.Money `json:"margin"`
}

// Owners: laporan gabungan per pemilik barang. Pemilik yang sama di beberapa perusahaan digabung lewat NPWP, atau nama bila NPWP kosong.
func (s *Service) Owners(ctx context.Context, cl auth.Claims, from, to string, only []uuid.UUID) (out OwnerReport, err error) {
	f, e1 := parseDate(from)
	t, e2 := parseDate(to)
	if e1 != nil || e2 != nil || t.Before(f) || f.Year() < 2000 || t.Year() > 2100 {
		return out, ErrInvalid
	}
	cos, err := s.readable(ctx, cl, only)
	if err != nil {
		return out, err
	}
	out.Companies, out.Rows = cos, []OwnerRow{}
	idx := map[string]*OwnerRow{}
	for _, c := range cos {
		err = s.can(ctx, cl, c.ID, "reports", "view", func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT COALESCE(p.npwp, ''), COALESCE(p.name, ''),
				COALESCE(-sum(m.qty*10000) FILTER (WHERE m.kind IN ('sale','sale_return') AND m.move_date >= $1),0)::bigint,
				COALESCE(sum(CASE WHEN m.move_date >= $1 AND m.kind='sale' THEN m.amount_ref WHEN m.move_date >= $1 AND m.kind='sale_return' THEN -m.amount_ref END)*100,0)::bigint,
				COALESCE(-sum(m.value*100) FILTER (WHERE m.kind IN ('sale','sale_return') AND m.move_date >= $1),0)::bigint,
				COALESCE(sum(m.value*100),0)::bigint
				FROM stock_moves m LEFT JOIN partners p ON p.id = m.consignor_id WHERE m.move_date <= $2 GROUP BY p.id`, f, t)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var npwp, name string
				var qty int64
				var rev, cost, stock ledger.Money
				if err := rows.Scan(&npwp, &name, &qty, &rev, &cost, &stock); err != nil {
					return err
				}
				key := "npwp:" + npwp
				if npwp == "" {
					key = "name:" + strings.ToLower(strings.TrimSpace(name))
				}
				r := idx[key]
				if r == nil {
					r = &OwnerRow{Key: key, Name: name, Own: name == "" && npwp == ""}
					idx[key] = r
				}
				r.SoldQty += float64(qty) / 1e4
				r.Revenue += rev
				r.Cost += cost
				r.StockValue += stock
				r.ByCompany = append(r.ByCompany, OwnerByCompany{c.ID, rev, cost, stock})
			}
			return rows.Err()
		})
		if err != nil {
			return out, err
		}
	}
	for _, r := range idx {
		r.Margin = r.Revenue - r.Cost
		if r.Revenue == 0 && r.Cost == 0 && r.StockValue == 0 {
			continue
		}
		out.Rows = append(out.Rows, *r)
		out.Revenue += r.Revenue
		out.Cost += r.Cost
	}
	out.Margin = out.Revenue - out.Cost
	sort.Slice(out.Rows, func(i, j int) bool {
		if out.Rows[i].Own != out.Rows[j].Own {
			return out.Rows[i].Own
		}
		return out.Rows[i].Name < out.Rows[j].Name
	})
	return out, nil
}

// AutoMap memetakan akun perusahaan yang belum dipetakan ke akun grup berkode sama dan sekelas; sisanya tetap manual.
func (s *Service) AutoMap(ctx context.Context, cl auth.Claims) (mapped, left int, err error) {
	org, cos, err := s.scope(ctx, cl)
	if err != nil {
		return
	}
	groups := map[string]uuid.UUID{} // code|class
	rows, err := s.pool.Query(ctx, `SELECT id, code, class FROM group_accounts WHERE organization_id = $1`, org)
	if err != nil {
		return
	}
	for rows.Next() {
		var id uuid.UUID
		var code, class string
		if err = rows.Scan(&id, &code, &class); err != nil {
			rows.Close()
			return
		}
		groups[code+"|"+class] = id
	}
	rows.Close()
	for _, c := range cos {
		err = s.can(ctx, cl, c.ID, "settings", "edit", func(tx pgx.Tx) error {
			ar, err := tx.Query(ctx, `SELECT a.id, a.code, a.class FROM gl_accounts a LEFT JOIN group_account_map m ON m.account_id = a.id
				WHERE NOT a.is_group AND a.active AND m.account_id IS NULL`)
			if err != nil {
				return err
			}
			type acc struct {
				id          uuid.UUID
				code, class string
			}
			var list []acc
			for ar.Next() {
				var a acc
				if err := ar.Scan(&a.id, &a.code, &a.class); err != nil {
					ar.Close()
					return err
				}
				list = append(list, a)
			}
			ar.Close()
			n := 0
			for _, a := range list {
				g, ok := groups[a.code+"|"+a.class]
				if !ok {
					left++
					continue
				}
				if _, err := tx.Exec(ctx, `INSERT INTO group_account_map (account_id, group_account_id) VALUES ($1,$2) ON CONFLICT (account_id) DO NOTHING`, a.id, g); err != nil {
					return err
				}
				n++
			}
			mapped += n
			if n == 0 {
				return nil
			}
			return activity.Log(ctx, tx, c.ID, cl.Account, "group.automap", "company", c.ID.String(), map[string]any{"mapped": n})
		})
		if err != nil {
			return 0, 0, err
		}
	}
	return
}

func (h *Handler) owners(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Owners(r.Context(), claims(r), r.URL.Query().Get("from"), r.URL.Query().Get("to"), onlyIDs(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, out)
}

func (h *Handler) autoMap(w http.ResponseWriter, r *http.Request) {
	m, l, err := h.svc.AutoMap(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]int{"mapped": m, "left": l})
}

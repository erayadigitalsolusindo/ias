package ledger

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"siak/internal/activity"
	"siak/internal/auth"
)

// Master barang/jasa (W11): satuan, kategori, barang/jasa. Bertenant (RLS).
// Baca: semua anggota ("company"/view). Tulis: modul "company" (submenu company.items / company.warehouses).

var ErrInUse = errors.New("IN_USE") // masih dipakai (FK)

func isFK(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23503"
}

func clean(s string, max int) (string, bool) {
	s = strings.TrimSpace(s)
	return s, s != "" && len(s) <= max
}

// ---- Satuan ----

type Unit struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
	Name string    `json:"name"`
}
type UnitInput struct{ Code, Name string }

func (s *Service) Units(ctx context.Context, cl auth.Claims) (out []Unit, err error) {
	err = s.co.Do(ctx, cl, "company", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, code, name FROM units ORDER BY code`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Unit])
		return err
	})
	if out == nil {
		out = []Unit{}
	}
	return
}

func (s *Service) SaveUnit(ctx context.Context, cl auth.Claims, id *uuid.UUID, in UnitInput) (uuid.UUID, error) {
	var ok1, ok2 bool
	in.Code, ok1 = clean(in.Code, 10)
	in.Name, ok2 = clean(in.Name, 50)
	if !ok1 || !ok2 {
		return uuid.Nil, ErrInvalid
	}
	return s.save(ctx, cl, id, "unit", in.Code,
		`INSERT INTO units (id, company_id, code, name) VALUES ($1,$2,$3,$4)`,
		`UPDATE units SET code=$3, name=$4 WHERE id=$1 AND company_id=$2`, in.Code, in.Name)
}

func (s *Service) DeleteUnit(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.remove(ctx, cl, id, "company", "unit", `DELETE FROM units WHERE id=$1`)
}

// ---- Kategori ----

type Category struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func (s *Service) Categories(ctx context.Context, cl auth.Claims) (out []Category, err error) {
	err = s.co.Do(ctx, cl, "company", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, name FROM item_categories ORDER BY name`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Category])
		return err
	})
	if out == nil {
		out = []Category{}
	}
	return
}

func (s *Service) SaveCategory(ctx context.Context, cl auth.Claims, id *uuid.UUID, name string) (uuid.UUID, error) {
	name, ok := clean(name, 100)
	if !ok {
		return uuid.Nil, ErrInvalid
	}
	return s.save(ctx, cl, id, "item_category", name,
		`INSERT INTO item_categories (id, company_id, name) VALUES ($1,$2,$3)`,
		`UPDATE item_categories SET name=$3 WHERE id=$1 AND company_id=$2`, name)
}

func (s *Service) DeleteCategory(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.remove(ctx, cl, id, "company", "item_category", `DELETE FROM item_categories WHERE id=$1`)
}

// ---- Barang/jasa ----

type Item struct {
	ID         uuid.UUID  `json:"id"`
	Code       string     `json:"code"`
	Name       string     `json:"name"`
	Kind       string     `json:"kind"`
	UnitID     *uuid.UUID `json:"unit_id"`
	CategoryID *uuid.UUID `json:"category_id"`
	SalePrice  Money      `json:"sale_price"`
	BuyPrice   Money      `json:"buy_price"`
	Active     bool       `json:"active"`
	TrackStock bool       `json:"track_stock"`
	InvAcct    *uuid.UUID `json:"inventory_account_id"`
	CogsAcct   *uuid.UUID `json:"cogs_account_id"`
	MinStock   float64    `json:"min_stock"`
	RevAcct    *uuid.UUID `json:"revenue_account_id"`
	Tracking   string     `json:"tracking"`
	Units      []ItemUnit `json:"units"`
}

type ItemInput struct {
	Code       string     `json:"code"`
	Name       string     `json:"name"`
	Kind       string     `json:"kind"`
	UnitID     *uuid.UUID `json:"unit_id"`
	CategoryID *uuid.UUID `json:"category_id"`
	SalePrice  Money      `json:"sale_price"`
	BuyPrice   Money      `json:"buy_price"`
	Active     *bool      `json:"active"`
	TrackStock bool       `json:"track_stock"`
	InvAcct    *uuid.UUID `json:"inventory_account_id"`
	CogsAcct   *uuid.UUID `json:"cogs_account_id"`
	MinStock   float64    `json:"min_stock"`
	RevAcct    *uuid.UUID `json:"revenue_account_id"`
	Tracking   string     `json:"tracking"`
}

func (s *Service) Items(ctx context.Context, cl auth.Claims, f MasterFilter, pg *Page) (out []Item, err error) {
	err = s.co.Do(ctx, cl, "company", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, `SELECT id, code, name, kind, unit_id, category_id,
			(sale_price*100)::bigint, (buy_price*100)::bigint, active, track_stock, inventory_account_id, cogs_account_id, min_stock::float8, revenue_account_id, tracking,
			COALESCE((SELECT jsonb_agg(jsonb_build_object('unit_id', u.unit_id, 'factor', u.factor::float8)) FROM item_units u WHERE u.item_id = items.id), '[]'::jsonb) FROM items
			WHERE ($1::uuid IS NULL OR id = $1) AND (active OR NOT $2) AND (track_stock OR NOT $3)`,
			"code, name, id", "code, name", false, []any{f.ID, f.Active, f.Track}, pgx.RowToStructByPos[Item],
			func(v Item) (string, string, uuid.UUID) { return v.Code, v.Name, v.ID })
		return err
	})
	if out == nil {
		out = []Item{}
	}
	return
}

func (s *Service) SaveItem(ctx context.Context, cl auth.Claims, id *uuid.UUID, in ItemInput) (uuid.UUID, error) {
	var ok1, ok2 bool
	in.Code, ok1 = clean(in.Code, 30)
	in.Name, ok2 = clean(in.Name, 150)
	if !ok1 || !ok2 || (in.Kind != "goods" && in.Kind != "service") || in.SalePrice < 0 || in.BuyPrice < 0 || !(in.MinStock >= 0) || in.MinStock > 1e9 ||
		(in.TrackStock && (in.Kind != "goods" || in.InvAcct == nil || in.CogsAcct == nil)) {
		return uuid.Nil, ErrInvalid
	}
	if in.Tracking == "" {
		in.Tracking = "none"
	}
	if (in.Tracking != "none" && in.Tracking != "batch" && in.Tracking != "serial") || (in.Tracking != "none" && !in.TrackStock) {
		return uuid.Nil, ErrInvalid
	}
	active := in.Active == nil || *in.Active
	action, mod := "create", "item"
	if id != nil {
		action = "edit"
	}
	nid := uuid.New()
	if id != nil {
		nid = *id
	}
	err := s.co.Do(ctx, cl, "company", action, func(tx pgx.Tx) error {
		var err error
		var tag pgconn.CommandTag
		// FK tidak tunduk pada RLS: pastikan satuan/kategori milik perusahaan ini (SELECT di bawah RLS).
		var okU, okC bool
		if err := tx.QueryRow(ctx, `SELECT ($1::uuid IS NULL OR EXISTS (SELECT 1 FROM units WHERE id=$1)),
			($2::uuid IS NULL OR EXISTS (SELECT 1 FROM item_categories WHERE id=$2))`, in.UnitID, in.CategoryID).Scan(&okU, &okC); err != nil {
			return err
		}
		if !okU || !okC {
			return ErrInvalid
		}
		if in.RevAcct != nil {
			var okR bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM gl_accounts WHERE id=$1 AND active AND NOT is_group AND class IN ('revenue','other_revenue'))`, in.RevAcct).Scan(&okR); err != nil {
				return err
			}
			if !okR {
				return ErrAccountInvalid
			}
		}
		if in.TrackStock {
			// akun persediaan = aset, HPP = hpp/beban; tak boleh berubah jadi non-stok atau ganti jenis bila sudah ada pergerakan.
			var okA bool
			if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM gl_accounts WHERE id=$1 AND active AND NOT is_group AND class='asset' AND NOT is_cash_bank) = 1
				AND (SELECT count(*) FROM gl_accounts WHERE id=$2 AND active AND NOT is_group AND class IN ('cogs','expense')) = 1`, in.InvAcct, in.CogsAcct).Scan(&okA); err != nil {
				return err
			}
			if !okA {
				return ErrAccountInvalid
			}
		}
		if id != nil {
			var used bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stock_moves WHERE item_id=$1)`, *id).Scan(&used); err != nil {
				return err
			}
			if used {
				var was bool
				var inv, cg *uuid.UUID
				var trk string
				if err := tx.QueryRow(ctx, `SELECT track_stock, inventory_account_id, cogs_account_id, tracking FROM items WHERE id=$1`, *id).Scan(&was, &inv, &cg, &trk); err != nil {
					return err
				}
				if !in.TrackStock || in.Kind != "goods" || *in.InvAcct != *inv || *in.CogsAcct != *cg || in.Tracking != trk {
					return ErrInUse
				}
			}
		}
		if id == nil {
			_, err = tx.Exec(ctx, `INSERT INTO items (id, company_id, code, name, kind, unit_id, category_id, sale_price, buy_price, active, track_stock, inventory_account_id, cogs_account_id, min_stock, revenue_account_id, tracking)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8::bigint/100.0,$9::bigint/100.0,$10,$11,$12,$13,$14,$15,$16)`,
				nid, cl.Company, in.Code, in.Name, in.Kind, in.UnitID, in.CategoryID, int64(in.SalePrice), int64(in.BuyPrice), active, in.TrackStock, stockAcct(in.TrackStock, in.InvAcct), stockAcct(in.TrackStock, in.CogsAcct), in.MinStock, in.RevAcct, in.Tracking)
		} else {
			tag, err = tx.Exec(ctx, `UPDATE items SET code=$3, name=$4, kind=$5, unit_id=$6, category_id=$7, sale_price=$8::bigint/100.0, buy_price=$9::bigint/100.0, active=$10,
				track_stock=$11, inventory_account_id=$12, cogs_account_id=$13, min_stock=$14, revenue_account_id=$15, tracking=$16 WHERE id=$1 AND company_id=$2`,
				nid, cl.Company, in.Code, in.Name, in.Kind, in.UnitID, in.CategoryID, int64(in.SalePrice), int64(in.BuyPrice), active, in.TrackStock, stockAcct(in.TrackStock, in.InvAcct), stockAcct(in.TrackStock, in.CogsAcct), in.MinStock, in.RevAcct, in.Tracking)
			if err == nil && tag.RowsAffected() == 0 {
				return ErrNotFound
			}
		}
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, mod+"."+action, mod, in.Code, map[string]any{"id": nid, "kind": in.Kind})
	})
	return nid, err
}

func (s *Service) DeleteItem(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.remove(ctx, cl, id, "company", "item", `DELETE FROM items WHERE id=$1`)
}

// ---- pembantu ----

// save menjalankan INSERT atau UPDATE; parameter query: $1 id, $2 company, lalu args; dengan log aktivitas.
func (s *Service) save(ctx context.Context, cl auth.Claims, id *uuid.UUID, obj, ref, ins, upd string, args ...any) (uuid.UUID, error) {
	nid, action := uuid.New(), "create"
	if id != nil {
		nid, action = *id, "edit"
	}
	err := s.co.Do(ctx, cl, "company", action, func(tx pgx.Tx) error {
		q := ins
		if id != nil {
			q = upd
		}
		a := append([]any{nid, cl.Company}, args...)
		tag, err := tx.Exec(ctx, q, a...)
		if err != nil {
			return err
		}
		if id != nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, obj+"."+action, obj, ref, map[string]any{"id": nid})
	})
	return nid, err
}

func (s *Service) remove(ctx context.Context, cl auth.Claims, id uuid.UUID, module, obj, del string) error {
	return s.co.Do(ctx, cl, module, "delete", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, del, id)
		if isFK(err) {
			return ErrInUse
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, obj+".delete", obj, id.String(), map[string]any{})
	})
}

// stockAcct: akun persediaan/HPP hanya disimpan untuk barang bertanda stok (constraint items_stock_accounts).
func stockAcct(track bool, id *uuid.UUID) *uuid.UUID {
	if !track {
		return nil
	}
	return id
}

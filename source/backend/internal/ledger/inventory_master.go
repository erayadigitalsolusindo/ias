package ledger

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// Konversi satuan dan BOM sederhana per barang (FR-IN-01, FR-IN-07). Tulis = izin company.items.

type ItemUnit struct {
	UnitID uuid.UUID `json:"unit_id"`
	Factor float64   `json:"factor"` // 1 satuan ini = factor × satuan dasar barang
}

type BOMLine struct {
	ComponentID uuid.UUID `json:"component_id"`
	Qty         float64   `json:"qty"` // per 1 satuan dasar induk
}

func (s *Service) SetItemUnits(ctx context.Context, cl auth.Claims, item uuid.UUID, in []ItemUnit) error {
	if len(in) > 20 {
		return ErrInvalid
	}
	seen := map[uuid.UUID]bool{}
	for _, u := range in {
		if seen[u.UnitID] || !(u.Factor > 0) || u.Factor > 1e9 {
			return ErrInvalid
		}
		seen[u.UnitID] = true
	}
	return s.co.Do(ctx, cl, "company", "edit", func(tx pgx.Tx) error {
		var base *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT unit_id FROM items WHERE id=$1 AND kind='goods'`, item).Scan(&base); err != nil {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM item_units WHERE item_id=$1`, item); err != nil {
			return err
		}
		for _, u := range in {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM units WHERE id=$1)`, u.UnitID).Scan(&ok); err != nil {
				return err
			}
			if !ok || (base != nil && u.UnitID == *base) {
				return ErrInvalid
			}
			if _, err := tx.Exec(ctx, `INSERT INTO item_units (company_id, item_id, unit_id, factor) VALUES ($1,$2,$3,$4)`, cl.Company, item, u.UnitID, u.Factor); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "item.units", "item", item.String(), map[string]any{"units": len(in)})
	})
}

func (s *Service) BOM(ctx context.Context, cl auth.Claims, parent uuid.UUID) (out []BOMLine, err error) {
	err = s.co.Do(ctx, cl, "company", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT component_id, qty::float8 FROM item_bom WHERE parent_id=$1 ORDER BY component_id`, parent)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[BOMLine])
		return err
	})
	if out == nil {
		out = []BOMLine{}
	}
	return
}

func (s *Service) SetBOM(ctx context.Context, cl auth.Claims, parent uuid.UUID, in []BOMLine) error {
	if len(in) > 50 {
		return ErrInvalid
	}
	seen := map[uuid.UUID]bool{}
	for _, l := range in {
		if seen[l.ComponentID] || l.ComponentID == parent || !(l.Qty >= 0.0001) || l.Qty > 1e9 {
			return ErrInvalid
		}
		seen[l.ComponentID] = true
	}
	return s.co.Do(ctx, cl, "company", "edit", func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM items WHERE id=$1 AND track_stock AND tracking='none')`, parent).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ErrInvalid
		}
		if _, err := tx.Exec(ctx, `DELETE FROM item_bom WHERE parent_id=$1`, parent); err != nil {
			return err
		}
		for _, l := range in {
			// komponen: barang stok milik perusahaan ini, tanpa batch/seri, bukan induk dari barang ini (hindari siklus langsung)
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM items WHERE id=$1 AND track_stock AND tracking='none')
				AND NOT EXISTS (SELECT 1 FROM item_bom WHERE parent_id=$1 AND component_id=$2)`, l.ComponentID, parent).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrInvalid
			}
			if _, err := tx.Exec(ctx, `INSERT INTO item_bom (company_id, parent_id, component_id, qty) VALUES ($1,$2,$3,$4)`, cl.Company, parent, l.ComponentID, l.Qty); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "item.bom", "item", parent.String(), map[string]any{"components": len(in)})
	})
}

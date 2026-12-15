package ledger

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// W36: pusat biaya/laba = label pada baris jurnal. Tidak menambah akun; laporan membaca label itu (lihat custom_reports.go).

type CostCenter struct {
	ID     uuid.UUID `json:"id"`
	Code   string    `json:"code"`
	Name   string    `json:"name"`
	Kind   string    `json:"kind"` // cost | profit
	Active bool      `json:"active"`
}

type CostCenterInput struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Active *bool  `json:"active"`
}

func (in *CostCenterInput) normalize() error {
	in.Code, in.Name = strings.ToUpper(strings.TrimSpace(in.Code)), strings.TrimSpace(in.Name)
	if in.Code == "" || len(in.Code) > 20 || in.Name == "" || len(in.Name) > 100 || in.Kind != "cost" && in.Kind != "profit" {
		return ErrInvalid
	}
	return nil
}

// checkCostCenters: setiap pusat pada baris harus milik perusahaan (lewat RLS). FK melewati RLS, jadi diperiksa di sini.
// Pusat nonaktif hanya disembunyikan dari pilihan UI; jurnal lama (mis. jurnal balik) tetap boleh memakainya.
func checkCostCenters(ctx context.Context, tx pgx.Tx, lines []Line) error {
	set := map[uuid.UUID]bool{}
	for _, l := range lines {
		if l.CostCenterID != nil {
			set[*l.CostCenterID] = true
		}
	}
	if len(set) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM cost_centers WHERE id = ANY($1)`, ids).Scan(&n); err != nil {
		return err
	}
	if n != len(ids) {
		return ErrInvalid
	}
	return nil
}

func (s *Service) CostCenters(ctx context.Context, cl auth.Claims) (out []CostCenter, err error) {
	out = []CostCenter{}
	err = s.co.Do(ctx, cl, "coa", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, code, name, kind, active FROM cost_centers ORDER BY code`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[CostCenter])
		return err
	})
	if out == nil {
		out = []CostCenter{}
	}
	return
}

func (s *Service) CreateCostCenter(ctx context.Context, cl auth.Claims, in CostCenterInput) (id uuid.UUID, err error) {
	if err = in.normalize(); err != nil {
		return
	}
	id = uuid.New()
	err = s.co.Do(ctx, cl, "coa", "create", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO cost_centers (id, company_id, code, name, kind) VALUES ($1,$2,$3,$4,$5)`, id, cl.Company, in.Code, in.Name, in.Kind); err != nil {
			return err // pelanggaran unik dipetakan fail()
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "cost_center.create", "cost_center", id.String(), map[string]any{"code": in.Code})
	})
	return
}

func (s *Service) UpdateCostCenter(ctx context.Context, cl auth.Claims, id uuid.UUID, in CostCenterInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	active := in.Active == nil || *in.Active
	return s.co.Do(ctx, cl, "coa", "edit", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE cost_centers SET code=$2, name=$3, kind=$4, active=$5 WHERE id=$1`, id, in.Code, in.Name, in.Kind, active)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "cost_center.update", "cost_center", id.String(), nil)
	})
}

// DeleteCostCenter: hanya yang belum dipakai baris jurnal; selain itu nonaktifkan.
func (s *Service) DeleteCostCenter(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "coa", "delete", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM cost_centers WHERE id=$1`, id)
		if isFK(err) {
			return ErrInUse
		} else if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "cost_center.delete", "cost_center", id.String(), nil)
	})
}

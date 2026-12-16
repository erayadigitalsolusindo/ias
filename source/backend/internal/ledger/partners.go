package ledger

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// Master mitra (W9): pelanggan dan pemasok. Tabel bertenant (RLS). Modul izin mengikuti jenisnya:
// pelanggan -> sales, pemasok -> purchase. Modul transaksi baru menyusul di W11+.

type Partner struct {
	ID                 uuid.UUID  `json:"id"`
	Kind               string     `json:"kind"`
	Code               string     `json:"code"`
	Name               string     `json:"name"`
	NPWP               *string    `json:"npwp"`
	Email              *string    `json:"email"`
	Phone              *string    `json:"phone"`
	Address            *string    `json:"address"`
	Active             bool       `json:"active"`
	AffiliateCompanyID *uuid.UUID `json:"affiliate_company_id"`
}

type PartnerInput struct {
	Kind               string     `json:"kind"`
	Code               string     `json:"code"`
	Name               string     `json:"name"`
	NPWP               *string    `json:"npwp"`
	Email              *string    `json:"email"`
	Phone              *string    `json:"phone"`
	Address            *string    `json:"address"`
	Active             *bool      `json:"active"`
	AffiliateCompanyID *uuid.UUID `json:"affiliate_company_id"` // perusahaan saudara (FR-CO-12); nil = bukan afiliasi
}

func partnerModule(kind string) string {
	if kind == "supplier" {
		return "purchase"
	}
	return "sales"
}

func cleanPtr(s *string, max int) (*string, bool) {
	if s == nil {
		return nil, true
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil, true
	}
	if len(v) > max {
		return nil, false
	}
	return &v, true
}

func (in *PartnerInput) normalize() error {
	in.Kind, in.Code, in.Name = strings.TrimSpace(in.Kind), strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	if in.Kind != "customer" && in.Kind != "supplier" {
		return ErrInvalid
	}
	if in.Code == "" || len(in.Code) > 30 || in.Name == "" || len(in.Name) > 150 {
		return ErrInvalid
	}
	var ok bool
	if in.NPWP, ok = cleanPtr(in.NPWP, 30); !ok {
		return ErrInvalid
	}
	if in.NPWP != nil {
		d := nonDigits.ReplaceAllString(*in.NPWP, "")
		if len(d) != 15 && len(d) != 16 {
			return ErrInvalid
		}
		in.NPWP = &d
	}
	if in.Email, ok = cleanPtr(in.Email, 254); !ok {
		return ErrInvalid
	}
	if in.Email != nil && !strings.Contains(*in.Email, "@") {
		return ErrInvalid
	}
	if in.Phone, ok = cleanPtr(in.Phone, 30); !ok {
		return ErrInvalid
	}
	if in.Address, ok = cleanPtr(in.Address, 500); !ok {
		return ErrInvalid
	}
	return nil
}

func insertPartnerTx(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, in PartnerInput) (uuid.UUID, error) {
	id := uuid.New()
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	if err := checkAffiliate(ctx, tx, companyID, in.AffiliateCompanyID); err != nil {
		return uuid.Nil, err
	}
	_, err := tx.Exec(ctx, `INSERT INTO partners (id, company_id, kind, code, name, npwp, email, phone, address, active, affiliate_company_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		id, companyID, in.Kind, in.Code, in.Name, in.NPWP, in.Email, in.Phone, in.Address, active, in.AffiliateCompanyID)
	return id, err
}

// MasterFilter menyaring daftar mitra dan barang; kosong = semua.
type MasterFilter struct {
	ID     *uuid.UUID
	Active bool
	Track  bool // hanya barang yang stoknya dilacak
}

func masterFilter(r *http.Request) (f MasterFilter, err error) {
	if s := r.URL.Query().Get("id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			return f, ErrInvalid
		}
		f.ID = &id
	}
	f.Active = r.URL.Query().Get("active") == "true"
	return
}

func (s *Service) Partners(ctx context.Context, cl auth.Claims, kind string, f MasterFilter, pg *Page) (out []Partner, err error) {
	if kind != "" && kind != "customer" && kind != "supplier" {
		return nil, ErrInvalid
	}
	mod := "sales"
	if kind == "supplier" {
		mod = "purchase"
	}
	err = s.co.Do(ctx, cl, mod, "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, `SELECT id, kind, code, name, npwp, email, phone, address, active, affiliate_company_id FROM partners
			WHERE ($1 = '' OR kind = $1) AND ($2::uuid IS NULL OR id = $2) AND (active OR NOT $3)`,
			"kind, code, id", "code, name, npwp, email, phone", false, []any{kind, f.ID, f.Active}, pgx.RowToStructByPos[Partner],
			func(v Partner) (string, string, uuid.UUID) { return v.Kind, v.Code, v.ID })
		return err
	})
	if out == nil {
		out = []Partner{}
	}
	return
}

func (s *Service) CreatePartner(ctx context.Context, cl auth.Claims, in PartnerInput) (id uuid.UUID, err error) {
	if err = in.normalize(); err != nil {
		return uuid.Nil, err
	}
	err = s.co.Do(ctx, cl, partnerModule(in.Kind), "create", func(tx pgx.Tx) error {
		var e error
		if id, e = insertPartnerTx(ctx, tx, cl.Company, in); e != nil {
			return e
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "partner.create", "partner", in.Code, map[string]any{"id": id, "kind": in.Kind})
	})
	return
}

func (s *Service) UpdatePartner(ctx context.Context, cl auth.Claims, id uuid.UUID, in PartnerInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	return s.co.Do(ctx, cl, partnerModule(in.Kind), "edit", func(tx pgx.Tx) error {
		active := true
		if in.Active != nil {
			active = *in.Active
		}
		if err := checkAffiliate(ctx, tx, cl.Company, in.AffiliateCompanyID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE partners SET kind=$3, code=$4, name=$5, npwp=$6, email=$7, phone=$8, address=$9, active=$10, affiliate_company_id=$11
			WHERE id=$1 AND company_id=$2`,
			id, cl.Company, in.Kind, in.Code, in.Name, in.NPWP, in.Email, in.Phone, in.Address, active, in.AffiliateCompanyID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "partner.update", "partner", in.Code, map[string]any{"id": id, "active": active})
	})
}

// DeletePartner reads the kind first (any member may view), then checks delete on the matching module.
func (s *Service) DeletePartner(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	var kind string
	err := s.co.Do(ctx, cl, "company", "view", func(tx pgx.Tx) error {
		e := tx.QueryRow(ctx, `SELECT kind FROM partners WHERE id=$1`, id).Scan(&kind)
		if errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return e
	})
	if err != nil {
		return err
	}
	return s.co.Do(ctx, cl, partnerModule(kind), "delete", func(tx pgx.Tx) error {
		var code string
		if err := tx.QueryRow(ctx, `SELECT code FROM partners WHERE id=$1`, id).Scan(&code); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM partners WHERE id=$1`, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "partner.delete", "partner", code, map[string]any{"id": id})
	})
}

// checkAffiliate: perusahaan afiliasi harus saudara (organisasi sama) dan bukan perusahaan itu sendiri.
func checkAffiliate(ctx context.Context, tx pgx.Tx, company uuid.UUID, aff *uuid.UUID) error {
	if aff == nil {
		return nil
	}
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM companies a JOIN companies b ON b.organization_id = a.organization_id
		WHERE a.id = $1 AND b.id = $2 AND a.id <> b.id)`, *aff, company).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrInvalid
	}
	return nil
}

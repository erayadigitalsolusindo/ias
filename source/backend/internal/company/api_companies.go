package company

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/db"
)

// Perusahaan dari Eraya HR (SSO_PROVIDER=hr): dibuat atau ditautkan sekali, lalu nama, kode, dan NPWP mengikuti HR.
var (
	ErrHRLinked  = errors.New("company_linked") // perusahaan IAS itu sudah dipakai perusahaan HR lain
	ErrHRManaged = errors.New("MANAGED_BY_HR")  // nama, kode, NPWP diubah di HR
)

type APIOwner struct {
	Sub   string `json:"sub"`
	Email string `json:"email"`
	Name  string `json:"name"`
}

type APICompanyInput struct {
	Issuer string `json:"issuer"`
	// Perusahaan IAS yang sudah ada dan mau ditautkan; HR sudah membuktikannya dengan kunci API perusahaan itu.
	CompanyID *uuid.UUID   `json:"company_id"`
	Siblings  []uuid.UUID  `json:"siblings"` // perusahaan HR lain di organisasi yang sama: menentukan organisasi IAS
	Owner     APIOwner     `json:"owner"`    // pemilik bila perusahaan dibuat baru
	Company   CompanyInput `json:"company"`
}

type APICompany struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Code   string    `json:"code"`
	NPWP   *string   `json:"npwp"`
	KeyID  string    `json:"key_id,omitempty"` // hanya bila HR belum memegang kunci API perusahaan ini
	Secret string    `json:"secret,omitempty"`
}

// PutHRCompany membuat, menautkan, atau memperbarui perusahaan milik perusahaan HR hrID. Aman diulang.
// Kode dan NPWP yang kosong di HR tidak menghapus isian IAS.
func (s *Service) PutHRCompany(ctx context.Context, hrID uuid.UUID, in APICompanyInput) (out APICompany, err error) {
	if err = s.checkIssuer(in.Issuer); err != nil {
		return
	}
	if err = in.Company.normalize(); err != nil {
		return
	}
	id := in.CompanyID
	if id == nil {
		var old uuid.UUID
		err = s.pool.QueryRow(ctx, `SELECT id FROM companies WHERE hr_company_id = $1`, hrID).Scan(&old)
		if errors.Is(err, pgx.ErrNoRows) {
			return s.createHRCompany(ctx, hrID, in)
		} else if err != nil {
			return
		}
		id = &old
	}
	err = db.WithCompany(ctx, s.pool, *id, func(tx pgx.Tx) error {
		var was APICompany
		var linked *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT name, code, npwp, hr_company_id FROM companies WHERE id = $1 FOR UPDATE`, *id).Scan(&was.Name, &was.Code, &was.NPWP, &linked)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if linked != nil && *linked != hrID {
			return ErrHRLinked
		}
		// HR memindahkan tautan ke perusahaan IAS lain: tautan lama dilepas, bukunya tetap ada.
		if _, err = tx.Exec(ctx, `UPDATE companies SET hr_company_id = NULL WHERE hr_company_id = $1 AND id <> $2`, hrID, *id); err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, `UPDATE companies SET hr_company_id = $2, name = $3, code = COALESCE(NULLIF($4,''), code), npwp = COALESCE($5, npwp)
			WHERE id = $1 RETURNING id, name, code, npwp`, *id, hrID, in.Company.Name, in.Company.Code, in.Company.NPWP).Scan(&out.ID, &out.Name, &out.Code, &out.NPWP); err != nil {
			return err
		}
		same := was.NPWP == out.NPWP || was.NPWP != nil && out.NPWP != nil && *was.NPWP == *out.NPWP
		if linked != nil && was.Name == out.Name && was.Code == out.Code && same {
			return nil
		}
		return activity.Log(ctx, tx, *id, uuid.Nil, "company.update", "company", id.String(),
			map[string]any{"name": out.Name, "code": out.Code, "from_name": was.Name, "from_code": was.Code, "source": "eraya_hr"})
	})
	return
}

func (s *Service) createHRCompany(ctx context.Context, hrID uuid.UUID, in APICompanyInput) (out APICompany, err error) {
	if !validSub(in.Owner.Sub) || len(in.Owner.Name) > 200 {
		return out, ErrInvalid
	}
	co := in.Company
	if co.Code == "" {
		co.Code = initials(co.Name)
	}
	out = APICompany{ID: uuid.New(), Name: co.Name, Code: co.Code, NPWP: co.NPWP}
	err = db.WithCompany(ctx, s.pool, out.ID, func(tx pgx.Tx) error {
		acct, err := auth.ResolveSSO(ctx, tx, in.Issuer, in.Owner.Sub, in.Owner.Email, in.Owner.Name, false)
		if errors.Is(err, auth.ErrInvalidInput) {
			return ErrInvalid
		} else if err != nil {
			return err
		}
		var org uuid.UUID
		err = tx.QueryRow(ctx, `SELECT organization_id FROM companies WHERE hr_company_id = ANY($1) ORDER BY created_at LIMIT 1`, in.Siblings).Scan(&org)
		if errors.Is(err, pgx.ErrNoRows) {
			org, err = ownOrg(ctx, tx, acct, co.Name)
		}
		if err != nil {
			return err
		}
		if err = s.insert(ctx, tx, out.ID, org, acct, co); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE companies SET hr_company_id = $2 WHERE id = $1`, out.ID, hrID)
		return err
	})
	return
}

// HROwner: pemilik tertua perusahaan, dicatat sebagai pembuat kunci API yang diterbitkan untuk HR.
func (s *Service) HROwner(ctx context.Context, tx pgx.Tx, companyID uuid.UUID) (id uuid.UUID, err error) {
	err = tx.QueryRow(ctx, `SELECT m.account_id FROM company_members m JOIN roles r ON r.id = m.role_id
		WHERE m.company_id = $1 AND r.key = 'owner' AND m.support_until IS NULL ORDER BY m.created_at LIMIT 1`, companyID).Scan(&id)
	return
}

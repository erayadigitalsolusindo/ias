package ledger

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// Profil pajak perusahaan + aturan/kode pajak (W11). Modul pajak hanya aktif bila perusahaan ber-NPWP (tax_enabled).
// Aturan & kode = data global bertanggal berlaku, dikelola operator; di sini hanya dibaca.

var ErrTaxDisabled = errors.New("TAX_DISABLED")

var nitkuRe = regexp.MustCompile(`^[0-9]{22}$`)

type TaxProfile struct {
	TaxEnabled bool    `json:"tax_enabled"`
	NPWP       *string `json:"npwp"`
	IsPKP      bool    `json:"is_pkp"`
	NITKU      *string `json:"nitku"`
	TaxAddress *string `json:"tax_address"`
	PKPSince   *string `json:"pkp_since"`
}

type TaxProfileInput struct {
	NITKU      *string `json:"nitku"`
	TaxAddress *string `json:"tax_address"`
	PKPSince   *string `json:"pkp_since"`
}

// TaxProfile boleh dibaca semua anggota (modul company/view): dipakai layar pajak dan profil,
// sedangkan pengubahannya tetap butuh settings/edit lewat SaveTaxProfile.
func (s *Service) TaxProfile(ctx context.Context, cl auth.Claims) (p TaxProfile, err error) {
	err = s.co.Do(ctx, cl, "company", "view", func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT npwp, is_pkp FROM companies WHERE id=$1`, cl.Company).Scan(&p.NPWP, &p.IsPKP); err != nil {
			return err
		}
		p.TaxEnabled = p.NPWP != nil
		err := tx.QueryRow(ctx, `SELECT nitku, tax_address, to_char(pkp_since,'YYYY-MM-DD') FROM company_tax_profiles`).Scan(&p.NITKU, &p.TaxAddress, &p.PKPSince)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return
}

func (s *Service) SaveTaxProfile(ctx context.Context, cl auth.Claims, in TaxProfileInput) error {
	var ok bool
	if in.NITKU, ok = cleanPtr(in.NITKU, 22); !ok || in.NITKU != nil && !nitkuRe.MatchString(*in.NITKU) {
		return ErrInvalid
	}
	if in.TaxAddress, ok = cleanPtr(in.TaxAddress, 500); !ok {
		return ErrInvalid
	}
	var since *time.Time
	if in.PKPSince, ok = cleanPtr(in.PKPSince, 10); !ok {
		return ErrInvalid
	}
	if in.PKPSince != nil {
		d, err := parseDate(*in.PKPSince)
		if err != nil || d.Year() < 1990 || d.Year() > 2100 {
			return ErrInvalid
		}
		since = &d
	}
	return s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		var npwp *string
		if err := tx.QueryRow(ctx, `SELECT npwp FROM companies WHERE id=$1`, cl.Company).Scan(&npwp); err != nil {
			return err
		}
		if npwp == nil {
			return ErrTaxDisabled
		}
		// NITKU = NPWP 16 digit + 6 digit kode lokasi; NPWP lama 15 digit diberi awalan 0.
		if in.NITKU != nil {
			n16 := *npwp
			if len(n16) == 15 {
				n16 = "0" + n16
			}
			if !strings.HasPrefix(*in.NITKU, n16) {
				return ErrInvalid
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO company_tax_profiles (company_id, nitku, tax_address, pkp_since) VALUES ($1,$2,$3,$4)
			ON CONFLICT (company_id) DO UPDATE SET nitku=$2, tax_address=$3, pkp_since=$4, updated_at=now()`,
			cl.Company, in.NITKU, in.TaxAddress, since); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax.profile", "company", cl.Company.String(), map[string]any{"nitku": in.NITKU != nil})
	})
}

type TaxRule struct {
	ID           string  `json:"id"`
	Domain       string  `json:"domain"`
	Key          string  `json:"key"`
	Value        string  `json:"value"`
	ValidFrom    string  `json:"valid_from"`
	ValidTo      *string `json:"valid_to"`
	SourceRef    string  `json:"source_ref"`
	SourceURL    *string `json:"source_url"`
	Verification string  `json:"verification"`
}

type TaxCode struct {
	ID           string  `json:"id"`
	Code         string  `json:"code"`
	Kind         string  `json:"kind"`
	Name         string  `json:"name"`
	Rate         string  `json:"rate"`
	BaseNum      int     `json:"base_num"`
	BaseDen      int     `json:"base_den"`
	Creditable   bool    `json:"creditable"`
	ValidFrom    string  `json:"valid_from"`
	ValidTo      *string `json:"valid_to"`
	Verification string  `json:"verification"`
}

// TaxRef membaca aturan dan kode pajak. Hanya perusahaan tax_enabled; aturan needs_review ikut dikembalikan
// beserta statusnya (UI memberi peringatan; modul hilir tidak boleh memakainya untuk berkas lapor).
func (s *Service) TaxRef(ctx context.Context, cl auth.Claims) (rules []TaxRule, codes []TaxCode, err error) {
	err = s.co.Do(ctx, cl, "settings", "view", func(tx pgx.Tx) error {
		var npwp *string
		if err := tx.QueryRow(ctx, `SELECT npwp FROM companies WHERE id=$1`, cl.Company).Scan(&npwp); err != nil {
			return err
		}
		if npwp == nil {
			return ErrTaxDisabled
		}
		rows, err := tx.Query(ctx, `SELECT id::text, domain, key, value::text, to_char(valid_from,'YYYY-MM-DD'), to_char(valid_to,'YYYY-MM-DD'), source_ref, source_url, verification
			FROM tax_rules ORDER BY domain, key, valid_from`)
		if err != nil {
			return err
		}
		if rules, err = pgx.CollectRows(rows, pgx.RowToStructByPos[TaxRule]); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `SELECT id::text, code, kind, name, rate::text, base_num, base_den, creditable, to_char(valid_from,'YYYY-MM-DD'), to_char(valid_to,'YYYY-MM-DD'), verification
			FROM tax_codes ORDER BY kind, code, valid_from`)
		if err != nil {
			return err
		}
		codes, err = pgx.CollectRows(rows, pgx.RowToStructByPos[TaxCode])
		return err
	})
	return
}

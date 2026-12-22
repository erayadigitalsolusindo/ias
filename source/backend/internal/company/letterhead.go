package company

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/brand"
	"siak/internal/db"
)

// Letterhead: kop dan penanda tangan dokumen cetak perusahaan. Kosong = hanya nama perusahaan.
type Letterhead struct {
	Address     string `json:"address"`
	Contact     string `json:"contact"`
	SignerName  string `json:"signer_name"`
	SignerTitle string `json:"signer_title"`
	Logo        []byte `json:"logo"`      // PNG base64; null = tidak ada
	Signature   []byte `json:"signature"` // PNG base64; null = tidak ada
}

type LetterheadInput struct {
	Address     string  `json:"address"`
	Contact     string  `json:"contact"`
	SignerName  string  `json:"signer_name"`
	SignerTitle string  `json:"signer_title"`
	Logo        *[]byte `json:"logo"`      // PNG base64; null = tidak diubah, "" = hapus
	Signature   *[]byte `json:"signature"` // PNG base64; null = tidak diubah, "" = hapus
}

func (in *LetterheadInput) normalize() error {
	for _, f := range []struct {
		s   *string
		max int
	}{{&in.Address, 300}, {&in.Contact, 150}, {&in.SignerName, 100}, {&in.SignerTitle, 100}} {
		*f.s = strings.TrimSpace(strings.ReplaceAll(*f.s, "\r\n", "\n"))
		bad := func(r rune) bool { return unicode.IsControl(r) && (r != '\n' || f.s != &in.Address) } // hanya alamat yang boleh beberapa baris
		if utf8.RuneCountInString(*f.s) > f.max || strings.ContainsFunc(*f.s, bad) {
			return ErrInvalid
		}
	}
	for _, img := range []*[]byte{in.Logo, in.Signature} {
		if img != nil && len(*img) > 0 && !brand.ValidImage(*img, "png", 600, 600<<10) {
			return ErrInvalid
		}
	}
	return nil
}

// Letterhead boleh dibaca semua anggota: siapa pun yang mencetak faktur atau laporan memerlukannya.
func (s *Service) Letterhead(ctx context.Context, cl auth.Claims) (l Letterhead, err error) {
	if cl.Company == uuid.Nil {
		return l, ErrNoCompany
	}
	err = db.WithCompany(ctx, s.pool, cl.Company, func(tx pgx.Tx) error {
		var suspended bool
		err := tx.QueryRow(ctx, `SELECT c.suspended_at IS NOT NULL FROM companies c JOIN company_members m ON m.company_id = c.id
			WHERE c.id = $1 AND m.account_id = $2`, cl.Company, cl.Account).Scan(&suspended)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrForbidden
		} else if err != nil {
			return err
		}
		if suspended {
			return ErrSuspended
		}
		err = tx.QueryRow(ctx, `SELECT address, contact, signer_name, signer_title, logo, signature FROM company_letterheads WHERE company_id = $1`, cl.Company).
			Scan(&l.Address, &l.Contact, &l.SignerName, &l.SignerTitle, &l.Logo, &l.Signature)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return
}

func (s *Service) SaveLetterhead(ctx context.Context, cl auth.Claims, in LetterheadInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	img := func(p *[]byte) []byte { // kosong = NULL (hapus)
		if p == nil || len(*p) == 0 {
			return nil
		}
		return *p
	}
	return s.Do(ctx, cl, "company", "edit", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO company_letterheads AS l (company_id, address, contact, signer_name, signer_title, logo, signature) VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (company_id) DO UPDATE SET address=$2, contact=$3, signer_name=$4, signer_title=$5,
			logo = CASE WHEN $8 THEN $6 ELSE l.logo END, signature = CASE WHEN $9 THEN $7 ELSE l.signature END`,
			cl.Company, in.Address, in.Contact, in.SignerName, in.SignerTitle, img(in.Logo), img(in.Signature), in.Logo != nil, in.Signature != nil); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "company.letterhead", "company", cl.Company.String(),
			map[string]any{"signer_name": in.SignerName, "logo_changed": in.Logo != nil, "signature_changed": in.Signature != nil})
	})
}

func (h *Handler) letterhead(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Letterhead(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, l)
}

func (h *Handler) saveLetterhead(w http.ResponseWriter, r *http.Request) {
	var in LetterheadInput
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in) != nil { // dua gambar: lebih besar dari batas body()
		fail(w, ErrInvalid)
		return
	}
	if err := h.svc.SaveLetterhead(r.Context(), claims(r), in); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

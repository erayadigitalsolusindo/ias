package operator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// ---- Whitelabel: satu merek untuk seluruh instalasi ----

// Brand: isian kosong = tampilan bawaan.
type Brand struct {
	Name     string `json:"name"`
	Color    string `json:"color"` // #rrggbb
	Headline string `json:"headline"`
	Tagline  string `json:"tagline"`
	Logo     string `json:"logo"`    // alamat gambar
	Favicon  string `json:"favicon"` // alamat gambar
}

type BrandInput struct {
	Name     string  `json:"name"`
	Color    string  `json:"color"`
	Headline string  `json:"headline"`
	Tagline  string  `json:"tagline"`
	Logo     *[]byte `json:"logo"`    // PNG base64; null = tidak diubah, "" = hapus
	Favicon  *[]byte `json:"favicon"` // PNG base64; null = tidak diubah, "" = hapus
}

const (
	brandMaxPx    = 600
	brandMaxBytes = 600 << 10
)

var brandColorRe = regexp.MustCompile(`^(#[0-9a-f]{6})?$`)

func (in *BrandInput) normalize() error {
	for _, f := range []struct {
		s   *string
		max int
	}{{&in.Name, 40}, {&in.Headline, 100}, {&in.Tagline, 300}} {
		*f.s = strings.Join(strings.Fields(*f.s), " ") // nama masuk ke subjek email: tidak boleh ada baris baru
		if utf8.RuneCountInString(*f.s) > f.max || strings.ContainsFunc(*f.s, unicode.IsControl) {
			return ErrInvalid
		}
	}
	in.Color = strings.ToLower(strings.TrimSpace(in.Color))
	if !brandColorRe.MatchString(in.Color) {
		return ErrInvalid
	}
	for _, img := range []*[]byte{in.Logo, in.Favicon} {
		if img == nil || len(*img) == 0 {
			continue
		}
		if len(*img) > brandMaxBytes {
			return ErrInvalid
		}
		// Ukuran dibaca dari header dulu: gambar raksasa ditolak sebelum didekode.
		c, err := png.DecodeConfig(bytes.NewReader(*img))
		if err != nil || c.Width > brandMaxPx || c.Height > brandMaxPx {
			return ErrInvalid
		}
		if _, err = png.Decode(bytes.NewReader(*img)); err != nil {
			return ErrInvalid
		}
	}
	return nil
}

func (s *Service) Brand(ctx context.Context) (b Brand, err error) {
	var logo, favicon bool
	var at time.Time
	if err = s.pool.QueryRow(ctx, `SELECT name, color, headline, tagline, logo IS NOT NULL, favicon IS NOT NULL, updated_at FROM app_brand`).
		Scan(&b.Name, &b.Color, &b.Headline, &b.Tagline, &logo, &favicon, &at); err != nil {
		return
	}
	// ?v= berganti tiap kali disimpan, jadi gambarnya boleh disimpan peramban selamanya.
	if logo {
		b.Logo = fmt.Sprintf("/api/brand/logo?v=%d", at.UnixMilli())
	}
	if favicon {
		b.Favicon = fmt.Sprintf("/api/brand/favicon?v=%d", at.UnixMilli())
	}
	return
}

// SaveBrand stores the branding; the audit row is written in the same transaction.
func (s *Service) SaveBrand(ctx context.Context, op uuid.UUID, in BrandInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	var logo, favicon []byte // kosong = NULL (hapus)
	if in.Logo != nil && len(*in.Logo) > 0 {
		logo = *in.Logo
	}
	if in.Favicon != nil && len(*in.Favicon) > 0 {
		favicon = *in.Favicon
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err = tx.Exec(ctx, `UPDATE app_brand SET name=$1, color=$2, headline=$3, tagline=$4,
		logo = CASE WHEN $5 THEN $6::bytea ELSE logo END, favicon = CASE WHEN $7 THEN $8::bytea ELSE favicon END, updated_at = now()`,
		in.Name, in.Color, in.Headline, in.Tagline, in.Logo != nil, logo, in.Favicon != nil, favicon); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO operator_audit (account_id, action, target, detail) VALUES ($1,'brand.update',$2,$3)`,
		op, in.Name, mustJSON(map[string]any{"color": in.Color, "headline": in.Headline, "tagline": in.Tagline, "logo_changed": in.Logo != nil, "favicon_changed": in.Favicon != nil})); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// brand is public: the login page needs it before anyone signs in.
func (h *Handler) brand(w http.ResponseWriter, r *http.Request) {
	b, err := h.svc.Brand(r.Context())
	if err != nil {
		h.planErr(w, err)
		return
	}
	write(w, 200, b)
}

func (h *Handler) brandImage(w http.ResponseWriter, r *http.Request, favicon bool) {
	var img []byte
	if err := h.svc.pool.QueryRow(r.Context(), `SELECT CASE WHEN $1 THEN favicon ELSE logo END FROM app_brand`, favicon).Scan(&img); err != nil {
		h.planErr(w, err)
		return
	}
	if img == nil {
		h.planErr(w, ErrNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(img)
}

func (h *Handler) saveBrand(w http.ResponseWriter, r *http.Request) {
	var in BrandInput
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in) != nil {
		h.planErr(w, ErrInvalid)
		return
	}
	if err := h.svc.SaveBrand(r.Context(), authAccount(r), in); err != nil {
		h.planErr(w, err)
		return
	}
	h.brand(w, r)
}

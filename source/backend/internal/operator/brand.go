package operator

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"siak/internal/brand"
)

// ---- Whitelabel: satu merek untuk seluruh instalasi ----

// Brand: isian kosong = tampilan bawaan.
type Brand struct {
	Name     string `json:"name"`
	Color    string `json:"color"` // #rrggbb
	Headline string `json:"headline"`
	Tagline  string `json:"tagline"`
	Logo     string `json:"logo"`     // alamat gambar
	Favicon  string `json:"favicon"`  // alamat gambar
	LoginBG  string `json:"login_bg"` // alamat gambar
	BrandExtra
}

// BrandExtra: isian yang sama bentuknya saat dibaca dan disimpan.
type BrandExtra struct {
	HideSSO    bool   `json:"hide_sso"`
	HideDocs   bool   `json:"hide_docs"`
	WhatsApp   string `json:"whatsapp"` // angka saja, diawali kode negara
	Email      string `json:"email"`
	TermsURL   string `json:"terms_url"`
	PrivacyURL string `json:"privacy_url"`
}

type BrandInput struct {
	Name     string  `json:"name"`
	Color    string  `json:"color"`
	Headline string  `json:"headline"`
	Tagline  string  `json:"tagline"`
	Logo     *[]byte `json:"logo"`     // PNG base64; null = tidak diubah, "" = hapus
	Favicon  *[]byte `json:"favicon"`  // PNG base64; null = tidak diubah, "" = hapus
	LoginBG  *[]byte `json:"login_bg"` // JPEG base64; null = tidak diubah, "" = hapus
	BrandExtra
}

var (
	brandColorRe = regexp.MustCompile(`^(#[0-9a-f]{6})?$`)
	notDigit     = regexp.MustCompile(`\D`)
)

func (in *BrandInput) normalize() error {
	for _, f := range []struct {
		s   *string
		max int
	}{{&in.Name, 40}, {&in.Headline, 100}, {&in.Tagline, 300}, {&in.Email, 254}, {&in.TermsURL, 300}, {&in.PrivacyURL, 300}} {
		*f.s = strings.Join(strings.Fields(*f.s), " ") // nama masuk ke subjek email: tidak boleh ada baris baru
		if utf8.RuneCountInString(*f.s) > f.max || strings.ContainsFunc(*f.s, unicode.IsControl) {
			return ErrInvalid
		}
	}
	in.Color = strings.ToLower(strings.TrimSpace(in.Color))
	if !brandColorRe.MatchString(in.Color) {
		return ErrInvalid
	}
	if in.WhatsApp = notDigit.ReplaceAllString(in.WhatsApp, ""); strings.HasPrefix(in.WhatsApp, "0") {
		in.WhatsApp = "62" + in.WhatsApp[1:]
	}
	if n := len(in.WhatsApp); n > 0 && (n < 8 || n > 15) {
		return ErrInvalid
	}
	if in.Email != "" {
		if a, err := mail.ParseAddress(in.Email); err != nil || a.Address != in.Email {
			return ErrInvalid
		}
	}
	for _, s := range []string{in.TermsURL, in.PrivacyURL} { // dipasang sebagai href: javascript: dan sejenisnya ditolak
		if s == "" {
			continue
		}
		if u, err := url.Parse(s); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return ErrInvalid
		}
	}
	for _, f := range []struct {
		img         *[]byte
		format      string
		px, maxSize int
	}{{in.Logo, "png", 600, 600 << 10}, {in.Favicon, "png", 600, 600 << 10}, {in.LoginBG, "jpeg", 1920, 1 << 20}} {
		if f.img != nil && len(*f.img) > 0 && !brand.ValidImage(*f.img, f.format, f.px, f.maxSize) {
			return ErrInvalid
		}
	}
	return nil
}

func (s *Service) Brand(ctx context.Context) (b Brand, err error) {
	var logo, favicon, bg bool
	var at time.Time
	if err = s.pool.QueryRow(ctx, `SELECT name, color, headline, tagline, logo IS NOT NULL, favicon IS NOT NULL, login_bg IS NOT NULL, updated_at,
		hide_sso, hide_docs, whatsapp, email, terms_url, privacy_url FROM app_brand`).
		Scan(&b.Name, &b.Color, &b.Headline, &b.Tagline, &logo, &favicon, &bg, &at, &b.HideSSO, &b.HideDocs, &b.WhatsApp, &b.Email, &b.TermsURL, &b.PrivacyURL); err != nil {
		return
	}
	// ?v= berganti tiap kali disimpan, jadi gambarnya boleh disimpan peramban selamanya.
	if logo {
		b.Logo = fmt.Sprintf("/api/brand/logo?v=%d", at.UnixMilli())
	}
	if favicon {
		b.Favicon = fmt.Sprintf("/api/brand/favicon?v=%d", at.UnixMilli())
	}
	if bg {
		b.LoginBG = fmt.Sprintf("/api/brand/login-bg?v=%d", at.UnixMilli())
	}
	return
}

// SaveBrand stores the branding; the audit row is written in the same transaction.
// op uuid.Nil = dikirim Eraya HR, bukan akun IAS.
func (s *Service) SaveBrand(ctx context.Context, op uuid.UUID, in BrandInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	img := func(p *[]byte) []byte { // kosong = NULL (hapus)
		if p == nil || len(*p) == 0 {
			return nil
		}
		return *p
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err = tx.Exec(ctx, `UPDATE app_brand SET name=$1, color=$2, headline=$3, tagline=$4,
		logo = CASE WHEN $5 THEN $6::bytea ELSE logo END, favicon = CASE WHEN $7 THEN $8::bytea ELSE favicon END, login_bg = CASE WHEN $9 THEN $10::bytea ELSE login_bg END,
		hide_sso=$11, hide_docs=$12, whatsapp=$13, email=$14, terms_url=$15, privacy_url=$16, updated_at = now()`,
		in.Name, in.Color, in.Headline, in.Tagline, in.Logo != nil, img(in.Logo), in.Favicon != nil, img(in.Favicon), in.LoginBG != nil, img(in.LoginBG),
		in.HideSSO, in.HideDocs, in.WhatsApp, in.Email, in.TermsURL, in.PrivacyURL); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO operator_audit (account_id, action, target, detail) VALUES ($1,'brand.update',$2,$3)`,
		uuid.NullUUID{UUID: op, Valid: op != uuid.Nil}, in.Name, mustJSON(map[string]any{"hr": op == uuid.Nil, "color": in.Color, "headline": in.Headline, "tagline": in.Tagline, "logo_changed": in.Logo != nil, "favicon_changed": in.Favicon != nil, "login_bg_changed": in.LoginBG != nil, "extra": in.BrandExtra})); err != nil {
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

func (h *Handler) brandImage(w http.ResponseWriter, r *http.Request, kind string) {
	var img []byte
	if err := h.svc.pool.QueryRow(r.Context(), `SELECT CASE $1 WHEN 'logo' THEN logo WHEN 'favicon' THEN favicon ELSE login_bg END FROM app_brand`, kind).Scan(&img); err != nil {
		h.planErr(w, err)
		return
	}
	if img == nil {
		h.planErr(w, ErrNotFound)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(img))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(img)
}

func (h *Handler) saveBrand(w http.ResponseWriter, r *http.Request) {
	if h.hr {
		h.planErr(w, ErrHRManaged)
		return
	}
	var in BrandInput
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&in) != nil {
		h.planErr(w, ErrInvalid)
		return
	}
	if err := h.svc.SaveBrand(r.Context(), authAccount(r), in); err != nil {
		h.planErr(w, err)
		return
	}
	h.brand(w, r)
}

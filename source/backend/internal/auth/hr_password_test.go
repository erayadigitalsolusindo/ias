package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pquerna/otp/totp"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
)

type mailbox struct{ body string }

func (m *mailbox) Send(_ context.Context, _, _, body string) error { m.body = body; return nil }

var tokenRe = regexp.MustCompile(`token=([\w-]+)`)

func (m *mailbox) take() string { // token di email terakhir; "" bila tidak ada email baru
	x := tokenRe.FindStringSubmatch(m.body)
	if m.body = ""; x == nil {
		return ""
	}
	return x[1]
}

// SSO_PROVIDER=hr: akun yang tautannya terbukti kehilangan sandi dan MFA lokal, dan tidak bisa membuatnya lagi, kecuali
// pemilik perusahaan dan pengelola platform. Tanpa SSO_PROVIDER tidak ada yang berubah.
func TestHRManagedPassword(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	is := func(what string, err, want error) {
		t.Helper()
		if !errors.Is(err, want) || want == nil && err != nil {
			t.Fatalf("%s: %v, mau %v", what, err, want)
		}
	}
	must(db.Migrate(ctx, ownerDSN))
	pool, err := db.Connect(ctx, appDSN)
	must(err)
	defer pool.Close()
	owner, err := db.Connect(ctx, ownerDSN)
	must(err)
	defer owner.Close()

	const iss, pw, pw2 = "https://hr.test/api/oidc", "Sandi-Panjang-123", "Sandi-Panjang-456"
	box := &mailbox{}
	cfg := config.Config{SecretKey: make([]byte, 32), WebBaseURL: "http://x", SSOIssuer: iss, SSOClientID: "ias", PaymentProvider: "off"}
	plain := auth.New(pool, box, cfg)
	cfg.SSOProvider = "hr"
	hr := auth.New(pool, box, cfg)
	cs := company.New(pool, hr, box, cfg)

	sfx := uuid.NewString()[:8]
	mail := func(n string) string { return n + "-" + sfx + "@hr.test" }
	type user struct {
		name string
		cl   auth.Claims
		tk   auth.Tokens
	}
	local := func(n string) user { // akun sandi lokal, terverifikasi, belum tertaut
		t.Helper()
		must(hr.Register(ctx, mail(n), n, pw))
		must(hr.VerifyEmail(ctx, box.take()))
		tk, err := hr.Login(ctx, mail(n), pw, "")
		must(err)
		cl, err := hr.ParseAccess(tk.Access)
		must(err)
		return user{n, cl, tk}
	}
	sso := func(s *auth.Service, u user) {
		t.Helper()
		_, err := s.LoginSSO(ctx, iss, u.name+sfx, "", mail(u.name), u.name, true)
		must(err)
	}
	try := func(s *auth.Service, u user, pw string) error {
		_, err := s.Login(ctx, mail(u.name), pw, "")
		return err
	}
	me := func(u user) auth.Account { t.Helper(); a, err := hr.Me(ctx, u.cl.Account); must(err); return a }

	boss := local("bos")
	_, access, err := cs.Create(ctx, boss.cl, company.CompanyInput{Name: "PT Bos " + sfx})
	must(err)
	boss.cl, _ = hr.ParseAccess(access)
	setRole := func(u user, key string) {
		t.Helper()
		must(db.WithCompany(ctx, pool, boss.cl.Company, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = $3
				ON CONFLICT (company_id, account_id) DO UPDATE SET role_id = EXCLUDED.role_id`, boss.cl.Company, u.cl.Account, key)
			return err
		}))
	}

	t.Run("tanpa SSO_PROVIDER", func(t *testing.T) {
		u := local("biasa")
		sso(plain, u)
		is("login sandi", try(plain, u, pw), nil)
		is("ganti sandi", plain.ChangePassword(ctx, u.cl.Account, pw, pw2), nil)
		must(plain.ForgotPassword(ctx, mail("biasa")))
		is("reset", plain.ResetPassword(ctx, box.take(), pw), nil)
		is("lepas", plain.UnlinkEraya(ctx, u.cl.Account), nil)
		if a, err := plain.Me(ctx, u.cl.Account); err != nil || a.HRManaged || !a.HasPassword {
			t.Fatalf("%+v %v", a, err)
		}
	})

	t.Run("anggota", func(t *testing.T) {
		u := local("anggota")
		setRole(u, "admin")
		secret, _, err := hr.MFASetup(ctx, u.cl.Account)
		must(err)
		code, _ := totp.GenerateCode(secret, time.Now())
		_, err = hr.MFAEnable(ctx, u.cl.Account, code)
		must(err)
		must(hr.ForgotPassword(ctx, mail("anggota")))
		oldReset := box.take()
		if oldReset == "" {
			t.Fatal("belum tertaut: email reset harus terkirim")
		}

		sso(hr, u)
		if a := me(u); a.HasPassword || a.MFAEnabled || !a.HRManaged || !a.ErayaLinked {
			t.Fatalf("setelah tertaut: %+v", a)
		}
		var left int
		must(pool.QueryRow(ctx, `SELECT count(*) FROM recovery_codes WHERE account_id = $1`, u.cl.Account).Scan(&left))
		if left != 0 {
			t.Fatalf("kode pemulihan tersisa %d", left)
		}
		is("sandi lama", try(hr, u, pw), auth.ErrCredentials)
		_, err = hr.Refresh(ctx, u.tk.Refresh)
		is("sesi sandi lama", err, auth.ErrInvalidToken)
		is("token reset lama", hr.ResetPassword(ctx, oldReset, pw2), auth.ErrHRManaged)
		is("ganti sandi", hr.ChangePassword(ctx, u.cl.Account, "", pw2), auth.ErrHRManaged)
		is("lepas tautan", hr.UnlinkEraya(ctx, u.cl.Account), auth.ErrHRManaged)
		must(hr.ForgotPassword(ctx, mail("anggota")))
		if box.body != "" {
			t.Fatal("email reset terkirim ke akun yang diatur HR")
		}
		is("sandi baru", try(hr, u, pw2), auth.ErrCredentials)
		_, _, err = cs.Create(ctx, u.cl, company.CompanyInput{Name: "PT Jalan Memutar " + sfx})
		is("buat perusahaan sendiri", err, company.ErrForbidden)
		sso(hr, u) // login berikutnya tetap jalan

		// Menjadi pemilik: langsung boleh membuat sandi lokal. Diturunkan lagi: sandi langsung ditolak, lalu dihapus.
		setRole(u, "owner")
		is("pemilik membuat sandi", hr.ChangePassword(ctx, u.cl.Account, "", pw2), nil)
		sso(hr, u)
		is("pemilik login lokal", try(hr, u, pw2), nil)
		setRole(u, "admin")
		is("bekas pemilik", try(hr, u, pw2), auth.ErrHRManaged)
		is("bekas pemilik, sandi salah", try(hr, u, pw), auth.ErrCredentials)
		sso(hr, u)
		if a := me(u); a.HasPassword {
			t.Fatal("sandi bekas pemilik tidak dihapus")
		}
	})

	t.Run("pemilik", func(t *testing.T) {
		sso(hr, boss)
		if a := me(boss); !a.HasPassword || a.HRManaged || !a.ErayaLinked {
			t.Fatalf("%+v", a)
		}
		is("login lokal", try(hr, boss, pw), nil)
		must(hr.ForgotPassword(ctx, mail("bos")))
		is("reset", hr.ResetPassword(ctx, box.take(), pw2), nil)
		is("ganti", hr.ChangePassword(ctx, boss.cl.Account, pw2, pw), nil)
		is("lepas", hr.UnlinkEraya(ctx, boss.cl.Account), nil)
	})

	t.Run("pengelola platform", func(t *testing.T) {
		u := local("operator")
		_, err := owner.Exec(ctx, `INSERT INTO platform_operators (account_id) VALUES ($1)`, u.cl.Account)
		must(err)
		defer owner.Exec(ctx, `DELETE FROM platform_operators WHERE account_id = $1`, u.cl.Account) //nolint:errcheck
		sso(hr, u)
		is("login lokal", try(hr, u, pw), nil)
	})

	t.Run("belum terbukti atau issuer lain", func(t *testing.T) {
		u := local("tunda")
		must(pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			_, err := auth.ResolveSSO(ctx, tx, iss, "tunda"+sfx, mail("tunda"), "x", false)
			return err
		}))
		is("pending: login lokal", try(hr, u, pw), nil)
		is("pending: ganti sandi", hr.ChangePassword(ctx, u.cl.Account, pw, pw2), nil)
		is("pending: lepas tautan", hr.UnlinkEraya(ctx, u.cl.Account), auth.ErrHRManaged)
		_, _, err := cs.Create(ctx, u.cl, company.CompanyInput{Name: "PT Tunda " + sfx})
		is("pending: buat perusahaan", err, company.ErrForbidden)

		o := local("lama") // tertaut ke Eraya SSO sebelum peralihan
		must(hr.LinkEraya(ctx, o.cl.Account, "https://sso.lama", "lama"+sfx))
		is("issuer lama: login lokal", try(hr, o, pw), nil)
		is("issuer lama: buang sandi", hr.RemovePassword(ctx, o.cl.Account, pw), auth.ErrNeedSecondLogin)
		if a := me(o); a.ErayaLinked {
			t.Fatal("tautan issuer lama tampil sebagai tautan HR")
		}
	})

	t.Run("HTTP", func(t *testing.T) {
		for s, want := range map[*auth.Service]string{plain: `{"eraya":false}`, hr: `{"eraya":false,"provider":"hr","portal_url":"https://hr.test/portal"}`} {
			r := chi.NewRouter()
			auth.NewHandler(s, nil, nil).Routes(r)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", "/api/auth/config", nil))
			if got := strings.TrimSpace(w.Body.String()); got != want {
				t.Fatalf("config %s, mau %s", got, want)
			}
		}
		u := local("web")
		tk, err := hr.LoginSSO(ctx, iss, "web"+sfx, "", mail("web"), "web", true)
		must(err)
		r := chi.NewRouter()
		auth.NewHandler(hr, nil, nil).Routes(r)
		call := func(method, path, body string) (int, map[string]any) {
			req := httptest.NewRequest(method, path, strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+tk.Access)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			var out map[string]any
			_ = json.Unmarshal(w.Body.Bytes(), &out)
			return w.Code, out
		}
		if c, out := call("GET", "/api/me/", ""); c != http.StatusOK || out["hr_managed"] != true {
			t.Fatalf("me %d %v", c, out)
		}
		for _, x := range [][3]string{{"POST", "/api/me/password", `{"new":"` + pw2 + `"}`}, {"DELETE", "/api/me/eraya", ""}} {
			if c, out := call(x[0], x[1], x[2]); c != http.StatusForbidden || out["error"] != "managed_by_hr" {
				t.Fatalf("%s %s: %d %v", x[0], x[1], c, out)
			}
		}
		is("sandi lama", try(hr, u, pw), auth.ErrCredentials)
	})
}

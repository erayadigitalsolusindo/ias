package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"siak/internal/auth"
	"siak/internal/brand"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
	"siak/internal/ledger"
)

// Eraya HR membuat, menautkan, dan memperbarui perusahaan; tanda tangannya memakai SSO_CLIENT_SECRET.
func TestHRCompany(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	must(t, db.Migrate(ctx, ownerDSN))
	pool, err := db.Connect(ctx, appDSN)
	must(t, err)
	defer pool.Close()

	const iss, hrSecret = "https://hr.test/api/oidc", "rahasia-hr-minimal-32-karakter-ya"
	cfg := config.Config{SecretKey: make([]byte, 32), WebBaseURL: "http://x", SSOIssuer: iss, SSOProvider: "hr", PaymentProvider: "off"}
	as := auth.New(pool, nopMail{}, cfg)
	cs := company.New(pool, as, nopMail{}, cfg)
	svc := New(pool, cs, ledger.New(cs), cfg.SecretKey, nil)
	r := chi.NewRouter()
	(&Handler{svc: svc}).public(r)

	send := func(key, secret, method, uri string, body any) (int, string) {
		t.Helper()
		b, _ := json.Marshal(body)
		if body == nil {
			b = nil
		}
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		req := httptest.NewRequest(method, uri, bytes.NewReader(b))
		req.Header.Set("X-Siak-Key", key)
		req.Header.Set("X-Siak-Timestamp", ts)
		req.Header.Set("X-Siak-Signature", sign(secret, ts, method, uri, b))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	sfx := uuid.NewString()[:8]
	boss := company.APIOwner{Sub: "boss-" + sfx, Email: "boss-" + sfx + "@hr.test", Name: "Bos"}
	input := func(name, code string) company.APICompanyInput {
		return company.APICompanyInput{Issuer: iss, Owner: boss, Company: company.CompanyInput{Name: name, Code: code}}
	}
	put := func(hr uuid.UUID, in company.APICompanyInput, want int) (out company.APICompany) {
		t.Helper()
		c, b := send("hr", hrSecret, "PUT", "/api/v1/hr/companies/"+hr.String(), in)
		if c != want {
			t.Fatalf("put: %d %s, mau %d", c, b, want)
		}
		_ = json.Unmarshal([]byte(b), &out)
		return
	}
	hrA, hrB := uuid.New(), uuid.New()

	put(hrA, input("PT A", ""), 404) // belum diaktifkan
	svc.EnableHR(hrSecret)
	if c, _ := send("hr", "salah", "PUT", "/api/v1/hr/companies/"+hrA.String(), input("PT A", "")); c != 401 {
		t.Fatalf("rahasia salah: %d", c)
	}
	// Whitelabel dari HR; gambar yang kosong menghapus, isian yang salah ditolak.
	defer pool.Exec(ctx, `UPDATE app_brand SET name = '', color = ''`) //nolint:errcheck
	if c, _ := send("hr", "salah", "PUT", "/api/v1/hr/brand", map[string]any{"name": "X"}); c != 401 {
		t.Fatalf("whitelabel, rahasia salah: %d", c)
	}
	if c, b := send("hr", hrSecret, "PUT", "/api/v1/hr/brand", map[string]any{"name": "RS " + sfx, "color": "#0E7C86", "logo": ""}); c != 204 {
		t.Fatalf("whitelabel: %d %s", c, b)
	}
	if n := brand.Name(ctx, pool); n != "RS "+sfx {
		t.Fatalf("whitelabel tersimpan: %q", n)
	}
	if c, _ := send("hr", hrSecret, "PUT", "/api/v1/hr/brand", map[string]any{"color": "merah"}); c != 400 {
		t.Fatalf("whitelabel salah: %d", c)
	}
	bad := input("PT A", "")
	bad.Issuer = "https://lain"
	put(hrA, bad, 409)

	// Buat baru: kunci yang diterbitkan langsung bisa dipakai, pemiliknya akun HR.
	in := input("PT Maju Jaya", "MJ")
	in.Company.IsPKP, in.Company.FiscalYearStartMonth = true, 4
	npwp := "01.234.567.8-901.000"
	in.Company.NPWP = &npwp
	a := put(hrA, in, 200)
	if a.Code != "MJ" || a.NPWP == nil || *a.NPWP != "012345678901000" || a.KeyID == "" || a.Secret == "" {
		t.Fatalf("baru: %+v", a)
	}
	if c, b := send(a.KeyID, a.Secret, "GET", "/api/v1/company", nil); c != 200 || !strings.Contains(b, a.ID.String()) {
		t.Fatalf("kunci baru: %d %s", c, b)
	}
	// Jawaban pertama hilang: perusahaan sama, kunci lama dicabut.
	a2 := put(hrA, in, 200)
	if a2.ID != a.ID || a2.KeyID == a.KeyID {
		t.Fatalf("ulang: %+v", a2)
	}
	if c, _ := send(a.KeyID, a.Secret, "GET", "/api/v1/company", nil); c != 401 {
		t.Fatalf("kunci lama masih berlaku: %d", c)
	}
	// Ubah nama dengan kode & NPWP kosong: isian IAS bertahan; tanpa kunci baru.
	in = input("PT Maju Terus", "")
	in.CompanyID = &a.ID
	if x := put(hrA, in, 200); x.Name != "PT Maju Terus" || x.Code != "MJ" || x.NPWP == nil || x.KeyID != "" {
		t.Fatalf("ubah: %+v", x)
	}
	put(hrB, in, 409) // sudah dipakai perusahaan HR lain

	// Perusahaan kedua oleh pemilik lain masuk ke organisasi IAS yang sama.
	in = input("PT B", "")
	in.Owner = company.APIOwner{Sub: "lain-" + sfx, Email: "lain-" + sfx + "@hr.test", Name: "Lain"}
	in.Siblings = []uuid.UUID{hrA}
	b := put(hrB, in, 200)
	var orgs int
	must(t, pool.QueryRow(ctx, `SELECT count(DISTINCT organization_id) FROM companies WHERE id IN ($1,$2)`, a.ID, b.ID).Scan(&orgs))
	if orgs != 1 {
		t.Fatalf("organisasi: %d", orgs)
	}

	// Di IAS nama, kode, NPWP terkunci; isian lain tetap bisa diubah.
	tk, err := as.LoginSSO(ctx, iss, boss.Sub, "", boss.Email, boss.Name, true)
	must(t, err)
	cl, _ := as.ParseAccess(tk.Access)
	if cl.Company != a.ID {
		t.Fatalf("perusahaan aktif: %v", cl.Company)
	}
	upd := company.CompanyInput{Name: "PT Maju Terus", Code: "MJ", NPWP: &npwp, FiscalYearStartMonth: 4}
	if _, err = cs.Update(ctx, cl, upd); err != nil {
		t.Fatalf("ubah PKP: %v", err)
	}
	upd.Name = "PT Lain"
	if _, err = cs.Update(ctx, cl, upd); err != company.ErrHRManaged {
		t.Fatalf("ubah nama di IAS: %v", err)
	}
	if l, err := cs.List(ctx, cl.Account); err != nil || len(l) != 1 || !l[0].HRManaged {
		t.Fatalf("daftar: %+v %v", l, err)
	}
}

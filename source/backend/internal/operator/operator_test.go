package operator

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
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
)

type nopMail struct{}

func (nopMail) Send(context.Context, string, string, string) error { return nil }

// Needs PostgreSQL (TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL); skipped otherwise.
func TestOperatorFlow(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	if err := db.Migrate(ctx, ownerDSN); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	owner, err := db.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	if err := db.MigrationsCurrent(ctx, pool); err != nil { // /readyz: siak_app dapat membaca versi migration
		t.Fatal(err)
	}
	cfg := config.Config{SecretKey: make([]byte, 32), WebBaseURL: "http://x"}
	as := auth.New(pool, nopMail{}, cfg)
	cs := company.New(pool, as, nopMail{}, cfg)
	svc := New(pool)
	h := NewHandler(svc, auth.NewHandler(as, nil, nil))
	sfx := time.Now().Format("150405.000000")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	mk := func(name string) (auth.Claims, string) {
		tk, err := as.LoginEraya(ctx, "http://test", "op"+name+sfx, "op"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT " + name})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl, access
	}
	opCl, opTok := mk("op")
	bCl, bTok := mk("tenant")

	// super user: hanya pemilik DB yang dapat memberi; aplikasi (siak_app) tidak
	if _, err := pool.Exec(ctx, `INSERT INTO platform_operators (account_id, level) VALUES ($1, 'super')`, bCl.Account); err == nil {
		t.Fatal("siak_app must not grant super")
	}
	if ok, _ := svc.IsOperator(ctx, opCl.Account); ok {
		t.Fatal("operator before grant")
	}
	_, err = owner.Exec(ctx, `INSERT INTO platform_operators (account_id) VALUES ($1)`, opCl.Account)
	must(err)

	call := func(tok, method, path, body string) *httptest.ResponseRecorder {
		r := chiRouter(h)
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	if c := call(bTok, "GET", "/api/operator/companies", "").Code; c != 403 {
		t.Fatalf("non-operator got %d", c)
	}
	if c := call("", "GET", "/api/operator/companies", "").Code; c != 401 {
		t.Fatalf("anonymous got %d", c)
	}
	if c := call(bTok, "POST", "/api/operator/companies/"+bCl.Company.String()+"/suspend", `{"reason":"x"}`).Code; c != 403 {
		t.Fatalf("non-operator suspend got %d", c)
	}
	rec := call(opTok, "GET", "/api/operator/companies", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), bCl.Company.String()) {
		t.Fatalf("operator list %d %s", rec.Code, rec.Body)
	}
	// whitelabel: dibaca tanpa login, diubah hanya oleh operator; gambar yang tidak dikirim tetap, "" menghapus
	defer owner.Exec(ctx, `UPDATE app_brand SET name='', color='', headline='', tagline='', logo=NULL, favicon=NULL, hide_sso=false, whatsapp=''`) //nolint:errcheck
	var pic bytes.Buffer
	must(png.Encode(&pic, image.NewNRGBA(image.Rect(0, 0, 4, 2))))
	full := `{"name":"Buku Klien","color":"#c0392b","headline":"H","tagline":"T","hide_sso":true,"whatsapp":"08123456789","logo":"` + base64.StdEncoding.EncodeToString(pic.Bytes()) + `"}`
	if c := call(bTok, "PUT", "/api/operator/brand", full).Code; c != 403 {
		t.Fatalf("non-operator brand got %d", c)
	}
	if rec := call(opTok, "PUT", "/api/operator/brand", full); rec.Code != 200 {
		t.Fatalf("brand %d %s", rec.Code, rec.Body)
	}
	if rec := call("", "GET", "/api/brand", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Buku Klien") || !strings.Contains(rec.Body.String(), `"hide_sso":true`) {
		t.Fatalf("public brand %d %s", rec.Code, rec.Body)
	}
	if n := brand.Name(ctx, pool); n != "Buku Klien" {
		t.Fatalf("mail name %q", n)
	}
	if rec := call(opTok, "PUT", "/api/operator/brand", `{}`); rec.Code != 200 {
		t.Fatalf("reset text %d", rec.Code)
	}
	if rec := call("", "GET", "/api/brand/logo", ""); rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), pic.Bytes()) {
		t.Fatalf("logo lost when not sent: %d", rec.Code)
	}
	if rec := call(opTok, "PUT", "/api/operator/brand", `{"logo":""}`); rec.Code != 200 {
		t.Fatalf("remove logo %d", rec.Code)
	}
	if rec := call("", "GET", "/api/brand/logo", ""); rec.Code != 404 {
		t.Fatalf("logo after removal %d", rec.Code)
	}
	if n := brand.Name(ctx, pool); n != brand.DefaultName {
		t.Fatalf("default name %q", n)
	}
	h.EnableHR() // merek diatur di Eraya HR
	if rec := call(opTok, "PUT", "/api/operator/brand", full); rec.Code != 409 {
		t.Fatalf("brand managed by HR %d", rec.Code)
	}
	// verifikasi aturan pajak: hanya operator; tercatat di audit; dikembalikan ke needs_review sesudahnya
	_, codes, err := svc.TaxRows(ctx)
	must(err)
	if len(codes) == 0 {
		t.Fatal("no tax codes seeded")
	}
	tp := "/api/operator/tax/codes/" + codes[0].ID.String() + "/verification"
	if c := call(bTok, "POST", tp, `{"verification":"verified"}`).Code; c != 403 {
		t.Fatalf("non-operator verify got %d", c)
	}
	if c := call(opTok, "POST", tp, `{"verification":"bogus"}`).Code; c != 400 {
		t.Fatalf("bad verification got %d", c)
	}
	if c := call(opTok, "POST", "/api/operator/tax/codes/"+uuid.NewString()+"/verification", `{"verification":"verified"}`).Code; c != 404 {
		t.Fatalf("unknown code got %d", c)
	}
	if c := call(opTok, "POST", tp, `{"verification":"verified"}`).Code; c != 204 {
		t.Fatalf("verify got %d", c)
	}
	var by *uuid.UUID
	must(owner.QueryRow(ctx, `SELECT approved_by FROM tax_codes WHERE id=$1`, codes[0].ID).Scan(&by))
	if by == nil || *by != opCl.Account {
		t.Fatalf("approved_by %v", by)
	}
	if c := call(opTok, "POST", tp, `{"verification":"needs_review"}`).Code; c != 204 {
		t.Fatalf("revert got %d", c)
	}
	must(owner.QueryRow(ctx, `SELECT approved_by FROM tax_codes WHERE id=$1`, codes[0].ID).Scan(&by))
	if by != nil {
		t.Fatal("approval not cleared on revert")
	}
	list, err := svc.Companies(ctx, nil)
	must(err)
	found := false
	for _, c := range list {
		if c.ID == bCl.Company {
			found = true
			if c.Members != 1 || c.Journals != 0 || c.SuspendedAt != nil {
				t.Fatalf("row %+v", c)
			}
		}
	}
	if !found {
		t.Fatal("company missing from panel")
	}
	// operator bukan anggota: tidak punya akses data perusahaan lain lewat Do
	if _, _, err := cs.Get(ctx, auth.Claims{Account: opCl.Account, Company: bCl.Company}); !errors.Is(err, company.ErrForbidden) {
		t.Fatalf("operator reads tenant data: %v", err)
	}

	// penangguhan
	if err := svc.SetSuspended(ctx, opCl.Account, nil, bCl.Company, true, " "); !errors.Is(err, ErrInvalid) {
		t.Fatalf("suspend without reason: %v", err)
	}
	if c := call(opTok, "POST", "/api/operator/companies/"+bCl.Company.String()+"/suspend", `{"reason":"tunggakan"}`).Code; c != 204 {
		t.Fatalf("suspend got %d", c)
	}
	if _, _, err := cs.Get(ctx, bCl); !errors.Is(err, company.ErrSuspended) {
		t.Fatalf("suspended company readable: %v", err)
	}
	if err := svc.SetSuspended(ctx, opCl.Account, nil, bCl.Company, false, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := cs.Get(ctx, bCl); err != nil {
		t.Fatalf("after activate: %v", err)
	}
	if err := svc.SetSuspended(ctx, opCl.Account, nil, uuid.New(), true, "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown company: %v", err)
	}

	// tingkat akses: super > platform > org
	suCl, suTok := mk("super")
	defer owner.Exec(ctx, `DELETE FROM platform_operators WHERE account_id = $1`, suCl.Account) //nolint:errcheck
	_, err = owner.Exec(ctx, `INSERT INTO platform_operators (account_id, level) VALUES ($1, 'super')`, suCl.Account)
	must(err)
	orgOf := func(cl auth.Claims) (id string) {
		must(owner.QueryRow(ctx, `SELECT organization_id::text FROM companies WHERE id = $1`, cl.Company).Scan(&id))
		return
	}
	want := func(what string, rec *httptest.ResponseRecorder, code int) {
		t.Helper()
		if rec.Code != code {
			t.Fatalf("%s: %d, want %d (%s)", what, rec.Code, code, rec.Body)
		}
	}
	const acc = "/api/operator/access"
	mail := "optenant" + sfx + "@example.com"
	grantOrg := func(org string) string { return `{"email":"` + mail + `","level":"org","organization_id":"` + org + `"}` }
	want("platform grants platform", call(opTok, "POST", acc, `{"email":"`+mail+`","level":"platform"}`), 403)
	want("grant super", call(suTok, "POST", acc, `{"email":"`+mail+`","level":"super"}`), 400)
	want("org without organization", call(opTok, "POST", acc, `{"email":"`+mail+`","level":"org"}`), 400)
	want("unregistered", call(opTok, "POST", acc, `{"email":"none`+sfx+`@example.com","level":"org","organization_id":"`+orgOf(bCl)+`"}`), 422)
	want("foreign organization", call(opTok, "POST", acc, grantOrg(orgOf(opCl))), 422)
	want("platform grants org", call(opTok, "POST", acc, grantOrg(orgOf(bCl))), 204)
	want("grant twice", call(opTok, "POST", acc, grantOrg(orgOf(bCl))), 409)
	// pengelola organisasi: hanya organisasinya, tanpa pengaturan seluruh instalasi
	for _, p := range []string{"companies", "tenants"} {
		rec := call(bTok, "GET", "/api/operator/"+p, "")
		want("org "+p, rec, 200)
		if b := rec.Body.String(); !strings.Contains(b, orgOf(bCl)) && !strings.Contains(b, bCl.Company.String()) || strings.Contains(b, orgOf(opCl)) || strings.Contains(b, opCl.Company.String()) {
			t.Fatalf("org scope %s: %s", p, b)
		}
	}
	if rec := call(bTok, "GET", "/api/operator/audit", ""); rec.Code != 200 || strings.Contains(rec.Body.String(), "brand.update") || !strings.Contains(rec.Body.String(), bCl.Company.String()) {
		t.Fatalf("org audit %d %s", rec.Code, rec.Body)
	}
	for _, p := range []string{"me", "plans", "tax", "access"} {
		want("org "+p, call(bTok, "GET", "/api/operator/"+p, ""), 403)
	}
	want("org brand", call(bTok, "PUT", "/api/operator/brand", `{}`), 403)
	want("org grants", call(bTok, "POST", acc, grantOrg(orgOf(bCl))), 403)
	if ok, _ := svc.IsOperator(ctx, bCl.Account); ok { // dipakai endpoint kurs
		t.Fatal("org level counts as operator")
	}
	susp := func(cl auth.Claims, act string) string { return "/api/operator/companies/" + cl.Company.String() + "/" + act }
	want("org suspends foreign", call(bTok, "POST", susp(opCl, "suspend"), `{"reason":"x"}`), 404)
	want("org suspends own", call(bTok, "POST", susp(bCl, "suspend"), `{"reason":"x"}`), 204)
	want("org activates own", call(bTok, "POST", susp(bCl, "activate"), ""), 204)
	want("platform suspends", call(opTok, "POST", susp(bCl, "suspend"), `{"reason":"x"}`), 204)
	want("org re-suspends platform suspension", call(bTok, "POST", susp(bCl, "suspend"), `{"reason":"x"}`), 403)
	want("org lifts platform suspension", call(bTok, "POST", susp(bCl, "activate"), ""), 403)
	want("platform activates", call(opTok, "POST", susp(bCl, "activate"), ""), 204)
	// keluar dari organisasi = akses gugur
	_, err = owner.Exec(ctx, `UPDATE platform_operators SET organization_id = $2 WHERE account_id = $1`, bCl.Account, orgOf(opCl))
	must(err)
	want("no longer in organization", call(bTok, "GET", "/api/operator/companies", ""), 403)
	// pencabutan
	want("platform revokes super", call(opTok, "DELETE", acc+"/"+suCl.Account.String(), ""), 403)
	want("super revokes super", call(suTok, "DELETE", acc+"/"+suCl.Account.String(), ""), 403)
	if tag, err := pool.Exec(ctx, `DELETE FROM platform_operators WHERE level = 'super'`); err != nil || tag.RowsAffected() != 0 {
		t.Fatalf("siak_app removed super: %v %v", tag, err)
	}
	want("platform revokes org", call(opTok, "DELETE", acc+"/"+bCl.Account.String(), ""), 204)
	want("super grants platform", call(suTok, "POST", acc, `{"email":" `+strings.ToUpper(mail)+`","level":"platform"}`), 204)
	want("platform revokes platform", call(opTok, "DELETE", acc+"/"+bCl.Account.String(), ""), 403)
	want("super revokes platform", call(suTok, "DELETE", acc+"/"+bCl.Account.String(), ""), 204)
	want("revoked at once", call(bTok, "GET", "/api/operator/companies", ""), 403)
	want("super revokes first platform", call(suTok, "DELETE", acc+"/"+opCl.Account.String(), ""), 204)
	want("super sees audit", call(suTok, "GET", "/api/operator/audit", ""), 200)

	// audit operator: tercatat dan append-only bagi aplikasi
	var n int
	must(owner.QueryRow(ctx, `SELECT count(*) FROM operator_audit WHERE account_id = $1 AND action IN ('company.suspend','company.activate')`, opCl.Account).Scan(&n))
	if n != 4 {
		t.Fatalf("audit rows %d", n)
	}
	for _, q := range []string{`UPDATE operator_audit SET action = 'x'`, `DELETE FROM operator_audit`} {
		if _, err := pool.Exec(ctx, q); err == nil {
			t.Fatalf("siak_app allowed: %s", q)
		}
	}
}

func TestBrandInput(t *testing.T) {
	pic := func(w, h int) *[]byte {
		var b bytes.Buffer
		if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		v := b.Bytes()
		return &v
	}
	svg := []byte(`<svg onload="alert(1)"/>`)
	for n, in := range map[string]BrandInput{
		"name": {Name: strings.Repeat("a", 41)}, "nul": {Headline: "a\x00b"}, "css": {Color: "red;}"}, "svg": {Logo: &svg}, "big": {Logo: pic(601, 10)}, "bg png": {LoginBG: pic(4, 4)},
		"js": {BrandExtra: BrandExtra{TermsURL: "javascript:alert(1)"}}, "mail": {BrandExtra: BrandExtra{Email: "x"}}, "wa": {BrandExtra: BrandExtra{WhatsApp: "12"}},
	} {
		if err := in.normalize(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s accepted: %v", n, err)
		}
	}
	ok := BrandInput{Name: " Buku\r\nKlien ", Color: "#C0392B", Logo: pic(600, 200), Favicon: &[]byte{}, BrandExtra: BrandExtra{WhatsApp: "0812-3456-789", TermsURL: "https://x.id/s"}}
	if err := ok.normalize(); err != nil || ok.Name != "Buku Klien" || ok.Color != "#c0392b" || ok.WhatsApp != "628123456789" {
		t.Fatalf("%v %+v", err, ok)
	}
}

func chiRouter(h *Handler) http.Handler {
	r := chi.NewRouter()
	h.Routes(r)
	return r
}

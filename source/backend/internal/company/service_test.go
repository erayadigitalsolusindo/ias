package company

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"siak/internal/auth"
	"siak/internal/config"
	"siak/internal/db"
	"siak/internal/rbac"
)

type capture struct{ body string }

func (c *capture) Send(_ context.Context, _, _, body string) error { c.body = body; return nil }

var tokRe = regexp.MustCompile(`token=([\w-]+)`)

type env struct {
	t    *testing.T
	ctx  context.Context
	pool *pgxpool.Pool
	auth *auth.Service
	svc  *Service
	mail *capture
	sfx  string
}

// user signs a fresh verified account in (via SSO path) and returns its claims.
func (e *env) user(name string) (auth.Claims, string) {
	email := fmt.Sprintf("%s%s@example.com", name, e.sfx)
	tk, err := e.auth.LoginEraya(e.ctx, "http://test", name+e.sfx, email, name, true)
	if err != nil {
		e.t.Fatal(err)
	}
	cl, err := e.auth.ParseAccess(tk.Access)
	if err != nil {
		e.t.Fatal(err)
	}
	return cl, email
}

func (e *env) create(cl auth.Claims, name string) auth.Claims {
	_, access, err := e.svc.Create(e.ctx, cl, CompanyInput{Name: name})
	if err != nil {
		e.t.Fatal(err)
	}
	out, err := e.auth.ParseAccess(access)
	if err != nil || out.Company == uuid.Nil {
		e.t.Fatalf("no active company in token: %v", err)
	}
	return out
}

func is(t *testing.T, got, want error, msg string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: got %v want %v", msg, got, want)
	}
}

// Needs PostgreSQL (TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL); skipped otherwise.
func TestCompanyIsolationAndAccess(t *testing.T) {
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
	cap := &capture{}
	cfg := config.Config{SecretKey: make([]byte, 32), WebBaseURL: "http://x"}
	as := auth.New(pool, cap, cfg)
	e := &env{t: t, ctx: ctx, pool: pool, auth: as, svc: New(pool, as, cap, cfg), mail: cap, sfx: time.Now().Format("150405.000000")}

	// --- validasi input: NPWP opsional, PKP wajib NPWP
	a, aEmail := e.user("a")
	b, bEmail := e.user("b")
	npwp := "12.345"
	_, _, err = e.svc.Create(ctx, a, CompanyInput{Name: "X", NPWP: &npwp})
	is(t, err, ErrInvalid, "bad npwp")
	_, _, err = e.svc.Create(ctx, a, CompanyInput{Name: "X", IsPKP: true})
	is(t, err, ErrInvalid, "pkp without npwp")

	// --- dua perusahaan terpisah
	a1 := e.create(a, "Perusahaan A")
	b2 := e.create(b, "Perusahaan B")
	if a1.Company == b2.Company {
		t.Fatal("same company id")
	}
	if c, _, err := e.svc.Get(ctx, a1); err != nil || c.CreatedAt == nil || c.BooksStart == nil || !strings.HasSuffix(*c.BooksStart, "-01-01") {
		t.Fatalf("profile setup info: %+v (%v)", c, err)
	}
	// kode: bawaan inisial, bisa diubah, tidak hilang bila tidak dikirim, format diperiksa
	for _, x := range []struct{ in, want string }{{"", "PA"}, {"ab-1", "AB-1"}, {"", "AB-1"}} {
		c, err := e.svc.Update(ctx, a1, CompanyInput{Name: "Perusahaan A", Code: x.in})
		if err != nil || c.Code != x.want {
			t.Fatalf("code %q -> %q (%v), want %q", x.in, c.Code, err, x.want)
		}
	}
	_, err = e.svc.Update(ctx, a1, CompanyInput{Name: "Perusahaan A", Code: "a b"})
	is(t, err, ErrInvalid, "bad code")
	forged := auth.Claims{Account: b.Account, Session: b.Session, Company: a1.Company} // B memalsukan company A
	_, _, err = e.svc.Get(ctx, forged)
	is(t, err, ErrForbidden, "non-member reads other company")
	// kop dokumen: gambar yang tidak dikirim tetap, "" menghapus, perusahaan lain tidak bisa membaca atau mengubah
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewNRGBA(image.Rect(0, 0, 4, 2))); err != nil {
		t.Fatal(err)
	}
	logo, svg := pic.Bytes(), []byte("<svg/>")
	is(t, e.svc.SaveLetterhead(ctx, a1, LetterheadInput{Logo: &svg}), ErrInvalid, "svg letterhead")
	is(t, e.svc.SaveLetterhead(ctx, a1, LetterheadInput{Contact: "a\nb"}), ErrInvalid, "multi-line contact")
	is(t, e.svc.SaveLetterhead(ctx, a1, LetterheadInput{Address: "Jl. A\nSemarang", Logo: &logo}), nil, "save letterhead")
	is(t, e.svc.SaveLetterhead(ctx, a1, LetterheadInput{Address: "Jl. B", SignerName: "Budi"}), nil, "update letterhead")
	if l, err := e.svc.Letterhead(ctx, a1); err != nil || l.Address != "Jl. B" || l.SignerName != "Budi" || !bytes.Equal(l.Logo, logo) || l.Signature != nil {
		t.Fatalf("letterhead %+v (%v)", l, err)
	}
	is(t, e.svc.SaveLetterhead(ctx, a1, LetterheadInput{Logo: &[]byte{}}), nil, "remove letterhead logo")
	if l, _ := e.svc.Letterhead(ctx, a1); l.Logo != nil {
		t.Fatal("letterhead logo not removed")
	}
	if l, err := e.svc.Letterhead(ctx, b2); err != nil || l.Address != "" {
		t.Fatalf("empty letterhead %+v (%v)", l, err)
	}
	_, err = e.svc.Letterhead(ctx, forged)
	is(t, err, ErrForbidden, "non-member reads letterhead")
	is(t, e.svc.SaveLetterhead(ctx, forged, LetterheadInput{}), ErrForbidden, "non-member edits letterhead")
	_, err = e.auth.SwitchCompany(ctx, a1, b2.Company)
	is(t, err, auth.ErrForbidden, "switch to foreign company")
	if l, _ := e.svc.List(ctx, a.Account); len(l) != 1 || l[0].ID != a1.Company || l[0].Role != "owner" {
		t.Fatalf("A sees %+v", l)
	}

	// --- RLS langsung lewat siak_app: tiap perusahaan hanya melihat barisnya sendiri
	count := func(company uuid.UUID, table string) (n int) {
		err := db.WithCompany(ctx, pool, company, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n)
		})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, tbl := range []string{"roles", "role_permissions", "company_onboarding", "activity_log"} {
		var total int
		pool.QueryRow(ctx, `SELECT count(*) FROM `+tbl).Scan(&total)
		if total != 0 {
			t.Fatalf("%s visible without company context: %d", tbl, total)
		}
		if count(a1.Company, tbl) == 0 || count(b2.Company, tbl) == 0 {
			t.Fatalf("%s empty for own company", tbl)
		}
	}
	var leak int
	db.WithCompany(ctx, pool, a1.Company, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM roles WHERE company_id = $1`, b2.Company).Scan(&leak)
	})
	if leak != 0 {
		t.Fatalf("A reads B roles: %d", leak)
	}
	// log aktivitas append-only
	for _, q := range []string{`UPDATE activity_log SET action = 'x'`, `DELETE FROM activity_log`} {
		err := db.WithCompany(ctx, pool, a1.Company, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, q); return err })
		if err == nil {
			t.Fatalf("activity_log allowed: %s", q)
		}
	}

	// --- undangan, peran, matriks
	roles, err := e.svc.Roles(ctx, a1)
	if err != nil || len(roles) != 5 {
		t.Fatalf("roles: %v %v", len(roles), err)
	}
	var viewer, owner Role
	for _, r := range roles {
		if r.Key == "viewer" {
			viewer = r
		}
		if r.Key == "owner" {
			owner = r
		}
	}
	if err := e.svc.Invite(ctx, a1, bEmail, viewer.ID); err != nil {
		t.Fatal(err)
	}
	token := tokRe.FindStringSubmatch(cap.body)[1]
	c, _ := e.user("c") // email berbeda tidak boleh memakai undangan B
	_, err = e.svc.Accept(ctx, c, token)
	is(t, err, ErrForbidden, "invite used by other email")
	cid, err := e.svc.Accept(ctx, b, token)
	if err != nil || cid != a1.Company {
		t.Fatalf("accept: %v", err)
	}
	_, err = e.svc.Accept(ctx, b, token)
	is(t, err, ErrNotFound, "invite reuse")
	if l, _ := e.svc.List(ctx, b.Account); len(l) != 2 {
		t.Fatalf("B should be in 2 companies, got %d", len(l))
	}

	bInA := auth.Claims{Account: b.Account, Session: b.Session, Company: a1.Company}
	if _, _, err = e.svc.Get(ctx, bInA); err != nil {
		t.Fatalf("viewer cannot view company: %v", err)
	}
	is(t, e.svc.Invite(ctx, bInA, "z@example.com", viewer.ID), ErrForbidden, "viewer invites")
	_, _, err = e.svc.Members(ctx, bInA)
	is(t, err, ErrForbidden, "viewer lists members")

	// matriks: owner immutable; peran lain dapat diubah dan langsung berlaku
	is(t, e.svc.SetPermissions(ctx, a1, owner.ID, nil), ErrForbidden, "owner role edit")
	is(t, e.svc.SetPermissions(ctx, a1, viewer.ID, []rbac.Perm2{{Module: "nope", Action: "view"}}), ErrInvalid, "bad perm")
	if err := e.svc.SetPermissions(ctx, a1, viewer.ID, append(viewer.Permissions, rbac.Perm2{Module: "members", Action: "view"})); err != nil {
		t.Fatal(err)
	}
	if m, _, err := e.svc.Members(ctx, bInA); err != nil || len(m) != 2 {
		t.Fatalf("viewer after grant: %d %v", len(m), err)
	}

	// pemilik terakhir tidak boleh hilang
	is(t, e.svc.RemoveMember(ctx, a1, a.Account), ErrConflict, "remove last owner")
	var admin Role
	for _, r := range roles {
		if r.Key == "admin" {
			admin = r
		}
	}
	is(t, e.svc.ChangeRole(ctx, a1, a.Account, admin.ID), ErrConflict, "demote last owner")
	is(t, e.svc.ChangeRole(ctx, bInA, a.Account, viewer.ID), ErrForbidden, "viewer changes roles")

	// perangkat: anggota dibatasi ke desktop -> web/HP ditolak saat masuk, refresh, ganti perusahaan, dan akses data
	const deskUA = "Mozilla/5.0 (Windows NT 10.0) Chrome/140.0 IASkuDesktop"
	desk, web := rbac.WithPlatform(ctx, deskUA), rbac.WithPlatform(ctx, "Mozilla/5.0 (Windows NT 10.0) Chrome/140.0")
	phone := rbac.WithPlatform(ctx, "Mozilla/5.0 (Linux; Android 15) Mobile Safari/537.36")
	loginB := func(c context.Context) (auth.Tokens, error) { return e.auth.LoginEraya(c, "http://test", "b"+e.sfx, bEmail, "b", true) }
	is(t, e.svc.SetPlatforms(ctx, a1, b.Account, nil), ErrInvalid, "no platform")
	is(t, e.svc.SetPlatforms(ctx, a1, b.Account, []string{"tv"}), ErrInvalid, "unknown platform")
	is(t, e.svc.SetPlatforms(ctx, a1, a.Account, []string{"web"}), ErrForbidden, "owner restricted")
	is(t, e.svc.SetPlatforms(ctx, bInA, b.Account, []string{"web"}), ErrForbidden, "viewer sets platforms")
	if err := e.svc.SetPlatforms(ctx, a1, b.Account, []string{"desktop"}); err != nil {
		t.Fatal(err)
	}
	_, _, err = e.svc.Get(web, bInA)
	is(t, err, ErrForbidden, "web blocked in company A")
	if _, _, err = e.svc.Get(desk, bInA); err != nil {
		t.Fatalf("desktop allowed: %v", err)
	}
	_, err = e.auth.SwitchCompany(phone, bInA, a1.Company)
	is(t, err, auth.ErrPlatform, "phone switches to A")
	webTok, err := loginB(web) // B masih pemilik perusahaan B, jadi tetap bisa masuk dari web
	if err != nil {
		t.Fatal(err)
	}
	if cl, _ := e.auth.ParseAccess(webTok.Access); cl.Company != b2.Company {
		t.Fatalf("web login lands in %v", cl.Company)
	}
	if _, err = pool.Exec(ctx, `UPDATE company_members SET platforms = '{desktop}' WHERE account_id = $1`, b.Account); err != nil {
		t.Fatal(err)
	}
	_, err = loginB(web)
	is(t, err, auth.ErrPlatform, "web login")
	_, err = loginB(phone)
	is(t, err, auth.ErrPlatform, "phone login")
	_, err = e.auth.Refresh(web, webTok.Refresh)
	is(t, err, auth.ErrPlatform, "web refresh")
	if _, err = loginB(desk); err != nil {
		t.Fatalf("desktop login: %v", err)
	}

	// log aktivitas mencatat semuanya
	act, err := e.svc.Activity(ctx, a1, ActivityFilter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, x := range act {
		seen[x.Action] = true
	}
	for _, want := range []string{"company.create", "member.invite", "member.join", "member.platforms", "role.permissions"} {
		if !seen[want] {
			t.Fatalf("activity missing %s (have %v)", want, seen)
		}
	}
	// filter log: awalan "member." hanya memuat member.*; pencarian teks menyaring.
	fl, err := e.svc.Activity(ctx, a1, ActivityFilter{Actions: []string{"member."}, Limit: 50})
	if err != nil || len(fl) == 0 {
		t.Fatalf("filter awalan: %d %v", len(fl), err)
	}
	for _, x := range fl {
		if !strings.HasPrefix(x.Action, "member.") {
			t.Fatalf("filter awalan bocor: %s", x.Action)
		}
	}
	if none, _ := e.svc.Activity(ctx, a1, ActivityFilter{Q: "tidak-ada-" + e.sfx, Limit: 50}); len(none) != 0 {
		t.Fatalf("pencarian: %d", len(none))
	}

	// izin per submenu: members.users saja -> daftar anggota boleh, daftar peran (members.roles) ditolak.
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(e.svc.SetPermissions(ctx, a1, viewer.ID, []rbac.Perm2{{Module: "members.users", Action: "view"}}))
	if _, _, err := e.svc.Members(rbac.WithPath(ctx, "/api/company/members"), bInA); err != nil {
		t.Fatalf("members.users view: %v", err)
	}
	if _, err := e.svc.Roles(rbac.WithPath(ctx, "/api/company/roles"), bInA); err == nil {
		t.Fatal("members.roles harus ditolak bila hanya members.users")
	}
	_ = aEmail
}

func TestInitials(t *testing.T) {
	for in, want := range map[string]string{"PT Nusantara Niaga Sejahtera": "NNS", "CV. Maju-Jaya": "MJ", "PT": "P", "toko 99": "T9", "PTerang Abadi": "PA"} {
		if got := initials(in); got != want {
			t.Errorf("initials(%q) = %q, want %q", in, got, want)
		}
	}
}

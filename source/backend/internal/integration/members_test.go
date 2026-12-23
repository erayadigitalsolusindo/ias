package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
	"siak/internal/ledger"
)

// Server SSO memberi, mengubah, dan mencabut akses serta mengakhiri sesi lewat kunci API members:write.
func TestAPIMembers(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	must(t, db.Migrate(ctx, ownerDSN))
	pool, err := db.Connect(ctx, appDSN)
	must(t, err)
	defer pool.Close()
	owner, err := db.Connect(ctx, ownerDSN)
	must(t, err)
	defer owner.Close()

	const iss = "https://hr.test/api/oidc"
	cfg := config.Config{SecretKey: make([]byte, 32), WebBaseURL: "http://x", SSOIssuer: iss, PaymentProvider: "off"}
	as := auth.New(pool, nopMail{}, cfg)
	cs := company.New(pool, as, nopMail{}, cfg)
	svc := New(pool, cs, ledger.New(cs), cfg.SecretKey, nil)
	ah := auth.NewHandler(as, nil, nil)
	r := chi.NewRouter()
	(&Handler{svc: svc}).public(r)
	ah.Routes(r)

	sfx := uuid.NewString()[:8]
	mail := func(n string) string { return n + "-" + sfx + "@m.test" }
	sub := func(n string) string { return n + "-" + sfx }
	owned := func(n string) auth.Claims { // akun sandi pemilik + perusahaannya; terverifikasi, tanpa identitas SSO
		t.Helper()
		must(t, as.Register(ctx, mail(n), n, "Sandi-Panjang-123"))
		_, err := pool.Exec(ctx, `UPDATE accounts SET email_verified_at = now() WHERE email = $1`, mail(n))
		must(t, err)
		tk, err := as.Login(ctx, mail(n), "Sandi-Panjang-123", "")
		must(t, err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT " + n})
		must(t, err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	ownA, ownB := owned("owna"), owned("ownb")
	newKey := func(cl auth.Claims, scopes ...string) Key {
		t.Helper()
		k, err := svc.CreateKey(ctx, cl, KeyInput{Name: "Eraya HR", Scopes: scopes, RatePerMin: 6000})
		must(t, err)
		return k
	}
	keyA, keyB, keyRead := newKey(ownA, "members:write"), newKey(ownB, "members:write"), newKey(ownA, "master:read", "journal:write")

	call := func(k Key, method, uri string, body any) (int, string) {
		b, _ := json.Marshal(body)
		if body == nil {
			b = nil
		}
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		req := httptest.NewRequest(method, uri, bytes.NewReader(b))
		req.Header.Set("X-Siak-Key", k.KeyID)
		req.Header.Set("X-Siak-Timestamp", ts)
		req.Header.Set("X-Siak-Signature", sign(k.Secret, ts, method, uri, b))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	want := func(what string, code int, body string, wantCode int, contains string) {
		t.Helper()
		if code != wantCode || !strings.Contains(body, contains) {
			t.Fatalf("%s: %d %s, mau %d %s", what, code, body, wantCode, contains)
		}
	}
	put := func(k Key, n, email, role string) (int, string) {
		return call(k, "PUT", "/api/v1/members/"+sub(n), company.APIMemberInput{Issuer: iss, Email: email, Name: n, Role: role})
	}
	del := func(k Key, n string) (int, string) {
		return call(k, "DELETE", "/api/v1/members/"+sub(n)+"?issuer="+"https%3A%2F%2Fhr.test%2Fapi%2Foidc", nil)
	}
	logout := func(k Key, n, sid string) {
		t.Helper()
		c, b := call(k, "POST", "/api/v1/members/"+sub(n)+"/logout", company.APILogoutInput{Issuer: iss, SID: sid})
		want("logout "+n, c, b, 204, "")
	}
	role := func(cl auth.Claims, email string) (key string) {
		t.Helper()
		err := db.WithCompany(ctx, pool, cl.Company, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT r.key FROM company_members m JOIN roles r ON r.id = m.role_id JOIN accounts a ON a.id = m.account_id
				WHERE m.company_id = $1 AND lower(a.email) = $2`, cl.Company, email).Scan(&key)
		})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal(err)
		}
		return
	}
	logs := func(cl auth.Claims, action string) (n int) { // hanya log yang pelakunya kunci API
		t.Helper()
		must(t, db.WithCompany(ctx, pool, cl.Company, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM activity_log WHERE company_id = $1 AND action = $2 AND account_id IS NULL AND detail->>'api_key_name' = 'Eraya HR'`, cl.Company, action).Scan(&n)
		}))
		return
	}
	login := func(n, email, sid string) auth.Tokens {
		t.Helper()
		tk, err := as.LoginSSO(ctx, iss, sub(n), sid, email, n, true)
		must(t, err)
		return tk
	}
	live := func(tk auth.Tokens) bool { // token akses yang masih berlaku dipakai langsung
		t.Helper()
		req := httptest.NewRequest("GET", "/api/me", nil)
		req.Header.Set("Authorization", "Bearer "+tk.Access)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != 200 && w.Code != 401 {
			t.Fatalf("/api/me: %d %s", w.Code, w.Body)
		}
		_, err := as.Refresh(ctx, tk.Refresh)
		if (err == nil) != (w.Code == 200) {
			t.Fatalf("token akses %d tetapi refresh %v", w.Code, err)
		}
		return w.Code == 200
	}

	t.Run("scope dan peran", func(t *testing.T) {
		for _, x := range [][2]string{{"GET", "/api/v1/roles"}, {"PUT", "/api/v1/members/x"}, {"DELETE", "/api/v1/members/x"}, {"POST", "/api/v1/members/x/logout"}} {
			c, b := call(keyRead, x[0], x[1], map[string]string{})
			want("tanpa scope "+x[0], c, b, 403, "insufficient_scope")
		}
		c, b := call(keyA, "GET", "/api/v1/roles", nil)
		want("peran", c, b, 200, `{"key":"accountant"}`)
		if strings.Contains(b, "owner") {
			t.Fatalf("owner tidak boleh ditawarkan: %s", b)
		}
		c, b = call(keyA, "GET", "/api/v1/company", nil)
		want("members:write bukan izin baca", c, b, 403, "insufficient_scope")
	})

	t.Run("izin peran", func(t *testing.T) {
		keyRole := newKey(ownA, "roles:write")
		const uri = "/api/v1/role-permissions"
		perms := func(k Key, key string) string {
			t.Helper()
			c, b := call(k, "GET", uri, nil)
			want("baca izin", c, b, 200, `"tree":[{"module":"company"`)
			var out company.APIPermissions
			must(t, json.Unmarshal([]byte(b), &out))
			for _, r := range out.Roles {
				if r.Key == key {
					s, _ := json.Marshal(r.Permissions)
					return string(s)
				}
			}
			return ""
		}
		one := map[string]any{"permissions": []map[string]string{{"module": "sales.invoices", "action": "view"}}}
		for _, m := range []string{"GET", "PUT"} { // members:write tidak cukup untuk mengubah isi peran
			u := uri
			if m == "PUT" {
				u += "/staff"
			}
			c, b := call(keyA, m, u, one)
			want("tanpa scope", c, b, 403, "insufficient_scope")
		}
		if perms(keyRole, "owner") != "" {
			t.Fatal("owner tidak boleh ditawarkan")
		}
		c, b := call(keyRole, "PUT", uri+"/staff", one)
		want("ubah", c, b, 204, "")
		if p := perms(keyRole, "staff"); !strings.Contains(p, `"sales.invoices"`) || strings.Contains(p, "banking") || logs(ownA, "role.permissions") != 1 {
			t.Fatalf("izin staff: %s", p)
		}
		if p := perms(newKey(ownB, "roles:write"), "staff"); !strings.Contains(p, "banking") {
			t.Fatalf("perusahaan lain ikut berubah: %s", p)
		}
		for _, x := range []struct {
			key, body, err string
			code           int
		}{{"owner", `{"permissions":[]}`, "owner_protected", 403}, {"hantu", `{"permissions":[]}`, "role_not_found", 422},
			{"staff", `{}`, "invalid_input", 400}, {"staff", `{"permissions":[{"module":"x","action":"view"}]}`, "invalid_input", 400}} {
			c, b := call(keyRole, "PUT", uri+"/"+x.key, json.RawMessage(x.body))
			want(x.key+x.body, c, b, x.code, x.err)
		}
		if p := perms(keyRole, "staff"); !strings.Contains(p, `"sales.invoices"`) {
			t.Fatalf("permintaan yang ditolak mengubah izin: %s", p)
		}
	})

	t.Run("beri, ubah, cabut", func(t *testing.T) {
		c, b := put(keyA, "budi", mail("Budi"), "staff")
		want("beri", c, b, 200, `"role":"staff"`)
		c, b = put(keyA, "budi", mail("budi"), "staff")
		want("ulang", c, b, 200, "")
		if role(ownA, mail("budi")) != "staff" || role(ownB, mail("budi")) != "" || logs(ownA, "member.join") != 1 {
			t.Fatal("harus sekali menjadi staff di A saja")
		}
		c, b = put(keyA, "budi", "diabaikan-"+mail("budi"), "accountant")
		want("ubah; email baru tidak membuat akun kedua", c, b, 200, "")
		if role(ownA, mail("budi")) != "accountant" || logs(ownA, "member.role") != 1 {
			t.Fatal("peran tidak berubah")
		}
		c, b = put(keyA, "budi", mail("budi"), "raja")
		want("peran tidak dikenal", c, b, 422, "role_not_found")
		c, b = put(keyA, "budi", "bukan email", "staff")
		want("sub dikenal, email rusak", c, b, 400, "invalid_input")

		tk := login("budi", mail("budi"), "s1")
		if !live(tk) {
			t.Fatal("sesi baru harus aktif")
		}
		c, b = del(keyB, "budi")
		want("cabut lewat perusahaan lain", c, b, 204, "")
		if role(ownA, mail("budi")) != "accountant" || !live(tk) {
			t.Fatal("kunci B menyentuh anggota A")
		}
		for range 2 {
			c, b = del(keyA, "budi")
			want("cabut", c, b, 204, "")
		}
		if role(ownA, mail("budi")) != "" || live(tk) || logs(ownA, "member.remove") != 1 {
			t.Fatal("akses belum tercabut, atau dicatat dua kali")
		}
		c, b = del(keyA, "tidak-ada")
		want("cabut sub tak dikenal", c, b, 204, "")
		c, b = put(keyA, "budi", mail("budi"), "staff")
		want("beri lagi", c, b, 200, "")
	})

	t.Run("issuer berbeda", func(t *testing.T) {
		c, b := call(keyA, "PUT", "/api/v1/members/"+sub("iss"), company.APIMemberInput{Issuer: iss + "/", Email: mail("iss"), Role: "staff"})
		want("put", c, b, 409, "issuer_mismatch")
		c, b = call(keyA, "DELETE", "/api/v1/members/"+sub("budi"), nil)
		want("delete tanpa issuer", c, b, 409, "issuer_mismatch")
		c, b = call(keyA, "POST", "/api/v1/members/"+sub("budi")+"/logout", map[string]string{"issuer": "https://lain.test"})
		want("logout", c, b, 409, "issuer_mismatch")
		var n int
		must(t, pool.QueryRow(ctx, `SELECT count(*) FROM accounts WHERE email = $1`, mail("iss")).Scan(&n))
		if n != 0 {
			t.Fatal("akun tetap dibuat")
		}
	})

	t.Run("owner dilindungi", func(t *testing.T) {
		c, b := put(keyA, "budi", mail("budi"), "owner")
		want("beri owner", c, b, 403, "owner_protected")
		c, b = put(keyA, "ownsub", mail("owna"), "staff")
		want("ubah owner", c, b, 403, "owner_protected")
		login("ownsub", mail("owna"), "o1") // tertaut lewat login SSO
		c, b = del(keyA, "ownsub")
		want("cabut owner", c, b, 403, "owner_protected")
		if role(ownA, mail("owna")) != "owner" {
			t.Fatal("owner berubah")
		}
	})

	t.Run("sub lain pada email sama", func(t *testing.T) {
		login("lama", mail("pindah"), "")
		c, b := put(keyA, "baru", mail("pindah"), "staff")
		want("lewat API", c, b, 409, "identity_taken")
		if _, err := as.LoginSSO(ctx, iss, sub("baru"), "", mail("pindah"), "x", true); !errors.Is(err, auth.ErrIdentityTaken) {
			t.Fatalf("lewat login: %v", err)
		}
		// Tautan ke issuer lain (Eraya SSO lama) tidak menghalangi.
		_, err := as.LoginSSO(ctx, "https://sso.lama", sub("eraya"), "", mail("dua"), "x", true)
		must(t, err)
		login("dua", mail("dua"), "")
	})

	t.Run("tautan lewat API belum terbukti", func(t *testing.T) {
		// Pemegang kunci menautkan sub miliknya (jahat) ke email orang lain yang sudah punya akun.
		korban := owned("korban")
		c, b := put(keyA, "jahat", mail("korban"), "staff")
		want("put", c, b, 200, "")
		tk, err := as.LoginSSO(ctx, iss, sub("jahat"), "", mail("jahat"), "jahat", true)
		must(t, err)
		if cl, _ := as.ParseAccess(tk.Access); cl.Account == korban.Account {
			t.Fatal("masuk sebagai korban")
		}
		// Pemilik email yang sebenarnya tetap bisa masuk walau sub jahat lebih dulu ditautkan.
		c, b = put(keyA, "jahat2", mail("korban"), "staff")
		want("put kedua", c, b, 200, "")
		tk = login("asli", mail("korban"), "")
		if cl, _ := as.ParseAccess(tk.Access); cl.Account != korban.Account {
			t.Fatal("pemilik email masuk ke akun lain")
		}
		// Akun lama + sub benar: login membuktikan tautan, keanggotaan yang diberikan sebelumnya ikut.
		lama := owned("lama2")
		c, b = put(keyA, "lama2", mail("lama2"), "staff")
		want("put akun lama", c, b, 200, "")
		tk = login("lama2", mail("lama2"), "")
		if cl, _ := as.ParseAccess(tk.Access); cl.Account != lama.Account || role(ownA, mail("lama2")) != "staff" {
			t.Fatal("tautan sah gagal")
		}
	})

	t.Run("email belum terverifikasi", func(t *testing.T) {
		must(t, as.Register(ctx, mail("squat"), "Penyerobot", "Sandi-Penyerobot-1"))
		c, b := put(keyA, "squat", mail("squat"), "staff")
		want("put", c, b, 200, "")
		// Pemilik mailbox mengeklik tautan verifikasi penyerobot: sandi penyerobot tetap tidak boleh berlaku.
		_, err := pool.Exec(ctx, `UPDATE accounts SET email_verified_at = now() WHERE email = $1`, mail("squat"))
		must(t, err)
		if _, err := as.Login(ctx, mail("squat"), "Sandi-Penyerobot-1", ""); !errors.Is(err, auth.ErrCredentials) {
			t.Fatalf("sandi penyerobot masih berlaku: %v", err)
		}
	})

	t.Run("bersamaan", func(t *testing.T) {
		var wg sync.WaitGroup
		codes := make(chan string, 16)
		for i := range cap(codes) {
			wg.Go(func() {
				n := []string{"race1", "race2"}[i%2]
				c, b := put(keyA, n, mail("race"), "staff")
				codes <- n + " " + strconv.Itoa(c) + " " + b
			})
		}
		wg.Wait()
		close(codes)
		won := map[string]bool{}
		for s := range codes {
			f := strings.Fields(s)
			switch f[1] {
			case "200":
				won[f[0]] = true
			case "409":
			default:
				t.Fatal(s)
			}
		}
		var n int
		must(t, pool.QueryRow(ctx, `SELECT count(*) FROM account_identities i JOIN accounts a ON a.id = i.account_id WHERE a.email = $1`, mail("race")).Scan(&n))
		if len(won) != 1 || n != 1 {
			t.Fatalf("pemenang %v, identitas %d; mau tepat satu", won, n)
		}
	})

	t.Run("logout", func(t *testing.T) {
		c, b := put(keyA, "lo", mail("lo"), "staff")
		want("put", c, b, 200, "")
		s1, s1b, s2 := login("lo", mail("lo"), "sid1"), login("lo", mail("lo"), "sid1"), login("lo", mail("lo"), "sid2")
		lain := login("dua", mail("dua"), "sid1") // orang lain, bukan anggota A
		_, err := pool.Exec(ctx, `UPDATE accounts SET password_hash = (SELECT password_hash FROM accounts WHERE email = $2) WHERE email = $1`, mail("lo"), mail("owna"))
		must(t, err)
		lokal, err := as.Login(ctx, mail("lo"), "Sandi-Panjang-123", "")
		must(t, err)
		other, err := as.LoginSSO(ctx, "https://sso.lama", sub("lo-lama"), "", mail("lo"), "lo", true)
		must(t, err)

		logout(keyB, "lo", "sid1") // perusahaan yang tidak terkait
		logout(keyB, "lo", "")
		if !live(s1) || !live(s2) {
			t.Fatal("kunci B mengeluarkan akun A")
		}
		logout(keyA, "dua", "")
		if !live(lain) {
			t.Fatal("kunci A mengeluarkan bukan anggotanya")
		}
		logout(keyA, "lo", "sid1")
		logout(keyA, "lo", "sid1")
		if live(s1) || live(s1b) || !live(s2) || !live(lokal) || !live(other) {
			t.Fatal("logout per sid salah sasaran")
		}
		if logs(ownA, "member.sso_logout") != 1 {
			t.Fatal("log logout harus sekali")
		}
		// id_token yang terbit sesaat sebelum HR keluar tidak membuka sesi baru.
		if _, err := as.LoginSSO(ctx, iss, sub("lo"), "sid1", mail("lo"), "lo", true); !errors.Is(err, auth.ErrInvalidToken) {
			t.Fatalf("sid berakhir masih bisa masuk: %v", err)
		}
		s3 := login("lo", mail("lo"), "sid3")
		logout(keyA, "lo", "")
		if live(s2) || live(s3) || !live(lokal) || !live(other) {
			t.Fatal("logout semua sesi salah sasaran")
		}
		if !live(login("lo", mail("lo"), "sid3")) {
			t.Fatal("setelah logout semua, sesi HR yang masih aktif boleh masuk lagi")
		}

		// Dikeluarkan lewat layar IAS (bukan API) lalu HR keluar: sesi tetap diakhiri.
		s4 := login("lo", mail("lo"), "sid4")
		cl4, _ := as.ParseAccess(s4.Access)
		must(t, cs.RemoveMember(ctx, ownA, cl4.Account))
		if !live(s4) {
			t.Fatal("RemoveMember tidak mengakhiri sesi")
		}
		logout(keyA, "lo", "sid4")
		if live(s4) {
			t.Fatal("logout setelah keanggotaan dicabut tidak berfungsi")
		}
	})

	t.Run("logout bersamaan dengan login", func(t *testing.T) {
		c, b := put(keyA, "lr", mail("lr"), "staff")
		want("put", c, b, 200, "")
		for i := range 20 {
			sid := "race" + strconv.Itoa(i)
			var tk auth.Tokens
			var err error
			var wg sync.WaitGroup
			wg.Go(func() { tk, err = as.LoginSSO(ctx, iss, sub("lr"), sid, mail("lr"), "lr", true) })
			wg.Go(func() { logout(keyA, "lr", sid) })
			wg.Wait()
			if err == nil && live(tk) {
				t.Fatal("sesi lolos dari logout yang bersamaan")
			}
		}
	})

	t.Run("akses dukungan", func(t *testing.T) {
		su := owned("super")
		_, err := owner.Exec(ctx, `INSERT INTO platform_operators (account_id, level) VALUES ($1,'super')`, su.Account)
		must(t, err)
		defer owner.Exec(ctx, `DELETE FROM platform_operators WHERE account_id = $1`, su.Account) //nolint:errcheck
		_, err = cs.EnterSupport(ctx, su, company.SupportInput{CompanyID: ownA.Company, Reason: "uji"})
		must(t, err)
		tk := login("super", mail("super"), "sup1")
		c, b := del(keyA, "super")
		want("cabut", c, b, 204, "")
		logout(keyA, "super", "")
		if role(ownA, mail("super")) != "admin" || !live(tk) {
			t.Fatal("akses dukungan ikut tercabut")
		}
		// Baris dukungan yang sudah lewat waktu tersembunyi dari aplikasi; tidak boleh menggagalkan pemberian akses.
		_, err = owner.Exec(ctx, `UPDATE company_members SET support_until = now() - interval '1 minute' WHERE account_id = $1 AND support_until IS NOT NULL`, su.Account)
		must(t, err)
		c, b = put(keyA, "super", mail("super"), "viewer")
		want("beri", c, b, 200, "")
		if role(ownA, mail("super")) != "viewer" {
			t.Fatal("tidak menjadi anggota tetap")
		}
	})

	t.Run("batas paket hanya untuk anggota baru", func(t *testing.T) {
		cfg.PaymentProvider = "sandbox"
		cp := company.New(pool, as, nopMail{}, cfg)
		var kid uuid.UUID
		must(t, pool.QueryRow(ctx, `SELECT id FROM api_key_lookup($1)`, keyA.KeyID).Scan(&kid))
		setExpired(t, ctx, owner, ownA.Company)
		in := company.APIMemberInput{Issuer: iss, Email: mail("lr"), Name: "x", Role: "viewer"}
		if _, err := cp.PutAPIMember(ctx, ownA.Company, kid, sub("lr"), in); err != nil {
			t.Fatalf("ubah peran anggota lama: %v", err)
		}
		in.Email = mail("paket")
		if _, err := cp.PutAPIMember(ctx, ownA.Company, kid, sub("paket"), in); !errors.Is(err, company.ErrPlanExpired) {
			t.Fatalf("anggota baru: %v", err)
		}
	})
}

func setExpired(t *testing.T, ctx context.Context, owner *pgxpool.Pool, co uuid.UUID) {
	t.Helper()
	_, err := owner.Exec(ctx, `UPDATE subscriptions SET status = 'trial', trial_ends_at = now() - interval '1 day' WHERE organization_id = (SELECT organization_id FROM companies WHERE id = $1)`, co)
	must(t, err)
}

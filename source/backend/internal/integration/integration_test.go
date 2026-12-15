package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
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

type nopMail struct{}

func (nopMail) Send(context.Context, string, string, string) error { return nil }

func TestPureHelpers(t *testing.T) {
	if !ipAllowed(nil, "1.2.3.4:1") || !ipAllowed([]string{"10.0.0.0/8", "1.2.3.4"}, "10.1.2.3:9") || !ipAllowed([]string{"1.2.3.4"}, "1.2.3.4:9") {
		t.Fatal("ip harus diizinkan")
	}
	if ipAllowed([]string{"10.0.0.0/8"}, "11.0.0.1:9") || ipAllowed([]string{"10.0.0.0/8"}, "bukan-ip") {
		t.Fatal("ip harus ditolak")
	}
	for _, ip := range []string{"127.0.0.1", "10.1.1.1", "192.168.0.1", "169.254.169.254", "::1", "0.0.0.0"} {
		if !blockedIP(net.ParseIP(ip)) {
			t.Fatalf("%s harus diblokir", ip)
		}
	}
	if blockedIP(net.ParseIP("8.8.8.8")) {
		t.Fatal("ip publik tidak boleh diblokir")
	}
	var l limiter
	id, now := uuid.New(), time.Unix(6000, 0)
	if !l.allow(id, 2, now) || !l.allow(id, 2, now) || l.allow(id, 2, now) || !l.allow(id, 2, now.Add(time.Minute)) {
		t.Fatal("batas laju salah")
	}
	if (&KeyInput{Name: "x", Scopes: []string{"journal:write"}, AllowedIPs: []string{"300.1.1.1"}}).normalize() == nil {
		t.Fatal("ip salah harus ditolak")
	}
	if (&EndpointInput{URL: "http://x.test/h", Events: []string{"ping"}}).normalize() == nil {
		t.Fatal("webhook wajib https")
	}
}

func TestPublicAPIFlow(t *testing.T) {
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
	cfg := config.Config{SecretKey: make([]byte, 32), WebBaseURL: "http://x"}
	as := auth.New(pool, nopMail{}, cfg)
	cs := company.New(pool, as, nopMail{}, cfg)
	led := ledger.New(cs)
	svc := New(pool, cs, led, cfg.SecretKey, nil)
	h := &Handler{svc: svc}
	r := chi.NewRouter()
	h.public(r)

	sfx := time.Now().Format("150405.000000")
	tk, err := as.LoginEraya(ctx, "http://test", "api"+sfx, "api"+sfx+"@example.com", "api", true)
	must(t, err)
	cl, _ := as.ParseAccess(tk.Access)
	_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT API"})
	must(t, err)
	cl, _ = as.ParseAccess(access)
	must(t, led.ApplyTemplate(ctx, cl, "dagang"))

	key, err := svc.CreateKey(ctx, cl, KeyInput{Name: "erp", Scopes: []string{"journal:write", "journal:read", "master:read"}, AllowedIPs: []string{"10.9.9.9"}})
	must(t, err)
	call := func(method, uri, remote string, body any, secret string, skew time.Duration) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		if body == nil {
			b = nil
		}
		ts := strconv.FormatInt(time.Now().Add(skew).Unix(), 10)
		req := httptest.NewRequest(method, uri, bytes.NewReader(b))
		req.RemoteAddr = remote
		req.Header.Set("X-Siak-Key", key.KeyID)
		req.Header.Set("X-Siak-Timestamp", ts)
		req.Header.Set("X-Siak-Signature", sign(secret, ts, method, uri, b))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	in := ledger.ExtJournalInput{Source: "erp", Ref: "INV-1", Date: time.Now().Format("2006-01-02"), Memo: "penjualan",
		Lines: []ledger.ExtLine{{AccountCode: "1101", Debit: 100000}, {AccountCode: "4101", Credit: 100000}}}
	code := func(w *httptest.ResponseRecorder) int { return w.Code }

	if c := code(call("POST", "/api/v1/journals", "1.2.3.4:5", in, key.Secret, 0)); c != 403 {
		t.Fatalf("ip di luar whitelist: %d", c)
	}
	if c := code(call("POST", "/api/v1/journals", "10.9.9.9:5", in, "salah", 0)); c != 401 {
		t.Fatalf("tanda tangan salah: %d", c)
	}
	if c := code(call("POST", "/api/v1/journals", "10.9.9.9:5", in, key.Secret, -time.Hour)); c != 401 {
		t.Fatalf("timestamp basi: %d", c)
	}
	if w := call("GET", "/api/v1/company", "10.9.9.9:5", nil, key.Secret, 0); w.Code != 200 || !strings.Contains(w.Body.String(), cl.Company.String()) || !strings.Contains(w.Body.String(), "PT API") {
		t.Fatalf("perusahaan pemilik kunci: %d %s", w.Code, w.Body)
	}
	w := call("POST", "/api/v1/journals", "10.9.9.9:5", in, key.Secret, 0)
	if w.Code != 201 {
		t.Fatalf("buat: %d %s", w.Code, w.Body)
	}
	var j1, j2 ledger.ExtJournal
	_ = json.Unmarshal(w.Body.Bytes(), &j1)
	w = call("POST", "/api/v1/journals", "10.9.9.9:5", in, key.Secret, 0)
	_ = json.Unmarshal(w.Body.Bytes(), &j2)
	if w.Code != 200 || j1.ID != j2.ID || j1.Status != "draft" || j1.Date != in.Date || j1.Total != 100000 || j2.Total != 100000 || j1.ReversalStatus != nil {
		t.Fatalf("idempoten: %d %+v %+v", w.Code, j1, j2)
	}
	bad := in
	bad.Ref = "INV-2"
	bad.Lines = []ledger.ExtLine{{AccountCode: "1101", Debit: 100000}, {AccountCode: "4101", Credit: 5}}
	reject := func(want string) {
		t.Helper()
		if w := call("POST", "/api/v1/journals", "10.9.9.9:5", bad, key.Secret, 0); w.Code != 422 || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("harus 422 %s: %d %s", want, w.Code, w.Body)
		}
	}
	reject("JOURNAL_UNBALANCED")
	bad.Lines[1].Credit, bad.Lines[0].AccountCode = 100000, "9999"
	reject("ACCOUNT_INVALID") // akun tak dikenal
	accounts, err := led.Accounts(ctx, cl)
	must(t, err)
	bad.Lines[0].AccountCode = accounts[slices.IndexFunc(accounts, func(a ledger.Account) bool { return a.IsGroup })].Code
	reject("ACCOUNT_INVALID") // akun induk
	bad.Lines = bad.Lines[:0]
	reject("JOURNAL_MIN_LINES")
	if c := code(call("GET", "/api/v1/journals/erp/INV-2", "10.9.9.9:5", nil, key.Secret, 0)); c != 404 {
		t.Fatalf("kiriman yang ditolak tidak boleh tersimpan: %d", c)
	}
	if w = call("GET", "/api/v1/journals/erp/INV-1", "10.9.9.9:5", nil, key.Secret, 0); w.Code != 200 {
		t.Fatalf("status: %d %s", w.Code, w.Body)
	}

	// draf dari API boleh dihapus; ref-nya bebas lagi sehingga kiriman berikutnya membuat draf baru
	must(t, led.DeleteJournal(ctx, cl, j1.ID))
	if c := code(call("GET", "/api/v1/journals/erp/INV-1", "10.9.9.9:5", nil, key.Secret, 0)); c != 404 {
		t.Fatalf("status setelah draf dihapus: %d", c)
	}
	w = call("POST", "/api/v1/journals", "10.9.9.9:5", in, key.Secret, 0)
	_ = json.Unmarshal(w.Body.Bytes(), &j2)
	if w.Code != 201 || j2.ID == j1.ID {
		t.Fatalf("kirim ulang setelah dihapus: %d %+v", w.Code, j2)
	}
	// draf bisa diperbarui dan dihapus lewat API; jurnal terposting tidak
	upd := ledger.ExtJournalUpdate{Date: in.Date, Memo: "ubah", Lines: []ledger.ExtLine{{AccountCode: "1101", Debit: 70000}, {AccountCode: "4101", Credit: 70000}}}
	var ju ledger.ExtJournal
	w = call("PUT", "/api/v1/journals/erp/INV-1", "10.9.9.9:5", upd, key.Secret, 0)
	_ = json.Unmarshal(w.Body.Bytes(), &ju)
	if w.Code != 200 || ju.ID != j2.ID || ju.Total != 70000 || len(ju.Lines) != 2 || ju.Lines[0].AccountCode != "1101" {
		t.Fatalf("ubah draf: %d %s", w.Code, w.Body)
	}
	upd.Lines[1].Credit = 1
	if w = call("PUT", "/api/v1/journals/erp/INV-1", "10.9.9.9:5", upd, key.Secret, 0); w.Code != 422 {
		t.Fatalf("ubah jadi tak seimbang: %d %s", w.Code, w.Body)
	}
	upd.Lines[1].Credit = 70000
	if c := code(call("PUT", "/api/v1/journals/erp/TAK-ADA", "10.9.9.9:5", upd, key.Secret, 0)); c != 404 {
		t.Fatalf("ubah ref tak dikenal: %d", c)
	}
	in.Ref = "INV-DEL"
	if c := code(call("POST", "/api/v1/journals", "10.9.9.9:5", in, key.Secret, 0)); c != 201 {
		t.Fatalf("buat untuk dihapus: %d", c)
	}
	if c := code(call("DELETE", "/api/v1/journals/erp/INV-DEL", "10.9.9.9:5", nil, key.Secret, 0)); c != 204 {
		t.Fatalf("hapus draf: %d", c)
	}
	_, err = led.PostJournal(ctx, cl, j2.ID)
	must(t, err)
	if w = call("PUT", "/api/v1/journals/erp/INV-1", "10.9.9.9:5", upd, key.Secret, 0); w.Code != 422 || !strings.Contains(w.Body.String(), "JOURNAL_POSTED") {
		t.Fatalf("ubah terposting: %d %s", w.Code, w.Body)
	}
	if w = call("DELETE", "/api/v1/journals/erp/INV-1", "10.9.9.9:5", nil, key.Secret, 0); w.Code != 422 {
		t.Fatalf("hapus terposting: %d %s", w.Code, w.Body)
	}
	if err := led.DeleteJournal(ctx, cl, j2.ID); err != ledger.ErrJournalPosted {
		t.Fatalf("jurnal API terposting tidak boleh dihapus: %v", err)
	}

	// setiap perubahan jurnal punya peristiwanya; jurnal asal API selalu membawa source/ref, juga saat dihapus
	must(t, db.WithCompany(ctx, pool, cl.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO webhook_endpoints (id, company_id, url, secret_sealed, events) VALUES (gen_random_uuid(),$1,'https://x.test','\x00',$2)`, cl.Company, Events)
		return err
	}))
	rid, err := led.ReverseJournal(ctx, cl, j2.ID, in.Date)
	must(t, err)
	reversal := func() string {
		var j ledger.ExtJournal
		_ = json.Unmarshal(call("GET", "/api/v1/journals/erp/INV-1", "10.9.9.9:5", nil, key.Secret, 0).Body.Bytes(), &j)
		if j.ReversalStatus == nil {
			return ""
		}
		return *j.ReversalStatus
	}
	if s := reversal(); s != "draft" {
		t.Fatalf("status pembalik %q", s)
	}
	must(t, led.DeleteJournal(ctx, cl, rid))
	if s := reversal(); s != "" {
		t.Fatalf("pembalik dihapus, status %q", s)
	}
	rid2, err := led.ReverseJournal(ctx, cl, j2.ID, in.Date)
	must(t, err)
	_, err = led.PostJournal(ctx, cl, rid2)
	must(t, err)
	if s := reversal(); s != "posted" {
		t.Fatalf("pembalik diposting, status %q", s)
	}
	in.Ref = "INV-5"
	var j5 ledger.ExtJournal
	_ = json.Unmarshal(call("POST", "/api/v1/journals", "10.9.9.9:5", in, key.Secret, 0).Body.Bytes(), &j5)
	draft, err := led.GetJournal(ctx, cl, j5.ID)
	must(t, err)
	lines := []ledger.Line{{AccountID: draft.Lines[0].AccountID, Debit: 5}, {AccountID: draft.Lines[1].AccountID, Credit: 5}}
	must(t, led.UpdateJournal(ctx, cl, j5.ID, ledger.JournalInput{Date: in.Date, Memo: "ubah", Lines: lines}))
	must(t, led.DeleteJournal(ctx, cl, j5.ID))
	_, err = led.CreatePartner(ctx, cl, ledger.PartnerInput{Kind: "customer", Code: "W1", Name: "Webhook"})
	must(t, err)
	var evs []string
	must(t, db.WithCompany(ctx, pool, cl.Company, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT event || ' ' || (payload->'detail'->>'id') || ' ' || COALESCE(payload->'detail'->>'ref','-') || COALESCE(' balik ' || (payload->'detail'->>'reverses') || ' ' || (payload->'detail'->>'reverses_source') || '/' || (payload->'detail'->>'reverses_ref'), '') FROM webhook_deliveries`)
		if err != nil {
			return err
		}
		if evs, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM webhook_endpoints`) // sisa antrean ikut terhapus
		return err
	}))
	back := " - balik " + j2.ID.String() + " erp/INV-1" // pembalik menunjuk jurnal asal tanpa memakai source/ref-nya sendiri
	for _, want := range []string{"journal.reversed " + j2.ID.String() + " INV-1", "journal.created " + rid.String() + back, "journal.deleted " + rid.String() + back, "journal.posted " + rid2.String() + back,
		"journal.created " + j5.ID.String() + " INV-5", "journal.updated " + j5.ID.String() + " INV-5", "journal.deleted " + j5.ID.String() + " INV-5"} {
		if !slices.Contains(evs, want) {
			t.Fatalf("peristiwa %q tidak ada di %q", want, evs)
		}
	}
	if len(evs) != 10 || !slices.ContainsFunc(evs, func(s string) bool { return strings.HasPrefix(s, "partner.created ") }) {
		t.Fatalf("peristiwa: %q", evs)
	}

	// webhook: endpoint http lokal disisipkan langsung (API menolak non-https); klien uji tanpa blokir loopback
	var got struct{ sig, event string }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.sig, got.event = r.Header.Get("X-Siak-Signature"), r.Header.Get("X-Siak-Event")
	}))
	defer srv.Close()
	sealed, _ := auth.Seal(cfg.SecretKey, []byte("whsec_t"))
	must(t, db.WithCompany(ctx, pool, cl.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO webhook_endpoints (id, company_id, url, secret_sealed, events) VALUES (gen_random_uuid(),$1,$2,$3,'{journal.created}')`, cl.Company, srv.URL, sealed)
		return err
	}))
	in.Ref = "INV-4"
	if c := code(call("POST", "/api/v1/journals", "10.9.9.9:5", in, key.Secret, 0)); c != 201 {
		t.Fatalf("buat untuk webhook: %d", c)
	}
	must(t, svc.deliverDue(ctx, srv.Client()))
	if got.event != "journal.created" || got.sig == "" {
		t.Fatalf("webhook tak terkirim: %+v", got)
	}
	var st string
	must(t, db.WithCompany(ctx, pool, cl.Company, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT status FROM webhook_deliveries WHERE event='journal.created'`).Scan(&st)
	}))
	if n := countRows(t, ctx, pool, "webhook_deliveries"); n != 0 { // tanpa perusahaan aktif RLS menyembunyikan semua baris
		t.Fatalf("RLS bocor: %d baris", n)
	}
	if st != "delivered" {
		t.Fatalf("status pengiriman %s", st)
	}

	// scope baru: master data + penjualan lewat handler yang sama, izin halus dari scope
	k2, err := svc.CreateKey(ctx, cl, KeyInput{Name: "sales", Scopes: []string{"master:read", "sales:read", "sales:write"}})
	must(t, err)
	call2 := func(method, uri string, body any, k Key) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		if body == nil {
			b = nil
		}
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		req := httptest.NewRequest(method, uri, bytes.NewReader(b))
		req.RemoteAddr = "1.1.1.1:1"
		req.Header.Set("X-Siak-Key", k.KeyID)
		req.Header.Set("X-Siak-Timestamp", ts)
		req.Header.Set("X-Siak-Signature", sign(k.Secret, ts, method, uri, b))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	if w := call2("GET", "/api/v1/accounts", nil, k2); w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("1101")) {
		t.Fatalf("akun: %d %s", w.Code, w.Body)
	}
	if w := call2("POST", "/api/v1/partners", map[string]string{"kind": "customer", "code": "C1", "name": "Pelanggan API"}, k2); w.Code != 201 && w.Code != 200 {
		t.Fatalf("partner: %d %s", w.Code, w.Body)
	}
	if w := call2("POST", "/api/v1/partners", map[string]string{"kind": "supplier", "code": "S1", "name": "Pemasok"}, k2); w.Code != 403 {
		t.Fatalf("pemasok butuh purchase:write: %d %s", w.Code, w.Body)
	}
	if w := call2("GET", "/api/v1/invoices", nil, k2); w.Code != 200 {
		t.Fatalf("faktur: %d %s", w.Code, w.Body)
	}
	ro, err := svc.CreateKey(ctx, cl, KeyInput{Name: "ro", Scopes: []string{"sales:read"}})
	must(t, err)
	if w := call2("POST", "/api/v1/receipts", map[string]string{}, ro); w.Code != 403 {
		t.Fatalf("scope baca tak boleh menulis: %d", w.Code)
	}
	if w := call2("GET", "/api/v1/accounts", nil, ro); w.Code != 403 {
		t.Fatalf("tanpa master:read: %d", w.Code)
	}

	// kunci dicabut -> 401; kunci milik perusahaan lain tak bisa dicabut lewat id ini
	must(t, svc.RevokeKey(ctx, cl, key.ID))
	if c := code(call("GET", "/api/v1/journals/erp/INV-1", "10.9.9.9:5", nil, key.Secret, 0)); c != 401 {
		t.Fatalf("kunci dicabut: %d", c)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func countRows(t *testing.T, ctx context.Context, pool *pgxpool.Pool, table string) (n int) {
	t.Helper()
	must(t, pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n))
	return
}

package group

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
	"siak/internal/ledger"
)

type nopMail struct{}

func (nopMail) Send(context.Context, string, string, string) error { return nil }

// Organisasi dengan 3 perusahaan ber-COA berbeda: laporan gabungan harus benar, dengan RLS utuh.
func TestConsolidated(t *testing.T) {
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
	gs := New(pool)
	sfx := time.Now().Format("150405.000000")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	tk, err := as.LoginEraya(ctx, "http://test", "grp"+sfx, "grp"+sfx+"@example.com", "owner", true)
	must(err)
	base, _ := as.ParseAccess(tk.Access)
	mkCo := func(name string) auth.Claims {
		_, access, err := cs.Create(ctx, base, company.CompanyInput{Name: name + sfx})
		must(err)
		cl, _ := as.ParseAccess(access)
		return cl
	}
	c1, c2, c3 := mkCo("Kotak A"), mkCo("Kotak B"), mkCo("Kotak C")
	must(led.ApplyTemplate(ctx, c1, "jasa"))
	must(led.ApplyTemplate(ctx, c2, "dagang"))
	// c3: COA buatan sendiri dengan kode berbeda
	mkAcct := func(cl auth.Claims, code, name, class string, cash bool) {
		_, err := led.CreateAccount(ctx, cl, ledger.AccountInput{Code: code, Name: name, Class: class, IsCashBank: cash})
		must(err)
	}
	mkAcct(c3, "A-1", "Kas Toko", "asset", true)
	mkAcct(c3, "R-1", "Omzet", "revenue", false)
	mkAcct(c3, "E-1", "Ongkos", "expense", false)
	ids := func(cl auth.Claims) map[string]uuid.UUID {
		l, err := led.Accounts(ctx, cl)
		must(err)
		m := map[string]uuid.UUID{}
		for _, x := range l {
			m[x.Code] = x.ID
		}
		return m
	}
	a1, a2, a3 := ids(c1), ids(c2), ids(c3)
	ps, _ := led.Periods(ctx, c1)
	d := ps[0].Start
	m := func(r int64) ledger.Money { return ledger.Money(r * 100) }
	rcv := func(cl auth.Claims, cash, rev uuid.UUID, amt int64) {
		_, err := led.Receipt(ctx, cl, ledger.BankEntryInput{Date: d, Amount: m(amt), CashAccountID: cash, AccountID: rev})
		must(err)
	}
	pay := func(cl auth.Claims, cash, exp uuid.UUID, amt int64) {
		_, err := led.Payment(ctx, cl, ledger.BankEntryInput{Date: d, Amount: m(amt), CashAccountID: cash, AccountID: exp})
		must(err)
	}
	rcv(c1, a1["1101"], a1["4101"], 1_000_000)
	pay(c1, a1["1101"], a1["5201"], 400_000)
	rcv(c2, a2["1101"], a2["4102"], 2_000_000)
	pay(c2, a2["1101"], a2["5202"], 500_000)
	rcv(c3, a3["A-1"], a3["R-1"], 300_000)
	pay(c3, a3["A-1"], a3["E-1"], 100_000)

	// grup: Kas, Pendapatan, Beban
	mkG := func(code, name, class string) uuid.UUID {
		id, err := gs.CreateAccount(ctx, c1, AccountInput{Code: code, Name: name, Class: class})
		must(err)
		return id
	}
	gKas, gRev, gExp := mkG("G1", "Kas Gabungan", "asset"), mkG("G4", "Pendapatan Gabungan", "revenue"), mkG("G6", "Beban Gabungan", "expense")
	co := func(cl auth.Claims) uuid.UUID { return cl.Company }
	set := func(cl auth.Claims, acc, g uuid.UUID) {
		t.Helper()
		must(gs.SetMapping(ctx, c1, MapInput{CompanyID: co(cl), AccountID: acc, GroupAccountID: &g}))
	}
	// kelas tidak cocok ditolak
	bad := gRev
	if err := gs.SetMapping(ctx, c1, MapInput{CompanyID: co(c1), AccountID: a1["1101"], GroupAccountID: &bad}); !errors.Is(err, ErrClassMismatch) {
		t.Fatalf("class mismatch: %v", err)
	}
	set(c1, a1["1101"], gKas)
	set(c1, a1["4101"], gRev)
	set(c1, a1["5201"], gExp)
	set(c2, a2["1101"], gKas)
	set(c2, a2["4102"], gRev)
	// 6102 (c2) dan semua akun c3 sengaja belum dipetakan
	out, err := gs.Consolidated(ctx, c1, d, d[:4]+"-12-31", nil)
	must(err)
	if out.Unmapped != 4 || len(out.Companies) != 3 || !out.Balanced {
		t.Fatalf("partial mapping: unmapped=%d companies=%d balanced=%v", out.Unmapped, len(out.Companies), out.Balanced)
	}
	set(c2, a2["5202"], gExp)
	set(c3, a3["A-1"], gKas)
	set(c3, a3["R-1"], gRev)
	set(c3, a3["E-1"], gExp)
	out, err = gs.Consolidated(ctx, c1, d, d[:4]+"-12-31", nil)
	must(err)
	// pendapatan 3.300.000, beban 1.000.000, laba 2.300.000, kas 2.300.000 (dari 3 perusahaan)
	if out.Unmapped != 0 || !out.Balanced || out.NetProfit != m(2_300_000) || out.Assets != m(2_300_000) || out.Equity != m(2_300_000) {
		t.Fatalf("consolidated: %+v", out)
	}
	for _, r := range out.TrialBalance {
		if r.Code == "G1" && (r.Amount != m(2_300_000) || len(r.ByCompany) != 3) {
			t.Fatalf("kas gabungan: %+v", r)
		}
	}
	list, err := gs.CompanyAccounts(ctx, c1)
	must(err)
	cos := map[uuid.UUID]bool{}
	for _, x := range list {
		cos[x.CompanyID] = true
	}
	if len(cos) != 3 {
		t.Fatalf("company accounts span %d companies", len(cos))
	}
	// pemanggil di luar organisasi tidak melihat apa pun dan tidak bisa memetakan
	tk2, err := as.LoginEraya(ctx, "http://test", "grpx"+sfx, "grpx"+sfx+"@example.com", "x", true)
	must(err)
	o, _ := as.ParseAccess(tk2.Access)
	_, acc2, err := cs.Create(ctx, o, company.CompanyInput{Name: "Luar " + sfx})
	must(err)
	other, _ := as.ParseAccess(acc2)
	if _, err := gs.Accounts(ctx, other); err != nil {
		t.Fatal(err)
	}
	if err := gs.SetMapping(ctx, other, MapInput{CompanyID: co(c1), AccountID: a1["1101"]}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign mapping: %v", err)
	}
	// hapus akun grup: hanya milik organisasi sendiri; pemetaannya terlepas dan akun kembali "belum dipetakan"
	if err := gs.DeleteAccount(ctx, other, gKas); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete foreign group account: %v", err)
	}
	must(gs.DeleteAccount(ctx, c1, gKas))
	out, err = gs.Consolidated(ctx, c1, d, d[:4]+"-12-31", nil)
	must(err)
	if out.Unmapped == 0 || !out.Balanced {
		t.Fatalf("after delete: unmapped=%d balanced=%v", out.Unmapped, out.Balanced)
	}
	if err := gs.DeleteAccount(ctx, c1, gKas); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
	// filter perusahaan mempersempit laporan
	out, err = gs.Consolidated(ctx, c1, d, d[:4]+"-12-31", []uuid.UUID{c1.Company})
	must(err)
	if len(out.Companies) != 1 {
		t.Fatalf("filter perusahaan: %d", len(out.Companies))
	}
	// pemetaan otomatis: akun grup berkode & kelas sama dengan akun perusahaan
	mkG("1101", "Kas", "asset")
	n, left, err := gs.AutoMap(ctx, c1)
	must(err)
	if n < 2 || left == 0 {
		t.Fatalf("automap: mapped=%d left=%d", n, left)
	}
	// laporan pemilik barang: berjalan lintas perusahaan; tanpa mutasi stok barisnya kosong
	ow, err := gs.Owners(ctx, c1, d, d[:4]+"-12-31", nil)
	must(err)
	if len(ow.Companies) != 3 || ow.Rows == nil {
		t.Fatalf("owners: %+v", ow)
	}
	// operator tanpa peran org (anggota perusahaan saja) ditolak
	if _, err := gs.Consolidated(ctx, auth.Claims{Account: uuid.New(), Company: c1.Company}, d, d, nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-member: %v", err)
	}
}

// FR-CO-12: dua perusahaan saling berjualan; omzet/beban dan piutang/hutang antar perusahaan dieliminasi, neraca tetap seimbang.
func TestIntercompanyElimination(t *testing.T) {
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
	gs := New(pool)
	sfx := time.Now().Format("150405.000000")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	tk, err := as.LoginEraya(ctx, "http://test", "ic"+sfx, "ic"+sfx+"@example.com", "owner", true)
	must(err)
	base, _ := as.ParseAccess(tk.Access)
	mkCo := func(name string) auth.Claims {
		_, access, err := cs.Create(ctx, base, company.CompanyInput{Name: name + sfx})
		must(err)
		cl, _ := as.ParseAccess(access)
		must(led.ApplyTemplate(ctx, cl, "jasa"))
		return cl
	}
	a, b := mkCo("IC A"), mkCo("IC B")
	code := func(cl auth.Claims) map[string]uuid.UUID {
		l, err := led.Accounts(ctx, cl)
		must(err)
		m := map[string]uuid.UUID{}
		for _, x := range l {
			m[x.Code] = x.ID
		}
		return m
	}
	ca, cb := code(a), code(b)
	m := func(r int64) ledger.Money { return ledger.Money(r * 100) }
	must(led.SaveSalesSettings(ctx, a, ledger.SalesSettings{AR: ptr(ca["1201"]), Revenue: ptr(ca["4101"]), TermDays: 30}))
	must(led.SavePurchaseSettings(ctx, b, ledger.PurchaseSettings{AP: ptr(cb["2101"]), Expense: ptr(cb["5204"]), Cash: ptr(cb["1101"]), TermDays: 30}))
	ps, _ := led.Periods(ctx, a)
	d := ps[0].Start[:8] + "05"

	// partner afiliasi harus perusahaan saudara dan bukan diri sendiri
	if _, err := led.CreatePartner(ctx, a, ledger.PartnerInput{Kind: "customer", Code: "X", Name: "X", AffiliateCompanyID: &a.Company}); !errors.Is(err, ledger.ErrInvalid) {
		t.Fatalf("afiliasi diri sendiri: %v", err)
	}
	foreign := uuid.New()
	if _, err := led.CreatePartner(ctx, a, ledger.PartnerInput{Kind: "customer", Code: "X", Name: "X", AffiliateCompanyID: &foreign}); !errors.Is(err, ledger.ErrInvalid) {
		t.Fatalf("afiliasi asing: %v", err)
	}
	custB, err := led.CreatePartner(ctx, a, ledger.PartnerInput{Kind: "customer", Code: "B", Name: "B", AffiliateCompanyID: &b.Company})
	must(err)
	custX, err := led.CreatePartner(ctx, a, ledger.PartnerInput{Kind: "customer", Code: "X", Name: "Pihak luar"})
	must(err)
	supA, err := led.CreatePartner(ctx, b, ledger.PartnerInput{Kind: "supplier", Code: "A", Name: "A", AffiliateCompanyID: &a.Company})
	must(err)
	line := func(p int64) []ledger.SalesLineIn { return []ledger.SalesLineIn{{Description: "Jasa", Qty: 1, Price: m(p)}} }
	invB, err := led.CreateInvoice(ctx, a, ledger.InvoiceInput{CustomerID: custB, Date: d, Lines: line(1_000_000)})
	must(err)
	_, err = led.CreateInvoice(ctx, a, ledger.InvoiceInput{CustomerID: custX, Date: d, Lines: line(500_000)})
	must(err)
	// B mencatat tagihan dari A senilai sama, lalu membayar 400.000 (sisa hutang/piutang 600.000)
	bill, err := led.CreateBill(ctx, b, ledger.BillInput{SupplierID: supA, Date: d, Lines: line(1_000_000)})
	must(err)
	_, err = led.CreatePayment(ctx, b, ledger.PaymentInput{Kind: "payment", Date: d, SupplierID: &supA, CashAccountID: cb["1101"], Amount: m(400_000),
		Allocations: []ledger.AllocInput{{InvoiceID: bill, Amount: m(400_000)}}})
	must(err)
	_, err = led.CreateReceipt(ctx, a, ledger.ReceiptInput{Kind: "payment", Date: d, CustomerID: &custB, CashAccountID: ca["1101"], Amount: m(400_000),
		Allocations: []ledger.AllocInput{{InvoiceID: invB, Amount: m(400_000)}}})
	must(err)

	mk := func(cl auth.Claims, code, class string) uuid.UUID {
		id, err := gs.CreateAccount(ctx, a, AccountInput{Code: code, Name: code, Class: class})
		must(err)
		return id
	}
	gKas, gAR, gAP, gRev, gExp := mk(a, "G1", "asset"), mk(a, "G12", "asset"), mk(a, "G21", "liability"), mk(a, "G4", "revenue"), mk(a, "G6", "expense")
	set := func(cl auth.Claims, acc, g uuid.UUID) {
		t.Helper()
		must(gs.SetMapping(ctx, a, MapInput{CompanyID: cl.Company, AccountID: acc, GroupAccountID: &g}))
	}
	for _, cl := range []auth.Claims{a, b} {
		c := code(cl)
		set(cl, c["1101"], gKas)
		set(cl, c["1201"], gAR)
		set(cl, c["2101"], gAP)
		set(cl, c["4101"], gRev)
		set(cl, c["5204"], gExp)
	}
	out, err := gs.Consolidated(ctx, a, d[:8]+"01", d[:4]+"-12-31", nil)
	must(err)
	if len(out.Eliminations) != 1 {
		t.Fatalf("eliminations: %+v", out.Eliminations)
	}
	e := out.Eliminations[0]
	if e.SellerID != a.Company || e.BuyerID != b.Company || e.EliminatedSales != m(1_000_000) || e.EliminatedBalance != m(600_000) || e.SalesDiff != 0 || e.BalanceDiff != 0 {
		t.Fatalf("elimination: %+v", e)
	}
	// omzet gabungan hanya penjualan ke luar (500.000), tanpa beban; piutang hanya milik pihak luar (500.000); tanpa hutang
	if out.Unmapped != 0 || !out.Balanced || out.NetProfit != m(500_000) || out.Assets != m(500_000) || out.Liabilities != 0 || out.Equity != m(500_000) {
		t.Fatalf("consolidated: %+v", out)
	}
	for _, r := range out.Income {
		if r.Code == "G4" && r.Amount != -m(500_000) || r.Code == "G6" {
			t.Fatalf("laba rugi setelah eliminasi: %+v", r)
		}
	}
	for _, r := range out.TrialBalance {
		if r.Code == "G12" && r.Amount != m(500_000) || r.Code == "G21" {
			t.Fatalf("neraca saldo setelah eliminasi: %+v", r)
		}
	}
	// hanya satu perusahaan dipilih: tidak ada eliminasi (pasangan tidak lengkap)
	out, err = gs.Consolidated(ctx, a, d[:8]+"01", d[:4]+"-12-31", []uuid.UUID{a.Company})
	must(err)
	if len(out.Eliminations) != 0 || out.NetProfit != m(1_500_000) {
		t.Fatalf("satu perusahaan: %+v", out)
	}
}

func ptr[T any](v T) *T { return &v }

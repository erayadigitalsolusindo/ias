package ledger

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
)

// Danger Zone: penghalang, urutan, saldo tetap seimbang setelah tiap modul, perusahaan lain utuh, lalu COA dikembalikan dari templat.
func TestClearModules(t *testing.T) {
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
	svc := New(cs)
	sfx := time.Now().Format("150405.000000")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	is := func(got, want error, msg string) {
		t.Helper()
		if !errors.Is(got, want) {
			t.Fatalf("%s: got %v want %v", msg, got, want)
		}
	}
	eq := func(got, want Money, msg string) {
		t.Helper()
		if got != want {
			t.Fatalf("%s: got %s want %s", msg, got, want)
		}
	}
	login := func(name string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "clr"+name+sfx, "clr"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		return cl
	}
	accts := func(cl auth.Claims) map[string]uuid.UUID {
		l, err := svc.Accounts(ctx, cl)
		must(err)
		m := map[string]uuid.UUID{}
		for _, x := range l {
			m[x.Code] = x.ID
		}
		return m
	}
	in := func(cl auth.Claims, q string, dst any, args ...any) {
		t.Helper()
		must(db.WithCompany(ctx, pool, cl.Company, func(tx pgx.Tx) error { return tx.QueryRow(ctx, q, args...).Scan(dst) }))
	}

	// Dua perusahaan berisi data yang sama; hanya A yang dibersihkan.
	type world struct {
		cl  auth.Claims
		acc map[string]uuid.UUID
		day func(string) string
		ps  []Period
		x   uuid.UUID
		cus uuid.UUID
		rcv uuid.UUID
	}
	seed := func(name string) (w world) {
		_, access, err := cs.Create(ctx, login(name), company.CompanyInput{Name: "PT " + name})
		must(err)
		w.cl, _ = as.ParseAccess(access)
		must(svc.ApplyTemplate(ctx, w.cl, "dagang"))
		w.acc = accts(w.cl)
		w.ps, err = svc.Periods(ctx, w.cl)
		must(err)
		w.day = func(d string) string { return w.ps[0].Start[:8] + d }
		a := func(c string) *uuid.UUID { id := w.acc[c]; return &id }
		must(svc.SavePurchaseSettings(ctx, w.cl, PurchaseSettings{AP: a("2101"), Expense: a("5102"), TermDays: 30}))
		adv, err := svc.CreateAccount(ctx, w.cl, AccountInput{Code: "2399", Name: "Uang Muka Pelanggan", Class: "liability"})
		must(err)
		w.acc["2399"] = adv
		must(svc.SaveSalesSettings(ctx, w.cl, SalesSettings{AR: a("1201"), Revenue: a("4102"), Advance: &adv, TermDays: 30}))
		sup, err := svc.CreatePartner(ctx, w.cl, PartnerInput{Kind: "supplier", Code: "S", Name: "Pemasok"})
		must(err)
		w.cus, err = svc.CreatePartner(ctx, w.cl, PartnerInput{Kind: "customer", Code: "C", Name: "Pelanggan"})
		must(err)
		wh, err := svc.SaveWarehouse(ctx, w.cl, nil, WarehouseInput{Code: "G", Name: "Gudang"})
		must(err)
		w.x, err = svc.SaveItem(ctx, w.cl, nil, ItemInput{Code: "X", Name: "X", Kind: "goods", TrackStock: true, InvAcct: a("1301"), CogsAcct: a("5101")})
		must(err)
		for _, p := range []Money{1000_00, 1200_00} {
			_, err = svc.CreateBill(ctx, w.cl, BillInput{SupplierID: sup, Date: w.day("05"), WarehouseID: &wh, Lines: []SalesLineIn{{ItemID: &w.x, Description: "X", Qty: 10, Price: p}}})
			must(err)
		}
		inv, err := svc.CreateInvoice(ctx, w.cl, InvoiceInput{CustomerID: w.cus, Date: w.day("10"), WarehouseID: &wh, Lines: []SalesLineIn{{ItemID: &w.x, Description: "X", Qty: 5, Price: 2000_00}}})
		must(err)
		w.rcv, err = svc.CreateReceipt(ctx, w.cl, ReceiptInput{Kind: "payment", Date: w.day("11"), CustomerID: &w.cus, CashAccountID: w.acc["1101"], Amount: 700_00})
		must(err)
		must(svc.ApplyAdvance(ctx, w.cl, w.rcv, inv, 400_00, w.day("12")))
		_, err = svc.CreateStockDoc(ctx, w.cl, "opname", StockDocInput{Date: w.day("13"), WarehouseID: wh, OffsetAccountID: a("5105"), Lines: []StockLineIn{{ItemID: w.x, Qty: 13}}})
		must(err)
		j, err := svc.CreateJournal(ctx, w.cl, JournalInput{Date: w.day("02"), Memo: "Modal", Lines: []Line{{AccountID: w.acc["1101"], Debit: 5000_00}, {AccountID: w.acc["3101"], Credit: 5000_00}}})
		must(err)
		_, err = svc.PostJournal(ctx, w.cl, j)
		must(err)
		return
	}
	A, B := seed("clra"), seed("clrb")
	a := A.cl
	bal := func(code string) (v Money) {
		t.Helper()
		in(a, `SELECT COALESCE(sum(((l.debit-l.credit)*100)::bigint),0) FROM journal_lines l WHERE l.account_id=$1`, &v, A.acc[code])
		return
	}
	stockValue := func() (v Money) {
		t.Helper()
		var bad int
		in(a, `SELECT count(*) FROM stock_balances b LEFT JOIN (SELECT item_id, warehouse_id, sum(qty) q, sum(value) v FROM stock_moves GROUP BY 1,2) m USING (item_id, warehouse_id) WHERE b.qty <> COALESCE(m.q,0) OR b.value <> COALESCE(m.v,0)`, &bad)
		if bad != 0 {
			t.Fatal("saldo stok tidak sama dengan jumlah mutasi")
		}
		in(a, `SELECT COALESCE(sum((value*100)::bigint),0) FROM stock_balances`, &v)
		return
	}
	blocked := func(key string) []string {
		t.Helper()
		l, err := svc.ClearPreview(ctx, a)
		must(err)
		for _, s := range l {
			if s.Module == key {
				return s.BlockedBy
			}
		}
		t.Fatal("modul tak dikenal " + key)
		return nil
	}
	wantBlock := func(key string, want ...string) {
		t.Helper()
		if got := blocked(key); !slices.Equal(got, want) {
			t.Fatalf("penghalang %s = %v, want %v", key, got, want)
		}
	}
	clear := func(key string) error { return svc.ClearModule(ctx, a, key, "PT clra") }

	// --- siapa yang boleh
	is(svc.ClearModule(ctx, a, "sales", "PT salah"), ErrInvalid, "nama salah")
	is(svc.ClearModule(ctx, a, "bogus", "PT clra"), ErrNotFound, "modul tak ada")
	api := a
	api.Scopes = "company:write"
	is(svc.ClearModule(ctx, api, "sales", "PT clra"), ErrForbidden, "kunci API")
	adm := login("clradm")
	adm.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) SELECT $1, $2, id FROM roles WHERE key = 'admin'`, a.Company, adm.Account)
		return err
	}))
	is(svc.ClearModule(ctx, adm, "sales", "PT clra"), ErrForbidden, "admin bukan pemilik")
	_, err = svc.ClearPreview(ctx, adm)
	is(err, ErrForbidden, "pratinjau bukan pemilik")

	// --- penghalang
	yes := true
	for _, cl := range []auth.Claims{a, B.cl} {
		_, err = svc.CreateAccount(ctx, cl, AccountInput{Code: "1900", Name: "Investasi", Class: "asset", Noncurrent: &yes})
		must(err)
	}
	tpl, err := svc.SaveCOATemplate(ctx, a, "Standar")
	must(err)
	wantBlock("coa", "sales", "purchase", "inventory", "items")
	wantBlock("items", "sales", "purchase", "inventory")
	wantBlock("purchase", "stock") // barangnya sudah terjual
	is(clear("purchase"), ErrClearBlocked, "pembelian sebelum penjualan")
	must(closeFlow(ctx, svc, a, adm, A.ps[0].ID))
	wantBlock("sales", "period")
	is(clear("sales"), ErrClearBlocked, "periode tertutup")
	must(svc.ReopenPeriod(ctx, a, A.ps[0].ID, "uji"))
	_, err = svc.ReverseJournal(ctx, a, func() (id uuid.UUID) { in(a, `SELECT journal_id FROM sales_invoices`, &id); return }(), A.day("20"))
	must(err)

	// --- penjualan: faktur, penerimaan, jurnal alokasi uang muka, dan jurnal balik faktur hilang; stok kembali
	must(clear("sales"))
	for _, c := range []string{"1201", "4102", "5101", "2399"} {
		eq(bal(c), 0, "akun "+c+" setelah penjualan bersih")
	}
	eq(bal("1101"), 5000_00, "kas tinggal modal")
	eq(stockValue(), bal("1301"), "stok = buku besar")
	var n int
	in(a, `SELECT last_no FROM doc_sequences WHERE doc_type = 'sales_invoice'`, &n)
	if n != 0 {
		t.Fatalf("nomor faktur tidak kembali ke awal: %d", n)
	}
	wantBlock("purchase", "stock") // opname mengurangi stok pembelian
	must(clear("inventory"))
	eq(bal("5105"), 0, "selisih opname")
	eq(stockValue(), 22_000_00, "stok pembelian utuh")
	eq(bal("1301"), 22_000_00, "persediaan di buku besar")
	must(clear("purchase"))
	eq(bal("1301")+bal("2101"), 0, "pembelian bersih")
	eq(stockValue(), 0, "stok habis")
	wantBlock("coa", "items")
	must(clear("items"))
	must(clear("partners"))

	// --- COA: jurnal umum ikut bersih, templat tetap ada dan mengembalikan akun yang sama
	must(clear("coa"))
	in(a, `SELECT (SELECT count(*) FROM journals) + (SELECT count(*) FROM gl_accounts)`, &n)
	if n != 0 {
		t.Fatalf("sisa jurnal/akun: %d", n)
	}
	is(svc.ApplyCOATemplate(ctx, B.cl, tpl), ErrNotFound, "templat perusahaan lain")
	must(svc.ApplyCOATemplate(ctx, a, tpl))
	is(svc.ApplyCOATemplate(ctx, a, tpl), ErrCOANotEmpty, "COA berisi")
	const shape = `SELECT md5(string_agg(concat_ws('|', a.code, a.name, a.class, p.code, a.is_group, a.is_cash_bank, a.pl_section, a.is_contra, a.must_have, a.sys_key, a.subledger, a.depr_method, a.currency, a.noncurrent), ',' ORDER BY a.code)) FROM gl_accounts a LEFT JOIN gl_accounts p ON p.id = a.parent_id`
	var sa, sb string
	in(a, shape, &sa)
	in(B.cl, shape, &sb) // B memakai COA yang sama
	if sa != sb {
		t.Fatal("COA dari templat tidak sama dengan aslinya")
	}
	// Perusahaan lain dalam organisasi yang sama memakai templat A; menghapusnya hanya dari perusahaan asal.
	_, access, err := cs.Create(ctx, a, company.CompanyInput{Name: "PT clra cabang"})
	must(err)
	c, _ := as.ParseAccess(access)
	l, err := svc.COATemplates(ctx, c)
	must(err)
	if len(l) != 1 || l[0].ID != tpl || l[0].CompanyID != a.Company || l[0].CompanyName != "PT clra" {
		t.Fatalf("templat organisasi: %+v", l)
	}
	if l, _ = svc.COATemplates(ctx, B.cl); len(l) != 0 {
		t.Fatalf("templat organisasi lain terlihat: %+v", l)
	}
	is(svc.DeleteCOATemplate(ctx, c, tpl), ErrNotFound, "hapus templat dari perusahaan lain")
	must(svc.ApplyCOATemplate(ctx, c, tpl))
	var sc string
	in(c, shape, &sc)
	if sc != sa {
		t.Fatal("COA salinan di perusahaan lain berbeda")
	}
	// Anggota cabang yang bukan anggota perusahaan asal tidak melihat templatnya.
	out := login("clrout")
	must(db.WithCompany(ctx, pool, c.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) SELECT $1, $2, id FROM roles WHERE key = 'admin'`, c.Company, out.Account)
		return err
	}))
	out.Company = c.Company
	if l, err = svc.COATemplates(ctx, out); err != nil || len(l) != 0 {
		t.Fatalf("templat perusahaan yang tidak diikuti: %v %+v", err, l)
	}
	is(svc.ApplyCOATemplate(ctx, out, tpl), ErrNotFound, "terapkan templat perusahaan yang tidak diikuti")
	must(svc.DeleteCOATemplate(ctx, a, tpl))
	in(a, `SELECT count(*) FROM activity_log WHERE action = 'data.clear'`, &n)
	if n != 6 {
		t.Fatalf("log pembersihan = %d, want 6", n)
	}

	// --- perusahaan lain utuh
	in(B.cl, `SELECT (SELECT count(*) FROM journals) * 100 + (SELECT count(*) FROM stock_moves) * 10 + (SELECT count(*) FROM sales_invoices)`, &n)
	if n != 741 {
		t.Fatalf("data perusahaan lain berubah: %d", n)
	}
}

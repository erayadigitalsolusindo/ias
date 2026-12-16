package ledger

import (
	"context"
	"errors"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
)

// Persediaan: stok per gudang, rata-rata bergerak, HPP otomatis, tidak minus, retur atas biaya asal, penyesuaian/opname/transfer,
// kartu stok, nilai persediaan + rekonsiliasi buku besar, RLS, izin, ledger append-only, dan uji konkuren.
func TestW17Inventory(t *testing.T) {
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
	mk := func(name string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "w17"+name+sfx, "w17"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W17 " + name})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	a, b := mk("a"), mk("b")
	must(svc.ApplyTemplate(ctx, a, "dagang"))
	must(svc.ApplyTemplate(ctx, b, "dagang"))
	acct := func(cl auth.Claims) map[string]uuid.UUID {
		m := map[string]uuid.UUID{}
		l, err := svc.Accounts(ctx, cl)
		must(err)
		for _, x := range l {
			m[x.Code] = x.ID
		}
		return m
	}
	code, codeB := acct(a), acct(b)
	ps, err := svc.Periods(ctx, a)
	must(err)
	day := func(d string) string { return ps[0].Start[:8] + d }
	bal := func(acc uuid.UUID) (v Money) {
		must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT COALESCE(sum(((l.debit-l.credit)*100)::bigint),0) FROM journal_lines l JOIN journals j ON j.id=l.journal_id WHERE l.account_id=$1 AND j.status='posted'`, acc).Scan(&v)
		}))
		return
	}
	stock := func(item, wh uuid.UUID) (q float64, v Money) {
		must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT COALESCE(sum(qty),0)::float8, COALESCE(sum((value*100)::bigint),0) FROM stock_balances WHERE item_id=$1 AND warehouse_id=$2 AND consignor_id IS NULL`, item, wh).Scan(&q, &v)
		}))
		return
	}
	// saldo turunan = jumlah ledger (per barang & gudang)
	invariant := func() {
		t.Helper()
		var bad int
		must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM stock_balances b WHERE
				b.qty IS DISTINCT FROM (SELECT COALESCE(sum(m.qty),0) FROM stock_moves m WHERE m.item_id=b.item_id AND m.warehouse_id=b.warehouse_id AND m.consignor_id IS NOT DISTINCT FROM b.consignor_id)
				OR b.value IS DISTINCT FROM (SELECT COALESCE(sum(m.value),0) FROM stock_moves m WHERE m.item_id=b.item_id AND m.warehouse_id=b.warehouse_id AND m.consignor_id IS NOT DISTINCT FROM b.consignor_id)`).Scan(&bad)
		}))
		if bad != 0 {
			t.Fatalf("saldo stok tidak sama dengan jumlah ledger (%d baris)", bad)
		}
	}

	sup, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "supplier", Code: "S1", Name: "Pemasok"})
	must(err)
	cust, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "customer", Code: "C1", Name: "Pelanggan"})
	must(err)
	owner, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "supplier", Code: "OWN", Name: "Pemilik Barang"})
	must(err)
	inv, cogs, rev, ap, ar, diff, exp := code["1301"], code["5101"], code["4102"], code["2101"], code["1201"], code["5105"], code["5102"]
	must(svc.SavePurchaseSettings(ctx, a, PurchaseSettings{AP: &ap, Expense: &exp, TermDays: 30}))
	must(svc.SaveSalesSettings(ctx, a, SalesSettings{AR: &ar, Revenue: &rev, TermDays: 30}))

	// --- gudang & barang
	wh1, err := svc.SaveWarehouse(ctx, a, nil, WarehouseInput{Code: "G1", Name: "Gudang Utama", Manager: "Budi"})
	must(err)
	wh2, err := svc.SaveWarehouse(ctx, a, nil, WarehouseInput{Code: "G2", Name: "Gudang Cabang"})
	must(err)
	whB, err := svc.SaveWarehouse(ctx, b, nil, WarehouseInput{Code: "G1", Name: "Gudang B"})
	must(err)
	_, err = svc.SaveWarehouse(ctx, a, nil, WarehouseInput{Code: "G1", Name: "Dobel"})
	if err == nil {
		t.Fatal("kode gudang ganda harus ditolak")
	}
	_, err = svc.SaveItem(ctx, a, nil, ItemInput{Code: "BAD1", Name: "x", Kind: "service", TrackStock: true, InvAcct: &inv, CogsAcct: &cogs})
	is(err, ErrInvalid, "jasa tak boleh bertanda stok")
	_, err = svc.SaveItem(ctx, a, nil, ItemInput{Code: "BAD2", Name: "x", Kind: "goods", TrackStock: true, InvAcct: &rev, CogsAcct: &cogs})
	is(err, ErrAccountInvalid, "akun persediaan harus aset")
	_, err = svc.SaveItem(ctx, a, nil, ItemInput{Code: "BAD3", Name: "x", Kind: "goods", TrackStock: true, InvAcct: &inv})
	is(err, ErrInvalid, "akun HPP wajib")
	x, err := svc.SaveItem(ctx, a, nil, ItemInput{Code: "X", Name: "Barang X", Kind: "goods", TrackStock: true, InvAcct: &inv, CogsAcct: &cogs, MinStock: 10})
	must(err)
	jasa, err := svc.SaveItem(ctx, a, nil, ItemInput{Code: "J", Name: "Jasa", Kind: "service"})
	must(err)

	bill := func(wh *uuid.UUID, d string, qty float64, price Money) (uuid.UUID, error) {
		return svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day(d), WarehouseID: wh, Lines: []SalesLineIn{{ItemID: &x, Description: "X", Qty: qty, Price: price}}})
	}
	// --- pembelian: persediaan bertambah, beban tidak
	_, err = bill(nil, "05", 10, 1000_00)
	is(err, ErrWarehouseRequired, "gudang wajib")
	b1, err := svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("05"), WarehouseID: &wh1, Dims: Dims{LegalOwner: &owner}, Lines: []SalesLineIn{
		{ItemID: &x, Description: "X", Qty: 10, Price: 1000_00}, {ItemID: &jasa, Description: "Ongkos", Qty: 1, Price: 50_00}}})
	must(err)
	eq(bal(inv), 10_000_00, "persediaan setelah beli 1")
	eq(bal(exp), 50_00, "jasa tetap beban")
	q, v := stock(x, wh1)
	eq(v, 10_000_00, "nilai stok")
	if q != 10 {
		t.Fatalf("qty %v", q)
	}
	_, err = bill(&wh1, "06", 10, 1200_00)
	must(err)
	eq(bal(inv), 22_000_00, "persediaan setelah beli 2")

	// --- penjualan: HPP rata-rata 1.100 × 5 = 5.500
	sale := func(wh *uuid.UUID, qty float64) (uuid.UUID, error) {
		return svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("10"), WarehouseID: wh, Lines: []SalesLineIn{{ItemID: &x, Description: "X", Qty: qty, Price: 2000_00}}})
	}
	_, err = sale(nil, 1)
	is(err, ErrWarehouseRequired, "gudang wajib di faktur")
	_, err = sale(&wh2, 1)
	is(err, ErrStockInsufficient, "gudang kosong")
	_, err = sale(&wh1, 100)
	is(err, ErrStockInsufficient, "tidak boleh minus")
	eq(bal(cogs), 0, "tak ada HPP dari penjualan gagal")
	i1, err := sale(&wh1, 5)
	must(err)
	eq(bal(cogs), 5_500_00, "HPP")
	eq(bal(inv), 16_500_00, "persediaan setelah jual")
	q, v = stock(x, wh1)
	eq(v, 16_500_00, "nilai stok setelah jual")
	if q != 15 {
		t.Fatalf("qty %v", q)
	}

	// --- nota kredit: masuk lagi pada biaya asal (2 × 1.100); melebihi sisa ditolak
	cn := func(qty float64, price Money) (uuid.UUID, error) {
		return svc.CreateCreditNote(ctx, a, InvoiceInput{CustomerID: cust, Date: day("11"), WarehouseID: &wh1, RefInvoiceID: &i1, Lines: []SalesLineIn{{ItemID: &x, Description: "X", Qty: qty, Price: price}}})
	}
	_, err = cn(2, 2000_00)
	must(err)
	eq(bal(cogs), 3_300_00, "HPP setelah retur")
	eq(bal(inv), 18_700_00, "persediaan setelah retur")
	_, err = cn(4, 100_00)
	is(err, ErrStockReturn, "retur melebihi")
	_, err = cn(3, 2000_00)
	must(err)
	eq(bal(cogs), 0, "HPP habis setelah retur penuh")
	eq(bal(inv), 22_000_00, "persediaan kembali")

	// --- nota debit: keluar pada biaya asal tagihan 1 (3 × 1.000), selisih harga ke akun beban
	dn := func(qty float64, price Money) (uuid.UUID, error) {
		return svc.CreateDebitNote(ctx, a, BillInput{SupplierID: sup, Date: day("12"), WarehouseID: &wh1, RefBillID: &b1, Lines: []SalesLineIn{{ItemID: &x, Description: "X", Qty: qty, Price: price}}})
	}
	_, err = dn(11, 1_00)
	is(err, ErrStockReturn, "retur pembelian melebihi")
	_, err = dn(3, 1100_00)
	must(err)
	eq(bal(inv), 19_000_00, "persediaan setelah retur beli")
	eq(bal(exp), 50_00-300_00, "selisih harga retur ke beban")
	eq(bal(ap), -(10_050_00 + 12_000_00 - 3_300_00), "hutang")
	invariant()

	// --- penyesuaian: +2 pada rata-rata, −1; opname; transfer
	items1 := func(q float64) []StockLineIn { return []StockLineIn{{ItemID: x, Qty: q}} }
	_, err = svc.CreateStockDoc(ctx, a, "adjustment", StockDocInput{Date: day("15"), WarehouseID: wh1, Lines: items1(2)})
	is(err, ErrInvalid, "akun lawan wajib")
	before := bal(inv)
	_, err = svc.CreateStockDoc(ctx, a, "adjustment", StockDocInput{Date: day("15"), WarehouseID: wh1, OffsetAccountID: &diff, Lines: items1(-1), Dims: Dims{Beneficiary: &owner}})
	must(err)
	q, v = stock(x, wh1)
	if q != 16 {
		t.Fatalf("qty setelah penyesuaian %v", q)
	}
	eq(bal(inv)+bal(diff), before, "jurnal penyesuaian seimbang terhadap persediaan")
	// opname: sistem 16, hitung 14 → selisih −2 pada rata-rata
	oBefore := bal(inv)
	_, err = svc.CreateStockDoc(ctx, a, "opname", StockDocInput{Date: day("16"), WarehouseID: wh1, OffsetAccountID: &diff, Lines: items1(14)})
	must(err)
	q, v2 := stock(x, wh1)
	if q != 14 {
		t.Fatalf("qty opname %v", q)
	}
	eq(oBefore-bal(inv), v-v2, "jurnal opname = selisih nilai stok")
	// opname tanpa selisih: tidak ada jurnal
	_, err = svc.CreateStockDoc(ctx, a, "opname", StockDocInput{Date: day("16"), WarehouseID: wh1, OffsetAccountID: &diff, Lines: items1(14)})
	must(err)
	// transfer 4 dari G1 ke G2: tanpa jurnal, nilai pindah
	invBefore := bal(inv)
	_, err = svc.CreateStockDoc(ctx, a, "transfer", StockDocInput{Date: day("17"), WarehouseID: wh1, ToWarehouseID: &wh2, Lines: items1(40)})
	is(err, ErrStockInsufficient, "transfer melebihi stok")
	_, err = svc.CreateStockDoc(ctx, a, "transfer", StockDocInput{Date: day("17"), WarehouseID: wh1, ToWarehouseID: &wh1, Lines: items1(1)})
	is(err, ErrInvalid, "gudang sama")
	_, err = svc.CreateStockDoc(ctx, a, "transfer", StockDocInput{Date: day("17"), WarehouseID: wh1, ToWarehouseID: &wh2, Lines: items1(4)})
	must(err)
	eq(bal(inv), invBefore, "transfer tanpa jurnal")
	q1, v1 := stock(x, wh1)
	q2, vv2 := stock(x, wh2)
	if q1 != 10 || q2 != 4 || v1+vv2 != v2 {
		t.Fatalf("transfer: %v/%v %v/%v total %v", q1, v1, q2, vv2, v2)
	}
	invariant()

	// --- laporan
	card, err := svc.StockCard(ctx, a, x, nil, "", day("01"), day("28"), &Page{})
	must(err)
	if card.CloseQty != 14 || card.CloseValue != v2 || len(card.Rows) < 8 || card.Rows[0].Ref == "" {
		t.Fatalf("kartu stok: close %v/%s rows %d", card.CloseQty, card.CloseValue, len(card.Rows))
	}
	if card.Rows[0].LegalOwner == nil || *card.Rows[0].LegalOwner != "Pemilik Barang" {
		t.Fatalf("dimensi kepemilikan di kartu stok: %+v", card.Rows[0])
	}
	// per halaman: saldo akhir tetap saldo seluruh rentang, saldo berjalan bersambung, tidak ada baris hilang/ganda
	var paged []StockCardRow
	for pg := (&Page{Limit: 3}); ; pg = (&Page{Limit: 3, Cursor: pg.Next}) {
		c, err := svc.StockCard(ctx, a, x, nil, "", day("01"), day("28"), pg)
		must(err)
		if c.CloseQty != card.CloseQty || c.CloseValue != card.CloseValue {
			t.Fatalf("saldo akhir halaman: %v/%s", c.CloseQty, c.CloseValue)
		}
		paged = append(paged, c.Rows...)
		if pg.Next = c.NextCursor; pg.Next == "" {
			break
		}
	}
	if !reflect.DeepEqual(paged, card.Rows) {
		t.Fatalf("kartu stok per halaman: %+v != %+v", paged, card.Rows)
	}
	cardW, err := svc.StockCard(ctx, a, x, &wh2, "", day("01"), day("28"), &Page{})
	must(err)
	if cardW.CloseQty != 4 || len(cardW.Rows) != 1 {
		t.Fatalf("kartu stok per gudang: %+v", cardW)
	}
	cardLate, err := svc.StockCard(ctx, a, x, nil, "", day("20"), day("28"), &Page{})
	must(err)
	if cardLate.OpenQty != 14 || len(cardLate.Rows) != 0 {
		t.Fatalf("saldo awal kartu: %+v", cardLate)
	}
	sv, err := svc.StockValue(ctx, a, day("28"), "owner")
	must(err)
	eq(sv.Total, v2, "total nilai persediaan")
	if len(sv.Rows) != 2 || !sv.Rows[0].Low && sv.Rows[0].MinStock == 0 || len(sv.Recon) != 1 || sv.Recon[0].Diff != 0 || len(sv.Groups) == 0 {
		t.Fatalf("nilai persediaan: %+v", sv)
	}
	if sv.Rows[0].Low { // total 14 ≥ minimum 10
		t.Fatal("stok minimum salah")
	}
	_, err = svc.StockValue(ctx, a, day("28"), "bogus")
	is(err, ErrInvalid, "group_by")
	sv, err = svc.StockValue(ctx, a, day("04"), "")
	must(err)
	if len(sv.Rows) != 0 {
		t.Fatal("sebelum transaksi pertama harus kosong")
	}

	// --- master: barang bergerak tidak boleh ganti akun/jenis
	_, err = svc.SaveItem(ctx, a, &x, ItemInput{Code: "X", Name: "Barang X", Kind: "goods", TrackStock: true, InvAcct: &cogs, CogsAcct: &cogs})
	is(err, ErrAccountInvalid, "akun persediaan bukan aset")
	_, err = svc.SaveItem(ctx, a, &x, ItemInput{Code: "X", Name: "Barang X", Kind: "goods", TrackStock: false})
	is(err, ErrInUse, "mematikan stok pada barang bergerak")
	if e := svc.DeleteItem(ctx, a, x); e == nil {
		t.Fatal("hapus barang bergerak harus ditolak")
	}
	if e := svc.DeleteWarehouse(ctx, a, wh1); e == nil {
		t.Fatal("hapus gudang bergerak harus ditolak")
	}

	// --- ledger append-only
	e := db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE stock_moves SET qty = qty + 1`)
		return err
	})
	if e == nil {
		t.Fatal("UPDATE stock_moves harus ditolak")
	}
	e = db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM stock_moves`)
		return err
	})
	if e == nil {
		t.Fatal("DELETE stock_moves harus ditolak")
	}

	// --- RLS: perusahaan lain tak melihat/memakai gudang dan barang ini
	l, err := svc.Warehouses(ctx, b)
	must(err)
	if len(l) != 1 || l[0].ID != whB {
		t.Fatalf("gudang b: %+v", l)
	}
	_, err = svc.StockCard(ctx, b, x, nil, "", day("01"), day("28"), &Page{})
	is(err, ErrNotFound, "kartu stok barang perusahaan lain")
	supB, _ := svc.CreatePartner(ctx, b, PartnerInput{Kind: "supplier", Code: "S1", Name: "PB"})
	apB, expB := codeB["2101"], codeB["5102"]
	must(svc.SavePurchaseSettings(ctx, b, PurchaseSettings{AP: &apB, Expense: &expB, TermDays: 30}))
	invB, cogsB := codeB["1301"], codeB["5101"]
	xb, err := svc.SaveItem(ctx, b, nil, ItemInput{Code: "XB", Name: "XB", Kind: "goods", TrackStock: true, InvAcct: &invB, CogsAcct: &cogsB})
	must(err)
	_, err = svc.CreateBill(ctx, b, BillInput{SupplierID: supB, Date: day("05"), WarehouseID: &whB, Lines: []SalesLineIn{{ItemID: &xb, Description: "x", Qty: 1, Price: 1_00}}})
	must(err)
	_, err = svc.CreateBill(ctx, b, BillInput{SupplierID: supB, Date: day("05"), WarehouseID: &wh1, Lines: []SalesLineIn{{ItemID: &xb, Description: "x", Qty: 1, Price: 1_00}}})
	if err == nil {
		t.Fatal("gudang perusahaan lain tak boleh dipakai")
	}
	_, err = svc.CreateStockDoc(ctx, b, "transfer", StockDocInput{Date: day("17"), WarehouseID: whB, ToWarehouseID: &wh2, Lines: items1(1)})
	is(err, ErrInvalid, "transfer ke gudang perusahaan lain")

	// --- izin: pembaca membaca laporan, tidak menulis
	vk, err := as.LoginEraya(ctx, "http://test", "w17view"+sfx, "w17view"+sfx+"@example.com", "viewer", true)
	must(err)
	viewer, _ := as.ParseAccess(vk.Access)
	viewer.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'viewer'`, a.Company, viewer.Account)
		return err
	}))
	_, err = svc.StockValue(ctx, viewer, day("28"), "")
	must(err)
	_, err = svc.CreateStockDoc(ctx, viewer, "adjustment", StockDocInput{Date: day("15"), WarehouseID: wh1, OffsetAccountID: &diff, Lines: items1(1)})
	is(err, company.ErrForbidden, "viewer membuat penyesuaian")
	_, err = svc.SaveWarehouse(ctx, viewer, nil, WarehouseInput{Code: "Z", Name: "Z"})
	is(err, company.ErrForbidden, "viewer membuat gudang")

	// --- konkuren: 8 penjualan serentak dari stok 20 (3 per penjualan) → tepat 6 berhasil, HPP & saldo konsisten
	y, err := svc.SaveItem(ctx, a, nil, ItemInput{Code: "Y", Name: "Barang Y", Kind: "goods", TrackStock: true, InvAcct: &inv, CogsAcct: &cogs})
	must(err)
	_, err = svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("20"), WarehouseID: &wh1, Lines: []SalesLineIn{{ItemID: &y, Description: "Y", Qty: 20, Price: 100_00}}})
	must(err)
	cogsBefore := bal(cogs)
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("21"), WarehouseID: &wh1, Lines: []SalesLineIn{{ItemID: &y, Description: "Y", Qty: 3, Price: 150_00}}})
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, e := range errs {
		switch {
		case e == nil:
			ok++
		case errors.Is(e, ErrStockInsufficient):
		default:
			t.Fatalf("galat tak terduga: %v", e)
		}
	}
	if ok != 6 {
		t.Fatalf("penjualan berhasil %d, harus 6", ok)
	}
	q, v = stock(y, wh1)
	eq(v, 200_00, "nilai sisa Y")
	if q != 2 {
		t.Fatalf("qty sisa Y %v", q)
	}
	eq(bal(cogs)-cogsBefore, 1_800_00, "HPP 6 × 300")
	invariant()

	// transfer silang serentak (G1→G2 dan G2→G1) tidak boleh deadlock; invarian tetap
	_, err = svc.CreateStockDoc(ctx, a, "transfer", StockDocInput{Date: day("22"), WarehouseID: wh1, ToWarehouseID: &wh2, Lines: []StockLineIn{{ItemID: y, Qty: 2}}})
	must(err)
	errs = make([]error, 10)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			from, to := wh1, wh2
			if i%2 == 1 {
				from, to = wh2, wh1
			}
			_, errs[i] = svc.CreateStockDoc(ctx, a, "transfer", StockDocInput{Date: day("22"), WarehouseID: from, ToWarehouseID: &to, Lines: []StockLineIn{{ItemID: y, Qty: 1}}})
		}(i)
	}
	wg.Wait()
	for _, e := range errs {
		if e != nil && !errors.Is(e, ErrStockInsufficient) {
			t.Fatalf("transfer serentak: %v", e)
		}
	}
	q1, v1 = stock(y, wh1)
	q2, vv2 = stock(y, wh2)
	if q1+q2 != 2 || v1+vv2 != 200_00 {
		t.Fatalf("total Y setelah transfer: %v+%v / %s+%s", q1, q2, v1, vv2)
	}
	invariant()
	rec, err := svc.StockValue(ctx, a, day("28"), "")
	must(err)
	if rec.Recon[0].Diff != 0 {
		t.Fatalf("rekonsiliasi buku besar: %+v", rec.Recon)
	}

	// --- pendapatan per barang
	rev2, err := svc.CreateAccount(ctx, a, AccountInput{Code: "4199", Name: "Pendapatan Khusus", Class: "revenue", ParentID: ptr(code["4000"])})
	must(err)
	_, err = svc.SaveItem(ctx, a, &jasa, ItemInput{Code: "J", Name: "Jasa", Kind: "service", RevAcct: &exp})
	is(err, ErrAccountInvalid, "akun pendapatan harus kelas pendapatan")
	_, err = svc.SaveItem(ctx, a, &jasa, ItemInput{Code: "J", Name: "Jasa", Kind: "service", RevAcct: &rev2})
	must(err)
	revBefore, rev2Before := bal(rev), bal(rev2)
	_, err = svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("23"), Lines: []SalesLineIn{{ItemID: &jasa, Description: "J", Qty: 1, Price: 70_00}, {Description: "Lain", Qty: 1, Price: 30_00}}})
	must(err)
	eq(bal(rev2)-rev2Before, -70_00, "pendapatan akun barang")
	eq(bal(rev)-revBefore, -30_00, "pendapatan akun bawaan")

	// --- PPN masukan tak kreditabel dikapitalisasi ke persediaan (perusahaan PKP)
	npwp := "1234567890123456"
	tk, err := as.LoginEraya(ctx, "http://test", "w17c"+sfx, "w17c"+sfx+"@example.com", "c", true)
	must(err)
	cc, _ := as.ParseAccess(tk.Access)
	_, acc, err := cs.Create(ctx, cc, company.CompanyInput{Name: "PT W17 c", NPWP: &npwp, IsPKP: true})
	must(err)
	cc, _ = as.ParseAccess(acc)
	must(svc.ApplyTemplate(ctx, cc, "dagang"))
	codeC := acct(cc)
	supC, _ := svc.CreatePartner(ctx, cc, PartnerInput{Kind: "supplier", Code: "S1", Name: "PC"})
	apC, expC, ppnC, invC, cogsC := codeC["2101"], codeC["5102"], codeC["1503"], codeC["1301"], codeC["5101"]
	must(svc.SavePurchaseSettings(ctx, cc, PurchaseSettings{AP: &apC, Expense: &expC, Tax: &ppnC, TermDays: 30}))
	whC, _ := svc.SaveWarehouse(ctx, cc, nil, WarehouseInput{Code: "G1", Name: "G"})
	xc, err := svc.SaveItem(ctx, cc, nil, ItemInput{Code: "XC", Name: "XC", Kind: "goods", TrackStock: true, InvAcct: &invC, CogsAcct: &cogsC})
	must(err)
	_, err = svc.CreateBill(ctx, cc, BillInput{SupplierID: supC, Date: day("05"), WithTax: true, NonCreditable: true, WarehouseID: &whC, Lines: []SalesLineIn{
		{ItemID: &xc, Description: "XC", Qty: 10, Price: 100_00}, {Description: "Jasa", Qty: 1, Price: 100_00}}})
	must(err)
	var invV, expV Money
	must(db.WithCompany(ctx, pool, cc.Company, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(value*100),0)::bigint FROM stock_balances`).Scan(&invV); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT COALESCE(sum(((l.debit-l.credit)*100)::bigint),0) FROM journal_lines l WHERE l.account_id=$1`, expC).Scan(&expV)
	}))
	// net 1.100,00, PPN 132,00 (12% × 11/12 × ...) — bagian barang = 1.000/1.100 dari PPN
	if invV <= 1000_00 || expV <= 100_00 {
		t.Fatalf("PPN tak kreditabel harus dibagi: persediaan %s, beban %s", invV, expV)
	}
	rc, err := svc.StockValue(ctx, cc, day("28"), "")
	must(err)
	if rc.Recon[0].Diff != 0 {
		t.Fatalf("rekonsiliasi: %+v", rc.Recon)
	}
}

func ptr[T any](v T) *T { return &v }

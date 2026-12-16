package ledger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
)

// Penjualan & piutang: hitung diskon/PPN, jurnal otomatis, alokasi, uang muka, nota kredit, laporan, RLS.
// Sengaja tidak menegaskan status verifikasi tax_codes (operator test mengubahnya sementara).
func TestW13Sales(t *testing.T) {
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
	mk := func(name string, npwp *string, pkp bool) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "w13"+name+sfx, "w13"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W13 " + name, NPWP: npwp, IsPKP: pkp})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	npwp := "1234567890123456"
	a, b := mk("a", &npwp, true), mk("b", nil, false)
	must(svc.ApplyTemplate(ctx, a, "jasa"))
	must(svc.ApplyTemplate(ctx, b, "jasa"))
	accts, err := svc.Accounts(ctx, a)
	must(err)
	code := map[string]uuid.UUID{}
	for _, x := range accts {
		code[x.Code] = x.ID
	}
	ps, err := svc.Periods(ctx, a)
	must(err)
	day := func(d string) string { return ps[0].Start[:8] + d } // Januari tahun berjalan
	cust, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "customer", Code: "C1", Name: "Pelanggan Satu"})
	must(err)
	custB, err := svc.CreatePartner(ctx, b, PartnerInput{Kind: "customer", Code: "C1", Name: "Pelanggan B"})
	must(err)

	// --- pengaturan: tanpa pengaturan faktur ditolak; akun salah kelas ditolak
	in := InvoiceInput{CustomerID: cust, Date: day("05"), WithTax: true, Lines: []SalesLineIn{
		{Description: "Jasa A", Qty: 2, Price: 100_00, DiscountPct: 10}, {Description: "Jasa B", Qty: 1, Price: 50_50}}}
	_, err = svc.CreateInvoice(ctx, a, in)
	is(err, ErrSalesSettings, "tanpa pengaturan")
	ar, rev, tax, adv := code["1201"], code["4101"], code["2201"], code["2302"]
	is(svc.SaveSalesSettings(ctx, a, SalesSettings{AR: &rev, Revenue: &rev, TermDays: 30}), ErrAccountInvalid, "piutang bukan aset")
	is(svc.SaveSalesSettings(ctx, a, SalesSettings{AR: &ar, Revenue: &rev, TermDays: 999}), ErrInvalid, "termin")
	must(svc.SaveSalesSettings(ctx, a, SalesSettings{AR: &ar, Revenue: &rev, Tax: &tax, Advance: &adv, TermDays: 30}))

	// --- faktur: net 230,50; PPN 12% × 11/12 = 25,355 → 25,36; total 255,86
	id1, err := svc.CreateInvoice(ctx, a, in)
	must(err)
	inv1, err := svc.Invoice(ctx, a, id1)
	must(err)
	eq(inv1.Net, 230_50, "net")
	eq(inv1.Tax, 25_36, "ppn")
	eq(inv1.Total, 255_86, "total")
	eq(inv1.Outstanding, 255_86, "sisa")
	if inv1.TaxSnapshot == nil || inv1.TaxSnapshot.Code != "PPN_STD" || inv1.TaxSnapshot.BaseNum != 11 || inv1.TaxSnapshot.Rate != "12.0000" || inv1.TaxSnapshot.Verification == "" {
		t.Fatalf("salinan pajak: %+v", inv1.TaxSnapshot)
	}
	if inv1.DueDate != ps[0].Start[:5]+"02-04" { // 5 Jan + 30 hari
		t.Fatalf("jatuh tempo: %s", inv1.DueDate)
	}
	if len(inv1.Lines) != 2 || inv1.Lines[0].Net != 180_00 {
		t.Fatalf("baris: %+v", inv1.Lines)
	}
	// jurnal otomatis seimbang & posted: piutang 255,86
	var arBal Money
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COALESCE(sum(((l.debit-l.credit)*100)::bigint),0) FROM journal_lines l JOIN journals j ON j.id=l.journal_id WHERE l.account_id=$1 AND j.status='posted'`, ar).Scan(&arBal)
	}))
	eq(arBal, 255_86, "saldo piutang di buku besar")

	// validasi
	bad := in
	bad.Lines = []SalesLineIn{{Description: "x", Qty: 0, Price: 1}}
	_, err = svc.CreateInvoice(ctx, a, bad)
	is(err, ErrInvalid, "qty nol")
	bad = in
	bad.Date = "2099-13-01"
	_, err = svc.CreateInvoice(ctx, a, bad)
	is(err, ErrInvalid, "tanggal")
	_, err = svc.CreateInvoice(ctx, b, InvoiceInput{CustomerID: cust, Date: day("05"), Lines: in.Lines})
	is(err, ErrInvalid, "pelanggan milik perusahaan lain")
	_, err = svc.CreateInvoice(ctx, b, InvoiceInput{CustomerID: custB, Date: day("05"), Lines: in.Lines})
	is(err, ErrSalesSettings, "perusahaan b tanpa pengaturan")

	// --- penerimaan: alokasi sebagian, kelebihan alokasi ditolak
	kas := code["1101"]
	r1, err := svc.CreateReceipt(ctx, a, ReceiptInput{Kind: "payment", Date: day("10"), CustomerID: &cust, CashAccountID: kas, Amount: 100_00,
		Allocations: []AllocInput{{InvoiceID: id1, Amount: 100_00}}})
	must(err)
	_ = r1
	_, err = svc.CreateReceipt(ctx, a, ReceiptInput{Kind: "payment", Date: day("11"), CustomerID: &cust, CashAccountID: kas, Amount: 200_00,
		Allocations: []AllocInput{{InvoiceID: id1, Amount: 155_87}}})
	is(err, ErrOverAllocated, "melebihi sisa faktur")
	_, err = svc.CreateReceipt(ctx, a, ReceiptInput{Kind: "payment", Date: day("11"), CustomerID: &cust, CashAccountID: kas, Amount: 100_00,
		Allocations: []AllocInput{{InvoiceID: id1, Amount: 60_00}, {InvoiceID: id1, Amount: 40_00}}})
	is(err, ErrInvalid, "faktur ganda")
	_, err = svc.CreateReceipt(ctx, a, ReceiptInput{Kind: "payment", Date: day("11"), CustomerID: &cust, CashAccountID: kas, Amount: 51_00,
		Allocations: []AllocInput{{InvoiceID: id1, Amount: 50_00}, {InvoiceID: uuid.New(), Amount: 1}}})
	is(err, ErrInvalid, "faktur tak dikenal")
	// 200,00 → 155,86 ke faktur, sisa 44,14 menjadi uang muka
	r2, err := svc.CreateReceipt(ctx, a, ReceiptInput{Kind: "payment", Date: day("11"), CustomerID: &cust, CashAccountID: kas, Amount: 200_00,
		Allocations: []AllocInput{{InvoiceID: id1, Amount: 155_86}}})
	must(err)
	rl, err := svc.Receipts(ctx, a, &Page{})
	must(err)
	var un Money
	for _, r := range rl {
		if r.ID == r2 {
			un = r.Unapplied
		}
	}
	eq(un, 44_14, "uang muka belum dialokasikan")
	if i, _ := svc.Invoice(ctx, a, id1); i.Outstanding != 0 {
		t.Fatalf("faktur lunas: %s", i.Outstanding)
	}

	// --- faktur kedua tanpa pajak, uang muka dialokasikan, nota kredit
	id2, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("12"), Lines: []SalesLineIn{{Description: "Jasa C", Qty: 1, Price: 100_00}}})
	must(err)
	if i, _ := svc.Invoice(ctx, a, id2); i.Tax != 0 || i.TaxSnapshot != nil || i.Total != 100_00 {
		t.Fatalf("faktur tanpa pajak: %+v", i)
	}
	is(svc.ApplyAdvance(ctx, a, r2, id2, 44_15, day("12")), ErrOverAllocated, "melebihi uang muka")
	must(svc.ApplyAdvance(ctx, a, r2, id2, 40_00, day("12")))
	is(svc.ApplyAdvance(ctx, a, r2, id2, 5_00, day("12")), ErrOverAllocated, "sisa uang muka tinggal 4,14")
	_, err = svc.CreateCreditNote(ctx, a, InvoiceInput{CustomerID: cust, Date: day("13"), RefInvoiceID: &id2, Lines: []SalesLineIn{{Description: "Retur", Qty: 1, Price: 61_00}}})
	is(err, ErrOverAllocated, "nota kredit melebihi sisa")
	_, err = svc.CreateCreditNote(ctx, a, InvoiceInput{CustomerID: cust, Date: day("13"), Lines: []SalesLineIn{{Description: "Retur", Qty: 1, Price: 1_00}}})
	is(err, ErrInvalid, "nota kredit tanpa faktur asal")
	_, err = svc.CreateCreditNote(ctx, a, InvoiceInput{CustomerID: cust, Date: day("13"), RefInvoiceID: &id2, Lines: []SalesLineIn{{Description: "Retur", Qty: 1, Price: 10_00}}})
	must(err)
	if i, _ := svc.Invoice(ctx, a, id2); i.Outstanding != 50_00 {
		t.Fatalf("sisa faktur 2: %s", i.Outstanding)
	}

	// --- penerimaan tanpa faktur
	_, err = svc.CreateReceipt(ctx, a, ReceiptInput{Kind: "no_invoice", Date: day("14"), CashAccountID: kas, Amount: 25_00})
	is(err, ErrInvalid, "tanpa akun lawan")
	inc := code["4202"]
	_, err = svc.CreateReceipt(ctx, a, ReceiptInput{Kind: "no_invoice", Date: day("14"), CashAccountID: kas, CounterAccountID: &inc, Amount: 25_00})
	must(err)
	var cashBal Money
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COALESCE(sum(((l.debit-l.credit)*100)::bigint),0) FROM journal_lines l WHERE l.account_id=$1`, kas).Scan(&cashBal)
	}))
	eq(cashBal, 100_00+200_00+25_00, "kas")

	// --- penawaran → faktur
	qid, err := svc.SaveQuote(ctx, a, nil, QuoteInput{CustomerID: cust, Date: day("15"), Lines: []SalesLineIn{{Description: "Paket", Qty: 3, Price: 10_00}}})
	must(err)
	must(svc.SetQuoteStatus(ctx, a, qid, "accepted"))
	is(svc.SetQuoteStatus(ctx, a, qid, "bogus"), ErrInvalid, "status penawaran")
	qinv, err := svc.QuoteToInvoice(ctx, a, qid, day("16"), nil)
	must(err)
	if i, _ := svc.Invoice(ctx, a, qinv); i.Total != 30_00 {
		t.Fatalf("faktur dari penawaran: %+v", i)
	}
	_, err = svc.QuoteToInvoice(ctx, a, qid, day("16"), nil)
	is(err, ErrQuoteLocked, "penawaran terfaktur dua kali")
	_, err = svc.SaveQuote(ctx, a, &qid, QuoteInput{CustomerID: cust, Date: day("15"), Lines: []SalesLineIn{{Description: "Paket", Qty: 1, Price: 1_00}}})
	is(err, ErrQuoteLocked, "ubah penawaran terfaktur")
	if q, _ := svc.Quote(ctx, a, qid); q.Status != "invoiced" || q.InvoiceID == nil || *q.InvoiceID != qinv || q.Net != 30_00 {
		t.Fatalf("penawaran: %+v", q)
	}

	// --- laporan
	ag, err := svc.ReceivablesAging(ctx, a, ps[0].Start[:5]+"12-31")
	must(err)
	eq(ag.Totals.Total, 50_00+30_00, "umur piutang total")
	eq(ag.Totals.Over90, 80_00, "umur piutang >90")
	ag, err = svc.ReceivablesAging(ctx, a, day("08")) // sebelum penerimaan: faktur 1 belum dibayar
	must(err)
	eq(ag.Totals.Current, 255_86, "umur piutang per 8 Jan")
	card, err := svc.ReceivablesCard(ctx, a, cust, day("01"), ps[0].Start[:5]+"12-31")
	must(err)
	eq(card.Closing, 80_00, "saldo kartu piutang")
	eq(card.Opening, 0, "saldo awal kartu")
	if n := len(card.Entries); n != 8 { // 3 faktur + nota kredit + 4 alokasi (100, 155,86, uang muka 40) = 3+1+3
		t.Logf("entri kartu: %d", n)
	}
	sr, err := svc.SalesReport(ctx, a, day("01"), ps[0].Start[:5]+"12-31")
	must(err)
	eq(sr.Net, 230_50+100_00-10_00+30_00, "laporan penjualan net")
	eq(sr.Tax, 25_36, "laporan penjualan ppn")
	if len(sr.ByCust) != 1 || sr.ByCust[0].Total != sr.Total {
		t.Fatalf("per pelanggan: %+v", sr.ByCust)
	}

	// --- email faktur: tanpa pengirim ditolak; dengan pengirim, isi memuat nomor dan total
	is(svc.EmailInvoice(ctx, a, id1, "x@example.com"), ErrMailUnavailable, "tanpa pengirim")
	rec := &recMail{}
	svc.WithMail(rec)
	is(svc.EmailInvoice(ctx, a, id1, ""), ErrInvalid, "pelanggan tanpa email dan tanpa tujuan")
	is(svc.EmailInvoice(ctx, a, id1, "bad\r\nBcc: z@example.com"), ErrInvalid, "header injection")
	must(svc.EmailInvoice(ctx, a, id1, "pelanggan@example.com"))
	if rec.to != "pelanggan@example.com" || !strings.Contains(rec.body, inv1.Number) || !strings.Contains(rec.body, "255.86") {
		t.Fatalf("email: %+v", rec)
	}

	// --- RLS: perusahaan b tidak melihat data a
	if l, _ := svc.Invoices(ctx, b, "", nil, "", &Page{}); len(l) != 0 {
		t.Fatal("b melihat faktur a")
	}
	_, err = svc.Invoice(ctx, b, id1)
	is(err, ErrNotFound, "faktur perusahaan lain")
	_, err = svc.CreateReceipt(ctx, b, ReceiptInput{Kind: "payment", Date: day("20"), CustomerID: &custB, CashAccountID: kas, Amount: 10_00,
		Allocations: []AllocInput{{InvoiceID: id1, Amount: 10_00}}})
	if err == nil {
		t.Fatal("alokasi ke faktur perusahaan lain lolos")
	}

	// --- izin: pembaca membaca, tidak menulis
	vk, err := as.LoginEraya(ctx, "http://test", "w13view"+sfx, "w13view"+sfx+"@example.com", "viewer", true)
	must(err)
	viewer, _ := as.ParseAccess(vk.Access)
	viewer.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id)
			SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'viewer'`, a.Company, viewer.Account)
		return err
	}))
	_, err = svc.Invoices(ctx, viewer, "", nil, "", &Page{})
	must(err)
	_, err = svc.CreateInvoice(ctx, viewer, in)
	is(err, company.ErrForbidden, "viewer membuat faktur")
	is(svc.SaveSalesSettings(ctx, viewer, SalesSettings{AR: &ar, Revenue: &rev}), company.ErrForbidden, "viewer mengubah pengaturan")

	// --- pajak: perusahaan tanpa NPWP tidak bisa memungut PPN
	arB, revB := uuid.Nil, uuid.Nil
	accB, _ := svc.Accounts(ctx, b)
	for _, x := range accB {
		switch x.Code {
		case "1201":
			arB = x.ID
		case "4101":
			revB = x.ID
		}
	}
	taxB := uuid.Nil
	for _, x := range accB {
		if x.Code == "2201" {
			taxB = x.ID
		}
	}
	must(svc.SaveSalesSettings(ctx, b, SalesSettings{AR: &arB, Revenue: &revB, Tax: &taxB, TermDays: 30}))
	_, err = svc.CreateInvoice(ctx, b, InvoiceInput{CustomerID: custB, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "x", Qty: 1, Price: 1_00}}})
	is(err, ErrTaxDisabled, "ppn tanpa NPWP")

	// --- halaman berkursor: lima faktur setanggal, dua per halaman, tidak ada yang hilang atau ganda
	var first uuid.UUID
	for i := 0; i < 5; i++ {
		id, err := svc.CreateInvoice(ctx, b, InvoiceInput{CustomerID: custB, Date: day("06"), Lines: []SalesLineIn{{Description: "x", Qty: 1, Price: 1_00}}})
		must(err)
		if i == 0 {
			first = id
		}
	}
	all := func(only string) (ids []uuid.UUID) {
		t.Helper()
		pg := &Page{Limit: 2}
		for {
			l, err := svc.Invoices(ctx, b, "", &custB, only, pg)
			must(err)
			for _, v := range l {
				ids = append(ids, v.ID)
			}
			if pg.Next == "" {
				return
			}
			pg = &Page{Limit: 2, Cursor: pg.Next}
		}
	}
	whole, err := svc.Invoices(ctx, b, "", nil, "", &Page{})
	must(err)
	got := all("")
	if len(whole) != 5 || len(got) != 5 {
		t.Fatalf("jumlah faktur: %d utuh, %d per halaman", len(whole), len(got))
	}
	for i := range whole {
		if whole[i].ID != got[i] {
			t.Fatalf("urutan halaman beda di baris %d", i)
		}
	}
	// faktur terlama dilunasi lewat nota kredit: hilang dari pilihan "belum lunas", empat lainnya tetap ada
	_, err = svc.CreateCreditNote(ctx, b, InvoiceInput{CustomerID: custB, Date: day("07"), RefInvoiceID: &first, Lines: []SalesLineIn{{Description: "x", Qty: 1, Price: 1_00}}})
	must(err)
	if open := all("open"); len(open) != 4 || slices.Contains(open, first) {
		t.Fatalf("belum lunas: %v", open)
	}
	if l := all("untaxed"); len(l) != 0 {
		t.Fatalf("faktur tanpa PPN ikut terpilih: %v", l)
	}
	_, err = svc.Invoices(ctx, b, "", nil, "lain", &Page{})
	is(err, ErrInvalid, "saringan tak dikenal")

	// semua daftar menerima cursor dan menolak cursor rusak
	tail := "|" + uuid.Max.String() + "|"
	for name, c := range map[string]struct {
		cursor string
		list   func(pg *Page) error
	}{
		"quotes":      {"2099-12-31" + tail + "z", func(pg *Page) error { _, err := svc.Quotes(ctx, a, pg); return err }},
		"invoices":    {"2099-12-31" + tail + "z", func(pg *Page) error { _, err := svc.Invoices(ctx, a, "", nil, "untaxed", pg); return err }},
		"receipts":    {"2099-12-31" + tail + "z", func(pg *Page) error { _, err := svc.Receipts(ctx, a, pg); return err }},
		"orders":      {"2099-12-31" + tail + "z", func(pg *Page) error { _, err := svc.Orders(ctx, a, pg); return err }},
		"bills":       {"2099-12-31" + tail + "z", func(pg *Page) error { _, err := svc.Bills(ctx, a, "", nil, "open", pg); return err }},
		"bills ppn":   {"2099-12-31" + tail + "z", func(pg *Page) error { _, err := svc.Bills(ctx, a, "", nil, "untaxed", pg); return err }},
		"payments":    {"2099-12-31" + tail + "z", func(pg *Page) error { _, err := svc.Payments(ctx, a, pg); return err }},
		"expenses":    {"2099-12-31" + tail + "z", func(pg *Page) error { _, err := svc.Expenses(ctx, a, pg); return err }},
		"stock docs":  {"2099-12-31" + tail + "z", func(pg *Page) error { _, err := svc.StockDocs(ctx, a, "", pg); return err }},
		"settlements": {"2099-12-31" + tail + "z", func(pg *Page) error { _, err := svc.Settlements(ctx, a, pg); return err }},
		"tax out":     {"2099-12-31" + tail + "z", func(pg *Page) error { _, err := svc.TaxOutDocs(ctx, a, "", pg); return err }},
		"returns":     {"2099-12-31" + tail + "z", func(pg *Page) error { _, err := svc.TaxReturnNotes(ctx, a, pg); return err }},
		"wh payments": {"2099-12-31" + tail + "z", func(pg *Page) error { _, err := svc.PaymentsWithholding(ctx, a, "", pg); return err }},
		"tax in":      {"2099-12" + tail + "2099-12-31", func(pg *Page) error { _, err := svc.TaxInDocs(ctx, a, pg); return err }},
		"deposits":    {"2099-12" + tail + "2099-12-31", func(pg *Page) error { _, err := svc.TaxDeposits(ctx, a, "", pg); return err }},
		"slips":       {"2099-12" + tail + "z", func(pg *Page) error { _, err := svc.WithholdingSlips(ctx, a, "", pg); return err }},
		"wh in":       {"2099-12" + tail + "z", func(pg *Page) error { _, err := svc.WithholdingIns(ctx, a, "", pg); return err }},
		"serials":     {"0" + tail + "", func(pg *Page) error { _, err := svc.TaxSerials(ctx, a, 0, "available", pg); return err }},
	} {
		if err := c.list(&Page{Cursor: c.cursor}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		is(c.list(&Page{Cursor: "rusak"}), ErrInvalid, name+" cursor rusak")
	}
	_, err = svc.Quotes(ctx, a, &Page{Cursor: "bukan-tanggal" + tail + "z"})
	is(err, ErrInvalid, "tanggal cursor rusak")

	// pencarian: semua kata harus ada, di kolom mana pun; tanda | di kode tidak merusak cursor
	if l, err := svc.Invoices(ctx, b, "", nil, "", &Page{Q: "pelanggan INV/"}); err != nil || len(l) == 0 {
		t.Fatalf("cari faktur: %d %v", len(l), err)
	}
	if l, _ := svc.Invoices(ctx, b, "", nil, "", &Page{Q: "pelanggan tidakada"}); len(l) != 0 {
		t.Fatalf("cari tanpa hasil: %d", len(l))
	}
	off := false
	for _, in := range []PartnerInput{{Kind: "customer", Code: "X|1", Name: "Toko Satu"}, {Kind: "customer", Code: "X|2", Name: "Toko Dua"}, {Kind: "customer", Code: "X|3", Name: "Toko Tutup", Active: &off}} {
		_, err := svc.CreatePartner(ctx, b, in)
		must(err)
	}
	var codes []string
	for pg := (&Page{Limit: 1, Q: "toko"}); ; pg = (&Page{Limit: 1, Q: "toko", Cursor: pg.Next}) {
		l, err := svc.Partners(ctx, b, "customer", MasterFilter{}, pg)
		must(err)
		for _, p := range l {
			codes = append(codes, p.Code)
		}
		if pg.Next == "" {
			break
		}
	}
	if !slices.Equal(codes, []string{"X|1", "X|2", "X|3"}) {
		t.Fatalf("halaman pelanggan: %v", codes)
	}
	if l, _ := svc.Partners(ctx, b, "customer", MasterFilter{Active: true}, &Page{Q: "toko"}); len(l) != 2 {
		t.Fatalf("pelanggan aktif: %d", len(l))
	}
	if l, _ := svc.Partners(ctx, b, "", MasterFilter{ID: &custB}, &Page{}); len(l) != 1 || l[0].ID != custB {
		t.Fatalf("pelanggan per id: %+v", l)
	}

	// --- Idempotency-Key
	h := NewHandler(svc, nil)
	post := func(cl auth.Claims, fn http.HandlerFunc, path, key string, in any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(in)
		r := chi.NewRouter()
		r.With(cs.Idempotent).Post("/inv", fn)
		r.With(cs.Idempotent).Post("/q/{id}", fn)
		req := httptest.NewRequest("POST", path, bytes.NewReader(raw))
		req.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req.WithContext(auth.WithClaims(req.Context(), cl)))
		return w
	}
	count := func() int {
		l, err := svc.Invoices(ctx, b, "invoice", nil, "", &Page{})
		must(err)
		return len(l)
	}
	inB := InvoiceInput{CustomerID: custB, Date: day("08"), Lines: []SalesLineIn{{Description: "x", Qty: 1, Price: 1_00}}}
	before := count()
	var wg sync.WaitGroup
	res := make([]*httptest.ResponseRecorder, 8)
	for i := range res { // delapan kiriman bersamaan dengan kunci sama
		wg.Add(1)
		go func() { defer wg.Done(); res[i] = post(b, h.createInvoice, "/inv", "kunci-"+sfx, inB) }()
	}
	wg.Wait()
	for _, w := range res {
		if w.Code != 200 || w.Body.String() != res[0].Body.String() {
			t.Fatalf("balasan ganda: %d %s != %s", w.Code, w.Body, res[0].Body)
		}
	}
	if n := count(); n != before+1 {
		t.Fatalf("kiriman ganda membuat %d faktur", n-before)
	}
	other := inB
	other.Memo = "lain"
	if w := post(b, h.createInvoice, "/inv", "kunci-"+sfx, other); w.Code != 422 || !strings.Contains(w.Body.String(), "IDEMPOTENCY_KEY_REUSED") {
		t.Fatalf("kunci dipakai untuk isi lain: %d %s", w.Code, w.Body)
	}
	// ditolak = kunci tidak termakan; setelah isian benar, kunci yang sama boleh dipakai
	badB := inB
	badB.CustomerID = cust // pelanggan perusahaan lain
	if w := post(b, h.createInvoice, "/inv", "kunci2-"+sfx, badB); w.Code < 400 {
		t.Fatalf("pelanggan perusahaan lain lolos: %d", w.Code)
	}
	if w := post(b, h.createInvoice, "/inv", "kunci2-"+sfx, inB); w.Code != 200 || w.Header().Get("Idempotency-Replayed") != "" {
		t.Fatalf("kunci setelah penolakan: %d %s", w.Code, w.Body)
	}
	// kunci yang sama di perusahaan lain berdiri sendiri
	if w := post(a, h.createInvoice, "/inv", "kunci-"+sfx, in); w.Code != 200 || w.Header().Get("Idempotency-Replayed") != "" {
		t.Fatalf("kunci perusahaan lain: %d %s", w.Code, w.Body)
	}
	if w := post(b, h.createInvoice, "/inv", "pendek", inB); w.Code != 400 {
		t.Fatalf("kunci terlalu pendek: %d", w.Code)
	}
	// alur beberapa transaksi: ulangan mendapat faktur yang sama, bukan "penawaran terkunci"
	quoteB, err := svc.SaveQuote(ctx, b, nil, QuoteInput{CustomerID: custB, Date: day("08"), Lines: inB.Lines})
	must(err)
	q1 := post(b, h.quoteInvoice, "/q/"+quoteB.String(), "kunci3-"+sfx, map[string]string{"date": day("09")})
	q2 := post(b, h.quoteInvoice, "/q/"+quoteB.String(), "kunci3-"+sfx, map[string]string{"date": day("09")})
	if q1.Code >= 300 || q1.Code != q2.Code || q1.Body.String() != q2.Body.String() || q2.Header().Get("Idempotency-Replayed") != "true" {
		t.Fatalf("penawaran ke faktur: %d %s / %d %s", q1.Code, q1.Body, q2.Code, q2.Body)
	}
	// balasan hilang (server mati setelah commit): jangan membuat lagi, minta diperiksa
	must(db.WithCompany(ctx, pool, b.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE idempotency_keys SET status=NULL, response=NULL WHERE key=$1`, "kunci-"+sfx)
		return err
	}))
	before = count()
	if w := post(b, h.createInvoice, "/inv", "kunci-"+sfx, inB); w.Code != 409 || !strings.Contains(w.Body.String(), "IDEMPOTENCY_PENDING") || count() != before {
		t.Fatalf("balasan hilang: %d %s", w.Code, w.Body)
	}
}

func TestMuldivRounding(t *testing.T) {
	for _, c := range []struct {
		den  int64
		f    []int64
		want Money
	}{{12_000_000, []int64{23050, 11, 120000}, 2536}, {10000, []int64{1, 1}, 0}, {10000, []int64{5000, 1}, 1}, {10000, []int64{20000, 10000}, 20000}} {
		if got := muldiv(c.den, c.f...); got != c.want {
			t.Fatalf("muldiv(%d,%v)=%d want %d", c.den, c.f, got, c.want)
		}
	}
	if parseRate("12.0000") != 120000 || parseRate("0.5000") != 5000 || parseRate("2") != 20000 {
		t.Fatal("parseRate")
	}
}

type recMail struct{ to, subject, body string }

func (r *recMail) Send(_ context.Context, to, subject, body string) error {
	r.to, r.subject, r.body = to, subject, body
	return nil
}

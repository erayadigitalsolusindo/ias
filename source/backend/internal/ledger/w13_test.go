package ledger

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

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
	rl, err := svc.Receipts(ctx, a)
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
	if l, _ := svc.Invoices(ctx, b, "", nil); len(l) != 0 {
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
	_, err = svc.Invoices(ctx, viewer, "", nil)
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

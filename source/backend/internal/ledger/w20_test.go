package ledger

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
)

// W20: rekonsiliasi piutang/hutang/persediaan vs buku besar dan rekap PPN keluaran/masukan.
func TestW20Reconciliation(t *testing.T) {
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
		tk, err := as.LoginEraya(ctx, "http://test", "w20"+name+sfx, "w20"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W20 " + name, NPWP: npwp, IsPKP: pkp})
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
	day := func(d string) string { return ps[0].Start[:8] + d }
	end := ps[0].Start[:5] + "12-31"

	ar, rev, taxOut, adv := code["1201"], code["4101"], code["2201"], code["2302"]
	must(svc.SaveSalesSettings(ctx, a, SalesSettings{AR: &ar, Revenue: &rev, Tax: &taxOut, Advance: &adv, TermDays: 30}))
	ap, exp, taxIn, advIn, kas := code["2101"], code["5204"], code["1503"], code["1502"], code["1101"]
	must(svc.SavePurchaseSettings(ctx, a, PurchaseSettings{AP: &ap, Expense: &exp, Tax: &taxIn, Advance: &advIn, Cash: &kas, TermDays: 30}))

	cust, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "customer", Code: "C1", Name: "Pelanggan"})
	must(err)
	sup, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "supplier", Code: "S1", Name: "Pemasok"})
	must(err)

	// Faktur 230,50 + PPN 25,36 = 255,86; penerimaan 100; nota kredit 10 → sisa 145,86.
	inv, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 230_50}}})
	must(err)
	_, err = svc.CreateReceipt(ctx, a, ReceiptInput{Kind: "payment", Date: day("10"), CustomerID: &cust, CashAccountID: kas, Amount: 100_00,
		Allocations: []AllocInput{{InvoiceID: inv, Amount: 100_00}}})
	must(err)
	_, err = svc.CreateCreditNote(ctx, a, InvoiceInput{CustomerID: cust, Date: day("11"), WithTax: true, RefInvoiceID: &inv, Lines: []SalesLineIn{{Description: "Retur", Qty: 1, Price: 10_00}}})
	must(err)

	// Tagihan 230,50 + PPN 25,36; pembayaran 100; nota debit 10 → sisa 145,86.
	bill, err := svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("06"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 230_50}}})
	must(err)
	_, err = svc.CreatePayment(ctx, a, PaymentInput{Kind: "payment", Date: day("10"), SupplierID: &sup, CashAccountID: kas, Amount: 100_00,
		Allocations: []AllocInput{{InvoiceID: bill, Amount: 100_00}}})
	must(err)
	_, err = svc.CreateDebitNote(ctx, a, BillInput{SupplierID: sup, Date: day("11"), WithTax: true, RefBillID: &bill, Lines: []SalesLineIn{{Description: "Retur", Qty: 1, Price: 10_00}}})
	must(err)

	// --- rekonsiliasi: sebelum ada jurnal manual, semua selisih nol
	rc, err := svc.SubledgerRecon(ctx, a, end)
	must(err)
	if rc.Different != 0 {
		t.Fatalf("selisih awal harus nol: %+v", rc.Rows)
	}
	byKey := map[string]ReconRow{}
	for _, r := range rc.Rows {
		byKey[r.Key] = r
	}
	if r, ok := byKey["ar"]; !ok || r.GL != 144_76 || r.Sub != 144_76 || r.Diff != 0 {
		t.Fatalf("piutang: %+v", r)
	}
	if r, ok := byKey["ap"]; !ok || r.GL != 144_76 || r.Sub != 144_76 || r.Diff != 0 {
		t.Fatalf("hutang: %+v", r)
	}

	// Jurnal manual yang menyentuh akun piutang membuat selisih terlihat.
	jid, err := svc.CreateJournal(ctx, a, JournalInput{Date: day("12"), Memo: "Koreksi piutang", Lines: []Line{
		{AccountID: ar, Debit: 50_00}, {AccountID: rev, Credit: 50_00}}})
	must(err)
	_, err = svc.PostJournal(ctx, a, jid)
	must(err)
	rc, err = svc.SubledgerRecon(ctx, a, end)
	must(err)
	if rc.Different != 1 {
		t.Fatalf("jumlah baris berselisih: %d (%+v)", rc.Different, rc.Rows)
	}
	for _, r := range rc.Rows {
		if r.Key == "ar" {
			eq(r.GL, 194_76, "piutang GL sesudah jurnal manual")
			eq(r.Sub, 144_76, "piutang sub-ledger")
			eq(r.Diff, 50_00, "selisih piutang")
		}
	}

	// --- rekap PPN: keluaran 25,36 dan masukan 25,36, cocok dengan buku besar
	tc, err := svc.TaxRecap(ctx, a, day("01"), end)
	must(err)
	eq(tc.Output.Tax, 24_26, "PPN keluaran")
	eq(tc.Output.GL, 24_26, "PPN keluaran GL")
	eq(tc.Output.Diff, 0, "selisih PPN keluaran")
	eq(tc.Input.Tax, 24_26, "PPN masukan")
	eq(tc.Input.GL, 24_26, "PPN masukan GL")
	eq(tc.Input.Diff, 0, "selisih PPN masukan")
	eq(tc.Input.NonCreditable, 0, "PPN masukan tak kreditabel")
	if len(tc.Output.Lines) != 1 || tc.Output.Lines[0].Code != "PPN_STD" || tc.Output.Lines[0].Name == "" {
		t.Fatalf("baris PPN keluaran: %+v", tc.Output.Lines)
	}
	if tc.PPhAvailable || len(tc.PPh.Lines) != 0 {
		t.Fatalf("PPh belum ada: %+v", tc.PPh)
	}
	eq(tc.Output.DPP, 230_50-10_00, "DPP keluaran (faktur − nota kredit)")
	eq(tc.Input.DPP, 230_50-10_00, "DPP masukan (tagihan − nota debit)")

	// PPN masukan tak kreditabel tidak masuk akun PPN masukan.
	_, err = svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("13"), WithTax: true, NonCreditable: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 100_00}}})
	must(err)
	tc, err = svc.TaxRecap(ctx, a, day("01"), end)
	must(err)
	eq(tc.Input.Tax, 24_26, "PPN masukan tidak bertambah")
	eq(tc.Input.NonCreditable, 11_00, "PPN tak kreditabel")
	eq(tc.Input.Diff, 0, "selisih PPN masukan tetap nol")

	// --- PPh 23 dipotong saat bayar jasa: tagihan 111,00, potong 2,00 (DPP 100,00 × 2%)
	pphAcct := code["2202"]
	must(svc.SavePurchaseSettings(ctx, a, PurchaseSettings{AP: &ap, Expense: &exp, Tax: &taxIn, Advance: &advIn, Cash: &kas, PPH: &pphAcct, TermDays: 30}))
	bill2, err := svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("14"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa konsultasi", Qty: 1, Price: 100_00}}})
	must(err)
	payIn := PaymentInput{Kind: "payment", Date: day("15"), SupplierID: &sup, CashAccountID: kas, Amount: 111_00,
		PPHCode: "PPH23_JASA", PPHBase: 100_00, Allocations: []AllocInput{{InvoiceID: bill2, Amount: 111_00}}}
	bad := payIn
	bad.PPHBase = 0
	_, err = svc.CreatePayment(ctx, a, bad)
	is(err, ErrInvalid, "PPh tanpa DPP")
	bad = payIn
	bad.PPHCode = "NOPE"
	_, err = svc.CreatePayment(ctx, a, bad)
	is(err, ErrInvalid, "kode PPh tak dikenal")
	bad = payIn
	bad.PPHBase = 200_00 // 4,00 > pembayaran
	bad.Amount, bad.Allocations = 3_00, []AllocInput{{InvoiceID: bill2, Amount: 3_00}}
	_, err = svc.CreatePayment(ctx, a, bad)
	is(err, ErrInvalid, "PPh melebihi pembayaran")
	pphPay, err := svc.CreatePayment(ctx, a, payIn)
	must(err)
	if b, _ := svc.Bill(ctx, a, bill2); b.Outstanding != 0 {
		t.Fatalf("tagihan jasa lunas: %s", b.Outstanding)
	}
	bal := func(acc uuid.UUID) (v Money) {
		must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT COALESCE(sum(((l.debit-l.credit)*100)::bigint),0) FROM journal_lines l JOIN journals j ON j.id=l.journal_id WHERE l.account_id=$1 AND j.status='posted'`, acc).Scan(&v)
		}))
		return
	}
	eq(bal(pphAcct), -2_00, "utang PPh (kredit)")
	pl, err := svc.Payments(ctx, a, &Page{})
	must(err)
	var got *Payment
	for i := range pl {
		if pl[i].ID == pphPay {
			got = &pl[i]
		}
	}
	if got == nil || got.PPHCode == nil || *got.PPHCode != "PPH23_JASA" || got.PPHBase != 100_00 || got.PPHAmount != 2_00 {
		t.Fatalf("pembayaran PPh: %+v", got)
	}
	tc, err = svc.TaxRecap(ctx, a, day("01"), end)
	must(err)
	if !tc.PPhAvailable || tc.PPh.Tax != 2_00 || tc.PPh.GL != 2_00 || tc.PPh.Diff != 0 || len(tc.PPh.Lines) != 1 {
		t.Fatalf("rekap PPh: %+v", tc.PPh)
	}
	if tc.PPh.Lines[0].Code != "PPH23_JASA" || tc.PPh.DPP != 100_00 {
		t.Fatalf("baris PPh: %+v", tc.PPh.Lines)
	}
	if m := tc.Months; len(m) != 1 || m[0].Output != tc.Output.Tax || m[0].Input != tc.Input.Tax || m[0].Payable != tc.Output.Tax-tc.Input.Tax || m[0].PPh != 2_00 {
		t.Fatalf("rekap per masa: %+v", m)
	}
	// Rekonsiliasi utang tetap memakai sisa dokumen; utang PPh bukan akun utang usaha.
	rc, err = svc.SubledgerRecon(ctx, a, end)
	must(err)
	for _, r := range rc.Rows {
		if r.Key == "ap" {
			eq(r.GL, r.Sub, "utang usaha tetap cocok")
		}
	}

	// --- validasi, izin, RLS
	_, err = svc.SubledgerRecon(ctx, a, "2099-13-01")
	is(err, ErrInvalid, "tanggal rekonsiliasi")
	_, err = svc.TaxRecap(ctx, a, end, day("01"))
	is(err, ErrInvalid, "rentang terbalik")

	vk, err := as.LoginEraya(ctx, "http://test", "w20view"+sfx, "w20view"+sfx+"@example.com", "viewer", true)
	must(err)
	viewer, _ := as.ParseAccess(vk.Access)
	viewer.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id)
			SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'viewer'`, a.Company, viewer.Account)
		return err
	}))
	_, err = svc.SubledgerRecon(ctx, viewer, end)
	must(err)
	_, err = svc.TaxRecap(ctx, viewer, day("01"), end)
	must(err)

	rcB, err := svc.SubledgerRecon(ctx, b, end)
	must(err)
	if len(rcB.Rows) != 0 {
		t.Fatalf("perusahaan tanpa pengaturan: %+v", rcB.Rows)
	}
	tcB, err := svc.TaxRecap(ctx, b, day("01"), end)
	must(err)
	eq(tcB.Output.Tax, 0, "PPN perusahaan b")
}

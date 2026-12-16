package ledger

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
)

// W23: faktur pajak masukan (NSFP, masa, B3), faktur pengganti/batal, nota retur.
func TestW23TaxInOut(t *testing.T) {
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
	mk := func(name string, npwp *string, pkp bool) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "w23"+name+sfx, "w23"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W23 " + name, NPWP: npwp, IsPKP: pkp})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	npwp := "1234567890123456"
	a, b := mk("a", &npwp, true), mk("b", &npwp, true)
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
	ar, rev, taxOut, adv := code["1201"], code["4101"], code["2201"], code["2302"]
	must(svc.SaveSalesSettings(ctx, a, SalesSettings{AR: &ar, Revenue: &rev, Tax: &taxOut, Advance: &adv, TermDays: 30}))
	ap, exp, taxIn, advIn, kas := code["2101"], code["5204"], code["1503"], code["1502"], code["1101"]
	must(svc.SavePurchaseSettings(ctx, a, PurchaseSettings{AP: &ap, Expense: &exp, Tax: &taxIn, Advance: &advIn, Cash: &kas, TermDays: 30}))

	buyerNPWP := "9876543210987654"
	cust, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "customer", Code: "C1", Name: "Pelanggan", NPWP: &buyerNPWP})
	must(err)
	sellerNPWP := "555444333222111" // 15 digit: harus jadi 16 digit (awalan 0)
	sup, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "supplier", Code: "S1", Name: "Pemasok", NPWP: &sellerNPWP})
	must(err)

	// --- faktur pajak masukan dari tagihan 1.000,00 + PPN 110,00
	bill, err := svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 1000_00}}})
	must(err)
	nsfpIn := "01" + "00" + day("05")[2:4] + "00000000101"
	_, err = svc.CreateTaxIn(ctx, a, TaxInInput{BillID: bill, NSFP: nsfpIn})
	must(err)
	ins, err := svc.TaxInDocs(ctx, a, &Page{})
	must(err)
	if len(ins) != 1 || ins[0].DPP != 1000_00 || ins[0].PPN != 110_00 || ins[0].Period != day("05")[:7] ||
		ins[0].SellerNPWP != "0"+sellerNPWP || !ins[0].Creditable {
		t.Fatalf("faktur masukan: %+v", ins)
	}
	_, err = svc.CreateTaxIn(ctx, a, TaxInInput{BillID: bill, NSFP: nsfpIn})
	is(err, ErrTaxInExists, "tagihan sama dua kali")

	bill2, err := svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 200_00}}})
	must(err)
	_, err = svc.CreateTaxIn(ctx, a, TaxInInput{BillID: bill2, NSFP: nsfpIn})
	is(err, ErrNSFPDuplicate, "NSFP masukan ganda")
	// Masa dikreditkan maksimal 3 bulan sesudah masa faktur.
	_, err = svc.CreateTaxIn(ctx, a, TaxInInput{BillID: bill2, NSFP: "01" + "00" + day("05")[2:4] + "00000000102", Period: addMonths(day("05")[:7], 4)})
	is(err, ErrTaxInPeriod, "masa lebih dari 3 bulan")
	// B3: tidak dikreditkan wajib alasan.
	no := false
	_, err = svc.CreateTaxIn(ctx, a, TaxInInput{BillID: bill2, NSFP: "01" + "00" + day("05")[2:4] + "00000000102", Creditable: &no})
	is(err, ErrB3Reason, "B3 tanpa alasan")
	idIn2, err := svc.CreateTaxIn(ctx, a, TaxInInput{BillID: bill2, NSFP: "01" + "00" + day("05")[2:4] + "00000000102", Creditable: &no, B3Reason: "no_relation"})
	must(err)
	must(svc.UpdateTaxIn(ctx, a, idIn2, TaxInInput{NSFP: "01" + "00" + day("05")[2:4] + "00000000103", Period: addMonths(day("05")[:7], 2), Creditable: &no, B3Reason: "incomplete"}))

	// --- keluaran: terbit, pengganti, batal
	inv, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 1000_00}}})
	must(err)
	id, err := svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: inv, BuyerName: "Pelanggan", BuyerNPWP: &buyerNPWP})
	must(err)
	normal := "01" + "00" + day("05")[2:4] + "00000000201"
	pengganti := "01" + "01" + day("05")[2:4] + "00000000202"
	_, err = svc.AddTaxSerials(ctx, a, TaxSerialsInput{Year: atoiYear(day("05")), Numbers: []string{normal, pengganti}})
	must(err)
	serials, err := svc.TaxSerials(ctx, a, 0, "", &Page{})
	must(err)
	serID := map[string]uuid.UUID{}
	for _, s := range serials {
		serID[s.Number] = s.ID
	}
	must(svc.IssueTaxOut(ctx, a, id, serID[normal]))

	rid, err := svc.ReplaceTaxOut(ctx, a, id, day("06"))
	must(err)
	orig, err := svc.TaxOutDoc(ctx, a, id)
	must(err)
	if orig.Status != "replaced" || orig.ReplacedByID == nil || *orig.ReplacedByID != rid {
		t.Fatalf("dokumen asal: %+v", orig)
	}
	rep, err := svc.TaxOutDoc(ctx, a, rid)
	must(err)
	if rep.StatusCode != "01" || rep.Status != "draft" || rep.ReplacesID == nil || *rep.ReplacesID != id ||
		rep.DPP != 1000_00 || rep.PPN != 110_00 || rep.BuyerNPWP != buyerNPWP {
		t.Fatalf("pengganti: %+v", rep)
	}
	// Pengganti hanya menerima NSFP kode status 01.
	is(svc.IssueTaxOut(ctx, a, rid, serID[normal]), ErrNSFPUnusable, "NSFP normal untuk pengganti")
	must(svc.IssueTaxOut(ctx, a, rid, serID[pengganti]))
	_, err = svc.ReplaceTaxOut(ctx, a, id, "")
	is(err, ErrReplaceLocked, "ganti dua kali")
	_, err = svc.ReplaceTaxOut(ctx, a, rid, "")
	is(err, ErrReplaceLocked, "ganti faktur pengganti")

	// Pengganti draf yang dibatalkan mengembalikan faktur asal, lalu penggantian bisa diulang.
	inv3, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("06"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 300_00}}})
	must(err)
	id3, err := svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: inv3, BuyerName: "Pelanggan", BuyerNPWP: &buyerNPWP})
	must(err)
	rid3, err := svc.ReplaceTaxOut(ctx, a, id3, "")
	must(err)
	must(svc.CancelTaxOut(ctx, a, rid3))
	back, err := svc.TaxOutDoc(ctx, a, id3)
	must(err)
	if back.Status != "draft" || back.ReplacedByID != nil {
		t.Fatalf("asal setelah pengganti dibatalkan: %+v", back)
	}
	_, err = svc.ReplaceTaxOut(ctx, a, id3, "")
	must(err)

	inv2, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("07"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 100_00}}})
	must(err)
	id2, err := svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: inv2, BuyerName: "Pelanggan", BuyerNPWP: &buyerNPWP})
	must(err)
	must(svc.CancelTaxOut(ctx, a, id2))
	d2, err := svc.TaxOutDoc(ctx, a, id2)
	must(err)
	if d2.Status != "canceled" {
		t.Fatalf("batal: %+v", d2)
	}

	// --- nota retur dari nota kredit ber-PPN (faktur asal sudah terbit)
	cn, err := svc.CreateCreditNote(ctx, a, InvoiceInput{CustomerID: cust, Date: day("08"), WithTax: true, RefInvoiceID: &inv, Lines: []SalesLineIn{{Description: "Retur", Qty: 1, Price: 100_00}}})
	must(err)
	retID, err := svc.CreateTaxReturn(ctx, a, cn)
	must(err)
	rets, err := svc.TaxReturnNotes(ctx, a, &Page{})
	must(err)
	if len(rets) != 1 || rets[0].ID != retID || rets[0].DPP != 100_00 || rets[0].PPN != 11_00 ||
		rets[0].TaxOutID == nil || *rets[0].TaxOutID != id || rets[0].Number == "" {
		t.Fatalf("nota retur: %+v", rets)
	}
	_, err = svc.CreateTaxReturn(ctx, a, cn)
	is(err, ErrReturnExists, "nota retur ganda")
	cnNoTax, err := svc.CreateCreditNote(ctx, a, InvoiceInput{CustomerID: cust, Date: day("08"), WithTax: false, RefInvoiceID: &inv, Lines: []SalesLineIn{{Description: "Retur", Qty: 1, Price: 50_00}}})
	must(err)
	_, err = svc.CreateTaxReturn(ctx, a, cnNoTax)
	is(err, ErrReturnNoPPN, "nota kredit tanpa PPN")

	// --- RLS + izin
	if l, err := svc.TaxInDocs(ctx, b, &Page{}); err != nil || len(l) != 0 {
		t.Fatalf("b melihat faktur masukan a: %d %v", len(l), err)
	}
	if l, err := svc.TaxReturnNotes(ctx, b, &Page{}); err != nil || len(l) != 0 {
		t.Fatalf("b melihat nota retur a: %d %v", len(l), err)
	}
}

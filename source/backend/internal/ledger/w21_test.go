package ledger

import (
	"context"
	"errors"
	"fmt"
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

// W21–22: dokumen faktur pajak keluaran mengikuti faktur penjualan, NSFP unik per tahun, RLS, izin.
func TestW21TaxOut(t *testing.T) {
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
		tk, err := as.LoginEraya(ctx, "http://test", "w21"+name+sfx, "w21"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W21 " + name, NPWP: npwp, IsPKP: pkp})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	npwp, npwpB := "1234567890123456", "1122334455667788"
	a, b := mk("a", &npwp, true), mk("b", &npwpB, true)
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

	buyerNPWP := "9876543210987654"
	cust, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "customer", Code: "C1", Name: "Pelanggan", NPWP: &buyerNPWP})
	must(err)

	// Faktur 1.000,00 + PPN 11% (12% × 11/12) = 110,00.
	inv, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 1000_00}}})
	must(err)

	// --- dokumen mengikuti faktur
	id, err := svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: inv, TransactionCode: "01", BuyerName: "Pelanggan", BuyerNPWP: &buyerNPWP})
	must(err)
	doc, err := svc.TaxOutDoc(ctx, a, id)
	must(err)
	if doc.Status != "draft" || doc.DPP != 1000_00 || doc.PPN != 110_00 || doc.DPPLain != 916_67 || doc.Total != 1110_00 {
		t.Fatalf("dokumen: %+v", doc)
	}
	if doc.Date != day("05") || doc.InvoiceNumber == "" || doc.SellerNPWP != npwp {
		t.Fatalf("tanggal/penjual: %+v", doc)
	}
	if !doc.NeedsReview || doc.TaxVerification != "needs_review" {
		t.Fatalf("peringatan needs_review hilang: %+v", doc)
	}
	// Satu dokumen aktif per faktur; faktur tanpa PPN ditolak.
	_, err = svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: inv, BuyerName: "Pelanggan", BuyerNPWP: &buyerNPWP})
	is(err, ErrTaxDocExists, "dokumen ganda")
	invNoTax, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("05"), WithTax: false, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 10_00}}})
	must(err)
	_, err = svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: invNoTax, BuyerName: "Pelanggan", BuyerNPWP: &buyerNPWP})
	is(err, ErrTaxDocNoPPN, "faktur tanpa PPN")
	// Identitas pembeli: NPWP atau NIK 16 digit, tidak keduanya.
	nik := "3273010101900001"
	_, err = svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: invNoTax, BuyerName: "x", BuyerNPWP: &buyerNPWP, BuyerNIK: &nik})
	is(err, ErrBuyerID, "NPWP dan NIK bersamaan")
	_, err = svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: invNoTax, BuyerName: "x", BuyerNPWP: stringPtr("123")})
	is(err, ErrBuyerID, "NPWP kurang dari 16 digit")

	// --- NSFP: 17 digit = kode transaksi + status + tahun + urut
	yr := day("05")[2:4]
	serial := "01" + "00" + yr + "00000000001"
	other := "01" + "00" + yr + "00000000002"
	n, err := svc.AddTaxSerials(ctx, a, TaxSerialsInput{Year: atoiYear(day("05")), Numbers: []string{serial}})
	must(err)
	if n != 1 {
		t.Fatalf("nomor seri tersimpan: %d", n)
	}
	_, err = svc.AddTaxSerials(ctx, a, TaxSerialsInput{Year: atoiYear(day("05")), Numbers: []string{other, other}})
	is(err, ErrNSFPDuplicate, "nomor ganda di berkas")
	_, err = svc.AddTaxSerials(ctx, a, TaxSerialsInput{Year: atoiYear(day("05")), Numbers: []string{serial}})
	is(err, ErrNSFPDuplicate, "nomor ganda di database")
	_, err = svc.AddTaxSerials(ctx, a, TaxSerialsInput{Year: atoiYear(day("05")), Numbers: []string{"0100" + yr + "0000000001"}})
	is(err, ErrInvalid, "NSFP 16 digit")
	_, err = svc.AddTaxSerials(ctx, a, TaxSerialsInput{Year: atoiYear(day("05")), Numbers: []string{"0100" + "99" + "00000000001"}})
	is(err, ErrInvalid, "tahun NSFP tidak cocok")
	// Nomor seri tahun lain tidak bisa dipakai.
	nextYear := atoiYear(day("05")) + 1
	nySerial := "01" + "00" + fmt.Sprintf("%02d", nextYear%100) + "00000000003"
	_, err = svc.AddTaxSerials(ctx, a, TaxSerialsInput{Year: nextYear, Numbers: []string{nySerial}})
	must(err)

	serials, err := svc.TaxSerials(ctx, a, 0, "", &Page{})
	must(err)
	serID, serOtherYear := uuid.Nil, uuid.Nil
	for _, s := range serials {
		switch s.Number {
		case serial:
			serID = s.ID
			if s.Status != "available" {
				t.Fatalf("status awal: %+v", s)
			}
		case nySerial:
			serOtherYear = s.ID
		}
	}
	if serID == uuid.Nil || serOtherYear == uuid.Nil {
		t.Fatal("nomor seri tidak ditemukan")
	}
	// Tahun NSFP harus sama dengan tahun dokumen.
	is(svc.IssueTaxOut(ctx, a, id, serOtherYear), ErrNSFPUnusable, "NSFP tahun lain")

	// --- terbitkan: NSFP terpakai, dokumen terkunci
	must(svc.IssueTaxOut(ctx, a, id, serID))
	doc, err = svc.TaxOutDoc(ctx, a, id)
	must(err)
	if doc.Status != "issued" || doc.SerialNumber == nil || *doc.SerialNumber != serial {
		t.Fatalf("terbit: %+v", doc)
	}
	serials, _ = svc.TaxSerials(ctx, a, 0, "", &Page{})
	for _, s := range serials {
		if s.ID == serID && (s.Status != "used" || s.InvoiceNo == nil) {
			t.Fatalf("nomor seri tidak terpakai: %+v", s)
		}
	}
	is(svc.IssueTaxOut(ctx, a, id, serID), ErrTaxDocLocked, "terbit dua kali")
	is(svc.UpdateTaxOut(ctx, a, id, TaxOutInput{BuyerName: "Ubah", BuyerNPWP: &buyerNPWP}), ErrTaxDocLocked, "ubah dokumen terbit")

	// NSFP yang sudah terpakai tidak bisa dipakai dokumen lain.
	inv2, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("06"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 500_00}}})
	must(err)
	id2, err := svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: inv2, BuyerName: "Pelanggan", BuyerNPWP: &buyerNPWP})
	must(err)
	is(svc.IssueTaxOut(ctx, a, id2, serID), ErrNSFPUnusable, "NSFP terpakai")

	// --- RLS: perusahaan b tidak melihat dokumen/nomor seri a
	if l, err := svc.TaxOutDocs(ctx, b, "", &Page{}); err != nil || len(l) != 0 {
		t.Fatalf("b melihat dokumen a: %d %v", len(l), err)
	}
	_, err = svc.TaxOutDoc(ctx, b, id)
	is(err, ErrNotFound, "dokumen perusahaan lain")
	if l, err := svc.TaxSerials(ctx, b, 0, "", &Page{}); err != nil || len(l) != 0 {
		t.Fatalf("b melihat nomor seri a: %d %v", len(l), err)
	}

	// --- izin: pembaca membaca, tidak menulis
	vk, err := as.LoginEraya(ctx, "http://test", "w21view"+sfx, "w21view"+sfx+"@example.com", "viewer", true)
	must(err)
	viewer, _ := as.ParseAccess(vk.Access)
	viewer.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id)
			SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'viewer'`, a.Company, viewer.Account)
		return err
	}))
	if _, err := svc.TaxOutDocs(ctx, viewer, "", &Page{}); err != nil {
		t.Fatalf("viewer membaca: %v", err)
	}
	_, err = svc.CreateTaxOut(ctx, viewer, TaxOutInput{SalesInvoiceID: inv2, BuyerName: "x", BuyerNPWP: &buyerNPWP})
	is(err, company.ErrForbidden, "viewer membuat dokumen")
	is(svc.IssueTaxOut(ctx, viewer, id2, serID), company.ErrForbidden, "viewer menerbitkan")

	// --- draft bisa dibatalkan, lalu faktur boleh punya dokumen baru
	_, err = svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: inv2, TransactionCode: "04", BuyerName: "Pelanggan", BuyerNPWP: &buyerNPWP})
	is(err, ErrTaxDocExists, "dokumen draft masih aktif")
	must(svc.CancelTaxOut(ctx, a, id2))
	// NPWP lama 15 digit diterima dan disimpan sebagai 16 digit (awalan 0).
	short := "987654321098765"
	id4, err := svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: inv2, BuyerName: "Pelanggan", BuyerNPWP: &short})
	must(err)
	doc4, err := svc.TaxOutDoc(ctx, a, id4)
	must(err)
	if doc4.BuyerNPWP != "0"+short {
		t.Fatalf("NPWP 15 digit: %q", doc4.BuyerNPWP)
	}
	// NITKU harus berawalan NPWP 16 digit hasil koreksi.
	badNitku := "9987654321098765000000"
	_, err = svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: invNoTax, BuyerName: "x", BuyerNPWP: &short, BuyerNITKU: &badNitku})
	is(err, ErrInvalid, "NITKU tanpa awalan NPWP")
	must(svc.CancelTaxOut(ctx, a, id4))
	_, err = svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: inv2, BuyerName: "Pelanggan", BuyerNIK: &nik})
	must(err)
}

func stringPtr(s string) *string { return &s }

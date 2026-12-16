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

// W26: ekspor XML Coretax (faktur, bupot), validasi, impor hasil.
func TestW26Coretax(t *testing.T) {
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
	tk, err := as.LoginEraya(ctx, "http://test", "w26"+sfx, "w26"+sfx+"@example.com", "W26", true)
	must(err)
	cl, _ := as.ParseAccess(tk.Access)
	npwp := "1234567890123456"
	_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W26", NPWP: &npwp, IsPKP: true})
	must(err)
	a, _ := as.ParseAccess(access)
	must(svc.ApplyTemplate(ctx, a, "jasa"))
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
	ap, exp, taxIn, advIn, kas, pph := code["2101"], code["5204"], code["1503"], code["1502"], code["1101"], code["2202"]
	must(svc.SavePurchaseSettings(ctx, a, PurchaseSettings{AP: &ap, Expense: &exp, Tax: &taxIn, Advance: &advIn, Cash: &kas, PPH: &pph, TermDays: 30}))
	period := day("05")[:7]

	buyerNPWP := "9876543210987654"
	cust, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "customer", Code: "C1", Name: "Pelanggan", NPWP: &buyerNPWP})
	must(err)
	sellerNPWP := "555444333222111"
	sup, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "supplier", Code: "S1", Name: "Pemasok", NPWP: &sellerNPWP})
	must(err)
	noNPWP, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "supplier", Code: "S2", Name: "Tanpa NPWP"})
	must(err)

	inv, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 1000_00}}})
	must(err)
	nsfp := "01" + "00" + day("05")[2:4] + "00000000601"
	_, err = svc.AddTaxSerials(ctx, a, TaxSerialsInput{Year: atoiYear(day("05")), Numbers: []string{nsfp}})
	must(err)
	serials, err := svc.TaxSerials(ctx, a, 0, "", &Page{})
	must(err)
	docID, err := svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: inv, BuyerName: "Pelanggan & Co <A>", BuyerNPWP: &buyerNPWP})
	must(err)
	must(svc.IssueTaxOut(ctx, a, docID, serials[0].ID))

	bill, err := svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 100_00}}})
	must(err)
	pay, err := svc.CreatePayment(ctx, a, PaymentInput{Kind: "payment", Date: day("06"), SupplierID: &sup, CashAccountID: kas, Amount: 111_00,
		PPHCode: "PPH23_JASA", PPHBase: 100_00, Allocations: []AllocInput{{InvoiceID: bill, Amount: 111_00}}})
	must(err)
	slipNo, err := svc.CreateWithholdingSlip(ctx, a, pay)
	must(err)

	// --- validasi + ekspor faktur
	count, issues, err := svc.CoretaxCheck(ctx, a, "faktur", period)
	must(err)
	if count != 1 || len(issues) != 0 {
		t.Fatalf("faktur: %d %+v", count, issues)
	}
	content, name, issues, err := svc.CoretaxExport(ctx, a, "faktur", period)
	must(err)
	if len(issues) != 0 || name != "coretax-faktur-"+period+".xml" {
		t.Fatalf("ekspor faktur: %q %+v", name, issues)
	}
	if !strings.Contains(content, "<NSFP>"+nsfp+"</NSFP>") || !strings.Contains(content, "Pelanggan &amp; Co &lt;A&gt;") ||
		!strings.Contains(content, CoretaxTemplateVersion) || !strings.Contains(content, "<PPN>110.00</PPN>") {
		t.Fatalf("isi XML faktur:\n%s", content)
	}

	// --- ekspor bupot
	count, issues, err = svc.CoretaxCheck(ctx, a, "bupot", period)
	must(err)
	if count != 1 || len(issues) != 0 {
		t.Fatalf("bupot: %d %+v", count, issues)
	}
	content, name, issues, err = svc.CoretaxExport(ctx, a, "bupot", period)
	must(err)
	if len(issues) != 0 || name != "coretax-bupot-"+period+".xml" {
		t.Fatalf("ekspor bupot: %q %+v", name, issues)
	}
	if !strings.Contains(content, "<Nomor>"+slipNo+"</Nomor>") || !strings.Contains(content, "<PPh>2.00</PPh>") {
		t.Fatalf("isi XML bupot:\n%s", content)
	}

	// --- slip tanpa NPWP memblokir ekspor
	bill2, err := svc.CreateBill(ctx, a, BillInput{SupplierID: noNPWP, Date: day("06"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 50_00}}})
	must(err)
	pay2, err := svc.CreatePayment(ctx, a, PaymentInput{Kind: "payment", Date: day("07"), SupplierID: &noNPWP, CashAccountID: kas, Amount: 55_50,
		PPHCode: "PPH23_JASA", PPHBase: 50_00, Allocations: []AllocInput{{InvoiceID: bill2, Amount: 55_50}}})
	must(err)
	_, err = svc.CreateWithholdingSlip(ctx, a, pay2)
	must(err)
	count, issues, err = svc.CoretaxCheck(ctx, a, "bupot", period)
	must(err)
	if count != 2 || len(issues) != 1 || !strings.Contains(issues[0].Message, "NPWP") {
		t.Fatalf("validasi NPWP: %+v", issues)
	}
	content, _, issues, err = svc.CoretaxExport(ctx, a, "bupot", period)
	must(err)
	if content != "" || len(issues) != 1 {
		t.Fatalf("ekspor saat ada masalah: %q %+v", content, issues)
	}

	// --- impor hasil
	n, issues, err := svc.ImportCoretaxResults(ctx, a, "faktur", []CoretaxRow{{Number: nsfp, Status: "accepted"}})
	must(err)
	if n != 1 || len(issues) != 0 {
		t.Fatalf("impor faktur: %d %+v", n, issues)
	}
	n, issues, err = svc.ImportCoretaxResults(ctx, a, "bupot", []CoretaxRow{
		{Number: slipNo, Status: "rejected", Message: "NPWP tidak aktif"},
		{Number: "BP-TIDAK-ADA", Status: "accepted"},
		{Number: slipNo, Status: "salah"},
	})
	must(err)
	if n != 1 || len(issues) != 2 {
		t.Fatalf("impor bupot: %d %+v", n, issues)
	}
	results, err := svc.CoretaxResults(ctx, a, period)
	must(err)
	if len(results) != 2 {
		t.Fatalf("hasil: %+v", results)
	}
	byNumber := map[string]CoretaxResult{}
	for _, r := range results {
		byNumber[r.Number] = r
	}
	if r := byNumber[nsfp]; r.Status != "accepted" || r.Kind != "faktur" {
		t.Fatalf("hasil faktur: %+v", r)
	}
	if r := byNumber[slipNo]; r.Status != "rejected" || r.Message != "NPWP tidak aktif" || r.Kind != "bupot" {
		t.Fatalf("hasil bupot: %+v", r)
	}
	// Impor ulang memperbarui baris yang sama.
	n, _, err = svc.ImportCoretaxResults(ctx, a, "bupot", []CoretaxRow{{Number: slipNo, Status: "accepted"}})
	must(err)
	if n != 1 {
		t.Fatalf("impor ulang: %d", n)
	}
	results, err = svc.CoretaxResults(ctx, a, period)
	must(err)
	for _, r := range results {
		if r.Number == slipNo && r.Status != "accepted" {
			t.Fatalf("impor ulang tidak memperbarui: %+v", r)
		}
	}

	// --- batas
	if _, _, err := svc.CoretaxCheck(ctx, a, "lain", period); !errors.Is(err, ErrInvalid) {
		t.Fatalf("jenis salah: %v", err)
	}
	if _, _, _, err := svc.CoretaxExport(ctx, a, "faktur", "2026-13"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("masa salah: %v", err)
	}
	if _, _, err := svc.ImportCoretaxResults(ctx, a, "faktur", nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("impor kosong: %v", err)
	}
	if _, err := svc.CoretaxResults(ctx, a, "bukan-masa"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("masa hasil salah: %v", err)
	}

	// --- viewer: boleh baca/ekspor, tidak boleh impor
	vk, err := as.LoginEraya(ctx, "http://test", "w26view"+sfx, "w26view"+sfx+"@example.com", "viewer", true)
	must(err)
	viewer, _ := as.ParseAccess(vk.Access)
	viewer.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id)
			SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'viewer'`, a.Company, viewer.Account)
		return err
	}))
	if _, _, err := svc.CoretaxCheck(ctx, viewer, "faktur", period); err != nil {
		t.Fatalf("viewer baca: %v", err)
	}
	if _, _, _, err := svc.CoretaxExport(ctx, viewer, "faktur", period); err != nil {
		t.Fatalf("viewer ekspor: %v", err)
	}
	if _, _, err := svc.ImportCoretaxResults(ctx, viewer, "faktur", []CoretaxRow{{Number: nsfp, Status: "accepted"}}); !errors.Is(err, company.ErrForbidden) {
		t.Fatalf("viewer impor: %v", err)
	}
}

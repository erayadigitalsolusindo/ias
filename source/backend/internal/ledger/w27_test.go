package ledger

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
)

// W27: kalender pajak, laporan kepatuhan, PPh final UMKM 0,5% dan pelacak omzet.
func TestW27Compliance(t *testing.T) {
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
	mk := func(name string, npwp *string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "w27"+name+sfx, "w27"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W27 " + name, NPWP: npwp, IsPKP: true})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	npwp := "1234567890123456"
	a, b := mk("a", &npwp), mk("b", &npwp)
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
	ap, exp, taxIn, advIn, kas, pph := code["2101"], code["5204"], code["1503"], code["1502"], code["1101"], code["2202"]
	must(svc.SavePurchaseSettings(ctx, a, PurchaseSettings{AP: &ap, Expense: &exp, Tax: &taxIn, Advance: &advIn, Cash: &kas, PPH: &pph, TermDays: 30}))
	period := day("05")[:7]

	buyerNPWP := "9876543210987654"
	cust, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "customer", Code: "C1", Name: "Pelanggan", NPWP: &buyerNPWP})
	must(err)
	sellerNPWP := "555444333222111"
	sup, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "supplier", Code: "S1", Name: "Pemasok", NPWP: &sellerNPWP})
	must(err)

	inv, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 1000_00}}})
	must(err)
	nsfp := "01" + "00" + day("05")[2:4] + "00000000701"
	_, err = svc.AddTaxSerials(ctx, a, TaxSerialsInput{Year: atoiYear(day("05")), Numbers: []string{nsfp}})
	must(err)
	serials, err := svc.TaxSerials(ctx, a, 0, "", &Page{})
	must(err)
	docID, err := svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: inv, BuyerName: "Pelanggan", BuyerNPWP: &buyerNPWP})
	must(err)
	must(svc.IssueTaxOut(ctx, a, docID, serials[0].ID))

	bill, err := svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 100_00}}})
	must(err)
	_, err = svc.CreateTaxIn(ctx, a, TaxInInput{BillID: bill, NSFP: "01" + "00" + day("05")[2:4] + "00000000702"})
	must(err)
	pay, err := svc.CreatePayment(ctx, a, PaymentInput{Kind: "payment", Date: day("06"), SupplierID: &sup, CashAccountID: kas, Amount: 111_00,
		PPHCode: "PPH23_JASA", PPHBase: 100_00, Allocations: []AllocInput{{InvoiceID: bill, Amount: 111_00}}})
	must(err)
	slipNo, err := svc.CreateWithholdingSlip(ctx, a, pay)
	must(err)
	slips, err := svc.WithholdingSlips(ctx, a, period, &Page{})
	must(err)
	_, err = svc.CreateTaxDeposit(ctx, a, DepositInput{TaxKind: "pph23", Period: period, Amount: 2_00, BillingCode: "123456789012345", NTPN: "ABC1234567890123", PaidDate: day("10"), SlipIDs: []uuid.UUID{slips[0].ID}})
	must(err)
	_, err = svc.CreateTaxDeposit(ctx, a, DepositInput{TaxKind: "ppn", Period: period, Amount: 110_00, BillingCode: "123456789012346", NTPN: "ABC1234567890124", PaidDate: day("10")})
	must(err)
	// Hasil Coretax diterima untuk faktur dan slip.
	_, issues, err := svc.ImportCoretaxResults(ctx, a, "faktur", []CoretaxRow{{Number: nsfp, Status: "accepted"}})
	must(err)
	if len(issues) != 0 {
		t.Fatalf("impor faktur: %+v", issues)
	}
	_, issues, err = svc.ImportCoretaxResults(ctx, a, "bupot", []CoretaxRow{{Number: slipNo, Status: "accepted"}})
	must(err)
	if len(issues) != 0 {
		t.Fatalf("impor bupot: %+v", issues)
	}

	// --- kalender
	year := atoiYear(day("05"))
	cal, err := svc.TaxCalendar(ctx, a, year)
	must(err)
	if len(cal) != 12 {
		t.Fatalf("bulan: %d", len(cal))
	}
	cur := cal[atoiMonth(period)-1]
	if cur.Period != period || cur.OutDocs != 1 || cur.InDocs != 1 || cur.Slips != 1 {
		t.Fatalf("kalender isi: %+v", cur)
	}
	if cur.Withheld != 2_00 || cur.Deposited != 2_00 || cur.PPNPayable != 99_00 || cur.PPNDeposited != 110_00 || cur.Rejected != 0 {
		t.Fatalf("kalender angka: %+v", cur)
	}
	if cur.Status != "ok" {
		t.Fatalf("status: %+v", cur)
	}
	if cur.PPNDue == "" || !strings.HasSuffix(cur.PPHPayDue, "-10") || !strings.HasSuffix(cur.PPHReportDue, "-20") {
		t.Fatalf("jatuh tempo: %+v", cur)
	}
	for _, c := range cal {
		if c.Period != period && c.Status != "empty" {
			t.Fatalf("bulan kosong: %+v", c)
		}
	}

	// --- kepatuhan bersih
	comp, err := svc.TaxCompliance(ctx, a, period)
	must(err)
	if comp.IssuedInvoices != 1 || comp.InvoicesWithoutResult != 0 || comp.InvoicesRejected != 0 ||
		comp.Slips != 1 || comp.SlipsWithoutDeposit != 0 || comp.SlipsRejected != 0 || comp.DepositDiff != 0 || len(comp.Items) != 0 {
		t.Fatalf("kepatuhan: %+v", comp)
	}

	// Faktur ditolak + slip tanpa setoran muncul sebagai masalah.
	_, _, err = svc.ImportCoretaxResults(ctx, a, "faktur", []CoretaxRow{{Number: nsfp, Status: "rejected", Message: "NSFP tidak valid"}})
	must(err)
	comp, err = svc.TaxCompliance(ctx, a, period)
	must(err)
	if comp.InvoicesRejected != 1 || len(comp.Items) != 1 || comp.Items[0].Kind != "faktur" {
		t.Fatalf("kepatuhan ditolak: %+v", comp)
	}

	// --- UMKM 0,5%
	umkm, err := svc.UMKMReport(ctx, a, year)
	must(err)
	if len(umkm.Months) != 12 || umkm.Rate != "0.5%" || umkm.Threshold != 480_000_000_000 {
		t.Fatalf("umkm: %+v", umkm)
	}
	row := umkm.Months[atoiMonth(period)-1]
	if row.Omzet != 1000_00 || row.Tax != 5_00 || row.Deposited != 0 || row.Diff != -5_00 {
		t.Fatalf("omzet bukan: %+v", row)
	}
	if umkm.YTD.Omzet != 1000_00 || umkm.YTD.Tax != 5_00 || umkm.Over {
		t.Fatalf("ytd: %+v", umkm.YTD)
	}
	_, err = svc.CreateTaxDeposit(ctx, a, DepositInput{TaxKind: "pph_final", Period: period, Amount: 5_00, BillingCode: "123456789012347", NTPN: "ABC1234567890125", PaidDate: day("11")})
	must(err)
	umkm, err = svc.UMKMReport(ctx, a, year)
	must(err)
	if row = umkm.Months[atoiMonth(period)-1]; row.Deposited != 5_00 || row.Diff != 0 || umkm.YTD.Deposited != 5_00 {
		t.Fatalf("setoran final: %+v", row)
	}
	// Nota kredit mengurangi omzet.
	cn, err := svc.CreateCreditNote(ctx, a, InvoiceInput{CustomerID: cust, Date: day("07"), WithTax: true, RefInvoiceID: &inv, Lines: []SalesLineIn{{Description: "Retur", Qty: 1, Price: 100_00}}})
	must(err)
	umkm, err = svc.UMKMReport(ctx, a, year)
	must(err)
	if row = umkm.Months[atoiMonth(period)-1]; row.Omzet != 900_00 || row.Tax != 4_50 {
		t.Fatalf("omzet setelah retur: %+v", row)
	}
	_ = cn

	// --- RLS + batas
	calB, err := svc.TaxCalendar(ctx, b, year)
	must(err)
	for _, c := range calB {
		if c.Status != "empty" {
			t.Fatalf("b melihat isi: %+v", c)
		}
	}
	if _, err := svc.TaxCalendar(ctx, a, 1999); !errors.Is(err, ErrInvalid) {
		t.Fatalf("tahun kalender: %v", err)
	}
	if _, err := svc.UMKMReport(ctx, a, 1999); !errors.Is(err, ErrInvalid) {
		t.Fatalf("tahun umkm: %v", err)
	}
	if _, err := svc.TaxCompliance(ctx, a, "2026-13"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("masa kepatuhan: %v", err)
	}
	vk, err := as.LoginEraya(ctx, "http://test", "w27view"+sfx, "w27view"+sfx+"@example.com", "viewer", true)
	must(err)
	viewer, _ := as.ParseAccess(vk.Access)
	viewer.Company = a.Company
	if _, err := svc.TaxCalendar(ctx, viewer, year); !errors.Is(err, company.ErrForbidden) {
		t.Fatalf("viewer bukan anggota: %v", err)
	}
}

func atoiMonth(period string) int {
	var m int
	for _, c := range period[5:] {
		m = m*10 + int(c-'0')
	}
	return m
}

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

// W28: daftar periksa kesiapan unggah Coretax (uji unggah nyata ada di dokumen manual).
func TestW28Preflight(t *testing.T) {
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
	tk, err := as.LoginEraya(ctx, "http://test", "w28"+sfx, "w28"+sfx+"@example.com", "W28", true)
	must(err)
	cl, _ := as.ParseAccess(tk.Access)
	npwp := "1234567890123456"
	_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W28", NPWP: &npwp, IsPKP: true})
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

	inv, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 1000_00}}})
	must(err)
	nsfp := "01" + "00" + day("05")[2:4] + "00000000801"
	_, err = svc.AddTaxSerials(ctx, a, TaxSerialsInput{Year: atoiYear(day("05")), Numbers: []string{nsfp}})
	must(err)
	serials, err := svc.TaxSerials(ctx, a, 0, "", &Page{})
	must(err)
	docID, err := svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: inv, BuyerName: "Pelanggan", BuyerNPWP: &buyerNPWP})
	must(err)
	must(svc.IssueTaxOut(ctx, a, docID, serials[0].ID))

	bill, err := svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 100_00}}})
	must(err)
	_, err = svc.CreateTaxIn(ctx, a, TaxInInput{BillID: bill, NSFP: "01" + "00" + day("05")[2:4] + "00000000802"})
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
	_, err = svc.CreateTaxDeposit(ctx, a, DepositInput{TaxKind: "ppn", Period: period, Amount: 99_00, BillingCode: "123456789012346", NTPN: "ABC1234567890124", PaidDate: day("10")})
	must(err)
	_, _, err = svc.ImportCoretaxResults(ctx, a, "faktur", []CoretaxRow{{Number: nsfp, Status: "accepted"}})
	must(err)
	_, _, err = svc.ImportCoretaxResults(ctx, a, "bupot", []CoretaxRow{{Number: slipNo, Status: "accepted"}})
	must(err)

	pf, err := svc.CoretaxPreflight(ctx, a, period)
	must(err)
	if !pf.Ready || len(pf.Checks) != 5 || pf.Template != CoretaxTemplateVersion {
		t.Fatalf("preflight bersih: %+v", pf)
	}
	keys := map[string]bool{}
	for _, c := range pf.Checks {
		keys[c.Key] = c.OK
		if !c.OK {
			t.Fatalf("periksa gagal: %+v", c)
		}
	}
	for _, k := range []string{"validasi_faktur", "validasi_bupot", "rekap_gl", "setoran_pph", "hasil_ditolak"} {
		if _, ok := keys[k]; !ok {
			t.Fatalf("periksa %s tidak ada: %+v", k, pf.Checks)
		}
	}

	// Hasil Coretax ditolak menggagalkan kesiapan.
	_, _, err = svc.ImportCoretaxResults(ctx, a, "bupot", []CoretaxRow{{Number: slipNo, Status: "rejected", Message: "NPWP tidak aktif"}})
	must(err)
	pf, err = svc.CoretaxPreflight(ctx, a, period)
	must(err)
	if pf.Ready {
		t.Fatalf("tetap siap saat ada dokumen ditolak: %+v", pf)
	}
	found := false
	for _, c := range pf.Checks {
		if c.Key == "hasil_ditolak" && !c.OK {
			found = true
		}
	}
	if !found {
		t.Fatalf("periksa hasil_ditolak: %+v", pf.Checks)
	}

	// Setoran PPh lepas → tidak siap.
	if err := svc.UnassignSlip(ctx, a, mustDepositID(t, svc, a, period), slips[0].ID); err != nil {
		t.Fatal(err)
	}
	pf, err = svc.CoretaxPreflight(ctx, a, period)
	must(err)
	if pf.Ready {
		t.Fatalf("tetap siap saat setoran kurang: %+v", pf)
	}

	if _, err := svc.CoretaxPreflight(ctx, a, "2026-13"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("masa salah: %v", err)
	}
}

func mustDepositID(t *testing.T, svc *Service, cl auth.Claims, period string) uuid.UUID {
	t.Helper()
	deps, err := svc.TaxDeposits(context.Background(), cl, period, &Page{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range deps {
		if d.TaxKind == "pph23" {
			return d.ID
		}
	}
	t.Fatal("setoran pph23 tidak ada")
	return uuid.Nil
}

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

// W24: bukti potong dari pembayaran ber-PPh, setoran (kode billing + NTPN), bukti potong masuk.
func TestW24Withholding(t *testing.T) {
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
	mk := func(name string, npwp *string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "w24"+name+sfx, "w24"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W24 " + name, NPWP: npwp, IsPKP: true})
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

	sellerNPWP := "555444333222111"
	sup, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "supplier", Code: "S1", Name: "Pemasok", NPWP: &sellerNPWP})
	must(err)
	custNPWP := "9876543210987654"
	cust, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "customer", Code: "C1", Name: "Pelanggan", NPWP: &custNPWP})
	must(err)

	bill, err := svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("14"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 100_00}}})
	must(err)
	pay, err := svc.CreatePayment(ctx, a, PaymentInput{Kind: "payment", Date: day("15"), SupplierID: &sup, CashAccountID: kas, Amount: 111_00,
		PPHCode: "PPH23_JASA", PPHBase: 100_00, Allocations: []AllocInput{{InvoiceID: bill, Amount: 111_00}}})
	must(err)
	period := day("15")[:7]

	// --- bukti potong dari pembayaran
	pend, err := svc.PaymentsWithholding(ctx, a, period, &Page{})
	must(err)
	if len(pend) != 1 || pend[0].PaymentID != pay || pend[0].PPHAmount != 2_00 {
		t.Fatalf("pembayaran ber-PPh: %+v", pend)
	}
	num, err := svc.CreateWithholdingSlip(ctx, a, pay)
	must(err)
	if num == "" {
		t.Fatal("nomor bukti potong kosong")
	}
	slips, err := svc.WithholdingSlips(ctx, a, period, &Page{})
	must(err)
	if len(slips) != 1 || slips[0].Kind != "bppu" || slips[0].DPP != 100_00 || slips[0].PPHAmount != 2_00 ||
		slips[0].Number != num || slips[0].PartnerNPWP != "0"+sellerNPWP || slips[0].Period != period {
		t.Fatalf("bukti potong: %+v", slips)
	}
	_, err = svc.CreateWithholdingSlip(ctx, a, pay)
	is(err, ErrSlipExists, "bukti potong ganda")

	// Generate per masa: hanya pembayaran yang belum punya slip.
	bill2, err := svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("16"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 200_00}}})
	must(err)
	_, err = svc.CreatePayment(ctx, a, PaymentInput{Kind: "payment", Date: day("16"), SupplierID: &sup, CashAccountID: kas, Amount: 222_00,
		PPHCode: "PPH23_JASA", PPHBase: 200_00, Allocations: []AllocInput{{InvoiceID: bill2, Amount: 222_00}}})
	must(err)
	n, err := svc.GenerateWithholdingSlips(ctx, a, period)
	must(err)
	if n != 1 {
		t.Fatalf("generate: %d", n)
	}
	n, err = svc.GenerateWithholdingSlips(ctx, a, period)
	must(err)
	if n != 0 {
		t.Fatalf("generate ulang: %d", n)
	}

	// --- setoran: kode billing 15 digit + NTPN 16 karakter
	bad := DepositInput{TaxKind: "pph23", Period: period, Amount: 4_00, BillingCode: "12345678901234", NTPN: "1234567890123456", PaidDate: day("20")}
	_, err = svc.CreateTaxDeposit(ctx, a, bad)
	is(err, ErrInvalid, "kode billing 14 digit")
	dep := DepositInput{TaxKind: "pph23", Period: period, Amount: 6_00, BillingCode: "123456789012345", NTPN: "abc1234567890123", PaidDate: day("20")}
	_, err = svc.CreateTaxDeposit(ctx, a, dep)
	must(err)
	deps, err := svc.TaxDeposits(ctx, a, period, &Page{})
	must(err)
	if len(deps) != 1 || deps[0].NTPN != "ABC1234567890123" || deps[0].Amount != 6_00 {
		t.Fatalf("setoran: %+v", deps)
	}
	_, err = svc.CreateTaxDeposit(ctx, a, dep)
	is(err, ErrDepositExists, "NTPN ganda")

	sum, err := svc.WithholdingSummary(ctx, a, period)
	must(err)
	if sum.Slips != 2 || sum.Withheld != 6_00 || sum.Deposited != 6_00 || sum.Diff != 0 {
		t.Fatalf("ringkasan: %+v", sum)
	}

	// --- bukti potong masuk dari pelanggan
	in := WithholdingInInput{PartnerID: &cust, Number: "BP-EXT-001", Kind: "bppu", Date: day("18"), DPP: 500_00, PPHAmount: 10_00, PPHCode: "PPH23_JASA"}
	idIn, err := svc.CreateWithholdingIn(ctx, a, in)
	must(err)
	ins, err := svc.WithholdingIns(ctx, a, period, &Page{})
	must(err)
	if len(ins) != 1 || ins[0].ID != idIn || ins[0].PartnerName != "Pelanggan" || ins[0].Period != period {
		t.Fatalf("bukti potong masuk: %+v", ins)
	}
	_, err = svc.CreateWithholdingIn(ctx, a, in)
	is(err, ErrWithholdingInDupl, "nomor bukti potong masuk ganda")
	badIn := in
	badIn.Number = "BP-EXT-002"
	badIn.PPHAmount = 600_00
	_, err = svc.CreateWithholdingIn(ctx, a, badIn)
	is(err, ErrInvalid, "PPh lebih besar dari DPP")
	badIn = in
	badIn.Number = "BP-EXT-003"
	badIn.Kind = "lain"
	_, err = svc.CreateWithholdingIn(ctx, a, badIn)
	is(err, ErrInvalid, "jenis bukti potong tak dikenal")

	// --- RLS dua perusahaan
	if l, err := svc.WithholdingSlips(ctx, b, "", &Page{}); err != nil || len(l) != 0 {
		t.Fatalf("b melihat slip a: %d %v", len(l), err)
	}
	if l, err := svc.TaxDeposits(ctx, b, "", &Page{}); err != nil || len(l) != 0 {
		t.Fatalf("b melihat setoran a: %d %v", len(l), err)
	}
	if l, err := svc.WithholdingIns(ctx, b, "", &Page{}); err != nil || len(l) != 0 {
		t.Fatalf("b melihat bukti potong masuk a: %d %v", len(l), err)
	}

	// --- izin: pembaca hanya membaca
	vk, err := as.LoginEraya(ctx, "http://test", "w24view"+sfx, "w24view"+sfx+"@example.com", "viewer", true)
	must(err)
	viewer, _ := as.ParseAccess(vk.Access)
	viewer.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id)
			SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'viewer'`, a.Company, viewer.Account)
		return err
	}))
	if _, err := svc.WithholdingSlips(ctx, viewer, "", &Page{}); err != nil {
		t.Fatalf("viewer baca slip: %v", err)
	}
	if _, err := svc.TaxDeposits(ctx, viewer, "", &Page{}); err != nil {
		t.Fatalf("viewer baca setoran: %v", err)
	}
	_, err = svc.CreateWithholdingSlip(ctx, viewer, pay)
	is(err, company.ErrForbidden, "viewer membuat slip")
	_, err = svc.CreateTaxDeposit(ctx, viewer, dep)
	is(err, company.ErrForbidden, "viewer membuat setoran")
	_, err = svc.CreateWithholdingIn(ctx, viewer, in)
	is(err, company.ErrForbidden, "viewer membuat bukti potong masuk")
}

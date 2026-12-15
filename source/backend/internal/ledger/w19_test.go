package ledger

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
	"siak/internal/fx"
)

// W19: dokumen valas menyimpan kurs, nilai valas, dan selisih kurs terealisasi saat pelunasan.
// Buku besar tetap IDR: saldo piutang/hutang nol setelah lunas, selisih masuk akun laba/rugi kurs.
func TestW19FX(t *testing.T) {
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
	fsvc := fx.New(pool, cs, nil)
	sfx := time.Now().Format("150405.000000")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	eq := func(got, want Money, msg string) {
		t.Helper()
		if got != want {
			t.Fatalf("%s: got %s want %s", msg, got, want)
		}
	}
	tk, err := as.LoginEraya(ctx, "http://test", "w19"+sfx, "w19"+sfx+"@example.com", "W19", true)
	must(err)
	cl, _ := as.ParseAccess(tk.Access)
	_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W19 " + sfx})
	must(err)
	a, _ := as.ParseAccess(access)
	must(svc.ApplyTemplate(ctx, a, "jasa"))
	accts, err := svc.Accounts(ctx, a)
	must(err)
	code := map[string]uuid.UUID{}
	for _, x := range accts {
		code[x.Code] = x.ID
	}
	ar, rev, adv := code["1201"], code["4101"], code["2302"]
	gain, loss := code["4202"], code["5302"]
	ap, exp, cash, padv := code["2101"], code["5204"], code["1101"], code["1502"]
	must(svc.SaveSalesSettings(ctx, a, SalesSettings{AR: &ar, Revenue: &rev, Advance: &adv, TermDays: 30}))
	must(svc.SavePurchaseSettings(ctx, a, PurchaseSettings{AP: &ap, Expense: &exp, Cash: &cash, Advance: &padv, TermDays: 30}))
	must(fsvc.SaveSettings(ctx, a, fx.Settings{Gain: &gain, Loss: &loss, Auto: true}))

	ps, err := svc.Periods(ctx, a)
	must(err)
	day := func(d string) string { return ps[0].Start[:8] + d }

	must(fsvc.EnableCurrencyByCode(ctx, a, "USD"))
	must(fsvc.PutManualRate(ctx, a, "USD", day("10"), "15000", "uji W19", false))

	cust, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "customer", Code: "C1", Name: "Pelanggan USD"})
	must(err)
	sup, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "supplier", Code: "S1", Name: "Pemasok USD"})
	must(err)

	// Faktur US$100 (15.000) = Rp1.500.000; kurs tersalin ke dokumen.
	invID, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("10"), Currency: "USD",
		Lines: []SalesLineIn{{Description: "Jasa ekspor", Qty: 1, Price: 150_000_000}}})
	must(err)
	inv, err := svc.Invoice(ctx, a, invID)
	must(err)
	eq(inv.Total, 150_000_000, "total IDR")
	if inv.Currency != "USD" || inv.TotalForeign != 100_00 || inv.FXRate == "" {
		t.Fatalf("valas faktur: %+v", inv)
	}
	eq(inv.Outstanding, 150_000_000, "sisa piutang")

	// Pelunasan US$100 pada kurs 15.500 → kas Rp1.550.000; utang piutang dilunasi pada kurs faktur.
	_, err = svc.CreateReceipt(ctx, a, ReceiptInput{Kind: "payment", Date: day("12"), CustomerID: &cust,
		CashAccountID: cash, Currency: "USD", FXRate: "15500", AmountForeign: 100_00, FXNote: "kurs bank",
		Allocations: []AllocInput{{InvoiceID: invID, AmountForeign: 100_00}}})
	must(err)
	var arBal, diff Money
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(((l.debit-l.credit)*100)::bigint),0) FROM journal_lines l JOIN journals j ON j.id=l.journal_id WHERE l.account_id=$1 AND j.status='posted'`, ar).Scan(&arBal); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT (fx_diff*100)::bigint FROM sales_allocations WHERE invoice_id=$1`, invID).Scan(&diff)
	}))
	eq(arBal, 0, "piutang setelah lunas")
	eq(diff, 5_000_000, "selisih kurs terealisasi faktur") // (15.500−15.000) × US$100

	// Tagihan US$200 (15.000) = Rp3.000.000, dibayar pada kurs 15.200 → selisih Rp40.000.
	billID, err := svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("10"), Currency: "USD",
		Lines: []SalesLineIn{{Description: "Impor bahan", Qty: 1, Price: 300_000_000}}})
	must(err)
	bill, err := svc.Bill(ctx, a, billID)
	must(err)
	if bill.Currency != "USD" || bill.TotalForeign != 200_00 {
		t.Fatalf("valas tagihan: %+v", bill)
	}
	_, err = svc.CreatePayment(ctx, a, PaymentInput{Kind: "payment", Date: day("13"), SupplierID: &sup,
		CashAccountID: cash, Currency: "USD", FXRate: "15200", AmountForeign: 200_00,
		Allocations: []AllocInput{{InvoiceID: billID, AmountForeign: 200_00}}})
	must(err)
	var apBal, pdiff Money
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(((l.debit-l.credit)*100)::bigint),0) FROM journal_lines l JOIN journals j ON j.id=l.journal_id WHERE l.account_id=$1 AND j.status='posted'`, ap).Scan(&apBal); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT (fx_diff*100)::bigint FROM purchase_allocations WHERE bill_id=$1`, billID).Scan(&pdiff)
	}))
	eq(apBal, 0, "hutang setelah lunas")
	eq(pdiff, 4_000_000, "selisih kurs terealisasi tagihan")

	// Mata uang yang belum diaktifkan ditolak.
	_, err = svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("10"), Currency: "EUR",
		Lines: []SalesLineIn{{Description: "X", Qty: 1, Price: 100}}})
	if err != ErrFXCurrency {
		t.Fatalf("EUR belum aktif: %v", err)
	}
	// Faktur valas tanpa kurs (mata uang aktif, tabel kosong) menolak dengan kode yang jelas.
	must(fsvc.EnableCurrencyByCode(ctx, a, "SGD"))
	_, err = svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("10"), Currency: "SGD",
		Lines: []SalesLineIn{{Description: "X", Qty: 1, Price: 100}}})
	if err != ErrRateMissing {
		t.Fatalf("kurs hilang: %v", err)
	}
}

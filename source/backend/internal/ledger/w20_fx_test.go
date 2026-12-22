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

// W20: saldo valas per mata uang (FR-FX-09) dan revaluasi akhir periode + jurnal balik (FR-FX-08).
func TestW20FX(t *testing.T) {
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
	mk := func(name string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "w20fx"+name+sfx, "w20fx"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W20 FX " + name})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	a := mk("a")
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

	ar, rev, tax, adv := code["1201"], code["4101"], code["2201"], code["2302"]
	must(svc.SaveSalesSettings(ctx, a, SalesSettings{AR: &ar, Revenue: &rev, Tax: &tax, Advance: &adv, TermDays: 30}))
	gain, loss := code["4201"], code["5301"]
	// Pengaturan kurs & data kurs diisi langsung: modul fx punya uji sendiri.
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO fx_settings (company_id, gain_account_id, loss_account_id) VALUES ($1,$2,$3)`, a.Company, gain, loss); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO currencies (company_id, code, name, symbol, decimals, active)
			VALUES ($1,'USD','Dolar Amerika Serikat','$',2,true)`, a.Company); err != nil {
			return err
		}
		for _, r := range []struct{ date, rate string }{{day("05"), "15000"}, {day("31"), "16000"}} {
			if _, err := tx.Exec(ctx, `INSERT INTO fx_rates (code, rate_date, rate, source, note, created_by)
				VALUES ('USD',$1,$2::numeric,'manual','', $3)`, r.date, r.rate, a.Account); err != nil {
				return err
			}
		}
		return nil
	}))

	cust, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "customer", Code: "C1", Name: "Pelanggan"})
	must(err)
	// US$100 pada kurs 15.000 = Rp1.500.000,00; kurs akhir bulan 16.000.
	inv, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("05"), Currency: "USD", FXRate: "15000",
		Lines: []SalesLineIn{{Description: "Jasa valas", Qty: 1, Price: 1_500_000_00}}})
	must(err)
	if got, _ := svc.Invoice(ctx, a, inv); got.Total != 1_500_000_00 || got.TotalForeign != 100_00 || got.Currency != "USD" {
		t.Fatalf("faktur valas: %+v", got)
	}

	// Kas/bank valas: US$100 diterima pada kurs 15.000.
	usdCash, err := svc.CreateAccount(ctx, a, AccountInput{Code: "1103", Name: "Kas USD", Class: "asset", IsCashBank: true, Currency: "USD"})
	must(err)
	_, err = svc.Receipt(ctx, a, BankEntryInput{Date: day("10"), CashAccountID: usdCash, AccountID: rev, Currency: "USD", AmountForeign: 100_00, FXRate: "15000"})
	must(err)
	cash, err := svc.CashAccounts(ctx, a)
	must(err)
	var usdBal Money
	for _, c := range cash {
		if c.ID == usdCash {
			usdBal = c.Balance
			if c.Currency != "USD" {
				t.Fatalf("mata uang akun kas: %+v", c)
			}
		}
	}
	eq(usdBal, 1_500_000_00, "saldo kas valas (rupiah)")

	bal, err := svc.FXBalances(ctx, a, day("31"), false)
	must(err)
	if len(bal.Rows) != 1 || bal.Rows[0].Currency != "USD" || bal.Rows[0].Receivable != 100_00 || bal.Rows[0].ReceivableIDR != 1_500_000_00 || bal.Rows[0].OverdueIDR != 0 {
		t.Fatalf("saldo valas: %+v", bal)
	}
	eq(bal.TotalReceivableIDR, 1_500_000_00, "total piutang valas")
	if len(bal.Cash) != 1 || bal.Cash[0].AccountID != usdCash || bal.Cash[0].Foreign != 100_00 || bal.Cash[0].IDR != 1_500_000_00 {
		t.Fatalf("saldo kas valas: %+v", bal.Cash)
	}
	eq(bal.TotalCashIDR, 1_500_000_00, "total kas valas")

	// Kurs terbaru: nilai rupiah ikut kurs 16.000, jurnal tidak bertambah.
	live, err := svc.FXBalances(ctx, a, day("31"), true)
	must(err)
	eq(live.TotalReceivableIDR, 1_600_000_00, "piutang kurs terbaru")
	eq(live.TotalCashIDR, 1_600_000_00, "kas kurs terbaru")
	if len(live.Rates) != 1 || live.Rates[0].RateDate != day("31") {
		t.Fatalf("kurs yang dipakai: %+v", live.Rates)
	}
	bal, err = svc.FXBalances(ctx, a, day("31"), false)
	must(err)
	eq(bal.TotalCashIDR, 1_500_000_00, "nilai buku tidak berubah")

	rv, err := svc.RevalueFX(ctx, a, day("31"))
	must(err)
	if rv.JournalNumber == "" || rv.ReversalNumber == "" || rv.ReversalDate != ps[0].Start[:5]+"02-01" {
		t.Fatalf("jurnal revaluasi: %+v", rv)
	}
	eq(rv.TotalDiff, 200_000_00, "selisih revaluasi (piutang + kas)")
	var arRow, cashRow *RevalueRow
	for i := range rv.Rows {
		switch rv.Rows[i].Side {
		case "receivable":
			arRow = &rv.Rows[i]
		case "cash":
			cashRow = &rv.Rows[i]
		}
	}
	if arRow == nil || arRow.Booked != 1_500_000_00 || arRow.Closing != 1_600_000_00 || arRow.Diff != 100_000_00 {
		t.Fatalf("baris piutang revaluasi: %+v", rv.Rows)
	}
	if cashRow == nil || cashRow.Foreign != 100_00 || cashRow.Booked != 1_500_000_00 || cashRow.Closing != 1_600_000_00 || cashRow.Diff != 100_000_00 {
		t.Fatalf("baris kas revaluasi: %+v", rv.Rows)
	}
	// Kedua jurnal posted, seimbang, dan saling menutup: efek bersih nol setelah jurnal balik.
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM journals WHERE status='posted' AND number IN ($1,$2)`, rv.JournalNumber, rv.ReversalNumber).Scan(&n); err != nil {
			return err
		}
		if n != 2 {
			t.Fatalf("jurnal posted: %d", n)
		}
		var net Money
		return tx.QueryRow(ctx, `SELECT COALESCE(sum(((l.debit-l.credit)*100)::bigint),0) FROM journal_lines l JOIN journals j ON j.id=l.journal_id
			WHERE l.account_id=$1 AND j.number IN ($2,$3)`, ar, rv.JournalNumber, rv.ReversalNumber).Scan(&net)
	}))
	// Saldo akun piutang kembali seperti semula sesudah jurnal balik.
	var arBal Money
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COALESCE(sum(((l.debit-l.credit)*100)::bigint),0) FROM journal_lines l JOIN journals j ON j.id=l.journal_id WHERE l.account_id=$1 AND j.status='posted'`, ar).Scan(&arBal)
	}))
	eq(arBal, 1_500_000_00, "piutang setelah revaluasi + balik")
	var cashBal Money
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT COALESCE(sum(((l.debit-l.credit)*100)::bigint),0) FROM journal_lines l JOIN journals j ON j.id=l.journal_id WHERE l.account_id=$1 AND j.status='posted'`, usdCash).Scan(&cashBal)
	}))
	eq(cashBal, 1_500_000_00, "kas valas setelah revaluasi + balik")

	// Pelunasan faktur ke rekening valas ikut menambah saldo valas rekening itu, dan ikut direvaluasi.
	_, err = svc.CreateReceipt(ctx, a, ReceiptInput{Kind: "payment", CustomerID: &cust, Date: day("20"), CashAccountID: usdCash, Currency: "USD", FXRate: "15000",
		AmountForeign: 100_00, Allocations: []AllocInput{{InvoiceID: inv, AmountForeign: 100_00}}})
	must(err)
	live, err = svc.FXBalances(ctx, a, day("31"), true)
	must(err)
	if len(live.Rows) != 0 || len(live.Cash) != 1 || live.Cash[0].Foreign != 200_00 {
		t.Fatalf("saldo valas setelah pelunasan: %+v", live)
	}
	eq(live.TotalCashIDR, 3_200_000_00, "kas kurs terbaru setelah pelunasan")

	// Sebelum ada dokumen valas: tidak ada yang dijurnal.
	_, err = svc.RevalueFX(ctx, a, day("01"))
	is(err, ErrNothingToRevalue, "tanpa dokumen valas")
}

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

func TestClosingLinesPure(t *testing.T) {
	rev, exp := uuid.New(), uuid.New()
	re := uuid.New()
	// pendapatan 1.000.000 (kredit), beban 300.000 (debit) -> laba 700.000 ke laba ditahan (kredit)
	bal := map[uuid.UUID]int64{rev: 100_000_000, exp: -30_000_000}
	lines := closingLines(bal, re)
	var d, c Money
	for _, l := range lines {
		d, c = d+l.Debit, c+l.Credit
	}
	if len(lines) != 3 || d != c || d != 100_000_000 {
		t.Fatalf("lines %+v d=%d c=%d", lines, d, c)
	}
	if !closingFresh(bal, lines, map[uuid.UUID]bool{rev: true, exp: true}) {
		t.Fatal("fresh expected")
	}
	bal[rev] += 100 // saldo berubah sesudah draf
	if closingFresh(bal, lines, map[uuid.UUID]bool{rev: true, exp: true}) {
		t.Fatal("stale expected")
	}
	// rugi: retained di sisi debit
	loss := closingLines(map[uuid.UUID]int64{exp: -5_000}, re)
	if loss[len(loss)-1].AccountID != re || loss[len(loss)-1].Debit != 5_000 {
		t.Fatalf("loss %+v", loss)
	}
}

// Jurnal penutup tahun + ekuitas/pemegang saham lewat role aplikasi (RLS berlaku). Di-SKIP tanpa DB uji.
func TestW10ClosingEquity(t *testing.T) {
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
	mk := func(name string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "w10"+name+sfx, "w10"+name+sfx+"@example.com", name, true)
		if err != nil {
			t.Fatal(err)
		}
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W10 " + name})
		if err != nil {
			t.Fatal(err)
		}
		cl, _ = as.ParseAccess(access)
		return cl
	}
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
	a, b := mk("a"), mk("b")
	must(svc.ApplyTemplate(ctx, a, "jasa"))
	must(svc.ApplyTemplate(ctx, b, "jasa"))
	code := func(cl auth.Claims) map[string]Account {
		l, err := svc.Accounts(ctx, cl)
		must(err)
		m := map[string]Account{}
		for _, x := range l {
			m[x.Code] = x
		}
		return m
	}
	ac := code(a)
	ps, err := svc.Periods(ctx, a)
	must(err)
	year, d1 := ps[0].FiscalYear, ps[0].Start
	money := func(r int64) Money { return Money(r * 100) }

	// --- penutup tahun
	_, err = svc.CloseYear(ctx, b, year, nil)
	is(err, ErrClosingNothing, "no balances")
	_, err = svc.Receipt(ctx, a, BankEntryInput{Date: d1, Amount: money(1_000_000), CashAccountID: ac["1101"].ID, AccountID: ac["4101"].ID})
	must(err)
	_, err = svc.Payment(ctx, a, BankEntryInput{Date: d1, Amount: money(300_000), CashAccountID: ac["1101"].ID, AccountID: ac["5201"].ID})
	must(err)
	cid, err := svc.CloseYear(ctx, a, year, nil)
	must(err)
	j, err := svc.GetJournal(ctx, a, cid)
	must(err)
	if j.Kind != "closing" || len(j.Lines) != 3 || j.Total != money(1_000_000) {
		t.Fatalf("closing draft: %+v", j)
	}
	_, err = svc.CloseYear(ctx, a, year, nil)
	if !company.IsUniqueViolation(err) {
		t.Fatalf("second closing draft: %v", err)
	}
	is(svc.UpdateJournal(ctx, a, cid, JournalInput{Date: d1, Lines: j.toInputLines()}), ErrInvalid, "closing not editable")
	// transaksi baru setelah draf -> draf basi, tidak bisa diposting
	_, err = svc.Receipt(ctx, a, BankEntryInput{Date: d1, Amount: money(50_000), CashAccountID: ac["1101"].ID, AccountID: ac["4101"].ID})
	must(err)
	_, err = svc.PostJournal(ctx, a, cid)
	is(err, ErrClosingStale, "stale closing")
	must(svc.DeleteJournal(ctx, a, cid))
	cid, err = svc.CloseYear(ctx, a, year, nil)
	must(err)
	_, err = svc.PostJournal(ctx, a, cid)
	must(err)
	// laba rugi tetap menampilkan laba tahun itu (jurnal penutup dikecualikan); neraca seimbang, laba berjalan nol
	is_, err := svc.IncomeStatement(ctx, a, d1, d1[:4]+"-12-31")
	must(err)
	if is_.NetProfit != money(750_000) {
		t.Fatalf("net profit %v", is_.NetProfit)
	}
	bs, err := svc.BalanceSheet(ctx, a, d1[:4]+"-12-31")
	must(err)
	if !bs.Balanced || bs.CurrentEarnings != 0 || bs.TotalAssets != money(750_000) {
		t.Fatalf("balance sheet: %+v", bs)
	}
	_, err = svc.CloseYear(ctx, a, year, nil)
	if !company.IsUniqueViolation(err) {
		t.Fatalf("closing twice: %v", err)
	}

	// --- ekuitas & pemegang saham
	sh, err := svc.CreateShareholder(ctx, a, ShareholderInput{Name: "Budi", Shares: 600})
	must(err)
	_, err = svc.EquityEntry(ctx, b, EquityEntryInput{Kind: "capital", ShareholderID: sh, Date: d1, Amount: money(1), CashAccountID: code(b)["1101"].ID})
	is(err, ErrNotFound, "other tenant's shareholder")
	e := func(kind string, amt int64) {
		t.Helper()
		_, err := svc.EquityEntry(ctx, a, EquityEntryInput{Kind: kind, ShareholderID: sh, Date: d1, Amount: money(amt), CashAccountID: ac["1101"].ID})
		must(err)
	}
	e("capital", 5_000_000)
	e("draw", 1_000_000)
	e("dividend", 200_000)
	e("loan_in", 2_000_000)
	e("loan_repay", 500_000)
	led, err := svc.EquityLedger(ctx, a, "")
	must(err)
	r := led.Rows[0]
	if len(led.Rows) != 1 || r.PaidIn != money(5_000_000) || r.Draws != money(1_000_000) || r.Dividends != money(200_000) || r.OwnerLoan != money(1_500_000) {
		t.Fatalf("equity ledger: %+v", led.Rows)
	}
	if c := code(a); c["3105"].ID == uuid.Nil || c["2303"].ID == uuid.Nil {
		t.Fatal("default equity accounts missing")
	}
	// jurnal setoran dibalik -> keluar dari sub-ledger
	list, _, err := svc.ListJournals(ctx, a, JournalFilter{Status: "posted", Limit: 100})
	must(err)
	for _, jr := range list {
		if jr.Memo == "Setoran modal" {
			_, err = svc.ReverseJournal(ctx, a, jr.ID, d1)
			must(err)
		}
	}
	led, _ = svc.EquityLedger(ctx, a, "")
	if led.Rows[0].PaidIn != 0 {
		t.Fatalf("reversed capital still counted: %+v", led.Rows[0])
	}
	is(func() error {
		_, e := svc.EquityEntry(ctx, a, EquityEntryInput{Kind: "bogus", ShareholderID: sh, Date: d1, Amount: 1, CashAccountID: ac["1101"].ID})
		return e
	}(), ErrInvalid, "bad kind")
}

func (j Journal) toInputLines() []Line {
	out := make([]Line, len(j.Lines))
	for i, l := range j.Lines {
		out[i] = l.Line
	}
	return out
}

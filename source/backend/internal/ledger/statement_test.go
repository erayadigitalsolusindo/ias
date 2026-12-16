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

// Susunan neraca dan laba rugi: kelompok akun, aset tidak lancar, pinjaman jatuh tempo > 12 bulan, laba usaha.
func TestStatementLayout(t *testing.T) {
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
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	sfx := time.Now().Format("150405.000000")
	tk, err := as.LoginEraya(ctx, "http://test", "stmt"+sfx, "stmt"+sfx+"@example.com", "stmt", true)
	must(err)
	a, _ := as.ParseAccess(tk.Access)
	_, access, err := cs.Create(ctx, a, company.CompanyInput{Name: "PT Susunan"})
	must(err)
	a, _ = as.ParseAccess(access)
	must(svc.ApplyTemplate(ctx, a, "dagang"))
	accts, err := svc.Accounts(ctx, a)
	must(err)
	code := map[string]uuid.UUID{}
	for _, x := range accts {
		code[x.Code] = x.ID
	}
	ps, err := svc.Periods(ctx, a)
	must(err)
	y := ps[0].Start[:4]
	post := func(date string, lines ...Line) {
		t.Helper()
		id, err := svc.CreateJournal(ctx, a, JournalInput{Date: date, Memo: "uji", Lines: lines})
		must(err)
		_, err = svc.PostJournal(ctx, a, id)
		must(err)
	}
	dr := func(c string, m Money) Line { return Line{AccountID: code[c], Debit: m} }
	cr := func(c string, m Money) Line { return Line{AccountID: code[c], Credit: m} }

	post(y+"-01-02", dr("1101", 10_000_00), cr("3101", 10_000_00))
	post(y+"-01-03", dr("1403", 4_000_00), cr("1101", 4_000_00))
	post(y+"-01-31", dr("5205", 100_00), cr("1413", 100_00))
	post(y+"-01-31", dr("1101", 1_000_00), cr("4102", 1_000_00))
	post(y+"-01-31", dr("4104", 50_00), cr("1101", 50_00))
	post(y+"-01-31", dr("5101", 600_00), cr("1101", 600_00))
	post(y+"-01-31", dr("5301", 10_00), cr("1101", 10_00))
	// Pinjaman 24 bulan tanpa bunga, 2.400: cair 15 Jan, satu angsuran (100) dibayar 15 Feb.
	loan, err := svc.CreateLoan(ctx, a, LoanInput{Kind: "bank", Lender: "Bank", Principal: 2_400_00, TermMonths: 24, StartDate: y + "-01-15", Schedule: "flat", CashAccountID: code["1101"]})
	must(err)
	_, err = svc.PayLoan(ctx, a, loan, y+"-02-15", code["1101"])
	must(err)

	inc, err := svc.IncomeStatement(ctx, a, y+"-01-01", y+"-01-31")
	must(err)
	if inc.TotalRevenue != 950_00 || inc.GrossProfit != 350_00 || inc.OperatingProfit != 250_00 || inc.NetProfit != 240_00 {
		t.Fatalf("laba rugi: %+v", inc)
	}
	if r := inc.Revenue[1]; r.Code != "4104" || !r.Contra || r.Amount != -50_00 || r.GroupCode != "4100" {
		t.Fatalf("retur penjualan: %+v", r)
	}

	row := func(s BalanceSection, c string) BalanceRow {
		t.Helper()
		for _, r := range s.Rows {
			if r.Code == c {
				return r
			}
		}
		t.Fatalf("akun %s tidak ada di neraca", c)
		return BalanceRow{}
	}
	// 31 Jan: angsuran yang jatuh tempo sesudah 31 Jan tahun depan = ke-13 s/d 24 → 1.200 jangka panjang.
	bs, err := svc.BalanceSheet(ctx, a, y+"-01-31")
	must(err)
	if !bs.Balanced || bs.NoncurrentAssets != 3_900_00 || bs.TotalLiabilities != 2_400_00 || bs.NoncurrentLiabilities != 1_200_00 {
		t.Fatalf("neraca 31 Jan: %+v", bs)
	}
	if r := row(bs.Assets, "1413"); r.Amount != -100_00 || r.Noncurrent != -100_00 || !r.Contra || r.GroupName != "Aset Tetap" {
		t.Fatalf("akumulasi penyusutan: %+v", r)
	}
	if r := row(bs.Assets, "1101"); r.Noncurrent != 0 || r.GroupCode != "1100" {
		t.Fatalf("kas: %+v", r)
	}
	if r := row(bs.Equity, "3101"); r.GroupCode != "" {
		t.Fatalf("modal langsung di bawah induk: %+v", r)
	}
	// 28 Feb: satu angsuran lunas; yang lewat 12 bulan tinggal ke-14 s/d 24.
	if bs, err = svc.BalanceSheet(ctx, a, y+"-02-28"); err != nil || bs.TotalLiabilities != 2_300_00 || bs.NoncurrentLiabilities != 1_100_00 {
		t.Fatalf("neraca 28 Feb: %+v %v", bs, err)
	}
	// Saldo buku besar lebih kecil daripada jadwal: bagian jangka panjang tidak melebihi saldo.
	loanAcct := ""
	for _, r := range bs.Liabilities.Rows {
		loanAcct = r.Code
	}
	post(y+"-03-01", dr(loanAcct, 2_000_00), cr("1101", 2_000_00))
	if bs, err = svc.BalanceSheet(ctx, a, y+"-03-01"); err != nil || bs.TotalLiabilities != 300_00 || bs.NoncurrentLiabilities != 300_00 || !bs.Balanced {
		t.Fatalf("pelunasan manual: %+v %v", bs, err)
	}

	// --- penanda akun: langsung, lewat induk, dan tidak mengalahkan jadwal pinjaman
	yes, no := true, false
	invest, err := svc.CreateAccount(ctx, a, AccountInput{Code: "1700", Name: "Investasi Jangka Panjang", Class: "asset", Noncurrent: &yes})
	must(err)
	folder, err := svc.CreateAccount(ctx, a, AccountInput{Code: "2500", Name: "Utang Jangka Panjang", Class: "liability", IsGroup: true, Noncurrent: &yes})
	must(err)
	bank, err := svc.CreateAccount(ctx, a, AccountInput{Code: "2501", Name: "Utang Bank", Class: "liability", ParentID: &folder})
	must(err)
	post(y+"-03-02", Line{AccountID: invest, Debit: 700_00}, Line{AccountID: bank, Credit: 700_00})
	if bs, err = svc.BalanceSheet(ctx, a, y+"-03-02"); err != nil || bs.NoncurrentAssets != 4_600_00 || bs.NoncurrentLiabilities != 1_000_00 || !bs.Balanced {
		t.Fatalf("penanda: %+v %v", bs, err)
	}
	// Mengubah akun tanpa mengirim penanda tidak menghapusnya; mengirim false menghapusnya.
	must(svc.UpdateAccount(ctx, a, invest, AccountInput{Code: "1700", Name: "Investasi"}))
	if bs, _ = svc.BalanceSheet(ctx, a, y+"-03-02"); row(bs.Assets, "1700").Noncurrent != 700_00 {
		t.Fatal("penanda hilang saat nama diubah")
	}
	must(svc.UpdateAccount(ctx, a, invest, AccountInput{Code: "1700", Name: "Investasi", Noncurrent: &no}))
	if bs, _ = svc.BalanceSheet(ctx, a, y+"-03-02"); row(bs.Assets, "1700").Noncurrent != 0 {
		t.Fatal("penanda tidak bisa dihapus")
	}
	// Akun pinjaman yang ditandai tetap dibagi menurut jadwal.
	var loanID uuid.UUID
	for _, r := range bs.Liabilities.Rows {
		if r.Code == loanAcct {
			loanID = r.AccountID
		}
	}
	must(svc.UpdateAccount(ctx, a, loanID, AccountInput{Code: loanAcct, Name: "Utang Pembiayaan", Noncurrent: &yes}))
	if bs, err = svc.BalanceSheet(ctx, a, y+"-02-28"); err != nil || bs.NoncurrentLiabilities != 1_100_00 {
		t.Fatalf("jadwal pinjaman dikalahkan penanda: %+v %v", bs, err)
	}
	if _, err := svc.CreateAccount(ctx, a, AccountInput{Code: "3999", Name: "Salah", Class: "equity", Noncurrent: &yes}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("penanda di ekuitas: %v", err)
	}
	if err := svc.UpdateAccount(ctx, a, code["4101"], AccountInput{Code: "4101", Name: "Jasa", Noncurrent: &yes}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("penanda di pendapatan: %v", err)
	}
}

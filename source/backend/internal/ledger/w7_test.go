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

// Laporan W7 (jurnal umum, neraca saldo, buku besar) diuji lewat role aplikasi (RLS berlaku).
// Butuh TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL; di-SKIP bila tidak ada.
func TestW7Reports(t *testing.T) {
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
		tk, err := as.LoginEraya(ctx, "http://test", "w7"+name+sfx, "w7"+name+sfx+"@example.com", name, true)
		if err != nil {
			t.Fatal(err)
		}
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W7 " + name})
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
	must(svc.ApplyTemplate(ctx, a, "dagang"))
	must(svc.ApplyTemplate(ctx, b, "jasa"))
	accts, err := svc.Accounts(ctx, a)
	must(err)
	byCode := map[string]Account{}
	var group Account
	for _, x := range accts {
		byCode[x.Code] = x
		if x.IsGroup && group.ID == uuid.Nil {
			group = x
		}
	}
	kas, pend := byCode["1101"], byCode["4101"]
	if kas.ID == uuid.Nil || pend.ID == uuid.Nil || group.ID == uuid.Nil {
		t.Fatalf("templat tak terduga: kas=%v pend=%v group=%v", kas.ID, pend.ID, group.ID)
	}
	ps, err := svc.Periods(ctx, a)
	must(err)
	day := func(p Period, d int) string {
		return p.Start[:8] + map[bool]string{true: "0", false: ""}[d < 10] + itoa(d)
	}
	lin := func(id uuid.UUID, d, c Money) Line { return Line{AccountID: id, Debit: d, Credit: c} }
	post := func(date string, lines []Line) {
		t.Helper()
		id, err := svc.CreateJournal(ctx, a, JournalInput{Date: date, Memo: "w7", Lines: lines})
		must(err)
		_, err = svc.PostJournal(ctx, a, id)
		must(err)
	}
	jan, feb := ps[0], ps[1]

	// Jan: kas +100 vs pendapatan; Feb: +50. Draf +999 tidak boleh ikut laporan.
	post(day(jan, 5), []Line{lin(kas.ID, 100_00, 0), lin(pend.ID, 0, 100_00)})
	post(day(feb, 5), []Line{lin(kas.ID, 50_00, 0), lin(pend.ID, 0, 50_00)})
	_, err = svc.CreateJournal(ctx, a, JournalInput{Date: day(jan, 10), Lines: []Line{lin(kas.ID, 999_00, 0), lin(pend.ID, 0, 999_00)}})
	must(err)

	// ---- neraca saldo (seluruh rentang) ----
	tb, err := svc.TrialBalance(ctx, a, day(jan, 1), day(feb, 28))
	must(err)
	rowOf := func(code string) (TrialRow, bool) {
		for _, r := range tb.Rows {
			if r.Code == code {
				return r, true
			}
		}
		return TrialRow{}, false
	}
	kr, ok := rowOf("1101")
	if !ok || kr.Opening != 0 || kr.Debit != 150_00 || kr.Credit != 0 || kr.Closing != 150_00 {
		t.Fatalf("baris kas salah: %+v ok=%v", kr, ok)
	}
	pr, ok := rowOf("4101")
	if !ok || pr.Opening != 0 || pr.Debit != 0 || pr.Credit != 150_00 || pr.Closing != -150_00 {
		t.Fatalf("baris pendapatan salah: %+v ok=%v", pr, ok)
	}
	if !tb.Balanced || tb.TotalDebit != tb.TotalCredit || tb.TotalClosing != 0 {
		t.Fatalf("neraca saldo tidak seimbang: %+v", tb)
	}

	// ---- neraca saldo (Feb saja: saldo awal dari Januari) ----
	tb2, err := svc.TrialBalance(ctx, a, day(feb, 1), day(feb, 28))
	must(err)
	for _, r := range tb2.Rows {
		switch r.Code {
		case "1101":
			if r.Opening != 100_00 || r.Debit != 50_00 || r.Closing != 150_00 {
				t.Fatalf("kas Feb: %+v", r)
			}
		case "4101":
			if r.Opening != -100_00 || r.Credit != 50_00 || r.Closing != -150_00 {
				t.Fatalf("pendapatan Feb: %+v", r)
			}
		}
	}
	if !tb2.Balanced || tb2.TotalOpening != 0 {
		t.Fatalf("neraca saldo Feb: %+v", tb2)
	}

	// ---- buku besar ----
	lg, err := svc.GeneralLedger(ctx, a, kas.ID, day(jan, 1), day(feb, 28), "")
	must(err)
	if lg.Account.Code != "1101" || lg.Opening != 0 || len(lg.Rows) != 2 || lg.Closing != 150_00 || lg.NextCursor != "" {
		t.Fatalf("buku besar: %+v", lg)
	}
	if lg.Rows[0].Balance != 100_00 || lg.Rows[1].Balance != 150_00 || lg.Rows[0].Memo != "w7" || lg.Rows[0].Number == "" {
		t.Fatalf("baris buku besar: %+v", lg.Rows)
	}
	if c := lg.Rows[0].Contra; len(c) != 1 || c[0] != pend.Code+" "+pend.Name || lg.Rows[0].JournalID == uuid.Nil || lg.TotalDebit != 150_00 || lg.TotalCredit != 0 {
		t.Fatalf("akun lawan / total buku besar: %+v", lg)
	}
	lg2, err := svc.GeneralLedger(ctx, a, kas.ID, day(feb, 1), day(feb, 28), "")
	must(err)
	if lg2.Opening != 100_00 || len(lg2.Rows) != 1 || lg2.Rows[0].Balance != 150_00 || lg2.Closing != 150_00 {
		t.Fatalf("buku besar Feb: %+v", lg2)
	}
	// akun grup, tenant lain, dan rentang terbalik ditolak
	_, err = svc.GeneralLedger(ctx, a, group.ID, day(jan, 1), day(feb, 28), "")
	is(err, ErrInvalid, "buku besar akun grup")
	_, err = svc.GeneralLedger(ctx, b, kas.ID, day(jan, 1), day(feb, 28), "")
	is(err, ErrNotFound, "buku besar akun tenant lain")
	_, err = svc.GeneralLedger(ctx, a, kas.ID, day(feb, 28), day(jan, 1), "")
	is(err, ErrInvalid, "rentang terbalik")
	_, err = svc.TrialBalance(ctx, a, "", "")
	is(err, ErrInvalid, "rentang kosong")

	// ---- jurnal umum ----
	js, next, err := svc.JournalReport(ctx, a, day(jan, 1), day(feb, 28), "")
	must(err)
	if len(js) != 2 || next != "" || js[0].Date != day(jan, 5) || js[1].Date != day(feb, 5) {
		t.Fatalf("laporan jurnal: %d %q %+v", len(js), next, js)
	}
	if js[0].Total != 100_00 || len(js[0].Lines) != 2 || js[0].Lines[0].AccountCode != "1101" || js[0].Lines[0].Debit != 100_00 {
		t.Fatalf("baris laporan jurnal: %+v", js[0])
	}
	if jsB, _, err := svc.JournalReport(ctx, b, day(jan, 1), day(feb, 28), ""); err != nil || len(jsB) != 0 {
		t.Fatalf("tenant B melihat jurnal A: %d %v", len(jsB), err)
	}

	// ---- paginasi buku besar: 1 jurnal dengan 100 baris debit ----
	var lines []Line
	for i := 0; i < 100; i++ {
		lines = append(lines, lin(kas.ID, 1_00, 0))
	}
	lines = append(lines, lin(pend.ID, 0, 100_00))
	post(day(jan, 20), lines)
	p1, err := svc.GeneralLedger(ctx, a, kas.ID, day(jan, 1), day(feb, 28), "")
	must(err)
	if len(p1.Rows) != 100 || p1.NextCursor == "" {
		t.Fatalf("halaman 1: %d baris, cursor %q", len(p1.Rows), p1.NextCursor)
	}
	p2, err := svc.GeneralLedger(ctx, a, kas.ID, day(jan, 1), day(feb, 28), p1.NextCursor)
	must(err)
	if len(p2.Rows) != 2 || p2.NextCursor != "" {
		t.Fatalf("halaman 2: %d baris, cursor %q", len(p2.Rows), p2.NextCursor)
	}
	if last := p2.Rows[len(p2.Rows)-1].Balance; last != p1.Closing || last != 250_00 {
		t.Fatalf("saldo akhir buku besar %v, closing %v", last, p1.Closing)
	}

	// ---- paginasi laporan jurnal: total 54 jurnal (3 dasar + 51) ----
	for i := 0; i < 51; i++ {
		post(day(jan, 15), []Line{lin(kas.ID, 1_00, 0), lin(pend.ID, 0, 1_00)})
	}
	all, next, err := svc.JournalReport(ctx, a, day(jan, 1), day(feb, 28), "")
	must(err)
	if len(all) != 50 || next == "" {
		t.Fatalf("laporan jurnal halaman 1: %d, next %q", len(all), next)
	}
	rest, next2, err := svc.JournalReport(ctx, a, day(jan, 1), day(feb, 28), next)
	must(err)
	if len(rest) != 4 || next2 != "" {
		t.Fatalf("laporan jurnal halaman 2: %d, next %q", len(rest), next2)
	}
	if all[49].ID == rest[0].ID {
		t.Fatal("halaman berulang")
	}

	// ---- laba rugi: pendapatan, HPP, beban, laba bersih ----
	var beban, hpp Account
	for _, x := range accts {
		if x.IsGroup {
			continue
		}
		if x.Class == "expense" && x.PlSection != nil && *x.PlSection == "opex" && beban.ID == uuid.Nil {
			beban = x
		}
		if x.PlSection != nil && *x.PlSection == "cogs" && hpp.ID == uuid.Nil {
			hpp = x
		}
	}
	if beban.ID == uuid.Nil || hpp.ID == uuid.Nil {
		t.Fatalf("templat dagang tanpa akun beban/HPP: %v %v", beban.ID, hpp.ID)
	}
	post(day(jan, 25), []Line{lin(hpp.ID, 40_00, 0), lin(kas.ID, 0, 40_00)})
	post(day(jan, 26), []Line{lin(beban.ID, 10_00, 0), lin(kas.ID, 0, 10_00)})
	inc, err := svc.IncomeStatement(ctx, a, day(jan, 1), day(feb, 28))
	must(err)
	// Pendapatan 301 = 150 (Jan+Feb) + 51 jurnal kecil + 100 (jurnal paginasi) buatan blok sebelumnya.
	if inc.TotalRevenue != 301_00 || inc.TotalCogs != 40_00 || inc.GrossProfit != 261_00 || inc.TotalExpense != 10_00 || inc.NetProfit != 251_00 {
		t.Fatalf("laba rugi: %+v", inc)
	}
	if len(inc.Revenue) != 1 || inc.Revenue[0].Code != "4101" || inc.Revenue[0].Amount != 301_00 || len(inc.Cogs) != 1 || len(inc.Expense) != 1 {
		t.Fatalf("baris laba rugi: %+v", inc)
	}
	if incA, _ := svc.IncomeStatement(ctx, a, day(feb, 1), day(feb, 28)); incA.TotalRevenue != 50_00 || incA.TotalCogs != 0 || incA.NetProfit != 50_00 {
		t.Fatalf("laba rugi Feb: %+v", incA)
	}
	if incB, err := svc.IncomeStatement(ctx, b, day(jan, 1), day(feb, 28)); err != nil || incB.NetProfit != 0 || len(incB.Revenue) != 0 {
		t.Fatalf("laba rugi tenant B: %+v %v", incB, err)
	}
	_, err = svc.IncomeStatement(ctx, a, "", "")
	is(err, ErrInvalid, "laba rugi tanpa tanggal")

	// ---- neraca: aset = kewajiban + ekuitas, laba berjalan masuk ekuitas ----
	bs, err := svc.BalanceSheet(ctx, a, day(feb, 28))
	must(err)
	if !bs.Balanced || bs.TotalAssets != bs.TotalLiabilitiesEquity {
		t.Fatalf("neraca tidak seimbang: %+v", bs)
	}
	if bs.CurrentEarnings != inc.NetProfit {
		t.Fatalf("laba berjalan %v != laba bersih %v", bs.CurrentEarnings, inc.NetProfit)
	}
	if bs.TotalEquity != bs.Equity.Total+bs.CurrentEarnings || bs.TotalEquity != bs.TotalLiabilitiesEquity-bs.TotalLiabilities {
		t.Fatalf("total ekuitas: %+v", bs)
	}
	if len(bs.Assets.Rows) == 0 {
		t.Fatalf("neraca tanpa baris aset: %+v", bs)
	}
	bsEarly, err := svc.BalanceSheet(ctx, a, day(jan, 1))
	must(err)
	if !bsEarly.Balanced || bsEarly.TotalAssets != 0 {
		t.Fatalf("neraca 1 Jan harus nol: %+v", bsEarly)
	}
	if bsB, err := svc.BalanceSheet(ctx, b, day(feb, 28)); err != nil || bsB.TotalAssets != 0 || !bsB.Balanced {
		t.Fatalf("neraca tenant B: %+v %v", bsB, err)
	}
	_, err = svc.BalanceSheet(ctx, a, "")
	is(err, ErrInvalid, "neraca tanpa tanggal")

	// ---- arus kas: pengelompokan menurut akun lawan, saldo awal, konsistensi kas akhir ----
	acct := func(code, class string) Account {
		t.Helper()
		x := byCode[code]
		if x.ID == uuid.Nil || x.Class != class || x.IsGroup {
			t.Fatalf("akun %s (%s) tidak ada di templat: %+v", code, class, x)
		}
		return x
	}
	piutang, alat := acct("1201", "asset"), acct("1403", "asset")
	utang, pinjaman, modal := acct("2101", "liability"), acct("2304", "liability"), acct("3101", "equity")
	before, err := svc.CashFlow(ctx, a, day(jan, 1), day(feb, 28))
	must(err)
	post(day(feb, 20), []Line{lin(kas.ID, 200_00, 0), lin(pinjaman.ID, 0, 200_00)})
	post(day(feb, 20), []Line{lin(kas.ID, 70_00, 0), lin(modal.ID, 0, 70_00)})
	post(day(feb, 21), []Line{lin(alat.ID, 50_00, 0), lin(kas.ID, 0, 50_00)})
	post(day(feb, 22), []Line{lin(kas.ID, 40_00, 0), lin(piutang.ID, 0, 40_00)}) // pelanggan melunasi
	post(day(feb, 23), []Line{lin(utang.ID, 15_00, 0), lin(kas.ID, 0, 15_00)})   // bayar pemasok
	// Saldo awal: kas yang dibawa masuk adalah kas awal, bukan arus kas.
	oid, err := svc.SaveOpening(ctx, a, JournalInput{Date: day(jan, 1), Memo: "saldo awal", Lines: []Line{lin(kas.ID, 500_00, 0), lin(alat.ID, 300_00, 0), lin(modal.ID, 0, 800_00)}})
	must(err)
	_, err = svc.PostJournal(ctx, a, oid)
	must(err)
	cf, err := svc.CashFlow(ctx, a, day(jan, 1), day(feb, 28))
	must(err)
	if cf.OpeningCash != 500_00 || before.OpeningCash != 0 {
		t.Fatalf("kas awal: %v", cf.OpeningCash)
	}
	if cf.Operating.Total-before.Operating.Total != 40_00-15_00 {
		t.Fatalf("arus kas operasi: %+v", cf.Operating)
	}
	if cf.Financing.Total != 270_00 || len(cf.Financing.Rows) != 2 || cf.Financing.Rows[0].Code != pinjaman.Code || cf.Financing.Rows[1].Code != modal.Code {
		t.Fatalf("arus kas pendanaan: %+v", cf.Financing)
	}
	if cf.Investing.Total != -50_00 || len(cf.Investing.Rows) != 1 || cf.Investing.Rows[0].Code != alat.Code {
		t.Fatalf("arus kas investasi: %+v", cf.Investing)
	}
	if tb, err := svc.TrialBalance(ctx, a, day(jan, 1), day(feb, 28)); err != nil || tb.Rows[0].Code != "1101" || tb.Rows[0].Closing != cf.ClosingCash {
		t.Fatalf("kas akhir %v tidak sama dengan buku besar: %+v %v", cf.ClosingCash, tb.Rows[0], err)
	}
	if cf.NetChange != cf.Operating.Total+cf.Investing.Total+cf.Financing.Total || cf.ClosingCash != cf.OpeningCash+cf.NetChange {
		t.Fatalf("arus kas tidak konsisten: %+v", cf)
	}
	janCF, err := svc.CashFlow(ctx, a, day(jan, 1), day(jan, 31))
	must(err)
	febCF, err := svc.CashFlow(ctx, a, day(feb, 1), day(feb, 28))
	must(err)
	if febCF.OpeningCash != janCF.ClosingCash {
		t.Fatalf("kas awal Feb %v != kas akhir Jan %v", febCF.OpeningCash, janCF.ClosingCash)
	}
	if cfB, err := svc.CashFlow(ctx, b, day(jan, 1), day(feb, 28)); err != nil || cfB.ClosingCash != 0 || len(cfB.Operating.Rows)+len(cfB.Investing.Rows)+len(cfB.Financing.Rows) != 0 {
		t.Fatalf("arus kas tenant B: %+v %v", cfB, err)
	}
	_, err = svc.CashFlow(ctx, a, "", "")
	is(err, ErrInvalid, "arus kas tanpa tanggal")

	// ---- RLS: laporan tenant B tidak memuat akun A ----
	tbB, err := svc.TrialBalance(ctx, b, day(jan, 1), day(feb, 28))
	must(err)
	for _, r := range tbB.Rows {
		if r.AccountID == kas.ID || r.AccountID == pend.ID {
			t.Fatalf("neraca saldo B memuat akun A: %+v", r)
		}
	}
	if len(tbB.Rows) != 0 || !tbB.Balanced {
		t.Fatalf("tenant B harus kosong dan seimbang: %+v", tbB)
	}

	// ---- izin: hapus reports.view dari semua peran, staf ditolak ----
	stk, err := as.LoginEraya(ctx, "http://test", "w7staff"+sfx, "w7staff"+sfx+"@example.com", "staff", true)
	must(err)
	staffCl, _ := as.ParseAccess(stk.Access)
	staffCl.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'staff'`, a.Company, staffCl.Account)
		return err
	}))
	if _, err := svc.TrialBalance(ctx, staffCl, day(jan, 1), day(feb, 28)); err != nil {
		t.Fatalf("staf (punya reports.view) ditolak: %v", err)
	}
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE company_id = $1 AND (module = 'reports' OR module LIKE 'reports.%')`, a.Company)
		return err
	}))
	_, err = svc.TrialBalance(ctx, staffCl, day(jan, 1), day(feb, 28))
	is(err, company.ErrForbidden, "staf tanpa reports.view")
}

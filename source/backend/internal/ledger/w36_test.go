package ledger

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"siak/internal/company"
)

func TestW36LoanSchedule(t *testing.T) {
	start := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	sum := func(s []LoanInstallment) (p, i Money) {
		for _, x := range s {
			p += x.Principal
			i += x.Interest
		}
		return
	}
	// Anuitas 12 bulan, 12%/th: cicilan tetap, sisa 0, jatuh tempo mengikuti akhir bulan (31 Jan → 28 Feb).
	an := loanSchedule(12_000_000_00, 1200, 12, "annuity", start)
	p, i := sum(an)
	if p != 12_000_000_00 || an[11].Balance != 0 || an[0].Due != "2026-02-28" || an[2].Due != "2026-04-30" {
		t.Fatalf("anuitas: %+v", an[:3])
	}
	if an[0].Interest != 120_000_00 || an[0].Total != an[5].Total || i <= 0 {
		t.Fatalf("cicilan anuitas: %+v %+v", an[0], an[5])
	}
	// Flat 12%/th atas 12.000.000: bunga 120.000 per bulan, pokok 1.000.000 per bulan.
	fl := loanSchedule(12_000_000_00, 1200, 12, "flat", start)
	if fl[0].Interest != 120_000_00 || fl[11].Interest != 120_000_00 || fl[3].Principal != 1_000_000_00 || fl[11].Balance != 0 {
		t.Fatalf("flat: %+v", fl[0])
	}
	// Tanpa bunga, pokok tak habis dibagi: sisa di angsuran terakhir.
	z := loanSchedule(1_000_00, 0, 3, "annuity", start)
	if p, i := sum(z); p != 1_000_00 || i != 0 || z[0].Principal != 333_33 || z[2].Principal != 333_34 {
		t.Fatalf("tanpa bunga: %+v", z)
	}
}

func TestW36(t *testing.T) {
	e := newEnv(t, "w36")
	a, b := e.mk("a"), e.mk("b")
	Y := e.year(a)
	cash, rev := e.acct(a, "1101", "Kas", "asset", true), e.acct(a, "4101", "Pendapatan", "revenue", false)
	exp, oth := e.acct(a, "6101", "Beban", "expense", false), e.acct(a, "8102", "Beban Lain", "other_expense", false)
	eqc := e.acct(a, "3101", "Modal Disetor", "equity", false)
	asset := e.acct(a, "1201", "Aset", "asset", false)

	// --- pusat biaya
	_, err := e.svc.CreateCostCenter(e.ctx, a, CostCenterInput{Code: "x", Name: "X", Kind: "weird"})
	e.is(err, ErrInvalid, "jenis salah")
	ccA, err := e.svc.CreateCostCenter(e.ctx, a, CostCenterInput{Code: "a", Name: "Divisi A", Kind: "profit"})
	e.must(err)
	ccB, err := e.svc.CreateCostCenter(e.ctx, a, CostCenterInput{Code: "B", Name: "Divisi B", Kind: "cost"})
	e.must(err)
	if _, err = e.svc.CreateCostCenter(e.ctx, a, CostCenterInput{Code: "A", Name: "Ganda", Kind: "cost"}); !company.IsUniqueViolation(err) {
		t.Fatalf("kode ganda: %v", err)
	}
	ccOther, err := e.svc.CreateCostCenter(e.ctx, b, CostCenterInput{Code: "A", Name: "Milik b", Kind: "cost"})
	e.must(err)
	ccOff, err := e.svc.CreateCostCenter(e.ctx, a, CostCenterInput{Code: "OFF", Name: "Mati", Kind: "cost"})
	e.must(err)
	off := false
	e.must(e.svc.UpdateCostCenter(e.ctx, a, ccOff, CostCenterInput{Code: "OFF", Name: "Mati", Kind: "cost", Active: &off}))

	post := func(date string, lines []Line) uuid.UUID {
		t.Helper()
		id, err := e.svc.CreateJournal(e.ctx, a, JournalInput{Date: date, Memo: "uji", Lines: lines})
		e.must(err)
		_, err = e.svc.PostJournal(e.ctx, a, id)
		e.must(err)
		return id
	}
	ln := func(acc uuid.UUID, d, c Money, cc *uuid.UUID) Line {
		return Line{AccountID: acc, Debit: d, Credit: c, CostCenterID: cc}
	}
	_, err = e.svc.CreateJournal(e.ctx, a, JournalInput{Date: Y + "-03-01", Lines: []Line{ln(cash, 10_00, 0, nil), ln(rev, 0, 10_00, &ccOther)}})
	e.is(err, ErrInvalid, "pusat biaya perusahaan lain")

	post(Y+"-03-05", []Line{ln(cash, 1000_00, 0, nil), ln(rev, 0, 1000_00, &ccA)})
	j2 := post(Y+"-03-06", []Line{ln(exp, 300_00, 0, &ccA), ln(cash, 0, 300_00, nil)})
	post(Y+"-04-07", []Line{ln(exp, 200_00, 0, &ccB), ln(oth, 50_00, 0, nil), ln(cash, 0, 250_00, nil)})
	e.is(e.svc.DeleteCostCenter(e.ctx, a, ccA), ErrInUse, "hapus pusat terpakai")
	list, err := e.svc.CostCenters(e.ctx, a)
	e.must(err)
	if len(list) != 3 || list[0].Code != "A" || list[2].Active {
		t.Fatalf("daftar: %+v", list)
	}

	// --- laporan kustom
	pnl := []string{"revenue", "cogs", "expense", "other_revenue", "other_expense"}
	cfg := ReportConfig{From: Y + "-01-01", To: Y + "-12-31", Classes: pnl, GroupBy: "cost_center"}
	r, err := e.svc.RunReport(e.ctx, a, cfg)
	e.must(err)
	// "" (tanpa pusat) = beban lain 50; A = +1000 −300 = 700; B = −200.
	got := map[string]Money{}
	for _, x := range r.Rows {
		got[x.Key] = x.Net
	}
	if len(r.Rows) != 3 || got[""] != -50_00 || got["A"] != 700_00 || got["B"] != -200_00 || r.TotalNet != 450_00 {
		t.Fatalf("per pusat: %+v", r)
	}
	cfg.GroupBy, cfg.CostCenterID = "month", &ccA
	if r, err = e.svc.RunReport(e.ctx, a, cfg); err != nil || len(r.Rows) != 1 || r.Rows[0].Key != Y+"-03" || r.Rows[0].Net != 700_00 {
		t.Fatalf("per bulan + filter: %+v %v", r, err)
	}
	cfg.GroupBy, cfg.CostCenterID, cfg.Classes = "class", nil, []string{"expense"}
	if r, err = e.svc.RunReport(e.ctx, a, cfg); err != nil || len(r.Rows) != 1 || r.Rows[0].Key != "expense" || r.Rows[0].Debit != 500_00 {
		t.Fatalf("per kelas: %+v %v", r, err)
	}
	for _, bad := range []ReportConfig{{From: Y + "-01-01", To: Y + "-12-31", GroupBy: "zzz"}, {From: "x", To: Y + "-12-31", GroupBy: "account"},
		{From: Y + "-01-01", To: Y + "-12-31", GroupBy: "account", Classes: []string{"nope"}}, {From: Y + "-01-01", To: Y + "-12-31", GroupBy: "account", Columns: []string{"x"}}} {
		_, err := e.svc.RunReport(e.ctx, a, bad)
		e.is(err, ErrInvalid, "config salah")
	}
	cfg = ReportConfig{From: Y + "-01-01", To: Y + "-12-31", Classes: pnl, GroupBy: "account", Columns: []string{"net"}}
	sid, err := e.svc.SaveReport(e.ctx, a, "Laba per akun", cfg)
	e.must(err)
	saved, err := e.svc.SavedReports(e.ctx, a)
	e.must(err)
	if len(saved) != 1 || saved[0].Name != "Laba per akun" || saved[0].Config.GroupBy != "account" {
		t.Fatalf("tersimpan: %+v", saved)
	}
	// Ganti rentang saat menjalankan: hanya Maret → tanpa beban April.
	if r, err = e.svc.RunSavedReport(e.ctx, a, sid, Y+"-03-01", Y+"-03-31"); err != nil || len(r.Rows) != 2 || r.TotalNet != 700_00 {
		t.Fatalf("jalankan tersimpan: %+v %v", r, err)
	}
	_, err = e.svc.RunSavedReport(e.ctx, b, sid, "", "")
	e.is(err, ErrNotFound, "b menjalankan laporan a")
	e.is(e.svc.DeleteSavedReport(e.ctx, b, sid), ErrNotFound, "b menghapus laporan a")
	e.must(e.svc.DeleteSavedReport(e.ctx, a, sid))

	// --- jurnal balik membawa pusat biaya; efek bersih nol
	rv, err := e.svc.ReverseJournal(e.ctx, a, j2, Y+"-03-20")
	e.must(err)
	_, err = e.svc.PostJournal(e.ctx, a, rv)
	e.must(err)
	cfg = ReportConfig{From: Y + "-01-01", To: Y + "-12-31", Classes: []string{"expense"}, GroupBy: "cost_center"}
	if r, err = e.svc.RunReport(e.ctx, a, cfg); err != nil || len(r.Rows) != 2 || r.Rows[0].Key != "A" || r.Rows[0].Net != 0 {
		t.Fatalf("balik: %+v %v", r, err)
	}

	// --- anggaran
	months := func(v Money) []Money {
		m := make([]Money, 12)
		for i := range m {
			m[i] = v
		}
		return m
	}
	y := mustAtoi(Y)
	e.is(e.svc.SaveBudget(e.ctx, a, y, []BudgetRowIn{{AccountID: asset, Months: months(1)}}), ErrAccountInvalid, "akun neraca")
	e.is(e.svc.SaveBudget(e.ctx, a, y, []BudgetRowIn{{AccountID: exp, Months: months(1)[:11]}}), ErrInvalid, "11 bulan")
	e.is(e.svc.SaveBudget(e.ctx, a, y, []BudgetRowIn{{AccountID: exp, Months: months(-1)}}), ErrInvalid, "negatif")
	e.is(e.svc.SaveBudget(e.ctx, a, y, []BudgetRowIn{{AccountID: exp, Months: months(1)}, {AccountID: exp, Months: months(1)}}), ErrInvalid, "akun ganda")
	e.must(e.svc.SaveBudget(e.ctx, a, y, []BudgetRowIn{{AccountID: rev, Months: months(500_00)}, {AccountID: exp, Months: months(100_00)}}))
	bl, err := e.svc.Budget(e.ctx, a, y)
	e.must(err)
	if len(bl) != 2 || bl[0].Months[11] != 500_00 {
		t.Fatalf("anggaran: %+v", bl)
	}
	// Sampai Maret: pendapatan 1.500 vs 1.000; beban 300 vs 300 (jurnal balik meniadakan) → 0 vs 300 terealisasi.
	bv, err := e.svc.BudgetVariance(e.ctx, a, y, 3)
	e.must(err)
	rows := map[string]BudgetVarianceRow{}
	for _, x := range bv.Rows {
		rows[x.Code] = x
	}
	if rows["4101"].Budget != 1500_00 || rows["4101"].Actual != 1000_00 || rows["4101"].Variance != -500_00 || rows["6101"].Budget != 300_00 || rows["6101"].Actual != 0 ||
		rows["6101"].AnnualBudg != 1200_00 || bv.BudgetProfit != 1200_00 || bv.ActualProfit != 1000_00 {
		t.Fatalf("realisasi: %+v", bv)
	}
	if _, err = e.svc.BudgetVariance(e.ctx, a, y, 13); err == nil {
		t.Fatal("bulan 13 diterima")
	}
	if bb, _ := e.svc.Budget(e.ctx, b, y); len(bb) != 0 {
		t.Fatalf("b melihat anggaran a: %+v", bb)
	}
	e.must(e.svc.SaveBudget(e.ctx, a, y, nil)) // kosongkan

	// --- perubahan ekuitas
	sh, err := e.svc.CreateShareholder(e.ctx, a, ShareholderInput{Name: "Pemilik 1", Shares: 100})
	e.must(err)
	e.must2(e.svc.EquityEntry(e.ctx, a, EquityEntryInput{Kind: "capital", ShareholderID: sh, Date: Y + "-02-01", Amount: 5000_00, CashAccountID: cash}))
	e.must2(e.svc.EquityEntry(e.ctx, a, EquityEntryInput{Kind: "draw", ShareholderID: sh, Date: Y + "-04-01", Amount: 400_00, CashAccountID: cash}))
	_ = eqc
	ec, err := e.svc.EquityChanges(e.ctx, a, Y+"-04-01", Y+"-12-31")
	e.must(err)
	bs, err := e.svc.BalanceSheet(e.ctx, a, Y+"-12-31")
	e.must(err)
	if ec.TotalClosing != bs.TotalEquity || ec.TotalOpening+ec.TotalMovement != ec.TotalClosing {
		t.Fatalf("ekuitas %v ≠ neraca %v (%+v)", ec.TotalClosing, bs.TotalEquity, ec)
	}
	if len(ec.Shareholders) != 1 || ec.Shareholders[0].Opening != 5000_00 || ec.Shareholders[0].Draws != 400_00 || ec.Shareholders[0].Closing != 4600_00 {
		t.Fatalf("pemegang saham: %+v", ec.Shareholders)
	}
	if _, err = e.svc.EquityChanges(e.ctx, a, Y+"-12-31", Y+"-01-01"); err == nil {
		t.Fatal("rentang terbalik diterima")
	}

	// --- pinjaman
	bank, err := e.svc.CreateLoan(e.ctx, a, LoanInput{Kind: "bank", Lender: "Bank Uji", Principal: 1200_00, RateBP: 0, TermMonths: 2, StartDate: Y + "-05-31", Schedule: "annuity", CashAccountID: cash})
	e.must(err)
	_, err = e.svc.CreateLoan(e.ctx, a, LoanInput{Kind: "shareholder", Lender: "x", Principal: 1_00, TermMonths: 1, StartDate: Y + "-05-31", Schedule: "flat", CashAccountID: cash})
	e.is(err, ErrInvalid, "pinjaman pemilik tanpa pemegang saham")
	_, err = e.svc.CreateLoan(e.ctx, a, LoanInput{Kind: "bank", Lender: "x", Principal: 1_00, TermMonths: 1, StartDate: Y + "-05-31", Schedule: "flat", CashAccountID: rev})
	e.is(err, ErrAccountInvalid, "bukan akun kas")
	owner, err := e.svc.CreateLoan(e.ctx, a, LoanInput{Kind: "shareholder", Lender: "Pemilik 1", ShareholderID: &sh, Principal: 1000_00, RateBP: 1200, TermMonths: 10, StartDate: Y + "-06-01", Schedule: "flat", CashAccountID: cash})
	e.must(err)
	loans, err := e.svc.Loans(e.ctx, a)
	e.must(err)
	if len(loans) != 2 || loans[0].Number != "LN/"+Y+"/0001" || loans[0].Outstanding != 1200_00 {
		t.Fatalf("pinjaman: %+v", loans)
	}
	eg, err := e.svc.EquityLedger(e.ctx, a, Y+"-12-31")
	e.must(err)
	if eg.Rows[0].OwnerLoan != 1000_00 {
		t.Fatalf("sub-ledger pemilik: %+v", eg.Rows[0])
	}
	// Angsuran pemilik 1: pokok 100, bunga flat 1000×12%/12 = 10 → kas keluar 110.
	num, err := e.svc.PayLoan(e.ctx, a, owner, Y+"-07-01", cash)
	e.must(err)
	if num == "" {
		t.Fatal("tanpa nomor jurnal")
	}
	eg, _ = e.svc.EquityLedger(e.ctx, a, Y+"-12-31")
	if eg.Rows[0].OwnerLoan != 900_00 {
		t.Fatalf("sub-ledger setelah angsuran: %+v", eg.Rows[0])
	}
	_, err = e.svc.PayLoan(e.ctx, a, owner, Y+"-05-01", cash)
	e.is(err, ErrInvalid, "angsuran sebelum tanggal mulai")
	// Bank 2 angsuran 600; angsuran ke-3 ditolak; pelunasan membuat sisa 0.
	for i := 0; i < 2; i++ {
		_, err = e.svc.PayLoan(e.ctx, a, bank, Y+"-08-01", cash)
		e.must(err)
	}
	_, err = e.svc.PayLoan(e.ctx, a, bank, Y+"-09-01", cash)
	e.is(err, ErrLoanSettled, "angsuran melebihi tenor")
	lo, sch, err := e.svc.LoanSchedule(e.ctx, a, bank)
	e.must(err)
	if lo.Paid != 2 || lo.Outstanding != 0 || sch[1].PaidOn != Y+"-08-01" || sch[0].Due != Y+"-06-30" {
		t.Fatalf("jadwal: %+v %+v", lo, sch)
	}
	_, _, err = e.svc.LoanSchedule(e.ctx, b, bank)
	e.is(err, ErrNotFound, "b membaca pinjaman a")
	_, err = e.svc.PayLoan(e.ctx, b, bank, Y+"-09-01", cash)
	e.is(err, ErrNotFound, "b membayar pinjaman a")
}

func (e *testEnv) must2(_ string, err error) {
	e.t.Helper()
	e.must(err)
}

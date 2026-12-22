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

// closeFlow menjalankan seluruh alur tutup periode: maker mereview dan mengajukan, approver menyetujui.
func closeFlow(ctx context.Context, svc *Service, maker, approver auth.Claims, id uuid.UUID) error {
	for step := 1; step <= lastReview; step++ {
		if step == lastReview {
			if err := reconcileAll(ctx, svc, maker, id); err != nil {
				return err
			}
		}
		if err := svc.ReviewPeriod(ctx, maker, id, step); err != nil {
			return err
		}
	}
	if err := svc.SubmitPeriod(ctx, maker, id); err != nil {
		return err
	}
	return svc.ClosePeriod(ctx, approver, id, CloseInput{})
}

func reconcileAll(ctx context.Context, svc *Service, cl auth.Claims, id uuid.UUID) error {
	ps, err := svc.Periods(ctx, cl)
	if err != nil {
		return err
	}
	banks, err := svc.PeriodBanks(ctx, cl, id)
	if err != nil {
		return err
	}
	for _, p := range ps {
		for _, b := range banks {
			if p.ID != id {
				continue
			}
			if _, err := svc.SaveReconciliation(ctx, cl, ReconInput{AccountID: b.AccountID, AsOf: p.End, StatementBalance: max(b.Book, 0), Note: "uji"}); err != nil {
				return err
			}
		}
	}
	return nil
}

// Alur penuh: urutan langkah, draf, rekonsiliasi, penyesuaian, pengaju ≠ penyetuju, jurnal penutup, buka kembali, dan tutup tahun
// sesudah penutupan bulanan (laba tidak boleh masuk laba ditahan dua kali). Di-SKIP tanpa DB uji.
func TestPeriodCloseFlow(t *testing.T) {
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
	login := func(name string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "pc"+name+sfx, "pc"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		return cl
	}
	_, access, err := cs.Create(ctx, login("owner"), company.CompanyInput{Name: "PT Tutup"})
	must(err)
	a, _ := as.ParseAccess(access)
	must(svc.ApplyTemplate(ctx, a, "jasa"))
	acc := map[string]uuid.UUID{}
	l, err := svc.Accounts(ctx, a)
	must(err)
	for _, x := range l {
		acc[x.Code] = x.ID
	}
	ps, err := svc.Periods(ctx, a)
	must(err)
	jan, feb := ps[0], ps[1]
	journal := func(date, kind, debit, credit string, amt Money, post bool) uuid.UUID {
		t.Helper()
		id, err := svc.CreateJournal(ctx, a, JournalInput{Date: date, Kind: kind, Lines: []Line{{AccountID: acc[debit], Debit: amt}, {AccountID: acc[credit], Credit: amt}}})
		must(err)
		if post {
			_, err = svc.PostJournal(ctx, a, id)
			must(err)
		}
		return id
	}
	check := func(asOf string, retained, current, equity Money, msg string) {
		t.Helper()
		bs, err := svc.BalanceSheet(ctx, a, asOf)
		must(err)
		var got Money
		for _, r := range bs.Equity.Rows {
			if r.Code == "3103" {
				got = r.Amount
			}
			if r.Code == "3104" {
				t.Fatalf("%s: akun laba berjalan tampil terpisah", msg)
			}
		}
		ec, err := svc.EquityChanges(ctx, a, jan.Start, asOf)
		must(err)
		if !bs.Balanced || got != retained || bs.CurrentEarnings != current || bs.TotalEquity != equity || ec.TotalClosing != equity {
			t.Fatalf("%s: ditahan %s berjalan %s ekuitas %s/%s seimbang %v", msg, got, bs.CurrentEarnings, bs.TotalEquity, ec.TotalClosing, bs.Balanced)
		}
	}

	// langkah 1 & 2: draf pendapatan, lalu draf lain
	rev := journal(jan.Start, "", "1101", "4101", 1000_00, false)
	exp := journal(jan.Start, "", "5201", "1101", 300_00, false)
	is(svc.ReviewPeriod(ctx, a, jan.ID, 2), ErrPeriodStep, "melompati langkah")
	is(svc.ReviewPeriod(ctx, a, jan.ID, 1), ErrPeriodDrafts, "draf pendapatan")
	for kind, want := range map[string]uuid.UUID{"revenue_journals": rev, "other_journals": exp} {
		docs, err := svc.PeriodDocs(ctx, a, jan.ID, kind, true, &Page{})
		must(err)
		if len(docs) != 1 || docs[0].JournalID != want || docs[0].JournalNumber != "" {
			t.Fatalf("%s: %+v", kind, docs)
		}
	}
	for _, kind := range []string{"invoices", "receipts", "bills", "payments", "expenses"} {
		_, err := svc.PeriodDocs(ctx, a, jan.ID, kind, false, &Page{Q: "x"})
		must(err)
	}
	_, err = svc.PeriodDocs(ctx, a, jan.ID, "lain", false, &Page{})
	is(err, ErrInvalid, "jenis dokumen asing")
	_, err = svc.PostJournal(ctx, a, rev)
	must(err)
	must(svc.ReviewPeriod(ctx, a, jan.ID, 1))
	is(svc.ReviewPeriod(ctx, a, jan.ID, 2), ErrPeriodDrafts, "draf beban")
	_, err = svc.PostJournal(ctx, a, exp)
	must(err)
	must(svc.ReviewPeriod(ctx, a, jan.ID, 2))

	// langkah 3: tanpa pernyataan, selisih tanpa catatan, lalu selisih dengan catatan
	is(svc.SubmitPeriod(ctx, a, jan.ID), ErrPeriodStep, "ajukan sebelum rekonsiliasi")
	is(svc.ReviewPeriod(ctx, a, jan.ID, 3), ErrPeriodRecon, "belum direkonsiliasi")
	recon := func(bal Money, note string) {
		t.Helper()
		_, err := svc.SaveReconciliation(ctx, a, ReconInput{AccountID: acc["1101"], AsOf: jan.End, StatementBalance: bal, Note: note, Marked: []uuid.UUID{rev, exp}})
		must(err)
	}
	recon(650_00, "")
	is(svc.ReviewPeriod(ctx, a, jan.ID, 3), ErrPeriodRecon, "selisih tanpa penjelasan")
	recon(650_00, "Cek beredar 50")
	must(svc.ReviewPeriod(ctx, a, jan.ID, 3))
	rc, err := svc.Reconciliation(ctx, a, acc["1101"], jan.Start, jan.End)
	must(err)
	if len(rc.Lines) != 2 || rc.MarkedCount != 2 {
		t.Fatalf("baris rekonsiliasi sebulan: %+v", rc)
	}

	// penyesuaian: kolom sendiri di neraca lajur
	journal(jan.End, "adjustment", "5201", "2301", 100_00, true)
	_, err = svc.CreateJournal(ctx, a, JournalInput{Date: jan.End, Kind: "closing"})
	is(err, ErrInvalid, "jenis jurnal dari klien")
	tb, err := svc.TrialBalance(ctx, a, jan.Start, jan.End)
	must(err)
	for _, r := range tb.Rows {
		if r.Code == "5201" && (r.Debit != 400_00 || r.AdjDebit != 100_00 || r.AdjCredit != 0) || r.Code == "4101" && r.AdjCredit != 0 {
			t.Fatalf("neraca lajur: %+v", r)
		}
	}
	check(jan.End, 0, 600_00, 600_00, "sebelum tutup")

	// ajukan → terkunci → kembalikan → ajukan lagi → pengaju tidak boleh menyetujui bila ada penyetuju lain
	is(svc.ClosePeriod(ctx, a, jan.ID, CloseInput{}), ErrConflict, "setujui sebelum diajukan")
	is(svc.SubmitPeriod(ctx, a, feb.ID), ErrPeriodOrder, "ajukan tidak berurutan")
	must(svc.SubmitPeriod(ctx, a, jan.ID))
	_, err = svc.PostJournal(ctx, a, journal(jan.End, "", "1101", "4101", 1_00, false))
	is(err, ErrPeriodClosed, "posting setelah diajukan")
	is(svc.ClosePeriod(ctx, a, jan.ID, CloseInput{}), ErrPeriodDrafts, "draf menyusul setelah diajukan")
	drafts, _, err := svc.ListJournals(ctx, a, JournalFilter{Status: "draft"})
	must(err)
	must(svc.DeleteJournal(ctx, a, drafts[0].ID))
	must(svc.ReopenPeriod(ctx, a, jan.ID, "perbaiki"))
	must(svc.SubmitPeriod(ctx, a, jan.ID)) // langkah review tetap selesai
	boss := login("boss")
	boss.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'admin'`, a.Company, boss.Account)
		return err
	}))
	is(svc.ClosePeriod(ctx, a, jan.ID, CloseInput{}), ErrPeriodSelfApprove, "setujui sendiri")
	eq, err := svc.PeriodEquity(ctx, a, jan.ID)
	must(err)
	if eq.Before != 0 || eq.Profit != 600_00 || eq.Retained == nil || eq.Retained.Code != "3103" {
		t.Fatalf("angka sebelum: %+v", eq)
	}
	must(svc.ClosePeriod(ctx, boss, jan.ID, CloseInput{}))
	check(jan.End, 600_00, 0, 600_00, "sesudah tutup")
	if eq, err = svc.PeriodEquity(ctx, a, jan.ID); err != nil || eq.Before != 0 || eq.Profit != 600_00 {
		t.Fatalf("angka sesudah: %+v %v", eq, err)
	}
	ps, err = svc.Periods(ctx, a)
	must(err)
	if p := ps[0]; p.Status != "closed" || p.ClosingJournalID == nil || p.SubmittedBy == nil || *p.SubmittedBy != "owner" || p.ClosedBy == nil || *p.ClosedBy != "boss" || p.Drafts != 0 || p.Posted != 4 {
		t.Fatalf("jejak: %+v", p)
	}
	_, err = svc.ReverseJournal(ctx, a, *ps[0].ClosingJournalID, feb.Start)
	is(err, ErrPeriodClosed, "membalik jurnal penutup dari menu jurnal")
	pl, err := svc.IncomeStatement(ctx, a, jan.Start, jan.End)
	must(err)
	if pl.NetProfit != 600_00 {
		t.Fatalf("laba rugi ikut berubah: %s", pl.NetProfit)
	}

	// buka kembali membalik jurnal penutup; tutup lagi menghasilkan angka yang sama
	must(svc.ReopenPeriod(ctx, boss, jan.ID, "koreksi"))
	check(jan.End, 0, 600_00, 600_00, "dibuka kembali")
	is(svc.SubmitPeriod(ctx, a, jan.ID), ErrPeriodStep, "review diulang setelah dibuka kembali")
	must(closeFlow(ctx, svc, a, boss, jan.ID))
	check(jan.End, 600_00, 0, 600_00, "ditutup lagi")

	// bulan rugi, lalu jurnal penutup tahun: laba ditahan tidak dihitung dua kali
	journal(feb.Start, "", "5201", "1101", 200_00, true)
	must(closeFlow(ctx, svc, a, boss, feb.ID))
	check(feb.End, 400_00, 0, 400_00, "bulan rugi")
	last := ps[len(ps)-1]
	journal(last.Start, "", "1101", "4101", 50_00, true)
	cid, err := svc.CloseYear(ctx, a, jan.FiscalYear, nil)
	must(err)
	_, err = svc.PostJournal(ctx, a, cid)
	must(err)
	check(last.End, 450_00, 0, 450_00, "tutup tahun")
	for _, p := range ps[2:] {
		must(closeFlow(ctx, svc, a, boss, p.ID))
	}
	check(last.End, 450_00, 0, 450_00, "bulan terakhir setelah tutup tahun")

	// COA impor tanpa akun sistem: harus dipilih, lalu diingat
	_, access, err = cs.Create(ctx, login("impor"), company.CompanyInput{Name: "PT Impor"})
	must(err)
	b, _ := as.ParseAccess(access)
	for code, class := range map[string]string{"1-1": "asset", "3-2": "equity", "3-3": "equity", "4-1": "revenue"} {
		acc[code], err = svc.CreateAccount(ctx, b, AccountInput{Code: code, Name: code, Class: class})
		must(err)
	}
	bp, err := svc.Periods(ctx, b)
	must(err)
	jid, err := svc.CreateJournal(ctx, b, JournalInput{Date: bp[0].Start, Lines: []Line{{AccountID: acc["1-1"], Debit: 7_00}, {AccountID: acc["4-1"], Credit: 7_00}}})
	must(err)
	_, err = svc.PostJournal(ctx, b, jid)
	must(err)
	is(closeFlow(ctx, svc, b, b, bp[0].ID), ErrPeriodAccounts, "akun penutup belum ditentukan")
	ret, cur, asset := acc["3-2"], acc["3-3"], acc["1-1"]
	is(svc.ClosePeriod(ctx, b, bp[0].ID, CloseInput{RetainedAccountID: &ret, CurrentAccountID: &asset}), ErrAccountInvalid, "bukan akun ekuitas")
	must(svc.ClosePeriod(ctx, b, bp[0].ID, CloseInput{RetainedAccountID: &ret, CurrentAccountID: &cur}))
	if eq, err := svc.PeriodEquity(ctx, b, bp[0].ID); err != nil || eq.Profit != 7_00 || eq.Retained == nil || eq.Retained.Code != "3-2" {
		t.Fatalf("akun pilihan: %+v %v", eq, err)
	}
	is(svc.ReviewPeriod(ctx, b, jan.ID, 1), ErrNotFound, "periode perusahaan lain")
}

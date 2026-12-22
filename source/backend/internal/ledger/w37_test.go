package ledger

import "testing"

// W37: dua celah yang tercatat di W34 — jurnal draf aset yang dihapus dari menu Jurnal (dulu galat umum)
// dan penolakan di periode tertutup (dulu tanpa uji).
func TestW37Hardening(t *testing.T) {
	e := newEnv(t, "w37")
	a := e.mk("a")
	Y := e.year(a)
	fa, acc := e.acct(a, "1501", "Peralatan", "asset", false), e.acct(a, "1509", "Akum", "asset", false)
	dep, gl := e.acct(a, "6201", "Beban Penyusutan", "expense", false), e.acct(a, "7101", "Laba/Rugi", "other_revenue", false)
	e.must(e.svc.SaveAssetSettings(e.ctx, a, AssetSettings{Asset: &fa, Accum: &acc, Expense: &dep, GainLoss: &gl}))
	in := AssetInput{Name: "Laptop", AcquiredOn: Y + "-01-10", Cost: 1_200_000_00, LifeMonths: 12, Method: "straight_line"}
	_, err := e.svc.CreateAsset(e.ctx, a, in)
	e.must(err)
	_, err = e.svc.RunDepreciation(e.ctx, a, Y+"-01")
	e.must(err)
	runs, err := e.svc.DepreciationRuns(e.ctx, a)
	e.must(err)
	jid := *runs[0].JournalID

	// Hapus dari menu Jurnal: ditolak sebagai IN_USE (422 berkode), bukan galat server; jurnal tetap utuh.
	e.is(e.svc.DeleteJournal(e.ctx, a, jid), ErrInUse, "hapus jurnal draf milik run penyusutan")
	if rs, _ := e.svc.DepreciationRuns(e.ctx, a); len(rs) != 1 || rs[0].JournalID == nil || rs[0].Total != 100_000_00 {
		t.Fatalf("jurnal rusak setelah penolakan: %+v", rs)
	}

	// Posting lalu tutup Januari: semua operasi yang menyentuh Januari ditolak PERIOD_CLOSED.
	_, err = e.svc.PostJournal(e.ctx, a, jid)
	e.must(err)
	ps, err := e.svc.Periods(e.ctx, a)
	e.must(err)
	ret, cur := e.acct(a, "3201", "Laba Ditahan", "equity", false), e.acct(a, "3202", "Laba Berjalan", "equity", false)
	e.is(closeFlow(e.ctx, e.svc, a, a, ps[0].ID), ErrPeriodAccounts, "COA manual tanpa akun penutup")
	e.must(e.svc.ClosePeriod(e.ctx, a, ps[0].ID, CloseInput{RetainedAccountID: &ret, CurrentAccountID: &cur}))
	second, err := e.svc.CreateAsset(e.ctx, a, AssetInput{Name: "Printer", AcquiredOn: Y + "-01-15", Cost: 600_000_00, LifeMonths: 12, Method: "straight_line"})
	e.must(err)
	_, err = e.svc.RunDepreciation(e.ctx, a, Y+"-01")
	e.is(err, ErrPeriodClosed, "penyusutan di periode tertutup")
	e.is(e.svc.DisposeAsset(e.ctx, a, second, DisposeInput{Date: Y + "-01-20"}), ErrPeriodClosed, "pelepasan di periode tertutup")
	// Aset itu tidak berubah oleh percobaan yang ditolak.
	if l, _ := e.svc.Assets(e.ctx, a, "active"); len(l) != 2 {
		t.Fatalf("aset aktif: %d", len(l))
	}
}

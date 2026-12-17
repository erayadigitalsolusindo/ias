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

// W34: hitungan jadwal penyusutan (murni).
func TestW34Schedule(t *testing.T) {
	sum := func(s []Money) (t Money) {
		for _, v := range s {
			t += v
		}
		return
	}
	sl := deprSchedule(1_000_000_00, 100_000_00, 7, "straight_line", 0)
	if len(sl) != 7 || sum(sl) != 900_000_00 || sl[0] != 12_857_142 || sl[6] != 12_857_148 {
		t.Fatalf("garis lurus: %v", sl)
	}
	// Saldo menurun 50%/tahun: tidak pernah di bawah nilai sisa, bulan terakhir menghabiskan sisa.
	db := deprSchedule(1_200_000_00, 100_000_00, 12, "declining_balance", 5000)
	if len(db) != 12 || sum(db) != 1_100_000_00 || db[0] != 5_000_000 {
		t.Fatalf("saldo menurun: %v", db)
	}
	book := Money(1_200_000_00)
	for i, v := range db {
		if v < 0 {
			t.Fatalf("negatif di %d", i)
		}
		book -= v
		if book < 100_000_00 {
			t.Fatalf("di bawah nilai sisa di %d", i)
		}
	}
	// Tarif tinggi menyentuh nilai sisa lebih awal; sisanya 0.
	hi := deprSchedule(100_00, 90_00, 6, "declining_balance", 10000)
	if sum(hi) != 10_00 {
		t.Fatalf("tarif tinggi: %v", hi)
	}
}

func TestW34Assets(t *testing.T) {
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
	is := func(err, want error, msg string) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Fatalf("%s: got %v, want %v", msg, err, want)
		}
	}
	mk := func(name string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "w34"+name+sfx, "w34"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W34 " + name})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	a, b := mk("a"), mk("b")
	ps, err := svc.Periods(ctx, a)
	must(err)
	Y := ps[0].Start[:4]
	acct := func(code, name, class string, cash bool) uuid.UUID {
		id, err := svc.CreateAccount(ctx, a, legacyAcct(code, name, class, cash))
		must(err)
		return id
	}
	fa, acc := acct("1501", "Peralatan", "asset", false), acct("1509", "Akum. Penyusutan", "asset", false)
	dep, gl := acct("6201", "Beban Penyusutan", "expense", false), acct("7101", "Laba/Rugi Pelepasan", "other_revenue", false)
	cash, exp, ap := acct("1101", "Kas", "asset", true), acct("6104", "Beban Pembelian", "expense", false), acct("2101", "Utang Usaha", "liability", false)

	// --- setelan
	_, err = svc.RunDepreciation(ctx, a, Y+"-03")
	is(err, ErrAssetSettings, "tanpa setelan")
	is(svc.SaveAssetSettings(ctx, a, AssetSettings{Asset: &fa, Accum: &acc, Expense: &fa, GainLoss: &gl}), ErrAccountInvalid, "beban bukan akun beban")
	is(svc.SaveAssetSettings(ctx, a, AssetSettings{Asset: &fa}), ErrInvalid, "setelan tidak lengkap")
	must(svc.SaveAssetSettings(ctx, a, AssetSettings{Asset: &fa, Accum: &acc, Expense: &dep, GainLoss: &gl}))

	// --- aset garis lurus, 7 bulan, mulai Januari
	in := AssetInput{Name: "Laptop", Category: "Peralatan", AcquiredOn: Y + "-01-10", Cost: 1_000_000_00, Salvage: 100_000_00, LifeMonths: 7, Method: "straight_line"}
	bad := in
	bad.Salvage = bad.Cost
	_, err = svc.CreateAsset(ctx, a, bad)
	is(err, ErrInvalid, "nilai sisa >= biaya")
	bad = in
	bad.Method = "declining_balance"
	_, err = svc.CreateAsset(ctx, a, bad)
	is(err, ErrInvalid, "saldo menurun tanpa tarif")
	laptop, err := svc.CreateAsset(ctx, a, in)
	must(err)
	list, err := svc.Assets(ctx, a, "")
	must(err)
	if len(list) != 1 || list[0].Number != "FA/"+Y+"/0001" || list[0].Book != 1_000_000_00 {
		t.Fatalf("daftar: %+v", list)
	}

	// --- penyusutan Jan–Mar
	ps3, err := svc.RunDepreciation(ctx, a, Y+"-03")
	must(err)
	if len(ps3) != 3 {
		t.Fatalf("masa: %v", ps3)
	}
	runs, err := svc.DepreciationRuns(ctx, a)
	must(err)
	if len(runs) != 3 || runs[0].Period != Y+"-03" || runs[0].Total != 12_857_142 || runs[0].JournalID == nil {
		t.Fatalf("runs: %+v", runs)
	}
	assertLines(t, journalLines(t, ctx, pool, a.Company, *runs[0].JournalID), map[uuid.UUID][2]Money{dep: {12_857_142, 0}, acc: {0, 12_857_142}})
	again, err := svc.RunDepreciation(ctx, a, Y+"-03")
	must(err)
	if len(again) != 0 {
		t.Fatalf("ulang menggandakan: %v", again)
	}
	is(svc.UpdateAsset(ctx, a, laptop, in), ErrAssetLocked, "edit setelah disusutkan")
	is(svc.DeleteAsset(ctx, a, laptop), ErrAssetLocked, "hapus setelah disusutkan")
	is(svc.DeleteDepreciationRun(ctx, a, Y+"-01"), ErrAssetRunNotLast, "hapus bukan masa terakhir")

	// Posting Januari mengunci masa itu: aset baru yang butuh baris Januari ditolak.
	_, err = svc.PostJournal(ctx, a, *runs[2].JournalID)
	must(err)
	in2 := in
	in2.Name = "Printer"
	printer, err := svc.CreateAsset(ctx, a, in2)
	must(err)
	_, err = svc.RunDepreciation(ctx, a, Y+"-03")
	is(err, ErrAssetJournalPosted, "tambah baris ke masa terposting")
	must(svc.DeleteAsset(ctx, a, printer))
	// Hapus masa terakhir (draf) lalu hitung ulang → sama.
	must(svc.DeleteDepreciationRun(ctx, a, Y+"-03"))
	if p, err := svc.RunDepreciation(ctx, a, Y+"-03"); err != nil || len(p) != 1 {
		t.Fatalf("hitung ulang: %v %v", p, err)
	}

	// --- laporan
	reg, err := svc.AssetRegister(ctx, a, Y+"-03-31")
	must(err)
	if len(reg.Assets) != 1 || reg.TotalAccum != 38_571_426 || reg.TotalBook != 1_000_000_00-38_571_426 {
		t.Fatalf("daftar aset: %+v", reg)
	}
	sch, err := svc.AssetSchedule(ctx, a, mustAtoi(Y), nil)
	must(err)
	if len(sch) != 7 || !sch[2].Posted || sch[3].Posted || sch[6].BookAfter != 100_000_00 {
		t.Fatalf("jadwal: %+v", sch)
	}

	// --- pelepasan
	d := func(dt string) DisposeInput { return DisposeInput{Date: Y + dt, Proceeds: 500_000_00, AccountID: &cash} }
	is(svc.DisposeAsset(ctx, a, laptop, d("-06-01")), ErrAssetDeprPending, "belum disusutkan sampai bulan sebelumnya")
	is(svc.DisposeAsset(ctx, a, laptop, d("-02-10")), ErrAssetDeprAfter, "sudah ada penyusutan setelah tanggal")
	is(svc.DisposeAsset(ctx, a, laptop, DisposeInput{Date: Y + "-04-15", Proceeds: 1_00}), ErrInvalid, "hasil tanpa akun")
	must(svc.DisposeAsset(ctx, a, laptop, d("-04-15")))
	list, err = svc.Assets(ctx, a, "disposed")
	must(err)
	if len(list) != 1 || list[0].DisposalJournal == nil || list[0].Status != "disposed" {
		t.Fatalf("terlepas: %+v", list)
	}
	// Dr akumulasi 385.714,26 + Dr kas 500.000 + Dr rugi 114.285,74 / Cr aset 1.000.000
	assertLines(t, journalLines(t, ctx, pool, a.Company, *list[0].DisposalJournal), map[uuid.UUID][2]Money{
		fa: {0, 1_000_000_00}, acc: {38_571_426, 0}, cash: {500_000_00, 0}, gl: {11_428_574, 0}})
	is(svc.DeleteAsset(ctx, a, laptop), ErrAssetLocked, "hapus aset terlepas")
	is(svc.DisposeAsset(ctx, a, laptop, d("-04-20")), ErrAssetLocked, "lepas dua kali")
	is(svc.DeleteDepreciationRun(ctx, a, Y+"-03"), ErrAssetLocked, "hapus run milik aset terlepas")
	// Batalkan selama draf; setelah posting terkunci.
	must(svc.UndoDisposal(ctx, a, laptop))
	must(svc.DisposeAsset(ctx, a, laptop, d("-04-15")))
	list, _ = svc.Assets(ctx, a, "disposed")
	_, err = svc.PostJournal(ctx, a, *list[0].DisposalJournal)
	must(err)
	is(svc.UndoDisposal(ctx, a, laptop), ErrAssetJournalPosted, "batal pelepasan terposting")
	// Hasil pelepasan seluruhnya arus kas investasi, termasuk bagian rugi pelepasannya.
	cf, err := svc.CashFlow(ctx, a, Y+"-04-15", Y+"-04-15")
	must(err)
	if cf.Investing.Total != 500_000_00 || cf.Operating.Total != 0 || cf.Financing.Total != 0 {
		t.Fatalf("arus kas pelepasan aset: %+v", cf)
	}
	// Aset terlepas tidak disusutkan lagi.
	if p, err := svc.RunDepreciation(ctx, a, Y+"-07"); err != nil || len(p) != 0 {
		t.Fatalf("aset terlepas disusutkan: %v %v", p, err)
	}

	// --- perolehan dari tagihan (hanya membaca tagihan)
	sup, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "supplier", Code: "S1", Name: "Pemasok"})
	must(err)
	must(svc.SavePurchaseSettings(ctx, a, PurchaseSettings{AP: &ap, Expense: &exp, TermDays: 30}))
	bill, err := svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: Y + "-01-05", Lines: []SalesLineIn{{Description: "Mesin", Qty: 1, Price: 10_000_000_00}}})
	must(err)
	cp, err := svc.AssetBillCap(ctx, a, bill)
	must(err)
	if cp.Capitalizable != 10_000_000_00 {
		t.Fatalf("kapitalisasi: %+v", cp)
	}
	mi := AssetInput{Name: "Mesin A", Cost: 6_000_000_00, LifeMonths: 48, Method: "straight_line"}
	id1, err := svc.AssetFromBill(ctx, a, bill, mi)
	must(err)
	mi2 := mi
	mi2.Name, mi2.Cost = "Mesin B", 5_000_000_00
	_, err = svc.AssetFromBill(ctx, a, bill, mi2)
	is(err, ErrAssetOverCap, "melebihi sisa")
	mi2.Cost = 4_000_000_00
	_, err = svc.AssetFromBill(ctx, a, bill, mi2)
	must(err)
	cp, _ = svc.AssetBillCap(ctx, a, bill)
	if cp.Capitalizable != 0 {
		t.Fatalf("sisa: %+v", cp)
	}
	all, _ := svc.Assets(ctx, a, "active")
	var mesin *Asset
	for i := range all {
		if all[i].ID == id1 {
			mesin = &all[i]
		}
	}
	if mesin == nil || mesin.BillID == nil || *mesin.BillID != bill || mesin.AcqJournalID == nil || mesin.AcquiredOn != Y+"-01-05" {
		t.Fatalf("aset dari tagihan: %+v", mesin)
	}
	assertLines(t, journalLines(t, ctx, pool, a.Company, *mesin.AcqJournalID), map[uuid.UUID][2]Money{fa: {6_000_000_00, 0}, exp: {0, 6_000_000_00}})
	chg := mi
	chg.AcquiredOn, chg.Cost = Y+"-01-05", 7_000_000_00
	is(svc.UpdateAsset(ctx, a, id1, chg), ErrAssetLocked, "ubah biaya aset dari tagihan")
	chg.Cost, chg.Name = 6_000_000_00, "Mesin A2"
	must(svc.UpdateAsset(ctx, a, id1, chg))
	_, err = svc.PostJournal(ctx, a, *mesin.AcqJournalID)
	must(err)
	is(svc.DeleteAsset(ctx, a, id1), ErrAssetJournalPosted, "hapus aset dengan jurnal perolehan terposting")

	// --- isolasi perusahaan lain
	if l, err := svc.Assets(ctx, b, ""); err != nil || len(l) != 0 {
		t.Fatalf("b melihat aset a: %v %v", l, err)
	}
	is(svc.DisposeAsset(ctx, b, id1, DisposeInput{Date: Y + "-12-01"}), ErrNotFound, "b melepas aset a")
	_, err = svc.AssetBillCap(ctx, b, bill)
	is(err, ErrNotFound, "b membaca tagihan a")
}

func mustAtoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

// Saldo menurun ganda (200%/umur) dan jumlah angka tahun: habis tepat ke nilai sisa, tak pernah negatif.
func TestDeprDDBandSYD(t *testing.T) {
	sum := func(l []Money) (s Money) {
		for _, v := range l {
			s += v
		}
		return
	}
	// DDB 5 tahun (60 bln), biaya 1.200.000, sisa 0: bulan pertama = 1.200.000 × 2/60 = 40.000.
	d := deprSchedule(1_200_000_00, 0, 60, "double_declining", 0)
	if len(d) != 60 || d[0] != 40_000_00 || sum(d) != 1_200_000_00 || d[1] >= d[0] {
		t.Fatalf("ddb: %v", d)
	}
	for i, v := range d {
		if v < 0 {
			t.Fatalf("ddb negatif di %d", i)
		}
	}
	// Dengan nilai sisa: tak melewati nilai sisa.
	d = deprSchedule(1_000_000_00, 100_000_00, 36, "double_declining", 0)
	if sum(d) != 900_000_00 {
		t.Fatalf("ddb sisa: total %v", sum(d))
	}
	// SYD 4 tahun, biaya 1.000.000, sisa 0: tahun 1 = 4/10 = 400.000 → 33.333,33/bln; total tepat.
	y := deprSchedule(1_000_000_00, 0, 48, "sum_of_years", 0)
	if len(y) != 48 || y[0] != 33_333_33 || sum(y) != 1_000_000_00 || y[12] >= y[0] || y[12] != 25_000_00 {
		t.Fatalf("syd: %v", y)
	}
	if _, err := (AssetInput{Name: "A", AcquiredOn: "2026-01-01", Cost: 100_00, LifeMonths: 30, Method: "sum_of_years"}).normalize(); err == nil {
		t.Fatal("syd umur bukan kelipatan 12 harus ditolak")
	}
	if n, err := (AssetInput{Name: "A", AcquiredOn: "2026-01-01", Cost: 100_00, LifeMonths: 36, Method: "double_declining", RateBP: 777}).normalize(); err != nil || n.RateBP != 0 {
		t.Fatalf("ddb normalize: %+v %v", n, err)
	}
}

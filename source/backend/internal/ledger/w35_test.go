package ledger

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
)

// testEnv: layanan + pool nyata (di-SKIP tanpa env DB). mk membuat perusahaan baru dan mengembalikan klaim pemiliknya.
type testEnv struct {
	t    *testing.T
	ctx  context.Context
	svc  *Service
	pool *pgxpool.Pool
	mk   func(name string) auth.Claims
	Y    string // tahun fiskal perusahaan pertama yang dibuat
}

func newEnv(t *testing.T, tag string) *testEnv {
	t.Helper()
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
	t.Cleanup(pool.Close)
	cfg := config.Config{SecretKey: make([]byte, 32), WebBaseURL: "http://x"}
	as := auth.New(pool, nopMail{}, cfg)
	cs := company.New(pool, as, nopMail{}, cfg)
	sfx := time.Now().Format("150405.000000")
	e := &testEnv{t: t, ctx: ctx, svc: New(cs), pool: pool}
	e.mk = func(name string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", tag+name+sfx, tag+name+sfx+"@example.com", name, true)
		e.must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT " + tag + " " + name})
		e.must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	return e
}

func (e *testEnv) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *testEnv) is(err, want error, msg string) {
	e.t.Helper()
	if !errors.Is(err, want) {
		e.t.Fatalf("%s: got %v, want %v", msg, err, want)
	}
}

func (e *testEnv) year(cl auth.Claims) string {
	ps, err := e.svc.Periods(e.ctx, cl)
	e.must(err)
	return ps[0].Start[:4]
}

// legacyAcct: kelas lama (other_revenue/other_expense/cogs) = kelas baru + pl_section.
func legacyAcct(code, name, class string, cash bool) AccountInput {
	in := AccountInput{Code: code, Name: name, Class: class, IsCashBank: cash}
	switch class {
	case "other_revenue":
		in.Class, in.PlSection = "revenue", class
	case "other_expense":
		in.Class, in.PlSection = "expense", class
	case "cogs":
		in.Class, in.PlSection = "expense", class
	}
	return in
}

func (e *testEnv) acct(cl auth.Claims, code, name, class string, cash bool) uuid.UUID {
	id, err := e.svc.CreateAccount(e.ctx, cl, legacyAcct(code, name, class, cash))
	e.must(err)
	return id
}

func TestW35YearTotals(t *testing.T) {
	// Mulai Juli, 4 tahun garis lurus: 6 bulan di tahun mulai.
	fy := (2026*12 + 6) / 12
	sl := deprSchedule(1_200_000_00, 0, 48, "straight_line", 0)
	amt, acc := yearTotals(sl, 2026*12+6, 2026*12+6+48, fy)
	if amt != 6*2_500_000 || acc != amt {
		t.Fatalf("tahun 1: %v %v", amt, acc)
	}
	amt, acc = yearTotals(sl, 2026*12+6, 2026*12+6+48, fy+1)
	if amt != 12*2_500_000 || acc != 18*2_500_000 {
		t.Fatalf("tahun 2: %v %v", amt, acc)
	}
	// Dilepas 3 bulan setelah mulai: hanya 3 bulan dihitung.
	amt, _ = yearTotals(sl, 2026*12+6, 2026*12+9, fy)
	if amt != 3*2_500_000 {
		t.Fatalf("lepas: %v", amt)
	}
	// Saldo menurun 50%: bulan pertama 1.200.000 × 50% / 12 = 50.000; total sampai habis = biaya.
	db := deprSchedule(1_200_000_00, 0, 48, "declining_balance", 5000)
	var sum Money
	for _, v := range db {
		sum += v
	}
	if db[0] != 5_000_000 || sum != 1_200_000_00 {
		t.Fatalf("saldo menurun: %v %v", db[0], sum)
	}
}

func TestW35Fiscal(t *testing.T) {
	e := newEnv(t, "w35")
	a, b := e.mk("a"), e.mk("b")
	Y := e.year(a)
	y := mustAtoi(Y)
	fa, acc := e.acct(a, "1501", "Peralatan", "asset", false), e.acct(a, "1509", "Akum", "asset", false)
	dep, gl := e.acct(a, "6201", "Beban Penyusutan", "expense", false), e.acct(a, "7101", "Laba/Rugi", "other_revenue", false)
	e.must(e.svc.SaveAssetSettings(e.ctx, a, AssetSettings{Asset: &fa, Accum: &acc, Expense: &dep, GainLoss: &gl}))

	// Kelompok contoh uji (BUKAN tarif resmi): T1 4 th SM 50%, TB 20 th hanya garis lurus.
	rows := []FiscalGroupRow{{Code: "t1", Name: "Uji 1", LifeYears: 4, DBRate: "50"}, {Code: "TB", Name: "Uji bangunan", LifeYears: 20}}
	e.is(e.svc.ImportFiscalGroups(e.ctx, a, "", rows), ErrInvalid, "sumber kosong")
	e.is(e.svc.ImportFiscalGroups(e.ctx, a, "uji", []FiscalGroupRow{{Code: "X", LifeYears: 0}}), ErrInvalid, "umur 0")
	e.is(e.svc.ImportFiscalGroups(e.ctx, a, "uji", []FiscalGroupRow{{Code: "X", LifeYears: 4}, {Code: "x", LifeYears: 4}}), ErrInvalid, "kode ganda")
	e.is(e.svc.ImportFiscalGroups(e.ctx, a, "uji", []FiscalGroupRow{{Code: "X", LifeYears: 4, DBRate: "150"}}), ErrInvalid, "tarif > 100")
	e.must(e.svc.ImportFiscalGroups(e.ctx, a, "Data uji", rows))
	g, err := e.svc.FiscalGroups(e.ctx, a)
	e.must(err)
	if g.Source != "Data uji" || len(g.Groups) != 2 || g.Groups[0].Code != "T1" || *g.Groups[0].DBRateBP != 5000 || g.Groups[1].DBRateBP != nil {
		t.Fatalf("kelompok: %+v", g)
	}

	// Aset garis lurus komersial 5 tahun, mulai Juli (6 bulan di tahun ini).
	laptop, err := e.svc.CreateAsset(e.ctx, a, AssetInput{Name: "Laptop", AcquiredOn: Y + "-07-10", Cost: 1_200_000_00, LifeMonths: 60, Method: "straight_line"})
	e.must(err)
	mesin, err := e.svc.CreateAsset(e.ctx, a, AssetInput{Name: "Mesin", AcquiredOn: Y + "-07-10", Cost: 1_200_000_00, LifeMonths: 60, Method: "straight_line"})
	e.must(err)
	_, err = e.svc.CreateAsset(e.ctx, a, AssetInput{Name: "Tanpa kelompok", AcquiredOn: Y + "-07-10", Cost: 1_000_00, LifeMonths: 12, Method: "straight_line"})
	e.must(err)
	e.is(e.svc.SetAssetFiscal(e.ctx, a, laptop, "NOPE", "straight_line"), ErrFiscalGroup, "kelompok tidak ada")
	e.is(e.svc.SetAssetFiscal(e.ctx, a, laptop, "TB", "declining_balance"), ErrFiscalGroup, "bangunan saldo menurun")
	e.is(e.svc.SetAssetFiscal(e.ctx, a, laptop, "T1", "weird"), ErrInvalid, "metode salah")
	e.must(e.svc.SetAssetFiscal(e.ctx, a, laptop, "t1", "straight_line"))
	e.must(e.svc.SetAssetFiscal(e.ctx, a, mesin, "T1", "declining_balance"))

	r, err := e.svc.FiscalReport(e.ctx, a, y)
	e.must(err)
	// Komersial: 1.200.000/60 = 20.000/bln × 6 = 120.000. Fiskal SM 4 th: 25.000 × 6 = 150.000.
	// Fiskal SM 50%: 50.000 bulan 1, lalu 50% dari sisa/12 per bulan.
	if len(r.Rows) != 2 || r.Unmapped != 1 || r.Source != "Data uji" || r.Rows[0].Name != "Laptop" {
		t.Fatalf("laporan: %+v", r)
	}
	l, m := r.Rows[0], r.Rows[1]
	if l.Commercial != 120_000_00 || l.Fiscal != 150_000_00 || l.Diff != 30_000_00 || l.TempDiff != 30_000_00 || l.Method != "straight_line" {
		t.Fatalf("laptop: %+v", l)
	}
	if m.Method != "declining_balance" || m.Commercial != 120_000_00 || m.Fiscal <= 150_000_00 || m.Diff != m.Fiscal-m.Commercial {
		t.Fatalf("mesin: %+v", m)
	}
	if r.Commercial != 240_000_00 || r.Fiscal != l.Fiscal+m.Fiscal || r.Diff != r.Fiscal-r.Commercial {
		t.Fatalf("total: %+v", r)
	}
	// Tahun berikut: akumulasi fiskal laptop 150.000 + 300.000.
	r2, err := e.svc.FiscalReport(e.ctx, a, y+1)
	e.must(err)
	if r2.Rows[0].FiscAccum != 450_000_00 || r2.Rows[0].CommAccum != 360_000_00 {
		t.Fatalf("tahun berikut: %+v", r2.Rows[0])
	}
	// Lepas kelompok → tak terpetakan; hasil laporan tidak ikut.
	e.must(e.svc.SetAssetFiscal(e.ctx, a, mesin, "", ""))
	if r3, _ := e.svc.FiscalReport(e.ctx, a, y); len(r3.Rows) != 1 || r3.Unmapped != 2 {
		t.Fatalf("lepas kelompok: %+v", r3)
	}
	// Buku besar tidak tersentuh: tidak ada jurnal akibat pengaturan fiskal.
	var n int
	e.must(e.pool.QueryRow(e.ctx, `SELECT count(*) FROM journals WHERE company_id=$1`, a.Company).Scan(&n))
	if n != 0 {
		t.Fatalf("fiskal membuat %d jurnal", n)
	}
	// Isolasi perusahaan.
	if gb, _ := e.svc.FiscalGroups(e.ctx, b); len(gb.Groups) != 0 || gb.Source != "" {
		t.Fatalf("b melihat kelompok a: %+v", gb)
	}
	e.is(e.svc.SetAssetFiscal(e.ctx, b, laptop, "", ""), ErrNotFound, "b mengubah aset a")
	if _, err := e.svc.FiscalReport(e.ctx, a, 1999); !errors.Is(err, ErrInvalid) {
		t.Fatalf("tahun tidak sah: %v", err)
	}
}

package ledger

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
)

// W31: jurnal gaji otomatis, honorarium PPh 21, setelan akun gaji.
func TestW31HonorariumJournal(t *testing.T) {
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
	mk := func(name string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "w31"+name+sfx, "w31"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		npwp := "1234567890123456"
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W31 " + name, NPWP: &npwp, IsPKP: true})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	a, b := mk("a"), mk("b")
	ps, err := svc.Periods(ctx, a)
	must(err)
	year := ps[0].Start[:4]
	period := year + "-05"

	// Akun gaji, utang PPh 21, dan kas.
	salary, err := svc.CreateAccount(ctx, a, AccountInput{Code: "6101", Name: "Beban Gaji", Class: "expense"})
	must(err)
	pphAcct, err := svc.CreateAccount(ctx, a, AccountInput{Code: "2130", Name: "Utang PPh 21", Class: "liability"})
	must(err)
	cash, err := svc.CreateAccount(ctx, a, AccountInput{Code: "1101", Name: "Kas", Class: "asset", IsCashBank: true})
	must(err)
	if err := svc.SavePayrollSettings(ctx, a, PayrollSettings{Salary: &salary, PPH21: &pphAcct, Cash: &cash}); err != nil {
		t.Fatal(err)
	}
	st, err := svc.PayrollSettings(ctx, a)
	must(err)
	if st.Salary == nil || *st.Salary != salary {
		t.Fatalf("setelan: %+v", st)
	}
	// Akun kelas salah ditolak.
	if err := svc.SavePayrollSettings(ctx, a, PayrollSettings{Salary: &cash, PPH21: &pphAcct, Cash: &cash}); !errors.Is(err, ErrAccountInvalid) {
		t.Fatalf("akun salah: %v", err)
	}

	// Tabel TER sederhana: A 0–10jt 2%.
	m := func(v int64) *Money { x := Money(v); return &x }
	_, err = svc.ImportTER(ctx, a, []TERInput{{Category: "A", Min: 0, Max: m(10_000_000_00), Rate: "2"}})
	must(err)
	e1, err := svc.SaveEmployee(ctx, a, uuid.Nil, EmployeeInput{Code: "J001", Name: "Budi", PTKPStatus: "TK/0", Active: true})
	must(err)

	// Gaji 5jt → PPh 100rb. Jurnal: beban 5jt; utang 100rb; kas 4,9jt.
	run, err := svc.SavePayrollRun(ctx, a, period, []PayrollLineInput{{EmployeeID: e1, Gross: 5_000_000_00}})
	must(err)
	if run.JournalID == nil || run.PPH21 != 100_000_00 {
		t.Fatalf("run tanpa jurnal: %+v", run)
	}
	lines := journalLines(t, ctx, pool, a.Company, *run.JournalID)
	assertLines(t, lines, map[uuid.UUID][2]Money{
		salary:  {5_000_000_00, 0},
		pphAcct: {0, 100_000_00},
		cash:    {0, 4_900_000_00},
	})

	// Simpan ulang: jurnal lama dihapus, hanya satu jurnal gaji yang tersisa.
	run2, err := svc.SavePayrollRun(ctx, a, period, []PayrollLineInput{{EmployeeID: e1, Gross: 8_000_000_00}})
	must(err)
	if run2.JournalID == nil || *run2.JournalID == *run.JournalID {
		t.Fatalf("jurnal tidak diganti: %+v", run2)
	}
	var n int
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM journals`).Scan(&n)
	}))
	t.Logf("jurnal: %d, lama %s baru %s", n, *run.JournalID, *run2.JournalID)
	if n != 1 {
		t.Fatalf("jumlah jurnal: %d", n)
	}
	lines = journalLines(t, ctx, pool, a.Company, *run2.JournalID)
	assertLines(t, lines, map[uuid.UUID][2]Money{
		salary:  {8_000_000_00, 0},
		pphAcct: {0, 160_000_00},
		cash:    {0, 7_840_000_00},
	})

	// --- Honorarium bukan pegawai: DPP 50%, PPh 5%.
	h, err := svc.SaveHonorarium(ctx, a, HonorariumInput{Date: year + "-05-10", Kind: "bukan_pegawai", Recipient: "Dr. Ani", NPWP: "0987654321098765", Gross: 10_000_000_00})
	must(err)
	if h.DPP != 5_000_000_00 || h.PPH21 != 250_000_00 || h.JournalID == nil {
		t.Fatalf("honorarium: %+v", h)
	}
	lines = journalLines(t, ctx, pool, a.Company, *h.JournalID)
	assertLines(t, lines, map[uuid.UUID][2]Money{
		salary:  {10_000_000_00, 0},
		pphAcct: {0, 250_000_00},
		cash:    {0, 9_750_000_00},
	})

	// Pekerja harian: ≤450rb bebas; ≤2,5jt 0,5%; di atasnya 50% bruto × Pasal 17.
	h2, err := svc.SaveHonorarium(ctx, a, HonorariumInput{Date: year + "-05-11", Kind: "harian", Recipient: "Tono", Gross: 400_000_00})
	must(err)
	if h2.PPH21 != 0 {
		t.Fatalf("harian kecil: %+v", h2)
	}
	h3, err := svc.SaveHonorarium(ctx, a, HonorariumInput{Date: year + "-05-12", Kind: "harian", Recipient: "Tini", Gross: 2_400_000_00})
	must(err)
	if h3.PPH21 != 12_000_00 {
		t.Fatalf("harian 2,4jt: %+v", h3)
	}
	h4, err := svc.SaveHonorarium(ctx, a, HonorariumInput{Date: year + "-05-13", Kind: "harian", Recipient: "Tono", Gross: 10_000_000_00})
	must(err)
	// 50% × 10jt = 5jt DPP; Pasal 17 5% = 250rb.
	if h4.DPP != 5_000_000_00 || h4.PPH21 != 250_000_00 {
		t.Fatalf("harian 10jt: %+v", h4)
	}
	list, err := svc.Honoraria(ctx, a)
	must(err)
	if len(list) != 4 || list[0].Recipient != "Tono" {
		t.Fatalf("daftar honorarium: %+v", list)
	}

	// Hapus honorarium menghapus jurnalnya.
	must(svc.DeleteHonorarium(ctx, a, h.ID))
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		var gone bool
		if err := tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM journals WHERE id=$1)`, *h.JournalID).Scan(&gone); err != nil {
			return err
		}
		if !gone {
			t.Fatal("jurnal honorarium masih ada")
		}
		return nil
	}))

	// Validasi.
	if _, err := svc.SaveHonorarium(ctx, a, HonorariumInput{Date: year + "-05-14", Kind: "lain", Recipient: "X", Gross: 1_000_00}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("jenis salah: %v", err)
	}
	if _, err := svc.SaveHonorarium(ctx, a, HonorariumInput{Kind: "bukan_pegawai", Recipient: "", Gross: 1_000_00}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("tanpa nama: %v", err)
	}

	// RLS + izin.
	if l, err := svc.Honoraria(ctx, b); err != nil || len(l) != 0 {
		t.Fatalf("b melihat honorarium a: %d %v", len(l), err)
	}
	if _, err := svc.SaveHonorarium(ctx, b, HonorariumInput{Date: year + "-05-10", Kind: "harian", Recipient: "X", Gross: 1_000_00}); err != nil {
		t.Fatalf("b honorarium: %v", err)
	}
	vk, err := as.LoginEraya(ctx, "http://test", "w31view"+sfx, "w31view"+sfx+"@example.com", "viewer", true)
	must(err)
	viewer, _ := as.ParseAccess(vk.Access)
	viewer.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id)
			SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'viewer'`, a.Company, viewer.Account)
		return err
	}))
	if _, err := svc.Honoraria(ctx, viewer); err != nil {
		t.Fatalf("viewer baca honorarium: %v", err)
	}
	if _, err := svc.SaveHonorarium(ctx, viewer, HonorariumInput{Date: year + "-05-10", Kind: "harian", Recipient: "X", Gross: 1_000_00}); !errors.Is(err, company.ErrForbidden) {
		t.Fatalf("viewer menulis honorarium: %v", err)
	}
	if err := svc.SavePayrollSettings(ctx, viewer, PayrollSettings{Salary: &salary, PPH21: &pphAcct, Cash: &cash}); !errors.Is(err, company.ErrForbidden) {
		t.Fatalf("viewer mengubah setelan: %v", err)
	}
}

func journalLines(t *testing.T, ctx context.Context, pool *pgxpool.Pool, companyID, journalID uuid.UUID) map[uuid.UUID][2]Money {
	t.Helper()
	out := map[uuid.UUID][2]Money{}
	err := db.WithCompany(ctx, pool, companyID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT account_id, (debit*100)::bigint, (credit*100)::bigint FROM journal_lines WHERE journal_id=$1`, journalID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			var d, c Money
			if err := rows.Scan(&id, &d, &c); err != nil {
				return err
			}
			out[id] = [2]Money{d, c}
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func assertLines(t *testing.T, got map[uuid.UUID][2]Money, want map[uuid.UUID][2]Money) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("baris jurnal: %+v", got)
	}
	for id, w := range want {
		if g, ok := got[id]; !ok || g[0] != w[0] || g[1] != w[1] {
			t.Fatalf("akun %s: %+v, harus %+v (semua: %+v)", id, g, w, got)
		}
	}
}

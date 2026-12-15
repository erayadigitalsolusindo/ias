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

// W32: PPh 26 dan kunci jurnal payroll yang sudah diposting.
func TestW32PPH26(t *testing.T) {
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
		tk, err := as.LoginEraya(ctx, "http://test", "w32"+name+sfx, "w32"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		npwp := "1234567890123456"
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W32 " + name, NPWP: &npwp, IsPKP: true})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	a, b := mk("a"), mk("b")
	ps, err := svc.Periods(ctx, a)
	must(err)
	year := ps[0].Start[:4]

	salary, err := svc.CreateAccount(ctx, a, AccountInput{Code: "6101", Name: "Beban Jasa", Class: "expense"})
	must(err)
	pphAcct, err := svc.CreateAccount(ctx, a, AccountInput{Code: "2130", Name: "Utang PPh 21/26", Class: "liability"})
	must(err)
	cash, err := svc.CreateAccount(ctx, a, AccountInput{Code: "1101", Name: "Kas", Class: "asset", IsCashBank: true})
	must(err)
	must(svc.SavePayrollSettings(ctx, a, PayrollSettings{Salary: &salary, PPH21: &pphAcct, Cash: &cash}))

	// --- PPh 26 tarif umum 20%
	p, err := svc.SavePPH26(ctx, a, PPh26Input{Date: year + "-03-05", Recipient: "John Smith", Country: "Singapura", Gross: 50_000_000_00})
	must(err)
	if p.Rate != "20" || p.PPH26 != 10_000_000_00 || p.JournalID == nil {
		t.Fatalf("PPh 26: %+v", p)
	}
	lines := journalLines(t, ctx, pool, a.Company, *p.JournalID)
	assertLines(t, lines, map[uuid.UUID][2]Money{
		salary:  {50_000_000_00, 0},
		pphAcct: {0, 10_000_000_00},
		cash:    {0, 40_000_000_00},
	})

	// Tarif P3B lebih rendah.
	p2, err := svc.SavePPH26(ctx, a, PPh26Input{Date: year + "-03-06", Recipient: "Jane Doe", Country: "Jepang", Gross: 10_000_000_00, Rate: "10"})
	must(err)
	if p2.PPH26 != 1_000_000_00 {
		t.Fatalf("tarif P3B: %+v", p2)
	}
	// Tarif di atas 20% ditolak.
	if _, err := svc.SavePPH26(ctx, a, PPh26Input{Date: year + "-03-07", Recipient: "X", Gross: 1_000_000_00, Rate: "25"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("tarif 25%%: %v", err)
	}
	if _, err := svc.SavePPH26(ctx, a, PPh26Input{Date: year + "-03-07", Recipient: "", Gross: 1_000_000_00}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("tanpa penerima: %v", err)
	}
	list, err := svc.PPH26List(ctx, a)
	must(err)
	if len(list) != 2 {
		t.Fatalf("daftar PPh 26: %+v", list)
	}
	// Jurnal masih draf → boleh dihapus.
	must(svc.DeletePPH26(ctx, a, p2.ID))
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		var gone bool
		if err := tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM journals WHERE id=$1)`, *p2.JournalID).Scan(&gone); err != nil {
			return err
		}
		if !gone {
			t.Fatal("jurnal PPh 26 masih ada")
		}
		return nil
	}))

	// --- Kunci jurnal yang sudah diposting
	emp, err := svc.SaveEmployee(ctx, a, uuid.Nil, EmployeeInput{Code: "P001", Name: "Budi", PTKPStatus: "TK/0", Active: true})
	must(err)
	m := func(v int64) *Money { x := Money(v); return &x }
	_, err = svc.ImportTER(ctx, a, []TERInput{{Category: "A", Min: 0, Max: m(10_000_000_00), Rate: "2"}})
	must(err)
	run, err := svc.SavePayrollRun(ctx, a, year+"-04", []PayrollLineInput{{EmployeeID: emp, Gross: 5_000_000_00}})
	must(err)
	if run.JournalID == nil {
		t.Fatal("jurnal gaji tidak dibuat")
	}
	if _, err := svc.PostJournal(ctx, a, *run.JournalID); err != nil {
		t.Fatal(err)
	}
	// Simpan ulang gaji ditolak karena jurnal sudah diposting.
	if _, err := svc.SavePayrollRun(ctx, a, year+"-04", []PayrollLineInput{{EmployeeID: emp, Gross: 6_000_000_00}}); !errors.Is(err, ErrPayrollJournalPosted) {
		t.Fatalf("simpan ulang setelah posting: %v", err)
	}
	// Hitungan lama utuh.
	got, err := svc.PayrollRun(ctx, a, year+"-04")
	must(err)
	if got.Gross != 5_000_000_00 || got.JournalID == nil {
		t.Fatalf("hitungan berubah: %+v", got)
	}
	// PPh 26 yang jurnalnya sudah diposting juga tidak bisa dihapus.
	if _, err := svc.PostJournal(ctx, a, *p.JournalID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeletePPH26(ctx, a, p.ID); !errors.Is(err, ErrPayrollJournalPosted) {
		t.Fatalf("hapus PPh 26 terposting: %v", err)
	}
	if l, err := svc.PPH26List(ctx, a); err != nil || len(l) != 1 {
		t.Fatalf("PPh 26 hilang: %d %v", len(l), err)
	}

	// --- RLS + izin
	if l, err := svc.PPH26List(ctx, b); err != nil || len(l) != 0 {
		t.Fatalf("b melihat PPh 26 a: %d %v", len(l), err)
	}
	vk, err := as.LoginEraya(ctx, "http://test", "w32view"+sfx, "w32view"+sfx+"@example.com", "viewer", true)
	must(err)
	viewer, _ := as.ParseAccess(vk.Access)
	viewer.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id)
			SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'viewer'`, a.Company, viewer.Account)
		return err
	}))
	if _, err := svc.PPH26List(ctx, viewer); err != nil {
		t.Fatalf("viewer baca PPh 26: %v", err)
	}
	if _, err := svc.SavePPH26(ctx, viewer, PPh26Input{Date: year + "-03-05", Recipient: "X", Gross: 1_000_000_00}); !errors.Is(err, company.ErrForbidden) {
		t.Fatalf("viewer menulis PPh 26: %v", err)
	}
}

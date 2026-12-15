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

// W29: PPh 21 master karyawan, tabel TER, perhitungan bulanan Januari–November.
func TestW29Payroll(t *testing.T) {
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
		tk, err := as.LoginEraya(ctx, "http://test", "w29"+name+sfx, "w29"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		npwp := "1234567890123456"
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W29 " + name, NPWP: &npwp, IsPKP: true})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	a, b := mk("a"), mk("b")
	ps, err := svc.Periods(ctx, a)
	must(err)
	year := ps[0].Start[:4]
	period := year + "-05"

	// --- tabel TER (angka uji, bukan angka resmi)
	m := func(v int64) *Money { x := Money(v); return &x }
	_, err = svc.ImportTER(ctx, a, []TERInput{
		{Category: "A", Min: 0, Max: m(6_000_000_00), Rate: "0.500"},
		{Category: "A", Min: 6_000_000_00, Max: nil, Rate: "1.000"},
		{Category: "C", Min: 0, Max: m(1_000_000_000_00), Rate: "2.000"},
	})
	must(err)
	list, err := svc.TERBrackets(ctx, a, "A")
	must(err)
	if len(list) != 2 || list[0].Rate != "0.500" || list[1].Max != nil {
		t.Fatalf("tabel TER: %+v", list)
	}
	_, err = svc.ImportTER(ctx, a, []TERInput{
		{Category: "A", Min: 0, Max: m(5_000_000_00), Rate: "1"},
		{Category: "A", Min: 4_000_000_00, Max: nil, Rate: "2"},
	})
	if !errors.Is(err, ErrTEROverlap) {
		t.Fatalf("tumpang tindih: %v", err)
	}
	_, err = svc.ImportTER(ctx, a, []TERInput{{Category: "D", Min: 0, Rate: "1"}})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("kategori salah: %v", err)
	}
	_, err = svc.ImportTER(ctx, a, []TERInput{{Category: "A", Min: 0, Rate: "101"}})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("tarif salah: %v", err)
	}

	// --- karyawan
	e1, err := svc.SaveEmployee(ctx, a, uuid.Nil, EmployeeInput{Code: "E001", Name: "Budi", NPWP: "0987654321098765", PTKPStatus: "TK/0", Active: true})
	must(err)
	e2, err := svc.SaveEmployee(ctx, a, uuid.Nil, EmployeeInput{Code: "E002", Name: "Sari", NIK: "3201010101010001", PTKPStatus: "K/3", DTP: true, Active: true})
	must(err)
	_, err = svc.SaveEmployee(ctx, a, uuid.Nil, EmployeeInput{Code: "E001", Name: "Ganda", PTKPStatus: "TK/0", Active: true})
	if !errors.Is(err, ErrEmployeeExists) {
		t.Fatalf("kode ganda: %v", err)
	}
	_, err = svc.SaveEmployee(ctx, a, uuid.Nil, EmployeeInput{Code: "E003", Name: "Salah", PTKPStatus: "X/0", Active: true})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("PTKP salah: %v", err)
	}
	_, err = svc.SaveEmployee(ctx, a, uuid.Nil, EmployeeInput{Code: "E003", Name: "Salah", NPWP: "123", PTKPStatus: "TK/0", Active: true})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("NPWP salah: %v", err)
	}
	emps, err := svc.Employees(ctx, a)
	must(err)
	if len(emps) != 2 || emps[0].Category != "A" || emps[1].Category != "C" || !emps[1].DTP {
		t.Fatalf("karyawan: %+v", emps)
	}

	// --- perhitungan
	run, err := svc.SavePayrollRun(ctx, a, period, []PayrollLineInput{{EmployeeID: e1, Gross: 5_000_000_00}, {EmployeeID: e2, Gross: 10_000_000_00}})
	must(err)
	if run.Period != period || len(run.Lines) != 2 || run.Gross != 15_000_000_00 {
		t.Fatalf("perhitungan: %+v", run)
	}
	byCode := map[string]PayrollLine{}
	for _, l := range run.Lines {
		byCode[l.Code] = l
	}
	// E001: 5.000.000 × 0,5% = 25.000. E002: 10.000.000 × 2% = 200.000, ditanggung pemerintah.
	if l := byCode["E001"]; l.PPH21 != 25_000_00 || l.Rate != "0.500" || l.Category != "A" || l.DTP != 0 {
		t.Fatalf("E001: %+v", l)
	}
	if l := byCode["E002"]; l.PPH21 != 0 || l.DTP != 200_000_00 || l.Category != "C" {
		t.Fatalf("E002: %+v", l)
	}
	if run.PPH21 != 25_000_00 || run.DTP != 200_000_00 {
		t.Fatalf("total: %+v", run)
	}

	// Simpan ulang mengganti perhitungan lama.
	run2, err := svc.SavePayrollRun(ctx, a, period, []PayrollLineInput{{EmployeeID: e1, Gross: 6_500_000_00}})
	must(err)
	if len(run2.Lines) != 1 || run2.PPH21 != 65_000_00 {
		t.Fatalf("simpan ulang: %+v", run2)
	}
	got, err := svc.PayrollRun(ctx, a, period)
	must(err)
	if len(got.Lines) != 1 || got.Lines[0].Code != "E001" || got.PPH21 != 65_000_00 {
		t.Fatalf("baca ulang: %+v", got)
	}
	list2, err := svc.PayrollRuns(ctx, a, atoiYear(period))
	must(err)
	if len(list2) != 1 || list2[0].Period != period || list2[0].Gross != 6_500_000_00 {
		t.Fatalf("daftar run: %+v", list2)
	}

	// Desember memakai perhitungan setahun (W30).
	dec, err := svc.SavePayrollRun(ctx, a, year+"-12", []PayrollLineInput{{EmployeeID: e1, Gross: 1_000_000_00}})
	must(err)
	if dec.Method != "annual" || dec.Lines[0].AnnualGross != 7_500_000_00 {
		t.Fatalf("Desember: %+v", dec)
	}
	// Gaji di luar tabel TER.
	if _, err := svc.SavePayrollRun(ctx, a, year+"-06", []PayrollLineInput{{EmployeeID: e2, Gross: 1_500_000_000_00}}); !errors.Is(err, ErrTERNotFound) {
		t.Fatalf("di luar tabel: %v", err)
	}
	if _, err := svc.SavePayrollRun(ctx, a, "2026-13", []PayrollLineInput{{EmployeeID: e1, Gross: 1_000_00}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("masa salah: %v", err)
	}

	// Karyawan yang sudah dipakai tidak boleh dihapus.
	if err := svc.DeleteEmployee(ctx, a, e1); !errors.Is(err, ErrConflict) {
		t.Fatalf("hapus karyawan terpakai: %v", err)
	}
	e3, err := svc.SaveEmployee(ctx, a, uuid.Nil, EmployeeInput{Code: "E003", Name: "Sementara", PTKPStatus: "K/0", Active: true})
	must(err)
	if err := svc.DeleteEmployee(ctx, a, e3); err != nil {
		t.Fatalf("hapus karyawan: %v", err)
	}

	// --- RLS + izin
	if l, err := svc.Employees(ctx, b); err != nil || len(l) != 0 {
		t.Fatalf("b melihat karyawan a: %d %v", len(l), err)
	}
	if l, err := svc.PayrollRuns(ctx, b, atoiYear(period)); err != nil || len(l) != 0 {
		t.Fatalf("b melihat run a: %d %v", len(l), err)
	}
	vk, err := as.LoginEraya(ctx, "http://test", "w29view"+sfx, "w29view"+sfx+"@example.com", "viewer", true)
	must(err)
	viewer, _ := as.ParseAccess(vk.Access)
	viewer.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id)
			SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'viewer'`, a.Company, viewer.Account)
		return err
	}))
	if _, err := svc.Employees(ctx, viewer); err != nil {
		t.Fatalf("viewer baca karyawan: %v", err)
	}
	_, err = svc.SaveEmployee(ctx, viewer, uuid.Nil, EmployeeInput{Code: "E900", Name: "Viewer", PTKPStatus: "TK/0", Active: true})
	if !errors.Is(err, company.ErrForbidden) {
		t.Fatalf("viewer menulis karyawan: %v", err)
	}
	_, err = svc.SavePayrollRun(ctx, viewer, year+"-07", []PayrollLineInput{{EmployeeID: e1, Gross: 1_000_00}})
	if !errors.Is(err, company.ErrForbidden) {
		t.Fatalf("viewer menghitung: %v", err)
	}
}

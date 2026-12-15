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

// W33: bukti potong 1721-A1 dari payroll Januari + Desember.
func TestW33A1(t *testing.T) {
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
		tk, err := as.LoginEraya(ctx, "http://test", "w33"+name+sfx, "w33"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		npwp := "1234567890123456"
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W33 " + name, NPWP: &npwp, IsPKP: true})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	a, b := mk("a"), mk("b")
	year := time.Now().Year()
	ys := time.Now().Format("2006")
	m := func(v int64) *Money { x := Money(v); return &x }
	_, err = svc.ImportTER(ctx, a, []TERInput{{Category: "A", Min: 0, Max: m(200_000_000_00), Rate: "2"}})
	must(err)
	emp, err := svc.SaveEmployee(ctx, a, uuid.Nil, EmployeeInput{Code: "A001", Name: "Budi", NIK: "1234567890123456", PTKPStatus: "TK/0", Active: true})
	must(err)
	emp2, err := svc.SaveEmployee(ctx, a, uuid.Nil, EmployeeInput{Code: "A002", Name: "Sari", PTKPStatus: "TK/0", Active: true})
	must(err)

	// Januari: Budi 10jt → 200rb; Sari 5jt. Desember hanya Budi (Sari berhenti).
	_, err = svc.SavePayrollRun(ctx, a, ys+"-01", []PayrollLineInput{{EmployeeID: emp, Gross: 10_000_000_00}, {EmployeeID: emp2, Gross: 5_000_000_00}})
	must(err)
	dec, err := svc.SavePayrollRun(ctx, a, ys+"-12", []PayrollLineInput{{EmployeeID: emp, Gross: 10_000_000_00}})
	must(err)

	l, err := svc.A1List(ctx, a, year)
	must(err)
	if len(l.Slips) != 0 || len(l.Pending) != 2 || l.CompanyName != "PT W33 a" || l.CompanyNPWP == "" {
		t.Fatalf("daftar awal: %+v", l)
	}
	if !l.Pending[0].Ready || l.Pending[1].Ready {
		t.Fatalf("kesiapan: %+v", l.Pending)
	}

	// Validasi.
	for _, in := range []A1Input{
		{Year: year, IssueDate: "bukan-tanggal", Signer: "X"},
		{Year: year, IssueDate: ys + "-12-31", Signer: " "},
		{Year: year, IssueDate: time.Now().AddDate(-2, 0, 0).Format("2006-01-02"), Signer: "X"},
	} {
		if _, err := svc.IssueA1(ctx, a, in); !errors.Is(err, ErrInvalid) {
			t.Fatalf("input %+v: %v", in, err)
		}
	}
	// Sari belum punya run Desember.
	if _, err := svc.IssueA1(ctx, a, A1Input{Year: year, EmployeeID: &emp2, IssueDate: ys + "-12-31", Signer: "Direktur"}); !errors.Is(err, ErrA1NotReady) {
		t.Fatalf("Sari: %v", err)
	}
	n, err := svc.IssueA1(ctx, a, A1Input{Year: year, IssueDate: ys + "-12-31", Signer: "Direktur"})
	must(err)
	if n != 1 {
		t.Fatalf("terbit: %d", n)
	}
	// Ulang: dilewati.
	if n, err = svc.IssueA1(ctx, a, A1Input{Year: year, IssueDate: ys + "-12-31", Signer: "Direktur"}); err != nil || n != 0 {
		t.Fatalf("ulang: %d %v", n, err)
	}
	l, err = svc.A1List(ctx, a, year)
	must(err)
	if len(l.Slips) != 1 || len(l.Pending) != 1 {
		t.Fatalf("setelah terbit: %+v", l)
	}
	s := l.Slips[0]
	if s.Number != "A1/"+ys+"/0001" || s.Gross != dec.Lines[0].AnnualGross || s.AnnualTax != dec.Lines[0].AnnualTax ||
		s.PPH21Dec != dec.Lines[0].PPH21 || s.WithheldJN != 200_000_00 || s.FirstPeriod != ys+"-01" || s.LastPeriod != ys+"-12" ||
		len(s.Months) != 2 || s.Months[0].PPH21 != 200_000_00 || s.NIK != "1234567890123456" || s.Signer != "Direktur" {
		t.Fatalf("slip: %+v", s)
	}

	// Perhitungan tahun itu terkunci selama slip ada.
	if _, err := svc.SavePayrollRun(ctx, a, ys+"-01", []PayrollLineInput{{EmployeeID: emp, Gross: 9_000_000_00}}); !errors.Is(err, ErrA1Issued) {
		t.Fatalf("simpan ulang: %v", err)
	}
	if err := svc.DeleteA1(ctx, a, s.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteA1(ctx, a, s.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("hapus ulang: %v", err)
	}
	_, err = svc.SavePayrollRun(ctx, a, ys+"-01", []PayrollLineInput{{EmployeeID: emp, Gross: 9_000_000_00}})
	must(err)

	// RLS + izin.
	if l, err := svc.A1List(ctx, b, year); err != nil || len(l.Slips) != 0 || len(l.Pending) != 0 {
		t.Fatalf("b melihat data a: %+v %v", l, err)
	}
	vk, err := as.LoginEraya(ctx, "http://test", "w33view"+sfx, "w33view"+sfx+"@example.com", "viewer", true)
	must(err)
	viewer, _ := as.ParseAccess(vk.Access)
	viewer.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id)
			SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'viewer'`, a.Company, viewer.Account)
		return err
	}))
	if _, err := svc.A1List(ctx, viewer, year); err != nil {
		t.Fatalf("viewer baca: %v", err)
	}
	if _, err := svc.IssueA1(ctx, viewer, A1Input{Year: year, IssueDate: ys + "-12-31", Signer: "X"}); !errors.Is(err, company.ErrForbidden) {
		t.Fatalf("viewer menerbitkan: %v", err)
	}
}

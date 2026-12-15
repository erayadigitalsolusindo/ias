package ledger

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
)

// W30: verifikasi tabel TER resmi dan perhitungan PPh 21 Desember (setahun).
func TestW30December(t *testing.T) {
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
	tk, err := as.LoginEraya(ctx, "http://test", "w30"+sfx, "w30"+sfx+"@example.com", "W30", true)
	must(err)
	cl, _ := as.ParseAccess(tk.Access)
	npwp := "1234567890123456"
	_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W30", NPWP: &npwp, IsPKP: true})
	must(err)
	a, _ := as.ParseAccess(access)
	ps, err := svc.Periods(ctx, a)
	must(err)
	year := ps[0].Start[:4]

	// --- templat resmi + verifikasi
	_, content, source := TERReference()
	if len(content) < 1000 || source == "" {
		t.Fatalf("templat TER: %d %q", len(content), source)
	}
	ref := parseTERReference()
	if len(ref) != 125 {
		t.Fatalf("baris referensi: %d", len(ref))
	}
	inputs := make([]TERInput, 0, len(ref))
	for _, r := range ref {
		var max *Money
		if r.HasMax {
			x := r.Max
			max = &x
		}
		inputs = append(inputs, TERInput{Category: r.Category, Min: r.Min, Max: max, Rate: rateText(r.Rate)})
	}
	_, err = svc.ImportTER(ctx, a, inputs)
	must(err)
	res, err := svc.VerifyTER(ctx, a)
	must(err)
	if !res.Match || res.Rows != 125 || len(res.Differences) != 0 {
		t.Fatalf("verifikasi: %+v", res)
	}
	st, err := svc.TERVerification(ctx, a)
	must(err)
	if !st.Verified || st.Rows != 125 || st.VerifiedAt == "" {
		t.Fatalf("status verifikasi: %+v", st)
	}
	// Tabel diubah → verifikasi gugur dan perbandingan menunjukkan selisih.
	tampered := append([]TERInput{}, inputs...)
	tampered[1].Rate = "0.5"
	_, err = svc.ImportTER(ctx, a, tampered)
	must(err)
	res, err = svc.VerifyTER(ctx, a)
	must(err)
	if res.Match || len(res.Differences) == 0 {
		t.Fatalf("tabel diubah tetap cocok: %+v", res)
	}
	if st, err = svc.TERVerification(ctx, a); err != nil || st.Verified {
		t.Fatalf("status setelah ubah: %+v %v", st, err)
	}
	_, err = svc.ImportTER(ctx, a, inputs)
	must(err)

	// --- Desember: PPh setahun − yang sudah dipotong
	e1, err := svc.SaveEmployee(ctx, a, uuid.Nil, EmployeeInput{Code: "D001", Name: "Andi", PTKPStatus: "TK/0", Active: true})
	must(err)
	e2, err := svc.SaveEmployee(ctx, a, uuid.Nil, EmployeeInput{Code: "D002", Name: "Rina", PTKPStatus: "K/3", DTP: true, Active: true})
	must(err)
	jan, err := svc.SavePayrollRun(ctx, a, year+"-01", []PayrollLineInput{{EmployeeID: e1, Gross: 110_000_000_00}})
	must(err)
	// TER A 103.000.001–125.000.000 = 25%.
	if jan.Lines[0].PPH21 != 27_500_000_00 {
		t.Fatalf("Januari: %+v", jan.Lines[0])
	}
	dec, err := svc.SavePayrollRun(ctx, a, year+"-12", []PayrollLineInput{
		{EmployeeID: e1, Gross: 10_000_000_00},
		{EmployeeID: e2, Gross: 120_000_000_00},
	})
	must(err)
	if dec.Method != "annual" || len(dec.Lines) != 2 {
		t.Fatalf("Desember: %+v", dec)
	}
	byCode := map[string]PayrollLine{}
	for _, l := range dec.Lines {
		byCode[l.Code] = l
	}
	// D001: bruto setahun 120jt, biaya jabatan 6jt, PTKP 54jt, PKP 60jt, PPh 3jt − 27,5jt = 0.
	l := byCode["D001"]
	if l.AnnualGross != 120_000_000_00 || l.BiayaJabatan != 6_000_000_00 || l.PTKPAmount != 54_000_000_00 ||
		l.PKP != 60_000_000_00 || l.AnnualTax != 3_000_000_00 || l.Withheld != 27_500_000_00 || l.PPH21 != 0 {
		t.Fatalf("D001 Desember: %+v", l)
	}
	// D002: tanpa potongan sebelumnya, bruto 120jt, PTKP 72jt, PKP 42jt, PPh 2,1jt ditanggung pemerintah.
	l = byCode["D002"]
	if l.PKP != 42_000_000_00 || l.AnnualTax != 2_100_000_00 || l.PPH21 != 0 || l.DTP != 2_100_000_00 {
		t.Fatalf("D002 Desember: %+v", l)
	}
	// Baca ulang menyimpan rincian setahun.
	got, err := svc.PayrollRun(ctx, a, year+"-12")
	must(err)
	if got.Method != "annual" || len(got.Lines) != 2 {
		t.Fatalf("baca Desember: %+v", got)
	}
	for _, l := range got.Lines {
		if l.Code == "D001" && (l.AnnualTax != 3_000_000_00 || l.Withheld != 27_500_000_00) {
			t.Fatalf("rincian tersimpan: %+v", l)
		}
	}

	// Desember tanpa riwayat: PKP nol karena PTKP lebih besar.
	e3, err := svc.SaveEmployee(ctx, a, uuid.Nil, EmployeeInput{Code: "D003", Name: "Baru", PTKPStatus: "TK/0", Active: true})
	must(err)
	dec2, err := svc.SavePayrollRun(ctx, a, year+"-11", []PayrollLineInput{{EmployeeID: e3, Gross: 1_000_000_00}})
	must(err)
	if dec2.Lines[0].PPH21 != 0 {
		t.Fatalf("TER kecil: %+v", dec2.Lines[0])
	}
	decOnly, err := svc.SavePayrollRun(ctx, a, year+"-12", []PayrollLineInput{{EmployeeID: e3, Gross: 10_000_000_00}})
	must(err)
	if l := decOnly.Lines[0]; l.AnnualGross != 11_000_000_00 || l.PKP != 0 || l.AnnualTax != 0 {
		t.Fatalf("Desember tanpa riwayat: %+v", l)
	}
}

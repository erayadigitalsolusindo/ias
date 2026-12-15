package ledger

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
)

func TestAmortSchedule(t *testing.T) {
	l := amortSchedule(100_00, 3)
	if len(l) != 3 || l[0] != 33_33 || l[1] != 33_33 || l[2] != 33_34 {
		t.Fatalf("jadwal: %v", l)
	}
	if l := amortSchedule(12_00, 12); l[0] != 1_00 || l[11] != 1_00 {
		t.Fatalf("12 bulan: %v", l)
	}
}

// Sewa dibayar di muka: jadwal garis lurus, run per masa membuat jurnal draf, mengulang tidak menggandakan.
func TestPrepayments(t *testing.T) {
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
	tk, err := as.LoginEraya(ctx, "http://test", "w41"+sfx, "w41"+sfx+"@example.com", "w41", true)
	if err != nil {
		t.Fatal(err)
	}
	cl, _ := as.ParseAccess(tk.Access)
	_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W41"})
	if err != nil {
		t.Fatal(err)
	}
	cl, _ = as.ParseAccess(access)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(svc.ApplyTemplate(ctx, cl, "jasa"))
	accts, err := svc.Accounts(ctx, cl)
	must(err)
	by := map[string]Account{}
	for _, a := range accts {
		by[a.Code] = a
	}
	ps, err := svc.Periods(ctx, cl)
	must(err)
	Y := ps[0].Start[:4]
	in := PrepaymentInput{Name: "Sewa ruko", StartOn: Y + "-01-01", Months: 3, Amount: 100_00, PrepaidAccountID: by["1501"].ID, ExpenseAccountID: by["5202"].ID}
	bad := in
	bad.ExpenseAccountID = by["1501"].ID // beban harus kelas expense
	if _, err := svc.CreatePrepayment(ctx, cl, bad); !errors.Is(err, ErrAccountInvalid) {
		t.Fatalf("akun beban salah: %v", err)
	}
	id, err := svc.CreatePrepayment(ctx, cl, in)
	must(err)
	got, err := svc.RunAmortization(ctx, cl, Y+"-02")
	must(err)
	if len(got) != 2 || got[0] != Y+"-01" || got[1] != Y+"-02" {
		t.Fatalf("masa: %v", got)
	}
	if again, err := svc.RunAmortization(ctx, cl, Y+"-02"); err != nil || len(again) != 0 {
		t.Fatalf("ulang: %v %v", again, err)
	}
	list, err := svc.Prepayments(ctx, cl)
	must(err)
	if len(list) != 1 || list[0].Amortized != 66_66 || list[0].Remaining != 33_34 {
		t.Fatalf("setelah 2 bulan: %+v", list)
	}
	if err := svc.DeletePrepayment(ctx, cl, id); !errors.Is(err, ErrInUse) {
		t.Fatalf("hapus setelah dijurnal: %v", err)
	}
	if _, err := svc.RunAmortization(ctx, cl, Y+"-03"); err != nil {
		t.Fatal(err)
	}
	if list, _ = svc.Prepayments(ctx, cl); list[0].Remaining != 0 {
		t.Fatalf("lunas: %+v", list)
	}
	id2, err := svc.CreatePrepayment(ctx, cl, in)
	must(err)
	must(svc.DeletePrepayment(ctx, cl, id2)) // belum dijurnal: boleh dihapus
}

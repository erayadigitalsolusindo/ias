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

func TestStatementFormatValid(t *testing.T) {
	zero, one, two := 0, 1, 2
	ok := StatementFormat{Delimiter: ";", DateFormat: "dmy", HeaderRows: 1, DateCol: 0, DescCol: 1, DebitCol: &two, CreditCol: &one}
	if !ok.valid() {
		t.Fatal("debit+kredit harus sah")
	}
	if f := (StatementFormat{Delimiter: ",", DateFormat: "iso", DescCol: 1, AmountCol: &two}); !f.valid() {
		t.Fatal("kolom jumlah tunggal harus sah")
	}
	for name, f := range map[string]StatementFormat{
		"pembatas":       {Delimiter: "|", DateFormat: "iso", AmountCol: &zero},
		"format tanggal": {Delimiter: ",", DateFormat: "x", AmountCol: &zero},
		"tanpa jumlah":   {Delimiter: ",", DateFormat: "iso"},
		"dua-duanya":     {Delimiter: ",", DateFormat: "iso", AmountCol: &zero, DebitCol: &one, CreditCol: &two},
		"debit saja":     {Delimiter: ",", DateFormat: "iso", DebitCol: &one},
		"kolom negatif":  {Delimiter: ",", DateFormat: "iso", DateCol: -1, AmountCol: &zero},
	} {
		if f.valid() {
			t.Errorf("%s: seharusnya ditolak", name)
		}
	}
}

// Detail bank + saldo awal kas/bank: digabung ke jurnal pembuka draf tanpa menimpa baris akun lain.
func TestBankDetailAndOpening(t *testing.T) {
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
	tk, err := as.LoginEraya(ctx, "http://test", "w42"+sfx, "w42"+sfx+"@example.com", "w42", true)
	if err != nil {
		t.Fatal(err)
	}
	cl, _ := as.ParseAccess(tk.Access)
	_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W42"})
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
	kas, bank, modal := by["1101"], by["1102"], by["3101"]
	ps, err := svc.Periods(ctx, cl)
	must(err)
	d := ps[0].Start
	// saldo awal: kas lalu bank; modal ditambah manual di jurnal pembuka dan harus bertahan.
	must(svc.SetOpeningCash(ctx, cl, kas.ID, OpeningCashInput{Date: d, Amount: 500_00}))
	_, err = svc.SaveOpening(ctx, cl, JournalInput{Date: d, Memo: "Saldo awal", Lines: []Line{{AccountID: kas.ID, Debit: 500_00}, {AccountID: modal.ID, Credit: 500_00}}})
	must(err)
	must(svc.SetOpeningCash(ctx, cl, bank.ID, OpeningCashInput{Date: d, Amount: 1_000_00}))
	must(svc.SetOpeningCash(ctx, cl, kas.ID, OpeningCashInput{Date: d, Amount: 700_00})) // ganti nilai kas
	two, one := 2, 1
	must(svc.SaveBankDetail(ctx, cl, bank.ID, BankDetailInput{BankName: "BCA", AccountNumber: "1234567890", AccountName: "PT W42",
		StatementFormat: &StatementFormat{Delimiter: ";", DateFormat: "dmy", HeaderRows: 1, DescCol: 1, DebitCol: &two, CreditCol: &one}}))
	list, err := svc.BankAccounts(ctx, cl)
	must(err)
	got := map[string]BankAccount{}
	for _, b := range list {
		got[b.Code] = b
	}
	if got["1101"].Opening != 700_00 || got["1102"].Opening != 1_000_00 || got["1102"].BankName != "BCA" || got["1102"].AccountNumber != "1234567890" ||
		got["1102"].StatementFormat == nil || got["1102"].StatementFormat.Delimiter != ";" {
		t.Fatalf("daftar: %+v", got)
	}
	// baris modal tidak tertimpa
	open, err := svc.GetOpening(ctx, cl, ps[0].FiscalYear)
	must(err)
	var hasModal bool
	for _, l := range open.Lines {
		hasModal = hasModal || l.AccountID == modal.ID && l.Credit == 500_00
	}
	if !hasModal {
		t.Fatalf("baris modal hilang: %+v", open)
	}
	// salah: format tak sah, akun bukan kas/bank, jumlah negatif
	bad := &StatementFormat{Delimiter: "|"}
	if err := svc.SaveBankDetail(ctx, cl, bank.ID, BankDetailInput{StatementFormat: bad}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("format salah: %v", err)
	}
	if err := svc.SaveBankDetail(ctx, cl, modal.ID, BankDetailInput{}); !errors.Is(err, ErrAccountInvalid) {
		t.Fatalf("bukan kas/bank: %v", err)
	}
	if err := svc.SetOpeningCash(ctx, cl, bank.ID, OpeningCashInput{Date: d, Amount: -1}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("negatif: %v", err)
	}
}

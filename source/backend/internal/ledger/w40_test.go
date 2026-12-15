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

func TestCheckSubledger(t *testing.T) {
	for _, c := range []struct {
		class, sub, depr string
		group, cash, ok  bool
	}{
		{"asset", "none", "", false, false, true},
		{"asset", "contact", "", false, false, true},
		{"liability", "contact", "", false, false, true},
		{"revenue", "contact", "", false, false, false},
		{"asset", "item", "", false, false, true},
		{"liability", "item", "", false, false, false},
		{"asset", "fixed_asset", "double_declining", false, false, true},
		{"asset", "fixed_asset", "bogus", false, false, false},
		{"asset", "item", "straight_line", false, false, false}, // depresiasi hanya aset tetap
		{"asset", "bank", "", false, true, true},
		{"asset", "bank", "", false, false, false},   // bank wajib akun kas/bank
		{"asset", "contact", "", true, false, false}, // induk tanpa subledger
		{"asset", "zzz", "", false, false, false},
	} {
		if got := checkSubledger(c.class, c.sub, c.depr, c.group, c.cash); got != c.ok {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

// Akun must-have tak bisa dihapus/dinonaktifkan/dikode ulang; akun locked tak bisa diubah; aturan subledger berlaku saat membuat akun.
func TestAccountProtection(t *testing.T) {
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
	owner, err := db.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	cfg := config.Config{SecretKey: make([]byte, 32), WebBaseURL: "http://x"}
	as := auth.New(pool, nopMail{}, cfg)
	cs := company.New(pool, as, nopMail{}, cfg)
	svc := New(cs)
	sfx := time.Now().Format("150405.000000")
	tk, err := as.LoginEraya(ctx, "http://test", "w40"+sfx, "w40"+sfx+"@example.com", "w40", true)
	if err != nil {
		t.Fatal(err)
	}
	cl, _ := as.ParseAccess(tk.Access)
	_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W40"})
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
	is := func(got, want error, msg string) {
		t.Helper()
		if !errors.Is(got, want) {
			t.Fatalf("%s: got %v want %v", msg, got, want)
		}
	}
	must(svc.ApplyTemplate(ctx, cl, "dagang"))
	accts, err := svc.Accounts(ctx, cl)
	must(err)
	by := map[string]Account{}
	for _, a := range accts {
		by[a.Code] = a
	}
	tanah, piutang, beban, modal := by["1401"], by["1201"], by["5201"], by["3101"]
	if !tanah.MustHave || tanah.Subledger != "fixed_asset" || tanah.DeprMethod != nil || by["1402"].DeprMethod == nil || *by["1402"].DeprMethod != "straight_line" ||
		piutang.Subledger != "contact" || beban.MustHave || modal.MustHave {
		t.Fatalf("metadata templat: %+v %+v", tanah, by["1402"])
	}
	// must-have: tak bisa dihapus, dinonaktifkan, dikode ulang; nama boleh diubah.
	is(svc.DeleteAccount(ctx, cl, tanah.ID), ErrAccountLocked, "hapus must-have")
	no := false
	is(svc.UpdateAccount(ctx, cl, tanah.ID, AccountInput{Code: tanah.Code, Name: tanah.Name, ParentID: tanah.ParentID, Active: &no}), ErrAccountLocked, "nonaktifkan must-have")
	is(svc.UpdateAccount(ctx, cl, tanah.ID, AccountInput{Code: "1499", Name: tanah.Name, ParentID: tanah.ParentID}), ErrAccountLocked, "kode ulang must-have")
	must(svc.UpdateAccount(ctx, cl, tanah.ID, AccountInput{Code: tanah.Code, Name: "Tanah & Lahan", ParentID: tanah.ParentID}))
	// akun biasa tetap bebas dihapus.
	must(svc.DeleteAccount(ctx, cl, by["5207"].ID))
	// locked: tak bisa diubah sama sekali (diset pemilik; warisan COA grup menyusul di Paket 5).
	if _, err := owner.Exec(ctx, `UPDATE gl_accounts SET locked = true WHERE id = $1`, beban.ID); err != nil {
		t.Fatal(err)
	}
	is(svc.UpdateAccount(ctx, cl, beban.ID, AccountInput{Code: beban.Code, Name: "ganti", ParentID: beban.ParentID}), ErrAccountLocked, "ubah locked")
	is(svc.DeleteAccount(ctx, cl, beban.ID), ErrAccountLocked, "hapus locked")
	// subledger saat membuat akun.
	_, err = svc.CreateAccount(ctx, cl, AccountInput{Code: "1601", Name: "Kendaraan", Class: "asset", ParentID: tanah.ParentID, Subledger: "fixed_asset", DeprMethod: "sum_of_years"})
	must(err)
	_, err = svc.CreateAccount(ctx, cl, AccountInput{Code: "1602", Name: "X", Class: "asset", ParentID: tanah.ParentID, Subledger: "item", DeprMethod: "straight_line"})
	is(err, ErrInvalid, "depresiasi di non-aset tetap")
	_, err = svc.CreateAccount(ctx, cl, AccountInput{Code: "5999", Name: "X", Class: "expense", Subledger: "contact"})
	is(err, ErrInvalid, "subledger kontak di beban")
}

// Group-company: nama grup wajib, COA bawaan terkunci; perusahaan single tidak terkunci.
func TestGroupCompanyCOA(t *testing.T) {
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
	tk, err := as.LoginEraya(ctx, "http://test", "w40g"+sfx, "w40g"+sfx+"@example.com", "w40g", true)
	if err != nil {
		t.Fatal(err)
	}
	cl, _ := as.ParseAccess(tk.Access)
	for _, bad := range []company.CompanyInput{
		{Name: "G", CompanyType: "group"},                               // nama grup wajib
		{Name: "S", CompanyType: "single", GroupCompanyName: "Grup X"},  // single tak boleh bernama grup
		{Name: "Z", CompanyType: "holding", GroupCompanyName: "Grup X"}, // tipe tak dikenal
	} {
		if _, _, err := cs.Create(ctx, cl, bad); !errors.Is(err, company.ErrInvalid) {
			t.Fatalf("%+v: got %v", bad, err)
		}
	}
	mk := func(in company.CompanyInput) auth.Claims {
		co, access, err := cs.Create(ctx, cl, in)
		if err != nil {
			t.Fatal(err)
		}
		if co.CompanyType != in.CompanyType && !(in.CompanyType == "" && co.CompanyType == "single") {
			t.Fatalf("tipe: %+v", co)
		}
		c, _ := as.ParseAccess(access)
		return c
	}
	g := mk(company.CompanyInput{Name: "PT Anak Grup", CompanyType: "group", GroupCompanyName: "Grup Eraya"})
	s := mk(company.CompanyInput{Name: "PT Mandiri"})
	for _, c := range []auth.Claims{g, s} {
		if err := svc.ApplyTemplate(ctx, c, "dagang"); err != nil {
			t.Fatal(err)
		}
	}
	locked := func(c auth.Claims) (n, total int, extra Account) {
		accts, err := svc.Accounts(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range accts {
			total++
			if a.Locked {
				n++
			}
		}
		id, err := svc.CreateAccount(ctx, c, AccountInput{Code: "5990", Name: "Beban Tambahan", Class: "expense"}) // akun tambahan tetap bebas
		if err != nil {
			t.Fatal(err)
		}
		accts, _ = svc.Accounts(ctx, c)
		for _, a := range accts {
			if a.ID == id {
				extra = a
			}
		}
		return
	}
	if n, total, extra := locked(g); n != total || extra.Locked {
		t.Fatalf("group: terkunci %d dari %d, akun tambahan locked=%v", n, total, extra.Locked)
	}
	if n, _, _ := locked(s); n != 0 {
		t.Fatalf("single: %d akun terkunci", n)
	}
	accts, _ := svc.Accounts(ctx, g)
	for _, a := range accts {
		if a.Code == "5207" { // akun daun non-must-have: hanya terkunci karena warisan grup
			if err := svc.DeleteAccount(ctx, g, a.ID); !errors.Is(err, ErrAccountLocked) {
				t.Fatalf("hapus akun grup: %v", err)
			}
			return
		}
	}
	t.Fatal("akun 5207 tidak ditemukan")
}

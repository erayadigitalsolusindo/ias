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

// Kas/bank W7: penerimaan, pengeluaran, transfer lewat role aplikasi (RLS berlaku).
func TestBanking(t *testing.T) {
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

	mk := func(name string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "w8"+name+sfx, "w8"+name+sfx+"@example.com", name, true)
		if err != nil {
			t.Fatal(err)
		}
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W8 " + name})
		if err != nil {
			t.Fatal(err)
		}
		cl, _ = as.ParseAccess(access)
		return cl
	}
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
	a, b := mk("a"), mk("b")
	must(svc.ApplyTemplate(ctx, a, "dagang"))
	accts, err := svc.Accounts(ctx, a)
	must(err)
	byCode := map[string]Account{}
	for _, x := range accts {
		byCode[x.Code] = x
	}
	kas, bank, pend, beban := byCode["1101"], byCode["1102"], byCode["4101"], byCode["5201"]
	if kas.ID == uuid.Nil || bank.ID == uuid.Nil || pend.ID == uuid.Nil || beban.ID == uuid.Nil || !kas.IsCashBank {
		t.Fatalf("templat tak terduga: kas=%+v bank=%+v", kas, bank)
	}
	if !bank.IsCashBank { // templat menandai kas; bank diaktifkan di sini untuk uji transfer
		yes := true
		must(svc.UpdateAccount(ctx, a, bank.ID, AccountInput{Code: bank.Code, Name: bank.Name, Class: "asset", IsCashBank: true, Active: &yes}))
	}
	ps, err := svc.Periods(ctx, a)
	must(err)
	jan := ps[0]
	day := func(p Period, d int) string {
		return p.Start[:8] + map[bool]string{true: "0", false: ""}[d < 10] + itoa(d)
	}

	// Penerimaan 100, pengeluaran 30, transfer 20: saldo dan jurnal posted.
	n1, err := svc.Receipt(ctx, a, BankEntryInput{Date: day(jan, 5), Memo: "jual tunai", Amount: 100_00, CashAccountID: kas.ID, AccountID: pend.ID})
	must(err)
	if n1 == "" {
		t.Fatal("penerimaan tanpa nomor jurnal")
	}
	_, err = svc.Payment(ctx, a, BankEntryInput{Date: day(jan, 6), Amount: 30_00, CashAccountID: kas.ID, AccountID: beban.ID})
	must(err)
	_, err = svc.Transfer(ctx, a, TransferInput{Date: day(jan, 7), Amount: 20_00, FromAccountID: kas.ID, ToAccountID: bank.ID})
	must(err)

	bal, err := svc.CashAccounts(ctx, a)
	must(err)
	got := map[string]Money{}
	for _, c := range bal {
		got[c.Code] = c.Balance
	}
	if got["1101"] != 50_00 || got["1102"] != 20_00 {
		t.Fatalf("saldo kas/bank salah: %+v", got)
	}
	// Melihat daftar akun kas/bank menuntaskan langkah onboarding "bank".
	_, steps, err := cs.Get(ctx, a)
	must(err)
	bankDone := false
	for _, st := range steps {
		if st.Step == "bank" {
			bankDone = st.DoneAt != nil
		}
	}
	if !bankDone {
		t.Fatalf("langkah onboarding bank belum tuntas: %+v", steps)
	}

	// Aturan: akun lawan tidak boleh akun kas/bank, transfer harus beda akun, jumlah > 0.
	_, err = svc.Receipt(ctx, a, BankEntryInput{Date: day(jan, 8), Amount: 1_00, CashAccountID: kas.ID, AccountID: bank.ID})
	is(err, ErrAccountInvalid, "penerimaan dengan akun kas sebagai lawan")
	_, err = svc.Transfer(ctx, a, TransferInput{Date: day(jan, 8), Amount: 1_00, FromAccountID: kas.ID, ToAccountID: kas.ID})
	is(err, ErrInvalid, "transfer ke akun yang sama")
	_, err = svc.Receipt(ctx, a, BankEntryInput{Date: day(jan, 8), Amount: 0, CashAccountID: kas.ID, AccountID: pend.ID})
	is(err, ErrInvalid, "jumlah nol")
	_, err = svc.Receipt(ctx, a, BankEntryInput{Date: "", Amount: 1_00, CashAccountID: kas.ID, AccountID: pend.ID})
	is(err, ErrInvalid, "tanggal kosong")

	// Rekonsiliasi: saldo buku, pernyataan rekening koran, tanda baris, riwayat.
	rec, err := svc.Reconciliation(ctx, a, kas.ID, "", day(jan, 31))
	must(err)
	if rec.BookBalance != 50_00 || rec.StatementBalance != nil || len(rec.Lines) != 3 {
		t.Fatalf("rekonsiliasi awal: %+v", rec)
	}
	if rec.Lines[0].Balance != 50_00 {
		t.Fatalf("saldo berjalan baris terakhir: %+v", rec.Lines[0])
	}
	stmtID, err := svc.SaveReconciliation(ctx, a, ReconInput{AccountID: kas.ID, AsOf: day(jan, 31), StatementBalance: 55_00, Note: "koran Jan", Marked: []uuid.UUID{rec.Lines[0].JournalID}})
	must(err)
	rec2, err := svc.Reconciliation(ctx, a, kas.ID, "", day(jan, 31))
	must(err)
	if rec2.StatementID == nil || *rec2.StatementID != stmtID || rec2.StatementBalance == nil || *rec2.StatementBalance != 55_00 || rec2.Difference == nil || *rec2.Difference != 5_00 || rec2.MarkedCount != 1 {
		t.Fatalf("rekonsiliasi tersimpan: %+v", rec2)
	}
	stmts, err := svc.Statements(ctx, a, kas.ID)
	must(err)
	if len(stmts) != 1 || stmts[0].ClosingBalance != 55_00 {
		t.Fatalf("riwayat rekonsiliasi: %+v", stmts)
	}
	_, err = svc.SaveReconciliation(ctx, a, ReconInput{AccountID: pend.ID, AsOf: day(jan, 31), StatementBalance: 1_00})
	is(err, ErrAccountInvalid, "rekonsiliasi akun non-kas")
	_, err = svc.SaveReconciliation(ctx, a, ReconInput{AccountID: kas.ID, AsOf: "", StatementBalance: 1_00})
	is(err, ErrInvalid, "rekonsiliasi tanpa tanggal")
	_, err = svc.SaveReconciliation(ctx, a, ReconInput{AccountID: kas.ID, AsOf: day(jan, 31), StatementBalance: 1_00, Marked: []uuid.UUID{uuid.New()}})
	is(err, ErrInvalid, "tanda jurnal asing")
	_, err = svc.Reconciliation(ctx, b, kas.ID, "", day(jan, 31))
	is(err, ErrAccountInvalid, "rekonsiliasi akun tenant lain")

	// RLS: akun perusahaan A tidak bisa dipakai dari perusahaan B.
	must(svc.ApplyTemplate(ctx, b, "jasa"))
	_, err = svc.Receipt(ctx, b, BankEntryInput{Date: day(jan, 9), Amount: 1_00, CashAccountID: kas.ID, AccountID: pend.ID})
	is(err, ErrAccountInvalid, "akun A dipakai tenant B")

	// Periode tertutup menolak transaksi kas/bank baru.
	must(closeFlow(ctx, svc, a, a, jan.ID))
	_, err = svc.Receipt(ctx, a, BankEntryInput{Date: day(jan, 10), Amount: 5_00, CashAccountID: kas.ID, AccountID: pend.ID})
	is(err, ErrPeriodClosed, "penerimaan di periode tertutup")

	// Izin: staf punya banking.create; setelah dicabut, penerimaan ditolak.
	stk, err := as.LoginEraya(ctx, "http://test", "w8staff"+sfx, "w8staff"+sfx+"@example.com", "staff", true)
	must(err)
	staffCl, _ := as.ParseAccess(stk.Access)
	staffCl.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'staff'`, a.Company, staffCl.Account)
		return err
	}))
	feb := ps[1]
	if _, err := svc.Receipt(ctx, staffCl, BankEntryInput{Date: day(feb, 2), Amount: 1_00, CashAccountID: kas.ID, AccountID: pend.ID}); err != nil {
		t.Fatalf("staf (punya banking.create) ditolak: %v", err)
	}
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE role_id = (SELECT id FROM roles WHERE company_id = $1 AND key = 'staff') AND (module = 'banking' OR module LIKE 'banking.%') AND action = 'create'`, a.Company)
		return err
	}))
	_, err = svc.Receipt(ctx, staffCl, BankEntryInput{Date: day(feb, 3), Amount: 1_00, CashAccountID: kas.ID, AccountID: pend.ID})
	is(err, company.ErrForbidden, "staf tanpa banking.create")
}

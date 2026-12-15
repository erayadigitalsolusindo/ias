package ledger

import (
	"context"
	"errors"
	"fmt"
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

type nopMail struct{}

func (nopMail) Send(context.Context, string, string, string) error { return nil }

// Needs PostgreSQL (TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL); skipped otherwise.
func TestLedgerFlow(t *testing.T) {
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
		tk, err := as.LoginEraya(ctx, "http://test", "led"+name+sfx, "led"+name+sfx+"@example.com", name, true)
		if err != nil {
			t.Fatal(err)
		}
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT " + name})
		if err != nil {
			t.Fatal(err)
		}
		cl, _ = as.ParseAccess(access)
		return cl
	}
	a, b := mk("a"), mk("b")
	// member adds a fresh account to company A with the given role key (as an invited member would be).
	member := func(key string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "led"+key+sfx, "led"+key+sfx+"@example.com", key, true)
		if err != nil {
			t.Fatal(err)
		}
		cl, _ := as.ParseAccess(tk.Access)
		cl.Company = a.Company
		if err := db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = $3`, a.Company, cl.Account, key)
			return err
		}); err != nil {
			t.Fatal(err)
		}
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

	// periode tahun berjalan terbentuk saat perusahaan dibuat; langkah onboarding period selesai
	ps, err := svc.Periods(ctx, a)
	if err != nil || len(ps) != 12 || ps[0].Status != "open" {
		t.Fatalf("periods: %d %v", len(ps), err)
	}
	// templat COA: sekali saja, mengisi onboarding coa
	must(svc.ApplyTemplate(ctx, a, "dagang"))
	is(svc.ApplyTemplate(ctx, a, "jasa"), ErrCOANotEmpty, "template twice")
	must(svc.ApplyTemplate(ctx, b, "jasa"))
	_, steps, _ := cs.Get(ctx, a)
	for _, s := range steps {
		if (s.Step == "coa" || s.Step == "period") && s.DoneAt == nil {
			t.Fatalf("onboarding %s not done", s.Step)
		}
	}
	accts, _ := svc.Accounts(ctx, a)
	byCode := map[string]Account{}
	for _, x := range accts {
		byCode[x.Code] = x
	}
	kas, pend, grp := byCode["1101"], byCode["4101"], byCode["1000"]
	bAccts, _ := svc.Accounts(ctx, b)
	if len(bAccts) == 0 || len(bAccts) >= len(accts) {
		t.Fatalf("A=%d B=%d accounts", len(accts), len(bAccts))
	}
	if kas.NormalBalance != "debit" || pend.NormalBalance != "credit" || !kas.IsCashBank {
		t.Fatalf("bad account derive %+v %+v", kas, pend)
	}
	// aturan COA: kode unik, induk harus grup sekelas, grup berisi anak tak bisa dihapus
	_, err = svc.CreateAccount(ctx, a, AccountInput{Code: "1101", Name: "dup", Class: "asset"})
	if !company.IsUniqueViolation(err) {
		t.Fatalf("dup code: %v", err)
	}
	_, err = svc.CreateAccount(ctx, a, AccountInput{Code: "9999", Name: "x", Class: "asset", ParentID: &pend.ID})
	is(err, ErrInvalid, "parent not group/same class")
	is(svc.DeleteAccount(ctx, a, grp.ID), ErrAccountInUse, "delete group with children")
	// akun milik perusahaan lain tidak dapat dipakai / dilihat
	is(svc.UpdateAccount(ctx, b, kas.ID, AccountInput{Code: "1101", Name: "hack"}), ErrNotFound, "cross-tenant account edit")

	today := time.Now().Format("2006-01-02")
	line := func(acct uuid.UUID, d, c Money) Line { return Line{AccountID: acct, Debit: d, Credit: c} }
	jid, err := svc.CreateJournal(ctx, a, JournalInput{Date: today, Memo: "modal", Lines: []Line{line(kas.ID, 500000, 0), line(pend.ID, 0, 400000)}})
	must(err)
	// draf boleh diubah; posting ditolak bila tidak seimbang
	_, err = svc.PostJournal(ctx, a, jid)
	is(err, ErrUnbalanced, "unbalanced post")
	must(svc.UpdateJournal(ctx, a, jid, JournalInput{Date: today, Memo: "modal", Lines: []Line{line(kas.ID, 500000, 0), line(pend.ID, 0, 500000)}}))
	// akun perusahaan lain di baris jurnal ditolak
	_, err = svc.CreateJournal(ctx, a, JournalInput{Date: today, Lines: []Line{line(bAccts[0].ID, 1, 0), line(kas.ID, 0, 1)}})
	is(err, ErrAccountInvalid, "foreign account in line")
	// izin: peran viewer tidak bisa posting
	viewer := member("viewer")
	_, err = svc.PostJournal(ctx, viewer, jid)
	is(err, company.ErrForbidden, "viewer posts")
	_, err = svc.CreateJournal(ctx, viewer, JournalInput{Date: today, Lines: []Line{line(kas.ID, 1, 0), line(pend.ID, 0, 1)}})
	is(err, company.ErrForbidden, "viewer creates")

	// izin efektif (GET /api/me/permissions): owner boleh posting, viewer tidak
	hasPerm := func(cl auth.Claims, m, act string) bool {
		_, ps, err := as.Permissions(ctx, cl)
		must(err)
		for _, p := range ps {
			if p["module"] == m && p["action"] == act {
				return true
			}
		}
		return false
	}
	if !hasPerm(a, "journal", "approve") || hasPerm(viewer, "journal", "approve") || !hasPerm(viewer, "journal", "view") {
		t.Fatal("effective permissions wrong")
	}

	no, err := svc.PostJournal(ctx, a, jid)
	must(err)
	if want := fmt.Sprintf("JU/%d/0001", time.Now().Year()); no != want {
		t.Fatalf("number %s want %s", no, want)
	}
	// posted immutable: service ...
	is(svc.UpdateJournal(ctx, a, jid, JournalInput{Date: today, Lines: []Line{line(kas.ID, 1, 0), line(pend.ID, 0, 1)}}), ErrJournalPosted, "edit posted")
	is(svc.DeleteJournal(ctx, a, jid), ErrJournalPosted, "delete posted")
	_, err = svc.PostJournal(ctx, a, jid)
	is(err, ErrJournalPosted, "post twice")
	// ... dan DB (siak_app): UPDATE/DELETE jurnal & baris posted, INSERT baris ke jurnal posted, INSERT langsung posted
	for _, q := range []string{
		`UPDATE journals SET memo = 'x'`, `DELETE FROM journals`, `UPDATE journal_lines SET debit = 9`, `DELETE FROM journal_lines`,
		fmt.Sprintf(`INSERT INTO journal_lines (journal_id, company_id, line_no, account_id, debit) VALUES ('%s','%s',99,'%s',1)`, jid, a.Company, kas.ID),
	} {
		var n int64
		err := db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, q)
			n = tag.RowsAffected()
			return err
		})
		if err == nil && n != 0 {
			t.Fatalf("DB allowed on posted journal: %s (rows=%d)", q, n)
		}
	}
	// akun berjurnal: tidak boleh dihapus; kode terkunci; nonaktif boleh, lalu jurnal baru ke akun itu tidak bisa diposting
	is(svc.DeleteAccount(ctx, a, kas.ID), ErrAccountInUse, "delete used account")
	is(svc.UpdateAccount(ctx, a, kas.ID, AccountInput{Code: "1111", Name: kas.Name, ParentID: kas.ParentID, IsCashBank: true}), ErrAccountInUse, "recode used account")
	off := false
	// Kas must-have tak boleh dinonaktifkan; pakai akun pendapatan biasa.
	is(svc.UpdateAccount(ctx, a, kas.ID, AccountInput{Code: kas.Code, Name: kas.Name, ParentID: kas.ParentID, IsCashBank: true, Active: &off}), ErrAccountLocked, "nonaktifkan must-have")
	must(svc.UpdateAccount(ctx, a, pend.ID, AccountInput{Code: pend.Code, Name: pend.Name, ParentID: pend.ParentID, Active: &off}))
	j2, _ := svc.CreateJournal(ctx, a, JournalInput{Date: today, Lines: []Line{line(kas.ID, 5, 0), line(pend.ID, 0, 5)}})
	_, err = svc.PostJournal(ctx, a, j2)
	is(err, ErrAccountInvalid, "post to inactive account")
	// periode: tanggal di luar periode yang ada, lalu periode tertutup (ditutup lewat owner; UI tutup buku = W5)
	on := true
	must(svc.UpdateAccount(ctx, a, pend.ID, AccountInput{Code: pend.Code, Name: pend.Name, ParentID: pend.ParentID, Active: &on}))
	must(svc.UpdateJournal(ctx, a, j2, JournalInput{Date: "2005-01-15", Lines: []Line{line(kas.ID, 5, 0), line(pend.ID, 0, 5)}}))
	_, err = svc.PostJournal(ctx, a, j2)
	is(err, ErrNoPeriod, "no period")
	must(svc.GeneratePeriods(ctx, a, 2005))
	owner, err := db.Connect(ctx, ownerDSN)
	must(err)
	defer owner.Close()
	_, err = owner.Exec(ctx, `UPDATE accounting_periods SET status='closed' WHERE company_id=$1 AND start_date='2005-01-01'`, a.Company)
	must(err)
	_, err = svc.PostJournal(ctx, a, j2)
	is(err, ErrPeriodClosed, "closed period")
	// jurnal draf bisa dihapus; log aktivitas mencatat posting
	must(svc.DeleteJournal(ctx, a, j2))
	act, _ := cs.Activity(ctx, a, company.ActivityFilter{Limit: 100})
	seen := map[string]bool{}
	for _, x := range act {
		seen[x.Action] = true
	}
	for _, w := range []string{"coa.template", "journal.create", "journal.post", "journal.delete", "period.generate"} {
		if !seen[w] {
			t.Fatalf("activity missing %s", w)
		}
	}
	// paginasi keyset: 3 jurnal, halaman 2
	for i := 0; i < 3; i++ {
		_, err := svc.CreateJournal(ctx, a, JournalInput{Date: today, Lines: []Line{line(kas.ID, 1, 0), line(pend.ID, 0, 1)}})
		must(err)
	}
	p1, next, err := svc.ListJournals(ctx, a, JournalFilter{Limit: 2})
	must(err)
	p2, _, err := svc.ListJournals(ctx, a, JournalFilter{Cursor: next, Limit: 2})
	must(err)
	if len(p1) != 2 || next == "" || len(p2) != 2 || p1[1].ID == p2[0].ID {
		t.Fatalf("pagination p1=%d p2=%d next=%q", len(p1), len(p2), next)
	}
	// filter: kata kunci (% bukan wildcard) dan rentang tanggal inklusif
	_, err = svc.CreateJournal(ctx, a, JournalInput{Date: today, Memo: "Sewa 50% kantor", Lines: []Line{line(kas.ID, 1, 0), line(pend.ID, 0, 1)}})
	must(err)
	for f, want := range map[JournalFilter]int{
		{Q: "sewa 50%", From: today, To: today}: 1,
		{Q: "sewa%kantor"}:                      0,
		{Q: "sewa", From: "2999-01-01"}:         0,
		{Q: "sewa", To: "2000-01-01"}:           0,
	} {
		l, _, err := svc.ListJournals(ctx, a, f)
		must(err)
		if len(l) != want {
			t.Fatalf("filter %+v: got %d want %d", f, len(l), want)
		}
	}
	_, _, err = svc.ListJournals(ctx, a, JournalFilter{From: "bukan-tanggal"})
	is(err, ErrInvalid, "bad filter date")
	// isolasi RLS: perusahaan B tidak melihat satu pun baris A; tanpa konteks perusahaan = kosong
	for _, tbl := range []string{"gl_accounts", "accounting_periods", "doc_sequences", "journals", "journal_lines"} {
		var own, other, none int
		must(db.WithCompany(ctx, pool, b.Company, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+tbl+` WHERE company_id = $1`, a.Company).Scan(&other); err != nil {
				return err
			}
			return tx.QueryRow(ctx, `SELECT count(*) FROM `+tbl+` WHERE company_id = $1`, b.Company).Scan(&own)
		}))
		must(pool.QueryRow(ctx, `SELECT count(*) FROM `+tbl).Scan(&none))
		if other != 0 || none != 0 {
			t.Fatalf("%s leaks: other=%d none=%d", tbl, other, none)
		}
		if tbl != "journals" && tbl != "journal_lines" && tbl != "doc_sequences" && own == 0 {
			t.Fatalf("%s empty for own company", tbl)
		}
	}
	jb, err := svc.GetJournal(ctx, b, jid)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("B reads A journal: %v %+v", err, jb)
	}
}

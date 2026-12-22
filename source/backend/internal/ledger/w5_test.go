package ledger

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
)

// Needs PostgreSQL (TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL); skipped otherwise.
func TestW5Flow(t *testing.T) {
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
		tk, err := as.LoginEraya(ctx, "http://test", "w5"+name+sfx, "w5"+name+sfx+"@example.com", name, true)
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
	member := func(key string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "w5"+key+sfx, "w5"+key+sfx+"@example.com", key, true)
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
	must(svc.ApplyTemplate(ctx, a, "dagang"))
	must(svc.ApplyTemplate(ctx, b, "jasa"))
	accts, _ := svc.Accounts(ctx, a)
	byClass := map[string]Account{}
	byCode := map[string]Account{}
	for _, x := range accts {
		byCode[x.Code] = x
		if !x.IsGroup {
			byClass[x.Class] = x
		}
	}
	kas, pend, modal := byCode["1101"], byCode["4101"], byClass["equity"]
	bAccts, _ := svc.Accounts(ctx, b)
	ps, err := svc.Periods(ctx, a)
	if err != nil || len(ps) != 12 {
		t.Fatalf("periods %d %v", len(ps), err)
	}
	jan, feb := ps[0], ps[1]
	day := func(p Period, d int) string {
		return p.Start[:8] + map[bool]string{true: "0", false: ""}[d < 10] + itoa(d)
	}
	line := func(acct uuid.UUID, d, c Money) Line { return Line{AccountID: acct, Debit: d, Credit: c} }
	pair := func(n Money) []Line { return []Line{line(kas.ID, n, 0), line(pend.ID, 0, n)} }
	draft := func(date string, n Money) uuid.UUID {
		id, err := svc.CreateJournal(ctx, a, JournalInput{Date: date, Memo: "t", Lines: pair(n)})
		must(err)
		return id
	}
	staff, viewer, acc := member("staff"), member("viewer"), member("accountant")

	// ---- saldo awal ----
	op := func(date string, l ...Line) JournalInput { return JournalInput{Date: date, Lines: l} }
	_, err = svc.SaveOpening(ctx, a, op(day(feb, 1), line(kas.ID, 1000, 0), line(modal.ID, 0, 1000)))
	is(err, ErrOpeningPeriod, "opening outside first period")
	oid, err := svc.SaveOpening(ctx, a, op(day(jan, 1), line(kas.ID, 1000, 0), line(modal.ID, 0, 900)))
	must(err)
	is(svc.UpdateJournal(ctx, a, oid, op(day(jan, 1), line(kas.ID, 1, 0), line(modal.ID, 0, 1))), ErrInvalid, "update opening via generic path")
	_, err = svc.PostJournal(ctx, a, oid)
	is(err, ErrUnbalanced, "unbalanced opening")
	oid2, err := svc.SaveOpening(ctx, a, op(day(jan, 1), line(kas.ID, 1000, 0), line(pend.ID, 0, 1000)))
	must(err)
	if oid2 != oid {
		t.Fatal("opening must be replaced, not duplicated")
	}
	_, err = svc.PostJournal(ctx, a, oid)
	is(err, ErrAccountInvalid, "revenue account in opening")
	_, err = svc.SaveOpening(ctx, viewer, op(day(jan, 1), line(kas.ID, 1, 0), line(modal.ID, 0, 1)))
	is(err, company.ErrForbidden, "viewer saves opening")
	_, err = svc.SaveOpening(ctx, a, op(day(jan, 1), line(kas.ID, 1000, 0), line(modal.ID, 0, 1000)))
	must(err)
	_, err = svc.PostJournal(ctx, a, oid)
	must(err)
	_, err = svc.SaveOpening(ctx, a, op(day(jan, 1), line(kas.ID, 1, 0), line(modal.ID, 0, 1)))
	is(err, ErrJournalPosted, "opening after posted")
	oj, err := svc.GetOpening(ctx, a, jan.FiscalYear)
	if err != nil || oj == nil || oj.Kind != "opening" || oj.Status != "posted" {
		t.Fatalf("get opening %+v %v", oj, err)
	}
	if nj, _ := svc.GetOpening(ctx, b, jan.FiscalYear); nj != nil {
		t.Fatal("B sees A's opening")
	}

	// ---- jurnal balik ----
	orig := draft(day(feb, 10), 500)
	_, err = svc.ReverseJournal(ctx, a, orig, day(feb, 11))
	is(err, ErrNotPosted, "reverse draft")
	_, err = svc.PostJournal(ctx, a, orig)
	must(err)
	_, err = svc.ReverseJournal(ctx, viewer, orig, day(feb, 11))
	is(err, company.ErrForbidden, "viewer reverses")
	_, err = svc.ReverseJournal(ctx, b, orig, day(feb, 11))
	is(err, ErrNotFound, "cross-tenant reverse")
	rid, err := svc.ReverseJournal(ctx, a, orig, day(feb, 11))
	must(err)
	_, err = svc.ReverseJournal(ctx, a, orig, day(feb, 12))
	is(err, ErrAlreadyReversed, "reverse twice")
	rj, _ := svc.GetJournal(ctx, a, rid)
	if rj.Kind != "reversal" || rj.Status != "draft" || rj.ReversesID == nil || *rj.ReversesID != orig || rj.Date != day(feb, 11) ||
		len(rj.Lines) != 2 || rj.Lines[0].Credit != 500 || rj.Lines[0].Debit != 0 || rj.Lines[1].Debit != 500 || !strings.HasPrefix(rj.Memo, "Pembalik JU/") {
		t.Fatalf("reversal wrong: %+v", rj)
	}
	if oj, _ := svc.GetJournal(ctx, a, orig); oj.ReversedBy == nil || *oj.ReversedBy != rid {
		t.Fatal("reversed_by not set")
	}
	// DB: satu pembalik per jurnal juga dijaga indeks unik; kind/tautan konsisten
	for q, want := range map[string]bool{
		`INSERT INTO journals (company_id, journal_date, kind, reverses_id) SELECT company_id, journal_date, 'reversal', id FROM journals WHERE id = '` + orig.String() + `'`: false,
		`INSERT INTO journals (company_id, journal_date, kind) SELECT company_id, journal_date, 'reversal' FROM journals WHERE id = '` + orig.String() + `'`:                  false,
	} {
		err := db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error { _, err := tx.Exec(ctx, q); return err })
		if (err == nil) != want {
			t.Fatalf("DB accepted second/ill-formed reversal: %s", q)
		}
	}
	_, err = svc.PostJournal(ctx, a, rid)
	must(err)

	// ---- posting massal: sebagian gagal, sisanya tetap terposting ----
	g1, g2 := draft(day(feb, 15), 10), draft(day(feb, 16), 20)
	bad, err := svc.CreateJournal(ctx, a, JournalInput{Date: day(feb, 17), Lines: []Line{line(kas.ID, 5, 0), line(pend.ID, 0, 4)}})
	must(err)
	res, err := svc.PostBulk(ctx, a, []uuid.UUID{g1, bad, g2, g1, uuid.New()})
	must(err)
	if len(res) != 4 || res[0].Number == "" || res[1].Error != "JOURNAL_UNBALANCED" || res[2].Number == "" || res[3].Error != "not_found" {
		t.Fatalf("bulk %+v", res)
	}
	if j, _ := svc.GetJournal(ctx, a, g2); j.Status != "posted" {
		t.Fatal("valid journal after a failure must still be posted")
	}
	if j, _ := svc.GetJournal(ctx, a, bad); j.Status != "draft" {
		t.Fatal("failed journal must stay draft")
	}
	res, err = svc.PostBulk(ctx, viewer, []uuid.UUID{bad})
	if err != nil || res[0].Error != "forbidden" {
		t.Fatalf("viewer bulk %+v %v", res, err)
	}
	_, err = svc.PostBulk(ctx, a, nil)
	is(err, ErrInvalid, "empty bulk")
	_, err = svc.PostBulk(ctx, a, make([]uuid.UUID, maxBulk+1))
	is(err, ErrInvalid, "oversize bulk")
	must(svc.DeleteJournal(ctx, a, bad))

	// ---- templat ----
	tin := TemplateInput{Name: "Setoran", Memo: "setor", Lines: []TplLine{{AccountID: kas.ID, Side: "debit", Amount: 100}, {AccountID: pend.ID, Side: "credit"}}}
	tid, err := svc.CreateTemplate(ctx, a, tin)
	must(err)
	_, err = svc.CreateTemplate(ctx, a, tin)
	if !company.IsUniqueViolation(err) {
		t.Fatalf("dup template name: %v", err)
	}
	_, err = svc.CreateTemplate(ctx, viewer, TemplateInput{Name: "x", Lines: tin.Lines})
	is(err, company.ErrForbidden, "viewer creates template")
	_, err = svc.CreateTemplate(ctx, b, TemplateInput{Name: "x", Lines: tin.Lines})
	is(err, ErrAccountInvalid, "template with foreign account")
	_, err = svc.CreateTemplate(ctx, a, TemplateInput{Name: "y", Lines: []TplLine{{AccountID: kas.ID, Side: "left"}}})
	is(err, ErrInvalid, "bad side")
	tl, _ := svc.Templates(ctx, a)
	if len(tl) != 1 || len(tl[0].Lines) != 2 || tl[0].Lines[0].Amount != 100 || tl[0].Lines[1].Side != "credit" {
		t.Fatalf("templates %+v", tl)
	}
	if bl, _ := svc.Templates(ctx, b); len(bl) != 0 {
		t.Fatal("B sees A's templates")
	}
	is(svc.DeleteTemplate(ctx, b, tid), ErrNotFound, "cross-tenant template delete")
	is(svc.DeleteTemplate(ctx, viewer, tid), company.ErrForbidden, "viewer deletes template")
	must(svc.DeleteTemplate(ctx, a, tid))

	// ---- prefix nomor ----
	for _, p := range []string{"", "a b", "ABCDEFGHIJK", "JU/1"} {
		is(svc.SetJournalPrefix(ctx, a, p), ErrInvalid, "prefix "+p)
	}
	is(svc.SetJournalPrefix(ctx, staff, "AB"), company.ErrForbidden, "staff sets prefix")
	must(svc.SetJournalPrefix(ctx, a, "AB-1"))
	if p, _ := svc.JournalPrefix(ctx, a); p != "AB-1" {
		t.Fatal(p)
	}
	if p, _ := svc.JournalPrefix(ctx, b); p != "JU" {
		t.Fatalf("B prefix %q", p)
	}
	pj := draft(day(feb, 18), 1)
	no, err := svc.PostJournal(ctx, a, pj)
	must(err)
	if !strings.HasPrefix(no, "AB-1/") {
		t.Fatalf("number %s", no)
	}
	if j, _ := svc.GetJournal(ctx, a, g1); !strings.HasPrefix(*j.Number, "JU/") {
		t.Fatalf("old number changed: %s", *j.Number)
	}

	// ---- tutup buku / buka kembali ----
	is(closeFlow(ctx, svc, a, acc, feb.ID), ErrPeriodOrder, "close out of order")
	d1 := draft(day(jan, 20), 1)
	is(closeFlow(ctx, svc, a, acc, jan.ID), ErrPeriodDrafts, "close with drafts")
	must(svc.DeleteJournal(ctx, a, d1))
	is(closeFlow(ctx, svc, staff, staff, jan.ID), company.ErrForbidden, "staff closes")
	is(closeFlow(ctx, svc, b, b, jan.ID), ErrNotFound, "cross-tenant close")
	must(closeFlow(ctx, svc, a, acc, jan.ID))
	is(closeFlow(ctx, svc, a, acc, jan.ID), ErrConflict, "close twice")
	// jalur yang tidak boleh menembus periode tertutup: buat draf, ubah tanggal, posting massal, jurnal balik
	_, err = svc.PostJournal(ctx, a, draft(day(jan, 21), 1))
	is(err, ErrPeriodClosed, "post into closed")
	moved := draft(day(feb, 20), 1)
	must(svc.UpdateJournal(ctx, a, moved, JournalInput{Date: day(jan, 22), Lines: pair(1)}))
	_, err = svc.PostJournal(ctx, a, moved)
	is(err, ErrPeriodClosed, "update date into closed")
	okd := draft(day(feb, 21), 1)
	res, err = svc.PostBulk(ctx, a, []uuid.UUID{moved, okd})
	must(err)
	if res[0].Error != "PERIOD_CLOSED" || res[1].Number == "" {
		t.Fatalf("bulk with closed period %+v", res)
	}
	rev2, err := svc.ReverseJournal(ctx, a, okd, day(jan, 23))
	must(err)
	_, err = svc.PostJournal(ctx, a, rev2)
	is(err, ErrPeriodClosed, "reversal into closed")
	must(svc.DeleteJournal(ctx, a, rev2))
	must(svc.DeleteJournal(ctx, a, moved))
	// urutan: Feb baru bisa ditutup setelah Jan; Jan tak bisa dibuka selagi Feb tertutup
	must(closeFlow(ctx, svc, a, acc, feb.ID))
	is(svc.ReopenPeriod(ctx, a, jan.ID, "salah"), ErrPeriodOrder, "reopen non-latest")
	is(svc.ReopenPeriod(ctx, a, feb.ID, "  "), ErrInvalid, "reopen without reason")
	is(svc.ReopenPeriod(ctx, staff, feb.ID, "koreksi"), company.ErrForbidden, "staff reopens")
	is(svc.ReopenPeriod(ctx, viewer, feb.ID, "koreksi"), company.ErrForbidden, "viewer reopens")
	is(svc.ReopenPeriod(ctx, b, feb.ID, "koreksi"), ErrNotFound, "cross-tenant reopen")
	must(svc.ReopenPeriod(ctx, acc, feb.ID, "koreksi"))
	is(svc.ReopenPeriod(ctx, a, feb.ID, "lagi"), ErrConflict, "reopen open period")
	must(svc.ReopenPeriod(ctx, a, jan.ID, "koreksi saldo"))
	_, err = svc.PostJournal(ctx, a, draft(day(jan, 24), 1))
	must(err) // setelah dibuka kembali, posting lolos
	act, _ := cs.Activity(ctx, a, company.ActivityFilter{Limit: 200})
	seen := map[string]bool{}
	for _, x := range act {
		seen[x.Action] = true
	}
	for _, w := range []string{"period.close", "period.reopen", "journal.reverse", "journal.opening", "journal_template.create", "journal_template.delete", "journal.prefix"} {
		if !seen[w] {
			t.Fatalf("activity missing %s", w)
		}
	}

	// ---- RLS tabel baru + jurnal posted (opening/pembalik) tetap tak bisa diubah via SQL ----
	for _, q := range []string{`UPDATE journals SET memo = 'x' WHERE kind IN ('opening','reversal') AND status = 'posted'`, `DELETE FROM journals WHERE kind = 'opening'`} {
		var n int64
		_ = db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, q)
			n = tag.RowsAffected()
			return err
		})
		if n != 0 {
			t.Fatalf("DB allowed: %s", q)
		}
	}
	tid2, err := svc.CreateTemplate(ctx, a, tin)
	must(err)
	_ = tid2
	for _, tbl := range []string{"journal_templates", "journal_template_lines"} {
		var other, none int
		must(db.WithCompany(ctx, pool, b.Company, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM `+tbl+` WHERE company_id = $1`, a.Company).Scan(&other)
		}))
		must(pool.QueryRow(ctx, `SELECT count(*) FROM `+tbl).Scan(&none))
		if other != 0 || none != 0 {
			t.Fatalf("%s leaks: other=%d none=%d", tbl, other, none)
		}
	}
	_ = bAccts
}

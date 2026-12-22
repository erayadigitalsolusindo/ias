package company

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
	"siak/internal/config"
	"siak/internal/db"
	"siak/internal/rbac"
)

// Akses dukungan: hanya super user, tercatat, diberitahukan, sementara, dan tidak bisa dijadikan permanen.
func TestSupportAccess(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.Migrate(ctx, ownerDSN))
	pool, err := db.Connect(ctx, appDSN)
	must(err)
	defer pool.Close()
	owner, err := db.Connect(ctx, ownerDSN)
	must(err)
	defer owner.Close()
	cap := &capture{}
	cfg := config.Config{SecretKey: make([]byte, 32), WebBaseURL: "http://x"}
	as := auth.New(pool, cap, cfg)
	e := &env{t: t, ctx: ctx, pool: pool, auth: as, svc: New(pool, as, cap, cfg), mail: cap, sfx: time.Now().Format("150405.000000")}
	client, _ := e.user("supclient")
	client = e.create(client, "PT Klien")
	su, suMail := e.user("supsuper")
	su = e.create(su, "PT Eraya")
	home := su.Company
	level := func(l string) {
		_, err := owner.Exec(ctx, `INSERT INTO platform_operators (account_id, level) VALUES ($1,$2) ON CONFLICT (account_id) DO UPDATE SET level = $2`, su.Account, l)
		must(err)
	}
	defer owner.Exec(ctx, `DELETE FROM platform_operators WHERE account_id = $1`, su.Account) //nolint:errcheck
	in := SupportInput{CompanyID: client.Company, Reason: "perbaiki saldo awal"}
	enter := func() auth.Claims {
		t.Helper()
		tok, err := e.svc.EnterSupport(ctx, su, in)
		must(err)
		cl, err := as.ParseAccess(tok)
		must(err)
		return cl
	}
	reads := func(cl auth.Claims) error { _, _, err := e.svc.Get(ctx, cl); return err }

	_, err = e.svc.EnterSupport(ctx, su, in)
	is(t, err, ErrForbidden, "ordinary account")
	level("platform")
	_, err = e.svc.EnterSupport(ctx, su, in)
	is(t, err, ErrForbidden, "platform level")
	level("super")
	_, err = e.svc.EnterSupport(ctx, su, SupportInput{CompanyID: client.Company, Reason: " "})
	is(t, err, ErrInvalid, "no reason")
	if n, err := e.svc.SupportNotice(ctx, client); err != nil || n != nil {
		t.Fatalf("notice before entry: %+v %v", n, err)
	}

	cap.body = ""
	in1 := enter()
	if in1.Company != client.Company {
		t.Fatal("active company not switched")
	}
	must(reads(in1))
	if !strings.Contains(cap.body, in.Reason) || !strings.Contains(cap.body, suMail) {
		t.Fatalf("owner mail: %q", cap.body)
	}
	n, err := e.svc.SupportNotice(ctx, client)
	must(err)
	if n == nil || !n.Active || n.Reason != in.Reason || n.Email != suMail {
		t.Fatalf("notice %+v", n)
	}
	// boleh memperbaiki pembukuan, tidak boleh meninggalkan akses tetap
	must(e.svc.Do(ctx, in1, "journal", "edit", func(pgx.Tx) error { return nil }))
	roles, err := e.svc.Roles(ctx, in1)
	must(err)
	is(t, e.svc.Invite(ctx, in1, suMail, roles[1].ID), ErrForbidden, "support invites")
	is(t, e.svc.ChangeRole(ctx, in1, su.Account, roles[1].ID), ErrForbidden, "support changes role")
	is(t, e.svc.Do(rbac.WithPath(ctx, "/api/settings/api-keys"), in1, "settings", "approve", func(pgx.Tx) error { return nil }), ErrForbidden, "support API key")
	must(e.svc.Do(rbac.WithPath(ctx, "/api/settings/numbering"), in1, "settings", "edit", func(pgx.Tx) error { return nil }))
	_, perms, err := as.Permissions(ctx, in1)
	must(err)
	if slices.ContainsFunc(perms, func(p map[string]string) bool { return rbac.SupportDenied(p["module"], p["action"]) }) {
		t.Fatal("denied permission shown")
	}

	// lewat waktu: tertutup tanpa proses pembersihan, lalu bisa masuk lagi
	expire := func() {
		_, err := owner.Exec(ctx, `UPDATE company_members SET support_until = now() - interval '1 second' WHERE company_id = $1 AND account_id = $2`, client.Company, su.Account)
		must(err)
	}
	expire()
	is(t, reads(in1), ErrForbidden, "after expiry")
	if _, err = as.SwitchCompany(ctx, su, client.Company); err == nil {
		t.Fatal("switch after expiry")
	}
	if n, err = e.svc.SupportNotice(ctx, client); err != nil || n == nil || n.Active {
		t.Fatalf("notice after expiry %+v %v", n, err)
	}
	in1 = enter()
	must(reads(in1))
	// super user dicabut: akses langsung tertutup
	level("platform")
	is(t, reads(in1), ErrForbidden, "super revoked")
	level("super")
	in1 = enter()
	// klien mengeluarkan
	must(e.svc.RemoveMember(ctx, client, su.Account))
	is(t, reads(in1), ErrForbidden, "removed by client")
	// keluar sendiri
	in1 = enter()
	must(e.svc.LeaveSupport(ctx, in1))
	is(t, reads(in1), ErrForbidden, "after leaving")
	must(e.svc.LeaveSupport(ctx, in1)) // sudah keluar: tidak apa-apa
	// undangan sungguhan setelah akses dukungan lewat waktu menjadi anggota tetap, dan keluar dukungan tidak menghapusnya
	enter()
	expire()
	must(e.svc.Invite(ctx, client, suMail, roles[4].ID))
	_, err = e.svc.Accept(ctx, su, tokRe.FindStringSubmatch(cap.body)[1])
	must(err)
	in1.Company = client.Company
	must(e.svc.LeaveSupport(ctx, in1))
	must(reads(in1))
	cap.body = ""
	enter()
	if cap.body != "" {
		t.Fatal("ordinary member announced as support")
	}
	// anggota biasa di perusahaan sendiri tidak terpengaruh
	su.Company = home
	must(e.svc.LeaveSupport(ctx, su))
	must(reads(su))

	log, err := e.svc.Activity(ctx, client, ActivityFilter{Actions: []string{"support."}})
	must(err)
	count := map[string]int{}
	for _, l := range log {
		count[l.Action]++
	}
	if count["support.enter"] != 5 || count["support.leave"] != 1 {
		t.Fatalf("log %v", count)
	}
}

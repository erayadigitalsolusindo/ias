package auth

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"

	"siak/internal/config"
	"siak/internal/db"
)

// Login dari HR membuka perusahaan yang sedang aktif di HR, hanya bila akun itu anggotanya.
func TestOpenHRCompany(t *testing.T) {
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
	pool, err := db.Connect(ctx, ownerDSN)
	must(err)
	defer pool.Close()
	s := &Service{pool: pool, cfg: config.Config{SSOProvider: "hr", SSOIssuer: "https://hr.test/api/oidc"}}

	id := func(q string, args ...any) (v uuid.UUID) {
		t.Helper()
		must(pool.QueryRow(ctx, q, args...).Scan(&v))
		return
	}
	acct := id(`INSERT INTO accounts (email, name) VALUES ($1, 'x') RETURNING id`, uuid.NewString()+"@hr.test")
	org := id(`INSERT INTO organizations (name) VALUES ('Uji HR') RETURNING id`)
	defer pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, org) //nolint:errcheck
	defer pool.Exec(ctx, `DELETE FROM accounts WHERE id = $1`, acct)     //nolint:errcheck
	hr := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	var co []uuid.UUID
	for i, h := range hr {
		c := id(`INSERT INTO companies (organization_id, name, hr_company_id) VALUES ($1, 'c', $2) RETURNING id`, org, h)
		co = append(co, c)
		role := id(`INSERT INTO roles (company_id, key) VALUES ($1, 'staff') RETURNING id`, c)
		if i < 2 {
			_, err = pool.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id) VALUES ($1,$2,$3)`, c, acct, role)
			must(err)
		}
	}
	tk, err := s.openSession(ctx, acct, "eraya", "https://hr.test/api/oidc", "")
	must(err)
	for _, x := range []struct {
		claim string
		want  uuid.UUID
	}{{hr[1].String(), co[1]}, {hr[2].String(), co[1]}, {"", co[1]}, {hr[0].String(), co[0]}} {
		must(s.openHRCompany(ctx, tk.Refresh, x.claim))
		if got := id(`SELECT company_id FROM auth_sessions WHERE account_id = $1`, acct); got != x.want {
			t.Fatalf("klaim %q: %v, mau %v", x.claim, got, x.want)
		}
	}
}

package db

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Needs a real PostgreSQL: set TEST_DATABASE_URL (siak_app) and TEST_DATABASE_OWNER_URL (owner).
// Skipped otherwise; a skipped run proves nothing about RLS.
func TestRLSIsolation(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	if err := Migrate(ctx, ownerDSN); err != nil {
		t.Fatal(err)
	}
	owner, err := Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	for _, q := range []string{
		`DROP TABLE IF EXISTS rls_probe`,
		`CREATE TABLE rls_probe (id serial PRIMARY KEY, company_id uuid NOT NULL, note text NOT NULL)`,
		`ALTER TABLE rls_probe ENABLE ROW LEVEL SECURITY`,
		`CREATE POLICY tenant ON rls_probe USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
		   WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)`,
	} {
		if _, err := owner.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	defer owner.Exec(ctx, `DROP TABLE rls_probe`) //nolint:errcheck

	app, err := Connect(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	a, b := uuid.New(), uuid.New()
	for _, c := range []struct {
		id   uuid.UUID
		note string
	}{{a, "A"}, {b, "B"}} {
		err := WithCompany(ctx, app, c.id, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO rls_probe (company_id, note) VALUES ($1, $2)`, c.id, c.note)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// Each company sees only its own row.
	for _, c := range []struct {
		id   uuid.UUID
		note string
	}{{a, "A"}, {b, "B"}} {
		var notes []string
		err := WithCompany(ctx, app, c.id, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT note FROM rls_probe`)
			if err != nil {
				return err
			}
			notes, err = pgx.CollectRows(rows, pgx.RowTo[string])
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(notes) != 1 || notes[0] != c.note {
			t.Fatalf("company %s saw %v, want [%s]", c.id, notes, c.note)
		}
	}
	// No company set => no rows. Writing another tenant's company_id is rejected.
	var n int
	if err := app.QueryRow(ctx, `SELECT count(*) FROM rls_probe`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("without company: n=%d err=%v", n, err)
	}
	err = WithCompany(ctx, app, a, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO rls_probe (company_id, note) VALUES ($1, 'x')`, b)
		return err
	})
	if err == nil {
		t.Fatal("cross-tenant insert should be rejected")
	}
}

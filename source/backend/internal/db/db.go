// Package db holds the pgx pool, embedded goose migrations and the RLS transaction helper.
package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Connect opens a pool and verifies it with a ping.
func Connect(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// Migrate applies embedded migrations using the owner DSN.
func Migrate(ctx context.Context, ownerDSN string) error {
	cfg, err := pgx.ParseConfig(ownerDSN)
	if err != nil {
		return err
	}
	sdb := stdlib.OpenDB(*cfg)
	defer sdb.Close()
	return migrateDB(ctx, sdb)
}

func migrateDB(ctx context.Context, sdb *sql.DB) error {
	fsys, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	// Kunci sesi PostgreSQL: beberapa instance/test yang start bersamaan tidak saling menimpa.
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, sdb, fsys, goose.WithSessionLocker(locker))
	if err != nil {
		return err
	}
	_, err = p.Up(ctx)
	return err
}

// WithCompany runs fn in one transaction with app.company_id set for RLS
// (transaction-local, so pooled connections never leak a tenant).
// company_id must come from the server-side token, never the request body.
func WithCompany(ctx context.Context, pool *pgxpool.Pool, companyID uuid.UUID, fn func(pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	if _, err := tx.Exec(ctx, "SELECT set_config('app.company_id', $1, true)", companyID.String()); err != nil {
		return fmt.Errorf("set company: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// MigrationsCurrent errors unless the database has applied every embedded migration (used by /readyz).
func MigrationsCurrent(ctx context.Context, pool *pgxpool.Pool) error {
	ents, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		return err
	}
	latest := 0
	for _, e := range ents {
		var n int
		if _, err := fmt.Sscanf(e.Name(), "%d_", &n); err == nil && n > latest {
			latest = n
		}
	}
	var applied int
	if err := pool.QueryRow(ctx, `SELECT COALESCE(max(version_id), 0) FROM goose_db_version WHERE is_applied`).Scan(&applied); err != nil {
		return err
	}
	if applied < latest {
		return fmt.Errorf("migrations behind: applied %d, latest %d", applied, latest)
	}
	return nil
}

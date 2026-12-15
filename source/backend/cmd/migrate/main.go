// Command migrate applies the embedded goose migrations with the owner DSN.
// Used by scripts/pitr-test.ps1 and manual recovery (fresh DB or PITR restore):
//
//	DATABASE_OWNER_URL=postgres://siak:...@host:5432/siak?sslmode=disable go run ./cmd/migrate
//
// The API also migrates on start; this command exists for databases the API never runs against.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"siak/internal/db"
)

func main() {
	dsn := os.Getenv("DATABASE_OWNER_URL")
	if dsn == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_OWNER_URL is required")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := db.Migrate(ctx, dsn); err != nil {
		slog.Error("migrate failed", "err", err)
		os.Exit(1)
	}
	slog.Info("migrate ok")
}

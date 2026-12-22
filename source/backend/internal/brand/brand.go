// Package brand: nama aplikasi untuk email dan MFA. Pengaturannya di panel operator (operator/brand.go).
package brand

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

const DefaultName = "Intelligent Accounting System"

// Name tidak pernah gagal: email tetap harus terkirim walau merek tidak terbaca.
func Name(ctx context.Context, pool *pgxpool.Pool) string {
	var n string
	if err := pool.QueryRow(ctx, `SELECT name FROM app_brand`).Scan(&n); err != nil {
		slog.Error("brand name", "err", err)
	}
	if n == "" {
		return DefaultName
	}
	return n
}

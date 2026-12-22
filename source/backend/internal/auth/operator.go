package auth

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OperatorAccess: tingkat akses platform sebuah akun: "super", "platform", "org", atau "" (tidak ada).
// org hanya terisi untuk tingkat "org", dan gugur begitu akun itu tidak lagi menjadi bagian organisasinya.
func OperatorAccess(ctx context.Context, pool *pgxpool.Pool, account uuid.UUID) (level string, org *uuid.UUID, err error) {
	err = pool.QueryRow(ctx, `SELECT p.level, p.organization_id FROM platform_operators p WHERE p.account_id = $1 AND (p.level <> 'org'
		OR EXISTS (SELECT 1 FROM memberships m WHERE m.organization_id = p.organization_id AND m.account_id = p.account_id)
		OR EXISTS (SELECT 1 FROM company_members m JOIN companies c ON c.id = m.company_id WHERE c.organization_id = p.organization_id AND m.account_id = p.account_id))`,
		account).Scan(&level, &org)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil
	}
	return
}

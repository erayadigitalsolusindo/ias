// Package period: periode akuntansi bulanan per perusahaan. Dipisah agar company.Create dapat
// membuat periode tahun berjalan tanpa impor siklik dengan paket ledger.
package period

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// FiscalYearOf returns the calendar year in which the fiscal year containing d starts.
func FiscalYearOf(d time.Time, startMonth int) int {
	if int(d.Month()) >= startMonth {
		return d.Year()
	}
	return d.Year() - 1
}

// Generate creates the 12 monthly periods of one fiscal year (idempotent) and marks the
// onboarding step "period" done. Call inside a company transaction.
func Generate(ctx context.Context, tx pgx.Tx, company uuid.UUID, startMonth, fiscalYear int) error {
	first := time.Date(fiscalYear, time.Month(startMonth), 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 12; i++ {
		s := first.AddDate(0, i, 0)
		e := s.AddDate(0, 1, -1)
		if _, err := tx.Exec(ctx, `INSERT INTO accounting_periods (company_id, fiscal_year, month_no, start_date, end_date)
			VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, company, fiscalYear, i+1, s, e); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `UPDATE company_onboarding SET done_at = now() WHERE company_id = $1 AND step = 'period' AND done_at IS NULL`, company)
	return err
}

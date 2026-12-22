package ledger

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/period"
)

type Period struct {
	ID         uuid.UUID `json:"id"`
	FiscalYear int       `json:"fiscal_year"`
	MonthNo    int       `json:"month_no"`
	Start      string    `json:"start_date"`
	End        string    `json:"end_date"`
	Status     string    `json:"status"`      // open | submitted | closed
	ReviewStep int       `json:"review_step"` // langkah review yang sudah selesai, 0..3
	Drafts     int       `json:"drafts"`
	Posted     int       `json:"posted"`
	// Jejak: kosong bila belum terjadi (atau ditutup sebelum alur persetujuan ada).
	SubmittedBy      *string    `json:"submitted_by"`
	SubmittedAt      *time.Time `json:"submitted_at"`
	ClosedBy         *string    `json:"closed_by"`
	ClosedAt         *time.Time `json:"closed_at"`
	ClosingJournalID *uuid.UUID `json:"closing_journal_id"`
}

func (s *Service) Periods(ctx context.Context, cl auth.Claims) (out []Period, err error) {
	err = s.co.Do(ctx, cl, "journal", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, fiscal_year, month_no, to_char(start_date,'YYYY-MM-DD'), to_char(end_date,'YYYY-MM-DD'), status, review_step,
			(SELECT count(*) FROM journals WHERE status = 'draft' AND journal_date BETWEEN p.start_date AND p.end_date),
			(SELECT count(*) FROM journals WHERE status = 'posted' AND journal_date BETWEEN p.start_date AND p.end_date),
			(SELECT name FROM accounts WHERE id = p.submitted_by), submitted_at, (SELECT name FROM accounts WHERE id = p.closed_by), closed_at, closing_journal_id
			FROM accounting_periods p ORDER BY start_date`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Period])
		return err
	})
	if out == nil {
		out = []Period{}
	}
	return
}

// GeneratePeriods creates the 12 periods of one fiscal year (idempotent). Year 0 = the current fiscal year.
func (s *Service) GeneratePeriods(ctx context.Context, cl auth.Claims, year int) error {
	if year != 0 && (year < 2000 || year > 2100) {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "settings", "create", func(tx pgx.Tx) error {
		var m int
		if err := tx.QueryRow(ctx, `SELECT fiscal_year_start_month FROM companies WHERE id = $1`, cl.Company).Scan(&m); err != nil {
			return err
		}
		if year == 0 {
			year = period.FiscalYearOf(time.Now(), m)
		}
		if err := period.Generate(ctx, tx, cl.Company, m, year); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "period.generate", "fiscal_year", itoa(year), map[string]any{})
	})
}

package ledger

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// Rekonsiliasi bank manual (W7): saldo rekening koran per tanggal vs saldo buku akun bank,
// dengan tanda per baris jurnal. Tanda disimpan per pernyataan (statement).

type ReconLine struct {
	JournalID uuid.UUID `json:"journal_id"`
	Date      string    `json:"date"`
	Number    *string   `json:"number"`
	Memo      string    `json:"memo"`
	Debit     Money     `json:"debit"`
	Credit    Money     `json:"credit"`
	Balance   Money     `json:"balance"`
	Matched   bool      `json:"matched"`
}

type Reconciliation struct {
	AccountID        uuid.UUID   `json:"account_id"`
	AsOf             string      `json:"as_of"`
	BookBalance      Money       `json:"book_balance"`
	StatementBalance *Money      `json:"statement_balance"` // nil bila belum ada pernyataan
	Difference       *Money      `json:"difference"`        // rekening koran - buku
	StatementID      *uuid.UUID  `json:"statement_id"`
	Note             string      `json:"note"`
	MarkedCount      int         `json:"marked_count"`
	Lines            []ReconLine `json:"lines"`
}

type ReconInput struct {
	AccountID        uuid.UUID   `json:"account_id"`
	AsOf             string      `json:"as_of"`
	StatementBalance Money       `json:"statement_balance"`
	Note             string      `json:"note"`
	Marked           []uuid.UUID `json:"marked"`
}

type Statement struct {
	ID             uuid.UUID `json:"id"`
	AccountID      uuid.UUID `json:"account_id"`
	AsOf           string    `json:"as_of"`
	ClosingBalance Money     `json:"closing_balance"`
	Note           string    `json:"note"`
	CreatedAt      time.Time `json:"created_at"`
}

func (in *ReconInput) normalize() (time.Time, error) {
	d, err := parseDate(in.AsOf)
	in.Note = strings.TrimSpace(in.Note)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 || len(in.Note) > 500 || in.AccountID == uuid.Nil || in.StatementBalance < 0 {
		return d, ErrInvalid
	}
	return d, nil
}

// Reconciliation reads the book balance up to as_of, the saved statement, and the lines from `from` (empty = the last 200 lines).
func (s *Service) Reconciliation(ctx context.Context, cl auth.Claims, accountID uuid.UUID, from, asOf string) (out Reconciliation, err error) {
	d, err := parseDate(asOf)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 || accountID == uuid.Nil {
		return out, ErrInvalid
	}
	limit := 200
	var start *time.Time
	if from != "" {
		f, _, err := dateRange(from, asOf)
		if err != nil {
			return out, err
		}
		start, limit = &f, 20000 // sebulan penuh; tanda cocok yang tidak dikirim ulang akan hilang saat disimpan
	}
	out.AccountID, out.AsOf = accountID, asOf
	out.Lines = []ReconLine{}
	err = s.co.Do(ctx, cl, "banking", "view", func(tx pgx.Tx) error {
		if err := cashAccountOK(ctx, tx, accountID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(((l.debit - l.credit)*100)::bigint), 0)::bigint
			FROM journal_lines l JOIN journals j ON j.id = l.journal_id
			WHERE l.account_id = $1 AND j.status = 'posted' AND j.journal_date <= $2`, accountID, d).Scan(&out.BookBalance); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `WITH up AS (
				SELECT j.id, j.journal_date, j.number, j.memo, l.debit, l.credit,
					SUM(((l.debit - l.credit)*100)::bigint) OVER (ORDER BY j.journal_date, j.id, l.line_no) AS bal
				FROM journal_lines l JOIN journals j ON j.id = l.journal_id
				WHERE l.account_id = $1 AND j.status = 'posted' AND j.journal_date <= $2)
			SELECT id, to_char(journal_date,'YYYY-MM-DD'), number, memo, (debit*100)::bigint, (credit*100)::bigint, bal
			FROM up WHERE $3::date IS NULL OR journal_date >= $3 ORDER BY journal_date DESC, id DESC LIMIT $4`, accountID, d, start, limit)
		if err != nil {
			return err
		}
		if out.Lines, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (l ReconLine, err error) {
			err = r.Scan(&l.JournalID, &l.Date, &l.Number, &l.Memo, &l.Debit, &l.Credit, &l.Balance)
			return
		}); err != nil {
			return err
		}
		var stmtID uuid.UUID
		var closing Money
		switch err := tx.QueryRow(ctx, `SELECT id, (closing_balance*100)::bigint, note FROM bank_statements
			WHERE account_id = $1 AND as_of = $2`, accountID, d).Scan(&stmtID, &closing, &out.Note); {
		case err == nil:
			out.StatementID, out.StatementBalance = &stmtID, &closing
			diff := closing - out.BookBalance
			out.Difference = &diff
			marked := map[uuid.UUID]bool{}
			mrows, err := tx.Query(ctx, `SELECT journal_id FROM bank_recon_marks WHERE statement_id = $1 AND account_id = $2`, stmtID, accountID)
			if err != nil {
				return err
			}
			for mrows.Next() {
				var id uuid.UUID
				if err := mrows.Scan(&id); err != nil {
					return err
				}
				marked[id] = true
			}
			if err := mrows.Err(); err != nil {
				return err
			}
			for i := range out.Lines {
				out.Lines[i].Matched = marked[out.Lines[i].JournalID]
				if out.Lines[i].Matched {
					out.MarkedCount++
				}
			}
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		return nil
	})
	return
}

// SaveReconciliation creates or replaces the statement for account+as_of and its marks.
func (s *Service) SaveReconciliation(ctx context.Context, cl auth.Claims, in ReconInput) (id uuid.UUID, err error) {
	d, err := in.normalize()
	if err != nil {
		return uuid.Nil, err
	}
	err = s.co.Do(ctx, cl, "banking", "edit", func(tx pgx.Tx) error {
		if err := cashAccountOK(ctx, tx, in.AccountID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO bank_statements (company_id, account_id, as_of, closing_balance, note, created_by)
			VALUES ($1,$2,$3,$4::numeric,$5,$6)
			ON CONFLICT (company_id, account_id, as_of)
			DO UPDATE SET closing_balance = EXCLUDED.closing_balance, note = EXCLUDED.note
			RETURNING id`, cl.Company, in.AccountID, d, in.StatementBalance.String(), in.Note, cl.Account).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM bank_recon_marks WHERE statement_id = $1`, id); err != nil {
			return err
		}
		for _, jid := range in.Marked {
			tag, err := tx.Exec(ctx, `INSERT INTO bank_recon_marks (company_id, statement_id, journal_id, account_id, marked_by)
				SELECT $1, $2, j.id, $3, $4 FROM journals j
				WHERE j.id = $5 AND j.status = 'posted'
				AND EXISTS (SELECT 1 FROM journal_lines l WHERE l.journal_id = j.id AND l.account_id = $3)
				ON CONFLICT DO NOTHING`, cl.Company, id, in.AccountID, cl.Account, jid)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return ErrInvalid
			}
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "banking.reconcile", "bank_statement", id.String(),
			map[string]any{"account": in.AccountID, "as_of": in.AsOf, "marked": len(in.Marked)})
	})
	return
}

func (s *Service) Statements(ctx context.Context, cl auth.Claims, accountID uuid.UUID) (out []Statement, err error) {
	if accountID == uuid.Nil {
		return nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "banking", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, account_id, to_char(as_of,'YYYY-MM-DD'), (closing_balance*100)::bigint, note, created_at
			FROM bank_statements WHERE account_id = $1 ORDER BY as_of DESC LIMIT 50`, accountID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (st Statement, err error) {
			err = r.Scan(&st.ID, &st.AccountID, &st.AsOf, &st.ClosingBalance, &st.Note, &st.CreatedAt)
			return
		})
		return err
	})
	if out == nil {
		out = []Statement{}
	}
	return
}

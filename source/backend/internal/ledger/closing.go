package ledger

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// Jurnal penutup tahun (kind=closing): menutup semua akun nominal tahun buku ke akun laba ditahan.
// Dibuat sebagai DRAF; posting lewat alur biasa (journal.approve). Satu per tahun buku (indeks unik).

var (
	ErrClosingNothing = errors.New("CLOSING_NOTHING") // tidak ada saldo nominal untuk ditutup
	ErrClosingStale   = errors.New("CLOSING_STALE")   // saldo nominal berubah sejak draf dibuat
)

const nominalClasses = `('revenue','cogs','expense','other_revenue','other_expense')`

// nominalBalances = Σ(kredit - debit) sen per akun nominal non-grup, jurnal posted dalam rentang,
// tidak termasuk jurnal penutup itu sendiri maupun pembaliknya. Akun laba tahun berjalan ikut, supaya laba yang sudah dipindah
// jurnal penutup bulanan tidak masuk laba ditahan dua kali.
func nominalBalances(ctx context.Context, tx pgx.Tx, from, to time.Time) (map[uuid.UUID]int64, error) {
	rows, err := tx.Query(ctx, `SELECT l.account_id, SUM(((l.credit - l.debit)*100)::bigint)::bigint
		FROM journal_lines l JOIN journals j ON j.id = l.journal_id
		JOIN gl_accounts a ON a.id = l.account_id
		WHERE j.status = 'posted' AND j.journal_date BETWEEN $1 AND $2 AND NOT a.is_group AND `+earningsAccounts+`
		AND j.kind <> 'closing' AND NOT EXISTS (SELECT 1 FROM journals c WHERE c.id = j.reverses_id AND c.kind = 'closing')
		GROUP BY l.account_id`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]int64{}
	for rows.Next() {
		var id uuid.UUID
		var v int64
		if err := rows.Scan(&id, &v); err != nil {
			return nil, err
		}
		if v != 0 {
			out[id] = v
		}
	}
	return out, rows.Err()
}

func yearBounds(ctx context.Context, tx pgx.Tx, year int) (from, to time.Time, err error) {
	var f, t *time.Time
	if err = tx.QueryRow(ctx, `SELECT min(start_date), max(end_date) FROM accounting_periods WHERE fiscal_year = $1`, year).Scan(&f, &t); err != nil {
		return
	}
	if f == nil || t == nil {
		return from, to, ErrNoPeriod
	}
	return *f, *t, nil
}

// closingLines builds the closing lines: every nominal account to zero, the net to the retained earnings account. Pure.
func closingLines(bal map[uuid.UUID]int64, retained uuid.UUID) []Line {
	ids := make([]uuid.UUID, 0, len(bal))
	for id := range bal {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	var net int64
	lines := make([]Line, 0, len(ids)+1)
	for _, id := range ids {
		v := bal[id]
		net += v
		if v > 0 { // saldo kredit (pendapatan) ditutup dengan debit
			lines = append(lines, Line{AccountID: id, Debit: Money(v)})
		} else {
			lines = append(lines, Line{AccountID: id, Credit: Money(-v)})
		}
	}
	switch {
	case net > 0:
		lines = append(lines, Line{AccountID: retained, Credit: Money(net)})
	case net < 0:
		lines = append(lines, Line{AccountID: retained, Debit: Money(-net)})
	}
	return lines
}

// closingFresh: the draft must zero exactly the current nominal balances (posting-time guard). Pure.
func closingFresh(bal map[uuid.UUID]int64, lines []Line, nominal map[uuid.UUID]bool) bool {
	got := map[uuid.UUID]int64{}
	for _, l := range lines {
		if nominal[l.AccountID] {
			got[l.AccountID] += int64(l.Credit) - int64(l.Debit)
		}
	}
	if len(got) != len(bal) {
		return false
	}
	for id, v := range bal {
		if got[id] != -v {
			return false
		}
	}
	return true
}

// CloseYear creates the draft closing journal of a fiscal year, dated on its last day.
// retained nil = akun kode 3103 (Saldo Laba Ditahan).
func (s *Service) CloseYear(ctx context.Context, cl auth.Claims, year int, retained *uuid.UUID) (id uuid.UUID, err error) {
	if year < 2000 || year > 2100 {
		return uuid.Nil, ErrInvalid
	}
	id = uuid.New()
	err = s.co.Do(ctx, cl, "journal", "create", func(tx pgx.Tx) error {
		from, to, err := yearBounds(ctx, tx, year)
		if err != nil {
			return err
		}
		var rid uuid.UUID
		if retained != nil {
			rid = *retained
		} else if err = tx.QueryRow(ctx, `SELECT id FROM gl_accounts WHERE sys_key = 'retained_earnings' OR (sys_key IS NULL AND code = '3103')
			ORDER BY sys_key IS NULL LIMIT 1`).Scan(&rid); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrAccountInvalid
			}
			return err
		}
		var class string
		var active, group bool
		if err = tx.QueryRow(ctx, `SELECT class, active, is_group FROM gl_accounts WHERE id = $1`, rid).Scan(&class, &active, &group); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrAccountInvalid
			}
			return err
		}
		if class != "equity" || !active || group {
			return ErrAccountInvalid
		}
		bal, err := nominalBalances(ctx, tx, from, to)
		if err != nil {
			return err
		}
		if len(bal) == 0 {
			return ErrClosingNothing
		}
		lines := closingLines(bal, rid)
		if len(lines) > maxLines {
			return ErrInvalid
		}
		if _, err = tx.Exec(ctx, `INSERT INTO journals (id, company_id, journal_date, memo, created_by, kind, fiscal_year) VALUES ($1,$2,$3,$4,$5,'closing',$6)`,
			id, cl.Company, to, fmt.Sprintf("Penutup tahun buku %d", year), cl.Account, year); err != nil {
			return err
		}
		if err = saveLines(ctx, tx, cl.Company, id, lines); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "journal.closing", "journal", id.String(), map[string]any{"fiscal_year": year, "lines": len(lines)})
	})
	return
}

// checkClosingDraft is called by postDraft for kind=closing.
func checkClosingDraft(ctx context.Context, tx pgx.Tx, id uuid.UUID, lines []Line) error {
	var year int
	if err := tx.QueryRow(ctx, `SELECT fiscal_year FROM journals WHERE id = $1`, id).Scan(&year); err != nil {
		return err
	}
	from, to, err := yearBounds(ctx, tx, year)
	if err != nil {
		return err
	}
	bal, err := nominalBalances(ctx, tx, from, to)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT a.id FROM gl_accounts a WHERE `+earningsAccounts)
	if err != nil {
		return err
	}
	nominal := map[uuid.UUID]bool{}
	for rows.Next() {
		var a uuid.UUID
		if err := rows.Scan(&a); err != nil {
			return err
		}
		nominal[a] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !closingFresh(bal, lines, nominal) {
		return ErrClosingStale
	}
	return nil
}

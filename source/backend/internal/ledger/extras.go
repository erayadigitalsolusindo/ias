package ledger

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/company"
)

// ---- Tutup buku / buka kembali (FR-GL-02). Izin: settings.approve untuk keduanya. ----

func (s *Service) ClosePeriod(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "settings", "approve", func(tx pgx.Tx) error {
		var status string
		var start, end time.Time
		// FOR UPDATE: posting memegang FOR SHARE pada baris ini, jadi tutup dan posting tidak saling menyalip.
		err := tx.QueryRow(ctx, `SELECT status, start_date, end_date FROM accounting_periods WHERE id = $1 FOR UPDATE`, id).Scan(&status, &start, &end)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var prev *string
		var ps string
		switch err = tx.QueryRow(ctx, `SELECT status FROM accounting_periods WHERE start_date < $1 ORDER BY start_date DESC LIMIT 1`, start).Scan(&ps); {
		case err == nil:
			prev = &ps
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		var drafts int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM journals WHERE status = 'draft' AND journal_date BETWEEN $1 AND $2`, start, end).Scan(&drafts); err != nil {
			return err
		}
		if err = checkClose(status, prev, drafts); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE accounting_periods SET status = 'closed' WHERE id = $1`, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "period.close", "period", start.Format("2006-01"), map[string]any{"id": id})
	})
}

func (s *Service) ReopenPeriod(ctx context.Context, cl auth.Claims, id uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" || len(reason) > 500 {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "settings", "approve", func(tx pgx.Tx) error {
		var status string
		var start time.Time
		err := tx.QueryRow(ctx, `SELECT status, start_date FROM accounting_periods WHERE id = $1 FOR UPDATE`, id).Scan(&status, &start)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var later bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM accounting_periods WHERE status = 'closed' AND start_date > $1)`, start).Scan(&later); err != nil {
			return err
		}
		if err = checkReopen(status, later); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE accounting_periods SET status = 'open' WHERE id = $1`, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "period.reopen", "period", start.Format("2006-01"), map[string]any{"id": id, "reason": reason})
	})
}

// ---- Jurnal balik ----

func readLines(ctx context.Context, tx pgx.Tx, journal uuid.UUID) ([]Line, error) {
	rows, err := tx.Query(ctx, `SELECT account_id, (debit*100)::bigint, (credit*100)::bigint, memo, cost_center_id FROM journal_lines WHERE journal_id = $1 ORDER BY line_no`, journal)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (l Line, err error) {
		err = r.Scan(&l.AccountID, &l.Debit, &l.Credit, &l.Memo, &l.CostCenterID)
		return
	})
}

// ReverseJournal creates a draft with debit/credit swapped for a posted journal (one reversal per journal).
// The period of the chosen date is checked when the draft is posted, like any other journal.
func (s *Service) ReverseJournal(ctx context.Context, cl auth.Claims, id uuid.UUID, date string) (nid uuid.UUID, err error) {
	d, err := parseDate(date)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 {
		return uuid.Nil, ErrInvalid
	}
	nid = uuid.New()
	err = s.co.Do(ctx, cl, "journal", "create", func(tx pgx.Tx) error {
		var status string
		var number *string
		err := tx.QueryRow(ctx, `SELECT status, number FROM journals WHERE id = $1`, id).Scan(&status, &number)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "posted" {
			return ErrNotPosted
		}
		var done bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM journals WHERE reverses_id = $1)`, id).Scan(&done); err != nil {
			return err
		}
		if done {
			return ErrAlreadyReversed
		}
		lines, err := readLines(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO journals (id, company_id, journal_date, memo, created_by, kind, reverses_id) VALUES ($1,$2,$3,$4,$5,'reversal',$6)`,
			nid, cl.Company, d, "Pembalik "+*number, cl.Account, id); err != nil {
			return err
		}
		if err = saveLines(ctx, tx, cl.Company, nid, reverseLines(lines)); err != nil {
			return err
		}
		if err = activity.Log(ctx, tx, cl.Company, cl.Account, "journal.create", "journal", nid.String(), map[string]any{"lines": len(lines), "reverses": id}); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "journal.reverse", "journal", *number, map[string]any{"id": id, "draft": nid})
	})
	if company.IsUniqueViolation(err) { // balapan dua permintaan: indeks unik reverses_id
		err = ErrAlreadyReversed
	}
	return
}

// ---- Posting massal ----

const maxBulk = 100

type BulkResult struct {
	ID     uuid.UUID `json:"id"`
	Number string    `json:"number,omitempty"`
	Error  string    `json:"error,omitempty"`
}

// PostBulk posts each journal in its own transaction; a failure never stops the rest.
func (s *Service) PostBulk(ctx context.Context, cl auth.Claims, ids []uuid.UUID) ([]BulkResult, error) {
	if len(ids) == 0 || len(ids) > maxBulk {
		return nil, ErrInvalid
	}
	seen := map[uuid.UUID]bool{}
	out := make([]BulkResult, 0, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		no, err := s.PostJournal(ctx, cl, id)
		r := BulkResult{ID: id, Number: no}
		switch {
		case err == nil:
		case isDomain(err):
			r.Error = err.Error()
		case errors.Is(err, ErrForbidden), errors.Is(err, company.ErrForbidden):
			r.Error = "forbidden"
		case errors.Is(err, ErrNotFound):
			r.Error = "not_found"
		case errors.Is(err, company.ErrNoCompany):
			return nil, err
		default:
			slog.Error("post-bulk", "err", err)
			r.Error = "server_error"
		}
		out = append(out, r)
	}
	return out, nil
}

// ---- Templat jurnal ----

type TplLine struct {
	AccountID uuid.UUID `json:"account_id"`
	Side      string    `json:"side"`
	Amount    Money     `json:"amount"` // 0 = diisi saat dipakai
	Memo      string    `json:"memo"`
}

type TemplateInput struct {
	Name  string    `json:"name"`
	Memo  string    `json:"memo"`
	Lines []TplLine `json:"lines"`
}

type Template struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Memo  string    `json:"memo"`
	Lines []TplLine `json:"lines"`
}

func (in *TemplateInput) normalize() error {
	in.Name, in.Memo = strings.TrimSpace(in.Name), strings.TrimSpace(in.Memo)
	if in.Name == "" || len(in.Name) > 100 || len(in.Memo) > 500 || len(in.Lines) == 0 || len(in.Lines) > maxLines {
		return ErrInvalid
	}
	for _, l := range in.Lines {
		if l.AccountID == uuid.Nil || (l.Side != "debit" && l.Side != "credit") || len(l.Memo) > 500 {
			return ErrInvalid
		}
	}
	return nil
}

func (s *Service) Templates(ctx context.Context, cl auth.Claims) (out []Template, err error) {
	err = s.co.Do(ctx, cl, "journal", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, name, memo FROM journal_templates ORDER BY name`)
		if err != nil {
			return err
		}
		if out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (t Template, err error) {
			t.Lines = []TplLine{}
			err = r.Scan(&t.ID, &t.Name, &t.Memo)
			return
		}); err != nil {
			return err
		}
		idx := map[uuid.UUID]int{}
		for i, t := range out {
			idx[t.ID] = i
		}
		lr, err := tx.Query(ctx, `SELECT template_id, account_id, side, (amount*100)::bigint, memo FROM journal_template_lines ORDER BY template_id, line_no`)
		if err != nil {
			return err
		}
		defer lr.Close()
		for lr.Next() {
			var tid uuid.UUID
			var l TplLine
			if err = lr.Scan(&tid, &l.AccountID, &l.Side, &l.Amount, &l.Memo); err != nil {
				return err
			}
			out[idx[tid]].Lines = append(out[idx[tid]].Lines, l)
		}
		return lr.Err()
	})
	if out == nil {
		out = []Template{}
	}
	return
}

func (s *Service) CreateTemplate(ctx context.Context, cl auth.Claims, in TemplateInput) (id uuid.UUID, err error) {
	if err = in.normalize(); err != nil {
		return uuid.Nil, err
	}
	id = uuid.New()
	err = s.co.Do(ctx, cl, "journal", "create", func(tx pgx.Tx) error {
		ids := make([]uuid.UUID, len(in.Lines))
		for i, l := range in.Lines {
			ids[i] = l.AccountID
		}
		if err := checkAccounts(ctx, tx, ids); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO journal_templates (id, company_id, name, memo, created_by) VALUES ($1,$2,$3,$4,$5)`, id, cl.Company, in.Name, in.Memo, cl.Account); err != nil {
			return err
		}
		for i, l := range in.Lines {
			if _, err := tx.Exec(ctx, `INSERT INTO journal_template_lines (template_id, company_id, line_no, account_id, side, amount, memo) VALUES ($1,$2,$3,$4,$5,$6::numeric,$7)`,
				id, cl.Company, i+1, l.AccountID, l.Side, l.Amount.String(), l.Memo); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "journal_template.create", "journal_template", id.String(), map[string]any{"name": in.Name})
	})
	return
}

func (s *Service) DeleteTemplate(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "journal", "delete", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM journal_templates WHERE id = $1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "journal_template.delete", "journal_template", id.String(), map[string]any{})
	})
}

// ---- Saldo awal (FR-GL-05): jurnal bertipe opening, satu per tahun buku, di periode pertama ----

// SaveOpening creates or replaces the draft opening journal of the fiscal year containing in.Date.
// Posting uses the normal post endpoint (journal.approve), where balance and balance-sheet-only accounts are enforced.
// saveOpeningTx creates or replaces the draft opening journal inside an existing transaction,
// so the CSV opening import writes through the same rules as the manual page.
func saveOpeningTx(ctx context.Context, tx pgx.Tx, cl auth.Claims, in JournalInput) (id uuid.UUID, err error) {
	d, err := parseDate(in.Date)
	if err != nil {
		return uuid.Nil, ErrInvalid
	}
	var year, month int
	switch err := tx.QueryRow(ctx, `SELECT fiscal_year, month_no FROM accounting_periods WHERE $1::date BETWEEN start_date AND end_date`, d).Scan(&year, &month); {
	case errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, ErrNoPeriod
	case err != nil:
		return uuid.Nil, err
	}
	if month != 1 {
		return uuid.Nil, ErrOpeningPeriod
	}
	var status string
	action := "journal.opening"
	switch err := tx.QueryRow(ctx, `SELECT id, status FROM journals WHERE kind = 'opening' AND fiscal_year = $1`, year).Scan(&id, &status); {
	case err == nil:
		action = "journal.opening_update"
		if _, _, err := lockDraft(ctx, tx, id); err != nil {
			return uuid.Nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE journals SET journal_date = $2, memo = $3 WHERE id = $1`, id, d, in.Memo); err != nil {
			return uuid.Nil, err
		}
	case errors.Is(err, pgx.ErrNoRows):
		id = uuid.New()
		if _, err := tx.Exec(ctx, `INSERT INTO journals (id, company_id, journal_date, memo, created_by, kind, fiscal_year) VALUES ($1,$2,$3,$4,$5,'opening',$6)`,
			id, cl.Company, d, in.Memo, cl.Account, year); err != nil {
			return uuid.Nil, err
		}
	default:
		return uuid.Nil, err
	}
	if err := saveLines(ctx, tx, cl.Company, id, in.Lines); err != nil {
		return uuid.Nil, err
	}
	if err := activity.Log(ctx, tx, cl.Company, cl.Account, action, "journal", id.String(), map[string]any{"fiscal_year": year, "lines": len(in.Lines)}); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// SaveOpening creates or replaces the draft opening journal of the fiscal year containing in.Date.
// Posting uses the normal post endpoint (journal.approve), where balance and balance-sheet-only accounts are enforced.
func (s *Service) SaveOpening(ctx context.Context, cl auth.Claims, in JournalInput) (id uuid.UUID, err error) {
	if _, err = in.normalize(); err != nil {
		return uuid.Nil, err
	}
	err = s.co.Do(ctx, cl, "journal", "create", func(tx pgx.Tx) error {
		var e error
		id, e = saveOpeningTx(ctx, tx, cl, in)
		return e
	})
	return
}

// GetOpening returns the opening journal of a fiscal year, nil if none yet.
func (s *Service) GetOpening(ctx context.Context, cl auth.Claims, year int) (*Journal, error) {
	var id uuid.UUID
	var found bool
	err := s.co.Do(ctx, cl, "journal", "view", func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT id FROM journals WHERE kind = 'opening' AND fiscal_year = $1`, year).Scan(&id)
		found = err == nil
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	if err != nil || !found {
		return nil, err
	}
	j, err := s.GetJournal(ctx, cl, id)
	return &j, err
}

// ---- Prefix nomor jurnal ----

var prefixRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,10}$`)

func (s *Service) JournalPrefix(ctx context.Context, cl auth.Claims) (p string, err error) {
	err = s.co.Do(ctx, cl, "journal", "view", func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT prefix FROM doc_sequences WHERE doc_type = 'journal' ORDER BY year DESC LIMIT 1`).Scan(&p)
		if errors.Is(err, pgx.ErrNoRows) {
			p, err = "JU", nil
		}
		return err
	})
	return
}

// SetJournalPrefix only affects numbers issued afterwards; posted numbers are stored as text.
func (s *Service) SetJournalPrefix(ctx context.Context, cl auth.Claims, prefix string) error {
	prefix = strings.TrimSpace(prefix)
	if !prefixRe.MatchString(prefix) {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO doc_sequences (company_id, doc_type, year, prefix) VALUES ($1,'journal',$2,$3)
			ON CONFLICT (company_id, doc_type, year) DO NOTHING`, cl.Company, time.Now().Year(), prefix); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE doc_sequences SET prefix = $1 WHERE doc_type = 'journal'`, prefix); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "journal.prefix", "doc_sequence", "journal", map[string]any{"prefix": prefix})
	})
}

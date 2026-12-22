package ledger

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

func itoa(i int) string { return strconv.Itoa(i) }

type JournalInput struct {
	Date  string `json:"date"`
	Memo  string `json:"memo"`
	Lines []Line `json:"lines"`
	Kind  string `json:"kind,omitempty"` // hanya saat membuat: general (bawaan) atau adjustment
}

type Journal struct {
	ID     uuid.UUID `json:"id"`
	Number *string   `json:"number"`
	Date   string    `json:"date"`
	Memo   string    `json:"memo"`
	Status string    `json:"status"`
	Kind   string    `json:"kind"`
	Total  Money     `json:"total"` // Σ debit
	// ReversesID = jurnal asal bila ini jurnal balik; ReversedBy = jurnal balik atas jurnal ini.
	ReversesID *uuid.UUID `json:"reverses_id"`
	ReversedBy *uuid.UUID `json:"reversed_by"`
	PostedAt   *time.Time `json:"posted_at"`
	Lines      []JLine    `json:"lines,omitempty"`
}

type JLine struct {
	Line
	AccountCode string `json:"account_code"`
	AccountName string `json:"account_name"`
}

const maxLines = 500

func (in *JournalInput) normalize() (time.Time, error) {
	d, err := parseDate(in.Date)
	in.Memo = strings.TrimSpace(in.Memo)
	if err != nil || len(in.Memo) > 500 || len(in.Lines) > maxLines || d.Year() < 2000 || d.Year() > 2100 {
		return d, ErrInvalid
	}
	return d, checkLines(in.Lines)
}

// checkAccounts verifies through RLS that every account id belongs to the company (FKs bypass RLS).
func checkAccounts(ctx context.Context, tx pgx.Tx, accounts []uuid.UUID) error {
	ids := map[uuid.UUID]bool{}
	for _, id := range accounts {
		ids[id] = true
	}
	list := make([]uuid.UUID, 0, len(ids))
	for id := range ids {
		list = append(list, id)
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM gl_accounts WHERE id = ANY($1)`, list).Scan(&n); err != nil {
		return err
	}
	if n != len(list) {
		return ErrAccountInvalid
	}
	return nil
}

// saveLines replaces a draft's lines.
func saveLines(ctx context.Context, tx pgx.Tx, company, journal uuid.UUID, lines []Line) error {
	ids := make([]uuid.UUID, len(lines))
	for i, l := range lines {
		ids[i] = l.AccountID
	}
	if err := checkAccounts(ctx, tx, ids); err != nil {
		return err
	}
	if err := checkCostCenters(ctx, tx, lines); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM journal_lines WHERE journal_id = $1`, journal); err != nil {
		return err
	}
	for i, l := range lines {
		if _, err := tx.Exec(ctx, `INSERT INTO journal_lines (journal_id, company_id, line_no, account_id, debit, credit, memo, cost_center_id) VALUES ($1,$2,$3,$4,$5::numeric,$6::numeric,$7,$8)`,
			journal, company, i+1, l.AccountID, l.Debit.String(), l.Credit.String(), l.Memo, l.CostCenterID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) CreateJournal(ctx context.Context, cl auth.Claims, in JournalInput) (id uuid.UUID, err error) {
	d, err := in.normalize()
	if err != nil {
		return uuid.Nil, err
	}
	if in.Kind == "" {
		in.Kind = "general"
	}
	if in.Kind != "general" && in.Kind != "adjustment" {
		return uuid.Nil, ErrInvalid
	}
	id = uuid.New()
	err = s.co.Do(ctx, cl, "journal", "create", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO journals (id, company_id, journal_date, memo, created_by, kind) VALUES ($1,$2,$3,$4,$5,$6)`, id, cl.Company, d, in.Memo, cl.Account, in.Kind); err != nil {
			return err
		}
		if err := saveLines(ctx, tx, cl.Company, id, in.Lines); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "journal.create", "journal", id.String(), map[string]any{"lines": len(in.Lines)})
	})
	return
}

// lockDraft refuses anything that is not a draft, then locks the row. FOR UPDATE only sees draft rows
// (the UPDATE policy), so status is read first; a row posted in between shows up as not-found on the lock.
func lockDraft(ctx context.Context, tx pgx.Tx, id uuid.UUID) (date time.Time, kind string, err error) {
	var status string
	err = tx.QueryRow(ctx, `SELECT status, journal_date, kind FROM journals WHERE id = $1`, id).Scan(&status, &date, &kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return date, kind, ErrNotFound
	}
	if err != nil {
		return date, kind, err
	}
	if status != "draft" {
		return date, kind, ErrJournalPosted
	}
	err = tx.QueryRow(ctx, `SELECT journal_date FROM journals WHERE id = $1 FOR UPDATE`, id).Scan(&date)
	if errors.Is(err, pgx.ErrNoRows) {
		return date, kind, ErrJournalPosted
	}
	return date, kind, err
}

func (s *Service) UpdateJournal(ctx context.Context, cl auth.Claims, id uuid.UUID, in JournalInput) error {
	d, err := in.normalize()
	if err != nil {
		return err
	}
	return s.co.Do(ctx, cl, "journal", "edit", func(tx pgx.Tx) error {
		_, kind, err := lockDraft(ctx, tx, id)
		if err != nil {
			return err
		}
		if kind == "opening" || kind == "closing" { // opening: halaman saldo awal; closing: dibuat otomatis, hapus lalu buat ulang
			return ErrInvalid
		}
		if _, err := tx.Exec(ctx, `UPDATE journals SET journal_date = $2, memo = $3 WHERE id = $1`, id, d, in.Memo); err != nil {
			return err
		}
		if err := saveLines(ctx, tx, cl.Company, id, in.Lines); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "journal.update", "journal", id.String(), map[string]any{"lines": len(in.Lines)})
	})
}

func (s *Service) DeleteJournal(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "journal", "delete", func(tx pgx.Tx) error {
		if _, _, err := lockDraft(ctx, tx, id); err != nil {
			return err
		}
		return deleteDraft(ctx, tx, cl.Company, cl.Account, id, map[string]any{})
	})
}

// deleteDraft menghapus draf yang sudah dikunci lockDraft.
func deleteDraft(ctx context.Context, tx pgx.Tx, company, account, id uuid.UUID, detail map[string]any) error {
	// dicatat sebelum barisnya hilang: peristiwa webhook membaca source/ref dan jurnal asal dari baris ini
	if err := activity.Log(ctx, tx, company, account, "journal.delete", "journal", id.String(), detail); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM journal_lines WHERE journal_id = $1`, id); err != nil {
		return err
	}
	// draf dari API: lepas (source, ref) supaya sumbernya bisa mengirim ulang versi yang benar
	if _, err := tx.Exec(ctx, `DELETE FROM external_journals WHERE journal_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM journals WHERE id = $1`, id); isFK(err) {
		return ErrInUse // dipakai dokumen lain (gaji, penyusutan, ...): hapus lewat dokumen itu
	} else if err != nil {
		return err
	}
	return nil
}

// PostJournal validates and posts a draft: assigns the number, links the period, writes the log. One transaction.
func (s *Service) PostJournal(ctx context.Context, cl auth.Claims, id uuid.UUID) (number string, err error) {
	err = s.co.Do(ctx, cl, "journal", "approve", func(tx pgx.Tx) error {
		var perr error
		number, perr = postDraft(ctx, tx, cl, id)
		return perr
	})
	return
}

// postDraft runs the posting rules inside an existing transaction. Dipakai posting jurnal manual dan kas/bank.
func postDraft(ctx context.Context, tx pgx.Tx, cl auth.Claims, id uuid.UUID) (number string, err error) {
	date, kind, err := lockDraft(ctx, tx, id)
	if err != nil {
		return "", err
	}
	rows, err := tx.Query(ctx, `SELECT account_id, (debit*100)::bigint, (credit*100)::bigint FROM journal_lines WHERE journal_id = $1`, id)
	if err != nil {
		return "", err
	}
	lines, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (l Line, err error) {
		err = r.Scan(&l.AccountID, &l.Debit, &l.Credit)
		return
	})
	if err != nil {
		return "", err
	}
	accts := map[uuid.UUID]acctInfo{}
	arows, err := tx.Query(ctx, `SELECT id, active, is_group, class FROM gl_accounts WHERE id IN (SELECT account_id FROM journal_lines WHERE journal_id = $1)`, id)
	if err != nil {
		return "", err
	}
	for arows.Next() {
		var a acctInfo
		var aid uuid.UUID
		if err = arows.Scan(&aid, &a.Active, &a.IsGroup, &a.Class); err != nil {
			return "", err
		}
		accts[aid] = a
	}
	if err = arows.Err(); err != nil {
		return "", err
	}
	var p *periodInfo
	var pi periodInfo
	switch err = tx.QueryRow(ctx, `SELECT id, status, month_no FROM accounting_periods WHERE $1::date BETWEEN start_date AND end_date FOR SHARE`, date).Scan(&pi.ID, &pi.Status, &pi.MonthNo); {
	case err == nil:
		p = &pi
	case !errors.Is(err, pgx.ErrNoRows):
		return "", err
	}
	if err = checkPostable(kind, lines, accts, p); err != nil {
		return "", err
	}
	if kind == "closing" {
		if err = checkClosingDraft(ctx, tx, id, lines); err != nil {
			return "", err
		}
	}
	number, err = nextNumber(ctx, tx, cl.Company, "journal", date.Year())
	if err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, `UPDATE journals SET status='posted', number=$2, period_id=$3, posted_by=$4, posted_at=now() WHERE id=$1`, id, number, pi.ID, cl.Account); err != nil {
		return "", err
	}
	return number, activity.Log(ctx, tx, cl.Company, cl.Account, "journal.post", "journal", number, map[string]any{"id": id})
}

func (s *Service) GetJournal(ctx context.Context, cl auth.Claims, id uuid.UUID) (j Journal, err error) {
	err = s.co.Do(ctx, cl, "journal", "view", func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT j.id, j.number, to_char(j.journal_date,'YYYY-MM-DD'), j.memo, j.status, j.posted_at,
			(COALESCE((SELECT sum(debit) FROM journal_lines WHERE journal_id = j.id),0)*100)::bigint,
			j.kind, j.reverses_id, (SELECT r.id FROM journals r WHERE r.reverses_id = j.id)
			FROM journals j WHERE j.id = $1`, id).Scan(&j.ID, &j.Number, &j.Date, &j.Memo, &j.Status, &j.PostedAt, &j.Total, &j.Kind, &j.ReversesID, &j.ReversedBy)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT l.account_id, (l.debit*100)::bigint, (l.credit*100)::bigint, l.memo, l.cost_center_id, a.code, a.name
			FROM journal_lines l JOIN gl_accounts a ON a.id = l.account_id WHERE l.journal_id = $1 ORDER BY l.line_no`, id)
		if err != nil {
			return err
		}
		j.Lines, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (l JLine, err error) {
			err = r.Scan(&l.AccountID, &l.Debit, &l.Credit, &l.Memo, &l.CostCenterID, &l.AccountCode, &l.AccountName)
			return
		})
		return err
	})
	return
}

// JournalFilter: semua opsional; Q mencari di nomor dan keterangan, From/To inklusif.
type JournalFilter struct {
	Status, Q, From, To, Cursor string
	Limit                       int
}

// ListJournals pages by keyset (journal_date DESC, id DESC); cursor = "date|id".
func (s *Service) ListJournals(ctx context.Context, cl auth.Claims, f JournalFilter) (out []Journal, next string, err error) {
	limit := f.Limit
	if limit < 1 || limit > 100 {
		limit = 25
	}
	if f.Status != "" && f.Status != "draft" && f.Status != "posted" {
		return nil, "", ErrInvalid
	}
	var from, to *time.Time
	for _, x := range []struct {
		in  string
		out **time.Time
	}{{f.From, &from}, {f.To, &to}} {
		if x.in != "" {
			d, err := parseDate(x.in)
			if err != nil {
				return nil, "", ErrInvalid
			}
			*x.out = &d
		}
	}
	var cd *time.Time
	var cid *uuid.UUID
	if f.Cursor != "" {
		ds, is, _ := strings.Cut(f.Cursor, "|")
		d, e1 := parseDate(ds)
		i, e2 := uuid.Parse(is)
		if e1 != nil || e2 != nil {
			return nil, "", ErrInvalid
		}
		cd, cid = &d, &i
	}
	err = s.co.Do(ctx, cl, "journal", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT j.id, j.number, to_char(j.journal_date,'YYYY-MM-DD'), j.memo, j.status, j.posted_at,
			(COALESCE((SELECT sum(debit) FROM journal_lines WHERE journal_id = j.id),0)*100)::bigint,
			j.kind, j.reverses_id, (SELECT r.id FROM journals r WHERE r.reverses_id = j.id)
			FROM journals j WHERE ($1 = '' OR j.status = $1) AND ($2::date IS NULL OR (j.journal_date, j.id) < ($2::date, $3::uuid))
			AND ($5 = '' OR strpos(lower(concat_ws(' ', j.number, j.memo)), lower($5)) > 0)
			AND ($6::date IS NULL OR j.journal_date >= $6) AND ($7::date IS NULL OR j.journal_date <= $7)
			ORDER BY j.journal_date DESC, j.id DESC LIMIT $4`, f.Status, cd, cid, limit+1, strings.TrimSpace(f.Q), from, to)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (j Journal, err error) {
			err = r.Scan(&j.ID, &j.Number, &j.Date, &j.Memo, &j.Status, &j.PostedAt, &j.Total, &j.Kind, &j.ReversesID, &j.ReversedBy)
			return
		})
		return err
	})
	if len(out) > limit {
		out = out[:limit]
		last := out[limit-1]
		next = last.Date + "|" + last.ID.String()
	}
	if out == nil {
		out = []Journal{}
	}
	return
}

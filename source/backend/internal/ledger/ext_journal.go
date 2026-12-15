package ledger

import (
	"context"
	"errors"
	"regexp"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
)

// Jurnal dari sumber luar (FR-API-01): idempoten per (source, ref), selalu draf, akun ditunjuk dengan kode.
type ExtLine struct {
	AccountCode string `json:"account_code"`
	Debit       Money  `json:"debit"`
	Credit      Money  `json:"credit"`
	Memo        string `json:"memo"`
}

type ExtJournalInput struct {
	Source string    `json:"source"`
	Ref    string    `json:"ref"`
	Date   string    `json:"date"`
	Memo   string    `json:"memo"`
	Lines  []ExtLine `json:"lines"`
}

type ExtJournal struct {
	ID             uuid.UUID `json:"id"`
	Number         *string   `json:"number"`
	Status         string    `json:"status"`
	Date           string    `json:"date"`
	Total          Money     `json:"total"`           // Σ debit saat ini (draf bisa diubah di aplikasi)
	ReversalStatus *string   `json:"reversal_status"` // null = belum dibalik; draft/posted = status jurnal pembaliknya
}

func extJournal(ctx context.Context, tx pgx.Tx, source, ref string) (out ExtJournal, err error) {
	err = tx.QueryRow(ctx, `SELECT j.id, j.number, j.status, to_char(j.journal_date,'YYYY-MM-DD'),
		(COALESCE((SELECT sum(debit) FROM journal_lines WHERE journal_id = j.id),0)*100)::bigint,
		(SELECT r.status FROM journals r WHERE r.reverses_id = j.id)
		FROM external_journals e JOIN journals j ON j.id = e.journal_id WHERE e.source = $1 AND e.ref = $2`, source, ref).
		Scan(&out.ID, &out.Number, &out.Status, &out.Date, &out.Total, &out.ReversalStatus)
	return
}

var extSource = regexp.MustCompile(`^[a-z0-9._-]{1,40}$`)

// ExternalJournal membuat draf jurnal; created=false bila (source, ref) sudah pernah masuk (isi lama dikembalikan, tidak ditimpa).
// Kiriman baru harus seimbang dan memakai akun aktif yang bukan induk; periode baru diperiksa saat posting.
func (s *Service) ExternalJournal(ctx context.Context, companyID, keyID uuid.UUID, in ExtJournalInput) (out ExtJournal, created bool, err error) {
	if !extSource.MatchString(in.Source) || in.Ref == "" || len(in.Ref) > 100 {
		return out, false, ErrInvalid
	}
	ji := JournalInput{Date: in.Date, Memo: in.Memo, Lines: make([]Line, len(in.Lines))}
	codes := make([]string, len(in.Lines))
	for i, l := range in.Lines {
		ji.Lines[i] = Line{AccountID: uuid.New(), Debit: l.Debit, Credit: l.Credit, Memo: l.Memo} // id sementara, diganti setelah kode dipetakan
		codes[i] = l.AccountCode
	}
	d, err := ji.normalize()
	if err != nil {
		return out, false, err
	}
	err = s.co.System(ctx, companyID, func(tx pgx.Tx) error {
		// kunci per (source, ref): dua kiriman bersamaan tidak membuat dua jurnal
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, companyID.String()+"|"+in.Source+"|"+in.Ref); err != nil {
			return err
		}
		if out, err = extJournal(ctx, tx, in.Source, in.Ref); !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT code, id, active, is_group, class FROM gl_accounts WHERE code = ANY($1)`, codes)
		if err != nil {
			return err
		}
		byCode, accts := map[string]uuid.UUID{}, map[uuid.UUID]acctInfo{}
		for rows.Next() {
			var c string
			var id uuid.UUID
			var a acctInfo
			if err := rows.Scan(&c, &id, &a.Active, &a.IsGroup, &a.Class); err != nil {
				return err
			}
			byCode[c], accts[id] = id, a
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for i, c := range codes {
			id, ok := byCode[c]
			if !ok {
				return ErrAccountInvalid
			}
			ji.Lines[i].AccountID = id
		}
		if err := checkEntry("general", ji.Lines, accts); err != nil {
			return err
		}
		id := uuid.New()
		if _, err := tx.Exec(ctx, `INSERT INTO journals (id, company_id, journal_date, memo) VALUES ($1,$2,$3,$4)`, id, companyID, d, ji.Memo); err != nil {
			return err
		}
		if err := saveLines(ctx, tx, companyID, id, ji.Lines); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO external_journals (company_id, source, ref, journal_id, api_key_id) VALUES ($1,$2,$3,$4,$5)`, companyID, in.Source, in.Ref, id, keyID); err != nil {
			return err
		}
		if out, err = extJournal(ctx, tx, in.Source, in.Ref); err != nil {
			return err
		}
		created = true
		return activity.Log(ctx, tx, companyID, uuid.Nil, "journal.create", "journal", id.String(), map[string]any{"lines": len(in.Lines), "source": in.Source, "ref": in.Ref, "api_key": keyID})
	})
	return
}

// ExternalJournalStatus: status jurnal yang dikirim sumber luar (untuk sinkronisasi balik).
func (s *Service) ExternalJournalStatus(ctx context.Context, companyID uuid.UUID, source, ref string) (out ExtJournal, err error) {
	err = s.co.System(ctx, companyID, func(tx pgx.Tx) error {
		if out, err = extJournal(ctx, tx, source, ref); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	return
}

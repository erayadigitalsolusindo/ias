package ledger

import (
	"context"
	"errors"
	"regexp"
	"time"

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

// ExtJournalUpdate: isi pengganti draf; rujukannya ada di path.
type ExtJournalUpdate struct {
	Date  string    `json:"date"`
	Memo  string    `json:"memo"`
	Lines []ExtLine `json:"lines"`
}

type ExtJournal struct {
	ID             uuid.UUID `json:"id"`
	Number         *string   `json:"number"`
	Status         string    `json:"status"`
	Date           string    `json:"date"`
	Total          Money     `json:"total"`           // Σ debit saat ini (draf bisa diubah di aplikasi)
	ReversalStatus *string   `json:"reversal_status"` // null = belum dibalik; draft/posted = status jurnal pembaliknya
	Lines          []ExtLine `json:"lines"`           // isi terkini
}

func extJournal(ctx context.Context, tx pgx.Tx, source, ref string) (out ExtJournal, err error) {
	err = tx.QueryRow(ctx, `SELECT j.id, j.number, j.status, to_char(j.journal_date,'YYYY-MM-DD'),
		(SELECT r.status FROM journals r WHERE r.reverses_id = j.id)
		FROM external_journals e JOIN journals j ON j.id = e.journal_id WHERE e.source = $1 AND e.ref = $2`, source, ref).
		Scan(&out.ID, &out.Number, &out.Status, &out.Date, &out.ReversalStatus)
	if err != nil {
		return
	}
	rows, err := tx.Query(ctx, `SELECT a.code, (l.debit*100)::bigint, (l.credit*100)::bigint, l.memo
		FROM journal_lines l JOIN gl_accounts a ON a.id = l.account_id WHERE l.journal_id = $1 ORDER BY l.line_no`, out.ID)
	if err != nil {
		return
	}
	out.Lines, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (l ExtLine, err error) {
		err = r.Scan(&l.AccountCode, &l.Debit, &l.Credit, &l.Memo)
		return
	})
	for _, l := range out.Lines {
		out.Total += l.Debit
	}
	return
}

var extSource = regexp.MustCompile(`^[a-z0-9._-]{1,40}$`)

func lockExt(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, source, ref string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, companyID.String()+"|"+source+"|"+ref)
	return err
}

// extLines memeriksa isi kiriman dan memetakan kode akun. Harus seimbang, akunnya aktif dan bukan induk, dan periodenya
// tidak tertutup (periode yang belum dibuat masih boleh; diperiksa lagi saat posting).
func extLines(ctx context.Context, tx pgx.Tx, in ExtJournalUpdate) (d time.Time, ji JournalInput, err error) {
	ji = JournalInput{Date: in.Date, Memo: in.Memo, Lines: make([]Line, len(in.Lines))}
	codes := make([]string, len(in.Lines))
	for i, l := range in.Lines {
		ji.Lines[i] = Line{AccountID: uuid.New(), Debit: l.Debit, Credit: l.Credit, Memo: l.Memo} // id sementara, diganti setelah kode dipetakan
		codes[i] = l.AccountCode
	}
	if d, err = ji.normalize(); err != nil {
		return
	}
	rows, err := tx.Query(ctx, `SELECT code, id, active, is_group, class FROM gl_accounts WHERE code = ANY($1)`, codes)
	if err != nil {
		return
	}
	byCode, accts := map[string]uuid.UUID{}, map[uuid.UUID]acctInfo{}
	for rows.Next() {
		var c string
		var id uuid.UUID
		var a acctInfo
		if err = rows.Scan(&c, &id, &a.Active, &a.IsGroup, &a.Class); err != nil {
			rows.Close()
			return
		}
		byCode[c], accts[id] = id, a
	}
	if err = rows.Err(); err != nil {
		return
	}
	for i, c := range codes {
		id, ok := byCode[c]
		if !ok {
			return d, ji, ErrAccountInvalid
		}
		ji.Lines[i].AccountID = id
	}
	if err = checkEntry("general", ji.Lines, accts); err != nil {
		return
	}
	var closed bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM accounting_periods WHERE $1::date BETWEEN start_date AND end_date AND status <> 'open')`, d).Scan(&closed); err == nil && closed {
		err = ErrPeriodClosed
	}
	return
}

// ExternalJournal membuat draf jurnal; created=false bila (source, ref) sudah pernah masuk (isi lama dikembalikan, tidak ditimpa).
func (s *Service) ExternalJournal(ctx context.Context, companyID, keyID uuid.UUID, in ExtJournalInput) (out ExtJournal, created bool, err error) {
	if !extSource.MatchString(in.Source) || in.Ref == "" || len(in.Ref) > 100 {
		return out, false, ErrInvalid
	}
	err = s.co.System(ctx, companyID, func(tx pgx.Tx) error {
		// kunci per (source, ref): dua kiriman bersamaan tidak membuat dua jurnal
		if err := lockExt(ctx, tx, companyID, in.Source, in.Ref); err != nil {
			return err
		}
		if out, err = extJournal(ctx, tx, in.Source, in.Ref); !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		d, ji, err := extLines(ctx, tx, ExtJournalUpdate{Date: in.Date, Memo: in.Memo, Lines: in.Lines})
		if err != nil {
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

// extDraft mengunci draf milik (source, ref); ErrJournalPosted bila sudah diposting.
func extDraft(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, source, ref string) (id uuid.UUID, err error) {
	if err = lockExt(ctx, tx, companyID, source, ref); err != nil {
		return
	}
	err = tx.QueryRow(ctx, `SELECT journal_id FROM external_journals WHERE source = $1 AND ref = $2`, source, ref).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return id, ErrNotFound
	} else if err != nil {
		return
	}
	_, _, err = lockDraft(ctx, tx, id)
	return
}

// UpdateExternalJournal mengganti isi draf kiriman sumber luar. Jurnal terposting tidak pernah diubah.
func (s *Service) UpdateExternalJournal(ctx context.Context, companyID, keyID uuid.UUID, source, ref string, in ExtJournalUpdate) (out ExtJournal, err error) {
	err = s.co.System(ctx, companyID, func(tx pgx.Tx) error {
		id, err := extDraft(ctx, tx, companyID, source, ref)
		if err != nil {
			return err
		}
		d, ji, err := extLines(ctx, tx, in)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE journals SET journal_date = $2, memo = $3 WHERE id = $1`, id, d, ji.Memo); err != nil {
			return err
		}
		if err := saveLines(ctx, tx, companyID, id, ji.Lines); err != nil {
			return err
		}
		if out, err = extJournal(ctx, tx, source, ref); err != nil {
			return err
		}
		return activity.Log(ctx, tx, companyID, uuid.Nil, "journal.update", "journal", id.String(), map[string]any{"lines": len(in.Lines), "source": source, "ref": ref, "api_key": keyID})
	})
	return
}

// DeleteExternalJournal menghapus draf kiriman sumber luar; (source, ref) bebas dipakai lagi.
func (s *Service) DeleteExternalJournal(ctx context.Context, companyID, keyID uuid.UUID, source, ref string) error {
	return s.co.System(ctx, companyID, func(tx pgx.Tx) error {
		id, err := extDraft(ctx, tx, companyID, source, ref)
		if err != nil {
			return err
		}
		return deleteDraft(ctx, tx, companyID, uuid.Nil, id, map[string]any{"source": source, "ref": ref, "api_key": keyID})
	})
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

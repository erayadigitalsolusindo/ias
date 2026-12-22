package ledger

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/rbac"
)

// Alur tutup periode: review pendapatan (1) -> review pengeluaran (2) -> rekonsiliasi kas/bank (3) -> neraca lajur,
// ajukan (submitted) -> disetujui orang lain (closed). Persetujuan memposting laba bersih ke laba ditahan.
// Izin: journal.edit untuk review, journal.create untuk mengajukan, settings.approve untuk menyetujui/mengembalikan/membuka.

var (
	ErrPeriodStep        = errors.New("PERIOD_STEP")          // langkah sebelumnya belum selesai
	ErrPeriodRecon       = errors.New("PERIOD_RECON")         // ada akun kas/bank yang belum direkonsiliasi
	ErrPeriodSelfApprove = errors.New("PERIOD_SELF_APPROVE")  // pengaju tidak boleh menyetujui sendiri
	ErrPeriodAccounts    = errors.New("PERIOD_CLOSE_ACCOUNT") // akun laba ditahan / laba berjalan belum ditentukan
)

const lastReview = 3

type periodRow struct {
	id             uuid.UUID
	year           int
	start, end     time.Time
	status         string
	review         int
	submittedBy    *uuid.UUID
	closingJournal *uuid.UUID
}

// lockPeriod: FOR UPDATE; posting memegang FOR SHARE pada baris ini, jadi tutup dan posting tidak saling menyalip.
func lockPeriod(ctx context.Context, tx pgx.Tx, id uuid.UUID) (p periodRow, err error) {
	p.id = id
	err = tx.QueryRow(ctx, `SELECT fiscal_year, start_date, end_date, status, review_step, submitted_by, closing_journal_id FROM accounting_periods WHERE id = $1 FOR UPDATE`, id).
		Scan(&p.year, &p.start, &p.end, &p.status, &p.review, &p.submittedBy, &p.closingJournal)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return
}

func (p periodRow) month() string { return p.start.Format("2006-01") }

// closable memeriksa status, urutan, dan draf sebelum mengajukan (status open) atau menyetujui (status submitted).
func (p periodRow) closable(ctx context.Context, tx pgx.Tx, want string) error {
	var prev *string
	var drafts int
	if err := tx.QueryRow(ctx, `SELECT (SELECT status FROM accounting_periods WHERE start_date < $1 ORDER BY start_date DESC LIMIT 1),
		(SELECT count(*) FROM journals WHERE status = 'draft' AND journal_date BETWEEN $1 AND $2)`, p.start, p.end).Scan(&prev, &drafts); err != nil {
		return err
	}
	return checkClose(p.status, want, prev, drafts)
}

const touchesRevenue = `EXISTS (SELECT 1 FROM journal_lines l JOIN gl_accounts a ON a.id = l.account_id WHERE l.journal_id = j.id AND a.class = 'revenue')`

// ReviewPeriod mencatat satu langkah review selesai. Langkah 1: draf yang menyentuh pendapatan sudah diposting; 2: semua draf lain
// (kecuali penutup tahun, yang baru benar setelah penyesuaian); 3: semua akun kas/bank sudah direkonsiliasi.
func (s *Service) ReviewPeriod(ctx context.Context, cl auth.Claims, id uuid.UUID, step int) error {
	if step < 1 || step > lastReview {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "journal", "edit", func(tx pgx.Tx) error {
		p, err := lockPeriod(ctx, tx, id)
		if err != nil {
			return err
		}
		if p.status != "open" {
			return ErrConflict
		}
		if step > p.review+1 {
			return ErrPeriodStep
		}
		if step == lastReview {
			err = checkRecon(ctx, tx, p)
		} else {
			q := `SELECT EXISTS (SELECT 1 FROM journals j WHERE j.status = 'draft' AND j.kind <> 'closing' AND j.journal_date BETWEEN $1 AND $2`
			if step == 1 {
				q += ` AND ` + touchesRevenue
			}
			var drafts bool
			if err = tx.QueryRow(ctx, q+`)`, p.start, p.end).Scan(&drafts); err == nil && drafts {
				err = ErrPeriodDrafts
			}
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE accounting_periods SET review_step = GREATEST(review_step, $2) WHERE id = $1`, id, step); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "period.review", "period", p.month(), map[string]any{"id": id, "step": step})
	})
}

func (s *Service) SubmitPeriod(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "journal", "create", func(tx pgx.Tx) error {
		p, err := lockPeriod(ctx, tx, id)
		if err != nil {
			return err
		}
		if err = p.closable(ctx, tx, "open"); err != nil {
			return err
		}
		if p.review < lastReview {
			return ErrPeriodStep
		}
		if err = checkRecon(ctx, tx, p); err != nil { // penyesuaian bisa mengubah saldo bank setelah langkah 3
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE accounting_periods SET status = 'submitted', submitted_by = $2, submitted_at = now() WHERE id = $1`, id, cl.Account); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "period.submit", "period", p.month(), map[string]any{"id": id})
	})
}

// CloseInput: hanya dipakai bila COA belum punya akun sistemnya (COA hasil impor); pilihannya diingat untuk penutupan berikutnya.
type CloseInput struct {
	RetainedAccountID *uuid.UUID `json:"retained_account_id"`
	CurrentAccountID  *uuid.UUID `json:"current_account_id"`
}

// ClosePeriod menyetujui periode yang diajukan: laba bersih (D) ke laba ditahan (K), lalu periode dikunci.
func (s *Service) ClosePeriod(ctx context.Context, cl auth.Claims, id uuid.UUID, in CloseInput) error {
	return s.co.Do(ctx, cl, "settings", "approve", func(tx pgx.Tx) error {
		p, err := lockPeriod(ctx, tx, id)
		if err != nil {
			return err
		}
		if err = p.closable(ctx, tx, "submitted"); err != nil {
			return err
		}
		if p.submittedBy != nil && *p.submittedBy == cl.Account {
			// Pengaju boleh menyetujui sendiri hanya bila tidak ada anggota lain yang berhak.
			var other bool
			if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM company_members m JOIN role_permissions r ON r.role_id = m.role_id
				WHERE m.company_id = $1 AND m.account_id <> $2 AND m.support_until IS NULL AND r.module = ANY($3) AND r.action = 'approve')`, cl.Company, cl.Account, rbac.CandidatesCtx(ctx, "settings")).Scan(&other); err != nil {
				return err
			}
			if other {
				return ErrPeriodSelfApprove
			}
		}
		jid, err := closeProfit(ctx, tx, cl, p, in)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE accounting_periods SET status = 'closed', closed_by = $2, closed_at = now(), closing_journal_id = $3 WHERE id = $1`, id, cl.Account, jid); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "period.close", "period", p.month(), map[string]any{"id": id, "journal": jid})
	})
}

// earningsAccounts: akun nominal dan akun laba tahun berjalan. Jurnal penutup bulanan mendebit laba tahun berjalan tanpa
// menyentuh akun nominal, jadi laba yang belum ditutup selalu jumlah keduanya.
const earningsAccounts = `(a.class IN ` + nominalClasses + ` OR a.sys_key = 'current_earnings')`

// unclosedProfit: laba tahun buku ini s/d `end` yang belum masuk laba ditahan (kredit positif).
func unclosedProfit(ctx context.Context, tx pgx.Tx, year int, end time.Time) (v Money, err error) {
	err = tx.QueryRow(ctx, `SELECT COALESCE(SUM(((l.credit - l.debit)*100)::bigint), 0)::bigint
		FROM journal_lines l JOIN journals j ON j.id = l.journal_id JOIN gl_accounts a ON a.id = l.account_id
		WHERE j.status = 'posted' AND j.journal_date BETWEEN (SELECT min(start_date) FROM accounting_periods WHERE fiscal_year = $1) AND $2 AND `+earningsAccounts, year, end).Scan(&v)
	return
}

// closingAccount: akun ber-sys_key; bila belum ada, akun pilihan pengguna ditandai dengan sys_key itu.
func closingAccount(ctx context.Context, tx pgx.Tx, key string, pick *uuid.UUID) (id uuid.UUID, err error) {
	err = tx.QueryRow(ctx, `SELECT id FROM gl_accounts WHERE sys_key = $1`, key).Scan(&id)
	if !errors.Is(err, pgx.ErrNoRows) {
		return
	}
	if pick == nil {
		return id, ErrPeriodAccounts
	}
	tag, err := tx.Exec(ctx, `UPDATE gl_accounts SET sys_key = $2 WHERE id = $1 AND sys_key IS NULL AND class = 'equity' AND active AND NOT is_group`, *pick, key)
	if err == nil && tag.RowsAffected() == 0 {
		err = ErrAccountInvalid
	}
	return *pick, err
}

// closeProfit memposting jurnal penutup bulanan; nil bila tidak ada laba yang perlu dipindah.
func closeProfit(ctx context.Context, tx pgx.Tx, cl auth.Claims, p periodRow, in CloseInput) (*uuid.UUID, error) {
	if v, err := unclosedProfit(ctx, tx, p.year, p.end); err != nil || v == 0 && in.CurrentAccountID == nil {
		return nil, err
	}
	current, err := closingAccount(ctx, tx, "current_earnings", in.CurrentAccountID)
	if err != nil {
		return nil, err
	}
	retained, err := closingAccount(ctx, tx, "retained_earnings", in.RetainedAccountID)
	if err != nil {
		return nil, err
	}
	profit, err := unclosedProfit(ctx, tx, p.year, p.end) // dihitung ulang: akun laba berjalan bisa baru saja ditandai
	if err != nil || profit == 0 {
		return nil, err
	}
	lines := []Line{{AccountID: current, Debit: profit}, {AccountID: retained, Credit: profit}}
	if profit < 0 {
		lines = []Line{{AccountID: retained, Debit: -profit}, {AccountID: current, Credit: -profit}}
	}
	// postDraft hanya menerima periode terbuka; barisnya terkunci, jadi transaksi lain tidak pernah melihat status ini.
	if _, err = tx.Exec(ctx, `UPDATE accounting_periods SET status = 'open' WHERE id = $1`, p.id); err != nil {
		return nil, err
	}
	id := uuid.New()
	if _, err = tx.Exec(ctx, `INSERT INTO journals (id, company_id, journal_date, memo, created_by) VALUES ($1,$2,$3,$4,$5)`,
		id, cl.Company, p.end, "Penutup periode "+p.month()+": laba bersih ke laba ditahan", cl.Account); err != nil {
		return nil, err
	}
	if err = saveLines(ctx, tx, cl.Company, id, lines); err != nil {
		return nil, err
	}
	_, err = postDraft(ctx, tx, cl, id)
	return &id, err
}

// ReopenPeriod mengembalikan periode yang diajukan ke pengaju, atau membuka periode tertutup dan membalik jurnal penutupnya.
func (s *Service) ReopenPeriod(ctx context.Context, cl auth.Claims, id uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" || len(reason) > 500 {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "settings", "approve", func(tx pgx.Tx) error {
		p, err := lockPeriod(ctx, tx, id)
		if err != nil {
			return err
		}
		var later bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM accounting_periods WHERE status <> 'open' AND start_date > $1)`, p.start).Scan(&later); err != nil {
			return err
		}
		if err = checkReopen(p.status, later); err != nil {
			return err
		}
		action := "period.reopen"
		if p.status == "submitted" {
			action = "period.reject"
		}
		if _, err = tx.Exec(ctx, `UPDATE accounting_periods SET status = 'open', review_step = CASE status WHEN 'closed' THEN 0 ELSE review_step END,
			submitted_by = NULL, submitted_at = NULL, closed_by = NULL, closed_at = NULL, closing_journal_id = NULL WHERE id = $1`, id); err != nil {
			return err
		}
		if p.closingJournal != nil {
			rev, err := reverseTx(ctx, tx, cl, *p.closingJournal, p.end)
			if err != nil {
				return err
			}
			if _, err = postDraft(ctx, tx, cl, rev); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, action, "period", p.month(), map[string]any{"id": id, "reason": reason})
	})
}

// ---- Bahan review ----

type PeriodBank struct {
	AccountID uuid.UUID `json:"account_id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Book      Money     `json:"book"`
	Statement *Money    `json:"statement"` // nil = belum direkonsiliasi per akhir periode
	Note      string    `json:"note"`
	OK        bool      `json:"ok"` // sudah direkonsiliasi; selisih harus dijelaskan di catatan
}

// periodBanks: akun kas/bank yang bersaldo atau bermutasi di periode itu, dengan pernyataan rekening koran per akhir periode.
func periodBanks(ctx context.Context, tx pgx.Tx, start, end time.Time) ([]PeriodBank, error) {
	rows, err := tx.Query(ctx, `SELECT a.id, a.code, a.name, b.book, (s.closing_balance*100)::bigint, COALESCE(s.note, '')
		FROM gl_accounts a
		JOIN (SELECT l.account_id, SUM(((l.debit - l.credit)*100)::bigint)::bigint AS book, bool_or(j.journal_date >= $1) AS moved
			FROM journal_lines l JOIN journals j ON j.id = l.journal_id AND j.status = 'posted' AND j.journal_date <= $2
			WHERE l.account_id IN (SELECT id FROM gl_accounts WHERE is_cash_bank) GROUP BY 1) b ON b.account_id = a.id
		LEFT JOIN bank_statements s ON s.account_id = a.id AND s.as_of = $2
		WHERE b.moved OR b.book <> 0 ORDER BY a.code`, start, end)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (b PeriodBank, err error) {
		err = r.Scan(&b.AccountID, &b.Code, &b.Name, &b.Book, &b.Statement, &b.Note)
		b.OK = b.Statement != nil && (*b.Statement == b.Book || b.Note != "")
		return
	})
}

func checkRecon(ctx context.Context, tx pgx.Tx, p periodRow) error {
	l, err := periodBanks(ctx, tx, p.start, p.end)
	if err != nil {
		return err
	}
	for _, b := range l {
		if !b.OK {
			return ErrPeriodRecon
		}
	}
	return nil
}

func periodDates(ctx context.Context, tx pgx.Tx, id uuid.UUID) (start, end time.Time, err error) {
	err = tx.QueryRow(ctx, `SELECT start_date, end_date FROM accounting_periods WHERE id = $1`, id).Scan(&start, &end)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return
}

func (s *Service) PeriodBanks(ctx context.Context, cl auth.Claims, id uuid.UUID) (out []PeriodBank, err error) {
	err = s.co.Do(ctx, cl, "journal", "view", func(tx pgx.Tx) error {
		start, end, err := periodDates(ctx, tx, id)
		if err == nil {
			out, err = periodBanks(ctx, tx, start, end)
		}
		return err
	})
	if out == nil {
		out = []PeriodBank{}
	}
	return
}

type PeriodEquityAccount struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
	Name string    `json:"name"`
}

// PeriodEquity: angka sebelum dan sesudah penutupan. Sesudah = laba ditahan + laba, laba belum ditutup nol; totalnya tetap.
type PeriodEquity struct {
	Retained *PeriodEquityAccount `json:"retained"` // nil = belum ditentukan di COA
	Current  *PeriodEquityAccount `json:"current"`
	Before   Money                `json:"before"` // saldo laba ditahan sebelum jurnal penutup periode ini
	Profit   Money                `json:"profit"` // laba yang (akan) dipindah ke laba ditahan
}

func (s *Service) PeriodEquity(ctx context.Context, cl auth.Claims, id uuid.UUID) (out PeriodEquity, err error) {
	err = s.co.Do(ctx, cl, "journal", "view", func(tx pgx.Tx) error {
		var year int
		var end time.Time
		var closed bool
		var jid *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT fiscal_year, end_date, status = 'closed', closing_journal_id FROM accounting_periods WHERE id = $1`, id).Scan(&year, &end, &closed, &jid)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		for key, dst := range map[string]**PeriodEquityAccount{"retained_earnings": &out.Retained, "current_earnings": &out.Current} {
			var a PeriodEquityAccount
			switch err := tx.QueryRow(ctx, `SELECT id, code, name FROM gl_accounts WHERE sys_key = $1`, key).Scan(&a.ID, &a.Code, &a.Name); {
			case err == nil:
				*dst = &a
			case !errors.Is(err, pgx.ErrNoRows):
				return err
			}
		}
		// Jurnal penutup periode ini dan pembaliknya tidak ikut "sebelum".
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(((l.credit - l.debit)*100)::bigint), 0)::bigint FROM journal_lines l
			JOIN journals j ON j.id = l.journal_id JOIN gl_accounts a ON a.id = l.account_id
			WHERE a.sys_key = 'retained_earnings' AND j.status = 'posted' AND j.journal_date <= $1 AND j.id IS DISTINCT FROM $2`, end, jid).Scan(&out.Before); err != nil {
			return err
		}
		if !closed {
			out.Profit, err = unclosedProfit(ctx, tx, year, end)
			return err
		}
		return tx.QueryRow(ctx, `SELECT COALESCE(SUM(((l.credit - l.debit)*100)::bigint), 0)::bigint FROM journal_lines l
			JOIN gl_accounts a ON a.id = l.account_id WHERE l.journal_id = $1 AND a.sys_key = 'retained_earnings'`, jid).Scan(&out.Profit)
	})
	return
}

type PeriodDoc struct {
	ID            uuid.UUID `json:"id"`
	Date          string    `json:"date"`
	Number        string    `json:"number"`
	Partner       string    `json:"partner"`
	Memo          string    `json:"memo"`
	Amount        Money     `json:"amount"`
	JournalID     uuid.UUID `json:"journal_id"`
	JournalNumber string    `json:"journal_number"` // kosong = masih draf
}

func periodJournals(where string) string {
	return `SELECT j.id, j.journal_date AS d, COALESCE(j.number, '') AS no, '' AS partner, j.memo,
		(SELECT COALESCE(sum(l.debit), 0) FROM journal_lines l WHERE l.journal_id = j.id) AS amount, j.id AS journal_id FROM journals j WHERE ` + where
}

// periodDocs: isi tab review. module = izin lihat yang dibutuhkan.
var periodDocs = map[string]struct{ module, sql string }{
	"invoices": {"sales", `SELECT i.id, i.doc_date AS d, i.number AS no, p.name AS partner, i.memo, CASE i.kind WHEN 'credit_note' THEN -i.total ELSE i.total END AS amount, i.journal_id
		FROM sales_invoices i JOIN partners p ON p.id = i.customer_id`},
	"receipts": {"sales", `SELECT i.id, i.receipt_date AS d, i.number AS no, COALESCE(p.name, '') AS partner, i.memo, i.amount, i.journal_id
		FROM sales_receipts i LEFT JOIN partners p ON p.id = i.customer_id`},
	"revenue_journals": {"journal", periodJournals(touchesRevenue)},
	"bills": {"purchase", `SELECT i.id, i.doc_date AS d, i.number AS no, p.name AS partner, i.memo, CASE i.kind WHEN 'debit_note' THEN -i.total ELSE i.total END AS amount, i.journal_id
		FROM purchase_bills i JOIN partners p ON p.id = i.supplier_id`},
	"payments": {"purchase", `SELECT i.id, i.pay_date AS d, i.number AS no, COALESCE(p.name, '') AS partner, i.memo, i.amount, i.journal_id
		FROM purchase_payments i LEFT JOIN partners p ON p.id = i.supplier_id`},
	"expenses": {"purchase", `SELECT i.id, i.exp_date AS d, i.number AS no, COALESCE(p.name, '') AS partner, i.memo, i.amount, i.journal_id
		FROM purchase_expenses i LEFT JOIN partners p ON p.id = i.supplier_id`},
	"other_journals": {"journal", periodJournals(`j.kind <> 'closing' AND NOT ` + touchesRevenue)},
}

// PeriodDocs: dokumen satu periode untuk satu tab review, beserta jurnalnya. draft = hanya yang jurnalnya belum diposting.
func (s *Service) PeriodDocs(ctx context.Context, cl auth.Claims, id uuid.UUID, kind string, draft bool, pg *Page) (out []PeriodDoc, err error) {
	src, ok := periodDocs[kind]
	if !ok {
		return nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, src.module, "view", func(tx pgx.Tx) error {
		start, end, err := periodDates(ctx, tx, id)
		if err != nil {
			return err
		}
		out, err = listPage(ctx, tx, pg, `SELECT x.id, to_char(x.d,'YYYY-MM-DD'), x.no, x.partner, x.memo, (x.amount*100)::bigint, x.journal_id, COALESCE(g.number, '')
			FROM (`+src.sql+`) x JOIN journals g ON g.id = x.journal_id
			WHERE x.d BETWEEN $1 AND $2 AND (NOT $3 OR g.status = 'draft')`, "x.d, x.no, x.id", "x.no, x.partner, x.memo", false, []any{start, end, draft},
			pgx.RowToStructByPos[PeriodDoc], func(d PeriodDoc) (string, string, uuid.UUID) { return d.Date, d.Number, d.ID })
		return err
	})
	if out == nil {
		out = []PeriodDoc{}
	}
	return
}

// ---- HTTP ----

func (h *Handler) periodRoutes(r chi.Router) {
	r.Get("/api/periods/{id}/docs", h.periodDocs)
	r.Get("/api/periods/{id}/banks", h.periodBanks)
	r.Get("/api/periods/{id}/equity", h.periodEquity)
	r.Post("/api/periods/{id}/review", h.reviewPeriod)
	r.Post("/api/periods/{id}/submit", h.submitPeriod)
	r.Post("/api/periods/{id}/close", h.closePeriod)
	r.Post("/api/periods/{id}/reopen", h.reopenPeriod)
}

func (h *Handler) periodDocs(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	pg := pageOf(r)
	draft, _ := strconv.ParseBool(r.URL.Query().Get("draft"))
	l, err := h.svc.PeriodDocs(r.Context(), claims(r), id, r.URL.Query().Get("kind"), draft, pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"docs": l, "next_cursor": pg.Next})
}

func (h *Handler) periodBanks(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	l, err := h.svc.PeriodBanks(r.Context(), claims(r), id)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"banks": l})
}

func (h *Handler) periodEquity(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	v, err := h.svc.PeriodEquity(r.Context(), claims(r), id)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

func (h *Handler) reviewPeriod(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		Step int `json:"step"`
	}
	if ok && body(w, r, &in) {
		done(w, h.svc.ReviewPeriod(r.Context(), claims(r), id, in.Step))
	}
}

func (h *Handler) submitPeriod(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.SubmitPeriod(r.Context(), claims(r), id))
	}
}

func (h *Handler) closePeriod(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in CloseInput
	if ok && body(w, r, &in) {
		done(w, h.svc.ClosePeriod(r.Context(), claims(r), id, in))
	}
}

func (h *Handler) reopenPeriod(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		Reason string `json:"reason"`
	}
	if ok && body(w, r, &in) {
		done(w, h.svc.ReopenPeriod(r.Context(), claims(r), id, in.Reason))
	}
}

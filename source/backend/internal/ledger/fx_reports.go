package ledger

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/fx"
)

// W20 (lanjutan W19): saldo piutang/hutang valas per mata uang (FR-FX-09) dan
// revaluasi kurs akhir periode + jurnal balik otomatis (FR-FX-08).

var ErrNothingToRevalue = errors.New("FX_NOTHING_TO_REVALUE")

// Sisa piutang/hutang dalam valas (sen) per $1; pasangan valas dari outstandingSQL/pOutstandingSQL.
const foreignOutstandingSQL = `(i.total_foreign*100)::bigint
	- (COALESCE((SELECT sum(a.amount_foreign) FROM sales_allocations a WHERE a.invoice_id=i.id AND a.alloc_date <= $1),0)*100)::bigint
	- (COALESCE((SELECT sum(c.total_foreign) FROM sales_invoices c WHERE c.ref_invoice_id=i.id AND c.doc_date <= $1),0)*100)::bigint`
const pForeignOutstandingSQL = `(i.total_foreign*100)::bigint
	- (COALESCE((SELECT sum(a.amount_foreign) FROM purchase_allocations a WHERE a.bill_id=i.id AND a.alloc_date <= $1),0)*100)::bigint
	- (COALESCE((SELECT sum(c.total_foreign) FROM purchase_bills c WHERE c.ref_bill_id=i.id AND c.doc_date <= $1),0)*100)::bigint`

// Saldo valas (sen) akun kas/bank a per $1: transaksi bank + pelunasan faktur/tagihan ke akun itu.
// shortcut: jurnal manual ke akun valas tidak punya nilai valas, catat jumlah valasnya bila jurnal manual valas dibuka.
const cashForeignSQL = `((
	COALESCE((SELECT sum(CASE WHEN e.kind IN ('receipt','transfer_in') THEN e.amount_foreign ELSE -e.amount_foreign END)
		FROM bank_fx_entries e WHERE e.account_id = a.id AND e.entry_date <= $1),0)
	+ COALESCE((SELECT sum(r.amount_foreign) FROM sales_receipts r WHERE r.cash_account_id = a.id AND r.currency = a.currency AND r.receipt_date <= $1),0)
	- COALESCE((SELECT sum(p.amount_foreign) FROM purchase_payments p WHERE p.cash_account_id = a.id AND p.currency = a.currency AND p.pay_date <= $1),0)
	)*100)::bigint`

type FXBalanceRow struct {
	Currency      string `json:"currency"`
	Count         int    `json:"count"`
	Receivable    Money  `json:"receivable"` // valas (sen)
	Payable       Money  `json:"payable"`
	ReceivableIDR Money  `json:"receivable_idr"`
	PayableIDR    Money  `json:"payable_idr"`
	OverdueIDR    Money  `json:"overdue_idr"`
}

type FXCashRow struct {
	AccountID uuid.UUID `json:"account_id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Currency  string    `json:"currency"`
	Foreign   Money     `json:"foreign"`
	IDR       Money     `json:"idr"`
}

type FXBalances struct {
	AsOf               string         `json:"as_of"`
	Rows               []FXBalanceRow `json:"rows"`
	Cash               []FXCashRow    `json:"cash"`
	TotalReceivableIDR Money          `json:"total_receivable_idr"`
	TotalPayableIDR    Money          `json:"total_payable_idr"`
	TotalCashIDR       Money          `json:"total_cash_idr"`
	// Kurs yang dipakai; kosong bila dinilai dengan kurs dokumen.
	Rates []fx.RateResult `json:"rates"`
}

// FXBalances: sisa piutang & hutang valas per mata uang pada satu tanggal, dinilai kurs dokumen,
// atau (latest) kurs terbaru sampai tanggal itu. Hanya tampilan: jurnal tidak berubah, itu tugas RevalueFX.
func (s *Service) FXBalances(ctx context.Context, cl auth.Claims, asOf string, latest bool) (out FXBalances, err error) {
	d, err := parseDate(asOf)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 {
		return out, ErrInvalid
	}
	out.AsOf, out.Rows, out.Cash, out.Rates = asOf, []FXBalanceRow{}, []FXCashRow{}, []fx.RateResult{}
	if latest && s.refreshRates != nil && asOf == time.Now().In(fx.WIB).Format("2006-01-02") {
		s.refreshRates(ctx)
	}
	now := time.Now() // sesudah penyegaran: RateFor mengabaikan snapshot yang lebih baru dari now
	overdueForeign := map[string]Money{}
	idx := map[string]int{}
	get := func(cur string) *FXBalanceRow {
		if i, ok := idx[cur]; ok {
			return &out.Rows[i]
		}
		idx[cur] = len(out.Rows)
		out.Rows = append(out.Rows, FXBalanceRow{Currency: cur})
		return &out.Rows[len(out.Rows)-1]
	}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT i.currency, count(*), COALESCE(sum(`+outstandingSQL+`),0)::bigint,
			COALESCE(sum(CASE WHEN i.due_date < $1 THEN `+outstandingSQL+` ELSE 0 END),0)::bigint,
			COALESCE(sum(`+foreignOutstandingSQL+`),0)::bigint,
			COALESCE(sum(CASE WHEN i.due_date < $1 THEN `+foreignOutstandingSQL+` ELSE 0 END),0)::bigint
			FROM sales_invoices i WHERE i.kind='invoice' AND i.currency <> 'IDR' AND i.doc_date <= $1
			GROUP BY i.currency HAVING sum(`+outstandingSQL+`) <> 0 ORDER BY i.currency`, d)
		if err != nil {
			return err
		}
		for rows.Next() {
			var cur string
			var cnt int
			var idr, overdue, foreign, foreignOverdue Money
			if err := rows.Scan(&cur, &cnt, &idr, &overdue, &foreign, &foreignOverdue); err != nil {
				rows.Close()
				return err
			}
			r := get(cur)
			r.Count, r.ReceivableIDR, r.OverdueIDR = r.Count+cnt, r.ReceivableIDR+idr, r.OverdueIDR+overdue
			r.Receivable, overdueForeign[cur] = foreign, foreignOverdue
			out.TotalReceivableIDR += idr
		}
		if err := rows.Err(); err != nil {
			return err
		}
		prows, err := tx.Query(ctx, `SELECT i.currency, count(*), COALESCE(sum(`+pOutstandingSQL+`),0)::bigint,
			COALESCE(sum(`+pForeignOutstandingSQL+`),0)::bigint
			FROM purchase_bills i WHERE i.kind='bill' AND i.currency <> 'IDR' AND i.doc_date <= $1
			GROUP BY i.currency HAVING sum(`+pOutstandingSQL+`) <> 0 ORDER BY i.currency`, d)
		if err != nil {
			return err
		}
		defer prows.Close()
		for prows.Next() {
			var cur string
			var cnt int
			var idr, foreign Money
			if err := prows.Scan(&cur, &cnt, &idr, &foreign); err != nil {
				return err
			}
			r := get(cur)
			r.Count, r.PayableIDR = r.Count+cnt, r.PayableIDR+idr
			r.Payable = foreign
			out.TotalPayableIDR += idr
		}
		if err := prows.Err(); err != nil {
			return err
		}
		// Kas/bank valas: nilai rupiah dari buku besar.
		crows, err := tx.Query(ctx, `SELECT a.id, a.code, a.name, a.currency,
			`+cashForeignSQL+`,
			COALESCE((SELECT sum((l.debit-l.credit)*100) FROM journal_lines l JOIN journals j ON j.id=l.journal_id
				WHERE l.account_id = a.id AND j.status='posted' AND j.journal_date <= $1),0)::bigint
			FROM gl_accounts a WHERE a.is_cash_bank AND a.active AND a.currency <> 'IDR' ORDER BY a.code`, d)
		if err != nil {
			return err
		}
		defer crows.Close()
		for crows.Next() {
			var c FXCashRow
			if err := crows.Scan(&c.AccountID, &c.Code, &c.Name, &c.Currency, &c.Foreign, &c.IDR); err != nil {
				return err
			}
			out.Cash = append(out.Cash, c)
			out.TotalCashIDR += c.IDR
		}
		if err := crows.Err(); err != nil || !latest {
			return err
		}
		return out.revalue(ctx, tx, d, now, overdueForeign)
	})
	return
}

// revalue mengganti nilai rupiah dengan nilai valas × kurs terbaru sampai tanggal d.
func (b *FXBalances) revalue(ctx context.Context, tx pgx.Tx, d, now time.Time, overdue map[string]Money) error {
	rates := map[string]string{}
	value := func(cur string, foreign Money) (Money, error) {
		if _, ok := rates[cur]; !ok {
			res, err := fx.RateFor(ctx, tx, cur, d, now)
			if errors.Is(err, fx.ErrRateMissing) {
				return 0, ErrRateMissing
			}
			if err != nil {
				return 0, err
			}
			rates[cur] = res.Rate
			b.Rates = append(b.Rates, res)
		}
		// Bukan idrOf: saldo kas valas boleh negatif.
		v, err := fx.MulSen(int64(foreign), rates[cur])
		return Money(v), err
	}
	b.TotalReceivableIDR, b.TotalPayableIDR, b.TotalCashIDR = 0, 0, 0
	var err error
	for i := range b.Rows {
		r := &b.Rows[i]
		if r.ReceivableIDR, err = value(r.Currency, r.Receivable); err != nil {
			return err
		}
		if r.PayableIDR, err = value(r.Currency, r.Payable); err != nil {
			return err
		}
		if r.OverdueIDR, err = value(r.Currency, overdue[r.Currency]); err != nil {
			return err
		}
		b.TotalReceivableIDR += r.ReceivableIDR
		b.TotalPayableIDR += r.PayableIDR
	}
	for i := range b.Cash {
		c := &b.Cash[i]
		// Tanpa nilai valas (mis. hanya jurnal manual) nilai buku dipertahankan, sama seperti RevalueFX.
		if c.Foreign != 0 {
			if c.IDR, err = value(c.Currency, c.Foreign); err != nil {
				return err
			}
		}
		b.TotalCashIDR += c.IDR
	}
	return nil
}

type RevalueRow struct {
	Currency string `json:"currency"`
	Side     string `json:"side"` // receivable | payable
	Foreign  Money  `json:"foreign"`
	Booked   Money  `json:"booked"`
	Closing  Money  `json:"closing"`
	Diff     Money  `json:"diff"`
}

type RevalueResult struct {
	Date           string       `json:"date"`
	ReversalDate   string       `json:"reversal_date"`
	Rows           []RevalueRow `json:"rows"`
	TotalDiff      Money        `json:"total_diff"`
	JournalNumber  string       `json:"journal_number"`
	ReversalNumber string       `json:"reversal_number"`
}

// RevalueFX menilai ulang piutang/hutang valas yang masih terbuka pada tanggal tertentu memakai kurs
// tanggal itu, lalu memosting jurnal revaluasi + jurnal balik sehari sesudahnya.
func (s *Service) RevalueFX(ctx context.Context, cl auth.Claims, date string) (out RevalueResult, err error) {
	d, err := parseDate(date)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 {
		return out, ErrInvalid
	}
	now := time.Now()
	out.Date, out.ReversalDate, out.Rows = date, d.AddDate(0, 0, 1).Format("2006-01-02"), []RevalueRow{}
	err = s.co.Do(ctx, cl, "journal", "approve", func(tx pgx.Tx) error {
		var ss SalesSettings
		switch e := tx.QueryRow(ctx, settingsSelect).Scan(&ss.AR, &ss.Revenue, &ss.Tax, &ss.Advance, &ss.TermDays); {
		case e == nil:
		case errors.Is(e, pgx.ErrNoRows):
			return ErrSalesSettings
		default:
			return e
		}
		var ps PurchaseSettings
		hasPS := true
		if err := ps.scan(tx.QueryRow(ctx, pSettingsSelect)); err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			hasPS = false
		}
		gain, loss, err := fxAccounts(ctx, tx)
		if err != nil {
			return err
		}
		codes := map[string]bool{}
		arRows, err := tx.Query(ctx, `SELECT i.currency, to_char(i.doc_date,'YYYY-MM-DD'),
			`+foreignOutstandingSQL+`,
			`+outstandingSQL+`
			FROM sales_invoices i WHERE i.kind='invoice' AND i.currency <> 'IDR' AND i.doc_date <= $1`, d)
		if err != nil {
			return err
		}
		type doc struct {
			cur     string
			foreign Money
			booked  Money
		}
		var docs []doc
		for arRows.Next() {
			var x doc
			var _date string
			if err := arRows.Scan(&x.cur, &_date, &x.foreign, &x.booked); err != nil {
				arRows.Close()
				return err
			}
			if x.foreign > 0 {
				docs = append(docs, x)
				codes[x.cur] = true
			}
		}
		if err := arRows.Err(); err != nil {
			return err
		}
		var aps []doc
		apRows, err := tx.Query(ctx, `SELECT i.currency,
			`+pForeignOutstandingSQL+`,
			`+pOutstandingSQL+`
			FROM purchase_bills i WHERE i.kind='bill' AND i.currency <> 'IDR' AND i.doc_date <= $1`, d)
		if err != nil {
			return err
		}
		for apRows.Next() {
			var x doc
			if err := apRows.Scan(&x.cur, &x.foreign, &x.booked); err != nil {
				apRows.Close()
				return err
			}
			if x.foreign > 0 {
				aps = append(aps, x)
				codes[x.cur] = true
			}
		}
		if err := apRows.Err(); err != nil {
			return err
		}
		// Satu baris per (mata uang, sisi) supaya laporan mudah dibaca.
		type sideKey struct{ cur, side string }
		type agg struct{ foreign, booked, closing Money }
		sums := map[sideKey]*agg{}
		add := func(cur, side string, foreign, booked, closing Money) {
			k := sideKey{cur, side}
			a, ok := sums[k]
			if !ok {
				a = &agg{}
				sums[k] = a
			}
			a.foreign, a.booked, a.closing = a.foreign+foreign, a.booked+booked, a.closing+closing
		}
		order := []sideKey{}
		var totalDiff Money
		for _, x := range docs {
			res, err := fx.RateFor(ctx, tx, x.cur, d, now)
			if err != nil {
				if errors.Is(err, fx.ErrRateMissing) {
					return ErrRateMissing
				}
				return err
			}
			closing, err := idrOf(x.foreign, res.Rate)
			if err != nil {
				return err
			}
			order = append(order, sideKey{x.cur, "receivable"})
			add(x.cur, "receivable", x.foreign, x.booked, closing)
			totalDiff += closing - x.booked
		}
		if len(aps) > 0 && !hasPS {
			return ErrPurchaseSettings
		}
		for _, x := range aps {
			res, err := fx.RateFor(ctx, tx, x.cur, d, now)
			if err != nil {
				if errors.Is(err, fx.ErrRateMissing) {
					return ErrRateMissing
				}
				return err
			}
			closing, err := idrOf(x.foreign, res.Rate)
			if err != nil {
				return err
			}
			order = append(order, sideKey{x.cur, "payable"})
			add(x.cur, "payable", x.foreign, x.booked, closing)
			totalDiff -= closing - x.booked
		}
		var jl []Line
		// Kas/bank valas ikut dinilai ulang: nilai valas × kurs vs saldo rupiah buku besar.
		cashRows, err := tx.Query(ctx, `SELECT a.id, a.currency,
			`+cashForeignSQL+`
			FROM gl_accounts a WHERE a.is_cash_bank AND a.active AND a.currency <> 'IDR' ORDER BY a.code`, d)
		if err != nil {
			return err
		}
		type cashAcc struct {
			id      uuid.UUID
			cur     string
			foreign Money
		}
		var cashAccs []cashAcc
		for cashRows.Next() {
			var x cashAcc
			if err := cashRows.Scan(&x.id, &x.cur, &x.foreign); err != nil {
				cashRows.Close()
				return err
			}
			cashAccs = append(cashAccs, x)
		}
		if err := cashRows.Err(); err != nil {
			return err
		}
		for _, x := range cashAccs {
			if x.foreign <= 0 {
				continue
			}
			res, err := fx.RateFor(ctx, tx, x.cur, d, now)
			if err != nil {
				if errors.Is(err, fx.ErrRateMissing) {
					return ErrRateMissing
				}
				return err
			}
			closing, err := idrOf(x.foreign, res.Rate)
			if err != nil {
				return err
			}
			booked, err := glSum(ctx, tx, x.id, d)
			if err != nil {
				return err
			}
			diff := closing - booked
			out.Rows = append(out.Rows, RevalueRow{Currency: x.cur, Side: "cash", Foreign: x.foreign, Booked: booked, Closing: closing, Diff: diff})
			totalDiff += diff
			if diff > 0 {
				jl = append(jl, Line{AccountID: x.id, Debit: diff})
			} else if diff < 0 {
				jl = append(jl, Line{AccountID: x.id, Credit: -diff})
			}
		}
		seen := map[sideKey]bool{}
		for _, k := range order {
			if seen[k] {
				continue
			}
			seen[k] = true
			a := sums[k]
			diff := a.closing - a.booked
			out.Rows = append(out.Rows, RevalueRow{Currency: k.cur, Side: k.side, Foreign: a.foreign, Booked: a.booked, Closing: a.closing, Diff: diff})
			if diff == 0 {
				continue
			}
			if k.side == "receivable" {
				if diff > 0 {
					jl = append(jl, Line{AccountID: *ss.AR, Debit: diff})
				} else {
					jl = append(jl, Line{AccountID: *ss.AR, Credit: -diff})
				}
			} else {
				if diff > 0 {
					jl = append(jl, Line{AccountID: *ps.AP, Credit: diff})
				} else {
					jl = append(jl, Line{AccountID: *ps.AP, Debit: -diff})
				}
			}
		}
		if len(out.Rows) == 0 {
			return ErrNothingToRevalue
		}
		// Sisa selisih masuk akun laba/rugi selisih kurs.
		var net Money
		for _, l := range jl {
			net += l.Debit - l.Credit
		}
		if net > 0 {
			jl = append(jl, Line{AccountID: *gain, Credit: net})
		} else if net < 0 {
			jl = append(jl, Line{AccountID: *loss, Debit: -net})
		}
		if len(jl) == 0 {
			return ErrNothingToRevalue
		}
		out.TotalDiff = totalDiff
		jid, err := postAuto(ctx, tx, cl, d, "Revaluasi kurs "+date, jl)
		if err != nil {
			return err
		}
		var num string
		if err := tx.QueryRow(ctx, `SELECT COALESCE(number,'') FROM journals WHERE id=$1`, jid).Scan(&num); err != nil {
			return err
		}
		rev := make([]Line, 0, len(jl))
		for _, l := range jl {
			rev = append(rev, Line{AccountID: l.AccountID, Debit: l.Credit, Credit: l.Debit})
		}
		rid, err := postAuto(ctx, tx, cl, d.AddDate(0, 0, 1), "Pembalik revaluasi kurs "+num, rev)
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(number,'') FROM journals WHERE id=$1`, rid).Scan(&out.ReversalNumber); err != nil {
			return err
		}
		out.JournalNumber = num
		return activity.Log(ctx, tx, cl.Company, cl.Account, "fx.revalue", "journal", jid.String(),
			map[string]any{"date": date, "reversal": out.ReversalNumber, "diff": totalDiff.String()})
	})
	return
}

// ---- HTTP ----

func (h *Handler) fxReportRoutes(r chi.Router) {
	r.Get("/api/fx/balances", h.fxBalances)
	r.Post("/api/fx/revalue", h.revalueFX)
}

func (h *Handler) fxBalances(w http.ResponseWriter, r *http.Request) {
	asOf := r.URL.Query().Get("as_of")
	if asOf == "" {
		asOf = time.Now().Format("2006-01-02")
	}
	rates := r.URL.Query().Get("rates")
	if rates != "" && rates != "latest" {
		fail(w, ErrInvalid)
		return
	}
	v, err := h.svc.FXBalances(r.Context(), claims(r), asOf, rates == "latest")
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

func (h *Handler) revalueFX(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Date string `json:"date"`
	}
	if body(w, r, &in) {
		v, err := h.svc.RevalueFX(r.Context(), claims(r), in.Date)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 200, v)
	}
}

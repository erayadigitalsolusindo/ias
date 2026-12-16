package ledger

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
)

// Laporan piutang & penjualan (W13–14). Izin: reports/view.

type AgingRow struct {
	CustomerID   uuid.UUID `json:"customer_id"`
	CustomerName string    `json:"customer_name"`
	Current      Money     `json:"current"` // belum jatuh tempo
	D1_30        Money     `json:"d1_30"`
	D31_60       Money     `json:"d31_60"`
	D61_90       Money     `json:"d61_90"`
	Over90       Money     `json:"over90"`
	Total        Money     `json:"total"`
}

type AgingReport struct {
	AsOf   string     `json:"as_of"`
	Rows   []AgingRow `json:"rows"`
	Totals AgingRow   `json:"totals"`
}

func (a *AgingRow) add(days int, v Money) {
	switch {
	case days <= 0:
		a.Current += v
	case days <= 30:
		a.D1_30 += v
	case days <= 60:
		a.D31_60 += v
	case days <= 90:
		a.D61_90 += v
	default:
		a.Over90 += v
	}
	a.Total += v
}

// ReceivablesAging: sisa piutang per pelanggan per usia lewat jatuh tempo, per tanggal asof.
func (s *Service) ReceivablesAging(ctx context.Context, cl auth.Claims, asof string) (rep AgingReport, err error) {
	d, e := parseDate(asof)
	if e != nil {
		return rep, ErrInvalid
	}
	rep.AsOf, rep.Rows = asof, []AgingRow{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT i.customer_id, p.name, ($1::date - i.due_date)::int, `+outstandingSQL+`
			FROM sales_invoices i JOIN partners p ON p.id = i.customer_id WHERE i.kind='invoice' AND i.doc_date <= $1 ORDER BY p.name, i.due_date`, d)
		if err != nil {
			return err
		}
		defer rows.Close()
		idx := map[uuid.UUID]int{}
		for rows.Next() {
			var cid uuid.UUID
			var name string
			var days int
			var out Money
			if err := rows.Scan(&cid, &name, &days, &out); err != nil {
				return err
			}
			if out <= 0 {
				continue
			}
			i, ok := idx[cid]
			if !ok {
				i = len(rep.Rows)
				idx[cid] = i
				rep.Rows = append(rep.Rows, AgingRow{CustomerID: cid, CustomerName: name})
			}
			rep.Rows[i].add(days, out)
			rep.Totals.add(days, out)
		}
		return rows.Err()
	})
	return
}

type CardEntry struct {
	Date    string `json:"date"`
	Ref     string `json:"ref"`
	Kind    string `json:"kind"` // invoice | credit_note | receipt
	Debit   Money  `json:"debit"`
	Credit  Money  `json:"credit"`
	Balance Money  `json:"balance"`
}

type CardReport struct {
	CustomerName string      `json:"customer_name"`
	Opening      Money       `json:"opening"`
	Entries      []CardEntry `json:"entries"`
	Closing      Money       `json:"closing"`
}

// ReceivablesCard: kartu piutang satu pelanggan (faktur +, alokasi & nota kredit −) dengan saldo berjalan.
func (s *Service) ReceivablesCard(ctx context.Context, cl auth.Claims, customer uuid.UUID, from, to string) (rep CardReport, err error) {
	f, e1 := parseDate(from)
	t, e2 := parseDate(to)
	if e1 != nil || e2 != nil || t.Before(f) {
		return rep, ErrInvalid
	}
	rep.Entries = []CardEntry{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT name FROM partners WHERE id=$1 AND kind='customer'`, customer).Scan(&rep.CustomerName); err != nil {
			return ErrNotFound
		}
		rows, err := tx.Query(ctx, `SELECT d, to_char(d,'YYYY-MM-DD'), ref, kind, dr, cr FROM (
			SELECT doc_date d, number ref, kind, CASE WHEN kind='invoice' THEN (total*100)::bigint ELSE 0 END dr, CASE WHEN kind='credit_note' THEN (total*100)::bigint ELSE 0 END cr
			  FROM sales_invoices WHERE customer_id=$1
			UNION ALL
			SELECT a.alloc_date, r.number, 'receipt', 0, (a.amount*100)::bigint
			  FROM sales_allocations a JOIN sales_receipts r ON r.id=a.receipt_id WHERE r.customer_id=$1) x
			WHERE d <= $2 ORDER BY d, ref`, customer, t)
		if err != nil {
			return err
		}
		defer rows.Close()
		var bal Money
		for rows.Next() {
			var d time.Time
			var e CardEntry
			if err := rows.Scan(&d, &e.Date, &e.Ref, &e.Kind, &e.Debit, &e.Credit); err != nil {
				return err
			}
			bal += e.Debit - e.Credit
			if d.Before(f) {
				rep.Opening = bal
				continue
			}
			e.Balance = bal
			rep.Entries = append(rep.Entries, e)
		}
		rep.Closing = bal
		return rows.Err()
	})
	return
}

type SalesRow struct {
	Date         string `json:"date"`
	Number       string `json:"number"`
	Kind         string `json:"kind"`
	CustomerName string `json:"customer_name"`
	Net          Money  `json:"net"` // nota kredit bernilai negatif
	Tax          Money  `json:"tax"`
	Total        Money  `json:"total"`
}

type SalesReport struct {
	Rows   []SalesRow `json:"rows"`
	Net    Money      `json:"net"`
	Tax    Money      `json:"tax"`
	Total  Money      `json:"total"`
	ByCust []SalesRow `json:"by_customer"` // Number kosong; jumlah per pelanggan
}

func (s *Service) SalesReport(ctx context.Context, cl auth.Claims, from, to string) (rep SalesReport, err error) {
	f, e1 := parseDate(from)
	t, e2 := parseDate(to)
	if e1 != nil || e2 != nil || t.Before(f) {
		return rep, ErrInvalid
	}
	rep.Rows, rep.ByCust = []SalesRow{}, []SalesRow{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT to_char(i.doc_date,'YYYY-MM-DD'), i.number, i.kind, p.name,
			((CASE WHEN i.kind='invoice' THEN 1 ELSE -1 END)*i.net*100)::bigint, ((CASE WHEN i.kind='invoice' THEN 1 ELSE -1 END)*i.tax*100)::bigint, ((CASE WHEN i.kind='invoice' THEN 1 ELSE -1 END)*i.total*100)::bigint
			FROM sales_invoices i JOIN partners p ON p.id = i.customer_id WHERE i.doc_date BETWEEN $1 AND $2 ORDER BY i.doc_date, i.number`, f, t)
		if err != nil {
			return err
		}
		rep.Rows, err = pgx.CollectRows(rows, pgx.RowToStructByPos[SalesRow])
		if err != nil {
			return err
		}
		idx := map[string]int{}
		for _, r := range rep.Rows {
			rep.Net, rep.Tax, rep.Total = rep.Net+r.Net, rep.Tax+r.Tax, rep.Total+r.Total
			i, ok := idx[r.CustomerName]
			if !ok {
				i = len(rep.ByCust)
				idx[r.CustomerName] = i
				rep.ByCust = append(rep.ByCust, SalesRow{CustomerName: r.CustomerName})
			}
			c := &rep.ByCust[i]
			c.Net, c.Tax, c.Total = c.Net+r.Net, c.Tax+r.Tax, c.Total+r.Total
		}
		return nil
	})
	return
}

// ---- HTTP ----

func (h *Handler) salesRoutes(r chi.Router) {
	r.Get("/api/sales/settings", h.getSalesSettings)
	r.Put("/api/sales/settings", h.putSalesSettings)
	r.Get("/api/sales/quotes", h.quotes)
	r.Post("/api/sales/quotes", h.saveQuote)
	r.Get("/api/sales/quotes/{id}", h.getQuote)
	r.Put("/api/sales/quotes/{id}", h.saveQuote)
	r.Post("/api/sales/quotes/{id}/status", h.quoteStatus)
	r.Post("/api/sales/quotes/{id}/invoice", h.quoteInvoice)
	r.Get("/api/sales/invoices", h.invoices)
	r.Post("/api/sales/invoices", h.createInvoice)
	r.Get("/api/sales/invoices/{id}", h.getInvoice)
	r.Post("/api/sales/credit-notes", h.createCreditNote)
	r.Post("/api/sales/invoices/{id}/email", h.emailInvoice)
	r.Get("/api/sales/receipts", h.receipts)
	r.Post("/api/sales/receipts", h.createReceipt)
	r.Post("/api/sales/receipts/{id}/apply", h.applyAdvance)
	r.Get("/api/reports/receivables-aging", h.agingReport)
	r.Get("/api/reports/receivables-card", h.cardReport)
	r.Get("/api/reports/sales", h.salesReport)
}

func (h *Handler) getSalesSettings(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.SalesSettings(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

func (h *Handler) putSalesSettings(w http.ResponseWriter, r *http.Request) {
	var in SalesSettings
	if body(w, r, &in) {
		done(w, h.svc.SaveSalesSettings(r.Context(), claims(r), in))
	}
}

func (h *Handler) quotes(w http.ResponseWriter, r *http.Request) {
	pg := pageOf(r)
	l, err := h.svc.Quotes(r.Context(), claims(r), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"quotes": l, "next_cursor": pg.Next})
}

func (h *Handler) getQuote(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		q, err := h.svc.Quote(r.Context(), claims(r), id)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 200, q)
	}
}

func (h *Handler) saveQuote(w http.ResponseWriter, r *http.Request) {
	id, ok := optID(w, r)
	var in QuoteInput
	if ok && body(w, r, &in) {
		nid, err := h.svc.SaveQuote(r.Context(), claims(r), id, in)
		created(w, nid, err)
	}
}

func (h *Handler) quoteStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct{ Status string }
	if ok && body(w, r, &in) {
		done(w, h.svc.SetQuoteStatus(r.Context(), claims(r), id, in.Status))
	}
}

func (h *Handler) quoteInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		Date        string
		WarehouseID *uuid.UUID `json:"warehouse_id"`
	}
	if ok && body(w, r, &in) {
		nid, err := h.svc.QuoteToInvoice(r.Context(), claims(r), id, in.Date, in.WarehouseID)
		created(w, nid, err)
	}
}

func (h *Handler) invoices(w http.ResponseWriter, r *http.Request) {
	var cust *uuid.UUID
	if s := r.URL.Query().Get("customer_id"); s != "" {
		c, err := uuid.Parse(s)
		if err != nil {
			fail(w, ErrInvalid)
			return
		}
		cust = &c
	}
	pg := pageOf(r)
	l, err := h.svc.Invoices(r.Context(), claims(r), r.URL.Query().Get("kind"), cust, r.URL.Query().Get("only"), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"invoices": l, "next_cursor": pg.Next})
}

func (h *Handler) getInvoice(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		v, err := h.svc.Invoice(r.Context(), claims(r), id)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 200, v)
	}
}

func (h *Handler) createInvoice(w http.ResponseWriter, r *http.Request) {
	var in InvoiceInput
	if body(w, r, &in) {
		id, err := h.svc.CreateInvoice(r.Context(), claims(r), in)
		created(w, id, err)
	}
}

func (h *Handler) createCreditNote(w http.ResponseWriter, r *http.Request) {
	var in InvoiceInput
	if body(w, r, &in) {
		id, err := h.svc.CreateCreditNote(r.Context(), claims(r), in)
		created(w, id, err)
	}
}

func (h *Handler) receipts(w http.ResponseWriter, r *http.Request) {
	pg := pageOf(r)
	l, err := h.svc.Receipts(r.Context(), claims(r), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"receipts": l, "next_cursor": pg.Next})
}

func (h *Handler) createReceipt(w http.ResponseWriter, r *http.Request) {
	var in ReceiptInput
	if body(w, r, &in) {
		id, err := h.svc.CreateReceipt(r.Context(), claims(r), in)
		created(w, id, err)
	}
}

func (h *Handler) applyAdvance(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		InvoiceID uuid.UUID `json:"invoice_id"`
		Amount    Money     `json:"amount"`
		Date      string    `json:"date"`
	}
	if ok && body(w, r, &in) {
		done(w, h.svc.ApplyAdvance(r.Context(), claims(r), id, in.InvoiceID, in.Amount, in.Date))
	}
}

func (h *Handler) agingReport(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.ReceivablesAging(r.Context(), claims(r), r.URL.Query().Get("as_of"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

func (h *Handler) cardReport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c, err := uuid.Parse(q.Get("customer_id"))
	if err != nil {
		fail(w, ErrInvalid)
		return
	}
	v, err := h.svc.ReceivablesCard(r.Context(), claims(r), c, q.Get("from"), q.Get("to"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

func (h *Handler) salesReport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	v, err := h.svc.SalesReport(r.Context(), claims(r), q.Get("from"), q.Get("to"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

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

// Laporan hutang & pembelian (W15–16) + rute HTTP. Izin laporan: reports/view.
// Tipe laporan piutang dipakai ulang: field customer_* berisi pemasok (shortcut: nama JSON tidak diubah, ganti bila API dipublikasikan).

// PayablesAging: sisa hutang per pemasok per usia lewat jatuh tempo, per tanggal asof.
func (s *Service) PayablesAging(ctx context.Context, cl auth.Claims, asof string) (rep AgingReport, err error) {
	d, e := parseDate(asof)
	if e != nil {
		return rep, ErrInvalid
	}
	rep.AsOf, rep.Rows = asof, []AgingRow{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT i.supplier_id, p.name, ($1::date - i.due_date)::int, `+pOutstandingSQL+`
			FROM purchase_bills i JOIN partners p ON p.id = i.supplier_id WHERE i.kind='bill' AND i.doc_date <= $1 ORDER BY p.name, i.due_date`, d)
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

// PayablesCard: kartu hutang satu pemasok. Tagihan = kredit; alokasi pembayaran & nota debit = debit; saldo = kredit − debit (positif = masih terutang).
func (s *Service) PayablesCard(ctx context.Context, cl auth.Claims, supplier uuid.UUID, from, to string) (rep CardReport, err error) {
	f, e1 := parseDate(from)
	t, e2 := parseDate(to)
	if e1 != nil || e2 != nil || t.Before(f) {
		return rep, ErrInvalid
	}
	rep.Entries = []CardEntry{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT name FROM partners WHERE id=$1 AND kind='supplier'`, supplier).Scan(&rep.CustomerName); err != nil {
			return ErrNotFound
		}
		rows, err := tx.Query(ctx, `SELECT d, to_char(d,'YYYY-MM-DD'), ref, kind, dr, cr FROM (
			SELECT doc_date d, number ref, kind, CASE WHEN kind='debit_note' THEN (total*100)::bigint ELSE 0 END dr, CASE WHEN kind='bill' THEN (total*100)::bigint ELSE 0 END cr
			  FROM purchase_bills WHERE supplier_id=$1
			UNION ALL
			SELECT a.alloc_date, r.number, 'payment', (a.amount*100)::bigint, 0
			  FROM purchase_allocations a JOIN purchase_payments r ON r.id=a.payment_id WHERE r.supplier_id=$1) x
			WHERE d <= $2 ORDER BY d, ref`, supplier, t)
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
			bal += e.Credit - e.Debit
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

// PurchaseReport: tagihan (+) dan nota debit (−) pada rentang tanggal, dengan jumlah per pemasok (CustomerName = pemasok).
func (s *Service) PurchaseReport(ctx context.Context, cl auth.Claims, from, to string) (rep SalesReport, err error) {
	f, e1 := parseDate(from)
	t, e2 := parseDate(to)
	if e1 != nil || e2 != nil || t.Before(f) {
		return rep, ErrInvalid
	}
	rep.Rows, rep.ByCust = []SalesRow{}, []SalesRow{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT to_char(i.doc_date,'YYYY-MM-DD'), i.number, i.kind, p.name,
			((CASE WHEN i.kind='bill' THEN 1 ELSE -1 END)*i.net*100)::bigint, ((CASE WHEN i.kind='bill' THEN 1 ELSE -1 END)*i.tax*100)::bigint, ((CASE WHEN i.kind='bill' THEN 1 ELSE -1 END)*i.total*100)::bigint
			FROM purchase_bills i JOIN partners p ON p.id = i.supplier_id WHERE i.doc_date BETWEEN $1 AND $2 ORDER BY i.doc_date, i.number`, f, t)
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

func (h *Handler) purchaseRoutes(r chi.Router) {
	r.Get("/api/purchase/settings", h.getPurchaseSettings)
	r.Put("/api/purchase/settings", h.putPurchaseSettings)
	r.Get("/api/purchase/orders", h.orders)
	r.Post("/api/purchase/orders", h.saveOrder)
	r.Get("/api/purchase/orders/{id}", h.getOrder)
	r.Put("/api/purchase/orders/{id}", h.saveOrder)
	r.Post("/api/purchase/orders/{id}/status", h.orderStatus)
	r.Post("/api/purchase/orders/{id}/bill", h.orderBill)
	r.Get("/api/purchase/bills", h.bills)
	r.Post("/api/purchase/bills", h.createBill)
	r.Get("/api/purchase/bills/{id}", h.getBill)
	r.Post("/api/purchase/debit-notes", h.createDebitNote)
	r.Get("/api/purchase/payments", h.payments)
	r.Post("/api/purchase/payments", h.createPayment)
	r.Post("/api/purchase/payments/{id}/apply", h.applyPurchaseAdvance)
	r.Get("/api/purchase/expenses", h.expenses)
	r.Post("/api/purchase/expenses", h.createExpense)
	r.Get("/api/reports/payables-aging", h.payablesAging)
	r.Get("/api/reports/payables-card", h.payablesCard)
	r.Get("/api/reports/purchases", h.purchaseReport)
}

func (h *Handler) getPurchaseSettings(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.PurchaseSettings(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

func (h *Handler) putPurchaseSettings(w http.ResponseWriter, r *http.Request) {
	var in PurchaseSettings
	if body(w, r, &in) {
		done(w, h.svc.SavePurchaseSettings(r.Context(), claims(r), in))
	}
}

func (h *Handler) orders(w http.ResponseWriter, r *http.Request) {
	pg := pageOf(r)
	l, err := h.svc.Orders(r.Context(), claims(r), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"orders": l, "next_cursor": pg.Next})
}

func (h *Handler) getOrder(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		o, err := h.svc.Order(r.Context(), claims(r), id)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 200, o)
	}
}

func (h *Handler) saveOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := optID(w, r)
	var in OrderInput
	if ok && body(w, r, &in) {
		nid, err := h.svc.SaveOrder(r.Context(), claims(r), id, in)
		created(w, nid, err)
	}
}

func (h *Handler) orderStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct{ Status string }
	if ok && body(w, r, &in) {
		done(w, h.svc.SetOrderStatus(r.Context(), claims(r), id, in.Status))
	}
}

func (h *Handler) orderBill(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		Date          string     `json:"date"`
		SupplierRef   string     `json:"supplier_ref"`
		NonCreditable bool       `json:"non_creditable"`
		WarehouseID   *uuid.UUID `json:"warehouse_id"`
	}
	if ok && body(w, r, &in) {
		nid, err := h.svc.OrderToBill(r.Context(), claims(r), id, in.Date, in.SupplierRef, in.NonCreditable, in.WarehouseID)
		created(w, nid, err)
	}
}

func (h *Handler) bills(w http.ResponseWriter, r *http.Request) {
	var sup *uuid.UUID
	if s := r.URL.Query().Get("supplier_id"); s != "" {
		c, err := uuid.Parse(s)
		if err != nil {
			fail(w, ErrInvalid)
			return
		}
		sup = &c
	}
	pg := pageOf(r)
	l, err := h.svc.Bills(r.Context(), claims(r), r.URL.Query().Get("kind"), sup, r.URL.Query().Get("only"), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"bills": l, "next_cursor": pg.Next})
}

func (h *Handler) getBill(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		v, err := h.svc.Bill(r.Context(), claims(r), id)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 200, v)
	}
}

func (h *Handler) createBill(w http.ResponseWriter, r *http.Request) {
	var in BillInput
	if body(w, r, &in) {
		id, err := h.svc.CreateBill(r.Context(), claims(r), in)
		created(w, id, err)
	}
}

func (h *Handler) createDebitNote(w http.ResponseWriter, r *http.Request) {
	var in BillInput
	if body(w, r, &in) {
		id, err := h.svc.CreateDebitNote(r.Context(), claims(r), in)
		created(w, id, err)
	}
}

func (h *Handler) payments(w http.ResponseWriter, r *http.Request) {
	pg := pageOf(r)
	l, err := h.svc.Payments(r.Context(), claims(r), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"payments": l, "next_cursor": pg.Next})
}

func (h *Handler) createPayment(w http.ResponseWriter, r *http.Request) {
	var in PaymentInput
	if body(w, r, &in) {
		id, err := h.svc.CreatePayment(r.Context(), claims(r), in)
		created(w, id, err)
	}
}

func (h *Handler) applyPurchaseAdvance(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		BillID uuid.UUID `json:"bill_id"`
		Amount Money     `json:"amount"`
		Date   string    `json:"date"`
	}
	if ok && body(w, r, &in) {
		done(w, h.svc.ApplyPurchaseAdvance(r.Context(), claims(r), id, in.BillID, in.Amount, in.Date))
	}
}

func (h *Handler) expenses(w http.ResponseWriter, r *http.Request) {
	pg := pageOf(r)
	l, err := h.svc.Expenses(r.Context(), claims(r), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"expenses": l, "next_cursor": pg.Next})
}

func (h *Handler) createExpense(w http.ResponseWriter, r *http.Request) {
	var in ExpenseInput
	if body(w, r, &in) {
		id, err := h.svc.CreateExpense(r.Context(), claims(r), in)
		created(w, id, err)
	}
}

func (h *Handler) payablesAging(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.PayablesAging(r.Context(), claims(r), r.URL.Query().Get("as_of"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

func (h *Handler) payablesCard(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c, err := uuid.Parse(q.Get("supplier_id"))
	if err != nil {
		fail(w, ErrInvalid)
		return
	}
	v, err := h.svc.PayablesCard(r.Context(), claims(r), c, q.Get("from"), q.Get("to"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

func (h *Handler) purchaseReport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	v, err := h.svc.PurchaseReport(r.Context(), claims(r), q.Get("from"), q.Get("to"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

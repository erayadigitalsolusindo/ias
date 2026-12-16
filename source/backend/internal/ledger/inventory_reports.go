package ledger

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
)

// ---- Kartu stok ----

type StockCardRow struct {
	Seq         int64   `json:"seq"`
	Date        string  `json:"date"`
	Kind        string  `json:"kind"`
	Ref         string  `json:"ref"` // nomor dokumen asal
	Warehouse   string  `json:"warehouse"`
	Qty         float64 `json:"qty"` // bertanda
	Value       Money   `json:"value"`
	BalQty      float64 `json:"bal_qty"`
	BalValue    Money   `json:"bal_value"`
	LegalOwner  *string `json:"legal_owner"`
	FinParty    *string `json:"financial_party"`
	Beneficiary *string `json:"beneficiary"`
	Memo        string  `json:"memo"`
}

type StockCard struct {
	ItemID     uuid.UUID      `json:"item_id"`
	Code       string         `json:"code"`
	Name       string         `json:"name"`
	From       string         `json:"from"`
	To         string         `json:"to"`
	OpenQty    float64        `json:"open_qty"`
	OpenValue  Money          `json:"open_value"`
	Rows       []StockCardRow `json:"rows"`
	CloseQty   float64        `json:"close_qty"`
	CloseValue Money          `json:"close_value"`
	NextCursor string         `json:"next_cursor"`
}

const stockCardLimit = 5000

// scope: "" = stok milik sendiri; "all" = semua; selain itu = id pemilik titipan.
func (s *Service) StockCard(ctx context.Context, cl auth.Claims, item uuid.UUID, wh *uuid.UUID, scope, from, to string, pg *Page) (c StockCard, err error) {
	f, t, err := dateRange(from, to)
	if err != nil {
		return c, err
	}
	var owner *uuid.UUID
	all := scope == "all"
	if scope != "" && !all {
		o, e := uuid.Parse(scope)
		if e != nil {
			return c, ErrInvalid
		}
		owner = &o
	}
	var after int64 // cursor = seq mutasi terakhir di halaman sebelumnya
	if pg.Cursor != "" {
		if after, err = strconv.ParseInt(pg.Cursor, 10, 64); err != nil {
			return c, ErrInvalid
		}
	}
	limit := pg.size(stockCardLimit)
	c.ItemID, c.From, c.To, c.Rows = item, from, to, []StockCardRow{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		if e := tx.QueryRow(ctx, `SELECT code, name FROM items WHERE id=$1`, item).Scan(&c.Code, &c.Name); e == pgx.ErrNoRows {
			return ErrNotFound
		} else if e != nil {
			return e
		}
		var oq int64
		var ov Money
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(qty*10000),0)::bigint, COALESCE(sum(value*100),0)::bigint FROM stock_moves
			WHERE item_id=$1 AND ($2::uuid IS NULL OR warehouse_id=$2) AND move_date < $3 AND ($4 OR consignor_id IS NOT DISTINCT FROM $5)`, item, wh, f, all, owner).Scan(&oq, &ov); err != nil {
			return err
		}
		c.OpenQty, c.OpenValue = float64(oq)/1e4, ov
		// Saldo akhir dan saldo awal halaman dihitung dari seluruh mutasi rentang, bukan dari baris yang dikirim.
		var rq, pq int64
		var rv, pv Money
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(qty*10000),0)::bigint, COALESCE(sum(value*100),0)::bigint,
			COALESCE(sum(qty*10000) FILTER (WHERE seq <= $7),0)::bigint, COALESCE(sum(value*100) FILTER (WHERE seq <= $7),0)::bigint FROM stock_moves
			WHERE item_id=$1 AND ($2::uuid IS NULL OR warehouse_id=$2) AND move_date BETWEEN $3 AND $4 AND ($5 OR consignor_id IS NOT DISTINCT FROM $6)`,
			item, wh, f, t, all, owner, after).Scan(&rq, &rv, &pq, &pv); err != nil {
			return err
		}
		c.CloseQty, c.CloseValue = float64(oq+rq)/1e4, ov+rv
		rows, err := tx.Query(ctx, `SELECT m.seq, to_char(m.move_date,'YYYY-MM-DD'), m.kind, (m.qty*10000)::bigint, (m.value*100)::bigint, w.code,
			COALESCE(b.number, i.number, d.number, ''), m.memo, lo.name, fp.name, bn.name
			FROM stock_moves m JOIN warehouses w ON w.id=m.warehouse_id
			LEFT JOIN purchase_bills b ON b.id=m.source_id LEFT JOIN sales_invoices i ON i.id=m.source_id LEFT JOIN stock_docs d ON d.id=m.source_id
			LEFT JOIN partners lo ON lo.id=m.legal_owner_id LEFT JOIN partners fp ON fp.id=m.financial_party_id LEFT JOIN partners bn ON bn.id=m.beneficiary_id
			WHERE m.item_id=$1 AND ($2::uuid IS NULL OR m.warehouse_id=$2) AND m.move_date BETWEEN $3 AND $4 AND ($6 OR m.consignor_id IS NOT DISTINCT FROM $7) AND m.seq > $8 ORDER BY m.seq LIMIT $5`, item, wh, f, t, limit+1, all, owner, after)
		if err != nil {
			return err
		}
		defer rows.Close()
		bq, bv := oq+pq, ov+pv
		for rows.Next() {
			if len(c.Rows) == limit {
				c.NextCursor = strconv.FormatInt(c.Rows[limit-1].Seq, 10)
				break
			}
			var r StockCardRow
			var q int64
			if err := rows.Scan(&r.Seq, &r.Date, &r.Kind, &q, &r.Value, &r.Warehouse, &r.Ref, &r.Memo, &r.LegalOwner, &r.FinParty, &r.Beneficiary); err != nil {
				return err
			}
			bq, bv = bq+q, bv+r.Value
			r.Qty, r.BalQty, r.BalValue = float64(q)/1e4, float64(bq)/1e4, bv
			c.Rows = append(c.Rows, r)
		}
		return rows.Err()
	})
	return
}

// ---- Nilai persediaan ----

type StockValueRow struct {
	ItemID        uuid.UUID `json:"item_id"`
	Code          string    `json:"code"`
	Name          string    `json:"name"`
	WarehouseID   uuid.UUID `json:"warehouse_id"`
	WarehouseCode string    `json:"warehouse_code"`
	Qty           float64   `json:"qty"`
	Value         Money     `json:"value"`
	AvgCost       Money     `json:"avg_cost"`
	MinStock      float64   `json:"min_stock"`
	Low           bool      `json:"low"` // total stok barang di bawah minimum
}

type StockGroup struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value Money  `json:"value"`
}

// StockRecon: nilai sub-ledger (tanggung jawab finansial pada perusahaan) vs saldo akun persediaan di buku besar (FR-IN-13).
type StockRecon struct {
	AccountID uuid.UUID `json:"account_id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	GL        Money     `json:"gl"`
	Sub       Money     `json:"sub"`
	Diff      Money     `json:"diff"`
}

type StockValue struct {
	AsOf   string          `json:"as_of"`
	Rows   []StockValueRow `json:"rows"`
	Total  Money           `json:"total"`
	Groups []StockGroup    `json:"groups"`
	Recon  []StockRecon    `json:"recon"`
}

var groupCols = map[string]string{"owner": "legal_owner_id", "financial": "financial_party_id", "beneficiary": "beneficiary_id"}

func (s *Service) StockValue(ctx context.Context, cl auth.Claims, asOf, groupBy string) (v StockValue, err error) {
	d, err := parseDate(asOf)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 {
		return v, ErrInvalid
	}
	col, grouped := groupCols[groupBy]
	if groupBy != "" && groupBy != "warehouse" && !grouped {
		return v, ErrInvalid
	}
	v.AsOf, v.Rows, v.Groups, v.Recon = asOf, []StockValueRow{}, []StockGroup{}, []StockRecon{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT i.id, i.code, i.name, w.id, w.code, sum(m.qty*10000)::bigint, sum(m.value*100)::bigint, i.min_stock::float8
			FROM stock_moves m JOIN items i ON i.id=m.item_id JOIN warehouses w ON w.id=m.warehouse_id WHERE m.move_date <= $1 AND m.consignor_id IS NULL
			GROUP BY i.id, w.id HAVING sum(m.qty) <> 0 OR sum(m.value) <> 0 ORDER BY i.code, w.code`, d)
		if err != nil {
			return err
		}
		defer rows.Close()
		tot := map[uuid.UUID]float64{}
		for rows.Next() {
			var r StockValueRow
			var q int64
			if err := rows.Scan(&r.ItemID, &r.Code, &r.Name, &r.WarehouseID, &r.WarehouseCode, &q, &r.Value, &r.MinStock); err != nil {
				return err
			}
			r.Qty = float64(q) / 1e4
			if q > 0 {
				r.AvgCost = muldiv(q, int64(r.Value), 10000)
			}
			tot[r.ItemID] += r.Qty
			v.Total += r.Value
			v.Rows = append(v.Rows, r)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for i := range v.Rows {
			v.Rows[i].Low = v.Rows[i].MinStock > 0 && tot[v.Rows[i].ItemID] < v.Rows[i].MinStock
		}
		if groupBy != "" {
			q := `SELECT COALESCE(p.id::text,''), COALESCE(p.name,''), sum(m.value*100)::bigint FROM stock_moves m LEFT JOIN partners p ON p.id=m.` + col + ` WHERE m.move_date <= $1 AND m.consignor_id IS NULL GROUP BY 1,2 HAVING sum(m.value) <> 0 ORDER BY 2`
			if groupBy == "warehouse" {
				q = `SELECT w.id::text, w.code || ' ' || w.name, sum(m.value*100)::bigint FROM stock_moves m JOIN warehouses w ON w.id=m.warehouse_id WHERE m.move_date <= $1 AND m.consignor_id IS NULL GROUP BY 1,2 HAVING sum(m.value) <> 0 ORDER BY 2`
			}
			g, err := tx.Query(ctx, q, d)
			if err != nil {
				return err
			}
			if v.Groups, err = pgx.CollectRows(g, pgx.RowToStructByPos[StockGroup]); err != nil {
				return err
			}
		}
		r, err := tx.Query(ctx, `SELECT a.id, a.code, a.name,
			(SELECT COALESCE(sum((l.debit-l.credit)*100),0)::bigint FROM journal_lines l JOIN journals j ON j.id=l.journal_id AND j.status='posted' AND j.journal_date <= $1 WHERE l.account_id=a.id),
			(SELECT COALESCE(sum(m.value*100),0)::bigint FROM stock_moves m JOIN items it ON it.id=m.item_id WHERE it.inventory_account_id=a.id AND m.move_date <= $1 AND m.financial_party_id IS NULL AND m.consignor_id IS NULL)
			FROM gl_accounts a WHERE a.id IN (SELECT inventory_account_id FROM items WHERE inventory_account_id IS NOT NULL) ORDER BY a.code`, d)
		if err != nil {
			return err
		}
		defer r.Close()
		for r.Next() {
			var x StockRecon
			if err := r.Scan(&x.AccountID, &x.Code, &x.Name, &x.GL, &x.Sub); err != nil {
				return err
			}
			x.Diff = x.GL - x.Sub
			v.Recon = append(v.Recon, x)
		}
		return r.Err()
	})
	return
}

// ---- HTTP ----

func (h *Handler) stockRoutes(r chi.Router) {
	r.Get("/api/warehouses", h.warehouses)
	r.Post("/api/warehouses", h.saveWarehouse)
	r.Put("/api/warehouses/{id}", h.saveWarehouse)
	r.Delete("/api/warehouses/{id}", h.deleteWarehouse)
	r.Get("/api/stock/docs", h.stockDocs)
	r.Post("/api/stock/adjustments", h.stockDoc("adjustment"))
	r.Post("/api/stock/opnames", h.stockDoc("opname"))
	r.Post("/api/stock/transfers", h.stockDoc("transfer"))
	r.Get("/api/reports/stock-card", h.stockCard)
	r.Get("/api/reports/inventory-value", h.stockValue)
}

func (h *Handler) warehouses(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Warehouses(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"warehouses": l})
}

func (h *Handler) saveWarehouse(w http.ResponseWriter, r *http.Request) {
	id, ok := optID(w, r)
	var in WarehouseInput
	if ok && body(w, r, &in) {
		nid, err := h.svc.SaveWarehouse(r.Context(), claims(r), id, in)
		created(w, nid, err)
	}
}

func (h *Handler) deleteWarehouse(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeleteWarehouse(r.Context(), claims(r), id))
	}
}

func (h *Handler) stockDocs(w http.ResponseWriter, r *http.Request) {
	pg := pageOf(r)
	l, err := h.svc.StockDocs(r.Context(), claims(r), r.URL.Query().Get("kind"), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"docs": l, "next_cursor": pg.Next})
}

func (h *Handler) stockDoc(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in StockDocInput
		if body(w, r, &in) {
			id, err := h.svc.CreateStockDoc(r.Context(), claims(r), kind, in)
			created(w, id, err)
		}
	}
}

func (h *Handler) stockCard(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	item, err := uuid.Parse(q.Get("item_id"))
	if err != nil {
		fail(w, ErrInvalid)
		return
	}
	var wh *uuid.UUID
	if s := q.Get("warehouse_id"); s != "" {
		x, err := uuid.Parse(s)
		if err != nil {
			fail(w, ErrInvalid)
			return
		}
		wh = &x
	}
	c, err := h.svc.StockCard(r.Context(), claims(r), item, wh, q.Get("scope"), q.Get("from"), q.Get("to"), &Page{Cursor: q.Get("cursor"), Limit: qInt(r, "limit")})
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, c)
}

func (h *Handler) stockValue(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	asOf := q.Get("as_of")
	if asOf == "" {
		asOf = time.Now().Format("2006-01-02")
	}
	v, err := h.svc.StockValue(r.Context(), claims(r), asOf, q.Get("group_by"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

package ledger

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// Konsinyasi / titipan (FR-IN-08…11). Stok titipan memakai partisi saldo sendiri (consignor_id) dan tidak masuk akun persediaan.
// Saat terjual: pendapatan = selisih (komisi), bagian pemilik = hutang konsinyasi (jurnal di createInvoice). Setoran menutup hutang.

type ConsignRow struct {
	PartnerID  uuid.UUID `json:"partner_id"`
	Name       string    `json:"name"`
	StockQty   float64   `json:"stock_qty"`
	StockValue Money     `json:"stock_value"` // pada harga pemilik
	SoldQty    float64   `json:"sold_qty"`
	Revenue    Money     `json:"revenue"`
	Share      Money     `json:"share"`      // bagian pemilik atas barang terjual
	Commission Money     `json:"commission"` // pendapatan − bagian pemilik
	Settled    Money     `json:"settled"`
	Payable    Money     `json:"payable"`
}

func (s *Service) ConsignmentReport(ctx context.Context, cl auth.Claims, asOf string) (out []ConsignRow, err error) {
	d, err := parseDate(asOf)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 {
		return nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT p.id, p.name,
			COALESCE(sum(m.qty*10000),0)::bigint, COALESCE(sum(m.value*100),0)::bigint,
			COALESCE(-sum(m.qty*10000) FILTER (WHERE m.kind IN ('sale','sale_return')),0)::bigint,
			COALESCE(sum(CASE WHEN m.kind='sale' THEN m.amount_ref WHEN m.kind='sale_return' THEN -m.amount_ref END)*100,0)::bigint,
			COALESCE(-sum(m.value*100) FILTER (WHERE m.kind IN ('sale','sale_return')),0)::bigint,
			(SELECT COALESCE(sum(c.amount*100),0)::bigint FROM consign_settlements c WHERE c.partner_id=p.id AND c.pay_date <= $1)
			FROM partners p JOIN stock_moves m ON m.consignor_id=p.id AND m.move_date <= $1 GROUP BY p.id ORDER BY p.name`, d)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ConsignRow
			var sq, so int64
			if err := rows.Scan(&r.PartnerID, &r.Name, &sq, &r.StockValue, &so, &r.Revenue, &r.Share, &r.Settled); err != nil {
				return err
			}
			r.StockQty, r.SoldQty = float64(sq)/1e4, float64(so)/1e4
			r.StockValue = r.StockValue - 0
			// nilai stok titipan = nilai saldo (masuk − keluar − terjual); komisi & hutang diturunkan
			r.Commission, r.Payable = r.Revenue-r.Share, r.Share-r.Settled
			out = append(out, r)
		}
		return rows.Err()
	})
	if out == nil {
		out = []ConsignRow{}
	}
	return
}

type SettlementInput struct {
	Date          string    `json:"date"`
	PartnerID     uuid.UUID `json:"partner_id"`
	CashAccountID uuid.UUID `json:"cash_account_id"`
	Amount        Money     `json:"amount"`
	Memo          string    `json:"memo"`
}

type Settlement struct {
	ID      uuid.UUID `json:"id"`
	Number  string    `json:"number"`
	Date    string    `json:"date"`
	Partner string    `json:"partner"`
	Amount  Money     `json:"amount"`
	Memo    string    `json:"memo"`
}

// PayConsignor: Dr hutang konsinyasi / Cr kas-bank; tidak boleh melebihi saldo hutang pemilik.
func (s *Service) PayConsignor(ctx context.Context, cl auth.Claims, in SettlementInput) (id uuid.UUID, err error) {
	in.Memo = strings.TrimSpace(in.Memo)
	d, err := parseDate(in.Date)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 || len(in.Memo) > 500 || in.Amount <= 0 || in.Amount > Money(maxMoney)/2 {
		return uuid.Nil, ErrInvalid
	}
	id = uuid.New()
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		set, err := loadInvSettings(ctx, tx)
		if err != nil {
			return err
		}
		if set.ConsignAcct == nil {
			return ErrInventorySettings
		}
		if err := cashAccountOK(ctx, tx, in.CashAccountID); err != nil {
			return err
		}
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM partners WHERE id=$1 AND kind='supplier' FOR UPDATE)`, in.PartnerID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ErrInvalid
		}
		var payable Money
		if err := tx.QueryRow(ctx, `SELECT COALESCE(-sum(value*100) FILTER (WHERE kind IN ('sale','sale_return')),0)::bigint
			- (SELECT COALESCE(sum(amount*100),0)::bigint FROM consign_settlements WHERE partner_id=$1) FROM stock_moves WHERE consignor_id=$1`, in.PartnerID).Scan(&payable); err != nil {
			return err
		}
		if in.Amount > payable {
			return ErrOverAllocated
		}
		number, err := nextNumber(ctx, tx, cl.Company, "consign_payment", d.Year())
		if err != nil {
			return err
		}
		memo := in.Memo
		if memo == "" {
			memo = "Setoran konsinyasi " + number
		}
		jid, err := postAuto(ctx, tx, cl, d, memo, []Line{{AccountID: *set.ConsignAcct, Debit: in.Amount}, {AccountID: in.CashAccountID, Credit: in.Amount}})
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO consign_settlements (id, company_id, number, partner_id, pay_date, cash_account_id, amount, memo, journal_id, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7::bigint/100.0,$8,$9,$10)`, id, cl.Company, number, in.PartnerID, d, in.CashAccountID, int64(in.Amount), in.Memo, jid, cl.Account); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "consign_payment.create", "consign_settlement", number, map[string]any{"id": id, "amount": in.Amount.String()})
	})
	return
}

func (s *Service) Settlements(ctx context.Context, cl auth.Claims, pg *Page) (out []Settlement, err error) {
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, `SELECT c.id, c.number, to_char(c.pay_date,'YYYY-MM-DD'), p.name, (c.amount*100)::bigint, c.memo
			FROM consign_settlements c JOIN partners p ON p.id=c.partner_id WHERE true`,
			"c.pay_date, c.number, c.id", "c.number, p.name, c.memo", true, nil, pgx.RowToStructByPos[Settlement],
			func(v Settlement) (string, string, uuid.UUID) { return v.Date, v.Number, v.ID })
		return err
	})
	if out == nil {
		out = []Settlement{}
	}
	return
}

// ---- HTTP: pengaturan, satuan, BOM, konsinyasi ----

func (h *Handler) inventoryExtraRoutes(r chi.Router) {
	r.Get("/api/inventory/settings", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.svc.InventorySettings(r.Context(), claims(r))
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 200, v)
	})
	r.Put("/api/inventory/settings", func(w http.ResponseWriter, r *http.Request) {
		var in InventorySettings
		if body(w, r, &in) {
			done(w, h.svc.SaveInventorySettings(r.Context(), claims(r), in))
		}
	})
	r.Put("/api/items/{id}/units", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Units []ItemUnit `json:"units"`
		}
		if id, ok := pathID(w, r); ok && body(w, r, &in) {
			done(w, h.svc.SetItemUnits(r.Context(), claims(r), id, in.Units))
		}
	})
	r.Get("/api/items/{id}/bom", func(w http.ResponseWriter, r *http.Request) {
		if id, ok := pathID(w, r); ok {
			l, err := h.svc.BOM(r.Context(), claims(r), id)
			if err != nil {
				fail(w, err)
				return
			}
			write(w, 200, map[string]any{"lines": l})
		}
	})
	r.Put("/api/items/{id}/bom", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Lines []BOMLine `json:"lines"`
		}
		if id, ok := pathID(w, r); ok && body(w, r, &in) {
			done(w, h.svc.SetBOM(r.Context(), claims(r), id, in.Lines))
		}
	})
	r.Post("/api/stock/assemblies", h.stockDoc("assembly"))
	r.Post("/api/stock/consign-in", h.stockDoc("consign_in"))
	r.Post("/api/stock/consign-return", h.stockDoc("consign_return"))
	r.Post("/api/stock/owner-receipts", h.stockDoc("owner_receipt"))
	r.Get("/api/stock/consign-payments", func(w http.ResponseWriter, r *http.Request) {
		pg := pageOf(r)
		l, err := h.svc.Settlements(r.Context(), claims(r), pg)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 200, map[string]any{"payments": l, "next_cursor": pg.Next})
	})
	r.Post("/api/stock/consign-payments", func(w http.ResponseWriter, r *http.Request) {
		var in SettlementInput
		if body(w, r, &in) {
			id, err := h.svc.PayConsignor(r.Context(), claims(r), in)
			created(w, id, err)
		}
	})
	r.Get("/api/reports/consignment", func(w http.ResponseWriter, r *http.Request) {
		asOf := r.URL.Query().Get("as_of")
		if asOf == "" {
			asOf = time.Now().Format("2006-01-02")
		}
		l, err := h.svc.ConsignmentReport(r.Context(), claims(r), asOf)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 200, map[string]any{"rows": l})
	})
}

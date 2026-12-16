package ledger

import (
	"context"
	"errors"
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/company"
)

// Penjualan & piutang (W13–14): pengaturan, penawaran, faktur/nota kredit, penerimaan + alokasi, uang muka.
// Faktur dan penerimaan langsung diposting (jurnal otomatis lewat postDraft); koreksi memakai nota kredit.

var (
	ErrSalesSettings = errors.New("SALES_SETTINGS_INCOMPLETE")
	ErrNoTaxCode     = errors.New("TAX_CODE_NOT_FOUND")
	ErrOverAllocated = errors.New("OVER_ALLOCATED")
	ErrQuoteLocked   = errors.New("QUOTE_LOCKED")
)

// muldiv = round-half-up(Π f / den) untuk nilai non-negatif, tanpa overflow.
func muldiv(den int64, f ...int64) Money {
	p := big.NewInt(1)
	for _, x := range f {
		p.Mul(p, big.NewInt(x))
	}
	p.Mul(p, big.NewInt(2)).Add(p, big.NewInt(den))
	return Money(p.Div(p, big.NewInt(2*den)).Int64())
}

// ---- Pengaturan ----

type SalesSettings struct {
	AR       *uuid.UUID `json:"ar_account_id"`
	Revenue  *uuid.UUID `json:"revenue_account_id"`
	Tax      *uuid.UUID `json:"tax_account_id"`
	Advance  *uuid.UUID `json:"advance_account_id"`
	TermDays int        `json:"term_days"`
}

const settingsSelect = `SELECT ar_account_id, revenue_account_id, tax_account_id, advance_account_id, term_days FROM sales_settings`

func (s *Service) SalesSettings(ctx context.Context, cl auth.Claims) (v SalesSettings, err error) {
	v.TermDays = 30
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		e := tx.QueryRow(ctx, settingsSelect).Scan(&v.AR, &v.Revenue, &v.Tax, &v.Advance, &v.TermDays)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil
		}
		return e
	})
	return
}

func (s *Service) SaveSalesSettings(ctx context.Context, cl auth.Claims, in SalesSettings) error {
	if in.AR == nil || in.Revenue == nil || in.TermDays < 0 || in.TermDays > 365 {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		// FK tidak tunduk RLS: akun harus milik perusahaan ini, aktif, bukan grup, dengan kelas yang sesuai.
		for _, c := range []struct {
			id      *uuid.UUID
			classes []string
		}{{in.AR, []string{"asset"}}, {in.Revenue, []string{"revenue", "other_revenue"}}, {in.Tax, []string{"liability"}}, {in.Advance, []string{"liability"}}} {
			if c.id == nil {
				continue
			}
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM gl_accounts WHERE id=$1 AND active AND NOT is_group AND class = ANY($2))`, c.id, c.classes).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrAccountInvalid
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO sales_settings (company_id, ar_account_id, revenue_account_id, tax_account_id, advance_account_id, term_days)
			VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (company_id) DO UPDATE SET ar_account_id=$2, revenue_account_id=$3, tax_account_id=$4, advance_account_id=$5, term_days=$6, updated_at=now()`,
			cl.Company, in.AR, in.Revenue, in.Tax, in.Advance, in.TermDays); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "sales.settings", "sales_settings", cl.Company.String(), map[string]any{"term_days": in.TermDays})
	})
}

func loadSettings(ctx context.Context, tx pgx.Tx) (v SalesSettings, err error) {
	err = tx.QueryRow(ctx, settingsSelect).Scan(&v.AR, &v.Revenue, &v.Tax, &v.Advance, &v.TermDays)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, ErrSalesSettings
	}
	return
}

// ---- Baris & perhitungan ----

type SalesLineIn struct {
	UnitID      *uuid.UUID `json:"unit_id"`      // satuan baris (konversi ke satuan dasar barang stok)
	BatchNo     string     `json:"batch_no"`     // barang berbatch/seri
	Expiry      string     `json:"expiry"`       // pembelian: kedaluwarsa batch
	ConsignorID *uuid.UUID `json:"consignor_id"` // penjualan stok titipan milik pemilik ini
	ItemID      *uuid.UUID `json:"item_id"`
	Description string     `json:"description"`
	Qty         float64    `json:"qty"`
	Price       Money      `json:"price"`
	DiscountPct float64    `json:"discount_pct"`
}

type SalesLine struct {
	SalesLineIn
	Net Money `json:"net"`
}

const maxSalesLines = 200

// calcLines memvalidasi baris dan menghitung net per baris: qty × harga, dikurangi diskon %, dibulatkan ke sen.
func calcLines(in []SalesLineIn) (out []SalesLine, net Money, err error) {
	if len(in) == 0 || len(in) > maxSalesLines {
		return nil, 0, ErrInvalid
	}
	for _, l := range in {
		l.Description = strings.TrimSpace(l.Description)
		if l.Description == "" || len(l.Description) > 300 || !(l.Qty > 0) || l.Qty > 1e6 || l.Price < 0 || l.Price > 1e13 ||
			!(l.DiscountPct >= 0) || l.DiscountPct > 100 {
			return nil, 0, ErrInvalid
		}
		q4, p2 := int64(math.Round(l.Qty*1e4)), int64(math.Round(l.DiscountPct*100))
		if q4 == 0 {
			return nil, 0, ErrInvalid
		}
		l.Qty, l.DiscountPct = float64(q4)/1e4, float64(p2)/100
		gross := muldiv(10000, q4, int64(l.Price))
		n := gross - muldiv(10000, int64(gross), p2)
		out = append(out, SalesLine{l, n})
		net += n
		if net > Money(maxMoney)/2 {
			return nil, 0, ErrInvalid
		}
	}
	return out, net, nil
}

// checkSalesRefs: pelanggan aktif dan barang milik perusahaan ini (FK tidak tunduk RLS).
func checkSalesRefs(ctx context.Context, tx pgx.Tx, customer uuid.UUID, lines []SalesLineIn) error {
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM partners WHERE id=$1 AND kind='customer' AND active)`, customer).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrInvalid
	}
	ids := map[uuid.UUID]bool{}
	for _, l := range lines {
		if l.ItemID != nil {
			ids[*l.ItemID] = true
		}
	}
	list := make([]uuid.UUID, 0, len(ids))
	for id := range ids {
		list = append(list, id)
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM items WHERE id = ANY($1)`, list).Scan(&n); err != nil {
		return err
	}
	if n != len(list) {
		return ErrInvalid
	}
	return nil
}

func saveSalesLines(ctx context.Context, tx pgx.Tx, company uuid.UUID, quote, invoice *uuid.UUID, lines []SalesLine) error {
	for i, l := range lines {
		if _, err := tx.Exec(ctx, `INSERT INTO sales_lines (company_id, quote_id, invoice_id, line_no, item_id, description, qty, price, discount_pct, net)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8::bigint/100.0,$9,$10::bigint/100.0)`,
			company, quote, invoice, i+1, l.ItemID, l.Description, l.Qty, int64(l.Price), l.DiscountPct, int64(l.Net)); err != nil {
			return err
		}
	}
	return nil
}

func loadSalesLines(ctx context.Context, tx pgx.Tx, col string, id uuid.UUID) ([]SalesLine, error) {
	rows, err := tx.Query(ctx, `SELECT item_id, description, qty::float8, (price*100)::bigint, discount_pct::float8, (net*100)::bigint
		FROM sales_lines WHERE `+col+` = $1 ORDER BY line_no`, id)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (l SalesLine, err error) {
		err = r.Scan(&l.ItemID, &l.Description, &l.Qty, &l.Price, &l.DiscountPct, &l.Net)
		return
	})
	if out == nil {
		out = []SalesLine{}
	}
	return out, err
}

// ---- Penawaran ----

type QuoteInput struct {
	CustomerID uuid.UUID     `json:"customer_id"`
	Date       string        `json:"date"`
	ValidUntil string        `json:"valid_until"`
	WithTax    bool          `json:"with_tax"`
	Memo       string        `json:"memo"`
	Lines      []SalesLineIn `json:"lines"`
}

type Quote struct {
	ID           uuid.UUID   `json:"id"`
	Number       string      `json:"number"`
	CustomerID   uuid.UUID   `json:"customer_id"`
	CustomerName string      `json:"customer_name"`
	Date         string      `json:"date"`
	ValidUntil   *string     `json:"valid_until"`
	Status       string      `json:"status"`
	WithTax      bool        `json:"with_tax"`
	Memo         string      `json:"memo"`
	Net          Money       `json:"net"`
	InvoiceID    *uuid.UUID  `json:"invoice_id"`
	Lines        []SalesLine `json:"lines,omitempty"`
}

func (in *QuoteInput) normalize() (d time.Time, valid *time.Time, err error) {
	in.Memo = strings.TrimSpace(in.Memo)
	d, err = parseDate(in.Date)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 || len(in.Memo) > 500 || in.CustomerID == uuid.Nil {
		return d, nil, ErrInvalid
	}
	if in.ValidUntil != "" {
		v, e := parseDate(in.ValidUntil)
		if e != nil || v.Before(d) {
			return d, nil, ErrInvalid
		}
		valid = &v
	}
	return
}

func (s *Service) SaveQuote(ctx context.Context, cl auth.Claims, id *uuid.UUID, in QuoteInput) (uuid.UUID, error) {
	d, valid, err := in.normalize()
	if err != nil {
		return uuid.Nil, err
	}
	lines, _, err := calcLines(in.Lines)
	if err != nil {
		return uuid.Nil, err
	}
	nid, action := uuid.New(), "create"
	if id != nil {
		nid, action = *id, "edit"
	}
	err = s.co.Do(ctx, cl, "sales", action, func(tx pgx.Tx) error {
		if err := checkSalesRefs(ctx, tx, in.CustomerID, in.Lines); err != nil {
			return err
		}
		var number string
		if id == nil {
			var err error
			if number, err = nextNumber(ctx, tx, cl.Company, "sales_quote", d.Year()); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `INSERT INTO sales_quotes (id, company_id, number, customer_id, quote_date, valid_until, with_tax, memo, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
				nid, cl.Company, number, in.CustomerID, d, valid, in.WithTax, in.Memo, cl.Account); err != nil {
				return err
			}
		} else {
			var status string
			if err := tx.QueryRow(ctx, `SELECT status FROM sales_quotes WHERE id=$1 FOR UPDATE`, nid).Scan(&status); errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			} else if err != nil {
				return err
			}
			if status == "invoiced" {
				return ErrQuoteLocked
			}
			if _, err := tx.Exec(ctx, `UPDATE sales_quotes SET customer_id=$2, quote_date=$3, valid_until=$4, with_tax=$5, memo=$6 WHERE id=$1`,
				nid, in.CustomerID, d, valid, in.WithTax, in.Memo); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM sales_lines WHERE quote_id=$1`, nid); err != nil {
				return err
			}
			number = nid.String()
		}
		if err := saveSalesLines(ctx, tx, cl.Company, &nid, nil, lines); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "sales_quote."+action, "sales_quote", number, map[string]any{"id": nid, "lines": len(lines)})
	})
	return nid, err
}

func (s *Service) SetQuoteStatus(ctx context.Context, cl auth.Claims, id uuid.UUID, status string) error {
	if status != "draft" && status != "sent" && status != "accepted" && status != "rejected" {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "sales", "edit", func(tx pgx.Tx) error {
		var cur string
		if err := tx.QueryRow(ctx, `SELECT status FROM sales_quotes WHERE id=$1 FOR UPDATE`, id).Scan(&cur); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if cur == "invoiced" {
			return ErrQuoteLocked
		}
		if _, err := tx.Exec(ctx, `UPDATE sales_quotes SET status=$2 WHERE id=$1`, id, status); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "sales_quote.status", "sales_quote", id.String(), map[string]any{"status": status})
	})
}

const quoteSelect = `SELECT q.id, q.number, q.customer_id, p.name, to_char(q.quote_date,'YYYY-MM-DD'), to_char(q.valid_until,'YYYY-MM-DD'), q.status, q.with_tax, q.memo,
	(COALESCE((SELECT sum(net) FROM sales_lines WHERE quote_id=q.id),0)*100)::bigint, (SELECT i.id FROM sales_invoices i WHERE i.quote_id=q.id)
	FROM sales_quotes q JOIN partners p ON p.id = q.customer_id`

func scanQuote(r pgx.Row) (q Quote, err error) {
	err = r.Scan(&q.ID, &q.Number, &q.CustomerID, &q.CustomerName, &q.Date, &q.ValidUntil, &q.Status, &q.WithTax, &q.Memo, &q.Net, &q.InvoiceID)
	return
}

func (s *Service) Quotes(ctx context.Context, cl auth.Claims, pg *Page) (out []Quote, err error) {
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, quoteSelect+` WHERE true`,
			"q.quote_date, q.number, q.id", "q.number, p.name, q.memo", true, nil, func(r pgx.CollectableRow) (Quote, error) { return scanQuote(r) },
			func(v Quote) (string, string, uuid.UUID) { return v.Date, v.Number, v.ID })
		return err
	})
	if out == nil {
		out = []Quote{}
	}
	return
}

func (s *Service) Quote(ctx context.Context, cl auth.Claims, id uuid.UUID) (q Quote, err error) {
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		var e error
		if q, e = scanQuote(tx.QueryRow(ctx, quoteSelect+` WHERE q.id=$1`, id)); errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		} else if e != nil {
			return e
		}
		q.Lines, e = loadSalesLines(ctx, tx, "quote_id", id)
		return e
	})
	return
}

// ---- Faktur & nota kredit ----

type InvoiceInput struct {
	CustomerID   uuid.UUID     `json:"customer_id"`
	Date         string        `json:"date"`
	DueDate      string        `json:"due_date"` // kosong = tanggal + termin bawaan
	WithTax      bool          `json:"with_tax"`
	Memo         string        `json:"memo"`
	RefInvoiceID *uuid.UUID    `json:"ref_invoice_id"` // nota kredit: faktur asal
	WarehouseID  *uuid.UUID    `json:"warehouse_id"`   // wajib bila ada barang bertanda stok
	Currency     string        `json:"currency"`       // kosong = IDR
	FXRate       string        `json:"fx_rate"`        // kosong = kurs tabel tanggal dokumen; terisi = kurs manual
	FXNote       string        `json:"fx_note"`        // alasan kurs manual (mis. kurs KMK)
	Lines        []SalesLineIn `json:"lines"`
}

// TaxSnapshot = salinan tarif/kode/versi aturan yang dipakai faktur (NFR-TX-01).
type TaxSnapshot struct {
	Code         string  `json:"code"`
	Rate         string  `json:"rate"`
	BaseNum      int     `json:"base_num"`
	BaseDen      int     `json:"base_den"`
	RuleID       *string `json:"rule_id"`
	ValidFrom    string  `json:"valid_from"`
	Verification string  `json:"verification"` // needs_review => UI memberi peringatan
}

type Invoice struct {
	ID           uuid.UUID    `json:"id"`
	Kind         string       `json:"kind"`
	Number       string       `json:"number"`
	CustomerID   uuid.UUID    `json:"customer_id"`
	CustomerName string       `json:"customer_name"`
	Date         string       `json:"date"`
	DueDate      string       `json:"due_date"`
	RefInvoiceID *uuid.UUID   `json:"ref_invoice_id"`
	Memo         string       `json:"memo"`
	Net          Money        `json:"net"`
	Tax          Money        `json:"tax"`
	Total        Money        `json:"total"`
	Outstanding  Money        `json:"outstanding"` // faktur: sisa piutang; nota kredit: 0
	Currency     string       `json:"currency"`    // IDR atau kode ISO 4217
	FXRate       string       `json:"fx_rate"`     // IDR per 1 unit mata uang dokumen
	FXNote       string       `json:"fx_note"`
	TotalForeign Money        `json:"total_foreign"` // nilai dalam mata uang dokumen; hanya berarti bila currency ≠ IDR
	TaxSnapshot  *TaxSnapshot `json:"tax_snapshot"`
	Lines        []SalesLine  `json:"lines,omitempty"`
}

func parseRate(s string) int64 { // "12.0000" -> 120000 (persen × 10000)
	w, f, _ := strings.Cut(s, ".")
	var n int64
	for _, c := range w + (f + "0000")[:4] {
		n = n*10 + int64(c-'0')
	}
	return n
}

// outstandingSQL: total − alokasi − nota kredit atas faktur i (s.d. tanggal $1 bila diberikan), dalam sen.
const outstandingSQL = `(i.total*100)::bigint
	- (COALESCE((SELECT sum(a.amount) FROM sales_allocations a WHERE a.invoice_id = i.id AND ($1::date IS NULL OR a.alloc_date <= $1)),0)*100)::bigint
	- (COALESCE((SELECT sum(c.total) FROM sales_invoices c WHERE c.ref_invoice_id = i.id AND ($1::date IS NULL OR c.doc_date <= $1)),0)*100)::bigint`

// lockInvoice mengunci faktur (kind=invoice, pelanggan sama) dan mengembalikan sisa piutangnya.
func lockInvoice(ctx context.Context, tx pgx.Tx, id, customer uuid.UUID) (Money, error) {
	var cust uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT customer_id FROM sales_invoices WHERE id=$1 AND kind='invoice' FOR UPDATE`, id).Scan(&cust); errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrInvalid
	} else if err != nil {
		return 0, err
	}
	if cust != customer {
		return 0, ErrInvalid
	}
	var out Money
	err := tx.QueryRow(ctx, `SELECT `+outstandingSQL+` FROM sales_invoices i WHERE i.id=$2`, nil, id).Scan(&out)
	return out, err
}

// postAuto membuat jurnal draft lalu memostingnya di transaksi pemanggil (aturan posting yang sama dengan jurnal manual).
func postAuto(ctx context.Context, tx pgx.Tx, cl auth.Claims, d time.Time, memo string, lines []Line) (id uuid.UUID, err error) {
	id = uuid.New()
	if _, err = tx.Exec(ctx, `INSERT INTO journals (id, company_id, journal_date, memo, created_by) VALUES ($1,$2,$3,$4,$5)`, id, cl.Company, d, memo, cl.Account); err != nil {
		return
	}
	if err = saveLines(ctx, tx, cl.Company, id, lines); err != nil {
		return
	}
	_, err = postDraft(ctx, tx, cl, id)
	return
}

var invoiceDoc = map[string]string{"invoice": "sales_invoice", "credit_note": "sales_credit_note"}
var invoiceMemo = map[string]string{"invoice": "Faktur penjualan ", "credit_note": "Nota kredit "}

func (s *Service) createInvoice(ctx context.Context, cl auth.Claims, kind string, in InvoiceInput, quote *uuid.UUID) (id uuid.UUID, err error) {
	in.Memo = strings.TrimSpace(in.Memo)
	d, err := parseDate(in.Date)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 || len(in.Memo) > 500 || in.CustomerID == uuid.Nil || (kind == "credit_note") != (in.RefInvoiceID != nil) {
		return uuid.Nil, ErrInvalid
	}
	lines, net, err := calcLines(in.Lines)
	if err != nil {
		return uuid.Nil, err
	}
	id = uuid.New()
	err = s.co.Do(ctx, cl, "sales", "create", func(tx pgx.Tx) error {
		if err := checkSalesRefs(ctx, tx, in.CustomerID, in.Lines); err != nil {
			return err
		}
		st, err := loadSettings(ctx, tx)
		if err != nil {
			return err
		}
		// Nota kredit mewarisi mata uang & kurs faktur asal; faktur baru memakai tabel kurs / kurs manual.
		var dfx docFX
		if kind == "credit_note" {
			if dfx, err = refDocFX(ctx, tx, "sales_invoices", "ref_invoice_id", *in.RefInvoiceID, docFX{Currency: in.Currency}); err != nil {
				return err
			}
		} else if dfx, err = resolveDocFX(ctx, tx, cl.Company, in.Currency, in.Date, in.FXRate, in.FXNote); err != nil {
			return err
		}
		stock, err := stockItems(ctx, tx, in.Lines)
		if err != nil {
			return err
		}
		for _, l := range in.Lines {
			if l.ConsignorID == nil {
				continue
			}
			var ok bool
			if l.ItemID != nil {
				if _, isStock := stock[*l.ItemID]; isStock {
					if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM partners WHERE id=$1 AND kind='supplier')`, l.ConsignorID).Scan(&ok); err != nil {
						return err
					}
				}
			}
			if !ok {
				return ErrInvalid
			}
		}
		if len(stock) > 0 {
			if in.WarehouseID == nil {
				return ErrWarehouseRequired
			}
			if err := checkWarehouse(ctx, tx, *in.WarehouseID); err != nil {
				return err
			}
		}
		due := d.AddDate(0, 0, st.TermDays)
		if in.DueDate != "" {
			if due, err = parseDate(in.DueDate); err != nil || due.Before(d) {
				return ErrInvalid
			}
		}
		// Pajak: hanya perusahaan ber-NPWP & PKP; salinan tarif/kode/versi aturan disimpan di faktur.
		var tax Money
		var snap *TaxSnapshot
		if in.WithTax {
			var npwp *string
			var pkp bool
			if err := tx.QueryRow(ctx, `SELECT npwp, is_pkp FROM companies WHERE id=$1`, cl.Company).Scan(&npwp, &pkp); err != nil {
				return err
			}
			if npwp == nil || !pkp {
				return ErrTaxDisabled
			}
			if st.Tax == nil {
				return ErrSalesSettings
			}
			snap = &TaxSnapshot{}
			if err := tx.QueryRow(ctx, `SELECT code, rate::text, base_num, base_den, rule_id::text, to_char(valid_from,'YYYY-MM-DD'), verification FROM tax_codes
				WHERE kind='ppn' AND code='PPN_STD' AND valid_from <= $1 AND (valid_to IS NULL OR valid_to >= $1) ORDER BY valid_from DESC LIMIT 1`, d).
				Scan(&snap.Code, &snap.Rate, &snap.BaseNum, &snap.BaseDen, &snap.RuleID, &snap.ValidFrom, &snap.Verification); errors.Is(err, pgx.ErrNoRows) {
				return ErrNoTaxCode
			} else if err != nil {
				return err
			}
			tax = muldiv(int64(snap.BaseDen)*1_000_000, int64(net), int64(snap.BaseNum), parseRate(snap.Rate))
		}
		total := net + tax
		totalForeign, err := foreignOf(total, dfx.Rate)
		if err != nil {
			return err
		}
		if kind == "credit_note" {
			out, err := lockInvoice(ctx, tx, *in.RefInvoiceID, in.CustomerID)
			if err != nil {
				return err
			}
			if total > out {
				return ErrOverAllocated
			}
		}
		number, err := nextNumber(ctx, tx, cl.Company, invoiceDoc[kind], d.Year())
		if err != nil {
			return err
		}
		// Faktur: Dr Piutang / Cr Pendapatan, Cr PPN keluaran. Nota kredit: kebalikannya.
		// Pendapatan per baris: akun pendapatan barang bila diatur, selain itu akun bawaan.
		itemRev, err := itemRevenue(ctx, tx, in.Lines)
		if err != nil {
			return err
		}
		revOf := func(l SalesLine) uuid.UUID {
			if l.ItemID != nil {
				if x, ok := itemRev[*l.ItemID]; ok {
					return x
				}
			}
			return *st.Revenue
		}
		var revs acctSum
		for _, l := range lines {
			revs.add(revOf(l), l.Net)
		}
		ar, ppn := Line{AccountID: *st.AR}, Line{}
		if kind == "invoice" {
			ar.Debit = total
		} else {
			ar.Credit = total
		}
		jl := []Line{ar}
		if tax > 0 {
			ppn.AccountID = *st.Tax
			if kind == "invoice" {
				ppn.Credit = tax
			} else {
				ppn.Debit = tax
			}
			jl = append(jl, ppn)
		}
		// Barang bertanda stok: faktur mengeluarkan stok (Dr HPP / Cr Persediaan); nota kredit memasukkannya kembali pada biaya asal.
		// Stok titipan (consignor): tidak ada HPP; bagian pemilik masuk hutang konsinyasi, pendapatan hanya selisihnya (komisi).
		var cogs, inv, pay acctSum
		var consignAcct *uuid.UUID
		for _, i := range stockLineOrder(in.Lines, stock) {
			l, si := lines[i], stock[*lines[i].ItemID]
			q, err := si.q4(l.SalesLineIn)
			if err != nil {
				return err
			}
			m := moveIn{Item: *l.ItemID, Warehouse: *in.WarehouseID, Date: d, Kind: "sale", Q4: -q, SrcType: kind, SrcID: id, Batch: l.BatchNo, Consignor: l.ConsignorID}
			m.Ref = l.Net // pendapatan baris: komisi (titipan) dan margin per pemilik barang (laporan gabungan)
			if l.ConsignorID != nil {
				if consignAcct == nil {
					is, err := loadInvSettings(ctx, tx)
					if err != nil {
						return err
					}
					if is.ConsignAcct == nil {
						return ErrInventorySettings
					}
					consignAcct = is.ConsignAcct
				}
			}
			var v Money
			if kind == "invoice" {
				if v, err = applyMove(ctx, tx, cl, m); err != nil {
					return err
				}
			} else {
				if v, err = returnValue(ctx, tx, *l.ItemID, q, l.ConsignorID, "credit_note", "sales_invoices", "ref_invoice_id", *in.RefInvoiceID); err != nil {
					return err
				}
				m.Kind, m.Q4, m.Value = "sale_return", q, v
				if _, err = applyMove(ctx, tx, cl, m); err != nil {
					return err
				}
			}
			if l.ConsignorID != nil {
				pay.add(*consignAcct, v)
				revs.add(revOf(l), -v)
				continue
			}
			cogs.add(si.Cogs, v)
			inv.add(si.Inv, v)
		}
		sgn := Money(-1) // pendapatan/hutang: faktur = kredit (negatif), nota kredit = debit
		if kind == "credit_note" {
			sgn = 1
		}
		for _, a := range revs.ids {
			if ln, ok := signedLine(a, sgn*revs.m[a]); ok {
				jl = append(jl, ln)
			}
		}
		for _, a := range pay.ids {
			if ln, ok := signedLine(a, sgn*pay.m[a]); ok {
				jl = append(jl, ln)
			}
		}
		for _, a := range cogs.ids {
			if ln, ok := signedLine(a, -sgn*cogs.m[a]); ok {
				jl = append(jl, ln)
			}
		}
		for _, a := range inv.ids {
			if ln, ok := signedLine(a, sgn*inv.m[a]); ok {
				jl = append(jl, ln)
			}
		}
		jid, err := postAuto(ctx, tx, cl, d, invoiceMemo[kind]+number, jl)
		if err != nil {
			return err
		}
		var code, verif, rate, rule, from *string
		var bn, bd *int
		if snap != nil {
			code, verif, rate, rule, from, bn, bd = &snap.Code, &snap.Verification, &snap.Rate, snap.RuleID, &snap.ValidFrom, &snap.BaseNum, &snap.BaseDen
		}
		if _, err := tx.Exec(ctx, `INSERT INTO sales_invoices (id, company_id, kind, number, customer_id, doc_date, due_date, ref_invoice_id, quote_id, memo, net, tax, total,
			tax_code, tax_rate, tax_base_num, tax_base_den, tax_rule_id, tax_valid_from, tax_verification, journal_id, created_by,
			currency, fx_rate, fx_note, total_foreign)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::bigint/100.0,$12::bigint/100.0,$13::bigint/100.0,$14,$15::numeric,$16,$17,$18::uuid,$19::date,$20,$21,$22,
			$23,$24::numeric,$25,$26::bigint/100.0)`,
			id, cl.Company, kind, number, in.CustomerID, d, due, in.RefInvoiceID, quote, in.Memo, int64(net), int64(tax), int64(total),
			code, rate, bn, bd, rule, from, verif, jid, cl.Account,
			dfx.Currency, dfx.Rate, dfx.Note, int64(totalForeign)); err != nil {
			return err
		}
		if err := saveSalesLines(ctx, tx, cl.Company, nil, &id, lines); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "sales_"+kind+".create", "sales_invoice", number,
			map[string]any{"id": id, "total": total.String(), "tax": tax.String(), "currency": dfx.Currency, "fx_rate": dfx.Rate})
	})
	return
}

func (s *Service) CreateInvoice(ctx context.Context, cl auth.Claims, in InvoiceInput) (uuid.UUID, error) {
	in.RefInvoiceID = nil
	return s.createInvoice(ctx, cl, "invoice", in, nil)
}

func (s *Service) CreateCreditNote(ctx context.Context, cl auth.Claims, in InvoiceInput) (uuid.UUID, error) {
	return s.createInvoice(ctx, cl, "credit_note", in, nil)
}

// QuoteToInvoice membuat faktur dari penawaran dan menandainya 'invoiced' (indeks unik quote_id mencegah faktur ganda).
func (s *Service) QuoteToInvoice(ctx context.Context, cl auth.Claims, quoteID uuid.UUID, date string, warehouse *uuid.UUID) (uuid.UUID, error) {
	q, err := s.Quote(ctx, cl, quoteID)
	if err != nil {
		return uuid.Nil, err
	}
	if q.Status == "invoiced" || q.Status == "rejected" {
		return uuid.Nil, ErrQuoteLocked
	}
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	in := InvoiceInput{CustomerID: q.CustomerID, Date: date, WithTax: q.WithTax, Memo: q.Memo, WarehouseID: warehouse}
	for _, l := range q.Lines {
		in.Lines = append(in.Lines, l.SalesLineIn)
	}
	id, err := s.createInvoice(ctx, cl, "invoice", in, &quoteID)
	if err != nil {
		if company.IsUniqueViolation(err) {
			return uuid.Nil, ErrQuoteLocked
		}
		return uuid.Nil, err
	}
	err = s.co.Do(ctx, cl, "sales", "edit", func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, `UPDATE sales_quotes SET status='invoiced' WHERE id=$1`, quoteID); e != nil {
			return e
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "sales_quote.status", "sales_quote", quoteID.String(), map[string]any{"status": "invoiced", "invoice": id})
	})
	return id, err
}

const invoiceSelect = `SELECT i.id, i.kind, i.number, i.customer_id, p.name, to_char(i.doc_date,'YYYY-MM-DD'), to_char(i.due_date,'YYYY-MM-DD'), i.ref_invoice_id, i.memo,
	(i.net*100)::bigint, (i.tax*100)::bigint, (i.total*100)::bigint,
	CASE WHEN i.kind = 'invoice' THEN ` + outstandingSQL + ` ELSE 0 END, i.currency, i.fx_rate::text, i.fx_note, (i.total_foreign*100)::bigint,
	i.tax_code, i.tax_rate::text, i.tax_base_num, i.tax_base_den, i.tax_rule_id::text, to_char(i.tax_valid_from,'YYYY-MM-DD'), i.tax_verification
	FROM sales_invoices i JOIN partners p ON p.id = i.customer_id`

func scanInvoice(r pgx.Row) (v Invoice, err error) {
	var code, rate, rule, from, verif *string
	var bn, bd *int
	if err = r.Scan(&v.ID, &v.Kind, &v.Number, &v.CustomerID, &v.CustomerName, &v.Date, &v.DueDate, &v.RefInvoiceID, &v.Memo, &v.Net, &v.Tax, &v.Total, &v.Outstanding,
		&v.Currency, &v.FXRate, &v.FXNote, &v.TotalForeign,
		&code, &rate, &bn, &bd, &rule, &from, &verif); err != nil {
		return
	}
	if code != nil {
		v.TaxSnapshot = &TaxSnapshot{Code: *code, Rate: *rate, BaseNum: *bn, BaseDen: *bd, RuleID: rule, ValidFrom: *from, Verification: *verif}
	}
	return
}

// Saringan daftar untuk pilihan di layar: faktur yang belum lunas, dan dokumen ber-PPN yang belum punya faktur pajak/nota retur.
var invoiceOnly = map[string]string{
	"":     "",
	"open": " AND i.kind = 'invoice' AND " + outstandingSQL + " > 0",
	"untaxed": ` AND i.tax > 0 AND CASE WHEN i.kind = 'invoice'
		THEN NOT EXISTS (SELECT 1 FROM tax_out_invoices x WHERE x.sales_invoice_id = i.id AND x.status <> 'canceled')
		ELSE NOT EXISTS (SELECT 1 FROM tax_return_notes x WHERE x.sales_invoice_id = i.id) END`,
}

func (s *Service) Invoices(ctx context.Context, cl auth.Claims, kind string, customer *uuid.UUID, only string, pg *Page) (out []Invoice, err error) {
	if kind != "" && kind != "invoice" && kind != "credit_note" {
		return nil, ErrInvalid
	}
	cond, ok := invoiceOnly[only]
	if !ok {
		return nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, invoiceSelect+` WHERE ($2 = '' OR i.kind = $2) AND ($3::uuid IS NULL OR i.customer_id = $3)`+cond,
			"i.doc_date, i.number, i.id", "i.number, p.name, i.memo", true, []any{nil, kind, customer}, func(r pgx.CollectableRow) (Invoice, error) { return scanInvoice(r) },
			func(v Invoice) (string, string, uuid.UUID) { return v.Date, v.Number, v.ID })
		return err
	})
	if out == nil {
		out = []Invoice{}
	}
	return
}

func (s *Service) Invoice(ctx context.Context, cl auth.Claims, id uuid.UUID) (v Invoice, err error) {
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		var e error
		if v, e = scanInvoice(tx.QueryRow(ctx, invoiceSelect+` WHERE i.id=$2`, nil, id)); errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		} else if e != nil {
			return e
		}
		v.Lines, e = loadSalesLines(ctx, tx, "invoice_id", id)
		return e
	})
	return
}

// ---- Penerimaan pembayaran ----

type AllocInput struct {
	InvoiceID     uuid.UUID `json:"invoice_id"`
	Amount        Money     `json:"amount"`         // IDR pada kurs faktur; kosong = dihitung dari AmountForeign (valas)
	AmountForeign Money     `json:"amount_foreign"` // nilai valas yang dilunasi (wajib untuk faktur valas)
	FXDiff        Money     `json:"-"`              // selisih kurs terealisasi baris ini (diisi server)
}

type ReceiptInput struct {
	Kind             string       `json:"kind"` // payment | no_invoice
	Date             string       `json:"date"`
	CustomerID       *uuid.UUID   `json:"customer_id"`
	CashAccountID    uuid.UUID    `json:"cash_account_id"`
	CounterAccountID *uuid.UUID   `json:"counter_account_id"` // no_invoice: akun lawan (mis. pendapatan)
	Amount           Money        `json:"amount"`             // IDR; untuk valas dihitung dari AmountForeign × kurs
	AmountForeign    Money        `json:"amount_foreign"`
	Currency         string       `json:"currency"` // kosong = IDR
	FXRate           string       `json:"fx_rate"`
	FXNote           string       `json:"fx_note"`
	Memo             string       `json:"memo"`
	Allocations      []AllocInput `json:"allocations"` // payment: sisa yang tidak dialokasikan menjadi uang muka
}

type Receipt struct {
	ID            uuid.UUID  `json:"id"`
	Kind          string     `json:"kind"`
	Number        string     `json:"number"`
	CustomerID    *uuid.UUID `json:"customer_id"`
	CustomerName  *string    `json:"customer_name"`
	Date          string     `json:"date"`
	Amount        Money      `json:"amount"`
	Memo          string     `json:"memo"`
	Unapplied     Money      `json:"unapplied"` // uang muka yang belum dialokasikan
	Currency      string     `json:"currency"`
	FXRate        string     `json:"fx_rate"`
	AmountForeign Money      `json:"amount_foreign"`
}

func (s *Service) CreateReceipt(ctx context.Context, cl auth.Claims, in ReceiptInput) (id uuid.UUID, err error) {
	in.Memo = strings.TrimSpace(in.Memo)
	d, err := parseDate(in.Date)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 || len(in.Memo) > 500 || in.Amount > Money(maxMoney)/2 || in.AmountForeign > Money(maxMoney)/2 || len(in.Allocations) > maxSalesLines {
		return uuid.Nil, ErrInvalid
	}
	switch in.Kind {
	case "payment":
		if in.CustomerID == nil || in.CounterAccountID != nil {
			return uuid.Nil, ErrInvalid
		}
	case "no_invoice":
		if in.CounterAccountID == nil || len(in.Allocations) > 0 {
			return uuid.Nil, ErrInvalid
		}
	default:
		return uuid.Nil, ErrInvalid
	}
	id = uuid.New()
	err = s.co.Do(ctx, cl, "sales", "create", func(tx pgx.Tx) error {
		if err := cashAccountOK(ctx, tx, in.CashAccountID); err != nil {
			return err
		}
		dfx, err := resolveDocFX(ctx, tx, cl.Company, in.Currency, in.Date, in.FXRate, in.FXNote)
		if err != nil {
			return err
		}
		// Valas: pengguna mengisi nilai valas; nilai IDR = valas × kurs dokumen. IDR: nilai rupiah mengikat.
		if dfx.Currency == "IDR" {
			if in.Amount <= 0 {
				return ErrInvalid
			}
			if in.AmountForeign == 0 {
				in.AmountForeign = in.Amount
			} else if in.AmountForeign != in.Amount {
				return ErrInvalid
			}
		} else {
			if in.AmountForeign <= 0 {
				return ErrInvalid
			}
			amt, err := idrOf(in.AmountForeign, dfx.Rate)
			if err != nil || (in.Amount > 0 && in.Amount != amt) {
				return ErrInvalid
			}
			in.Amount = amt
		}
		seen := map[uuid.UUID]bool{}
		for i := range in.Allocations {
			a := &in.Allocations[i]
			if seen[a.InvoiceID] || (a.Amount <= 0 && a.AmountForeign <= 0) {
				return ErrInvalid
			}
			seen[a.InvoiceID] = true
		}
		var allocated Money
		jl := []Line{{AccountID: in.CashAccountID, Debit: in.Amount}}
		if in.Kind == "no_invoice" {
			if err := counterAccountOK(ctx, tx, *in.CounterAccountID); err != nil {
				return err
			}
			if in.CustomerID != nil {
				var ok bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM partners WHERE id=$1 AND kind='customer')`, in.CustomerID).Scan(&ok); err != nil {
					return err
				}
				if !ok {
					return ErrInvalid
				}
			}
			jl = append(jl, Line{AccountID: *in.CounterAccountID, Credit: in.Amount})
		} else {
			st, err := loadSettings(ctx, tx)
			if err != nil {
				return err
			}
			if err := checkSalesRefs(ctx, tx, *in.CustomerID, nil); err != nil {
				return err
			}
			var cashAllocated, foreignAllocated Money
			diffs := make(map[uuid.UUID]Money, len(in.Allocations))
			for i := range in.Allocations {
				a := &in.Allocations[i]
				out, cur, rate, err := lockInvoiceFX(ctx, tx, a.InvoiceID, *in.CustomerID)
				if err != nil {
					return err
				}
				if cur != dfx.Currency {
					return ErrFXCurrencyMismatch
				}
				if cur == "IDR" {
					if a.Amount <= 0 || (a.AmountForeign > 0 && a.AmountForeign != a.Amount) {
						return ErrInvalid
					}
					a.AmountForeign = a.Amount
				} else {
					if a.AmountForeign <= 0 {
						return ErrInvalid
					}
					relief, err := idrOf(a.AmountForeign, rate)
					if err != nil || (a.Amount > 0 && a.Amount != relief) {
						return ErrInvalid
					}
					a.Amount = relief
				}
				if a.Amount > out {
					return ErrOverAllocated
				}
				cash, err := idrOf(a.AmountForeign, dfx.Rate)
				if err != nil {
					return err
				}
				allocated += a.Amount
				cashAllocated += cash
				foreignAllocated += a.AmountForeign
				diffs[a.InvoiceID] = cash - a.Amount
			}
			if cashAllocated > in.Amount || foreignAllocated > in.AmountForeign {
				return ErrOverAllocated
			}
			// Sisa yang tidak dialokasikan = uang muka pada kurs dokumen penerimaan.
			advance, err := idrOf(in.AmountForeign-foreignAllocated, dfx.Rate)
			if err != nil || advance < 0 {
				return ErrInvalid
			}
			if allocated > 0 {
				jl = append(jl, Line{AccountID: *st.AR, Credit: allocated})
			}
			if advance > 0 {
				if st.Advance == nil {
					return ErrSalesSettings
				}
				jl = append(jl, Line{AccountID: *st.Advance, Credit: advance})
			}
			// Selisih kurs terealisasi: kas dibayar pada kurs penerimaan − piutang pada kurs faktur.
			if diff := in.Amount - allocated - advance; diff != 0 {
				gain, loss, err := fxAccounts(ctx, tx)
				if err != nil {
					return err
				}
				if diff > 0 {
					jl = append(jl, Line{AccountID: *gain, Credit: diff})
				} else {
					jl = append(jl, Line{AccountID: *loss, Debit: -diff})
				}
			}
			for i := range in.Allocations {
				a := &in.Allocations[i]
				a.FXDiff = diffs[a.InvoiceID]
			}
		}
		number, err := nextNumber(ctx, tx, cl.Company, "sales_receipt", d.Year())
		if err != nil {
			return err
		}
		memo := in.Memo
		if memo == "" {
			memo = "Penerimaan " + number
		}
		jid, err := postAuto(ctx, tx, cl, d, memo, jl)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO sales_receipts (id, company_id, kind, number, customer_id, receipt_date, cash_account_id, counter_account_id, amount, memo, journal_id, created_by,
			currency, fx_rate, fx_note, amount_foreign)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::bigint/100.0,$10,$11,$12,$13,$14::numeric,$15,$16::bigint/100.0)`,
			id, cl.Company, in.Kind, number, in.CustomerID, d, in.CashAccountID, in.CounterAccountID, int64(in.Amount), in.Memo, jid, cl.Account,
			dfx.Currency, dfx.Rate, dfx.Note, int64(in.AmountForeign)); err != nil {
			return err
		}
		for _, a := range in.Allocations {
			if _, err := tx.Exec(ctx, `INSERT INTO sales_allocations (company_id, receipt_id, invoice_id, amount, alloc_date, amount_foreign, fx_diff) VALUES ($1,$2,$3,$4::bigint/100.0,$5,$6::bigint/100.0,$7::bigint/100.0)`,
				cl.Company, id, a.InvoiceID, int64(a.Amount), d, int64(a.AmountForeign), int64(a.FXDiff)); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "sales_receipt.create", "sales_receipt", number, map[string]any{"id": id, "amount": in.Amount.String(), "allocated": allocated.String()})
	})
	return
}

// ApplyAdvance mengalokasikan uang muka (sisa penerimaan) ke faktur: Dr Uang muka / Cr Piutang.
func (s *Service) ApplyAdvance(ctx context.Context, cl auth.Claims, receiptID, invoiceID uuid.UUID, amount Money, date string) error {
	d, err := parseDate(date)
	if err != nil || amount <= 0 || d.Year() < 2000 || d.Year() > 2100 {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "sales", "create", func(tx pgx.Tx) error {
		st, err := loadSettings(ctx, tx)
		if err != nil {
			return err
		}
		if st.Advance == nil {
			return ErrSalesSettings
		}
		var cust *uuid.UUID
		var cur, payRate string
		var unapplied, unappliedForeign Money
		if err := tx.QueryRow(ctx, `SELECT r.customer_id, r.currency, r.fx_rate::text,
			(r.amount*100)::bigint - (COALESCE((SELECT sum(amount) FROM sales_allocations WHERE receipt_id=r.id),0)*100)::bigint,
			(r.amount_foreign*100)::bigint - (COALESCE((SELECT sum(amount_foreign) FROM sales_allocations WHERE receipt_id=r.id),0)*100)::bigint
			FROM sales_receipts r WHERE r.id=$1 AND r.kind='payment' FOR UPDATE`, receiptID).Scan(&cust, &cur, &payRate, &unapplied, &unappliedForeign); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		out, invCur, invRate, err := lockInvoiceFX(ctx, tx, invoiceID, *cust)
		if err != nil {
			return err
		}
		if invCur != cur {
			return ErrFXCurrencyMismatch
		}
		if amount > unapplied {
			return ErrOverAllocated
		}
		relief, foreign := amount, amount
		if cur != "IDR" {
			if foreign, err = foreignOf(amount, payRate); err != nil || foreign > unappliedForeign {
				return ErrOverAllocated
			}
			if relief, err = idrOf(foreign, invRate); err != nil {
				return err
			}
		}
		if relief > out {
			return ErrOverAllocated
		}
		jl := []Line{{AccountID: *st.Advance, Debit: amount}, {AccountID: *st.AR, Credit: relief}}
		diff := amount - relief
		if diff != 0 {
			gain, loss, err := fxAccounts(ctx, tx)
			if err != nil {
				return err
			}
			if diff > 0 {
				jl = append(jl, Line{AccountID: *gain, Credit: diff})
			} else {
				jl = append(jl, Line{AccountID: *loss, Debit: -diff})
			}
		}
		jid, err := postAuto(ctx, tx, cl, d, "Alokasi uang muka", jl)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO sales_allocations (company_id, receipt_id, invoice_id, amount, alloc_date, amount_foreign, fx_diff, journal_id) VALUES ($1,$2,$3,$4::bigint/100.0,$5,$6::bigint/100.0,$7::bigint/100.0,$8)`,
			cl.Company, receiptID, invoiceID, int64(relief), d, int64(foreign), int64(diff), jid); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "sales_receipt.apply", "sales_receipt", receiptID.String(), map[string]any{"invoice": invoiceID, "amount": amount.String()})
	})
}

func (s *Service) Receipts(ctx context.Context, cl auth.Claims, pg *Page) (out []Receipt, err error) {
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, `SELECT r.id, r.kind, r.number, r.customer_id, p.name, to_char(r.receipt_date,'YYYY-MM-DD'), (r.amount*100)::bigint, r.memo,
			CASE WHEN r.kind = 'payment' THEN (r.amount*100)::bigint - (COALESCE((SELECT sum(amount) FROM sales_allocations WHERE receipt_id=r.id),0)*100)::bigint ELSE 0 END,
			r.currency, r.fx_rate::text, (r.amount_foreign*100)::bigint
			FROM sales_receipts r LEFT JOIN partners p ON p.id = r.customer_id WHERE true`,
			"r.receipt_date, r.number, r.id", "r.number, p.name, r.memo", true, nil, pgx.RowToStructByPos[Receipt],
			func(v Receipt) (string, string, uuid.UUID) { return v.Date, v.Number, v.ID })
		return err
	})
	if out == nil {
		out = []Receipt{}
	}
	return
}

// Diekspor untuk eliminasi antar perusahaan (internal/group).
const (
	OutstandingSQL  = outstandingSQL
	POutstandingSQL = pOutstandingSQL
)

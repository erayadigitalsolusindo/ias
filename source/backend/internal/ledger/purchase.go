package ledger

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/company"
)

// Pembelian & hutang (W15–16): pengaturan, PO, tagihan/nota debit, pembayaran + alokasi, uang muka, biaya langsung.
// Cermin sales.go: tagihan dan pembayaran langsung diposting (postAuto); koreksi memakai nota debit.
// Baris dokumen memakai SalesLineIn/calcLines yang sama.

var (
	ErrPurchaseSettings = errors.New("PURCHASE_SETTINGS_INCOMPLETE")
	ErrOrderLocked      = errors.New("ORDER_LOCKED")
)

// ---- Pengaturan ----

type PurchaseSettings struct {
	AP       *uuid.UUID `json:"ap_account_id"`
	Expense  *uuid.UUID `json:"expense_account_id"`
	Tax      *uuid.UUID `json:"tax_account_id"`
	Advance  *uuid.UUID `json:"advance_account_id"`
	Cash     *uuid.UUID `json:"cash_account_id"`
	PPH      *uuid.UUID `json:"pph_account_id"` // utang PPh dipotong saat bayar jasa
	TermDays int        `json:"term_days"`
}

const pSettingsSelect = `SELECT ap_account_id, expense_account_id, tax_account_id, advance_account_id, cash_account_id, pph_account_id, term_days FROM purchase_settings`

func (v *PurchaseSettings) scan(r pgx.Row) error {
	return r.Scan(&v.AP, &v.Expense, &v.Tax, &v.Advance, &v.Cash, &v.PPH, &v.TermDays)
}

func (s *Service) PurchaseSettings(ctx context.Context, cl auth.Claims) (v PurchaseSettings, err error) {
	v.TermDays = 30
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		if e := v.scan(tx.QueryRow(ctx, pSettingsSelect)); !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		return nil
	})
	return
}

func (s *Service) SavePurchaseSettings(ctx context.Context, cl auth.Claims, in PurchaseSettings) error {
	if in.AP == nil || in.Expense == nil || in.TermDays < 0 || in.TermDays > 365 {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		// FK tidak tunduk RLS: akun harus milik perusahaan ini, aktif, bukan grup, kelas sesuai.
		for _, c := range []struct {
			id      *uuid.UUID
			classes []string
			cash    bool
		}{{in.AP, []string{"liability"}, false}, {in.Expense, []string{"expense", "cogs", "other_expense"}, false},
			{in.Tax, []string{"asset"}, false}, {in.Advance, []string{"asset"}, false}, {in.Cash, []string{"asset"}, true}, {in.PPH, []string{"liability"}, false}} {
			if c.id == nil {
				continue
			}
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM gl_accounts WHERE id=$1 AND active AND NOT is_group AND class = ANY($2) AND (NOT $3 OR is_cash_bank))`,
				c.id, c.classes, c.cash).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrAccountInvalid
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO purchase_settings (company_id, ap_account_id, expense_account_id, tax_account_id, advance_account_id, cash_account_id, pph_account_id, term_days)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (company_id) DO UPDATE SET ap_account_id=$2, expense_account_id=$3, tax_account_id=$4, advance_account_id=$5, cash_account_id=$6, pph_account_id=$7, term_days=$8, updated_at=now()`,
			cl.Company, in.AP, in.Expense, in.Tax, in.Advance, in.Cash, in.PPH, in.TermDays); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "purchase.settings", "purchase_settings", cl.Company.String(), map[string]any{"term_days": in.TermDays})
	})
}

func loadPSettings(ctx context.Context, tx pgx.Tx) (v PurchaseSettings, err error) {
	if err = v.scan(tx.QueryRow(ctx, pSettingsSelect)); errors.Is(err, pgx.ErrNoRows) {
		err = ErrPurchaseSettings
	}
	return
}

// ---- Baris & rujukan ----

// checkPurchaseRefs: pemasok aktif dan barang milik perusahaan ini (FK tidak tunduk RLS).
func checkPurchaseRefs(ctx context.Context, tx pgx.Tx, supplier uuid.UUID, lines []SalesLineIn) error {
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM partners WHERE id=$1 AND kind='supplier' AND active)`, supplier).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrInvalid
	}
	ids := map[uuid.UUID]bool{}
	list := []uuid.UUID{}
	for _, l := range lines {
		if l.ItemID != nil && !ids[*l.ItemID] {
			ids[*l.ItemID] = true
			list = append(list, *l.ItemID)
		}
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

func savePurchaseLines(ctx context.Context, tx pgx.Tx, company uuid.UUID, order, bill *uuid.UUID, lines []SalesLine) error {
	for i, l := range lines {
		if _, err := tx.Exec(ctx, `INSERT INTO purchase_lines (company_id, order_id, bill_id, line_no, item_id, description, qty, price, discount_pct, net)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8::bigint/100.0,$9,$10::bigint/100.0)`,
			company, order, bill, i+1, l.ItemID, l.Description, l.Qty, int64(l.Price), l.DiscountPct, int64(l.Net)); err != nil {
			return err
		}
	}
	return nil
}

func loadPurchaseLines(ctx context.Context, tx pgx.Tx, col string, id uuid.UUID) ([]SalesLine, error) {
	rows, err := tx.Query(ctx, `SELECT item_id, description, qty::float8, (price*100)::bigint, discount_pct::float8, (net*100)::bigint
		FROM purchase_lines WHERE `+col+` = $1 ORDER BY line_no`, id)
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

// ---- Pesanan pembelian (PO) ----

type OrderInput struct {
	SupplierID   uuid.UUID     `json:"supplier_id"`
	Date         string        `json:"date"`
	ExpectedDate string        `json:"expected_date"`
	WithTax      bool          `json:"with_tax"`
	Memo         string        `json:"memo"`
	Lines        []SalesLineIn `json:"lines"`
}

type Order struct {
	ID           uuid.UUID   `json:"id"`
	Number       string      `json:"number"`
	SupplierID   uuid.UUID   `json:"supplier_id"`
	SupplierName string      `json:"supplier_name"`
	Date         string      `json:"date"`
	ExpectedDate *string     `json:"expected_date"`
	Status       string      `json:"status"`
	WithTax      bool        `json:"with_tax"`
	Memo         string      `json:"memo"`
	Net          Money       `json:"net"`
	BillID       *uuid.UUID  `json:"bill_id"`
	Lines        []SalesLine `json:"lines,omitempty"`
}

func (in *OrderInput) normalize() (d time.Time, exp *time.Time, err error) {
	in.Memo = strings.TrimSpace(in.Memo)
	d, err = parseDate(in.Date)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 || len(in.Memo) > 500 || in.SupplierID == uuid.Nil {
		return d, nil, ErrInvalid
	}
	if in.ExpectedDate != "" {
		v, e := parseDate(in.ExpectedDate)
		if e != nil || v.Before(d) {
			return d, nil, ErrInvalid
		}
		exp = &v
	}
	return
}

func (s *Service) SaveOrder(ctx context.Context, cl auth.Claims, id *uuid.UUID, in OrderInput) (uuid.UUID, error) {
	d, exp, err := in.normalize()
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
	err = s.co.Do(ctx, cl, "purchase", action, func(tx pgx.Tx) error {
		if err := checkPurchaseRefs(ctx, tx, in.SupplierID, in.Lines); err != nil {
			return err
		}
		number := nid.String()
		if id == nil {
			var err error
			if number, err = nextNumber(ctx, tx, cl.Company, "purchase_order", d.Year()); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, `INSERT INTO purchase_orders (id, company_id, number, supplier_id, order_date, expected_date, with_tax, memo, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
				nid, cl.Company, number, in.SupplierID, d, exp, in.WithTax, in.Memo, cl.Account); err != nil {
				return err
			}
		} else {
			var status string
			if err := tx.QueryRow(ctx, `SELECT status FROM purchase_orders WHERE id=$1 FOR UPDATE`, nid).Scan(&status); errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			} else if err != nil {
				return err
			}
			if status == "completed" || status == "cancelled" {
				return ErrOrderLocked
			}
			if _, err := tx.Exec(ctx, `UPDATE purchase_orders SET supplier_id=$2, order_date=$3, expected_date=$4, with_tax=$5, memo=$6 WHERE id=$1`,
				nid, in.SupplierID, d, exp, in.WithTax, in.Memo); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM purchase_lines WHERE order_id=$1`, nid); err != nil {
				return err
			}
		}
		if err := savePurchaseLines(ctx, tx, cl.Company, &nid, nil, lines); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "purchase_order."+action, "purchase_order", number, map[string]any{"id": nid, "lines": len(lines)})
	})
	return nid, err
}

// SetOrderStatus: draft → dikirim → diterima sebagian → selesai, atau batal. Pesanan yang sudah jadi tagihan/dibatalkan terkunci.
func (s *Service) SetOrderStatus(ctx context.Context, cl auth.Claims, id uuid.UUID, status string) error {
	switch status {
	case "draft", "sent", "partial", "completed", "cancelled":
	default:
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "purchase", "edit", func(tx pgx.Tx) error {
		var cur string
		var billed bool
		if err := tx.QueryRow(ctx, `SELECT status, EXISTS (SELECT 1 FROM purchase_bills WHERE order_id=o.id) FROM purchase_orders o WHERE id=$1 FOR UPDATE`, id).Scan(&cur, &billed); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if billed || cur == "cancelled" {
			return ErrOrderLocked
		}
		if _, err := tx.Exec(ctx, `UPDATE purchase_orders SET status=$2 WHERE id=$1`, id, status); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "purchase_order.status", "purchase_order", id.String(), map[string]any{"status": status})
	})
}

const orderSelect = `SELECT o.id, o.number, o.supplier_id, p.name, to_char(o.order_date,'YYYY-MM-DD'), to_char(o.expected_date,'YYYY-MM-DD'), o.status, o.with_tax, o.memo,
	(COALESCE((SELECT sum(net) FROM purchase_lines WHERE order_id=o.id),0)*100)::bigint, (SELECT b.id FROM purchase_bills b WHERE b.order_id=o.id)
	FROM purchase_orders o JOIN partners p ON p.id = o.supplier_id`

func scanOrder(r pgx.Row) (o Order, err error) {
	err = r.Scan(&o.ID, &o.Number, &o.SupplierID, &o.SupplierName, &o.Date, &o.ExpectedDate, &o.Status, &o.WithTax, &o.Memo, &o.Net, &o.BillID)
	return
}

func (s *Service) Orders(ctx context.Context, cl auth.Claims, pg *Page) (out []Order, err error) {
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, orderSelect+` WHERE true`,
			"o.order_date, o.number, o.id", "o.number, p.name, o.memo", true, nil, func(r pgx.CollectableRow) (Order, error) { return scanOrder(r) },
			func(v Order) (string, string, uuid.UUID) { return v.Date, v.Number, v.ID })
		return err
	})
	if out == nil {
		out = []Order{}
	}
	return
}

func (s *Service) Order(ctx context.Context, cl auth.Claims, id uuid.UUID) (o Order, err error) {
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		var e error
		if o, e = scanOrder(tx.QueryRow(ctx, orderSelect+` WHERE o.id=$1`, id)); errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		} else if e != nil {
			return e
		}
		o.Lines, e = loadPurchaseLines(ctx, tx, "order_id", id)
		return e
	})
	return
}

// ---- Tagihan & nota debit ----

type BillInput struct {
	SupplierID    uuid.UUID     `json:"supplier_id"`
	SupplierRef   string        `json:"supplier_ref"`
	Date          string        `json:"date"`
	DueDate       string        `json:"due_date"` // kosong = tanggal + termin bawaan
	WithTax       bool          `json:"with_tax"`
	NonCreditable bool          `json:"non_creditable"` // PPN masukan tak dapat dikreditkan: menjadi bagian beban
	Memo          string        `json:"memo"`
	RefBillID     *uuid.UUID    `json:"ref_bill_id"`  // nota debit: tagihan asal
	WarehouseID   *uuid.UUID    `json:"warehouse_id"` // wajib bila ada barang bertanda stok
	Currency      string        `json:"currency"`     // kosong = IDR
	FXRate        string        `json:"fx_rate"`      // kosong = kurs tabel; terisi = kurs manual per dokumen
	FXNote        string        `json:"fx_note"`
	Lines         []SalesLineIn `json:"lines"`
	Dims
}

type Bill struct {
	ID            uuid.UUID    `json:"id"`
	Kind          string       `json:"kind"`
	Number        string       `json:"number"`
	SupplierRef   string       `json:"supplier_ref"`
	SupplierID    uuid.UUID    `json:"supplier_id"`
	SupplierName  string       `json:"supplier_name"`
	Date          string       `json:"date"`
	DueDate       string       `json:"due_date"`
	RefBillID     *uuid.UUID   `json:"ref_bill_id"`
	Memo          string       `json:"memo"`
	Net           Money        `json:"net"`
	Tax           Money        `json:"tax"`
	Total         Money        `json:"total"`
	Outstanding   Money        `json:"outstanding"` // tagihan: sisa hutang; nota debit: 0
	Currency      string       `json:"currency"`
	FXRate        string       `json:"fx_rate"`
	FXNote        string       `json:"fx_note"`
	TotalForeign  Money        `json:"total_foreign"`
	TaxCreditable bool         `json:"tax_creditable"`
	TaxSnapshot   *TaxSnapshot `json:"tax_snapshot"`
	Lines         []SalesLine  `json:"lines,omitempty"`
}

// pOutstandingSQL: total − alokasi − nota debit atas tagihan i (s.d. tanggal $1 bila diberikan), dalam sen.
const pOutstandingSQL = `(i.total*100)::bigint
	- (COALESCE((SELECT sum(a.amount) FROM purchase_allocations a WHERE a.bill_id = i.id AND ($1::date IS NULL OR a.alloc_date <= $1)),0)*100)::bigint
	- (COALESCE((SELECT sum(c.total) FROM purchase_bills c WHERE c.ref_bill_id = i.id AND ($1::date IS NULL OR c.doc_date <= $1)),0)*100)::bigint`

// lockBill mengunci tagihan (kind=bill, pemasok sama) dan mengembalikan sisa hutang + status kreditabel PPN-nya.
func lockBill(ctx context.Context, tx pgx.Tx, id, supplier uuid.UUID) (out Money, creditable bool, err error) {
	var sup uuid.UUID
	if err = tx.QueryRow(ctx, `SELECT supplier_id, tax_creditable FROM purchase_bills WHERE id=$1 AND kind='bill' FOR UPDATE`, id).Scan(&sup, &creditable); errors.Is(err, pgx.ErrNoRows) {
		return 0, false, ErrInvalid
	} else if err != nil {
		return
	}
	if sup != supplier {
		return 0, false, ErrInvalid
	}
	err = tx.QueryRow(ctx, `SELECT `+pOutstandingSQL+` FROM purchase_bills i WHERE i.id=$2`, nil, id).Scan(&out)
	return
}

var billDoc = map[string]string{"bill": "purchase_invoice", "debit_note": "purchase_debit_note"}
var billMemo = map[string]string{"bill": "Tagihan pembelian ", "debit_note": "Nota debit "}

func (s *Service) createBill(ctx context.Context, cl auth.Claims, kind string, in BillInput, order *uuid.UUID) (id uuid.UUID, err error) {
	in.Memo, in.SupplierRef = strings.TrimSpace(in.Memo), strings.TrimSpace(in.SupplierRef)
	d, err := parseDate(in.Date)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 || len(in.Memo) > 500 || len(in.SupplierRef) > 100 || in.SupplierID == uuid.Nil || (kind == "debit_note") != (in.RefBillID != nil) {
		return uuid.Nil, ErrInvalid
	}
	lines, net, err := calcLines(in.Lines)
	if err != nil {
		return uuid.Nil, err
	}
	id = uuid.New()
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		if err := checkPurchaseRefs(ctx, tx, in.SupplierID, in.Lines); err != nil {
			return err
		}
		st, err := loadPSettings(ctx, tx)
		if err != nil {
			return err
		}
		// Nota debit mewarisi mata uang & kurs tagihan asal.
		var dfx docFX
		if kind == "debit_note" {
			if dfx, err = refDocFX(ctx, tx, "purchase_bills", "ref_bill_id", *in.RefBillID, docFX{Currency: in.Currency}); err != nil {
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
			if l.ConsignorID != nil {
				return ErrInvalid // stok titipan hanya dijual, tidak dibeli
			}
		}
		if len(stock) > 0 {
			if in.WarehouseID == nil {
				return ErrWarehouseRequired
			}
			if err := checkWarehouse(ctx, tx, *in.WarehouseID); err != nil {
				return err
			}
			if err := checkDims(ctx, tx, in.Dims); err != nil {
				return err
			}
		}
		due := d.AddDate(0, 0, st.TermDays)
		if in.DueDate != "" {
			if due, err = parseDate(in.DueDate); err != nil || due.Before(d) {
				return ErrInvalid
			}
		}
		// Nota debit mewarisi kreditabel PPN dari tagihan asal.
		creditable := !in.NonCreditable
		var refOut Money
		if kind == "debit_note" {
			if refOut, creditable, err = lockBill(ctx, tx, *in.RefBillID, in.SupplierID); err != nil {
				return err
			}
		}
		// PPN masukan: hanya perusahaan ber-NPWP & PKP; salinan tarif/kode/versi aturan disimpan di dokumen.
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
			snap = &TaxSnapshot{}
			var codeCreditable bool
			if err := tx.QueryRow(ctx, `SELECT code, rate::text, base_num, base_den, rule_id::text, to_char(valid_from,'YYYY-MM-DD'), verification, creditable FROM tax_codes
				WHERE kind='ppn' AND code='PPN_STD' AND valid_from <= $1 AND (valid_to IS NULL OR valid_to >= $1) ORDER BY valid_from DESC LIMIT 1`, d).
				Scan(&snap.Code, &snap.Rate, &snap.BaseNum, &snap.BaseDen, &snap.RuleID, &snap.ValidFrom, &snap.Verification, &codeCreditable); errors.Is(err, pgx.ErrNoRows) {
				return ErrNoTaxCode
			} else if err != nil {
				return err
			}
			if kind == "bill" {
				creditable = creditable && codeCreditable
			}
			if creditable && st.Tax == nil {
				return ErrPurchaseSettings
			}
			tax = muldiv(int64(snap.BaseDen)*1_000_000, int64(net), int64(snap.BaseNum), parseRate(snap.Rate))
		} else {
			creditable = false
		}
		total := net + tax
		totalForeign, err := foreignOf(total, dfx.Rate)
		if err != nil {
			return err
		}
		if kind == "debit_note" && total > refOut {
			return ErrOverAllocated
		}
		number, err := nextNumber(ctx, tx, cl.Company, billDoc[kind], d.Year())
		if err != nil {
			return err
		}
		// Tagihan: Dr Persediaan (barang bertanda stok) / Dr Beban (sisanya, +PPN bila tak kreditabel), Dr PPN masukan / Cr Hutang.
		// Nota debit: kebalikannya; barang stok keluar pada biaya asal, selisih terhadap harga retur masuk ke akun beban.
		var inv acctSum
		var stockVal Money
		// PPN masukan tak kreditabel pada tagihan ikut menjadi biaya perolehan barang stok (dibagi menurut nilai baris; baris terakhir menyerap sisa).
		sorder := stockLineOrder(in.Lines, stock)
		var stockNet, capTax, cumNet, cumTax Money
		if kind == "bill" && !creditable && tax > 0 {
			for _, i := range sorder {
				stockNet += lines[i].Net
			}
			if stockNet > 0 {
				capTax = muldiv(int64(net), int64(tax), int64(stockNet))
			}
		}
		for _, i := range sorder {
			l := lines[i]
			q, err := stock[*l.ItemID].q4(l.SalesLineIn)
			if err != nil {
				return err
			}
			exp, err := optDate(l.Expiry)
			if err != nil {
				return err
			}
			share := Money(0)
			if capTax > 0 {
				cumNet += l.Net
				c := muldiv(int64(stockNet), int64(capTax), int64(cumNet))
				share, cumTax = c-cumTax, c
			}
			m := moveIn{Item: *l.ItemID, Warehouse: *in.WarehouseID, Date: d, Kind: "purchase", Q4: q, Value: l.Net + share, SrcType: kind, SrcID: id, Dims: in.Dims, Batch: l.BatchNo, Expiry: exp}
			v := l.Net + share
			if kind == "debit_note" {
				if v, err = returnValue(ctx, tx, *l.ItemID, q, nil, "debit_note", "purchase_bills", "ref_bill_id", *in.RefBillID); err != nil {
					return err
				}
				m.Kind, m.Q4, m.Value, m.Fixed = "purchase_return", -q, v, true
				if v, err = applyMove(ctx, tx, cl, m); err != nil {
					return err
				}
			} else if _, err = applyMove(ctx, tx, cl, m); err != nil {
				return err
			}
			inv.add(stock[*l.ItemID].Inv, v)
			stockVal += v
		}
		expAmt := net - stockVal
		if kind == "debit_note" {
			expAmt = stockVal - net // dikredit bila beban semula lebih besar dari biaya persediaan
		}
		if !creditable {
			if kind == "bill" {
				expAmt += tax
			} else {
				expAmt -= tax
			}
		}
		var jl []Line
		for _, a := range inv.ids {
			x := inv.m[a]
			if kind == "debit_note" {
				x = -x
			}
			if ln, ok := signedLine(a, x); ok {
				jl = append(jl, ln)
			}
		}
		if ln, ok := signedLine(*st.Expense, expAmt); ok {
			jl = append(jl, ln)
		}
		ap := Line{AccountID: *st.AP, Credit: total}
		if kind == "debit_note" {
			ap = Line{AccountID: *st.AP, Debit: total}
		}
		jl = append(jl, ap)
		if creditable && tax > 0 {
			ppn := Line{AccountID: *st.Tax, Debit: tax}
			if kind == "debit_note" {
				ppn = Line{AccountID: *st.Tax, Credit: tax}
			}
			jl = append(jl, ppn)
		}
		jid, err := postAuto(ctx, tx, cl, d, billMemo[kind]+number, jl)
		if err != nil {
			return err
		}
		var code, verif, rate, rule, from *string
		var bn, bd *int
		if snap != nil {
			code, verif, rate, rule, from, bn, bd = &snap.Code, &snap.Verification, &snap.Rate, snap.RuleID, &snap.ValidFrom, &snap.BaseNum, &snap.BaseDen
		}
		if _, err := tx.Exec(ctx, `INSERT INTO purchase_bills (id, company_id, kind, number, supplier_ref, supplier_id, doc_date, due_date, ref_bill_id, order_id, memo, net, tax, total,
			tax_creditable, tax_code, tax_rate, tax_base_num, tax_base_den, tax_rule_id, tax_valid_from, tax_verification, journal_id, created_by,
			currency, fx_rate, fx_note, total_foreign)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::bigint/100.0,$13::bigint/100.0,$14::bigint/100.0,$15,$16,$17::numeric,$18,$19,$20::uuid,$21::date,$22,$23,$24,
			$25,$26::numeric,$27,$28::bigint/100.0)`,
			id, cl.Company, kind, number, in.SupplierRef, in.SupplierID, d, due, in.RefBillID, order, in.Memo, int64(net), int64(tax), int64(total),
			creditable && tax > 0, code, rate, bn, bd, rule, from, verif, jid, cl.Account,
			dfx.Currency, dfx.Rate, dfx.Note, int64(totalForeign)); err != nil {
			return err
		}
		if err := savePurchaseLines(ctx, tx, cl.Company, nil, &id, lines); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "purchase_"+kind+".create", "purchase_bill", number,
			map[string]any{"id": id, "total": total.String(), "tax": tax.String(), "currency": dfx.Currency, "fx_rate": dfx.Rate})
	})
	return
}

func (s *Service) CreateBill(ctx context.Context, cl auth.Claims, in BillInput) (uuid.UUID, error) {
	in.RefBillID = nil
	return s.createBill(ctx, cl, "bill", in, nil)
}

func (s *Service) CreateDebitNote(ctx context.Context, cl auth.Claims, in BillInput) (uuid.UUID, error) {
	return s.createBill(ctx, cl, "debit_note", in, nil)
}

// OrderToBill membuat tagihan dari PO dan menandainya 'completed' (indeks unik order_id mencegah tagihan ganda).
func (s *Service) OrderToBill(ctx context.Context, cl auth.Claims, orderID uuid.UUID, date, supplierRef string, nonCreditable bool, warehouse *uuid.UUID) (uuid.UUID, error) {
	o, err := s.Order(ctx, cl, orderID)
	if err != nil {
		return uuid.Nil, err
	}
	if o.Status == "completed" || o.Status == "cancelled" || o.BillID != nil {
		return uuid.Nil, ErrOrderLocked
	}
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	in := BillInput{SupplierID: o.SupplierID, SupplierRef: supplierRef, Date: date, WithTax: o.WithTax, NonCreditable: nonCreditable, Memo: o.Memo, WarehouseID: warehouse}
	for _, l := range o.Lines {
		in.Lines = append(in.Lines, l.SalesLineIn)
	}
	id, err := s.createBill(ctx, cl, "bill", in, &orderID)
	if err != nil {
		if company.IsUniqueViolation(err) {
			return uuid.Nil, ErrOrderLocked
		}
		return uuid.Nil, err
	}
	err = s.co.Do(ctx, cl, "purchase", "edit", func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, `UPDATE purchase_orders SET status='completed' WHERE id=$1`, orderID); e != nil {
			return e
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "purchase_order.status", "purchase_order", orderID.String(), map[string]any{"status": "completed", "bill": id})
	})
	return id, err
}

const billSelect = `SELECT i.id, i.kind, i.number, i.supplier_ref, i.supplier_id, p.name, to_char(i.doc_date,'YYYY-MM-DD'), to_char(i.due_date,'YYYY-MM-DD'), i.ref_bill_id, i.memo,
	(i.net*100)::bigint, (i.tax*100)::bigint, (i.total*100)::bigint,
	CASE WHEN i.kind = 'bill' THEN ` + pOutstandingSQL + ` ELSE 0 END, i.currency, i.fx_rate::text, i.fx_note, (i.total_foreign*100)::bigint, i.tax_creditable,
	i.tax_code, i.tax_rate::text, i.tax_base_num, i.tax_base_den, i.tax_rule_id::text, to_char(i.tax_valid_from,'YYYY-MM-DD'), i.tax_verification
	FROM purchase_bills i JOIN partners p ON p.id = i.supplier_id`

func scanBill(r pgx.Row) (v Bill, err error) {
	var code, rate, rule, from, verif *string
	var bn, bd *int
	if err = r.Scan(&v.ID, &v.Kind, &v.Number, &v.SupplierRef, &v.SupplierID, &v.SupplierName, &v.Date, &v.DueDate, &v.RefBillID, &v.Memo, &v.Net, &v.Tax, &v.Total, &v.Outstanding,
		&v.Currency, &v.FXRate, &v.FXNote, &v.TotalForeign, &v.TaxCreditable,
		&code, &rate, &bn, &bd, &rule, &from, &verif); err != nil {
		return
	}
	if code != nil {
		v.TaxSnapshot = &TaxSnapshot{Code: *code, Rate: *rate, BaseNum: *bn, BaseDen: *bd, RuleID: rule, ValidFrom: *from, Verification: *verif}
	}
	return
}

// Lihat invoiceOnly; untaxed = tagihan ber-PPN yang belum dicatat sebagai pajak masukan.
var billOnly = map[string]string{
	"":        "",
	"open":    " AND i.kind = 'bill' AND " + pOutstandingSQL + " > 0",
	"untaxed": " AND i.kind = 'bill' AND i.tax > 0 AND NOT EXISTS (SELECT 1 FROM tax_in_invoices x WHERE x.purchase_bill_id = i.id)",
}

func (s *Service) Bills(ctx context.Context, cl auth.Claims, kind string, supplier *uuid.UUID, only string, pg *Page) (out []Bill, err error) {
	if kind != "" && kind != "bill" && kind != "debit_note" {
		return nil, ErrInvalid
	}
	cond, ok := billOnly[only]
	if !ok {
		return nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, billSelect+` WHERE ($2 = '' OR i.kind = $2) AND ($3::uuid IS NULL OR i.supplier_id = $3)`+cond,
			"i.doc_date, i.number, i.id", "i.number, i.supplier_ref, p.name, i.memo", true, []any{nil, kind, supplier}, func(r pgx.CollectableRow) (Bill, error) { return scanBill(r) },
			func(v Bill) (string, string, uuid.UUID) { return v.Date, v.Number, v.ID })
		return err
	})
	if out == nil {
		out = []Bill{}
	}
	return
}

func (s *Service) Bill(ctx context.Context, cl auth.Claims, id uuid.UUID) (v Bill, err error) {
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		var e error
		if v, e = scanBill(tx.QueryRow(ctx, billSelect+` WHERE i.id=$2`, nil, id)); errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		} else if e != nil {
			return e
		}
		v.Lines, e = loadPurchaseLines(ctx, tx, "bill_id", id)
		return e
	})
	return
}

// ---- Pembayaran ----

type PaymentInput struct {
	Kind             string       `json:"kind"` // payment | no_bill
	Date             string       `json:"date"`
	SupplierID       *uuid.UUID   `json:"supplier_id"`
	CashAccountID    uuid.UUID    `json:"cash_account_id"`
	CounterAccountID *uuid.UUID   `json:"counter_account_id"` // no_bill: akun lawan (mis. beban)
	Amount           Money        `json:"amount"`             // IDR; untuk valas dihitung dari AmountForeign × kurs
	AmountForeign    Money        `json:"amount_foreign"`
	Currency         string       `json:"currency"`
	FXRate           string       `json:"fx_rate"`
	FXNote           string       `json:"fx_note"`
	Memo             string       `json:"memo"`
	PPHCode          string       `json:"pph_code"`       // PPh 23/4(2) dipotong saat bayar jasa (IDR saja)
	PPHBase          Money        `json:"pph_base"`       // DPP pemotongan (IDR)
	PPHAccountID     *uuid.UUID   `json:"pph_account_id"` // kosong = akun utang PPh dari pengaturan pembelian
	Allocations      []AllocInput `json:"allocations"`    // payment: sisa yang tidak dialokasikan menjadi uang muka pemasok
}

type Payment struct {
	ID            uuid.UUID  `json:"id"`
	Kind          string     `json:"kind"`
	Number        string     `json:"number"`
	SupplierID    *uuid.UUID `json:"supplier_id"`
	SupplierName  *string    `json:"supplier_name"`
	Date          string     `json:"date"`
	Amount        Money      `json:"amount"`
	Memo          string     `json:"memo"`
	Unapplied     Money      `json:"unapplied"` // uang muka yang belum dialokasikan
	Currency      string     `json:"currency"`
	FXRate        string     `json:"fx_rate"`
	AmountForeign Money      `json:"amount_foreign"`
	PPHCode       *string    `json:"pph_code"`
	PPHBase       Money      `json:"pph_base"`
	PPHAmount     Money      `json:"pph_amount"`
}

// pphRateFor mengambil tarif PPh 23/4(2) yang berlaku pada tanggal pembayaran.
// Hasil: teks tarif (mis. "2.0000") dan tarif × 10000.
func pphRateFor(ctx context.Context, tx pgx.Tx, code string, d time.Time) (text string, scaled int64, err error) {
	err = tx.QueryRow(ctx, `SELECT rate::text, (rate*10000)::bigint FROM tax_codes
		WHERE code=$1 AND kind IN ('pph23','pph4_2') AND valid_from <= $2 AND (valid_to IS NULL OR valid_to >= $2)
		ORDER BY valid_from DESC LIMIT 1`, code, d).Scan(&text, &scaled)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrInvalid
	}
	return
}

func (s *Service) CreatePayment(ctx context.Context, cl auth.Claims, in PaymentInput) (id uuid.UUID, err error) {
	in.Memo = strings.TrimSpace(in.Memo)
	d, err := parseDate(in.Date)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 || len(in.Memo) > 500 || in.Amount > Money(maxMoney)/2 || in.AmountForeign > Money(maxMoney)/2 || len(in.Allocations) > maxSalesLines {
		return uuid.Nil, ErrInvalid
	}
	switch in.Kind {
	case "payment":
		if in.SupplierID == nil || in.CounterAccountID != nil {
			return uuid.Nil, ErrInvalid
		}
	case "no_bill":
		if in.CounterAccountID == nil || len(in.Allocations) > 0 {
			return uuid.Nil, ErrInvalid
		}
	default:
		return uuid.Nil, ErrInvalid
	}
	id = uuid.New()
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		if err := cashAccountOK(ctx, tx, in.CashAccountID); err != nil {
			return err
		}
		dfx, err := resolveDocFX(ctx, tx, cl.Company, in.Currency, in.Date, in.FXRate, in.FXNote)
		if err != nil {
			return err
		}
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
		// PPh dipotong dari pembayaran jasa: kas keluar = pembayaran − PPh, sisanya utang PPh.
		pphCode := strings.ToUpper(strings.TrimSpace(in.PPHCode))
		var pph Money
		var pphRate string
		if pphCode != "" || in.PPHBase > 0 {
			if pphCode == "" || in.PPHBase <= 0 || in.Kind != "payment" || dfx.Currency != "IDR" {
				return ErrInvalid
			}
			rateText, scaled, err := pphRateFor(ctx, tx, pphCode, d)
			if err != nil {
				return err
			}
			pph, pphRate = muldiv(1_000_000, int64(in.PPHBase), scaled), rateText
			if pph <= 0 || pph >= in.Amount {
				return ErrInvalid
			}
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
		var pphAcct *uuid.UUID
		jl := []Line{{AccountID: in.CashAccountID, Credit: in.Amount - pph}}
		if in.Kind == "no_bill" {
			if err := counterAccountOK(ctx, tx, *in.CounterAccountID); err != nil {
				return err
			}
			if in.SupplierID != nil {
				var ok bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM partners WHERE id=$1 AND kind='supplier')`, in.SupplierID).Scan(&ok); err != nil {
					return err
				}
				if !ok {
					return ErrInvalid
				}
			}
			jl = append(jl, Line{AccountID: *in.CounterAccountID, Debit: in.Amount})
		} else {
			st, err := loadPSettings(ctx, tx)
			if err != nil {
				return err
			}
			if err := checkPurchaseRefs(ctx, tx, *in.SupplierID, nil); err != nil {
				return err
			}
			var cashAllocated, foreignAllocated Money
			diffs := make(map[uuid.UUID]Money, len(in.Allocations))
			for i := range in.Allocations {
				a := &in.Allocations[i]
				out, cur, rate, _, err := lockBillFX(ctx, tx, a.InvoiceID, *in.SupplierID)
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
			advance, err := idrOf(in.AmountForeign-foreignAllocated, dfx.Rate)
			if err != nil || advance < 0 {
				return ErrInvalid
			}
			if allocated > 0 {
				jl = append(jl, Line{AccountID: *st.AP, Debit: allocated})
			}
			if advance > 0 {
				if st.Advance == nil {
					return ErrPurchaseSettings
				}
				jl = append(jl, Line{AccountID: *st.Advance, Debit: advance})
			}
			// Selisih kurs terealisasi: utang pada kurs tagihan vs kas pada kurs pembayaran.
			if diff := in.Amount - allocated - advance; diff != 0 {
				gain, loss, err := fxAccounts(ctx, tx)
				if err != nil {
					return err
				}
				if diff > 0 {
					jl = append(jl, Line{AccountID: *loss, Debit: diff})
				} else {
					jl = append(jl, Line{AccountID: *gain, Credit: -diff})
				}
			}
			for i := range in.Allocations {
				a := &in.Allocations[i]
				a.FXDiff = diffs[a.InvoiceID]
			}
			if pph > 0 {
				acct := st.PPH
				if in.PPHAccountID != nil {
					acct = in.PPHAccountID
				}
				if acct == nil {
					return ErrPurchaseSettings
				}
				var ok bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM gl_accounts WHERE id=$1 AND active AND NOT is_group AND class='liability')`, *acct).Scan(&ok); err != nil {
					return err
				}
				if !ok {
					return ErrAccountInvalid
				}
				pphAcct = acct
				jl = append(jl, Line{AccountID: *acct, Credit: pph})
			}
		}
		number, err := nextNumber(ctx, tx, cl.Company, "purchase_payment", d.Year())
		if err != nil {
			return err
		}
		memo := in.Memo
		if memo == "" {
			memo = "Pembayaran " + number
		}
		jid, err := postAuto(ctx, tx, cl, d, memo, jl)
		if err != nil {
			return err
		}
		var pphCodeVal, pphRateVal *string
		if pph > 0 {
			pphCodeVal, pphRateVal = &pphCode, &pphRate
		}
		if _, err := tx.Exec(ctx, `INSERT INTO purchase_payments (id, company_id, kind, number, supplier_id, pay_date, cash_account_id, counter_account_id, amount, memo, journal_id, created_by,
			currency, fx_rate, fx_note, amount_foreign, pph_code, pph_rate, pph_base, pph_amount, pph_account_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::bigint/100.0,$10,$11,$12,$13,$14::numeric,$15,$16::bigint/100.0,$17,$18::numeric,$19::bigint/100.0,$20::bigint/100.0,$21)`,
			id, cl.Company, in.Kind, number, in.SupplierID, d, in.CashAccountID, in.CounterAccountID, int64(in.Amount), in.Memo, jid, cl.Account,
			dfx.Currency, dfx.Rate, dfx.Note, int64(in.AmountForeign), pphCodeVal, pphRateVal, int64(in.PPHBase), int64(pph), pphAcct); err != nil {
			return err
		}
		for _, a := range in.Allocations {
			if _, err := tx.Exec(ctx, `INSERT INTO purchase_allocations (company_id, payment_id, bill_id, amount, alloc_date, amount_foreign, fx_diff) VALUES ($1,$2,$3,$4::bigint/100.0,$5,$6::bigint/100.0,$7::bigint/100.0)`,
				cl.Company, id, a.InvoiceID, int64(a.Amount), d, int64(a.AmountForeign), int64(a.FXDiff)); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "purchase_payment.create", "purchase_payment", number, map[string]any{"id": id, "amount": in.Amount.String(), "allocated": allocated.String(), "pph": pph.String()})
	})
	return
}

// ApplyPurchaseAdvance mengalokasikan uang muka pemasok ke tagihan: Dr Hutang / Cr Uang muka dibayar.
func (s *Service) ApplyPurchaseAdvance(ctx context.Context, cl auth.Claims, paymentID, billID uuid.UUID, amount Money, date string) error {
	d, err := parseDate(date)
	if err != nil || amount <= 0 || d.Year() < 2000 || d.Year() > 2100 {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		st, err := loadPSettings(ctx, tx)
		if err != nil {
			return err
		}
		if st.Advance == nil {
			return ErrPurchaseSettings
		}
		var sup *uuid.UUID
		var cur, payRate string
		var unapplied, unappliedForeign Money
		if err := tx.QueryRow(ctx, `SELECT r.supplier_id, r.currency, r.fx_rate::text,
			(r.amount*100)::bigint - (COALESCE((SELECT sum(amount) FROM purchase_allocations WHERE payment_id=r.id),0)*100)::bigint,
			(r.amount_foreign*100)::bigint - (COALESCE((SELECT sum(amount_foreign) FROM purchase_allocations WHERE payment_id=r.id),0)*100)::bigint
			FROM purchase_payments r WHERE r.id=$1 AND r.kind='payment' FOR UPDATE`, paymentID).Scan(&sup, &cur, &payRate, &unapplied, &unappliedForeign); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		out, billCur, billRate, _, err := lockBillFX(ctx, tx, billID, *sup)
		if err != nil {
			return err
		}
		if billCur != cur {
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
			if relief, err = idrOf(foreign, billRate); err != nil {
				return err
			}
		}
		if relief > out {
			return ErrOverAllocated
		}
		jl := []Line{{AccountID: *st.AP, Debit: relief}, {AccountID: *st.Advance, Credit: amount}}
		diff := amount - relief
		if diff != 0 {
			gain, loss, err := fxAccounts(ctx, tx)
			if err != nil {
				return err
			}
			if diff > 0 {
				jl = append(jl, Line{AccountID: *loss, Debit: diff})
			} else {
				jl = append(jl, Line{AccountID: *gain, Credit: -diff})
			}
		}
		jid, err := postAuto(ctx, tx, cl, d, "Alokasi uang muka pembelian", jl)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO purchase_allocations (company_id, payment_id, bill_id, amount, alloc_date, amount_foreign, fx_diff, journal_id) VALUES ($1,$2,$3,$4::bigint/100.0,$5,$6::bigint/100.0,$7::bigint/100.0,$8)`,
			cl.Company, paymentID, billID, int64(relief), d, int64(foreign), int64(diff), jid); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "purchase_payment.apply", "purchase_payment", paymentID.String(), map[string]any{"bill": billID, "amount": amount.String()})
	})
}

func (s *Service) Payments(ctx context.Context, cl auth.Claims, pg *Page) (out []Payment, err error) {
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, `SELECT r.id, r.kind, r.number, r.supplier_id, p.name, to_char(r.pay_date,'YYYY-MM-DD'), (r.amount*100)::bigint, r.memo,
			CASE WHEN r.kind = 'payment' THEN (r.amount*100)::bigint - (COALESCE((SELECT sum(amount) FROM purchase_allocations WHERE payment_id=r.id),0)*100)::bigint ELSE 0 END,
			r.currency, r.fx_rate::text, (r.amount_foreign*100)::bigint, r.pph_code, (COALESCE(r.pph_base,0)*100)::bigint, (r.pph_amount*100)::bigint
			FROM purchase_payments r LEFT JOIN partners p ON p.id = r.supplier_id WHERE true`,
			"r.pay_date, r.number, r.id", "r.number, p.name, r.memo", true, nil, pgx.RowToStructByPos[Payment],
			func(v Payment) (string, string, uuid.UUID) { return v.Date, v.Number, v.ID })
		return err
	})
	if out == nil {
		out = []Payment{}
	}
	return
}

// ---- Biaya langsung (tanpa tagihan) ----

type ExpenseInput struct {
	Date             string     `json:"date"`
	SupplierID       *uuid.UUID `json:"supplier_id"`
	ExpenseAccountID uuid.UUID  `json:"expense_account_id"`
	CashAccountID    uuid.UUID  `json:"cash_account_id"`
	Amount           Money      `json:"amount"`
	Memo             string     `json:"memo"`
}

type Expense struct {
	ID           uuid.UUID `json:"id"`
	Number       string    `json:"number"`
	SupplierName *string   `json:"supplier_name"`
	Date         string    `json:"date"`
	AccountName  string    `json:"account_name"`
	Amount       Money     `json:"amount"`
	Memo         string    `json:"memo"`
}

func (s *Service) CreateExpense(ctx context.Context, cl auth.Claims, in ExpenseInput) (id uuid.UUID, err error) {
	in.Memo = strings.TrimSpace(in.Memo)
	d, err := parseDate(in.Date)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 || len(in.Memo) > 500 || in.Amount <= 0 || in.Amount > Money(maxMoney)/2 {
		return uuid.Nil, ErrInvalid
	}
	id = uuid.New()
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		if err := cashAccountOK(ctx, tx, in.CashAccountID); err != nil {
			return err
		}
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM gl_accounts WHERE id=$1 AND active AND NOT is_group AND class IN ('expense','cogs','other_expense'))`, in.ExpenseAccountID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ErrAccountInvalid
		}
		if in.SupplierID != nil {
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM partners WHERE id=$1 AND kind='supplier')`, in.SupplierID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrInvalid
			}
		}
		number, err := nextNumber(ctx, tx, cl.Company, "purchase_expense", d.Year())
		if err != nil {
			return err
		}
		memo := in.Memo
		if memo == "" {
			memo = "Biaya " + number
		}
		jid, err := postAuto(ctx, tx, cl, d, memo, []Line{{AccountID: in.ExpenseAccountID, Debit: in.Amount}, {AccountID: in.CashAccountID, Credit: in.Amount}})
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO purchase_expenses (id, company_id, number, supplier_id, exp_date, expense_account_id, cash_account_id, amount, memo, journal_id, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8::bigint/100.0,$9,$10,$11)`,
			id, cl.Company, number, in.SupplierID, d, in.ExpenseAccountID, in.CashAccountID, int64(in.Amount), in.Memo, jid, cl.Account); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "purchase_expense.create", "purchase_expense", number, map[string]any{"id": id, "amount": in.Amount.String()})
	})
	return
}

func (s *Service) Expenses(ctx context.Context, cl auth.Claims, pg *Page) (out []Expense, err error) {
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, `SELECT e.id, e.number, p.name, to_char(e.exp_date,'YYYY-MM-DD'), a.code || ' ' || a.name, (e.amount*100)::bigint, e.memo
			FROM purchase_expenses e JOIN gl_accounts a ON a.id = e.expense_account_id LEFT JOIN partners p ON p.id = e.supplier_id WHERE true`,
			"e.exp_date, e.number, e.id", "e.number, p.name, a.code, a.name, e.memo", true, nil, pgx.RowToStructByPos[Expense],
			func(v Expense) (string, string, uuid.UUID) { return v.Date, v.Number, v.ID })
		return err
	})
	if out == nil {
		out = []Expense{}
	}
	return
}

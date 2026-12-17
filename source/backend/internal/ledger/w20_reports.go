package ledger

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
)

// W20: rekonsiliasi buku pembantu (piutang, hutang, persediaan) dengan buku besar,
// dan rekap PPN keluaran/masukan pada satu rentang tanggal. Keduanya hanya membaca.

type ReconRow struct {
	Key  string `json:"key"`  // ar | ap | inventory
	Code string `json:"code"` // kode akun buku besar
	Name string `json:"name"` // nama akun buku besar
	GL   Money  `json:"gl"`   // saldo buku besar (debit − kredit)
	Sub  Money  `json:"sub"`  // saldo buku pembantu
	Diff Money  `json:"diff"` // GL − Sub
}

type SubledgerRecon struct {
	AsOf      string     `json:"as_of"`
	Rows      []ReconRow `json:"rows"`
	Different int        `json:"different"` // jumlah baris dengan selisih ≠ 0
}

// glSum: Σ(debit − kredit) akun pada jurnal posted sampai `to`.
func glSum(ctx context.Context, tx pgx.Tx, account uuid.UUID, to time.Time) (Money, error) {
	var v Money
	err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(((l.debit - l.credit)*100)::bigint), 0)::bigint
		FROM journal_lines l JOIN journals j ON j.id = l.journal_id
		WHERE l.account_id = $1 AND j.status = 'posted' AND j.journal_date <= $2`, account, to).Scan(&v)
	return v, err
}

// taxBook: pajak yang timbul menurut buku besar pada rentang tanggal, pada sisi normal akunnya.
// Setoran dan kompensasi PPN tidak dihitung, karena menutup pajak yang sudah timbul (biasanya masa lalu).
// Jurnal dianggap setoran bila bukan jurnal dokumen, mengurangi akun pajak, dan lawannya akun neraca selain
// piutang/utang usaha. Yang tetap dihitung: lawan beban/pendapatan atau piutang/utang usaha (koreksi), dan
// jurnal yang ikut membatalkan pendapatan/beban (retur tunai). Jurnal pembalik mengikuti jurnal asalnya.
// shortcut: pembalik dari jurnal pembalik dinilai dari pembalik pertama, sampai kasus itu dipakai.
func taxBook(ctx context.Context, tx pgx.Tx, account uuid.UUID, creditNormal bool, from, to time.Time) (Money, error) {
	sign := 1
	if creditNormal {
		sign = -1
	}
	var v Money
	err := tx.QueryRow(ctx, `SELECT COALESCE(SUM((l.debit - l.credit)*100*$4::int), 0)::bigint
		FROM journal_lines l JOIN journals j ON j.id = l.journal_id
		CROSS JOIN LATERAL (SELECT COALESCE(j.reverses_id, j.id) AS id) o
		WHERE l.account_id = $1 AND j.status = 'posted' AND j.journal_date BETWEEN $2 AND $3
		AND NOT (
			(SELECT SUM(x.debit - x.credit)*$4::int FROM journal_lines x WHERE x.journal_id = o.id AND x.account_id = $1) < 0
			AND NOT EXISTS (SELECT 1 FROM sales_invoices WHERE journal_id = o.id)
			AND NOT EXISTS (SELECT 1 FROM purchase_bills WHERE journal_id = o.id)
			AND NOT EXISTS (SELECT 1 FROM purchase_payments WHERE journal_id = o.id)
			AND EXISTS (SELECT 1 FROM journal_lines x JOIN gl_accounts a ON a.id = x.account_id
				WHERE x.journal_id = o.id AND x.account_id <> $1 AND (x.debit - x.credit)*$4::int > 0
				AND a.class IN ('asset','liability','equity')
				AND NOT EXISTS (SELECT 1 FROM sales_settings WHERE ar_account_id = a.id)
				AND NOT EXISTS (SELECT 1 FROM purchase_settings WHERE ap_account_id = a.id))
			AND NOT EXISTS (SELECT 1 FROM journal_lines x JOIN gl_accounts a ON a.id = x.account_id
				WHERE x.journal_id = o.id AND (x.debit - x.credit)*$4::int < 0
				AND ((a.class = 'revenue' AND x.debit > 0) OR (a.class = 'expense' AND x.credit > 0)))
		)`, account, from, to, sign).Scan(&v)
	return v, err
}

func accountLabel(ctx context.Context, tx pgx.Tx, account uuid.UUID) (code, name string, err error) {
	err = tx.QueryRow(ctx, `SELECT code, name FROM gl_accounts WHERE id = $1`, account).Scan(&code, &name)
	return
}

func (s *Service) SubledgerRecon(ctx context.Context, cl auth.Claims, asOf string) (out SubledgerRecon, err error) {
	d, err := parseDate(asOf)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 {
		return out, ErrInvalid
	}
	out.AsOf, out.Rows = asOf, []ReconRow{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		// Piutang: saldo akun piutang vs sisa faktur (dikurangi alokasi & nota kredit).
		var ss SalesSettings
		switch e := tx.QueryRow(ctx, settingsSelect).Scan(&ss.AR, &ss.Revenue, &ss.Tax, &ss.Advance, &ss.TermDays); {
		case e == nil, errors.Is(e, pgx.ErrNoRows):
		default:
			return e
		}
		if ss.AR != nil {
			gl, err := glSum(ctx, tx, *ss.AR, d)
			if err != nil {
				return err
			}
			var sub Money
			if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(`+outstandingSQL+`),0)::bigint
				FROM sales_invoices i WHERE i.kind = 'invoice' AND i.doc_date <= $1`, d).Scan(&sub); err != nil {
				return err
			}
			code, name, err := accountLabel(ctx, tx, *ss.AR)
			if err != nil {
				return err
			}
			out.Rows = append(out.Rows, ReconRow{Key: "ar", Code: code, Name: name, GL: gl, Sub: sub, Diff: gl - sub})
		}

		// Hutang: saldo akun utang vs sisa tagihan (dikurangi alokasi & nota debit).
		var ps PurchaseSettings
		switch e := tx.QueryRow(ctx, pSettingsSelect).Scan(&ps.AP, &ps.Expense, &ps.Tax, &ps.Advance, &ps.Cash, &ps.PPH, &ps.TermDays); {
		case e == nil, errors.Is(e, pgx.ErrNoRows):
		default:
			return e
		}
		if ps.AP != nil {
			var gl, sub Money
			if gl, err = glSum(ctx, tx, *ps.AP, d); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(`+pOutstandingSQL+`),0)::bigint
				FROM purchase_bills i WHERE i.kind = 'bill' AND i.doc_date <= $1`, d).Scan(&sub); err != nil {
				return err
			}
			code, name, err := accountLabel(ctx, tx, *ps.AP)
			if err != nil {
				return err
			}
			// Saldo utang di buku besar negatif (kredit); sub-ledger ditampilkan positif.
			out.Rows = append(out.Rows, ReconRow{Key: "ap", Code: code, Name: name, GL: -gl, Sub: sub, Diff: -gl - sub})
		}

		// Persediaan: saldo tiap akun persediaan vs nilai stok milik perusahaan (titipan tidak dihitung).
		rows, err := tx.Query(ctx, `SELECT a.id, a.code, a.name,
			(SELECT COALESCE(sum((l.debit-l.credit)*100),0)::bigint FROM journal_lines l JOIN journals j ON j.id=l.journal_id AND j.status='posted' AND j.journal_date <= $1 WHERE l.account_id=a.id),
			(SELECT COALESCE(sum(m.value*100),0)::bigint FROM stock_moves m JOIN items it ON it.id=m.item_id WHERE it.inventory_account_id=a.id AND m.move_date <= $1 AND m.financial_party_id IS NULL AND m.consignor_id IS NULL)
			FROM gl_accounts a WHERE a.id IN (SELECT inventory_account_id FROM items WHERE inventory_account_id IS NOT NULL) ORDER BY a.code`, d)
		if err != nil {
			return err
		}
		type invRow struct {
			id       uuid.UUID
			code, nm string
			gl, sub  Money
		}
		var invs []invRow
		for rows.Next() {
			var x invRow
			if err := rows.Scan(&x.id, &x.code, &x.nm, &x.gl, &x.sub); err != nil {
				rows.Close()
				return err
			}
			invs = append(invs, x)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, x := range invs {
			out.Rows = append(out.Rows, ReconRow{Key: "inventory", Code: x.code, Name: x.nm, GL: x.gl, Sub: x.sub, Diff: x.gl - x.sub})
		}
		for _, row := range out.Rows {
			if row.Diff != 0 {
				out.Different++
			}
		}
		return nil
	})
	return
}

type TaxLine struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Rate  string `json:"rate"`
	Count int    `json:"count"`
	DPP   Money  `json:"dpp"`
	Tax   Money  `json:"tax"`
}

type TaxSection struct {
	AccountID     *uuid.UUID `json:"account_id"`
	AccountCode   string     `json:"account_code"`
	AccountName   string     `json:"account_name"`
	GL            Money      `json:"gl"`
	Sub           Money      `json:"sub"`
	Diff          Money      `json:"diff"`
	DPP           Money      `json:"dpp"`
	Tax           Money      `json:"tax"`
	NonCreditable Money      `json:"non_creditable"` // hanya PPN masukan
	Lines         []TaxLine  `json:"lines"`
}

type TaxMonth struct {
	Month   string `json:"month"`   // YYYY-MM
	Output  Money  `json:"output"`  // PPN keluaran
	Input   Money  `json:"input"`   // PPN masukan yang dapat dikreditkan
	Payable Money  `json:"payable"` // output − input; negatif = lebih bayar
	PPh     Money  `json:"pph"`
}

type TaxRecap struct {
	From         string     `json:"from"`
	To           string     `json:"to"`
	Output       TaxSection `json:"output"` // PPN keluaran
	Input        TaxSection `json:"input"`  // PPN masukan
	PPhAvailable bool       `json:"pph_available"`
	PPh          TaxSection `json:"pph"`    // PPh 23/4(2) dipotong saat pembayaran
	Months       []TaxMonth `json:"months"` // per masa; hanya bulan yang ada transaksinya
}

// TaxRecap: rekap PPN keluaran dari faktur/nota kredit dan PPN masukan dari tagihan/nota debit,
// dibandingkan dengan saldo akun pajak di buku besar pada rentang tanggal. Hanya jurnal posted.
func (s *Service) TaxRecap(ctx context.Context, cl auth.Claims, from, to string) (out TaxRecap, err error) {
	f, t, err := dateRange(from, to)
	if err != nil {
		return out, err
	}
	out.From, out.To = from, to
	out.Output.Lines, out.Input.Lines, out.PPh.Lines, out.Months = []TaxLine{}, []TaxLine{}, []TaxLine{}, []TaxMonth{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		names := map[string]string{}
		trows, err := tx.Query(ctx, `SELECT code, name FROM tax_codes ORDER BY valid_from DESC`)
		if err != nil {
			return err
		}
		for trows.Next() {
			var c, n string
			if err := trows.Scan(&c, &n); err != nil {
				trows.Close()
				return err
			}
			if _, ok := names[c]; !ok {
				names[c] = n
			}
		}
		if err := trows.Err(); err != nil {
			return err
		}

		// PPN keluaran: faktur (+) dan nota kredit (−) pada rentang.
		orows, err := tx.Query(ctx, `SELECT COALESCE(tax_code,''), tax_rate::text, count(*),
			(COALESCE(sum((CASE WHEN kind='invoice' THEN net ELSE -net END)*100),0))::bigint,
			(COALESCE(sum((CASE WHEN kind='invoice' THEN tax ELSE -tax END)*100),0))::bigint
			FROM sales_invoices WHERE doc_date BETWEEN $1 AND $2 AND tax > 0
			GROUP BY 1,2 ORDER BY 1,2`, f, t)
		if err != nil {
			return err
		}
		for orows.Next() {
			var l TaxLine
			if err := orows.Scan(&l.Code, &l.Rate, &l.Count, &l.DPP, &l.Tax); err != nil {
				orows.Close()
				return err
			}
			l.Name = names[l.Code]
			out.Output.Lines = append(out.Output.Lines, l)
			out.Output.DPP, out.Output.Tax, out.Output.Sub = out.Output.DPP+l.DPP, out.Output.Tax+l.Tax, out.Output.Sub+l.Tax
		}
		if err := orows.Err(); err != nil {
			return err
		}

		// PPN masukan: hanya yang dapat dikreditkan; tagihan (+) dan nota debit (−).
		irows, err := tx.Query(ctx, `SELECT COALESCE(tax_code,''), tax_rate::text, count(*),
			(COALESCE(sum((CASE WHEN kind='bill' THEN net ELSE -net END)*100),0))::bigint,
			(COALESCE(sum((CASE WHEN kind='bill' THEN tax ELSE -tax END)*100),0))::bigint
			FROM purchase_bills WHERE doc_date BETWEEN $1 AND $2 AND tax > 0 AND tax_creditable
			GROUP BY 1,2 ORDER BY 1,2`, f, t)
		if err != nil {
			return err
		}
		for irows.Next() {
			var l TaxLine
			if err := irows.Scan(&l.Code, &l.Rate, &l.Count, &l.DPP, &l.Tax); err != nil {
				irows.Close()
				return err
			}
			l.Name = names[l.Code]
			out.Input.Lines = append(out.Input.Lines, l)
			out.Input.DPP, out.Input.Tax, out.Input.Sub = out.Input.DPP+l.DPP, out.Input.Tax+l.Tax, out.Input.Sub+l.Tax
		}
		if err := irows.Err(); err != nil {
			return err
		}
		// PPN masukan tak kreditabel masuk beban, bukan akun PPN masukan.
		if err := tx.QueryRow(ctx, `SELECT COALESCE(sum((CASE WHEN kind='bill' THEN tax ELSE -tax END)*100),0)::bigint
			FROM purchase_bills WHERE doc_date BETWEEN $1 AND $2 AND tax > 0 AND NOT tax_creditable`, f, t).Scan(&out.Input.NonCreditable); err != nil {
			return err
		}

		// Saldo buku besar: PPN keluaran normal kredit, PPN masukan normal debit.
		var ss SalesSettings
		switch e := tx.QueryRow(ctx, settingsSelect).Scan(&ss.AR, &ss.Revenue, &ss.Tax, &ss.Advance, &ss.TermDays); {
		case e == nil:
			if ss.Tax != nil {
				gl, err := taxBook(ctx, tx, *ss.Tax, true, f, t)
				if err != nil {
					return err
				}
				code, name, err := accountLabel(ctx, tx, *ss.Tax)
				if err != nil {
					return err
				}
				out.Output.AccountID, out.Output.AccountCode, out.Output.AccountName, out.Output.GL = ss.Tax, code, name, gl
			}
		case errors.Is(e, pgx.ErrNoRows):
		default:
			return e
		}
		var ps PurchaseSettings
		switch e := tx.QueryRow(ctx, pSettingsSelect).Scan(&ps.AP, &ps.Expense, &ps.Tax, &ps.Advance, &ps.Cash, &ps.PPH, &ps.TermDays); {
		case e == nil:
			if ps.Tax != nil {
				gl, err := taxBook(ctx, tx, *ps.Tax, false, f, t)
				if err != nil {
					return err
				}
				code, name, err := accountLabel(ctx, tx, *ps.Tax)
				if err != nil {
					return err
				}
				out.Input.AccountID, out.Input.AccountCode, out.Input.AccountName, out.Input.GL = ps.Tax, code, name, gl
			}
			// PPh 23/4(2) yang dipotong saat pembayaran: akun utang PPh normal kredit.
			prows, err := tx.Query(ctx, `SELECT pph_code, pph_rate::text, count(*),
				(COALESCE(sum(pph_base*100),0))::bigint, (COALESCE(sum(pph_amount*100),0))::bigint
				FROM purchase_payments WHERE pay_date BETWEEN $1 AND $2 AND pph_amount > 0 AND kind='payment'
				GROUP BY 1,2 ORDER BY 1,2`, f, t)
			if err != nil {
				return err
			}
			for prows.Next() {
				var l TaxLine
				if err := prows.Scan(&l.Code, &l.Rate, &l.Count, &l.DPP, &l.Tax); err != nil {
					prows.Close()
					return err
				}
				l.Name = names[l.Code]
				out.PPh.Lines = append(out.PPh.Lines, l)
				out.PPh.DPP, out.PPh.Tax, out.PPh.Sub = out.PPh.DPP+l.DPP, out.PPh.Tax+l.Tax, out.PPh.Sub+l.Tax
			}
			if err := prows.Err(); err != nil {
				return err
			}
			if ps.PPH != nil {
				out.PPhAvailable = true
				gl, err := taxBook(ctx, tx, *ps.PPH, true, f, t)
				if err != nil {
					return err
				}
				code, name, err := accountLabel(ctx, tx, *ps.PPH)
				if err != nil {
					return err
				}
				out.PPh.AccountID, out.PPh.AccountCode, out.PPh.AccountName, out.PPh.GL = ps.PPH, code, name, gl
			}
		case errors.Is(e, pgx.ErrNoRows):
		default:
			return e
		}
		out.Output.Diff, out.Input.Diff = out.Output.GL-out.Output.Sub, out.Input.GL-out.Input.Sub
		out.PPh.Diff = out.PPh.GL - out.PPh.Sub

		// Per masa: syaratnya sama dengan ketiga rincian di atas, jadi jumlahnya sama dengan totalnya.
		mrows, err := tx.Query(ctx, `SELECT to_char(d, 'YYYY-MM'), (sum(o)*100)::bigint, (sum(i)*100)::bigint, (sum(p)*100)::bigint FROM (
				SELECT doc_date AS d, CASE WHEN kind='invoice' THEN tax ELSE -tax END AS o, 0 AS i, 0 AS p
					FROM sales_invoices WHERE doc_date BETWEEN $1 AND $2 AND tax > 0
				UNION ALL SELECT doc_date, 0, CASE WHEN kind='bill' THEN tax ELSE -tax END, 0
					FROM purchase_bills WHERE doc_date BETWEEN $1 AND $2 AND tax > 0 AND tax_creditable
				UNION ALL SELECT pay_date, 0, 0, pph_amount
					FROM purchase_payments WHERE pay_date BETWEEN $1 AND $2 AND pph_amount > 0 AND kind='payment') x
			GROUP BY 1 ORDER BY 1`, f, t)
		if err != nil {
			return err
		}
		defer mrows.Close()
		for mrows.Next() {
			var m TaxMonth
			if err := mrows.Scan(&m.Month, &m.Output, &m.Input, &m.PPh); err != nil {
				return err
			}
			m.Payable = m.Output - m.Input
			out.Months = append(out.Months, m)
		}
		return mrows.Err()
	})
	return
}

// ---- HTTP ----

func (h *Handler) w20Routes(r chi.Router) {
	r.Get("/api/reports/subledger-recon", h.subledgerRecon)
	r.Get("/api/reports/tax-recap", h.taxRecap)
}

func (h *Handler) subledgerRecon(w http.ResponseWriter, r *http.Request) {
	asOf := r.URL.Query().Get("as_of")
	if asOf == "" {
		asOf = time.Now().Format("2006-01-02")
	}
	v, err := h.svc.SubledgerRecon(r.Context(), claims(r), asOf)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

func (h *Handler) taxRecap(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	v, err := h.svc.TaxRecap(r.Context(), claims(r), q.Get("from"), q.Get("to"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

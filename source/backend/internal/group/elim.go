package group

import (
	"context"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/ledger"
)

// Eliminasi transaksi antar perusahaan (FR-CO-12). Partner yang ditautkan ke perusahaan saudara (partners.affiliate_company_id)
// menandai penjualan/pembelian antar perusahaan. Per pasangan (penjual S, pembeli B) yang keduanya ikut laporan:
// pendapatan S dieliminasi terhadap beban B, piutang S terhadap hutang B, sebesar nilai yang cocok (min kedua sisi).
// Selisih tidak dieliminasi, tampil sebagai peringatan. Neraca tetap seimbang karena tiap eliminasi bernilai nol bersih.
// shortcut: pembelian B yang dikapitalisasi (persediaan/aset) tidak dieliminasi dan laba belum terealisasi tidak dihitung; kurs asing dianggap sudah dalam IDR.

type accAmt struct {
	acct       uuid.UUID
	gid        *uuid.UUID
	code, name string
	class      string
	amt        int64
}

// icData = angka antar perusahaan satu perusahaan, per perusahaan lawan.
type icData struct{ rev, exp, ar, ap map[uuid.UUID][]accAmt }

// ElimLine = satu baris jurnal eliminasi (debit positif).
type ElimLine struct {
	CompanyID      uuid.UUID    `json:"company_id"`
	GroupAccountID *uuid.UUID   `json:"group_account_id"`
	Code           string       `json:"code"`
	Name           string       `json:"name"`
	Class          string       `json:"class"`
	Amount         ledger.Money `json:"amount"`
	acct           uuid.UUID
}

// Elimination = satu pasangan penjual→pembeli. Sales/Purchases/Receivable/Payable = angka mentah; Eliminated* = yang dieliminasi.
type Elimination struct {
	SellerID          uuid.UUID    `json:"seller_id"`
	BuyerID           uuid.UUID    `json:"buyer_id"`
	Sales             ledger.Money `json:"sales"`
	Purchases         ledger.Money `json:"purchases"`
	EliminatedSales   ledger.Money `json:"eliminated_sales"`
	Receivable        ledger.Money `json:"receivable"`
	Payable           ledger.Money `json:"payable"`
	EliminatedBalance ledger.Money `json:"eliminated_balance"`
	SalesDiff         ledger.Money `json:"sales_diff"`   // Sales − Purchases (≠0: peringatan)
	BalanceDiff       ledger.Money `json:"balance_diff"` // Receivable − Payable (≠0: peringatan)
	Lines             []ElimLine   `json:"lines"`
}

func collectIC(ctx context.Context, tx pgx.Tx, from, to any) (d icData, err error) {
	d = icData{map[uuid.UUID][]accAmt{}, map[uuid.UUID][]accAmt{}, map[uuid.UUID][]accAmt{}, map[uuid.UUID][]accAmt{}}
	const mapJoin = ` LEFT JOIN group_account_map m ON m.account_id = a.id LEFT JOIN group_accounts g ON g.id = m.group_account_id`
	const cols = `SELECT p.affiliate_company_id, a.id, m.group_account_id, COALESCE(g.code, ''), COALESCE(g.name, ''), a.class, COALESCE(SUM(`
	const grp = ` GROUP BY 1,2,3,4,5,6`
	run := func(dst map[uuid.UUID][]accAmt, sql string, args ...any) error {
		rows, err := tx.Query(ctx, sql, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var o uuid.UUID
			var x accAmt
			if err := rows.Scan(&o, &x.acct, &x.gid, &x.code, &x.name, &x.class, &x.amt); err != nil {
				return err
			}
			dst[o] = append(dst[o], x)
		}
		return rows.Err()
	}
	if err = run(d.rev, cols+`((l.credit - l.debit)*100)::bigint),0)::bigint
		FROM sales_invoices i JOIN partners p ON p.id = i.customer_id AND p.affiliate_company_id IS NOT NULL
		JOIN journals j ON j.id = i.journal_id AND j.status = 'posted' JOIN journal_lines l ON l.journal_id = j.id
		JOIN gl_accounts a ON a.id = l.account_id`+mapJoin+`
		WHERE a.class IN ('revenue','other_revenue') AND j.journal_date BETWEEN $1 AND $2`+grp, from, to); err != nil {
		return
	}
	if err = run(d.exp, cols+`((l.debit - l.credit)*100)::bigint),0)::bigint
		FROM purchase_bills i JOIN partners p ON p.id = i.supplier_id AND p.affiliate_company_id IS NOT NULL
		JOIN journals j ON j.id = i.journal_id AND j.status = 'posted' JOIN journal_lines l ON l.journal_id = j.id
		JOIN gl_accounts a ON a.id = l.account_id`+mapJoin+`
		WHERE a.class IN ('expense','cogs','other_expense') AND j.journal_date BETWEEN $1 AND $2`+grp, from, to); err != nil {
		return
	}
	if err = run(d.ar, cols+ledger.OutstandingSQL+`),0)::bigint
		FROM sales_invoices i JOIN partners p ON p.id = i.customer_id AND p.affiliate_company_id IS NOT NULL
		JOIN sales_settings st ON st.company_id = i.company_id JOIN gl_accounts a ON a.id = st.ar_account_id`+mapJoin+`
		WHERE i.kind = 'invoice' AND i.doc_date <= $1`+grp, to); err != nil {
		return
	}
	err = run(d.ap, cols+ledger.POutstandingSQL+`),0)::bigint
		FROM purchase_bills i JOIN partners p ON p.id = i.supplier_id AND p.affiliate_company_id IS NOT NULL
		JOIN purchase_settings st ON st.company_id = i.company_id JOIN gl_accounts a ON a.id = st.ap_account_id`+mapJoin+`
		WHERE i.kind = 'bill' AND i.doc_date <= $1`+grp, to)
	return
}

func positive(l []accAmt) (out []accAmt, sum int64) {
	for _, x := range l {
		if x.amt > 0 {
			out = append(out, x)
			sum += x.amt
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].acct.String() < out[j].acct.String() })
	return
}

// lines mengalokasikan m (sen) berurutan ke akun-akun; sign=+1 debit, −1 kredit.
func lines(c uuid.UUID, items []accAmt, m int64, sign int64) (out []ElimLine) {
	for _, x := range items {
		if m == 0 {
			break
		}
		v := min(x.amt, m)
		m -= v
		out = append(out, ElimLine{CompanyID: c, GroupAccountID: x.gid, Code: x.code, Name: x.name, Class: x.class, Amount: ledger.Money(sign * v), acct: x.acct})
	}
	return
}

// eliminate menyusun eliminasi untuk semua pasangan yang kedua perusahaannya ikut laporan.
func eliminate(cos []orgCompany, ics map[uuid.UUID]icData) (out []Elimination) {
	in := map[uuid.UUID]bool{}
	for _, c := range cos {
		in[c.ID] = true
	}
	type pair struct{ s, b uuid.UUID }
	seen := map[pair]bool{}
	var keys []pair
	add := func(p pair) {
		if in[p.s] && in[p.b] && !seen[p] {
			seen[p] = true
			keys = append(keys, p)
		}
	}
	for _, c := range cos { // urutan perusahaan tetap → hasil deterministik
		d := ics[c.ID]
		for o := range d.rev {
			add(pair{c.ID, o})
		}
		for o := range d.ar {
			add(pair{c.ID, o})
		}
		for o := range d.exp {
			add(pair{o, c.ID})
		}
		for o := range d.ap {
			add(pair{o, c.ID})
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].s != keys[j].s {
			return keys[i].s.String() < keys[j].s.String()
		}
		return keys[i].b.String() < keys[j].b.String()
	})
	for _, k := range keys {
		sd, bd := ics[k.s], ics[k.b]
		rev, r := positive(sd.rev[k.b])
		exp, e := positive(bd.exp[k.s])
		ar, a := positive(sd.ar[k.b])
		ap, p := positive(bd.ap[k.s])
		ms, mb := min(r, e), min(a, p)
		if r == 0 && e == 0 && a == 0 && p == 0 {
			continue
		}
		el := Elimination{SellerID: k.s, BuyerID: k.b, Sales: ledger.Money(r), Purchases: ledger.Money(e),
			EliminatedSales: ledger.Money(ms), Receivable: ledger.Money(a), Payable: ledger.Money(p), EliminatedBalance: ledger.Money(mb),
			SalesDiff: ledger.Money(r - e), BalanceDiff: ledger.Money(a - p)}
		el.Lines = append(el.Lines, lines(k.s, rev, ms, 1)...)
		el.Lines = append(el.Lines, lines(k.b, exp, ms, -1)...)
		el.Lines = append(el.Lines, lines(k.s, ar, mb, -1)...)
		el.Lines = append(el.Lines, lines(k.b, ap, mb, 1)...)
		out = append(out, el)
	}
	return
}

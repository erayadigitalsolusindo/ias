package ledger

import (
	"context"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
)

// Laporan operasional: rekap gaji, honorarium, laba per barang, bukti potong, dan biaya. Semuanya hanya membaca.

func validYear(y int) bool { return y >= 2000 && y <= 2100 }

// ---- Gaji & PPh 21 ----

type PayrollYearRow struct {
	EmployeeID uuid.UUID `json:"employee_id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	NPWP       string    `json:"npwp"`
	NIK        string    `json:"nik"`
	PTKPStatus string    `json:"ptkp_status"`
	Months     int       `json:"months"` // jumlah masa yang sudah dihitung
	Gross      Money     `json:"gross"`
	PPH21      Money     `json:"pph21"`
	DTP        Money     `json:"dtp_amount"`
	Net        Money     `json:"net"` // bruto − PPh 21 yang dipotong
}

type PayrollMonthRow struct {
	Period        string `json:"period"`
	Employees     int    `json:"employees"`
	Gross         Money  `json:"gross"`
	PPH21         Money  `json:"pph21"`
	DTP           Money  `json:"dtp_amount"`
	Net           Money  `json:"net"`
	JournalStatus string `json:"journal_status"` // draft | posted | kosong = tanpa jurnal
}

type PayrollReport struct {
	Year      int               `json:"year"`
	Employees []PayrollYearRow  `json:"employees"`
	Months    []PayrollMonthRow `json:"months"`
	Gross     Money             `json:"gross"`
	PPH21     Money             `json:"pph21"`
	DTP       Money             `json:"dtp_amount"`
	Net       Money             `json:"net"`
}

func (s *Service) PayrollReport(ctx context.Context, cl auth.Claims, year int) (out PayrollReport, err error) {
	if !validYear(year) {
		return out, ErrInvalid
	}
	out = PayrollReport{Year: year, Employees: []PayrollYearRow{}, Months: []PayrollMonthRow{}}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		like := fmt.Sprintf("%d-%%", year)
		rows, err := tx.Query(ctx, `SELECT e.id, e.code, e.name, COALESCE(e.npwp,''), COALESCE(e.nik,''), e.ptkp_status, count(*)::int,
			SUM(l.gross*100)::bigint, SUM(l.pph21*100)::bigint, SUM(l.dtp_amount*100)::bigint
			FROM payroll_runs r JOIN payroll_run_lines l ON l.run_id = r.id JOIN payroll_employees e ON e.id = l.employee_id
			WHERE r.period LIKE $1 GROUP BY e.id ORDER BY e.code`, like)
		if err != nil {
			return err
		}
		if out.Employees, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (v PayrollYearRow, err error) {
			err = r.Scan(&v.EmployeeID, &v.Code, &v.Name, &v.NPWP, &v.NIK, &v.PTKPStatus, &v.Months, &v.Gross, &v.PPH21, &v.DTP)
			v.Net = v.Gross - v.PPH21
			return
		}); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `SELECT r.period, count(l.id)::int, COALESCE(SUM(l.gross*100),0)::bigint, COALESCE(SUM(l.pph21*100),0)::bigint,
			COALESCE(SUM(l.dtp_amount*100),0)::bigint, COALESCE(j.status,'')
			FROM payroll_runs r LEFT JOIN payroll_run_lines l ON l.run_id = r.id LEFT JOIN journals j ON j.id = r.journal_id
			WHERE r.period LIKE $1 GROUP BY r.id, j.status ORDER BY r.period`, like)
		if err != nil {
			return err
		}
		out.Months, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (v PayrollMonthRow, err error) {
			err = r.Scan(&v.Period, &v.Employees, &v.Gross, &v.PPH21, &v.DTP, &v.JournalStatus)
			v.Net = v.Gross - v.PPH21
			return
		})
		return err
	})
	for _, m := range out.Months {
		out.Gross, out.PPH21, out.DTP, out.Net = out.Gross+m.Gross, out.PPH21+m.PPH21, out.DTP+m.DTP, out.Net+m.Net
	}
	return
}

// ---- Honorarium & PPh 26 ----

type HonorariumReport struct {
	Year         int          `json:"year"`
	Honoraria    []Honorarium `json:"honoraria"`
	Foreign      []PPh26      `json:"foreign"` // pembayaran ke wajib pajak luar negeri
	HonorGross   Money        `json:"honor_gross"`
	HonorPPH21   Money        `json:"honor_pph21"`
	ForeignGross Money        `json:"foreign_gross"`
	ForeignPPH26 Money        `json:"foreign_pph26"`
}

func (s *Service) HonorariumReport(ctx context.Context, cl auth.Claims, year int) (out HonorariumReport, err error) {
	if !validYear(year) {
		return out, ErrInvalid
	}
	out.Year = year
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) (err error) {
		if out.Honoraria, err = loadHonoraria(ctx, tx, year); err != nil {
			return err
		}
		out.Foreign, err = loadPPH26(ctx, tx, year)
		return err
	})
	for _, h := range out.Honoraria {
		out.HonorGross, out.HonorPPH21 = out.HonorGross+h.Gross, out.HonorPPH21+h.PPH21
	}
	for _, p := range out.Foreign {
		out.ForeignGross, out.ForeignPPH26 = out.ForeignGross+p.Gross, out.ForeignPPH26+p.PPH26
	}
	return
}

// ---- Penjualan & laba per barang ----

type ItemSalesRow struct {
	ItemID  *uuid.UUID `json:"item_id"` // kosong = baris faktur tanpa barang
	Code    string     `json:"code"`
	Name    string     `json:"name"`
	Kind    string     `json:"kind"`
	Unit    string     `json:"unit"`
	Docs    int        `json:"docs"`
	Qty     float64    `json:"qty"`     // terjual − retur; barang berstok memakai satuan dasar
	Revenue Money      `json:"revenue"` // sebelum PPN, sudah dikurangi nota kredit
	Costed  bool       `json:"costed"`  // HPP tercatat di kartu stok
	Cost    Money      `json:"cost"`
	Margin  Money      `json:"margin"` // hanya bermakna bila costed
}

type ItemSalesReport struct {
	Rows          []ItemSalesRow `json:"rows"`
	Revenue       Money          `json:"revenue"`
	CostedRevenue Money          `json:"costed_revenue"` // penjualan yang HPP-nya tercatat; dasar persen margin
	Cost          Money          `json:"cost"`
	Margin        Money          `json:"margin"` // costed_revenue − cost
}

// ItemSales: pendapatan dari baris faktur/nota kredit, HPP dari mutasi stok dokumen yang sama.
// Barang titipan: bagian pemilik dihitung sebagai biaya, sehingga marginnya sama dengan komisi.
func (s *Service) ItemSales(ctx context.Context, cl auth.Claims, from, to string) (out ItemSalesReport, err error) {
	f, t, err := dateRange(from, to)
	if err != nil {
		return out, err
	}
	out.Rows = []ItemSalesRow{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `WITH s AS (
				SELECT l.item_id, count(DISTINCT i.id)::int AS docs, SUM(CASE WHEN i.kind='invoice' THEN l.qty ELSE -l.qty END) AS qty,
					SUM(CASE WHEN i.kind='invoice' THEN l.net ELSE -l.net END) AS net
				FROM sales_lines l JOIN sales_invoices i ON i.id = l.invoice_id
				WHERE i.doc_date BETWEEN $1 AND $2 GROUP BY l.item_id),
			m AS (
				SELECT item_id, -SUM(qty) AS qty, -SUM(value) AS cost FROM stock_moves
				WHERE kind IN ('sale','sale_return') AND move_date BETWEEN $1 AND $2 GROUP BY item_id)
			SELECT s.item_id, COALESCE(i.code,''), COALESCE(i.name,''), COALESCE(i.kind,''), COALESCE(u.code,''), s.docs,
				COALESCE(m.qty, s.qty)::float8, (s.net*100)::bigint, m.item_id IS NOT NULL, (COALESCE(m.cost,0)*100)::bigint
			FROM s LEFT JOIN m ON m.item_id = s.item_id LEFT JOIN items i ON i.id = s.item_id LEFT JOIN units u ON u.id = i.unit_id
			ORDER BY s.net DESC, i.code`, f, t)
		if err != nil {
			return err
		}
		out.Rows, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (v ItemSalesRow, err error) {
			err = r.Scan(&v.ItemID, &v.Code, &v.Name, &v.Kind, &v.Unit, &v.Docs, &v.Qty, &v.Revenue, &v.Costed, &v.Cost)
			if v.Costed {
				v.Margin = v.Revenue - v.Cost
			}
			return
		})
		return err
	})
	for _, r := range out.Rows {
		out.Revenue += r.Revenue
		if r.Costed {
			out.CostedRevenue, out.Cost, out.Margin = out.CostedRevenue+r.Revenue, out.Cost+r.Cost, out.Margin+r.Margin
		}
	}
	return
}

// ---- Bukti potong PPh 23/4(2) ----

type WithholdingReportSlip struct {
	Number      string `json:"number"`
	Date        string `json:"date"`
	Period      string `json:"period"`
	PartnerName string `json:"partner_name"`
	PartnerNPWP string `json:"partner_npwp"`
	PPHCode     string `json:"pph_code"`
	PPHRate     string `json:"pph_rate"`
	DPP         Money  `json:"dpp"`
	PPHAmount   Money  `json:"pph_amount"`
	NTPN        string `json:"ntpn"` // kosong = belum ditautkan ke setoran
	PaidDate    string `json:"paid_date"`
}

type WithholdingReportSum struct {
	Key         string `json:"key"` // masa (YYYY-MM) atau kode PPh
	Slips       int    `json:"slips"`
	DPP         Money  `json:"dpp"`
	Withheld    Money  `json:"withheld"`
	Deposited   Money  `json:"deposited"`   // PPh pada bukti potong yang sudah tertaut setoran
	Outstanding Money  `json:"outstanding"` // withheld − deposited
}

type WithholdingReport struct {
	Year          int                     `json:"year"`
	Slips         []WithholdingReportSlip `json:"slips"`
	Months        []WithholdingReportSum  `json:"months"`
	Codes         []WithholdingReportSum  `json:"codes"`
	Total         WithholdingReportSum    `json:"total"`
	MissingCount  int                     `json:"missing_count"` // pembayaran ber-PPh yang belum punya bukti potong
	MissingAmount Money                   `json:"missing_amount"`
}

func (v *WithholdingReportSum) add(s WithholdingReportSlip) {
	v.Slips, v.DPP, v.Withheld = v.Slips+1, v.DPP+s.DPP, v.Withheld+s.PPHAmount
	if s.NTPN != "" {
		v.Deposited += s.PPHAmount
	} else {
		v.Outstanding += s.PPHAmount
	}
}

// addTo menambah baris dengan kunci itu; urutannya mengikuti kemunculan pertama.
func addTo(list []WithholdingReportSum, key string, s WithholdingReportSlip) []WithholdingReportSum {
	for i := range list {
		if list[i].Key == key {
			list[i].add(s)
			return list
		}
	}
	v := WithholdingReportSum{Key: key}
	v.add(s)
	return append(list, v)
}

func (s *Service) WithholdingReport(ctx context.Context, cl auth.Claims, year int) (out WithholdingReport, err error) {
	if !validYear(year) {
		return out, ErrInvalid
	}
	out = WithholdingReport{Year: year, Slips: []WithholdingReportSlip{}, Months: []WithholdingReportSum{}, Codes: []WithholdingReportSum{}}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		like := fmt.Sprintf("%d-%%", year)
		rows, err := tx.Query(ctx, `SELECT w.number, to_char(w.doc_date,'YYYY-MM-DD'), w.period, w.partner_name, COALESCE(w.partner_npwp,''), w.pph_code,
			w.pph_rate::text, (w.dpp*100)::bigint, (w.pph_amount*100)::bigint, COALESCE(d.ntpn,''), COALESCE(to_char(d.paid_date,'YYYY-MM-DD'),'')
			FROM tax_withholding_slips w LEFT JOIN tax_deposits d ON d.id = w.deposit_id
			WHERE w.period LIKE $1 ORDER BY w.period, w.number`, like)
		if err != nil {
			return err
		}
		if out.Slips, err = pgx.CollectRows(rows, pgx.RowToStructByPos[WithholdingReportSlip]); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT count(*)::int, COALESCE(SUM(p.pph_amount*100),0)::bigint FROM purchase_payments p
			WHERE p.pph_amount > 0 AND to_char(p.pay_date,'YYYY-MM') LIKE $1
			AND NOT EXISTS (SELECT 1 FROM tax_withholding_slips w WHERE w.purchase_payment_id = p.id)`, like).Scan(&out.MissingCount, &out.MissingAmount)
	})
	for _, v := range out.Slips {
		out.Months, out.Codes = addTo(out.Months, v.Period, v), addTo(out.Codes, v.PPHCode, v)
		out.Total.add(v)
	}
	return
}

// ---- Biaya ----

type ExpenseReportRow struct {
	AccountID uuid.UUID `json:"account_id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Section   string    `json:"section"` // opex | other_expense
	Months    []Money   `json:"months"`  // 12 angka, Januari–Desember
	Total     Money     `json:"total"`
}

type ExpenseReportSupplier struct {
	SupplierID *uuid.UUID `json:"supplier_id"` // kosong = jurnal tanpa pemasok
	Name       string     `json:"name"`
	Docs       int        `json:"docs"`
	Total      Money      `json:"total"`
}

type ExpenseReport struct {
	Year      int                     `json:"year"`
	Rows      []ExpenseReportRow      `json:"rows"`
	Months    []Money                 `json:"months"`
	Total     Money                   `json:"total"`
	Suppliers []ExpenseReportSupplier `json:"suppliers"` // jumlahnya = total
}

// Baris beban pada jurnal terposting satu tahun, tanpa HPP, jurnal penutup, dan pembaliknya.
const expenseFrom = ` FROM journal_lines l JOIN journals j ON j.id = l.journal_id JOIN gl_accounts a ON a.id = l.account_id
	WHERE a.class = 'expense' AND a.pl_section IS DISTINCT FROM 'cogs' AND j.status = 'posted'
	AND j.journal_date BETWEEN make_date($1,1,1) AND make_date($1,12,31)
	AND j.kind <> 'closing' AND NOT EXISTS (SELECT 1 FROM journals c WHERE c.id = j.reverses_id AND c.kind = 'closing')`

func (s *Service) ExpenseReport(ctx context.Context, cl auth.Claims, year int) (out ExpenseReport, err error) {
	if !validYear(year) {
		return out, ErrInvalid
	}
	out = ExpenseReport{Year: year, Rows: []ExpenseReportRow{}, Months: make([]Money, 12), Suppliers: []ExpenseReportSupplier{}}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.id, a.code, a.name, COALESCE(a.pl_section,'opex'), EXTRACT(MONTH FROM j.journal_date)::int,
			SUM((l.debit - l.credit)*100)::bigint`+expenseFrom+` GROUP BY a.id, 5 ORDER BY a.code, 5`, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v ExpenseReportRow
			var month int
			var amt Money
			if err := rows.Scan(&v.AccountID, &v.Code, &v.Name, &v.Section, &month, &amt); err != nil {
				return err
			}
			if n := len(out.Rows); n == 0 || out.Rows[n-1].AccountID != v.AccountID {
				v.Months = make([]Money, 12)
				out.Rows = append(out.Rows, v)
			}
			r := &out.Rows[len(out.Rows)-1]
			r.Months[month-1] += amt
			r.Total += amt
			out.Months[month-1] += amt
			out.Total += amt
		}
		if err := rows.Err(); err != nil {
			return err
		}
		// Pemasok dari dokumen asal jurnal (jurnal pembalik mengikuti jurnal yang dibalik).
		rows, err = tx.Query(ctx, `SELECT p.id, COALESCE(p.name,''), count(DISTINCT x.journal_id)::int, SUM(x.amount*100)::bigint
			FROM (SELECT l.journal_id, COALESCE(j.reverses_id, j.id) AS origin, l.debit - l.credit AS amount`+expenseFrom+`) x
			LEFT JOIN (SELECT journal_id, supplier_id FROM purchase_bills UNION ALL SELECT journal_id, supplier_id FROM purchase_expenses) d ON d.journal_id = x.origin
			LEFT JOIN partners p ON p.id = d.supplier_id
			GROUP BY p.id, p.name ORDER BY 4 DESC, 2`, year)
		if err != nil {
			return err
		}
		out.Suppliers, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ExpenseReportSupplier])
		return err
	})
	return
}

// ---- HTTP ----

func (h *Handler) reportsOpsRoutes(r chi.Router) {
	r.Get("/api/payroll/report", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.svc.PayrollReport(r.Context(), claims(r), qInt(r, "year"))
		reply(w, v, err)
	})
	r.Get("/api/payroll/honorarium-report", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.svc.HonorariumReport(r.Context(), claims(r), qInt(r, "year"))
		reply(w, v, err)
	})
	r.Get("/api/reports/item-sales", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.svc.ItemSales(r.Context(), claims(r), r.URL.Query().Get("from"), r.URL.Query().Get("to"))
		reply(w, v, err)
	})
	r.Get("/api/tax/withholding/report", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.svc.WithholdingReport(r.Context(), claims(r), qInt(r, "year"))
		reply(w, v, err)
	})
	r.Get("/api/reports/expenses", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.svc.ExpenseReport(r.Context(), claims(r), qInt(r, "year"))
		reply(w, v, err)
	})
}

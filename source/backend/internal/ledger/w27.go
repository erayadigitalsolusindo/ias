package ledger

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
)

// W27: kalender dan pengingat pajak, laporan kepatuhan data, PPh final UMKM 0,5% + pelacak omzet.
// Semua angka dibaca dari dokumen pajak dan jurnal; tidak ada perubahan jurnal.

// Tanggal jatuh tempo mengikuti aturan umum: PPh 23/4(2) bayar tanggal 10 dan lapor tanggal 20
// bulan berikutnya; PPN bayar dan lapor akhir bulan berikutnya. Perlu verifikasi ulang (P5).
type CalendarMonth struct {
	Period       string `json:"period"`
	PPNDue       string `json:"ppn_due"`
	PPHPayDue    string `json:"pph_pay_due"`
	PPHReportDue string `json:"pph_report_due"`
	OutDocs      int    `json:"out_docs"`
	InDocs       int    `json:"in_docs"`
	Slips        int    `json:"slips"`
	Withheld     Money  `json:"withheld"`
	Deposited    Money  `json:"deposited"`
	PPNPayable   Money  `json:"ppn_payable"`
	PPNDeposited Money  `json:"ppn_deposited"`
	Rejected     int    `json:"rejected"`
	Status       string `json:"status"` // empty | ok | attention
}

type ComplianceItem struct {
	Kind    string `json:"kind"` // faktur | bupot
	Number  string `json:"number"`
	Problem string `json:"problem"`
}

type Compliance struct {
	Period                string           `json:"period"`
	IssuedInvoices        int              `json:"issued_invoices"`
	InvoicesWithoutResult int              `json:"invoices_without_result"`
	InvoicesRejected      int              `json:"invoices_rejected"`
	Slips                 int              `json:"slips"`
	SlipsWithoutDeposit   int              `json:"slips_without_deposit"`
	SlipsRejected         int              `json:"slips_rejected"`
	DepositDiff           Money            `json:"deposit_diff"`
	Items                 []ComplianceItem `json:"items"`
}

type UMKMRow struct {
	Period    string `json:"period"`
	Omzet     Money  `json:"omzet"`
	Tax       Money  `json:"tax"`
	Deposited Money  `json:"deposited"`
	Diff      Money  `json:"diff"`
}

type UMKMReport struct {
	Year      int       `json:"year"`
	Rate      string    `json:"rate"`
	Months    []UMKMRow `json:"months"`
	YTD       UMKMRow   `json:"ytd"`
	Threshold Money     `json:"threshold"` // 4,8 miliar setahun
	Over      bool      `json:"over"`
}

func lastDay(year int, month time.Month) string {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

// TaxCalendar mengisi 12 bulan untuk satu tahun.
func (s *Service) TaxCalendar(ctx context.Context, cl auth.Claims, year int) (out []CalendarMonth, err error) {
	if year < 2000 || year > 2100 {
		return nil, ErrInvalid
	}
	out = []CalendarMonth{}
	for m := 1; m <= 12; m++ {
		period := fmt.Sprintf("%04d-%02d", year, m)
		spt, err := s.SPTReport(ctx, cl, period)
		if err != nil {
			return nil, err
		}
		var rejected int
		if err := s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM tax_coretax_results WHERE period=$1 AND status='rejected'`, period).Scan(&rejected)
		}); err != nil {
			return nil, err
		}
		var ppnDep Money
		if err := s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT COALESCE(SUM((amount*100)::bigint),0)::bigint FROM tax_deposits WHERE period=$1 AND tax_kind='ppn'`, period).Scan(&ppnDep)
		}); err != nil {
			return nil, err
		}
		next := time.Date(year, time.Month(m)+1, 1, 0, 0, 0, 0, time.UTC)
		c := CalendarMonth{
			Period: period, PPNDue: lastDay(next.Year(), next.Month()),
			PPHPayDue:    next.Format("2006-01") + "-10",
			PPHReportDue: next.Format("2006-01") + "-20",
			OutDocs:      spt.OutNormal.Count + spt.OutReplacement.Count,
			InDocs:       spt.InNormal.Count + spt.InB3.Count,
			Slips:        spt.WithheldCount,
			Withheld:     spt.Withheld, Deposited: spt.Deposited,
			PPNPayable: spt.Payable, PPNDeposited: ppnDep, Rejected: rejected,
			Status: "ok",
		}
		if c.OutDocs == 0 && c.InDocs == 0 && c.Slips == 0 && c.Deposited == 0 && c.PPNDeposited == 0 {
			c.Status = "empty"
		} else if spt.DepositDiff != 0 || rejected > 0 || (c.PPNPayable > 0 && c.PPNDeposited < c.PPNPayable) {
			c.Status = "attention"
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *Service) TaxCompliance(ctx context.Context, cl auth.Claims, period string) (out Compliance, err error) {
	if !periodRe.MatchString(period) {
		return out, ErrInvalid
	}
	out.Period = period
	out.Items = []ComplianceItem{}
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		// Faktur terbit dan status hasil Coretax-nya.
		rows, err := tx.Query(ctx, `SELECT COALESCE(t.serial_number,''), COALESCE(r.status,''), COALESCE(r.message,'')
			FROM tax_out_invoices t LEFT JOIN tax_coretax_results r
				ON r.company_id=t.company_id AND r.kind='faktur' AND r.doc_number=t.serial_number
			WHERE t.status='issued' AND to_char(t.doc_date,'YYYY-MM')=$1 ORDER BY t.doc_date`, period)
		if err != nil {
			return err
		}
		for rows.Next() {
			var num, status, msg string
			if err := rows.Scan(&num, &status, &msg); err != nil {
				rows.Close()
				return err
			}
			out.IssuedInvoices++
			switch status {
			case "":
				out.InvoicesWithoutResult++
				out.Items = append(out.Items, ComplianceItem{"faktur", num, "Belum ada hasil Coretax yang diterima."})
			case "rejected":
				out.InvoicesRejected++
				out.Items = append(out.Items, ComplianceItem{"faktur", num, "Ditolak Coretax. " + msg})
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		// Slip dan setorannya.
		rows, err = tx.Query(ctx, `SELECT w.number, COALESCE(r.status,''), COALESCE(r.message,''), w.deposit_id IS NOT NULL
			FROM tax_withholding_slips w LEFT JOIN tax_coretax_results r
				ON r.company_id=w.company_id AND r.kind='bupot' AND r.doc_number=w.number
			WHERE w.period=$1 ORDER BY w.doc_date`, period)
		if err != nil {
			return err
		}
		slipNoDep, slipRej := 0, 0
		var items []ComplianceItem
		for rows.Next() {
			var num, status, msg string
			var linked bool
			if err := rows.Scan(&num, &status, &msg, &linked); err != nil {
				rows.Close()
				return err
			}
			out.Slips++
			if !linked {
				slipNoDep++
				items = append(items, ComplianceItem{"bupot", num, "Belum ditautkan ke setoran."})
			}
			if status == "rejected" {
				slipRej++
				items = append(items, ComplianceItem{"bupot", num, "Ditolak Coretax. " + msg})
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		out.SlipsWithoutDeposit, out.SlipsRejected = slipNoDep, slipRej
		out.Items = append(out.Items, items...)

		var withheld, deposited Money
		if err := tx.QueryRow(ctx, `SELECT
			COALESCE((SELECT SUM((pph_amount*100)::bigint) FROM tax_withholding_slips WHERE period=$1),0)::bigint,
			COALESCE((SELECT SUM((amount*100)::bigint) FROM tax_deposits WHERE period=$1 AND tax_kind <> 'ppn'),0)::bigint`,
			period).Scan(&withheld, &deposited); err != nil {
			return err
		}
		out.DepositDiff = deposited - withheld
		if out.DepositDiff != 0 {
			out.Items = append(out.Items, ComplianceItem{"setoran", period, fmt.Sprintf("Selisih PPh dipotong dan disetor %s.", out.DepositDiff.String())})
		}
		return nil
	})
	return
}

// UMKMReport menghitung omzet dan PPh final 0,5% per bulan.
func (s *Service) UMKMReport(ctx context.Context, cl auth.Claims, year int) (out UMKMReport, err error) {
	if year < 2000 || year > 2100 {
		return out, ErrInvalid
	}
	out = UMKMReport{Year: year, Rate: "0.5%", Months: []UMKMRow{}, Threshold: 480_000_000_000}
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT to_char(i.doc_date,'YYYY-MM'),
			COALESCE(SUM(CASE WHEN i.kind='invoice' THEN (i.net*100)::bigint ELSE -(i.net*100)::bigint END),0)::bigint
			FROM sales_invoices i JOIN journals j ON j.id=i.journal_id AND j.status='posted'
			WHERE to_char(i.doc_date,'YYYY')=$1 GROUP BY 1 ORDER BY 1`, strconv.Itoa(year))
		if err != nil {
			return err
		}
		omzet := map[string]Money{}
		for rows.Next() {
			var p string
			var v Money
			if err := rows.Scan(&p, &v); err != nil {
				rows.Close()
				return err
			}
			omzet[p] = v
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `SELECT period, COALESCE(SUM((amount*100)::bigint),0)::bigint
			FROM tax_deposits WHERE tax_kind='pph_final' AND period LIKE $1 GROUP BY period`, strconv.Itoa(year)+"-%")
		if err != nil {
			return err
		}
		dep := map[string]Money{}
		for rows.Next() {
			var p string
			var v Money
			if err := rows.Scan(&p, &v); err != nil {
				rows.Close()
				return err
			}
			dep[p] = v
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for m := 1; m <= 12; m++ {
			p := fmt.Sprintf("%04d-%02d", year, m)
			r := UMKMRow{Period: p, Omzet: omzet[p], Deposited: dep[p]}
			r.Tax = (r.Omzet*5 + 500) / 1000 // 0,5% dibulatkan ke sen
			r.Diff = r.Deposited - r.Tax
			out.YTD.Omzet += r.Omzet
			out.YTD.Tax += r.Tax
			out.YTD.Deposited += r.Deposited
			out.YTD.Diff += r.Diff
			out.Months = append(out.Months, r)
		}
		out.Over = out.YTD.Omzet > out.Threshold
		return nil
	})
	return
}

func (h *Handler) taxCalendar(w http.ResponseWriter, r *http.Request) {
	year, err := strconv.Atoi(r.URL.Query().Get("year"))
	if err != nil {
		fail(w, ErrInvalid)
		return
	}
	out, err := h.svc.TaxCalendar(r.Context(), claims(r), year)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) taxCompliance(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.TaxCompliance(r.Context(), claims(r), r.URL.Query().Get("period"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) taxUMKM(w http.ResponseWriter, r *http.Request) {
	year, err := strconv.Atoi(r.URL.Query().Get("year"))
	if err != nil {
		fail(w, ErrInvalid)
		return
	}
	out, err := h.svc.UMKMReport(r.Context(), claims(r), year)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

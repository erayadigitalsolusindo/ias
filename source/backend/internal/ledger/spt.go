package ledger

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
)

// W25: rekap SPT Masa PPN (A1/A2, B1/B2/B3) + PPh, dengan rekonsiliasi buku besar.
// Sumber: dokumen pajak (tidak mengubah jurnal); GL hanya dibaca sebagai pembanding.

type SPTLine struct {
	Date    string `json:"date"`
	Number  string `json:"number"`
	Partner string `json:"partner"`
	NPWP    string `json:"npwp"`
	Kind    string `json:"kind"` // normal | pengganti
	DPP     Money  `json:"dpp"`
	PPN     Money  `json:"ppn"`
}

type SPTSection struct {
	Lines []SPTLine `json:"lines"`
	Count int       `json:"count"`
	DPP   Money     `json:"dpp"`
	PPN   Money     `json:"ppn"`
}

type SPTGL struct {
	Key     string `json:"key"`
	Account string `json:"account"` // kode akun
	Name    string `json:"name"`
	Book    Money  `json:"book"` // saldo buku besar periode
	Tax     Money  `json:"tax"`  // angka rekap pajak
	Diff    Money  `json:"diff"` // book − tax
}

type SPTReport struct {
	Period         string     `json:"period"`
	OutNormal      SPTSection `json:"out_normal"`      // A1
	OutReplacement SPTSection `json:"out_replacement"` // A2
	InNormal       SPTSection `json:"in_normal"`       // B1
	InReplacement  SPTSection `json:"in_replacement"`  // B2
	InB3           SPTSection `json:"in_b3"`           // B3 (tidak dikreditkan)
	OutputPPN      Money      `json:"output_ppn"`
	InputPPN       Money      `json:"input_ppn"`
	Payable        Money      `json:"payable"`
	Withheld       Money      `json:"withheld"`
	WithheldCount  int        `json:"withheld_count"`
	Deposited      Money      `json:"deposited"`
	DepositDiff    Money      `json:"deposit_diff"`
	GL             []SPTGL    `json:"gl"`
}

func (s *Service) SPTReport(ctx context.Context, cl auth.Claims, period string) (out SPTReport, err error) {
	out.Period = strings.TrimSpace(period)
	if !periodRe.MatchString(out.Period) {
		return out, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		lines := func(q string, args ...any) (SPTSection, error) {
			sec := SPTSection{Lines: []SPTLine{}}
			rows, err := tx.Query(ctx, q, args...)
			if err != nil {
				return sec, err
			}
			defer rows.Close()
			for rows.Next() {
				var l SPTLine
				if err := rows.Scan(&l.Date, &l.Number, &l.Partner, &l.NPWP, &l.Kind, &l.DPP, &l.PPN); err != nil {
					return sec, err
				}
				sec.Lines = append(sec.Lines, l)
				sec.DPP += l.DPP
				sec.PPN += l.PPN
			}
			sec.Count = len(sec.Lines)
			return sec, rows.Err()
		}

		// Faktur keluaran: hanya dokumen aktif. Pengganti di A2, aslinya tidak lagi dihitung.
		outQ := `SELECT to_char(t.doc_date,'YYYY-MM-DD'), COALESCE(t.serial_number, i.number), t.buyer_name,
			COALESCE(t.buyer_npwp, t.buyer_nik, ''), 'normal', (t.dpp*100)::bigint, (t.ppn*100)::bigint
			FROM tax_out_invoices t JOIN sales_invoices i ON i.id = t.sales_invoice_id
			WHERE to_char(t.doc_date,'YYYY-MM')=$1 AND t.status='issued' AND t.status_code=%s ORDER BY t.doc_date, 2`
		if out.OutNormal, err = lines(fmt.Sprintf(outQ, "'00'"), out.Period); err != nil {
			return err
		}
		if out.OutReplacement, err = lines(fmt.Sprintf(outQ, "'01'"), out.Period); err != nil {
			return err
		}
		// Faktur masukan: B1 dikreditkan. Model faktur masukan belum punya penanda pengganti,
		// jadi B2 selalu kosong sampai W23 lanjutan; B3 = tidak dikreditkan.
		if out.InNormal, err = lines(`SELECT to_char(doc_date,'YYYY-MM-DD'), nsfp, seller_name, seller_npwp, 'normal',
			(dpp*100)::bigint, (ppn*100)::bigint FROM tax_in_invoices
			WHERE period=$1 AND creditable ORDER BY doc_date, nsfp`, out.Period); err != nil {
			return err
		}
		out.InReplacement = SPTSection{Lines: []SPTLine{}}
		if out.InB3, err = lines(`SELECT to_char(doc_date,'YYYY-MM-DD'), nsfp, seller_name, seller_npwp, 'tidak dikreditkan',
			(dpp*100)::bigint, (ppn*100)::bigint FROM tax_in_invoices
			WHERE period=$1 AND NOT creditable ORDER BY doc_date, nsfp`, out.Period); err != nil {
			return err
		}
		// Nota retur mengurangi keluaran pada masa nota.
		var returns Money
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM((ppn*100)::bigint),0)::bigint FROM tax_return_notes
			WHERE to_char(doc_date,'YYYY-MM')=$1`, out.Period).Scan(&returns); err != nil {
			return err
		}
		out.OutputPPN = out.OutNormal.PPN + out.OutReplacement.PPN - returns
		out.InputPPN = out.InNormal.PPN + out.InReplacement.PPN
		out.Payable = out.OutputPPN - out.InputPPN

		// PPh dipotong (slip) dan setoran non-PPN pada masa yang sama.
		if err := tx.QueryRow(ctx, `SELECT count(*), COALESCE(SUM((pph_amount*100)::bigint),0)::bigint
			FROM tax_withholding_slips WHERE period=$1`, out.Period).Scan(&out.WithheldCount, &out.Withheld); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM((amount*100)::bigint),0)::bigint FROM tax_deposits WHERE period=$1 AND tax_kind <> 'ppn'`, out.Period).Scan(&out.Deposited); err != nil {
			return err
		}
		out.DepositDiff = out.Deposited - out.Withheld

		// Rekonsiliasi akun pajak: saldo buku besar (jurnal posted) vs angka rekap.
		out.GL = []SPTGL{}
		links := []struct {
			key, kind string
			tax       Money
		}{
			{"ppn_out", "credit", out.OutputPPN},
			{"ppn_in", "debit", out.InputPPN},
			{"pph", "credit", out.Withheld},
		}
		// Akun diambil dari pengaturan penjualan/pembelian yang ada.
		acc := map[string]string{}
		rows, err := tx.Query(ctx, `SELECT 'ppn_out', tax_account_id::text FROM sales_settings WHERE company_id=$1 AND tax_account_id IS NOT NULL
			UNION ALL SELECT 'ppn_in', tax_account_id::text FROM purchase_settings WHERE company_id=$1 AND tax_account_id IS NOT NULL
			UNION ALL SELECT 'pph', pph_account_id::text FROM purchase_settings WHERE company_id=$1 AND pph_account_id IS NOT NULL`, cl.Company)
		if err != nil {
			return err
		}
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err != nil {
				rows.Close()
				return err
			}
			acc[k] = v
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, l := range links {
			id, ok := acc[l.key]
			if !ok {
				continue
			}
			var code, name string
			var book Money
			if err := tx.QueryRow(ctx, `SELECT a.code, a.name,
				COALESCE((SELECT sum(CASE WHEN $3='credit' THEN (l.credit-l.debit)*100 ELSE (l.debit-l.credit)*100 END)
					FROM journal_lines l JOIN journals j ON j.id=l.journal_id
					WHERE l.account_id=a.id AND j.status='posted' AND to_char(j.journal_date,'YYYY-MM')=$2),0)::bigint
				FROM gl_accounts a WHERE a.id=$1`, id, out.Period, l.kind).Scan(&code, &name, &book); err != nil {
				if err == pgx.ErrNoRows {
					continue
				}
				return err
			}
			out.GL = append(out.GL, SPTGL{Key: l.key, Account: code, Name: name, Book: book, Tax: l.tax, Diff: book - l.tax})
		}
		return nil
	})
	return out, err
}

func (h *Handler) sptReport(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.SPTReport(r.Context(), claims(r), r.URL.Query().Get("period"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

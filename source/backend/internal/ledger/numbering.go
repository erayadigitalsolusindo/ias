package ledger

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// Penomoran dokumen (W11): format PREFIX/TAHUN/URUT (4 digit), urutan per perusahaan+jenis+tahun.
// Awalan dapat diubah per jenis dokumen; hanya memengaruhi nomor berikutnya. Jenis dokumen transaksi
// (penjualan/pembelian) dipakai modul W13+ lewat nextNumber.

// DocTypes: jenis dokumen dan awalan bawaan, urut tampil.
var DocTypes = []struct{ Type, Prefix string }{
	{"journal", "JU"}, {"sales_quote", "QT"}, {"sales_invoice", "INV"}, {"sales_credit_note", "CN"}, {"sales_receipt", "RCV"},
	{"purchase_order", "PO"}, {"purchase_invoice", "BILL"}, {"purchase_payment", "PAY"}, {"purchase_debit_note", "DN"}, {"purchase_expense", "EXP"},
	{"stock_adjustment", "ADJ"}, {"stock_opname", "OPN"}, {"stock_transfer", "TRF"},
	{"stock_assembly", "ASM"}, {"stock_consign_in", "CSI"}, {"stock_consign_return", "CSR"}, {"stock_owner_receipt", "OWR"}, {"consign_payment", "CPY"},
	{"tax_return", "NR"}, {"tax_withholding", "BP"}, {"tax_1721a1", "A1"},
	{"fixed_asset", "FA"}, {"asset_disposal", "DSP"}, {"financing_loan", "LN"},
}

func defaultPrefix(docType string) (string, bool) {
	for _, d := range DocTypes {
		if d.Type == docType {
			return d.Prefix, true
		}
	}
	return "", false
}

// nextNumber mengambil nomor berikut dalam transaksi pemanggil (awalan = yang terakhir dipakai/diatur, atau bawaan).
func nextNumber(ctx context.Context, tx pgx.Tx, company any, docType string, year int) (string, error) {
	def, ok := defaultPrefix(docType)
	if !ok {
		return "", ErrInvalid
	}
	var prefix string
	var no int
	if err := tx.QueryRow(ctx, `INSERT INTO doc_sequences (company_id, doc_type, year, prefix, last_no)
		VALUES ($1, $2, $3, COALESCE((SELECT prefix FROM doc_sequences WHERE doc_type = $2 ORDER BY year DESC LIMIT 1), $4), 1)
		ON CONFLICT (company_id, doc_type, year) DO UPDATE SET last_no = doc_sequences.last_no + 1 RETURNING prefix, last_no`,
		company, docType, year, def).Scan(&prefix, &no); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s/%d/%04d", prefix, year, no), nil
}

type Numbering struct {
	DocType string `json:"doc_type"`
	Prefix  string `json:"prefix"`
	LastNo  int    `json:"last_no"` // urutan terakhir tahun berjalan (0 = belum ada)
}

func (s *Service) Numbering(ctx context.Context, cl auth.Claims, year int) (out []Numbering, err error) {
	err = s.co.Do(ctx, cl, "settings", "view", func(tx pgx.Tx) error {
		for _, d := range DocTypes {
			n := Numbering{DocType: d.Type, Prefix: d.Prefix}
			if err := tx.QueryRow(ctx, `SELECT COALESCE((SELECT prefix FROM doc_sequences WHERE doc_type=$1 ORDER BY year DESC LIMIT 1), $2),
				COALESCE((SELECT last_no FROM doc_sequences WHERE doc_type=$1 AND year=$3), 0)`, d.Type, d.Prefix, year).Scan(&n.Prefix, &n.LastNo); err != nil {
				return err
			}
			out = append(out, n)
		}
		return nil
	})
	return
}

func (s *Service) SetNumbering(ctx context.Context, cl auth.Claims, docType, prefix string, year int) error {
	if _, ok := defaultPrefix(docType); !ok || !prefixRe.MatchString(prefix) {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO doc_sequences (company_id, doc_type, year, prefix) VALUES ($1,$2,$3,$4)
			ON CONFLICT (company_id, doc_type, year) DO NOTHING`, cl.Company, docType, year, prefix); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE doc_sequences SET prefix=$2 WHERE doc_type=$1`, docType, prefix); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "numbering.set", "doc_sequence", docType, map[string]any{"prefix": prefix})
	})
}

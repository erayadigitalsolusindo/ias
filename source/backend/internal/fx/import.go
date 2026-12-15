package fx

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

const importMaxRows = 500

type rateRow struct{ date, code, rate, note string }

// parseRateRows membaca tempel CSV satu baris per kurs: tanggal;kode;kurs[;catatan].
// Pemisah ";" atau ","; baris judul ("tanggal;kode;kurs") dilewati.
func parseRateRows(content string) ([]rateRow, error) {
	if len(content) > 256*1024 {
		return nil, ErrImportEmpty
	}
	var rows []rateRow
	for _, raw := range strings.Split(content, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		sep := ";"
		if !strings.Contains(line, ";") {
			sep = ","
		}
		f := strings.Split(line, sep)
		if len(f) < 3 {
			return nil, ErrImportInvalid
		}
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		if _, ok := dateOf(f[0]); !ok {
			if len(rows) == 0 && (strings.Contains(strings.ToLower(f[0]), "tanggal") || strings.Contains(strings.ToLower(f[0]), "date")) {
				continue
			}
			return nil, ErrImportInvalid
		}
		note := ""
		if len(f) > 3 {
			note = f[3]
		}
		if len(note) > 300 {
			return nil, ErrImportInvalid
		}
		rows = append(rows, rateRow{f[0], strings.ToUpper(f[1]), f[2], note})
		if len(rows) > importMaxRows {
			return nil, ErrImportEmpty
		}
	}
	if len(rows) == 0 {
		return nil, ErrImportEmpty
	}
	return rows, nil
}

// ImportRatesCSV menulis banyak kurs sekaligus (satu transaksi). Kode mata uang harus aktif.
func (s *Service) ImportRatesCSV(ctx context.Context, cl auth.Claims, content string) (n int, err error) {
	rows, err := parseRateRows(content)
	if err != nil {
		return 0, err
	}
	err = s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		if err := seedCurrencies(ctx, tx, cl.Company); err != nil {
			return err
		}
		for _, r := range rows {
			if len(r.code) != 3 {
				return ErrImportInvalid
			}
			if _, err := ParseRate(r.rate); err != nil {
				return ErrImportInvalid
			}
			ok, err := CurrencyActive(ctx, tx, cl.Company, r.code)
			if err != nil {
				return err
			}
			if !ok {
				return ErrCurrency
			}
			d, _ := dateOf(r.date)
			if _, err := tx.Exec(ctx, `INSERT INTO fx_rates (code, rate_date, rate, source, note, created_by)
				VALUES ($1,$2,$3::numeric,'import',$4,$5)`, r.code, d, r.rate, r.note, cl.Account); err != nil {
				return err
			}
		}
		if err := activity.Log(ctx, tx, cl.Company, cl.Account, "fx.rate.import", "fx_rate", "csv",
			map[string]any{"rows": len(rows)}); err != nil {
			return err
		}
		n = len(rows)
		return nil
	})
	return
}

package fx

import (
	"context"
	"errors"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Kurs pajak KMK: berlaku mingguan (Senin–Minggu), dipakai PPN/PPh valas. Terpisah dari kurs akuntansi.
type TaxRate struct {
	Currency  string `json:"currency"`
	WeekStart string `json:"week_start"`
	Rate      string `json:"rate"`
	Source    string `json:"source"`
	FetchedAt string `json:"fetched_at"`
}

func (s *Service) TaxRates(ctx context.Context, code string, weeks int) (out []TaxRate, err error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if weeks <= 0 || weeks > 104 {
		weeks = 26
	}
	rows, err := s.pool.Query(ctx, `SELECT code, to_char(week_start,'YYYY-MM-DD'), rate::text, source,
		to_char(fetched_at AT TIME ZONE 'Asia/Jakarta','YYYY-MM-DD HH24:MI')
		FROM fx_tax_rates WHERE ($1 = '' OR code = $1) AND week_start >= (CURRENT_DATE - ($2::int * 7))
		ORDER BY week_start DESC, code LIMIT 500`, code, weeks)
	if err != nil {
		return nil, err
	}
	out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[TaxRate])
	if out == nil {
		out = []TaxRate{}
	}
	return
}

// TaxRateFor: kurs pajak yang berlaku pada tanggal itu (minggu terakhir yang mulai ≤ tanggal).
func TaxRateFor(ctx context.Context, q pgxQuerier, code string, date time.Time) (string, error) {
	var rate string
	err := q.QueryRow(ctx, `SELECT rate::text FROM fx_tax_rates WHERE code=$1 AND week_start <= $2::date ORDER BY week_start DESC LIMIT 1`,
		strings.ToUpper(code), date).Scan(&rate)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrRateMissing
	}
	return rate, err
}

type pgxQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

// SaveTaxRates menyimpan baris hasil impor (versi baru per kode+minggu).
func (s *Service) SaveTaxRates(ctx context.Context, rows []TaxRate, source string, by uuid.UUID) (int, error) {
	if len(rows) == 0 {
		return 0, ErrImportEmpty
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	for _, r := range rows {
		d, ok := dateOf(r.WeekStart)
		if !ok || len(r.Currency) != 3 {
			return 0, ErrImportInvalid
		}
		if _, err := ParseRate(r.Rate); err != nil {
			return 0, ErrImportInvalid
		}
		// Kurs pajak selalu berlaku mulai Senin.
		for d.Weekday() != time.Monday {
			d = d.AddDate(0, 0, -1)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO fx_tax_rates (code, week_start, rate, source, created_by)
			VALUES ($1,$2,$3::numeric,$4,$5)
			ON CONFLICT (code, week_start) DO UPDATE SET rate=$3::numeric, source=$4, fetched_at=now()`,
			r.Currency, d.Format("2006-01-02"), r.Rate, truncate(source, 200), by); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO fx_fetch_log (slot, ok, message) VALUES ('tax-kmk', true, $1)`,
		"impor kurs pajak "+strconv.Itoa(len(rows))+" baris"); err != nil {
		return 0, err
	}
	return len(rows), tx.Commit(ctx)
}

var (
	reTR  = regexp.MustCompile(`(?is)<tr[^>]*>(.*?)</tr>`)
	reTD  = regexp.MustCompile(`(?is)<t[dh][^>]*>(.*?)</t[dh]>`)
	reTag = regexp.MustCompile(`(?s)<[^>]*>`)
	reCur = regexp.MustCompile(`^[A-Z]{3}$`)
)

// ImportTax membaca kurs pajak dari HTML halaman KMK atau CSV tempelan. Baris = (kode, kurs),
// tanggal minggu diambil dari kolom tanggal bila ada, selain itu dari weekStart.
// CSV: "USD;16250,00" atau "USD;2026-01-05;16250,00" (pemisah ; atau ,).
func ImportTax(content, weekStart string) ([]TaxRate, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, ErrImportEmpty
	}
	def := weekStart
	if def == "" {
		def = time.Now().In(WIB).Format("2006-01-02")
	}
	rows := map[string]TaxRate{}
	if strings.Contains(strings.ToLower(content), "<tr") {
		for _, tr := range reTR.FindAllStringSubmatch(content, -1) {
			var cells []string
			for _, td := range reTD.FindAllStringSubmatch(tr[1], -1) {
				cells = append(cells, strings.TrimSpace(html.UnescapeString(reTag.ReplaceAllString(td[1], " "))))
			}
			code, rate, week := "", "", def
			for _, c := range cells {
				u := strings.ToUpper(strings.ReplaceAll(c, " ", ""))
				if reCur.MatchString(u) && code == "" {
					code = u
					continue
				}
				if t, ok := parseAnyDate(c); ok {
					week = t
				}
			}
			if code == "" {
				continue
			}
			for i := len(cells) - 1; i >= 0; i-- {
				if _, err := parseNumber(cells[i]); err == nil {
					rate = cells[i]
					break
				}
			}
			if r, err := parseNumber(rate); err == nil {
				rows[code] = TaxRate{Currency: code, WeekStart: week, Rate: r}
			}
		}
	} else {
		for _, line := range strings.Split(content, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			sep := ";"
			if !strings.Contains(line, ";") {
				sep = ","
			}
			f := strings.Split(line, sep)
			for i := range f {
				f[i] = strings.TrimSpace(f[i])
			}
			if len(f) < 2 {
				continue
			}
			code := strings.ToUpper(f[0])
			if !reCur.MatchString(code) {
				continue // header atau baris lain
			}
			week, raw := def, f[len(f)-1]
			for _, x := range f[1:] {
				if t, ok := parseAnyDate(x); ok {
					week = t
				}
			}
			r, err := parseNumber(raw)
			if err != nil {
				continue
			}
			rows[code] = TaxRate{Currency: code, WeekStart: week, Rate: r}
		}
	}
	if len(rows) == 0 {
		return nil, ErrImportInvalid
	}
	out := make([]TaxRate, 0, len(rows))
	for _, r := range rows {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Currency < out[j].Currency })
	return out, nil
}

var reDMY = regexp.MustCompile(`^(\d{1,2})[/-](\d{1,2})[/-](\d{4})$`)
var reYMD = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})$`)

func parseAnyDate(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if m := reYMD.FindStringSubmatch(s); m != nil {
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		return time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), true
	}
	if m := reDMY.FindStringSubmatch(s); m != nil {
		d, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		y, _ := strconv.Atoi(m[3])
		return time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC).Format("2006-01-02"), true
	}
	return "", false
}

// parseNumber menerima "16250", "16.250,00", "16,250.00", "16250.0000"; hasil dibulatkan 10 desimal.
func parseNumber(s string) (string, error) {
	s = strings.TrimSpace(strings.ReplaceAll(s, " ", ""))
	s = strings.Trim(s, "Rprp")
	if s == "" || strings.ContainsAny(s, "eEabcdfghijklmnoqstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ()") {
		return "", ErrImportInvalid
	}
	dot, comma := strings.LastIndex(s, "."), strings.LastIndex(s, ",")
	switch {
	case dot >= 0 && comma >= 0:
		if comma > dot { // 16.250,00
			s = strings.ReplaceAll(s, ".", "")
			s = strings.Replace(s, ",", ".", 1)
		} else { // 16,250.00
			s = strings.ReplaceAll(s, ",", "")
		}
	case comma >= 0:
		if len(s)-comma-1 == 3 { // 16,250 → ribuan
			s = strings.ReplaceAll(s, ",", "")
		} else {
			s = strings.Replace(s, ",", ".", 1)
		}
	}
	r, err := ParseRate(s)
	if err != nil {
		return "", err
	}
	return r.FloatString(10), nil
}

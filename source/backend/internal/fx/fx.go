// Package fx: master mata uang, tabel kurs (provider/manual/impor), kurs pajak KMK, dan adaptor provider.
// Mata uang fungsional selalu IDR; buku besar tidak berubah — kurs hanya dipakai dokumen dan selisih kurs.
package fx

import (
	"context"
	"errors"
	"log/slog"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/company"
)

var (
	ErrInvalid        = errors.New("invalid_input")
	ErrNotFound       = errors.New("not_found")
	ErrForbidden      = errors.New("forbidden")
	ErrRateMissing    = errors.New("FX_RATE_MISSING")
	ErrCurrency       = errors.New("FX_CURRENCY_INVALID")
	ErrSettings       = errors.New("FX_SETTINGS_INCOMPLETE")
	ErrImportEmpty    = errors.New("FX_IMPORT_EMPTY")
	ErrImportInvalid  = errors.New("FX_IMPORT_INVALID")
	ErrProviderNotSet = errors.New("FX_PROVIDER_NOT_CONFIGURED")
)

// WIB = Asia/Jakarta (UTC+7, tanpa DST).
var WIB = time.FixedZone("WIB", 7*3600)

// Slots = jam pengambilan kurs (WIB). Snapshot terakhir hari itu (19:00) = kurs harian resmi.
var Slots = []int{7, 10, 13, 16, 19}

type Service struct {
	pool       *pgxpool.Pool
	co         *company.Service
	prov       RateProvider
	refreshing sync.Mutex
}

func New(pool *pgxpool.Pool, co *company.Service, prov RateProvider) *Service {
	return &Service{pool: pool, co: co, prov: prov}
}

func (s *Service) Provider() RateProvider { return s.prov }

func (s *Service) SetProvider(p RateProvider) { s.prov = p }

// ParseRate menerima "16250", "16250.5", "16250.0000000001"; menolak nol, negatif, dan bentuk aneh.
func ParseRate(s string) (*big.Rat, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 32 || strings.ContainsAny(s, "eE+-, ") {
		return nil, ErrInvalid
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok || r.Sign() <= 0 {
		return nil, ErrInvalid
	}
	return r, nil
}

// MulSen = round-half-up(sen × kurs): nilai IDR (sen) dari nilai valas (sen).
func MulSen(sen int64, rate string) (int64, error) {
	r, err := ParseRate(rate)
	if err != nil {
		return 0, err
	}
	x := new(big.Rat).Mul(new(big.Rat).SetInt64(sen), r)
	return halfUp(x), nil
}

// DivSen = round-half-up(sen ÷ kurs): nilai valas (sen) dari nilai IDR (sen).
func DivSen(sen int64, rate string) (int64, error) {
	r, err := ParseRate(rate)
	if err != nil {
		return 0, err
	}
	x := new(big.Rat).Quo(new(big.Rat).SetInt64(sen), r)
	return halfUp(x), nil
}

func halfUp(x *big.Rat) int64 {
	n, d := x.Num(), x.Denom() // d selalu positif
	q, rem := new(big.Int).QuoRem(n, d, new(big.Int))
	if rem.Sign() != 0 && new(big.Int).Abs(rem).Lsh(new(big.Int).Abs(rem), 1).Cmp(d) >= 0 {
		if n.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return q.Int64()
}

func dateOf(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

// Cutoff = batas snapshot yang dianggap sah untuk tanggal itu: 19:00 WIB (kurs harian terkunci),
// atau waktu sekarang bila tanggal berjalan belum lewat 19:00.
func Cutoff(date time.Time, now time.Time) time.Time {
	lock := time.Date(date.Year(), date.Month(), date.Day(), 19, 0, 0, 0, WIB)
	if now.Before(lock) {
		return now
	}
	return lock
}

type RateResult struct {
	Currency  string `json:"currency"`
	Date      string `json:"date"`
	Rate      string `json:"rate"`
	Source    string `json:"source"`
	RateDate  string `json:"rate_date"`
	StaleDays int    `json:"stale_days"`
}

// RateFor mengambil kurs efektif: manual/impor terbaru menang; selain itu snapshot provider terakhir
// sebelum pukul 19:00 WIB. Bila tanggal itu kosong, pakai hari sebelumnya (akhir pekan/libur) + StaleDays.
func RateFor(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, code string, date time.Time, now time.Time) (RateResult, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	out := RateResult{Currency: code, Date: date.Format("2006-01-02")}
	var rateDate time.Time
	err := q.QueryRow(ctx, `
		WITH c AS (
			SELECT rate::text AS rate, source, rate_date, snapshot_at,
				row_number() OVER (PARTITION BY rate_date ORDER BY (source <> 'provider') DESC, snapshot_at DESC, id DESC) AS rn
			FROM fx_rates
			WHERE code = $1 AND rate_date <= $2::date
			  AND (source <> 'provider' OR rate_date < $2::date OR snapshot_at <= $3)
		)
		SELECT rate, source, rate_date FROM c WHERE rn = 1 ORDER BY rate_date DESC LIMIT 1`,
		code, date, Cutoff(date, now)).Scan(&out.Rate, &out.Source, &rateDate)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ErrRateMissing
	}
	if err != nil {
		return out, err
	}
	out.RateDate = rateDate.Format("2006-01-02")
	out.StaleDays = int(date.Sub(rateDate).Hours() / 24)
	if out.StaleDays < 0 {
		out.StaleDays = 0
	}
	return out, nil
}

// defaultCurrencies: daftar awal provider (33 fiat). Hanya IDR aktif; sisanya dinyalakan perusahaan.
var defaultCurrencies = []struct{ Code, Name, Symbol string }{
	{"IDR", "Rupiah Indonesia", "Rp"}, {"USD", "Dolar Amerika Serikat", "$"}, {"EUR", "Euro", "€"},
	{"JPY", "Yen Jepang", "¥"}, {"SGD", "Dolar Singapura", "S$"}, {"MYR", "Ringgit Malaysia", "RM"},
	{"CNY", "Yuan Tiongkok", "¥"}, {"HKD", "Dolar Hong Kong", "HK$"}, {"GBP", "Pound Inggris", "£"},
	{"AUD", "Dolar Australia", "A$"}, {"NZD", "Dolar Selandia Baru", "NZ$"}, {"CAD", "Dolar Kanada", "C$"},
	{"CHF", "Franc Swiss", "CHF"}, {"THB", "Baht Thailand", "฿"}, {"PHP", "Peso Filipina", "₱"},
	{"KRW", "Won Korea", "₩"}, {"INR", "Rupee India", "₹"}, {"TWD", "Dolar Taiwan", "NT$"},
	{"SAR", "Riyal Saudi", "﷼"}, {"AED", "Dirham UEA", "د.إ"}, {"BND", "Dolar Brunei", "B$"},
	{"VND", "Dong Vietnam", "₫"}, {"KHR", "Riel Kamboja", "៛"}, {"LAK", "Kip Laos", "₭"},
	{"MMK", "Kyat Myanmar", "K"}, {"PKR", "Rupee Pakistan", "₨"}, {"BDT", "Taka Bangladesh", "৳"},
	{"LKR", "Rupee Sri Lanka", "Rs"}, {"NPR", "Rupee Nepal", "₨"}, {"SEK", "Krona Swedia", "kr"},
	{"NOK", "Krone Norwegia", "kr"}, {"DKK", "Krone Denmark", "kr"}, {"RUB", "Rubel Rusia", "₽"},
}

type Currency struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Symbol   string `json:"symbol"`
	Decimals int    `json:"decimals"`
	Active   bool   `json:"active"`
}

func seedCurrencies(ctx context.Context, tx pgx.Tx, companyID uuid.UUID) error {
	for _, c := range defaultCurrencies {
		if _, err := tx.Exec(ctx, `INSERT INTO currencies (company_id, code, name, symbol, decimals, active)
			VALUES ($1,$2,$3,$4,2,$5) ON CONFLICT (company_id, code) DO NOTHING`,
			companyID, c.Code, c.Name, c.Symbol, c.Code == "IDR"); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Currencies(ctx context.Context, cl auth.Claims) (out []Currency, err error) {
	err = s.co.Do(ctx, cl, "settings", "view", func(tx pgx.Tx) error {
		if err := seedCurrencies(ctx, tx, cl.Company); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT code, name, symbol, decimals, active FROM currencies WHERE company_id=$1 ORDER BY active DESC, code`, cl.Company)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Currency])
		return err
	})
	return
}

// SetCurrencyActive menyalakan/mematikan mata uang. IDR wajib tetap aktif.
func (s *Service) SetCurrencyActive(ctx context.Context, cl auth.Claims, code string, active bool) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) != 3 || (code == "IDR" && !active) {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		if err := seedCurrencies(ctx, tx, cl.Company); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE currencies SET active=$3 WHERE company_id=$1 AND code=$2`, cl.Company, code, active); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "fx.currency", "currency", code, map[string]any{"active": active})
	})
}

// EnableCurrencyByCode dipakai layar pengaturan untuk memastikan kode tersedia saat mengisi kurs manual.
func (s *Service) EnableCurrencyByCode(ctx context.Context, cl auth.Claims, code string) error {
	return s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		if err := seedCurrencies(ctx, tx, cl.Company); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE currencies SET active=true WHERE company_id=$1 AND code=$2`, cl.Company, code)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// CurrencyActive = validasi dokumen: kode harus ada dan aktif untuk perusahaan ini.
func CurrencyActive(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, code string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT COALESCE((SELECT active FROM currencies WHERE company_id=$1 AND code=$2), false)`, companyID, code).Scan(&ok)
	return ok, err
}

type RateRow struct {
	ID       int64  `json:"id"`
	Currency string `json:"currency"`
	Date     string `json:"date"`
	Rate     string `json:"rate"`
	Source   string `json:"source"`
	Note     string `json:"note"`
	At       string `json:"at"`
}

func (s *Service) Rates(ctx context.Context, cl auth.Claims, code, from, to string) (out []RateRow, err error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) != 3 {
		return nil, ErrInvalid
	}
	if from == "" || to == "" {
		to = time.Now().In(WIB).Format("2006-01-02")
		from = time.Now().In(WIB).AddDate(0, 0, -30).Format("2006-01-02")
	}
	err = s.co.Do(ctx, cl, "settings", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, code, to_char(rate_date,'YYYY-MM-DD'), rate::text, source, note,
			to_char(snapshot_at AT TIME ZONE 'Asia/Jakarta','YYYY-MM-DD HH24:MI')
			FROM fx_rates WHERE code=$1 AND rate_date BETWEEN $2::date AND $3::date
			ORDER BY rate_date DESC, snapshot_at DESC LIMIT 500`, code, from, to)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[RateRow])
		return err
	})
	if out == nil {
		out = []RateRow{}
	}
	return
}

// PutManualRate menyimpan kurs manual/versi baru; tidak menghapus versi lama.
func (s *Service) PutManualRate(ctx context.Context, cl auth.Claims, code, date, rate, note string, importSource bool) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	d, okDate := dateOf(date)
	if len(code) != 3 || len(note) > 300 || !okDate {
		return ErrInvalid
	}
	if _, err := ParseRate(rate); err != nil {
		return err
	}
	src := "manual"
	if importSource {
		src = "import"
	}
	return s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		// FK tidak tunduk RLS: pastikan kode mata uang ada/aktif di perusahaan ini sebelum kurs dipakai dokumen.
		ok, err := CurrencyActive(ctx, tx, cl.Company, code)
		if err != nil {
			return err
		}
		if !ok {
			return ErrCurrency
		}
		if _, err := tx.Exec(ctx, `INSERT INTO fx_rates (code, rate_date, rate, source, note, created_by)
			VALUES ($1,$2,$3::numeric,$4,$5,$6)`, code, d, rate, src, strings.TrimSpace(note), cl.Account); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "fx.rate", "fx_rate", code+" "+date, map[string]any{"rate": rate, "source": src})
	})
}

// ResolveRate = kurs untuk dokumen. override kosong → tabel kurs; override manual dicatat di dokumen.
func (s *Service) ResolveRate(ctx context.Context, cl auth.Claims, code, date, override string) (cur, rate, source string, err error) {
	cur = strings.ToUpper(strings.TrimSpace(code))
	if cur == "" {
		cur = "IDR"
	}
	d, okDate := dateOf(date)
	if !okDate || len(cur) != 3 {
		return "", "", "", ErrInvalid
	}
	if cur == "IDR" {
		if override != "" && override != "1" {
			return "", "", "", ErrInvalid
		}
		return "IDR", "1", "functional", nil
	}
	err = s.co.Do(ctx, cl, "settings", "view", func(tx pgx.Tx) error {
		ok, err := CurrencyActive(ctx, tx, cl.Company, cur)
		if err != nil {
			return err
		}
		if !ok {
			return ErrCurrency
		}
		if override != "" {
			if _, err := ParseRate(override); err != nil {
				return err
			}
			rate, source = override, "manual"
			return nil
		}
		r, e := RateFor(ctx, tx, cur, d, time.Now())
		if e != nil {
			return e
		}
		rate, source = r.Rate, r.Source
		return nil
	})
	return
}

type Settings struct {
	Gain  *uuid.UUID `json:"gain_account_id"`
	Loss  *uuid.UUID `json:"loss_account_id"`
	Auto  bool       `json:"auto_fetch"`
	Ready bool       `json:"ready"`
}

func (s *Service) Settings(ctx context.Context, cl auth.Claims) (v Settings, err error) {
	v.Auto = true
	err = s.co.Do(ctx, cl, "settings", "view", func(tx pgx.Tx) error {
		e := tx.QueryRow(ctx, `SELECT gain_account_id, loss_account_id, auto_fetch FROM fx_settings WHERE company_id=$1`, cl.Company).
			Scan(&v.Gain, &v.Loss, &v.Auto)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil
		}
		return e
	})
	v.Ready = v.Gain != nil && v.Loss != nil
	return
}

func (s *Service) SaveSettings(ctx context.Context, cl auth.Claims, v Settings) error {
	return s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		for _, c := range []struct {
			id      *uuid.UUID
			classes []string
		}{{v.Gain, []string{"revenue", "other_revenue"}}, {v.Loss, []string{"expense", "other_expense"}}} {
			if c.id == nil {
				continue
			}
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM gl_accounts WHERE id=$1 AND active AND NOT is_group AND class = ANY($2))`, c.id, c.classes).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrInvalid
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO fx_settings (company_id, gain_account_id, loss_account_id, auto_fetch)
			VALUES ($1,$2,$3,$4) ON CONFLICT (company_id) DO UPDATE SET gain_account_id=$2, loss_account_id=$3, auto_fetch=$4, updated_at=now()`,
			cl.Company, v.Gain, v.Loss, v.Auto); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "fx.settings", "fx_settings", cl.Company.String(), map[string]any{"auto_fetch": v.Auto})
	})
}

func (s *Service) Fetch(ctx context.Context, date, slot string) error {
	if s.prov == nil {
		return ErrProviderNotSet
	}
	if date == "" {
		date = time.Now().In(WIB).Format("2006-01-02")
	}
	if _, ok := dateOf(date); !ok {
		return ErrInvalid
	}
	n, err := s.Snapshot(ctx, date, slot)
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	if _, e := s.pool.Exec(ctx, `INSERT INTO fx_fetch_log (slot, ok, message, requests) VALUES ($1,$2,$3,$4)`, slot, err == nil, truncate(msg, 500), n); e != nil {
		return e
	}
	return err
}

// refreshEvery: jarak minimum antar permintaan ke provider. Kuota 1.000/bulan; 5 slot + tiap jam masih muat.
const refreshEvery = time.Hour

// RefreshIfStale mengambil kurs hari ini bila pengambilan terakhir (berhasil atau gagal) sudah lebih dari
// refreshEvery. Sesudah 19:00 WIB kurs harian yang sudah ada terkunci dan tidak diganti. Gagal = cukup dicatat; pemanggil memakai tabel kurs.
func (s *Service) RefreshIfStale(ctx context.Context) {
	now := time.Now()
	if s.prov == nil || !s.refreshing.TryLock() {
		return
	}
	defer s.refreshing.Unlock()
	var fresh bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fx_fetch_log WHERE at > $1)
		OR ($2 AND EXISTS (SELECT 1 FROM fx_rates WHERE source = 'provider' AND rate_date = $3::date))`,
		now.Add(-refreshEvery), now.In(WIB).Hour() >= 19, now.In(WIB).Format("2006-01-02")).Scan(&fresh); err != nil || fresh {
		return
	}
	// Pengguna menutup halaman tidak boleh membatalkan pencatatan, nanti kuota terpakai tanpa batas.
	if err := s.Fetch(context.WithoutCancel(ctx), "", "live"); err != nil {
		slog.Warn("fx refresh gagal", "err", err)
	}
}

func (s *Service) FetchLog(ctx context.Context, limit int) (out []map[string]any, err error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `SELECT id, to_char(at AT TIME ZONE 'Asia/Jakarta','YYYY-MM-DD HH24:MI'), slot, ok, message, requests
		FROM fx_fetch_log ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (m map[string]any, err error) {
		var id int64
		var at, slot, msg string
		var ok bool
		var req int
		if err = r.Scan(&id, &at, &slot, &ok, &msg, &req); err != nil {
			return
		}
		m = map[string]any{"id": id, "at": at, "slot": slot, "ok": ok, "message": msg, "requests": req}
		return
	})
	return
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

package fx

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// RateProvider = sumber kurs. Semua nilai yang dikembalikan = IDR per 1 unit mata uang asing.
type RateProvider interface {
	Name() string
	FetchLatest(ctx context.Context) (map[string]string, error)
	FetchHistorical(ctx context.Context, date string) (map[string]string, error)
	Quota(ctx context.Context) (Quota, error)
}

type Quota struct {
	Provider  string `json:"provider"`
	Total     int    `json:"total"`
	Used      int    `json:"used"`
	Remaining int    `json:"remaining"`
	Error     string `json:"error,omitempty"`
}

// NewProvider membuat adaptor dari konfigurasi. provider kosong/"off" = tidak ada pengambilan otomatis.
func NewProvider(name, baseURL, key string, hc *http.Client) RateProvider {
	name = strings.ToLower(strings.TrimSpace(name))
	if key == "" || name == "" || name == "off" {
		return nil
	}
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	switch name {
	case "currencyapi":
		if baseURL == "" {
			baseURL = "https://api.currencyapi.com/v3"
		}
		return &apiProvider{name: "currencyapi", base: strings.TrimRight(baseURL, "/"), key: key, hc: hc, nested: true}
	case "freecurrencyapi":
		if baseURL == "" {
			baseURL = "https://api.freecurrencyapi.com/v1"
		}
		return &apiProvider{name: "freecurrencyapi", base: strings.TrimRight(baseURL, "/"), key: key, hc: hc}
	}
	return nil
}

type apiProvider struct {
	name   string
	base   string
	key    string
	hc     *http.Client
	nested bool // currencyapi v3: data[CODE].value
}

func (p *apiProvider) Name() string { return p.name }

func (p *apiProvider) get(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.base+path, nil)
	if err != nil {
		return nil, err
	}
	// Kunci di header (bukan query) supaya tidak tercatat di log akses.
	req.Header.Set("apikey", p.key)
	req.Header.Set("Accept", "application/json")
	resp, err := p.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d: %s", p.name, resp.StatusCode, truncate(strings.TrimSpace(string(body)), 200))
	}
	return body, nil
}

func (p *apiProvider) FetchLatest(ctx context.Context) (map[string]string, error) {
	body, err := p.get(ctx, "/latest?base_currency=IDR")
	if err != nil {
		return nil, err
	}
	return ParseRates(body, p.nested)
}

func (p *apiProvider) FetchHistorical(ctx context.Context, date string) (map[string]string, error) {
	body, err := p.get(ctx, "/historical?base_currency=IDR&date="+date)
	if err != nil {
		return nil, err
	}
	return ParseRates(body, p.nested)
}

func (p *apiProvider) Quota(ctx context.Context) (Quota, error) {
	q := Quota{Provider: p.name}
	body, err := p.get(ctx, "/status")
	if err != nil {
		q.Error = err.Error()
		return q, err
	}
	// freecurrencyapi: {"quotas":{"month":{"total":1000,"used":12,"remaining":988}}}
	// currencyapi v3 kurang lebih sama; ambil angka pertama yang cocok.
	var raw struct {
		Quotas map[string]struct {
			Total     int `json:"total"`
			Used      int `json:"used"`
			Remaining int `json:"remaining"`
		} `json:"quotas"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		q.Error = "respons status tidak dikenal"
		return q, nil
	}
	for _, k := range []string{"month", "months"} {
		if v, ok := raw.Quotas[k]; ok {
			q.Total, q.Used, q.Remaining = v.Total, v.Used, v.Remaining
			break
		}
	}
	return q, nil
}

// ParseRates membaca respons provider dan membalik nilai (base IDR) menjadi IDR per 1 unit asing.
// Respons skema lain ditolak supaya harga tidak pernah tersimpan dari bentuk yang salah.
func ParseRates(body []byte, nested bool) (map[string]string, error) {
	type nestedVal struct {
		Value json.Number `json:"value"`
	}
	var raw struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&raw); err != nil || len(raw.Data) == 0 {
		return nil, fmt.Errorf("respons kurs tidak dikenal")
	}
	data := raw.Data
	// /historical membungkus data per tanggal: {"data":{"2026-01-05":{"USD":…}}}. Ambil tanggal terbaru.
	dated := true
	for k := range data {
		if len(k) != 10 || k[4] != '-' || k[7] != '-' {
			dated = false
			break
		}
	}
	if dated {
		latest := ""
		for k := range data {
			if k > latest {
				latest = k
			}
		}
		var inner map[string]json.RawMessage
		if err := json.Unmarshal(data[latest], &inner); err != nil || len(inner) == 0 {
			return nil, fmt.Errorf("respons historis tidak dikenal")
		}
		data = inner
	}
	out := make(map[string]string, len(data))
	for code, v := range data {
		code = strings.ToUpper(strings.TrimSpace(code))
		if len(code) != 3 || code == "IDR" {
			continue
		}
		var num json.Number
		if nested {
			var nv nestedVal
			if err := json.Unmarshal(v, &nv); err != nil || nv.Value == "" {
				continue
			}
			num = nv.Value
		} else {
			if err := json.Unmarshal(v, &num); err != nil {
				continue
			}
		}
		val, err := num.Float64()
		if err != nil || val <= 0 || val > 1e9 {
			continue
		}
		r, err := ParseRate(fmt.Sprintf("%.10f", 1/val))
		if err != nil {
			continue
		}
		out[code] = r.FloatString(10)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("tidak ada kurs valid pada respons")
	}
	return out, nil
}

// Snapshot mengambil kurs (hari ini = latest; tanggal lampau = historical) dan menyimpannya sebagai versi baru.
func (s *Service) Snapshot(ctx context.Context, date, slot string) (int, error) {
	if s.prov == nil {
		return 0, ErrProviderNotSet
	}
	now := time.Now()
	today := now.In(WIB).Format("2006-01-02")
	var rates map[string]string
	var err error
	if date == today {
		rates, err = s.prov.FetchLatest(ctx)
	} else {
		rates, err = s.prov.FetchHistorical(ctx, date)
	}
	if err != nil {
		return 0, err
	}
	d, ok := dateOf(date)
	if !ok {
		return 0, ErrInvalid
	}
	at := snapshotAt(d, now)
	n := 0
	for code, rate := range rates {
		if _, e := s.pool.Exec(ctx, `INSERT INTO fx_rates (code, rate_date, rate, source, note, snapshot_at) VALUES ($1,$2,$3::numeric,'provider',$4,$5)`,
			code, date, rate, "otomatis "+slot, at); e != nil {
			return n, e
		}
		n++
	}
	return n, nil
}

// snapshotAt = waktu pencatatan snapshot. Tanggal lampau (isi mundur) dan pengambilan manual
// sesudah 19:00 dicatat pada 19:00 WIB tanggal itu, agar RateFor menerimanya sebagai kurs harian.
func snapshotAt(date time.Time, now time.Time) time.Time {
	lock := time.Date(date.Year(), date.Month(), date.Day(), 19, 0, 0, 0, WIB)
	if now.After(lock) {
		return lock
	}
	return now
}

// Scheduler menjalankan snapshot pada 5 slot WIB. Snapshot 19:00 menjadi kurs harian resmi (dikunci).
func (s *Service) StartScheduler(ctx context.Context) {
	if s.prov == nil {
		slog.Info("fx scheduler off (provider belum dikonfigurasi)")
		return
	}
	go func() {
		for {
			next, slot := NextSlot(time.Now(), WIB)
			slog.Info("fx scheduler menunggu", "next", next.Format(time.RFC3339), "slot", slot)
			t := time.NewTimer(time.Until(next))
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
			}
			date := next.In(WIB).Format("2006-01-02")
			if err := s.Fetch(ctx, date, slot); err != nil {
				slog.Warn("fx snapshot gagal", "slot", slot, "err", err)
			}
		}
	}()
}

// NextSlot = waktu slot berikutnya (WIB) setelah now, dan namanya.
func NextSlot(now time.Time, loc *time.Location) (time.Time, string) {
	n := now.In(loc)
	for _, h := range Slots {
		t := time.Date(n.Year(), n.Month(), n.Day(), h, 0, 0, 0, loc)
		if t.After(n) {
			return t, fmt.Sprintf("%02d:00", h)
		}
	}
	n = n.AddDate(0, 0, 1)
	return time.Date(n.Year(), n.Month(), n.Day(), Slots[0], 0, 0, 0, loc), fmt.Sprintf("%02d:00", Slots[0])
}

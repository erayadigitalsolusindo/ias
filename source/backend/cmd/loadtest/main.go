// loadtest: beban bersamaan baca-saja terhadap API (W37). Tidak menulis data.
//
//	LOADTEST_PASSWORD=... go run ./cmd/loadtest -base http://localhost:8084 -email penguji@example.test -c 20 -d 30s
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"time"
)

type target struct {
	name, method, path, body string
}

type stat struct {
	mu   sync.Mutex
	lat  []time.Duration
	errs int
}

func main() {
	base := flag.String("base", "http://localhost:8083", "alamat API")
	email := flag.String("email", "", "email akun uji")
	conc := flag.Int("c", 20, "jumlah pengguna bersamaan")
	dur := flag.Duration("d", 30*time.Second, "lama uji")
	flag.Parse()
	pass := os.Getenv("LOADTEST_PASSWORD") // sandi lewat env, bukan argumen
	if *email == "" || pass == "" {
		fmt.Fprintln(os.Stderr, "isi -email dan env LOADTEST_PASSWORD")
		os.Exit(2)
	}
	cli := &http.Client{Timeout: 60 * time.Second}
	b, _ := json.Marshal(map[string]string{"email": *email, "password": pass})
	resp, err := cli.Post(*base+"/api/auth/login", "application/json", bytes.NewReader(b))
	if err != nil {
		fmt.Fprintln(os.Stderr, "login:", err)
		os.Exit(1)
	}
	var lr struct {
		Access string `json:"access_token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&lr)
	resp.Body.Close()
	if lr.Access == "" {
		fmt.Fprintln(os.Stderr, "login gagal, status", resp.StatusCode)
		os.Exit(1)
	}
	y := time.Now().Year()
	from, to := fmt.Sprintf("%d-01-01", y), fmt.Sprintf("%d-12-31", y)
	targets := []target{
		{"akun", "GET", "/api/accounts", ""},
		{"daftar jurnal", "GET", "/api/journals", ""},
		{"neraca saldo", "GET", "/api/reports/trial-balance?from=" + from + "&to=" + to, ""},
		{"laba rugi", "GET", "/api/reports/income?from=" + from + "&to=" + to, ""},
		{"neraca", "GET", "/api/reports/balance-sheet?as_of=" + to, ""},
		{"anggaran", "GET", fmt.Sprintf("/api/reports/budget?year=%d&through=12", y), ""},
		{"perubahan ekuitas", "GET", "/api/reports/equity-changes?from=" + from + "&to=" + to, ""},
		{"daftar aset", "GET", "/api/assets/register?as_of=" + to, ""},
		{"laporan kustom", "POST", "/api/reports/custom/run", fmt.Sprintf(`{"from":%q,"to":%q,"group_by":"month"}`, from, to)},
	}
	stats := make([]*stat, len(targets))
	for i := range stats {
		stats[i] = &stat{}
	}
	end := time.Now().Add(*dur)
	var wg sync.WaitGroup
	for u := 0; u < *conc; u++ {
		wg.Add(1)
		go func(u int) {
			defer wg.Done()
			for i := u; time.Now().Before(end); i++ {
				k := i % len(targets)
				t, st := targets[k], stats[k]
				req, _ := http.NewRequest(t.method, *base+t.path, bytes.NewBufferString(t.body))
				req.Header.Set("Authorization", "Bearer "+lr.Access)
				if t.body != "" {
					req.Header.Set("Content-Type", "application/json")
				}
				t0 := time.Now()
				r, err := cli.Do(req)
				ok := err == nil && r.StatusCode == 200
				if err == nil {
					_, _ = io.Copy(io.Discard, r.Body)
					r.Body.Close()
				}
				st.mu.Lock()
				st.lat = append(st.lat, time.Since(t0))
				if !ok {
					st.errs++
				}
				st.mu.Unlock()
			}
		}(u)
	}
	wg.Wait()
	fmt.Printf("%d pengguna, %s\n%-20s %7s %6s %9s %9s %9s\n", *conc, *dur, "endpoint", "n", "galat", "p50", "p95", "maks")
	bad := 0
	for i, t := range targets {
		l := stats[i].lat
		sort.Slice(l, func(a, b int) bool { return l[a] < l[b] })
		if len(l) == 0 {
			continue
		}
		pct := func(p float64) time.Duration { return l[min(len(l)-1, int(p*float64(len(l))))] }
		fmt.Printf("%-20s %7d %6d %9s %9s %9s\n", t.name, len(l), stats[i].errs, pct(.5).Round(time.Millisecond), pct(.95).Round(time.Millisecond), l[len(l)-1].Round(time.Millisecond))
		bad += stats[i].errs
	}
	if bad > 0 {
		os.Exit(1)
	}
}

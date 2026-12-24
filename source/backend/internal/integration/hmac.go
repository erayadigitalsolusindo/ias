package integration

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"siak/internal/auth"
)

// Tanda tangan permintaan: hex(HMAC-SHA256(secret, ts "\n" METHOD "\n" RequestURI "\n" sha256hex(body))).
// Header: X-Siak-Key, X-Siak-Timestamp (detik unix, toleransi ±5 menit), X-Siak-Signature.
func sign(secret, ts, method, uri string, body []byte) string {
	h := sha256.Sum256(body)
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "\n" + method + "\n" + uri + "\n" + hex.EncodeToString(h[:])))
	return hex.EncodeToString(m.Sum(nil))
}

const skew = 5 * time.Minute

type apiKey struct{ Company, Key uuid.UUID }
type ctxKey struct{}

func fromCtx(ctx context.Context) apiKey { k, _ := ctx.Value(ctxKey{}).(apiKey); return k }

type window struct {
	start int64
	n     int
}

// limiter: cadangan di memori bila Redis tak tersedia (per instance).
type limiter struct {
	mu sync.Mutex
	m  map[uuid.UUID]*window
}

func (l *limiter) allow(id uuid.UUID, max int, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[uuid.UUID]*window{}
	}
	min := now.Unix() / 60
	w := l.m[id]
	if w == nil || w.start != min {
		w = &window{start: min}
		l.m[id] = w
	}
	w.n++
	return w.n <= max
}

// allow: Redis (INCR per kunci per menit) agar batas berlaku lintas instance; gagal Redis → jatuh ke penghitung memori.
func (s *Service) allow(ctx context.Context, id uuid.UUID, max int) bool {
	if s.rdb != nil {
		k := "rl:" + id.String() + ":" + strconv.FormatInt(time.Now().Unix()/60, 10)
		pipe := s.rdb.Pipeline()
		incr := pipe.Incr(ctx, k)
		pipe.Expire(ctx, k, 2*time.Minute)
		if _, err := pipe.Exec(ctx); err == nil {
			return incr.Val() <= int64(max)
		}
	}
	return s.lim.allow(id, max, time.Now())
}

func apiErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(`{"error":"` + msg + `"}`))
}

// RequireKey memverifikasi kunci + HMAC + IP + scope + batas laju. Semua kegagalan identitas memberi 401 yang sama (tanpa membocorkan penyebab).
func (s *Service) RequireKey(scope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			unauthorized := func() { apiErr(w, http.StatusUnauthorized, "invalid_credentials") }
			keyID, ts, sig := r.Header.Get("X-Siak-Key"), r.Header.Get("X-Siak-Timestamp"), r.Header.Get("X-Siak-Signature")
			sec, err := strconv.ParseInt(ts, 10, 64)
			if keyID == "" || sig == "" || err != nil || time.Since(time.Unix(sec, 0)).Abs() > skew {
				unauthorized()
				return
			}
			var (
				id, company, creator uuid.UUID
				sealed      []byte
				scopes, ips []string
				rate        int
			)
			err = s.pool.QueryRow(r.Context(), `SELECT id, company_id, created_by, secret_sealed, scopes, allowed_ips, rate_per_min FROM api_key_lookup($1)`, keyID).
				Scan(&id, &company, &creator, &sealed, &scopes, &ips, &rate)
			if err != nil {
				unauthorized()
				return
			}
			secret, err := auth.Open(s.secret, sealed)
			if err != nil {
				unauthorized()
				return
			}
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
			if err != nil {
				apiErr(w, http.StatusRequestEntityTooLarge, "invalid_input")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			if !hmac.Equal([]byte(sign(string(secret), ts, r.Method, r.URL.RequestURI(), body)), []byte(sig)) {
				unauthorized()
				return
			}
			if !ipAllowed(ips, r.RemoteAddr) {
				apiErr(w, http.StatusForbidden, "ip_not_allowed")
				return
			}
			if !slices.Contains(scopes, scope) {
				apiErr(w, http.StatusForbidden, "insufficient_scope")
				return
			}
			if !s.allow(r.Context(), id, rate) {
				w.Header().Set("Retry-After", "60")
				apiErr(w, http.StatusTooManyRequests, "rate_limited")
				return
			}
			_, _ = s.pool.Exec(r.Context(), `SELECT api_key_touch($1)`, id)
			ctx := context.WithValue(r.Context(), ctxKey{}, apiKey{Company: company, Key: id})
			ctx = auth.WithClaims(ctx, auth.Claims{Account: creator, Company: company, Scopes: strings.Join(scopes, " ")})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// requireHR memverifikasi permintaan server Eraya HR: tanda tangan sama dengan kunci API, X-Siak-Key = "hr", rahasianya SSO_CLIENT_SECRET.
func (s *Service) requireHR(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.hr == "" {
			apiErr(w, http.StatusNotFound, "not_found")
			return
		}
		ts := r.Header.Get("X-Siak-Timestamp")
		sec, err := strconv.ParseInt(ts, 10, 64)
		if r.Header.Get("X-Siak-Key") != "hr" || err != nil || time.Since(time.Unix(sec, 0)).Abs() > skew {
			apiErr(w, http.StatusUnauthorized, "invalid_credentials")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20)) // whitelabel memuat gambar
		if err != nil {
			apiErr(w, http.StatusRequestEntityTooLarge, "invalid_input")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		if !hmac.Equal([]byte(sign(s.hr, ts, r.Method, r.URL.RequestURI(), body)), []byte(r.Header.Get("X-Siak-Signature"))) {
			apiErr(w, http.StatusUnauthorized, "invalid_credentials")
			return
		}
		next.ServeHTTP(w, r)
	})
}

var errBlockedIP = errors.New("blocked address")

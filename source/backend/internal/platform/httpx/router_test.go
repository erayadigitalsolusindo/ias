package httpx

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func TestHealthz(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{{nil, 200}, {errors.New("down"), 503}} {
		rec := httptest.NewRecorder()
		NewRouter(fakeDB{tc.err}, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		if rec.Code != tc.want {
			t.Fatalf("err=%v: got %d want %d", tc.err, rec.Code, tc.want)
		}
	}
}


// IP dipakai daftar IP kunci API dan pembatas laju: header kiriman klien tidak boleh menentukannya.
func TestClientIP(t *testing.T) {
	const cdn = "173.245.48.0/20"
	for _, tc := range []struct {
		name, peer, xff, want string
		proxies               []string
	}{
		{"langsung", "9.9.9.9:5", "1.2.3.4", "9.9.9.9", nil},
		{"tanpa header", "127.0.0.1:5", "", "127.0.0.1", nil},
		{"proxy lokal", "127.0.0.1:5", "1.2.3.4", "1.2.3.4", nil},
		{"palsu lewat proxy", "127.0.0.1:5", "6.6.6.6, 1.2.3.4", "1.2.3.4", nil},
		{"klien LAN", "127.0.0.1:5", "192.168.1.7", "192.168.1.7", nil},
		{"lewat CDN", "127.0.0.1:5", "6.6.6.6, 1.2.3.4, 173.245.48.9", "1.2.3.4", []string{cdn}},
	} {
		r := httptest.NewRequest(http.MethodGet, "/ip", nil)
		r.RemoteAddr = tc.peer
		r.Header.Set("True-Client-IP", "6.6.6.6")
		r.Header.Set("X-Real-IP", "6.6.6.6")
		if tc.xff != "" {
			r.Header.Set("X-Forwarded-For", tc.xff)
		}
		rec := httptest.NewRecorder()
		NewRouter(fakeDB{}, tc.proxies, func(m chi.Router) {
			m.Get("/ip", func(w http.ResponseWriter, r *http.Request) {
				host, _, err := net.SplitHostPort(r.RemoteAddr)
				if err != nil {
					t.Errorf("%s: %v", tc.name, err)
				}
				_, _ = w.Write([]byte(host))
			})
		}).ServeHTTP(rec, r)
		if rec.Body.String() != tc.want {
			t.Errorf("%s: %q, seharusnya %q", tc.name, rec.Body, tc.want)
		}
	}
}

func TestReadyz(t *testing.T) {
	ok := func(context.Context) error { return nil }
	bad := func(context.Context) error { return errors.New("redis down") }
	for _, tc := range []struct {
		checks map[string]func(context.Context) error
		want   int
	}{{map[string]func(context.Context) error{"db": ok, "redis": ok}, 200}, {map[string]func(context.Context) error{"db": ok, "redis": bad}, 503}} {
		rec := httptest.NewRecorder()
		NewRouter(fakeDB{}, nil, Ready(tc.checks)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if rec.Code != tc.want || (tc.want == 503 && strings.Contains(rec.Body.String(), "redis")) {
			t.Fatalf("got %d %s", rec.Code, rec.Body)
		}
	}
}

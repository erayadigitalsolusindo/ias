package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func TestHealthz(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{{nil, 200}, {errors.New("down"), 503}} {
		rec := httptest.NewRecorder()
		NewRouter(fakeDB{tc.err}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		if rec.Code != tc.want {
			t.Fatalf("err=%v: got %d want %d", tc.err, rec.Code, tc.want)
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
		NewRouter(fakeDB{}, Ready(tc.checks)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if rec.Code != tc.want || (tc.want == 503 && strings.Contains(rec.Body.String(), "redis")) {
			t.Fatalf("got %d %s", rec.Code, rec.Body)
		}
	}
}

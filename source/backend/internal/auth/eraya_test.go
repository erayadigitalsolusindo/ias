package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"siak/internal/config"
)

// Tombol "Masuk dengan Google" = SSO biasa + petunjuk metode=google; nilai lain tidak diteruskan.
func TestErayaStartMetode(t *testing.T) {
	var issuer *httptest.Server
	issuer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"issuer":%q,"authorization_endpoint":"%s/oauth/authorize","token_endpoint":"%s/oauth/token","jwks_uri":"%s/jwks"}`, issuer.URL, issuer.URL, issuer.URL, issuer.URL)
	}))
	defer issuer.Close()
	e := NewEraya(config.Config{SSOIssuer: issuer.URL, SSOClientID: "siak", SecretKey: make([]byte, 32), WebBaseURL: "http://x"})
	for in, want := range map[string]string{"": "", "?metode=google": "google", "?metode=lain": ""} {
		w := httptest.NewRecorder()
		e.start(w, httptest.NewRequest("GET", "/auth/eraya/start"+in, nil), nil)
		u, err := url.Parse(w.Header().Get("Location"))
		if err != nil || w.Code != http.StatusFound || u.Path != "/oauth/authorize" {
			t.Fatalf("%q: kode %d, lokasi %v (%v)", in, w.Code, u, err)
		}
		if q := u.Query(); q.Get("metode") != want || q.Get("code_challenge") == "" || q.Get("state") == "" {
			t.Errorf("%q: query %v", in, q)
		}
	}
}

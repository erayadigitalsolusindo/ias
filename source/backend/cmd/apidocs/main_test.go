package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"siak/internal/auth"
	"siak/internal/billing"
	"siak/internal/company"
	"siak/internal/fx"
	"siak/internal/group"
	"siak/internal/integration"
	"siak/internal/ledger"
	"siak/internal/operator"
	"siak/internal/platform/httpx"
)

// Referensi API harus sama dengan kode: berkas hasil pembangkit terbaru, dan setiap rute yang dipasang server tercantum.
func TestDocsUpToDate(t *testing.T) {
	want, err := generate("../..")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../" + outFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n"))) {
		t.Error("apidocs.gen.json usang; jalankan: go run ./cmd/apidocs")
	}
	var d Docs
	if err := json.Unmarshal(want, &d); err != nil {
		t.Fatal(err)
	}
	doc := map[string]bool{}
	for _, e := range d.Endpoints {
		doc[e.Method+" "+e.Path] = true
	}
	ah := auth.NewHandler(nil, nil, nil)
	// Pemasangan yang sama dengan cmd/api; handler tidak dipanggil, jadi service boleh kosong.
	r := httpx.NewRouter(nil, nil, httpx.Ready(nil), ah.Routes, company.NewHandler(nil, ah).Routes, ledger.NewHandler(ledger.New(nil), ah).Routes,
		integration.NewHandler(integration.New(nil, nil, ledger.New(nil), nil, nil), ah).Routes, group.NewHandler(nil, ah).Routes,
		operator.NewHandler(nil, ah).Routes, fx.NewHandler(nil, ah, nil).Routes, billing.NewHandler(nil, ah).Routes).(chi.Routes)
	n := 0
	err = chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		n++
		if k := method + " " + strings.TrimSuffix(route, "/"); !doc[k] {
			t.Errorf("rute tidak terdokumentasi: %s", k)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != len(doc)-2 { // dua rute /auth/eraya/* hanya dipasang bila SSO dikonfigurasi
		t.Errorf("server memasang %d rute, dokumentasi memuat %d", n, len(doc))
	}
}

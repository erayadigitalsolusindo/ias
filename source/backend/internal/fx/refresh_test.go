package fx

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"siak/internal/db"
)

type fakeProvider struct {
	calls int
	err   error
}

func (p *fakeProvider) Name() string { return "fake" }
func (p *fakeProvider) FetchLatest(context.Context) (map[string]string, error) {
	p.calls++
	return map[string]string{"ZZZ": "123"}, p.err
}
func (p *fakeProvider) FetchHistorical(context.Context, string) (map[string]string, error) {
	return nil, ErrInvalid
}
func (p *fakeProvider) Quota(context.Context) (Quota, error) { return Quota{}, nil }

// Laporan yang dibuka berulang kali hanya boleh memanggil provider sekali per jam, juga saat provider gagal.
func TestRefreshIfStale(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	if err := db.Migrate(ctx, ownerDSN); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	owner, err := db.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	for _, fail := range []error{nil, errors.New("provider mati")} {
		if _, err := owner.Exec(ctx, `DELETE FROM fx_fetch_log`); err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(ctx, `DELETE FROM fx_rates WHERE source='provider' AND rate_date=$1`, time.Now().In(WIB).Format("2006-01-02")); err != nil {
			t.Fatal(err)
		}
		p := &fakeProvider{err: fail}
		s := New(pool, nil, p)
		s.RefreshIfStale(ctx)
		s.RefreshIfStale(ctx)
		if p.calls != 1 {
			t.Fatalf("panggilan provider (galat %v): %d, seharusnya 1", fail, p.calls)
		}
	}
	New(pool, nil, nil).RefreshIfStale(ctx) // tanpa provider: tidak panik
}

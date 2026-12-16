package company

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
	"siak/internal/config"
	"siak/internal/db"
)

// Needs PostgreSQL (TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL); skipped otherwise.
func TestDeleteCompany(t *testing.T) {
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
	cap := &capture{}
	cfg := config.Config{SecretKey: make([]byte, 32), WebBaseURL: "http://x"}
	as := auth.New(pool, cap, cfg)
	e := &env{t: t, ctx: ctx, pool: pool, auth: as, svc: New(pool, as, cap, cfg), mail: cap, sfx: time.Now().Format("150405.000000")}
	old := webhookWait
	webhookWait = time.Second
	defer func() { webhookWait = old }()

	a, _ := e.user("a")
	b, _ := e.user("b")
	a1 := e.create(a, "Perusahaan Hapus")
	b1 := e.create(b, "Perusahaan Aman")
	seed := func(company uuid.UUID, withHook bool) {
		err := db.WithCompany(ctx, pool, company, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `INSERT INTO gl_accounts (company_id, code, name, class) VALUES ($1,'1000','Kas','asset')`, company); err != nil {
				return err
			}
			if !withHook {
				return nil
			}
			_, err := tx.Exec(ctx, `INSERT INTO webhook_endpoints (id, company_id, url, secret_sealed, events) VALUES ($1,$2,'https://arus.example/hook','\x00',ARRAY['company.deleted'])`, uuid.New(), company)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	seed(a1.Company, true)
	seed(b1.Company, false)
	count := func(company uuid.UUID, q string) (n int) {
		if err := db.WithCompany(ctx, pool, company, func(tx pgx.Tx) error { return tx.QueryRow(ctx, q).Scan(&n) }); err != nil {
			t.Fatal(err)
		}
		return n
	}

	_, err = e.svc.Delete(ctx, a1, "salah nama", false)
	is(t, err, ErrInvalid, "nama konfirmasi salah")
	_, err = e.svc.Delete(ctx, auth.Claims{Account: b.Account, Session: b.Session, Company: a1.Company}, "Perusahaan Hapus", false)
	is(t, err, ErrForbidden, "bukan anggota")
	api := a1
	api.Scopes = "journal:read"
	_, err = e.svc.Delete(ctx, api, "Perusahaan Hapus", false)
	is(t, err, ErrForbidden, "kunci API")

	// Tidak ada worker: webhook tak terkirim -> ditolak, tetapi peristiwa hanya dibuat sekali walau diulang.
	_, err = e.svc.Delete(ctx, a1, "Perusahaan Hapus", false)
	is(t, err, ErrWebhookPending, "webhook belum terkirim")
	_, err = e.svc.Delete(ctx, a1, "Perusahaan Hapus", false)
	is(t, err, ErrWebhookPending, "ulang")
	if n := count(a1.Company, `SELECT count(*) FROM webhook_deliveries WHERE event = 'company.deleted'`); n != 1 {
		t.Fatalf("peristiwa company.deleted = %d, want 1", n)
	}

	if _, err = e.svc.Delete(ctx, a1, "Perusahaan Hapus", true); err != nil {
		t.Fatal(err)
	}
	var left int
	pool.QueryRow(ctx, `SELECT count(*) FROM companies WHERE id = $1`, a1.Company).Scan(&left)
	if left != 0 {
		t.Fatal("perusahaan masih ada")
	}
	if n := count(a1.Company, `SELECT count(*) FROM gl_accounts`) + count(a1.Company, `SELECT count(*) FROM activity_log`) + count(a1.Company, `SELECT count(*) FROM webhook_endpoints`); n != 0 {
		t.Fatalf("sisa data perusahaan terhapus: %d baris", n)
	}
	if n := count(b1.Company, `SELECT count(*) FROM gl_accounts`); n != 1 {
		t.Fatalf("data perusahaan lain berubah: %d", n)
	}
	if l, _ := e.svc.List(ctx, a.Account); len(l) != 0 {
		t.Fatalf("A masih melihat %+v", l)
	}
}

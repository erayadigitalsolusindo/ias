// Package integration: API publik (kunci API + tanda tangan HMAC + whitelist IP), webhook keluar, portal developer (FR-API-01/02).
package integration

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/ledger"
)

var (
	ErrInvalid  = errors.New("invalid_input")
	ErrNotFound = errors.New("not_found")
	ErrLimit    = errors.New("limit_reached")
)

var (
	Scopes = []string{"journal:write", "journal:read", "master:read", "sales:read", "sales:write", "purchase:read", "banking:read", "reports:read", "members:write", "roles:write"}
	Events = append(activity.WebhookEvents(), "ping")
)

const maxKeys, maxEndpoints = 20, 10

type Service struct {
	pool   *pgxpool.Pool
	co     *company.Service
	led    *ledger.Service
	secret []byte
	hr     string // SSO_CLIENT_SECRET bila SSO_PROVIDER=hr; kosong = perusahaan tidak bisa dibuat dari HR
	rdb    *redis.Client // nil = batas laju di memori (uji/dev satu instance)
	lim    limiter
}

func New(pool *pgxpool.Pool, co *company.Service, led *ledger.Service, secret []byte, rdb *redis.Client) *Service {
	return &Service{pool: pool, co: co, led: led, secret: secret, rdb: rdb}
}

// EnableHR membuka pembuatan dan penautan perusahaan dari Eraya HR.
func (s *Service) EnableHR(clientSecret string) { s.hr = clientSecret }

func (s *Service) HREnabled() bool { return s.hr != "" }

const hrKeyName = "Eraya HR (otomatis)"

// PutHRCompany: lihat company.PutHRCompany. Bila HR belum memegang kunci API perusahaan ini, diterbitkan satu; kunci otomatis
// sebelumnya dicabut, karena permintaan ulang berarti jawaban yang lama tidak sampai.
func (s *Service) PutHRCompany(ctx context.Context, hrID uuid.UUID, in company.APICompanyInput) (company.APICompany, error) {
	co, err := s.co.PutHRCompany(ctx, hrID, in)
	if err != nil || in.CompanyID != nil {
		return co, err
	}
	keyID, secret := randStr("sk_", 12), randStr("ss_", 32)
	sealed, err := auth.Seal(s.secret, []byte(secret))
	if err != nil {
		return co, err
	}
	scopes := []string{"journal:write", "journal:read", "master:read", "members:write", "roles:write"}
	err = s.co.System(ctx, co.ID, func(tx pgx.Tx) error {
		owner, err := s.co.HROwner(ctx, tx, co.ID)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE api_keys SET revoked_at = now() WHERE company_id = $1 AND name = $2 AND revoked_at IS NULL`, co.ID, hrKeyName); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO api_keys (id, company_id, name, key_id, secret_sealed, scopes, allowed_ips, rate_per_min, created_by) VALUES ($1,$2,$3,$4,$5,$6,'{}',120,$7)`,
			uuid.New(), co.ID, hrKeyName, keyID, sealed, scopes, owner); err != nil {
			return err
		}
		return activity.Log(ctx, tx, co.ID, uuid.Nil, "api_key.create", "api_key", keyID, map[string]any{"name": hrKeyName, "scopes": scopes, "ips": 0})
	})
	co.KeyID, co.Secret = keyID, secret
	return co, err
}

type KeyInput struct {
	Name       string   `json:"name"`
	Scopes     []string `json:"scopes"`
	AllowedIPs []string `json:"allowed_ips"`
	RatePerMin int      `json:"rate_per_min"`
}

type Key struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	KeyID      string     `json:"key_id"`
	Scopes     []string   `json:"scopes"`
	AllowedIPs []string   `json:"allowed_ips"`
	RatePerMin int        `json:"rate_per_min"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	Secret     string     `json:"secret,omitempty"` // hanya saat dibuat
}

func (in *KeyInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.RatePerMin == 0 {
		in.RatePerMin = 120
	}
	if in.Name == "" || len(in.Name) > 100 || in.RatePerMin < 1 || in.RatePerMin > 6000 || len(in.Scopes) == 0 || len(in.AllowedIPs) > 20 {
		return ErrInvalid
	}
	for _, sc := range in.Scopes {
		if !slices.Contains(Scopes, sc) {
			return ErrInvalid
		}
	}
	for i, ip := range in.AllowedIPs {
		ip = strings.TrimSpace(ip)
		in.AllowedIPs[i] = ip
		if _, _, err := net.ParseCIDR(ip); err != nil && net.ParseIP(ip) == nil {
			return ErrInvalid
		}
	}
	if in.AllowedIPs == nil {
		in.AllowedIPs = []string{}
	}
	return nil
}

// ipAllowed: daftar kosong = semua IP diizinkan; isi = IP tunggal atau CIDR.
func ipAllowed(list []string, remote string) bool {
	if len(list) == 0 {
		return true
	}
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	for _, e := range list {
		if _, n, err := net.ParseCIDR(e); err == nil && n.Contains(ip) {
			return true
		}
		if p := net.ParseIP(e); p != nil && p.Equal(ip) {
			return true
		}
	}
	return false
}

func randStr(prefix string, n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return prefix + base64.RawURLEncoding.EncodeToString(b)
}

const keyCols = `id, name, key_id, scopes, allowed_ips, rate_per_min, created_at, last_used_at, revoked_at`

func scanKey(r pgx.CollectableRow) (k Key, err error) {
	err = r.Scan(&k.ID, &k.Name, &k.KeyID, &k.Scopes, &k.AllowedIPs, &k.RatePerMin, &k.CreatedAt, &k.LastUsedAt, &k.RevokedAt)
	return
}

func (s *Service) Keys(ctx context.Context, cl auth.Claims) (out []Key, err error) {
	err = s.co.Do(ctx, cl, "settings", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+keyCols+` FROM api_keys WHERE company_id = $1 ORDER BY created_at DESC`, cl.Company)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, scanKey)
		return err
	})
	if out == nil {
		out = []Key{}
	}
	return
}

// CreateKey mengembalikan rahasia sekali ini saja; di DB hanya tersimpan terenkripsi (server perlu membacanya untuk memverifikasi HMAC).
func (s *Service) CreateKey(ctx context.Context, cl auth.Claims, in KeyInput) (k Key, err error) {
	if err = in.normalize(); err != nil {
		return
	}
	secret := randStr("ss_", 32)
	sealed, err := auth.Seal(s.secret, []byte(secret))
	if err != nil {
		return
	}
	k.ID, k.KeyID = uuid.New(), randStr("sk_", 12)
	err = s.co.Do(ctx, cl, "settings", "approve", func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM api_keys WHERE company_id = $1 AND revoked_at IS NULL`, cl.Company).Scan(&n); err != nil {
			return err
		}
		if n >= maxKeys {
			return ErrLimit
		}
		if _, err := tx.Exec(ctx, `INSERT INTO api_keys (id, company_id, name, key_id, secret_sealed, scopes, allowed_ips, rate_per_min, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			k.ID, cl.Company, in.Name, k.KeyID, sealed, in.Scopes, in.AllowedIPs, in.RatePerMin, cl.Account); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "api_key.create", "api_key", k.KeyID, map[string]any{"name": in.Name, "scopes": in.Scopes, "ips": len(in.AllowedIPs)})
	})
	if err == nil {
		k.Name, k.Scopes, k.AllowedIPs, k.RatePerMin, k.Secret = in.Name, in.Scopes, in.AllowedIPs, in.RatePerMin, secret
	}
	return
}

func (s *Service) UpdateKey(ctx context.Context, cl auth.Claims, id uuid.UUID, in KeyInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	return s.co.Do(ctx, cl, "settings", "approve", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE api_keys SET name=$3, scopes=$4, allowed_ips=$5, rate_per_min=$6 WHERE id=$1 AND company_id=$2 AND revoked_at IS NULL`,
			id, cl.Company, in.Name, in.Scopes, in.AllowedIPs, in.RatePerMin)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "api_key.update", "api_key", id.String(), map[string]any{"scopes": in.Scopes, "ips": in.AllowedIPs})
	})
}

func (s *Service) RevokeKey(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "settings", "approve", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE api_keys SET revoked_at = now() WHERE id=$1 AND company_id=$2 AND revoked_at IS NULL`, id, cl.Company)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "api_key.revoke", "api_key", id.String(), map[string]any{})
	})
}

type KeyCompany struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// KeyCompany = perusahaan pemilik kunci API; sistem luar memakainya untuk menunjukkan ke buku mana jurnalnya masuk.
func (s *Service) KeyCompany(ctx context.Context, company uuid.UUID) (k KeyCompany, err error) {
	err = s.pool.QueryRow(ctx, `SELECT id, name FROM companies WHERE id = $1`, company).Scan(&k.ID, &k.Name)
	return
}

// ---- webhook endpoints ----

type EndpointInput struct {
	URL    string   `json:"url"`
	Events []string `json:"events"`
	Active *bool    `json:"active"`
}

type Endpoint struct {
	ID        uuid.UUID `json:"id"`
	URL       string    `json:"url"`
	Events    []string  `json:"events"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	Secret    string    `json:"secret,omitempty"` // hanya saat dibuat
}

func (in *EndpointInput) normalize() error {
	in.URL = strings.TrimSpace(in.URL)
	u, err := url.Parse(in.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(in.URL) > 500 || len(in.Events) == 0 {
		return ErrInvalid
	}
	for _, e := range in.Events {
		if !slices.Contains(Events, e) {
			return ErrInvalid
		}
	}
	return nil
}

func (s *Service) Endpoints(ctx context.Context, cl auth.Claims) (out []Endpoint, err error) {
	err = s.co.Do(ctx, cl, "settings", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, url, events, active, created_at FROM webhook_endpoints WHERE company_id = $1 ORDER BY created_at DESC`, cl.Company)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (e Endpoint, err error) {
			err = r.Scan(&e.ID, &e.URL, &e.Events, &e.Active, &e.CreatedAt)
			return
		})
		return err
	})
	if out == nil {
		out = []Endpoint{}
	}
	return
}

func (s *Service) CreateEndpoint(ctx context.Context, cl auth.Claims, in EndpointInput) (e Endpoint, err error) {
	if err = in.normalize(); err != nil {
		return
	}
	secret := randStr("whsec_", 32)
	sealed, err := auth.Seal(s.secret, []byte(secret))
	if err != nil {
		return
	}
	e = Endpoint{ID: uuid.New(), URL: in.URL, Events: in.Events, Active: true, CreatedAt: time.Now(), Secret: secret}
	err = s.co.Do(ctx, cl, "settings", "approve", func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM webhook_endpoints WHERE company_id = $1`, cl.Company).Scan(&n); err != nil {
			return err
		}
		if n >= maxEndpoints {
			return ErrLimit
		}
		if _, err := tx.Exec(ctx, `INSERT INTO webhook_endpoints (id, company_id, url, secret_sealed, events) VALUES ($1,$2,$3,$4,$5)`, e.ID, cl.Company, in.URL, sealed, in.Events); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "webhook.create", "webhook", e.ID.String(), map[string]any{"url": in.URL, "events": in.Events})
	})
	return
}

func (s *Service) UpdateEndpoint(ctx context.Context, cl auth.Claims, id uuid.UUID, in EndpointInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	active := in.Active == nil || *in.Active
	return s.co.Do(ctx, cl, "settings", "approve", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE webhook_endpoints SET url=$3, events=$4, active=$5 WHERE id=$1 AND company_id=$2`, id, cl.Company, in.URL, in.Events, active)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "webhook.update", "webhook", id.String(), map[string]any{"url": in.URL, "active": active})
	})
}

func (s *Service) DeleteEndpoint(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "settings", "approve", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM webhook_endpoints WHERE id=$1 AND company_id=$2`, id, cl.Company)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "webhook.delete", "webhook", id.String(), map[string]any{})
	})
}

// TestEndpoint mengantre peristiwa "ping" ke satu endpoint (terlepas dari daftar peristiwanya).
func (s *Service) TestEndpoint(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "settings", "approve", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO webhook_deliveries (company_id, endpoint_id, event, payload)
			SELECT $2, id, 'ping', jsonb_build_object('event','ping','company_id',$2::text,'at',now()) FROM webhook_endpoints WHERE id=$1 AND company_id=$2`, id, cl.Company)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

type Delivery struct {
	ID         uuid.UUID `json:"id"`
	EndpointID uuid.UUID `json:"endpoint_id"`
	Event      string    `json:"event"`
	Status     string    `json:"status"`
	Attempts   int       `json:"attempts"`
	LastStatus *int      `json:"last_status"`
	LastError  *string   `json:"last_error"`
	CreatedAt  time.Time `json:"created_at"`
}

func (s *Service) Deliveries(ctx context.Context, cl auth.Claims) (out []Delivery, err error) {
	err = s.co.Do(ctx, cl, "settings", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, endpoint_id, event, status, attempts, last_status, last_error, created_at FROM webhook_deliveries
			WHERE company_id = $1 ORDER BY created_at DESC LIMIT 50`, cl.Company)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (d Delivery, err error) {
			err = r.Scan(&d.ID, &d.EndpointID, &d.Event, &d.Status, &d.Attempts, &d.LastStatus, &d.LastError, &d.CreatedAt)
			return
		})
		return err
	})
	if out == nil {
		out = []Delivery{}
	}
	return
}


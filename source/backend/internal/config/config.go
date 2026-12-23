// Package config loads settings from the environment. A .env file (searched
// upward from the working directory) fills gaps; real env vars always win.
package config

import (
	"encoding/base64"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	HTTPAddr                                                string // listen address, e.g. :8083
	DatabaseURL                                             string // runtime DSN, role siak_app (non-owner, RLS applies)
	OwnerURL                                                string // migration DSN, schema owner
	RedisURL                                                string
	LogLevel                                                string
	SecretKey                                               []byte // 32 bytes
	WebBaseURL                                              string
	SMTPAddr                                                string
	MailFrom                                                string
	SMTPUser, SMTPPassword                                  string // kosong = tanpa login
	AlertWebhookURL                                         string // opsional: POST JSON {"text":...} saat startup gagal
	PaymentProvider                                         string // "sandbox" (belum ada kredensial penyedia nyata, P7) | "off" (on-premise: tanpa langganan)
	SSOIssuer, SSOClientID, SSOClientSecret, SSORedirectURI string // empty issuer = Eraya login disabled
	SSOProvider                                             string // "hr" = server SSO-nya Eraya HR: sandi akun tertaut diatur di HR | kosong = Eraya SSO
	FXProvider                                              string // freecurrencyapi (dev/uji) | currencyapi (produksi) | off
	FXAPIKey                                                string
	FXBaseURL                                               string // kosong = alamat bawaan adaptor
	TrustedProxies                                          []string // CIDR proxy di luar mesin ini yang X-Forwarded-For-nya dipercaya
}

// Load reads .env (if found) then the environment. Missing required values are an error.
func Load() (Config, error) {
	if p := findUp(".env"); p != "" {
		_ = godotenv.Load(p) // Load never overrides existing env vars
	}
	c := Config{
		HTTPAddr:    get("HTTP_ADDR", ":8083"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		OwnerURL:    os.Getenv("DATABASE_OWNER_URL"),
		RedisURL:    get("REDIS_URL", "redis://localhost:6390/0"),
		LogLevel:    get("LOG_LEVEL", "info"),
	}
	c.WebBaseURL = get("WEB_BASE_URL", "http://localhost:5203")
	c.SMTPAddr = get("SMTP_ADDR", "localhost:1027")
	c.SMTPUser, c.SMTPPassword = os.Getenv("SMTP_USER"), os.Getenv("SMTP_PASSWORD")
	c.MailFrom = get("MAIL_FROM", "Intelligent Accounting System <noreply@localhost>")
	c.AlertWebhookURL = os.Getenv("ALERT_WEBHOOK_URL")
	c.PaymentProvider = get("PAYMENT_PROVIDER", "sandbox")
	c.FXProvider, c.FXAPIKey, c.FXBaseURL = get("FX_PROVIDER", "freecurrencyapi"), os.Getenv("FX_API_KEY"), os.Getenv("FX_BASE_URL")
	c.SSOIssuer, c.SSOClientID = os.Getenv("SSO_ISSUER"), os.Getenv("SSO_CLIENT_ID")
	c.SSOClientSecret, c.SSORedirectURI = os.Getenv("SSO_CLIENT_SECRET"), os.Getenv("SSO_REDIRECT_URI")
	if c.SSOProvider = os.Getenv("SSO_PROVIDER"); c.SSOProvider != "" && (c.SSOProvider != "hr" || c.SSOIssuer == "" || c.SSOClientID == "") {
		return c, fmt.Errorf("SSO_PROVIDER must be empty or hr; hr also needs SSO_ISSUER and SSO_CLIENT_ID")
	}
	key, err := base64.StdEncoding.DecodeString(os.Getenv("SECRET_KEY"))
	if err != nil || len(key) != 32 {
		return c, fmt.Errorf("SECRET_KEY must be 32 bytes, base64 (openssl rand -base64 32)")
	}
	c.SecretKey = key
	for _, p := range strings.FieldsFunc(os.Getenv("TRUSTED_PROXIES"), func(r rune) bool { return r == ',' || r == ' ' }) {
		if _, err := netip.ParsePrefix(p); err != nil {
			return c, fmt.Errorf("TRUSTED_PROXIES must be comma-separated CIDRs: %w", err)
		}
		c.TrustedProxies = append(c.TrustedProxies, p)
	}
	if c.DatabaseURL == "" || c.OwnerURL == "" {
		return c, fmt.Errorf("DATABASE_URL and DATABASE_OWNER_URL are required")
	}
	return c, nil
}

// BillingOff: instalasi on-premise. Batas paket tidak berlaku, API dan menu langganan tidak ada.
func (c Config) BillingOff() bool { return c.PaymentProvider == "off" }

func get(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func findUp(name string) string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

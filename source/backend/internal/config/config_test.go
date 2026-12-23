package config

import (
	"encoding/base64"
	"testing"
)

// SSO_PROVIDER salah ketik atau tanpa issuer menggagalkan start, bukan diam-diam mematikan aturan sandi.
func TestSSOProvider(t *testing.T) {
	for k, v := range map[string]string{"SECRET_KEY": base64.StdEncoding.EncodeToString(make([]byte, 32)), "DATABASE_URL": "x", "DATABASE_OWNER_URL": "x", "TRUSTED_PROXIES": ""} {
		t.Setenv(k, v)
	}
	for _, c := range []struct {
		provider, issuer, client string
		ok                       bool
	}{{"", "", "", true}, {"", "https://sso", "siak", true}, {"hr", "https://hr/api/oidc", "ias", true}, {"hr", "", "ias", false}, {"hr", "https://hr/api/oidc", "", false}, {"HR", "https://hr/api/oidc", "ias", false}} {
		t.Setenv("SSO_PROVIDER", c.provider)
		t.Setenv("SSO_ISSUER", c.issuer)
		t.Setenv("SSO_CLIENT_ID", c.client)
		if got, err := Load(); (err == nil) != c.ok || err == nil && got.SSOProvider != c.provider {
			t.Errorf("%+v: %q %v", c, got.SSOProvider, err)
		}
	}
}

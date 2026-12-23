package auth

import (
	"testing"

	"siak/internal/config"
)

// Tombol Portal hanya muncul bila server SSO-nya Eraya HR dan alamatnya bisa diturunkan dari issuer.
func TestPortalURL(t *testing.T) {
	for _, c := range []struct{ provider, issuer, want string }{
		{"hr", "https://hr.test/api/oidc", "https://hr.test/portal"},
		{"hr", "https://lain.test", ""},
		{"", "https://hr.test/api/oidc", ""},
	} {
		s := &Service{cfg: config.Config{SSOProvider: c.provider, SSOIssuer: c.issuer}}
		if got := s.portalURL(); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

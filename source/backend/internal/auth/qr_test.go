package auth

import (
	"strings"
	"testing"

	"github.com/pquerna/otp/totp"
)

func TestQRDataURI(t *testing.T) {
	k, err := totp.Generate(totp.GenerateOpts{Issuer: "Intelligent Accounting System", AccountName: strings.Repeat("a", 60) + "@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if s, err := qrDataURI(k.URL()); err != nil || !strings.HasPrefix(s, "data:image/png;base64,iVBOR") {
		t.Fatalf("qr = %.40q, err = %v", s, err)
	}
	if _, err := qrDataURI("://"); err == nil {
		t.Fatal("URL rusak harus ditolak")
	}
}

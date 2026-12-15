package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

const (
	argonT, argonM, argonP = 2, 64 * 1024, 2
	minPass, maxPass       = 10, 128 // maxPass bounds argon2 cost per request
)

func hashPassword(pw string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	h := argon2.IDKey([]byte(pw), salt, argonT, argonM, argonP, 32)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", argonM, argonT, argonP,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(h))
}

// dummyHash keeps login time equal whether or not the account exists.
var dummyHash = hashPassword("dummy-password-for-timing")

func checkPassword(pw, enc string) bool {
	var m, t uint32
	var p uint8
	var s, h string
	if _, err := fmt.Sscanf(enc, "$argon2id$v=19$m=%d,t=%d,p=%d$%s", &m, &t, &p, &s); err != nil {
		return false
	}
	// Sscanf %s swallows the "$hash" part; split it.
	for i := range s {
		if s[i] == '$' {
			s, h = s[:i], s[i+1:]
			break
		}
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(s)
	want, err2 := base64.RawStdEncoding.DecodeString(h)
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

func randToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func sha256Hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func seal(key, plain []byte) ([]byte, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	_, _ = rand.Read(nonce)
	return g.Seal(nonce, nonce, plain, nil), nil
}

func open(key, sealed []byte) ([]byte, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		return nil, err
	}
	if len(sealed) < g.NonceSize() {
		return nil, errors.New("short ciphertext")
	}
	return g.Open(nil, sealed[:g.NonceSize()], sealed[g.NonceSize():], nil)
}

func recoveryCode() string {
	b := make([]byte, 5)
	_, _ = rand.Read(b)
	h := hex.EncodeToString(b)
	return h[:5] + "-" + h[5:]
}

func b64(b []byte) string            { return base64.RawURLEncoding.EncodeToString(b) }
func unb64(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(s) }
func isHTTPS(u string) bool          { return len(u) > 8 && u[:8] == "https://" }

// Sha256Hex dipakai juga oleh paket lain untuk token sekali pakai.
func Sha256Hex(s string) string { return sha256Hex(s) }

// Seal/Open: AES-GCM dengan kunci aplikasi, untuk rahasia yang harus bisa dibaca kembali (rahasia HMAC).
func Seal(key, plain []byte) ([]byte, error) { return seal(key, plain) }
func Open(key, sealed []byte) ([]byte, error) { return open(key, sealed) }

package auth

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"siak/internal/config"
	"siak/internal/db"
)

type capture struct{ body string }

func (c *capture) Send(_ context.Context, _, _, body string) error { c.body = body; return nil }

var tokRe = regexp.MustCompile(`token=([\w-]+)`)

func (c *capture) token(t *testing.T) string {
	m := tokRe.FindStringSubmatch(c.body)
	if m == nil {
		t.Fatal("no token in mail: " + c.body)
	}
	return m[1]
}

// Needs PostgreSQL (TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL); skipped otherwise.
func TestAccountFlows(t *testing.T) {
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
	s := New(pool, cap, config.Config{SecretKey: make([]byte, 32), WebBaseURL: "http://x"})
	sfx := time.Now().Format("150405.000000")
	email := "u" + sfx + "@example.com"
	const pw = "correct horse battery"

	if err := s.Register(ctx, email, "Uji", pw); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Login(ctx, email, pw, ""); err != ErrNotVerified {
		t.Fatalf("unverified login: %v", err)
	}
	if err := s.VerifyEmail(ctx, cap.token(t)); err != nil {
		t.Fatal(err)
	}
	if err := s.VerifyEmail(ctx, cap.token(t)); err != ErrInvalidToken {
		t.Fatalf("token reuse: %v", err)
	}
	if _, err := s.Login(ctx, email, "wrong-password-x", ""); err != ErrCredentials {
		t.Fatalf("bad password: %v", err)
	}
	tk, err := s.Login(ctx, email, pw, "")
	if err != nil {
		t.Fatal(err)
	}
	cl, err := s.ParseAccess(tk.Access)
	if err != nil {
		t.Fatal(err)
	}
	id := cl.Account
	// refresh rotates: the old token only gets an access token during the grace period, then dies
	tk2, err := s.Refresh(ctx, tk.Refresh)
	if err != nil {
		t.Fatal(err)
	}
	if g, err := s.Refresh(ctx, tk.Refresh); err != nil || g.Access == "" || g.Refresh != "" {
		t.Fatalf("refresh within grace: %v %+v", err, g)
	}
	if _, err := pool.Exec(ctx, `UPDATE auth_sessions SET rotated_at = now() - interval '2 minutes' WHERE id = $1`, cl.Session); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(ctx, tk.Refresh); err != ErrInvalidToken {
		t.Fatalf("old refresh still valid: %v", err)
	}

	// profil: nama dan foto (hanya JPEG persegi kecil)
	if err := s.UpdateName(ctx, id, "  "); err != ErrInvalidInput {
		t.Fatalf("empty name: %v", err)
	}
	if err := s.UpdateName(ctx, id, " Uji Baru "); err != nil {
		t.Fatal(err)
	}
	pic := func(w, h int) []byte {
		var b bytes.Buffer
		if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)), nil); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	good := pic(256, 256)
	for n, bad := range map[string][]byte{"empty": nil, "not jpeg": []byte("<svg/>"), "not square": pic(256, 100), "too big": pic(1024, 1024), "truncated": good[:len(good)/2]} {
		if err := s.SetAvatar(ctx, id, bad); err != ErrInvalidInput {
			t.Fatalf("avatar %s: %v", n, err)
		}
	}
	if err := s.SetAvatar(ctx, id, good); err != nil {
		t.Fatal(err)
	}
	if a, err := s.Me(ctx, id); err != nil || a.Name != "Uji Baru" || !bytes.Equal(a.Avatar, good) {
		t.Fatalf("profile: %v %q %d bytes", err, a.Name, len(a.Avatar))
	}
	if err := s.RemoveAvatar(ctx, id); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.Me(ctx, id); a.Avatar != nil {
		t.Fatal("avatar not removed")
	}

	// PIN kunci layar: belum ada -> buat -> cek -> ganti wajib PIN lama
	if err := s.VerifyPIN(ctx, id, "123456"); err != ErrPINNotSet {
		t.Fatalf("pin unset: %v", err)
	}
	for _, bad := range []string{"", "12345", "1234567", "12a456"} {
		if err := s.SetPIN(ctx, id, "", bad); err != ErrInvalidInput {
			t.Fatalf("pin %q: %v", bad, err)
		}
	}
	if err := s.SetPIN(ctx, id, "", "123456"); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.Me(ctx, id); !a.HasPIN {
		t.Fatal("has_pin false")
	}
	if err := s.VerifyPIN(ctx, id, "654321"); err != ErrPINInvalid {
		t.Fatalf("wrong pin: %v", err)
	}
	if err := s.SetPIN(ctx, id, "000000", "654321"); err != ErrPINInvalid {
		t.Fatalf("change without old pin: %v", err)
	}
	if err := s.SetPIN(ctx, id, "123456", "654321"); err != nil {
		t.Fatal(err)
	}
	if err := s.VerifyPIN(ctx, id, "654321"); err != nil {
		t.Fatal(err)
	}

	// Sesi habis: bawaan kunci layar setelah 15 menit
	if a, _ := s.Me(ctx, id); a.IdleAction != "lock" || a.IdleMinutes != 15 {
		t.Fatalf("idle default: %q %d", a.IdleAction, a.IdleMinutes)
	}
	for _, bad := range []struct {
		action  string
		minutes int
	}{{"never", 15}, {"lock", 0}, {"lock", 4}, {"lock", 481}} {
		if err := s.SetIdle(ctx, id, bad.action, bad.minutes); err != ErrInvalidInput {
			t.Fatalf("idle %v: %v", bad, err)
		}
	}
	if err := s.SetIdle(ctx, id, "logout", 60); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.Me(ctx, id); a.IdleAction != "logout" || a.IdleMinutes != 60 {
		t.Fatalf("idle: %q %d", a.IdleAction, a.IdleMinutes)
	}

	// MFA: setup -> enable -> login needs code -> recovery code is single-use
	secret, _, err := s.MFASetup(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	code, _ := totp.GenerateCode(secret, time.Now())
	rec, err := s.MFAEnable(ctx, id, code)
	if err != nil || len(rec) != 8 {
		t.Fatalf("enable: %v %v", rec, err)
	}
	if _, err := s.Login(ctx, email, pw, ""); err != ErrMFARequired {
		t.Fatalf("mfa not required: %v", err)
	}
	if _, err := s.Login(ctx, email, pw, "000000"); err != ErrMFAInvalid {
		t.Fatalf("bad code accepted: %v", err)
	}
	if _, err := s.Login(ctx, email, pw, rec[0]); err != nil {
		t.Fatalf("recovery code: %v", err)
	}
	if _, err := s.Login(ctx, email, pw, rec[0]); err != ErrMFAInvalid {
		t.Fatalf("recovery code reused: %v", err)
	}

	// reset password signs out everything
	if err := s.ForgotPassword(ctx, email); err != nil {
		t.Fatal(err)
	}
	if err := s.ResetPassword(ctx, cap.token(t), "another long passphrase"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(ctx, tk2.Refresh); err != ErrInvalidToken {
		t.Fatalf("session survived reset: %v", err)
	}

	// SSO: verified email links to the existing account; second login finds the identity
	if _, err := s.LoginEraya(ctx, "http://sso", "sub-"+sfx, email, "Uji", true); err != nil {
		t.Fatal(err)
	}
	var n int
	pool.QueryRow(ctx, `SELECT count(*) FROM account_identities WHERE sub = $1 AND account_id = $2`, "sub-"+sfx, id).Scan(&n)
	if n != 1 {
		t.Fatalf("identity not linked to existing account (n=%d)", n)
	}
	if _, err := s.LoginEraya(ctx, "http://sso", "sub-"+sfx, email, "Uji", true); err != nil {
		t.Fatal(err)
	}
	// unverified SSO email is refused
	if _, err := s.LoginEraya(ctx, "http://sso", "other-"+sfx, "n"+email, "N", false); err != ErrNotVerified {
		t.Fatalf("unverified sso email: %v", err)
	}
	// squatter: unverified local account is taken over by SSO and loses its password
	sq := "sq" + email
	if err := s.Register(ctx, sq, "Squat", pw); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoginEraya(ctx, "http://sso", "sq-"+sfx, sq, "Owner", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Login(ctx, sq, pw, ""); err != ErrCredentials {
		t.Fatalf("squatter password still works: %v", err)
	}
}

// FR-AUTH-04: tautan/lepas login; cara masuk terakhir tidak boleh dilepas.
func TestLoginMethodLinking(t *testing.T) {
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
	s := New(pool, cap, config.Config{SecretKey: make([]byte, 32), WebBaseURL: "http://x"})
	sfx := time.Now().Format("150405.000000")
	const pw = "correct horse battery"

	tk, err := s.LoginEraya(ctx, "http://sso", "lnksub"+sfx, "lnk"+sfx+"@example.com", "L", true) // akun hanya-SSO
	if err != nil {
		t.Fatal(err)
	}
	cl, _ := s.ParseAccess(tk.Access)
	if err := s.UnlinkEraya(ctx, cl.Account); err != ErrNeedSecondLogin {
		t.Fatalf("unlink only method: %v", err)
	}
	if err := s.ChangePassword(ctx, cl.Account, "", pw); err != nil { // SSO-only boleh membuat password
		t.Fatal(err)
	}
	if err := s.RemovePassword(ctx, cl.Account, "salah-salah-salah"); err != ErrCredentials {
		t.Fatalf("remove password wrong pw: %v", err)
	}
	// identitas satu akun saja
	other, _ := s.LoginEraya(ctx, "http://sso", "lnkother"+sfx, "lnko"+sfx+"@example.com", "O", true)
	oc, _ := s.ParseAccess(other.Access)
	if err := s.LinkEraya(ctx, oc.Account, "http://sso", "lnksub"+sfx); err != ErrIdentityTaken {
		t.Fatalf("link taken identity: %v", err)
	}
	if err := s.UnlinkEraya(ctx, cl.Account); err != nil { // sudah punya password: boleh lepas
		t.Fatal(err)
	}
	if err := s.RemovePassword(ctx, cl.Account, pw); err != ErrNeedSecondLogin {
		t.Fatalf("remove last method: %v", err)
	}
	if err := s.LinkEraya(ctx, cl.Account, "http://sso", "lnksub"+sfx); err != nil { // tautkan kembali
		t.Fatal(err)
	}
	if err := s.RemovePassword(ctx, cl.Account, pw); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.Me(ctx, cl.Account); a.HasPassword || !a.ErayaLinked {
		t.Fatalf("state %+v", a)
	}
	if _, perms, err := s.Permissions(ctx, cl); err != nil || len(perms) != 0 {
		t.Fatalf("no company => no perms: %v %v", perms, err)
	}
	if _, err := s.parseLinkToken(s.LinkToken(cl.Account)); err != nil {
		t.Fatal(err)
	}
}

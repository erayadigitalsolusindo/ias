package auth

import "testing"

func TestPasswordAndSeal(t *testing.T) {
	h := hashPassword("correct horse battery")
	if !checkPassword("correct horse battery", h) || checkPassword("wrong", h) || checkPassword("x", "garbage") {
		t.Fatal("password check wrong")
	}
	key := make([]byte, 32)
	s, _ := seal(key, []byte("secret"))
	if p, err := open(key, s); err != nil || string(p) != "secret" {
		t.Fatal("seal roundtrip")
	}
	s[len(s)-1] ^= 1
	if _, err := open(key, s); err == nil {
		t.Fatal("tamper not detected")
	}
}

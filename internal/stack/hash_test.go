package stack

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
)

// The hash is the same for the same password and key, so the stack doesn't
// change between renders; another install's key gives another salt; and the
// hash checks out the way Tautulli verifies it.
func TestPBKDF2Hash(t *testing.T) {
	a, _ := pbkdf2Hash([]byte("key one"), "hunter22")
	again, _ := pbkdf2Hash([]byte("key one"), "hunter22")
	other, _ := pbkdf2Hash([]byte("key two"), "hunter22")
	if a != again || a == other {
		t.Fatalf("same key: %q %q; other key: %q", a, again, other)
	}
	p := strings.Split(a, "$")
	if len(p) != 5 || p[0] != "PBKDF2" || p[1] != "sha256" || p[2] != "600000" {
		t.Fatalf("format: %q", a)
	}
	key, _ := pbkdf2.Key(sha256.New, "hunter22", []byte(p[3]), 600_000, 24)
	if base64.StdEncoding.EncodeToString(key) != p[4] {
		t.Fatal("hash doesn't verify")
	}
}

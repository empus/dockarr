package auth

import (
	"testing"
	"time"
)

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := VerifyPassword("correct horse", hash); err != nil || !ok {
		t.Fatalf("expected match, got ok=%v err=%v", ok, err)
	}
	if ok, _ := VerifyPassword("wrong", hash); ok {
		t.Fatal("expected mismatch")
	}
	if _, err := VerifyPassword("x", "garbage"); err == nil {
		t.Fatal("expected error for malformed hash")
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter(2, time.Minute)
	l.Fail("ip")
	l.Fail("ip")
	if l.Allowed("ip") {
		t.Fatal("expected block after max failures")
	}
	if !l.Allowed("other") {
		t.Fatal("other keys must be unaffected")
	}
	l.Reset("ip")
	if !l.Allowed("ip") {
		t.Fatal("expected allow after reset")
	}
}

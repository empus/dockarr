package secrets

import (
	"path/filepath"
	"testing"
)

func TestBox(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret.key")
	b, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	sealed := b.Seal("vpn.key", "hunter2")
	if sealed == b.Seal("vpn.key", "hunter2") {
		t.Fatal("sealing is deterministic")
	}
	again, err := Open(path) // reuses the saved key
	if err != nil {
		t.Fatal(err)
	}
	if got, err := again.Unseal("vpn.key", sealed); err != nil || got != "hunter2" {
		t.Fatalf("Unseal = %q, %v", got, err)
	}
	if _, err := again.Unseal("other.key", sealed); err == nil {
		t.Fatal("value opened under a different name")
	}
}

package setup

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"filippo.io/age"
)

// Encrypted copies decrypt with the passphrase (as age -d does), are removed
// from this server after the copy, and a short passphrase is refused.
func TestEncryptBackups(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "sonarr"), 0o750)
	os.WriteFile(filepath.Join(dir, "sonarr", "sonarr-20260101-040000.tar.gz"), []byte("the data"), 0o640)

	if _, cleanup, err := encryptBackups(dir, []string{"sonarr/sonarr-20260101-040000.tar.gz"}, "short"); err == nil {
		t.Error("a short passphrase was accepted")
	} else {
		cleanup()
	}
	made, cleanup, err := encryptBackups(dir, []string{"sonarr/sonarr-20260101-040000.tar.gz"}, "correct horse battery")
	if err != nil || len(made) != 1 || made[0] != "sonarr/sonarr-20260101-040000.tar.gz.age" {
		t.Fatalf("encrypt = %v, %v", made, err)
	}
	f, _ := os.Open(filepath.Join(dir, made[0]))
	id, _ := age.NewScryptIdentity("correct horse battery")
	r, err := age.Decrypt(f, id)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(r)
	f.Close()
	if string(got) != "the data" {
		t.Errorf("decrypted %q", got)
	}
	cleanup()
	if _, err := os.Stat(filepath.Join(dir, made[0])); !os.IsNotExist(err) {
		t.Error("the encrypted copy was left on this server")
	}
	if _, err := os.Stat(filepath.Join(dir, "sonarr", "sonarr-20260101-040000.tar.gz")); err != nil {
		t.Error("the backup itself was removed")
	}
}

// With encryption on, the share copy gets the .age files and prunes them
// like plain ones.
func TestEncryptedShareCopy(t *testing.T) {
	var script string
	d := &fakeDocker{}
	s := newService(t, d)
	d.as = func(_ []string, sc string) (string, error) { script = sc; return "", nil }
	ctx := context.Background()
	s.stack.UpdateGlobal(ctx, map[string]string{"pgid": strconv.Itoa(os.Getgid()), "backup_encrypt": "true", "backup_passphrase": "correct horse battery"})
	run, err := s.PrepareBackup(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(script, ".db.age'") || !strings.Contains(script, `(tar\.gz|db)(\.age)?$`) {
		t.Errorf("share script:\n%s", script)
	}
	entries, _ := os.ReadDir(filepath.Join(s.stack.Paths().Backups, "dockarr"))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".age") {
			t.Errorf("%s left on this server", e.Name())
		}
	}
}

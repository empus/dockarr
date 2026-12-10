package wiring

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The diff is against the copy dockarr last wrote, not qbit_manage's own
// rewrite of the file, and ignores the settings mark.
func TestFileDiff(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.yml")
	if d := fileDiff(file, "a: 1\n"); d != "" {
		t.Errorf("no file yet: diff = %q, want none", d)
	}
	os.WriteFile(file, []byte("# Written by dockarr (settings aaa).\na: 1\nadded_by_app: true\n"), 0o644)
	if d := fileDiff(file, "# Written by dockarr (settings bbb).\na: 2\n"); !strings.Contains(d, "-a: 1") || !strings.Contains(d, "+a: 2") {
		t.Errorf("against the file: diff = %q", d)
	}
	os.WriteFile(lastWritten(file), []byte("# Written by dockarr (settings aaa).\na: 1\n"), 0o644)
	d := fileDiff(file, "# Written by dockarr (settings bbb).\na: 2\n")
	if strings.Contains(d, "added_by_app") || strings.Contains(d, "settings") || !strings.Contains(d, "+a: 2") {
		t.Errorf("against the copy: diff = %q", d)
	}
	if d := fileDiff(file, "# Written by dockarr (settings ccc).\na: 1\n"); d != "" {
		t.Errorf("same content: diff = %q, want none", d)
	}
}

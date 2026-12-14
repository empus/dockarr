package setup

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/empus/dockarr/internal/store"
)

// Each app is stopped while its folder is packed, with what its manifest
// leaves out excluded, then started again; dockarr's database is copied;
// old backups are pruned; and they're copied to the share.
func TestBackup(t *testing.T) {
	var calls, shareScripts []string
	d := &fakeDocker{}
	s := newService(t, d)
	p := s.stack.Paths()
	part := regexp.MustCompile(`mv /dst/\.part /dst/(\S+)`)
	d.other = func(args []string) (string, error) {
		calls = append(calls, strings.Join(args[:min(2, len(args))], " "))
		switch {
		case args[0] == "inspect":
			return "running", nil
		case args[0] == "run" && slices.Contains(args, "io.dockarr.helper=backup"):
			script := args[len(args)-1]
			if m := part.FindStringSubmatch(script); m != nil {
				app := strings.Split(args[slices.Index(args, "--volume")+1], ":")[0]
				os.WriteFile(filepath.Join(p.Backups, filepath.Base(app), m[1]), []byte("tar"), 0o600)
				if !strings.Contains(script, "--exclude './Library/Application Support/Plex Media Server/Metadata'") && filepath.Base(app) == "plex" {
					t.Errorf("plex's artwork isn't excluded:\n%s", script)
				}
			}
		}
		return "", nil
	}
	d.as = func(_ []string, script string) (string, error) {
		shareScripts = append(shareScripts, script)
		return "", nil
	}
	ctx := context.Background()
	on := true
	for _, id := range []string{"sonarr", "plex"} {
		if err := s.stack.UpdateService(ctx, id, &on, nil); err != nil {
			t.Fatal(err)
		}
		os.MkdirAll(filepath.Join(p.AppData, id), 0o755)
	}
	gid := os.Getgid()
	s.stack.UpdateGlobal(ctx, map[string]string{"backup_keep": "2", "pgid": strconv.Itoa(gid)})
	// Three older sonarr backups, one of them to stay, and a file that isn't dockarr's.
	os.MkdirAll(filepath.Join(p.Backups, "sonarr"), 0o755)
	for _, f := range []string{"sonarr-20260101-040000.tar.gz", "sonarr-20260102-040000.tar.gz", "notes.txt"} {
		os.WriteFile(filepath.Join(p.Backups, "sonarr", f), nil, 0o600)
	}

	run, err := s.PrepareBackup(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, io.Discard); err != nil {
		t.Fatal(err)
	}
	want := []string{"inspect -f", "stop sonarr", "run --rm", "start sonarr", "inspect -f", "stop plex", "run --rm", "start plex"}
	if !slices.Equal(calls, want) {
		t.Errorf("docker calls = %q, want %q", calls, want)
	}
	list, _ := s.Backups()
	byApp := map[string]int{}
	for _, b := range list {
		byApp[b.App]++
	}
	if byApp["dockarr"] != 1 || byApp["plex"] != 1 || byApp["sonarr"] != 2 {
		t.Errorf("backups = %+v", list)
	}
	if _, err := os.Stat(filepath.Join(p.Backups, "sonarr", "sonarr-20260102-040000.tar.gz")); err != nil {
		t.Error("pruned a backup it should keep")
	}
	if _, err := os.Stat(filepath.Join(p.Backups, "sonarr", "notes.txt")); err != nil {
		t.Error("removed a file that isn't a backup")
	}
	// The share copy runs as the stack user, so it must be able to read the new ones.
	for _, b := range list {
		if b.File == "sonarr-20260102-040000.tar.gz" {
			continue // was already there
		}
		for f, want := range map[string]os.FileMode{"": 0o750, b.App: 0o750, filepath.Join(b.App, b.File): 0o640} {
			fi, err := os.Stat(filepath.Join(p.Backups, f))
			if err != nil || fi.Mode().Perm() != want || int(fi.Sys().(*syscall.Stat_t).Gid) != gid {
				t.Errorf("%s: %v %v, want %v for group %d", f, fi.Mode(), err, want, gid)
			}
		}
	}
	if len(shareScripts) != 1 || !strings.Contains(shareScripts[0], "rel='backups/dockarr'") || !strings.Contains(shareScripts[0], "tail -n +3") ||
		strings.Contains(shareScripts[0], "rm -r") || strings.Contains(shareScripts[0], "mkdir -p") {
		t.Errorf("share script:\n%s", shareScripts)
	}
}

func TestRestore(t *testing.T) {
	var scripts []string
	s := newService(t, &fakeDocker{other: func(args []string) (string, error) {
		if args[0] == "run" {
			scripts = append(scripts, args[len(args)-1])
		}
		return "", nil
	}})
	p := s.stack.Paths()
	os.MkdirAll(filepath.Join(p.Backups, "plex"), 0o755)
	os.WriteFile(filepath.Join(p.Backups, "plex", "plex-20260101-040000.tar.gz"), nil, 0o600)
	for _, bad := range [][2]string{
		{"plex", "../sonarr/sonarr-20260101-040000.tar.gz"},
		{"sonarr", "plex-20260101-040000.tar.gz"},
		{"plex", "plex-20260102-040000.tar.gz"}, // not on this server
		{"plex", "dockarr-20260101-040000.db"},
	} {
		if _, err := s.PrepareRestore(bad[0], bad[1]); err == nil {
			t.Errorf("restore %v accepted", bad)
		}
	}
	run, err := s.PrepareRestore("plex", "plex-20260101-040000.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), io.Discard); err != nil {
		t.Fatal(err)
	}
	// It backs up the current data first, then restores.
	if len(scripts) != 2 || !strings.Contains(scripts[0], "tar -czf") {
		t.Fatalf("scripts = %q", scripts)
	}
	script := scripts[1]
	for _, want := range []string{
		"tar -xzf /b/'plex-20260101-040000.tar.gz' -C '.plex.restoring'",
		"'Library/Application Support/Plex Media Server/Metadata' 'Library",
		"mv 'plex' '.plex.old'\nmv '.plex.restoring' 'plex'\nrm -rf '.plex.old'",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("restore script lacks %q:\n%s", want, script)
		}
	}
}

// An app the backup stopped that won't start again fails the backup, saying
// so, and is left for self-heal again.
func TestBackupRestartFails(t *testing.T) {
	restartWait = 0
	d := &fakeDocker{}
	s := newService(t, d)
	starts := 0
	d.other = func(args []string) (string, error) {
		switch args[0] {
		case "inspect":
			return "running", nil
		case "start":
			starts++
			if !s.isHeld("sonarr") {
				t.Error("self-heal could touch it while it's stopped")
			}
			return "", errors.New("port is already allocated")
		}
		return "", nil
	}
	ctx := context.Background()
	on := true
	s.stack.UpdateService(ctx, "sonarr", &on, nil)
	os.MkdirAll(filepath.Join(s.stack.Paths().AppData, "sonarr"), 0o755)
	run, _ := s.PrepareBackup(nil)
	err := run(ctx, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "Sonarr was stopped for the backup and didn't start again: port is already allocated") || starts != 2 {
		t.Errorf("err = %v after %d starts", err, starts)
	}
	if s.isHeld("sonarr") {
		t.Error("still held")
	}
	ev, _ := s.store.Events(ctx, store.EventQuery{Source: "backups"})
	if len(ev) != 1 || !ev[0].Open || !strings.Contains(ev[0].Message, "didn't start again") {
		t.Errorf("events: %+v", ev)
	}
}

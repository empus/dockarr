package setup

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/empus/dockarr/internal/host"
)

// Existing folders and files on the share are never changed, moved or
// deleted. Checks only read; "Create folders" makes the missing ones; write
// tests use a fresh, uniquely named folder and remove only their own files.

// layout is the folders dockarr needs on the share, from the shared
// settings (defaults: torrents, torrents/tv, torrents/movies, tv, movies,
// recycle; usenet only with SABnzbd). Parents come before their children.
func layout(e *env) []string {
	l := append([]string{e.global("torrents_dir")}, categoryDirs(e)...)
	l = append(l, e.global("tv_dir"), e.global("movies_dir"), e.global("recycle_dir"))
	if sab, ok := e.cfg.Services["sabnzbd"]; ok && sab.Enabled {
		l = append(l, e.global("usenet_dir"))
	}
	return l
}

// categories are qBittorrent's download categories, by name.
func categories(e *env) []string {
	return []string{e.global("tv_category"), e.global("movies_category")}
}

// categoryDirs are the categories' folders inside the torrents folder.
func categoryDirs(e *env) []string {
	var dirs []string
	for _, c := range categories(e) {
		dirs = append(dirs, e.global("torrents_dir")+"/"+c)
	}
	return dirs
}

// quoted makes each folder a separate shell word.
func quoted(paths []string) string {
	q := make([]string, len(paths))
	for i, p := range paths {
		q[i] = host.Quote(p)
	}
	return strings.Join(q, " ")
}

// resolveFn prints the existing folder matching a relative path, comparing
// each part case-insensitively when there's no exact match, so an existing
// Movies/ is used rather than a second movies/ created.
const resolveFn = `resolve() {
  cur=.
  old=$IFS; IFS=/; set -f
  for part in $1; do
    if [ -d "$cur/$part" ]; then m=$part
    else m=$(ls -1A "$cur" 2>/dev/null | grep -ixF -- "$part" | head -1); fi
    if [ -z "$m" ] || [ ! -d "$cur/$m" ]; then IFS=$old; set +f; return 1; fi
    cur="$cur/$m"
  done
  IFS=$old; set +f
  echo "${cur#./}"
}
`

// testName is a folder name no existing file can have.
func testName() string {
	b := make([]byte, 6)
	rand.Read(b)
	return ".dockarr-check-" + hex.EncodeToString(b)
}

// onShare runs a script as the stack user in the data share's root: in a
// container on Linux, exactly as the apps see the share, or directly on a
// Mac, because Docker Desktop's file sharing keeps files open after they're
// deleted (NFS then leaves them behind as .nfs.* files). Docker Desktop maps
// file ownership to the Mac user anyway.
func (s *Service) onShare(ctx context.Context, w io.Writer, e *env, script string) (string, error) {
	if s.mac() {
		return s.machine.Shell(ctx, w, "cd "+host.Quote(e.global("data_dir"))+" || exit 1\n"+script)
	}
	return host.As(ctx, s.docker, w, e.user, []string{e.global("data_dir") + ":/data"}, "cd /data || exit 1\n"+script)
}

// statFn is stat -c (Linux, busybox) or stat -f (macOS), with Linux's format.
const statFn = `st() { stat -c "$1" "$2" 2>/dev/null || stat -f "$(echo "$1" | sed 's/%h/%l/')" "$2"; }
`

// nasScript runs as the stack user in the share's root. Progress goes to
// standard error; results to standard output:
// "dir\t<path>\trw|ro\t<uid:gid>\t<actual path>" or "dir\t<path>\tmissing",
// "dev <id>…" (one per existing folder), then "write", "owner", "read",
// "link" and "df" results.
func nasScript(e *env) string {
	return resolveFn + statFn + `
echo "› Looking for the folders" >&2
devs=""
for p in ` + quoted(layout(e)) + `; do
  if a=$(resolve "$p"); then
    if [ -w "$a" ]; then w=rw; else w=ro; fi
    printf 'dir\t%s\t%s\t%s\t%s\n' "$p" "$w" "$(st %u:%g "$a")" "$a"
    devs="$devs $(st %d "$a")"
  else
    printf 'dir\t%s\tmissing\n' "$p"
  fi
done
echo "dev$devs"
T=$(resolve ` + host.Quote(e.global("torrents_dir")) + `)
base=.
if [ -n "$T" ] && [ -w "$T" ]; then base=$T; fi
t="$base/` + testName() + `"
if out=$(mkdir "$t" 2>&1); then
  echo "› Writing a 64 MB test file in ${t#./}/" >&2
  if out=$(dd if=/dev/zero of="$t/a" bs=1M count=64 conv=fsync 2>&1); then echo "write ok $(echo "$out" | tail -1)"; else echo "write $(echo "$out" | tail -1)"; fi
  if [ -f "$t/a" ]; then
    echo "owner $(st %u:%g "$t/a")"
    echo "› Reading it back" >&2
    if cat "$t/a" >/dev/null 2>&1; then echo "read ok"; else echo "read failed"; fi
    echo "› Testing hardlinks" >&2
    if out=$(ln "$t/a" "$t/b" 2>&1); then echo "link ok $(st %h "$t/a") $(st %i "$t/a") $(st %i "$t/b")"; else echo "link $out"; fi
  fi
  echo "› Removing the test folder" >&2
  rm -f "$t/a" "$t/b"
  rmdir "$t"
else
  echo "write can't create a test folder in $base: $out"
fi
echo "df $(df -Pk . | tail -1)"
`
}

type folder struct {
	path, state, owner, actual string // state: rw, ro or missing
}

func parseFolders(out string) []folder {
	var fs []folder
	for _, l := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimRight(l, "\r"), "\t")
		switch {
		case len(f) >= 3 && f[0] == "dir" && f[2] == "missing":
			fs = append(fs, folder{path: f[1], state: "missing"})
		case len(f) == 5 && f[0] == "dir":
			fs = append(fs, folder{path: f[1], state: f[2], owner: f[3], actual: f[4]})
		}
	}
	return fs
}

func (s *Service) checkNAS(ctx context.Context, w io.Writer, e *env) []Check {
	dir := e.global("data_dir")
	mount := Check{ID: "mount", Label: "Share mounted at " + dir, Fix: "mount"}
	fstab := Check{ID: "fstab", Label: "Mounted again after a reboot"}
	checks := []Check{
		{ID: "layout", Label: "Folders (" + strings.Join(layout(e), ", ") + ")", Fix: "prepare"},
		{ID: "access", Label: "Existing folders writable by the stack user (" + e.user + ")"},
		{ID: "write", Label: "Write test"},
		{ID: "read", Label: "Read test"},
		{ID: "hardlink", Label: "Hardlinks from downloads to the library"},
		{ID: "owner", Label: "Ownership of new files"},
		{ID: "space", Label: "Free space"},
		{ID: "alerts", Label: "Space alerts"},
	}
	result := func() []Check { return append([]Check{mount, fstab}, checks...) }
	skipAll := func(detail string) []Check {
		for i := range checks {
			checks[i].Status, checks[i].Detail, checks[i].Fix = Skip, detail, ""
		}
		return result()
	}

	src, fstype, inFstab, err := s.shareMount(ctx, w, dir)
	switch {
	case err != nil:
		mount.Status, mount.Detail = Fail, "can't check mounts: "+err.Error()
		fstab.Status = Skip
		return skipAll("unknown")
	case src == "":
		mount.Status, mount.Detail = Fail, "nothing is mounted at "+dir+". Enter the NAS details to mount it."
		if s.mac() {
			mount.Detail += " Or mount it in Finder and set the data share to its folder in /Volumes."
		}
		fstab.Status = Skip
		if inFstab != "" {
			mount.Detail, mount.Fix = "it's in /etc/fstab ("+inFstab+") but not mounted. Check the NAS, then run: sudo mount "+dir, ""
		}
		return skipAll("needs the share mounted")
	case strings.HasPrefix(fstype, "nfs") || fstype == "cifs" || fstype == "smb3" || fstype == "smbfs":
		mount.Status, mount.Detail, mount.Fix = OK, src+" ("+fstype+")", ""
	default:
		mount.Status, mount.Detail, mount.Fix = Warn, "a local "+fstype+" filesystem ("+src+"), not a network share", ""
	}
	switch {
	case s.mac():
		s.macStartupCheck(ctx, &fstab, src, fstype, dir)
	case inFstab == "":
		fstab.Status, fstab.Detail = Warn, "not in /etc/fstab, so it won't be mounted after a reboot"
	default:
		fstab.Status, fstab.Detail = OK, "listed in /etc/fstab"
	}

	out, err := s.onShare(ctx, w, e, nasScript(e))
	if err != nil {
		return skipAll("test failed to run: " + err.Error())
	}
	folderChecks(&checks[0], &checks[1], parseFolders(out), e.user)
	t := lines(out)
	pass := func(c *Check, v, okDetail string) {
		if strings.HasPrefix(v, "ok") {
			c.Status, c.Detail = OK, okDetail
		} else {
			c.Status, c.Detail = Fail, strings.TrimSpace(v)
		}
	}
	pass(&checks[2], t["write"], "64 MB written in a temporary folder, then removed")
	if m := ddRate(t["write"]); m != "" && checks[2].Status == OK {
		checks[2].Detail = "64 MB at " + m + " (temporary file, removed)"
	}
	pass(&checks[3], t["read"], "ok")
	link := strings.Fields(t["link"])
	dev := strings.Fields(t["dev"])
	switch {
	case slices.ContainsFunc(dev, func(d string) bool { return d != dev[0] }):
		checks[4].Status, checks[4].Detail = Fail, "the download and library folders are on different filesystems, so imports would be copies. Put them on the same share."
	case len(link) == 4 && link[0] == "ok" && link[1] == "2" && link[2] == link[3]:
		checks[4].Status, checks[4].Detail = OK, "work, so imports are instant and use no extra space"
	default:
		checks[4].Status, checks[4].Detail = Fail, "don't work on this share ("+strings.TrimSpace(t["link"])+")"
	}
	switch owner := t["owner"]; {
	case owner == "":
		checks[5].Status, checks[5].Detail = Skip, "no test file"
	case s.mac():
		checks[5].Status, checks[5].Detail = OK, "the NAS stores new files as "+owner+"; Docker Desktop shows them to containers as your Mac user"
	case owner == e.user:
		checks[5].Status, checks[5].Detail = OK, "new files are owned by "+owner
	default:
		checks[5].Status = Warn
		checks[5].Detail = "the NAS stores new files as " + owner + ", not " + e.user + " (it squashes users). Fine while the stack can read and write; set PUID/PGID to " + owner + " to match."
	}
	if total, free, ok := parseDF(t["df"]); ok {
		checks[6].Status = grade(float64(free)/gib, 200, 50)
		if checks[6].Status == Fail {
			checks[6].Status = Warn
		}
		checks[6].Detail = fmt.Sprintf("%.0f GB free of %.0f GB", float64(free)/gib, float64(total)/gib)
	} else {
		checks[6].Status, checks[6].Detail = Warn, "couldn't read usage"
	}
	if warn, full, ok := shareLevels(e); ok {
		checks[7].Status, checks[7].Detail = OK, fmt.Sprintf("you're told at %d%% full, and again at %d%%", warn, full)
	} else {
		checks[7].Status, checks[7].Detail = Fail, "the warning level must be at least 1% and below the full level, which is at most 100%"
	}
	return result()
}

// folderChecks reports missing folders, folders found under a different
// case, and existing folders the stack user can't write to.
func folderChecks(layoutC, access *Check, fs []folder, user string) {
	var missing, renamed, readOnly []string
	for _, f := range fs {
		switch {
		case f.state == "missing":
			missing = append(missing, f.path+"/")
		case f.state == "ro":
			readOnly = append(readOnly, f.actual+"/ (owned by "+f.owner+")")
		}
		if f.actual != "" && f.actual != f.path {
			renamed = append(renamed, f.actual+"/")
		}
	}
	if len(fs) == 0 {
		layoutC.Status, layoutC.Detail, layoutC.Fix = Fail, "couldn't list the folders", ""
		access.Status, access.Detail = Skip, "unknown"
		return
	}
	layoutC.Status, layoutC.Detail, layoutC.Fix = OK, "all present; existing folders are used as they are", ""
	if len(renamed) > 0 {
		layoutC.Detail = "using your existing " + strings.Join(renamed, ", ")
	}
	if len(missing) > 0 {
		layoutC.Status, layoutC.Fix = Fail, "prepare"
		layoutC.Detail = "missing: " + strings.Join(missing, ", ") + ". Create folders adds only these."
	}
	access.Status, access.Detail = OK, "the stack can write to every existing folder"
	if len(readOnly) > 0 {
		access.Status = Fail
		access.Detail = "not writable by " + user + ": " + strings.Join(readOnly, ", ") +
			". dockarr never changes existing folders: set PUID/PGID to their owner, or fix permissions on the NAS."
	}
}

// prepareNAS creates only the missing layout folders, as the stack user (so
// they get the same owner as everything the apps write). Existing folders,
// whatever their name's case, are left exactly as they are.
func (s *Service) prepareNAS(ctx context.Context, w io.Writer, e *env, _ Input) error {
	fmt.Fprintf(w, "Creating missing folders in %s as %s; existing ones are left alone\n", e.global("data_dir"), e.user)
	_, err := s.onShare(ctx, w, e, resolveFn+`
for p in `+quoted(layout(e))+`; do
  if a=$(resolve "$p"); then echo "exists: $a/ (left as is)" >&2; continue; fi
  parent=$(dirname "$p")
  if [ "$parent" = . ]; then pa=.; elif ! pa=$(resolve "$parent"); then echo "skipped $p/: $parent/ is missing; create it first" >&2; continue; fi
  new="$pa/$(basename "$p")"
  if mkdir "$new"; then echo "created: ${new#./}/" >&2; fi
done`)
	return err
}

// shareDir is the share's existing folder for a configured path (matched in
// any case), or the path as configured when there is none yet.
func (s *Service) shareDir(ctx context.Context, e *env, rel string) string {
	out, err := s.onShare(ctx, nil, e, resolveFn+"resolve "+host.Quote(rel))
	if name := strings.TrimSpace(out); err == nil && name != "" && !strings.ContainsAny(name, "\n\"\\") {
		return name
	}
	return rel
}

// shareMount reports what's mounted at dir (source and type, both empty if
// nothing) and, on Linux, the source of its /etc/fstab entry if any.
func (s *Service) shareMount(ctx context.Context, w io.Writer, dir string) (src, fstype, fstab string, err error) {
	if s.mac() {
		out, err := s.machine.Shell(ctx, w, "mount")
		if err != nil {
			return "", "", "", err
		}
		src, fstype, _ := macMount(out, dir)
		return src, fstype, "", nil
	}
	d := host.Quote(dir)
	raw, err := s.machine.Shell(ctx, w, `echo "mnt $(awk -v t=`+d+` '$2 == t {print $1, $3; exit}' /proc/self/mounts)"
echo "tab $(awk -v t=`+d+` '$1 !~ /^#/ && $2 == t {print $1; exit}' /etc/fstab)"`)
	if err != nil {
		return "", "", "", err
	}
	p := lines(raw)
	if mnt := strings.Fields(p["mnt"]); len(mnt) == 2 {
		src, fstype = mnt[0], mnt[1]
	}
	return src, fstype, strings.TrimSpace(p["tab"]), nil
}

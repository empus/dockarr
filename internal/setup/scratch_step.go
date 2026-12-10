package setup

import (
	"context"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/empus/dockarr/internal/host"
)

// probeScript reports whether dir exists, the filesystem it lives on, the
// root filesystem, and its usage: "dir yes|no", "src <dir source> <root source>", "df ...".
func probeScript(dir string) string {
	d := host.Quote(dir)
	return `if [ -d ` + d + ` ]; then echo "dir yes"; else echo "dir no"; exit 0; fi
echo "src $(df -P ` + d + ` | tail -1 | cut -d' ' -f1) $(df -P / | tail -1 | cut -d' ' -f1)"
echo "df $(df -Pk ` + d + ` | tail -1)"`
}

// lines maps the first word of each line to the rest.
func lines(s string) map[string]string {
	out := map[string]string{}
	for _, l := range strings.Split(s, "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(l), " ")
		if k != "" {
			out[k] = v
		}
	}
	return out
}

var (
	ddSpeed    = regexp.MustCompile(`([\d.]+\s*[KMG]B/s)`) // busybox and GNU dd
	ddBSDSpeed = regexp.MustCompile(`\((\d+) bytes/sec\)`) // macOS dd
)

// ddRate is the write speed from dd's summary line, or "".
func ddRate(out string) string {
	if m := ddSpeed.FindString(out); m != "" {
		return m
	}
	if m := ddBSDSpeed.FindStringSubmatch(out); m != nil {
		n, _ := strconv.ParseFloat(m[1], 64)
		return fmt.Sprintf("%.1fMB/s", n/1e6)
	}
	return ""
}

func (s *Service) checkScratch(ctx context.Context, w io.Writer, e *env) []Check {
	dir := e.global("scratch_dir")
	where := Check{ID: "path", Label: "Scratch folder"}
	size := Check{ID: "size", Label: "Scratch size"}
	write := Check{ID: "write", Label: "Writable by the stack user (" + e.user + ")", Fix: "prepare"}
	guard := Check{ID: "guard", Label: "Download guard thresholds"}

	pause, resume := e.globalInt("scratch_pause_pct"), e.globalInt("scratch_resume_pct")
	guard.Status, guard.Detail = OK, fmt.Sprintf("pause at %d%%, resume below %d%%", pause, resume)
	if resume >= pause || pause > 98 || resume < 10 {
		guard.Status, guard.Detail = Fail, "the resume level must be below the pause level (and pause at most 98%)"
	} else if n := len(slices.Concat(slices.Collect(maps.Values(s.pausedBy(ctx, guardKey)))...)); n > 0 {
		guard.Status = Warn
		guard.Detail += fmt.Sprintf(" · downloads paused now: %d, until the disk is below %d%%", n, resume)
	}

	raw, err := s.machine.Shell(ctx, w, probeScript(dir))
	p := lines(raw)
	switch {
	case err != nil:
		where.Status, where.Detail = Fail, "can't run the host helper: "+err.Error()
	case p["dir"] != "yes" && s.mac():
		where.Status, where.Detail, where.Fix = Fail, dir+" doesn't exist yet. Prepare folder creates it, or pick another folder.", "prepare"
	case p["dir"] != "yes":
		where.Status, where.Detail = Fail, dir+" doesn't exist on the host. Mount the scratch disk there, or create the folder."
	default:
		src := strings.Fields(p["src"])
		where.Status, where.Detail, where.Fix = OK, dir+" on "+src[0], ""
		if len(src) == 2 && src[0] == src[1] {
			where.Status = Warn
			where.Detail = dir + " is on the system disk. A separate fast disk is recommended, so downloads can't fill the system disk."
		}
	}
	if where.Status == Fail {
		size.Status, write.Status = Skip, Skip
		return []Check{where, size, write, guard}
	}

	if total, free, ok := parseDF(p["df"]); ok {
		size.Status = grade(float64(total)/gib, 90, 40)
		if size.Status == Fail {
			size.Status = Warn
		}
		size.Detail = fmt.Sprintf("%.0f GB, %.0f GB free (100–150 GB recommended)", float64(total)/gib, float64(free)/gib)
	} else {
		size.Status, size.Detail = Warn, "couldn't read disk usage"
	}

	s.testScratch(ctx, w, e, &write)
	return []Check{where, size, write, guard}
}

// scratchFolders are the folders the stack writes downloads in progress to:
// incomplete/ for qBittorrent and, with SABnzbd, usenet/.
func scratchFolders(e *env) []string {
	if e.on(sab) {
		return []string{"incomplete", "usenet"}
	}
	return []string{"incomplete"}
}

// testScratch writes a test file in each scratch folder, in a fresh folder,
// removing only its own file. incomplete/ also gets a speed test.
func (s *Service) testScratch(ctx context.Context, w io.Writer, e *env, write *Check) {
	dir := e.global("scratch_dir")
	var ok []string
	rate := ""
	for _, name := range scratchFolders(e) {
		t := name + "/" + testName("check")
		fill := `echo > ` + t + `/a`
		if name == "incomplete" {
			fill = `echo "› Writing a 256 MB test file in ` + t + `/" >&2
dd if=/dev/zero of=` + t + `/a bs=1M count=256 conv=fsync`
		}
		out, err := host.As(ctx, s.docker, w, "test", e.user, []string{dir + ":/scratch"}, `cd /scratch || exit 1
if [ ! -d `+name+` ]; then echo "missing"; exit 0; fi
mkdir `+t+` || exit 1
if out=$(`+fill+` 2>&1); then ok=1; else ok=0; fi
echo "$out" | tail -1
rm -f `+t+`/a
rmdir `+t+`
[ $ok = 1 ]`)
		switch {
		case strings.TrimSpace(out) == "missing":
			write.Status, write.Detail, write.Fix = Fail, name+"/ doesn't exist yet. Prepare folder creates it.", "prepare"
			return
		case err != nil:
			reason := strings.TrimSpace(out)
			if reason == "" {
				reason = err.Error()
			}
			write.Status, write.Fix = Fail, ""
			write.Detail = "can't write to " + name + "/: " + reason + ". dockarr never changes existing folders; fix its ownership or set PUID/PGID to match."
			if s.scratchMade(ctx, dir, name) {
				write.Detail = "can't write to " + name + "/: " + reason + ". dockarr made it for another user; Prepare folder hands it to " + e.user + "."
				write.Fix = "prepare"
			}
			return
		}
		ok = append(ok, name+"/")
		if name == "incomplete" {
			rate = ddRate(out)
		}
	}
	write.Status, write.Fix = OK, ""
	write.Detail = strings.Join(ok, " and ") + " is writable"
	if len(ok) > 1 {
		write.Detail = strings.Join(ok, " and ") + " are writable"
	}
	if rate != "" {
		write.Detail += ", writes at " + rate
	}
}

// scratchMadeKey records the incomplete/ folder dockarr created on the
// scratch disk, so a later PUID/PGID change may hand it to the new user;
// other folders get the key with their name added.
const scratchMadeKey = "setup.scratch.created"

func madeKey(name string) string {
	if name == "incomplete" {
		return scratchMadeKey
	}
	return scratchMadeKey + "." + name
}

// scratchMade reports whether dockarr created the folder name in dir.
func (s *Service) scratchMade(ctx context.Context, dir, name string) bool {
	v, _ := s.stored(ctx, madeKey(name))
	return v != "" && v == path.Join(dir, name)
}

// prepareScratch creates each scratch folder the stack needs, owned by the
// stack user, if it doesn't exist, or hands it to the stack user if dockarr
// created it. The scratch folder itself and anything else in it are left
// alone.
func (s *Service) prepareScratch(ctx context.Context, w io.Writer, e *env, _ Input) error {
	for _, name := range scratchFolders(e) {
		if err := s.prepareFolder(ctx, w, e, name); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) prepareFolder(ctx context.Context, w io.Writer, e *env, name string) error {
	dir := e.global("scratch_dir")
	d := host.Quote(dir)
	chown := `chown ` + e.user + ` "$d/` + name + `"`
	missing := `echo "$d doesn't exist. Mount the scratch disk there first." >&2; exit 1`
	if s.mac() {
		chown = "" // Docker Desktop maps file ownership itself
		// No separate disk to mount on a Mac: create the folder (its parent must exist).
		missing = `mkdir "$d" || exit 1; echo "Created $d" >&2`
	}
	existing := `echo "$d/` + name + ` already exists; left as is." >&2; exit 0`
	if s.scratchMade(ctx, dir, name) {
		existing = chown + `
echo "$d/` + name + ` (made by dockarr) is now owned by ` + e.user + `" >&2; exit 0`
	}
	out, err := s.machine.Shell(ctx, w, `d=`+d+`
if [ ! -d "$d" ]; then `+missing+`; fi
if [ -e "$d/`+name+`" ]; then `+existing+`; fi
mkdir "$d/`+name+`" || exit 1
echo created
`+chown+`
chmod 775 "$d/`+name+`"
echo "Created $d/`+name+` for `+e.user+`" >&2`)
	if strings.Contains(out, "created") {
		if err := s.saveStored(ctx, madeKey(name), path.Join(dir, name)); err != nil {
			return fmt.Errorf("record the scratch folder: %w", err)
		}
	}
	return err
}

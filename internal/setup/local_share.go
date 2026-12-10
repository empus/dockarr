package setup

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/host"
)

// Media on this machine (media_storage "local"): the data folder is a local
// disk or folder that dockarr uses as it is. Nothing is mounted; the checks
// say which disk holds it and whether that disk is back after a reboot.

// local reports whether the media lives on this machine rather than a NAS.
func (e *env) local() bool { return e.global("media_storage") == "local" }

// storage names where the media lives, for messages.
func (e *env) storage() string {
	if e.local() {
		return "the disk"
	}
	return "the NAS"
}

// localFolder fills the data folder and reboot checks in local mode. It
// reports false when the folder can't be used yet, so the other checks wait.
func (s *Service) localFolder(ctx context.Context, w io.Writer, e *env, folder, boot *Check) bool {
	dir := e.global("data_dir")
	folder.Label, folder.Fix = "Data folder "+dir, ""
	raw, err := s.machine.Shell(ctx, w, localFolderScript(dir, s.mac()))
	if err != nil {
		folder.Status, folder.Detail, boot.Status = Fail, "can't check the folder: "+err.Error(), Skip
		return false
	}
	p := lines(raw)
	if p["dir"] != "yes" {
		folder.Status, folder.Detail, folder.Fix = Fail, dir+" doesn't exist. Create folders makes it (its parent folder must exist), or set the data folder to one you have.", "prepare"
		boot.Status = Skip
		return false
	}
	src, target, _ := strings.Cut(p["mnt"], " ")
	fstype := p["fs"]
	if src == "" || target == "" {
		folder.Status, folder.Detail, boot.Status = Warn, dir+" exists, but dockarr couldn't tell which disk it's on", Skip
		return true
	}
	system := target == "/" || (s.mac() && target == "/System/Volumes/Data")
	switch {
	case system && s.mac():
		folder.Status, folder.Detail = OK, dir+", on the Mac's own disk"
	case system:
		folder.Status, folder.Detail = Warn, dir+" is on the system disk ("+src+"). The library and downloads can fill it; a separate disk is safer."
	case networkFS(fstype):
		folder.Status, folder.Detail = OK, dir+" on "+src+" ("+fstype+"), a network share you mounted yourself"
	default:
		folder.Status, folder.Detail = OK, dir+" on "+src+" ("+fstype+")"
	}
	tab, opts, _ := strings.Cut(p["tab"], " ")
	switch {
	case system:
		boot.Status, boot.Detail = OK, "on the system disk"
	case s.mac():
		boot.Status, boot.Detail = OK, "macOS mounts "+target+" itself when the disk is connected"
	case fstype == "zfs":
		boot.Status, boot.Detail = OK, "a ZFS dataset, mounted by ZFS at boot"
	case tab == "":
		boot.Status, boot.Detail = Warn, target+" isn't in /etc/fstab, so it may not be mounted after a reboot"
	case !strings.Contains(","+opts+",", ",nofail,"):
		boot.Status, boot.Detail = OK, target+" is in /etc/fstab, and boot waits for it"
	case !s.dockerWaitsFor(ctx, w, target):
		boot.Status, boot.Detail, boot.Fix = Warn, target+" is in /etc/fstab with nofail, so after a reboot Docker may start the apps before it's mounted", "startup"
	default:
		boot.Status, boot.Detail = OK, target+" is in /etc/fstab, and Docker waits for it at boot"
	}
	return true
}

// localFolderScript prints whether dir exists ("dir yes"), the disk holding
// it ("mnt <source> <mount point>"), its filesystem type ("fs") and, on
// Linux, that mount point's /etc/fstab entry ("tab <source> <options>").
func localFolderScript(dir string, mac bool) string {
	d := `d=` + host.Quote(dir) + `
[ -d "$d" ] && echo "dir yes"
`
	if mac {
		return d + `m=$(df -P "$d" 2>/dev/null | awk 'NR==2 {s=$1; for (i=1; i<=5; i++) $i=""; sub(/^ +/, ""); print s " " $0}')
echo "mnt $m"
t=${m#* }
echo "fs $(mount | grep -F " on $t (" | head -1 | sed 's/.* (\([a-z0-9]*\).*/\1/')"`
	}
	return d + `m=$(findmnt -n -r -o SOURCE,TARGET,FSTYPE --target "$d" 2>/dev/null | head -1)
echo "mnt ${m% *}"
echo "fs ${m##* }"
t=${m#* }; t=${t%% *}
[ -n "$t" ] && echo "tab $(awk -v t="$t" '$1 !~ /^#/ && $2 == t {print $1, $4; exit}' /etc/fstab)"`
}

func networkFS(fstype string) bool {
	return strings.HasPrefix(fstype, "nfs") || strings.HasPrefix(fstype, "smb") || fstype == "cifs" || strings.HasPrefix(fstype, "fuse.sshfs")
}

// createLocalFolder makes a missing data folder (not its parents) for the
// stack user. An existing folder is left as it is.
func (s *Service) createLocalFolder(ctx context.Context, w io.Writer, e *env) error {
	dir := e.global("data_dir")
	own := `chown ` + host.Quote(e.user) + ` "$d"`
	if s.mac() {
		own = ":" // Docker Desktop maps ownership itself
	}
	_, err := s.machine.Shell(ctx, w, `d=`+host.Quote(dir)+`
[ -d "$d" ] && exit 0
[ -d "$(dirname "$d")" ] || { echo "$(dirname "$d") doesn't exist. Create it, or mount the disk there, first." >&2; exit 1; }
mkdir "$d" || exit 1
`+own+`
echo "Created $d" >&2`)
	return err
}

// dataReady refuses work that would bind a missing data folder (Docker would
// create it, empty and owned by root, on the system disk) or, with media on
// a NAS, a share that isn't mounted (the apps would fill the system disk).
func (s *Service) dataReady(ctx context.Context, e *env) error {
	dir := e.global("data_dir")
	if e.local() {
		raw, err := s.machine.Shell(ctx, nil, `[ -d `+host.Quote(dir)+` ] && echo yes || echo no`)
		if err != nil {
			return fmt.Errorf("check the data folder: %w", err)
		}
		if strings.TrimSpace(raw) != "yes" {
			return fmt.Errorf("the data folder %s doesn't exist; create it in Settings → Media share first", dir)
		}
		return nil
	}
	src, _, _, err := s.shareMount(ctx, nil, dir)
	if err != nil {
		return fmt.Errorf("check the media share: %w", err)
	}
	if src == "" {
		return fmt.Errorf("nothing is mounted at %s; mount the NAS share in Settings → Media share first, or set Where your media lives to this machine", dir)
	}
	return nil
}

// Preflight checks what the services in ids need on this machine before
// they start: the host folders they mount (data_dir, scratch_dir), so a
// deploy never binds a folder that isn't there, and their host ports.
func (s *Service) Preflight(ctx context.Context, ids []string) error {
	e, err := s.env(ctx)
	if err != nil {
		return err
	}
	uses := map[string]bool{}
	for _, id := range ids {
		mf, ok := s.stack.Catalog().Get(id)
		if !ok {
			continue
		}
		for _, v := range mf.Volumes {
			switch v.Source {
			case catalog.SourceData:
				uses["data_dir"] = true
			case catalog.SourceScratch:
				uses["scratch_dir"] = true
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(uses)) {
		switch k {
		case "data_dir":
			if err := s.dataReady(ctx, e); err != nil {
				return err
			}
		case "scratch_dir":
			dir := e.global("scratch_dir")
			raw, err := s.machine.Shell(ctx, nil, `[ -d `+host.Quote(dir)+` ] && echo yes || echo no`)
			if err != nil {
				return fmt.Errorf("check the scratch folder: %w", err)
			}
			if strings.TrimSpace(raw) != "yes" {
				return fmt.Errorf("the scratch folder %s doesn't exist; set it up in Settings → Scratch disk first", dir)
			}
		}
	}
	return s.clashError(ctx, ids)
}

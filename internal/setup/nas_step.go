package setup

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/empus/dockarr/internal/host"
)

// DefaultMountOptions keep boot going if the NAS is down (nofail) and wait
// for the network (_netdev). The NFS version is negotiated.
const DefaultMountOptions = "_netdev,nofail,noatime"

var (
	serverPattern  = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,252})$`)
	exportPattern  = regexp.MustCompile(`^/[A-Za-z0-9._/-]{0,1000}$`)
	optionsPattern = regexp.MustCompile(`^[A-Za-z0-9_=.,:-]{1,512}$`)
)

func validateMount(in *Input) error {
	switch in.Protocol {
	case "smb":
		return validateSMB(in)
	case "", "nfs":
		in.Protocol = "nfs"
	default:
		return &InputError{"protocol: choose nfs or smb"}
	}
	if in.Options == "" {
		in.Options = DefaultMountOptions
	}
	switch {
	case !serverPattern.MatchString(in.Server):
		return &InputError{"server: enter the NAS host name or IPv4 address"}
	case !exportPattern.MatchString(in.Export) || strings.Contains(in.Export, ".."):
		return &InputError{"export: enter an absolute export path, e.g. /var/nfs/shared/media"}
	case !optionsPattern.MatchString(in.Options):
		return &InputError{"options: comma-separated mount options only"}
	}
	// Whatever else is chosen, a NAS that's down must never hold up boot.
	opts := strings.Split(in.Options, ",")
	for _, o := range []string{"nofail", "_netdev"} {
		if !slices.Contains(opts, o) {
			in.Options += "," + o
		}
	}
	return nil
}

// nfsClient installs the host's NFS client if it's missing (Debian/Ubuntu or Fedora/RHEL).
const nfsClient = `if ! command -v mount.nfs >/dev/null 2>&1; then
  if command -v apt-get >/dev/null 2>&1; then
    echo "Installing nfs-common on the host…" >&2
    export DEBIAN_FRONTEND=noninteractive
    apt-get update -qq >&2 && apt-get install -y -qq nfs-common >&2
  elif command -v dnf >/dev/null 2>&1; then
    echo "Installing nfs-utils on the host…" >&2
    dnf install -y -q nfs-utils >&2
  else
    echo "No NFS client on the host and no known package manager; install the NFS client package, then retry." >&2
    exit 1
  fi
fi
`

// mountNAS adds the share to /etc/fstab (after a test mount) and mounts it.
// It refuses to touch an existing fstab entry or mount for the folder.
func (s *Service) mountNAS(ctx context.Context, w io.Writer, e *env, in Input) error {
	if e.local() {
		return &InputError{"your media is set to this machine, so there's nothing to mount. Set Where your media lives to a NAS to mount a share."}
	}
	var mount action
	switch {
	case in.Protocol == "smb" && s.mac():
		mount = s.mountSMBMac
	case in.Protocol == "smb":
		mount = s.mountSMBLinux
	case s.mac():
		mount = s.mountNASMac
	default:
		mount = s.mountNASLinux
	}
	if err := mount(ctx, w, e, in); err != nil {
		return err
	}
	// NAS monitoring usually talks to the same NAS: fill in its address once.
	if e.global("nas_url") == "" {
		if err := s.stack.UpdateGlobal(ctx, map[string]string{"nas_url": in.Server}); err != nil {
			return fmt.Errorf("save the NAS address: %w", err)
		}
	}
	return nil
}

// dockerDropIn makes Docker wait for the share at boot.
const dockerDropIn = "/etc/systemd/system/docker.service.d/dockarr-media-share.conf"

// dockerAfterShare (a script with the mount point in $t) starts Docker after
// the share is mounted at boot, so containers never bind an empty folder.
// A nofail mount isn't ordered before remote-fs.target, so Docker waits for
// the mount unit itself; Wants= (not Requires=) still starts Docker, and
// dockarr with it, when the NAS is down.
const dockerAfterShare = `if command -v systemctl >/dev/null 2>&1 && [ -d /etc/systemd/system ]; then
  unit=$(systemd-escape --path --suffix=mount "$t")
  mkdir -p /etc/systemd/system/docker.service.d
  printf '[Unit]\nAfter=remote-fs.target %s\nWants=%s\n' "$unit" "$unit" > ` + dockerDropIn + `
  systemctl daemon-reload
  echo "Docker now starts after $t is mounted at boot" >&2
fi`

// dockerWaitsFor reports whether Docker is set to start after the mount at
// dir (see dockerAfterShare). Hosts without systemd count as yes.
func (s *Service) dockerWaitsFor(ctx context.Context, w io.Writer, dir string) bool {
	out, err := s.machine.Shell(ctx, w, `command -v systemctl >/dev/null 2>&1 || { echo yes; exit 0; }
grep -qF -- "$(systemd-escape --path --suffix=mount `+host.Quote(dir)+`)" `+dockerDropIn+` 2>/dev/null && echo yes || echo no`)
	return err == nil && strings.TrimSpace(out) == "yes"
}

// startupNASLinux sets Docker to start after the disk or share holding dir
// is mounted at boot, for one that's already in /etc/fstab (a share mounted
// before dockarr did this, or a local disk).
func (s *Service) startupNASLinux(ctx context.Context, w io.Writer, dir string) error {
	_, err := s.machine.Shell(ctx, w, `d=`+host.Quote(dir)+`
t=$(findmnt -n -r -o TARGET --target "$d")
if [ -z "$t" ] || [ "$t" = / ]; then echo "$d is on the system disk, which is always there at boot." >&2; exit 1; fi
awk -v t="$t" '$1 !~ /^#/ && $2 == t {f=1} END {exit !f}' /etc/fstab || { echo "$t isn't in /etc/fstab. Mount the share with dockarr, or add the disk to /etc/fstab, first." >&2; exit 1; }
`+dockerAfterShare)
	return err
}

// mountGuard (a script with the mount point in $t) refuses a folder that
// already has an /etc/fstab entry or a mount, or holds files, and creates it
// if it's missing.
const mountGuard = `existing=$(awk -v t="$t" '$1 !~ /^#/ && $2 == t' /etc/fstab)
if [ -n "$existing" ]; then echo "/etc/fstab already has an entry for $t: $existing. Remove or fix it by hand." >&2; exit 1; fi
if awk -v t="$t" '$2 == t {f=1} END {exit !f}' /proc/self/mounts; then echo "$t is already mounted." >&2; exit 1; fi
mkdir -p "$t"
if [ -n "$(ls -A "$t")" ]; then echo "$t is not empty. Move its contents away first; mounting would hide them." >&2; exit 1; fi`

// fstabBackup (a script) copies /etc/fstab to a dated backup.
const fstabBackup = `backup="/etc/fstab.dockarr-$(date +%Y%m%d%H%M%S)"
cp /etc/fstab "$backup"
echo "Saved a backup of /etc/fstab to $backup" >&2`

func (s *Service) mountNASLinux(ctx context.Context, w io.Writer, e *env, in Input) error {
	if strings.ContainsAny(e.global("data_dir"), " \t") {
		return &InputError{"data share: choose a folder without spaces to mount the NAS on, like /data"}
	}
	src := in.Server + ":" + in.Export
	fmt.Fprintf(w, "Mounting %s at %s (%s)\n", src, e.global("data_dir"), in.Options)
	_, err := s.machine.Shell(ctx, w, `set -e
t=`+host.Quote(e.global("data_dir"))+`
src=`+host.Quote(src)+`
opts=`+host.Quote(in.Options)+`
`+nfsClient+`
`+mountGuard+`
echo "Test mount…" >&2
mount -t nfs -o "$opts" "$src" "$t"
umount "$t"
`+fstabBackup+`
printf '# Media share, added by dockarr\n%s %s nfs %s 0 0\n' "$src" "$t" "$opts" >> /etc/fstab
`+dockerAfterShare+`
mount "$t"
echo "Mounted $src at $t" >&2`)
	return err
}

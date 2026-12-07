package setup

import (
	"context"
	"fmt"
	"io"
	"regexp"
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
	mount := s.mountNASLinux
	if s.mac() {
		mount = s.mountNASMac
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

func (s *Service) mountNASLinux(ctx context.Context, w io.Writer, e *env, in Input) error {
	src := in.Server + ":" + in.Export
	fmt.Fprintf(w, "Mounting %s at %s (%s)\n", src, e.global("data_dir"), in.Options)
	_, err := s.machine.Shell(ctx, w, `set -e
t=`+host.Quote(e.global("data_dir"))+`
src=`+host.Quote(src)+`
opts=`+host.Quote(in.Options)+`
`+nfsClient+`
existing=$(awk -v t="$t" '$1 !~ /^#/ && $2 == t' /etc/fstab)
if [ -n "$existing" ]; then echo "/etc/fstab already has an entry for $t: $existing. Remove or fix it by hand." >&2; exit 1; fi
if awk -v t="$t" '$2 == t {f=1} END {exit !f}' /proc/self/mounts; then echo "$t is already mounted." >&2; exit 1; fi
mkdir -p "$t"
if [ -n "$(ls -A "$t")" ]; then echo "$t is not empty. Move its contents away first; mounting would hide them." >&2; exit 1; fi
echo "Test mount…" >&2
mount -t nfs -o "$opts" "$src" "$t"
umount "$t"
backup="/etc/fstab.dockarr-$(date +%Y%m%d%H%M%S)"
cp /etc/fstab "$backup"
echo "Saved a backup of /etc/fstab to $backup" >&2
printf '# Media share, added by dockarr\n%s %s nfs %s 0 0\n' "$src" "$t" "$opts" >> /etc/fstab
if command -v systemctl >/dev/null 2>&1 && [ -d /etc/systemd/system ]; then
  # Start Docker after network shares at boot, so containers never see an empty folder.
  mkdir -p /etc/systemd/system/docker.service.d
  printf '[Unit]\nAfter=remote-fs.target\nWants=remote-fs.target\n' > /etc/systemd/system/docker.service.d/dockarr-media-share.conf
  systemctl daemon-reload
fi
mount "$t"
echo "Mounted $src at $t" >&2`)
	return err
}

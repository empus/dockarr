package setup

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/empus/dockarr/internal/host"
)

// SMB (CIFS) shares need a username and password, unlike NFS. They're
// settings (smb_username, smb_password); the password is sealed in the
// database and reaches the host only on standard input: on Linux into a root-only credentials file that
// /etc/fstab names, on a Mac into the System keychain, which the launch
// daemon reads at startup. It's never in a command line, /etc/fstab,
// compose.yaml or the launch daemon.

var (
	sharePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)
	userPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)
	unsafeName   = regexp.MustCompile(`[^A-Za-z0-9._-]`)
)

const maxPassword = 256

func validateSMB(in *Input) error {
	switch {
	case !serverPattern.MatchString(in.Server):
		return &InputError{"server: enter the NAS host name or IPv4 address"}
	case !sharePattern.MatchString(in.Share):
		return &InputError{"share: enter the share's name as the NAS shows it, e.g. media (letters, digits, dots, dashes and underscores)"}
	}
	return nil
}

// smbLogin is the saved SMB username and password, checked.
func smbLogin(e *env) (user, password string, err error) {
	user, password = e.global("smb_username"), e.global("smb_password")
	switch {
	case user == "" || password == "":
		return "", "", &InputError{"enter the SMB username and password in Where your media lives, and save them, first"}
	case !userPattern.MatchString(user):
		return "", "", &InputError{"SMB username: letters, digits, dots, dashes, underscores and @ only"}
	case len(password) > maxPassword || strings.ContainsAny(password, "\x00\r\n"):
		return "", "", &InputError{"SMB password: up to 256 characters, on one line"}
	}
	return user, password, nil
}

// smbSource is the share as mount.cifs names it.
func smbSource(in Input) string { return "//" + in.Server + "/" + in.Share }

// smbCredPath is the credentials file for the share mounted at dir, in a
// folder of dockarr's own: /etc/dockarr/smb-data.cred for /data.
func smbCredPath(dir string) string {
	name := unsafeName.ReplaceAllString(strings.ReplaceAll(dir, "/", "-"), "_")
	return "/etc/dockarr/smb" + name + ".cred"
}

// smbCredentials is the credentials file mount.cifs reads.
func smbCredentials(user, password string) string {
	return "username=" + user + "\npassword=" + password + "\n"
}

// smbOptions mount the share for the stack user. CIFS can't store Linux
// owners, so every file shows as uid/gid, with group write so the apps
// can share files. vers=3 is SMB 3.0 or newer.
func smbOptions(cred, puid, pgid string) string {
	return "credentials=" + cred + ",uid=" + puid + ",gid=" + pgid + ",file_mode=0664,dir_mode=0775,vers=3,_netdev,nofail,noatime"
}

// smbFstabLine is the share's /etc/fstab entry.
func smbFstabLine(src, dir, opts string) string {
	return src + " " + dir + " cifs " + opts + " 0 0"
}

// saveCred (a script with the file in $cred) writes standard input to it,
// readable only by root, creating its folder (only root can open it) if
// it's missing.
const saveCred = `[ -d "${cred%/*}" ] || mkdir -m 700 "${cred%/*}"
rm -f "$cred.new"
(umask 077; cat > "$cred.new")
mv -f "$cred.new" "$cred"`

// cifsClient installs the host's SMB client if it's missing.
const cifsClient = `if ! command -v mount.cifs >/dev/null 2>&1; then
  if command -v apt-get >/dev/null 2>&1; then
    echo "Installing cifs-utils on the host…" >&2
    export DEBIAN_FRONTEND=noninteractive
    apt-get update -qq >&2 && apt-get install -y -qq cifs-utils >&2
  elif command -v dnf >/dev/null 2>&1; then
    echo "Installing cifs-utils on the host…" >&2
    dnf install -y -q cifs-utils >&2
  else
    echo "No SMB client on the host and no known package manager; install cifs-utils, then retry." >&2
    exit 1
  fi
fi
`

// mountSMBLinux writes the login to a root-only credentials file, test
// mounts the share, then adds it to /etc/fstab (after a backup) and mounts
// it. Like NFS, it refuses a folder with an fstab entry or a mount.
func (s *Service) mountSMBLinux(ctx context.Context, w io.Writer, e *env, in Input) error {
	user, password, err := smbLogin(e)
	if err != nil {
		return err
	}
	dir := e.global("data_dir")
	if strings.ContainsAny(dir, " \t") {
		return &InputError{"data share: choose a folder without spaces to mount the NAS on, like /data"}
	}
	src, cred := smbSource(in), smbCredPath(dir)
	opts := smbOptions(cred, e.global("puid"), e.global("pgid"))
	fmt.Fprintf(w, "Mounting %s at %s as %s (files owned by %s)\n", src, dir, user, e.user)
	_, err = s.machine.ShellInput(ctx, w, smbCredentials(user, password), `set -e
t=`+host.Quote(dir)+`
src=`+host.Quote(src)+`
cred=`+host.Quote(cred)+`
opts=`+host.Quote(opts)+`
`+cifsClient+mountGuard+`
if grep -qF -- "credentials=$cred" /etc/fstab; then echo "/etc/fstab already uses $cred for another share. Remove that entry by hand first." >&2; exit 1; fi
`+saveCred+`
echo "Saved the login in $cred, readable only by root" >&2
echo "Test mount…" >&2
if ! mount -t cifs -o "$opts" "$src" "$t"; then rm -f "$cred"; exit 1; fi
umount "$t"
`+fstabBackup+`
printf '# Media share, added by dockarr\n%s\n' `+host.Quote(smbFstabLine(src, dir, opts))+` >> /etc/fstab
`+dockerAfterShare+`
mount "$t"
echo "Mounted $src at $t" >&2`)
	if err != nil {
		return fmt.Errorf("mount %s (%w). Check the share name, the username and password, and that SMB is on for the share", src, err)
	}
	return nil
}

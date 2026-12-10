package setup

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os/user"
	"regexp"
	"strings"

	"github.com/empus/dockarr/internal/host"
)

// SMB on a Mac: macOS lets only the user who mounted an SMB share use it,
// so the launch daemon (root) creates the folder in /Volumes and runs
// mount_smbfs as the Mac user who runs dockarr and Docker Desktop. The
// password is in the System keychain, which only root can read, as a
// generic password the launch daemon reads with security(1) at startup;
// it's never in the launch daemon itself. It reaches mount_smbfs through
// su's environment, not sudo, which would log the command line.

const macKeychain = "/Library/Keychains/System.keychain"

var (
	// macUser is the Mac user dockarr runs as, who mounts the share.
	macUser        = defaultMacUser
	macUserPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,63}$`)
	// A mount point in /Volumes, used unquoted inside su's command.
	macVolumePattern = regexp.MustCompile(`^/Volumes/[A-Za-z0-9._-]{1,255}$`)
)

func defaultMacUser() string {
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return ""
}

// pctEncode percent-encodes everything but letters, digits and -._~, for a
// URL's user and password (and so the result is safe unquoted in a shell).
func pctEncode(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.IndexByte("-._~", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// smbAccount names the share's keychain item.
func smbAccount(user, server, share string) string { return user + "@" + server + "/" + share }

// macSMBMountCmd mounts //user@server/share at mnt (a macVolumePattern) as
// the Mac user mac (a macUserPattern), with the password from the System
// keychain (stored percent-encoded), trying up to tries times like
// macMountCmd.
func macSMBMountCmd(user, server, share, mnt, mac string, tries int) string {
	pw := `PW=$(security find-generic-password -s ` + macDaemonLabel + ` -a ` + host.Quote(smbAccount(user, server, share)) + ` -w ` + macKeychain + `)`
	mount := pw + ` && PW=$PW su -m ` + mac + ` -c '/sbin/mount_smbfs -N //` + pctEncode(user) + `:$PW@` + server + `/` + share + ` ` + mnt + `'`
	return macMountLoop(mnt, " && chown "+mac+" "+host.Quote(mnt), mount, tries)
}

// macSMBPlist is a launch daemon that mounts the SMB share at startup.
func macSMBPlist(user, server, share, mnt, mac string) string {
	return macPlist(macSMBMountCmd(user, server, share, mnt, mac, 60))
}

// macSMBPlistFor is the launch daemon dockarr would install for the SMB
// share src (as `mount` shows it: //user@server/share) at mnt, or "".
func macSMBPlistFor(src, mnt string) string {
	rest, ok := strings.CutPrefix(src, "//")
	i := strings.LastIndex(rest, "@")
	server, share, found := strings.Cut(rest[i+1:], "/")
	if !ok || i < 0 || !found {
		return ""
	}
	user, err := url.PathUnescape(rest[:i])
	if err != nil {
		return ""
	}
	return macSMBPlist(user, server, share, mnt, macUser())
}

// mountSMBMac stores the password in the System keychain, mounts the share
// at /Volumes/<share> (or keeps it where it's already mounted), adds the
// launch daemon and makes that folder the data share.
func (s *Service) mountSMBMac(ctx context.Context, w io.Writer, e *env, in Input) error {
	user, password, err := smbLogin(e)
	if err != nil {
		return err
	}
	src := "//" + user + "@" + in.Server + "/" + in.Share // as `mount` shows it
	out, err := s.machine.Shell(ctx, w, "mount")
	if err != nil {
		return err
	}
	mnt := macMountPoint(out, src)
	if mnt == "" {
		mnt = "/Volumes/" + in.Share
	}
	mac := macUser()
	if !macVolumePattern.MatchString(mnt) || !macUserPattern.MatchString(mac) {
		return fmt.Errorf("can't mount %s at %s as %q; mount it in Finder instead", src, mnt, mac)
	}
	// The password goes to a file only this user can read, through standard
	// input, so it's in no command line; root moves it into the keychain.
	tmp, err := s.machine.ShellInput(ctx, nil, pctEncode(password), `umask 077; f=$(mktemp -t dockarr) && cat > "$f" && echo "$f"`)
	if err != nil {
		return fmt.Errorf("pass on the password: %w", err)
	}
	f := host.Quote(strings.TrimSpace(tmp))
	defer s.machine.Shell(context.WithoutCancel(ctx), nil, "rm -f "+f)
	now := `pw=$(cat ` + f + `) && security add-generic-password -U -s ` + macDaemonLabel + ` -a ` + host.Quote(smbAccount(user, in.Server, in.Share)) +
		` -l ` + host.Quote("dockarr media share") + ` -w $pw ` + macKeychain + ` || exit 1; ` +
		macMountNow(macSMBMountCmd(user, in.Server, in.Share, mnt, mac, 1))
	if err := s.installMacDaemon(ctx, w, src, mnt, now, macSMBPlist(user, in.Server, in.Share, mnt, mac)); err != nil {
		return fmt.Errorf("mount %s (%w). Check the share name, the username and password, and that SMB is on for the share", src, err)
	}
	fmt.Fprintf(w, "Mounted at %s; using it as the data share\n", mnt)
	return s.stack.UpdateGlobal(ctx, map[string]string{"data_dir": mnt})
}

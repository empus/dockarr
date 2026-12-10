package setup

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/empus/dockarr/internal/host"
)

// macOS has no /etc/fstab for this, so dockarr mounts the share with the
// same command a launch daemon runs at startup. NAS NFS servers usually
// accept only privileged source ports, which on macOS needs root (mount -o
// resvport; Finder's Connect to Server can't), so macOS asks for an
// administrator password, once for both.

const (
	macDaemonLabel = "io.dockarr.media-share"
	macDaemon      = "/Library/LaunchDaemons/" + macDaemonLabel + ".plist"
	macDaemonLog   = "/var/log/dockarr-media-share.log"
)

// macMountCmd mounts src at mnt unless something is mounted there already,
// trying up to tries times, 5 seconds apart (the network may not be up yet
// at startup). An existing mnt folder must be empty.
func macMountCmd(src, mnt string, tries int) string {
	return macMountLoop(mnt, "", "mount -t nfs -o resvport,nfc "+host.Quote(src)+" "+host.Quote(mnt), tries)
}

// macMountLoop runs mount (a command) to mount at mnt unless something is
// mounted there already, as macMountCmd describes. made runs after
// creating the mnt folder ("" for nothing; it starts with " && ").
func macMountLoop(mnt, made, mount string, tries int) string {
	t := host.Quote(mnt)
	return fmt.Sprintf(`if mount | grep -qF %s; then exit 0; fi; `+
		`if [ -e %[2]s ] && ls -A %[2]s | grep -q .; then echo %[2]s is not empty >&2; exit 1; fi; `+
		`made=0; [ -d %[2]s ] || { mkdir %[2]s%[3]s || exit 1; made=1; }; i=1; `+
		`until %[4]s; do if [ $i -ge %[5]d ]; then [ $made = 0 ] || rmdir %[2]s 2>/dev/null; exit 1; fi; i=$((i+1)); sleep 5; done`,
		host.Quote(" on "+mnt+" ("), t, made, mount, tries)
}

// macDaemonPlist is a launch daemon that mounts the NFS share at startup.
func macDaemonPlist(src, mnt string) string { return macPlist(macMountCmd(src, mnt, 60)) }

// macPlist is a launch daemon that runs script at startup.
func macPlist(script string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(script))
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>` + macDaemonLabel + `</string>
	<key>ProgramArguments</key><array><string>/bin/sh</string><string>-c</string><string>` + b.String() + `</string></array>
	<key>RunAtLoad</key><true/>
	<key>StandardErrorPath</key><string>` + macDaemonLog + `</string>
</dict>
</plist>
`
}

// asAdmin runs a shell command as root after macOS asks for an
// administrator password.
func (s *Service) asAdmin(ctx context.Context, w io.Writer, cmd string) error {
	if strings.ContainsAny(cmd, `"\`) { // they'd need AppleScript escaping
		return errors.New("internal error: unsafe administrator command")
	}
	script := `do shell script "` + cmd + `" with prompt "dockarr needs to mount your NAS share." with administrator privileges`
	_, err := s.machine.Shell(ctx, w, "osascript -e "+host.Quote(script))
	return err
}

// installMacDaemon runs now as root (it mounts the share, if needed) and
// installs plist, the launch daemon that mounts src at mnt at startup,
// with one password prompt.
func (s *Service) installMacDaemon(ctx context.Context, w io.Writer, src, mnt, now, plist string) error {
	tmp, err := s.machine.Shell(ctx, nil, `f=$(mktemp -t dockarr) && printf '%s' `+host.Quote(plist)+` > "$f" && echo "$f"`)
	if err != nil {
		return fmt.Errorf("write the launch daemon: %w", err)
	}
	f := host.Quote(strings.TrimSpace(tmp))
	defer s.machine.Shell(context.WithoutCancel(ctx), nil, "rm -f "+f)
	fmt.Fprintf(w, "Mounting %s at %s and adding %s so macOS mounts it at startup; macOS asks for your password\n", src, mnt, macDaemon)
	return s.asAdmin(ctx, w, now+
		`install -m 644 -o root -g wheel `+f+` `+macDaemon+` || exit 1; `+
		`launchctl bootout system/`+macDaemonLabel+` 2>/dev/null && sleep 1; `+
		`launchctl bootstrap system `+macDaemon)
}

// mountNASMac mounts the share at /Volumes/<share name> (or keeps it where
// it's already mounted) and makes that folder the data share.
func (s *Service) mountNASMac(ctx context.Context, w io.Writer, _ *env, in Input) error {
	src := in.Server + ":" + in.Export // both validated: no quotes, spaces or backslashes
	out, err := s.machine.Shell(ctx, w, "mount")
	if err != nil {
		return err
	}
	mnt := macMountPoint(out, src)
	if mnt == "" {
		mnt = "/Volumes/" + path.Base(in.Export)
	}
	if err := s.installMacDaemon(ctx, w, src, mnt, macMountNow(macMountCmd(src, mnt, 1)), macDaemonPlist(src, mnt)); err != nil {
		return fmt.Errorf("mount %s (%w). Check that the NAS exports it to this Mac (Find exports), or mount it over SMB instead", src, err)
	}
	fmt.Fprintf(w, "Mounted at %s; using it as the data share\n", mnt)
	return s.stack.UpdateGlobal(ctx, map[string]string{"data_dir": mnt})
}

// startupNAS makes a share that's already mounted come back properly after
// a restart: on a Mac it adds the launch daemon, on Linux it makes Docker
// wait for the share.
func (s *Service) startupNAS(ctx context.Context, w io.Writer, e *env, _ Input) error {
	dir := e.global("data_dir")
	if !s.mac() {
		return s.startupNASLinux(ctx, w, dir)
	}
	src, fstype, _, err := s.shareMount(ctx, w, dir)
	if err != nil {
		return err
	}
	if src == "" || !strings.HasPrefix(fstype, "nfs") {
		return fmt.Errorf("no NFS share is mounted at %s. For an SMB share, unmount it and mount it here with its login", dir)
	}
	return s.installMacDaemon(ctx, w, src, dir, macMountNow(macMountCmd(src, dir, 1)), macDaemonPlist(src, dir))
}

// macMountNow runs a mount command once, stopping the admin script if it fails.
func macMountNow(cmd string) string { return `( ` + cmd + ` ) || exit 1; ` }

// macStartupCheck reports whether the launch daemon mounts src at dir.
func (s *Service) macStartupCheck(ctx context.Context, c *Check, src, fstype, dir string) {
	got, _ := s.machine.Shell(ctx, nil, "cat "+macDaemon+" 2>/dev/null")
	want := macDaemonPlist(src, dir)
	if fstype == "smbfs" {
		want = macSMBPlistFor(src, dir)
	}
	switch {
	case got != "" && got == want:
		c.Status, c.Detail = OK, "a launch daemon mounts it at startup ("+macDaemon+")"
	case strings.HasPrefix(fstype, "nfs"):
		c.Status, c.Detail, c.Fix = Warn, "macOS won't mount it again after a restart. Mount at startup adds a launch daemon that does.", "startup"
	default:
		c.Status, c.Detail = Warn, "macOS won't mount it again after a restart; reconnect it in Finder, or add it to Login Items"
	}
}

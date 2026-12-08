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
	t, q := host.Quote(mnt), host.Quote(src)
	return fmt.Sprintf(`if mount | grep -qF %s; then exit 0; fi; `+
		`if [ -e %[2]s ] && ls -A %[2]s | grep -q .; then echo %[2]s is not empty >&2; exit 1; fi; `+
		`made=0; [ -d %[2]s ] || { mkdir %[2]s || exit 1; made=1; }; i=1; `+
		`until mount -t nfs -o resvport,nfc %[3]s %[2]s; do if [ $i -ge %[4]d ]; then [ $made = 0 ] || rmdir %[2]s 2>/dev/null; exit 1; fi; i=$((i+1)); sleep 5; done`,
		host.Quote(" on "+mnt+" ("), t, q, tries)
}

// macDaemonPlist is a launch daemon that mounts the share at startup.
func macDaemonPlist(src, mnt string) string {
	var script bytes.Buffer
	xml.EscapeText(&script, []byte(macMountCmd(src, mnt, 60)))
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>` + macDaemonLabel + `</string>
	<key>ProgramArguments</key><array><string>/bin/sh</string><string>-c</string><string>` + script.String() + `</string></array>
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

// installMacDaemon mounts src at mnt now (if needed) and installs the launch
// daemon that mounts it at startup, with one password prompt.
func (s *Service) installMacDaemon(ctx context.Context, w io.Writer, src, mnt string) error {
	tmp, err := s.machine.Shell(ctx, nil, `f=$(mktemp -t dockarr) && printf '%s' `+host.Quote(macDaemonPlist(src, mnt))+` > "$f" && echo "$f"`)
	if err != nil {
		return fmt.Errorf("write the launch daemon: %w", err)
	}
	f := host.Quote(strings.TrimSpace(tmp))
	defer s.machine.Shell(context.WithoutCancel(ctx), nil, "rm -f "+f)
	fmt.Fprintf(w, "Mounting %s at %s and adding %s so macOS mounts it at startup; macOS asks for your password\n", src, mnt, macDaemon)
	return s.asAdmin(ctx, w, `( `+macMountCmd(src, mnt, 1)+` ) || exit 1; `+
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
	if err := s.installMacDaemon(ctx, w, src, mnt); err != nil {
		return fmt.Errorf("mount %s (%w). Check that the NAS exports it to this Mac (Find exports). Or mount it in Finder, e.g. over SMB, and set the data share to its folder in /Volumes", src, err)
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
		return fmt.Errorf("no NFS share is mounted at %s; use Mount instead", dir)
	}
	return s.installMacDaemon(ctx, w, src, dir)
}

// macStartupCheck reports whether the launch daemon mounts src at dir.
func (s *Service) macStartupCheck(ctx context.Context, c *Check, src, fstype, dir string) {
	got, _ := s.machine.Shell(ctx, nil, "cat "+macDaemon+" 2>/dev/null")
	switch {
	case got == macDaemonPlist(src, dir):
		c.Status, c.Detail = OK, "a launch daemon mounts it at startup ("+macDaemon+")"
	case strings.HasPrefix(fstype, "nfs"):
		c.Status, c.Detail, c.Fix = Warn, "macOS won't mount it again after a restart. Mount at startup adds a launch daemon that does.", "startup"
	default:
		c.Status, c.Detail = Warn, "macOS won't mount it again after a restart; reconnect it in Finder, or add it to Login Items"
	}
}

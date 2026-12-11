package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/host"
	"github.com/empus/dockarr/internal/progress"
)

// Backups are kept on this server in <config>/backups/<app>/, named
// <app>-<time>.tar.gz (an app's data folder) or dockarr-<time>.db (dockarr's
// database), and copied to a folder on the data share. Each app is stopped
// while its folder is read, so its databases are consistent. dockarr's
// secret key isn't backed up: the database's secrets are sealed with it.

const backupStamp = "20060102-150405"

// self is dockarr's own backups' folder and name.
const self = "dockarr"

var backupFile = regexp.MustCompile(`^([a-z][a-z0-9_]*)-(\d{8}-\d{6})\.(tar\.gz|db)$`)

// Backup is one backup on this server.
type Backup struct {
	App  string    `json:"app" doc:"The service, or dockarr for its own database"`
	File string    `json:"file"`
	Size int64     `json:"size" doc:"Bytes"`
	Time time.Time `json:"time"`
}

// backupApps are the services that are on and have an app data folder.
func (s *Service) backupApps(e *env) []string {
	var out []string
	for _, m := range s.stack.Catalog().Services {
		if e.on(m.ID) && slices.ContainsFunc(m.Volumes, func(v catalog.Volume) bool { return v.Source == catalog.SourceAppData }) {
			if _, err := os.Stat(filepath.Join(s.stack.Paths().AppData, m.ID)); err == nil {
				out = append(out, m.ID)
			}
		}
	}
	return out
}

// Backups lists the backups on this server, newest first.
func (s *Service) Backups() ([]Backup, error) {
	dir := s.stack.Paths().Backups
	apps, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Backup{}, nil
	} else if err != nil {
		return nil, fmt.Errorf("list backups: %w", err)
	}
	out := []Backup{}
	for _, a := range apps {
		files, _ := os.ReadDir(filepath.Join(dir, a.Name()))
		for _, f := range files {
			m := backupFile.FindStringSubmatch(f.Name())
			info, err := f.Info()
			if m == nil || m[1] != a.Name() || err != nil {
				continue
			}
			t, _ := time.ParseInLocation(backupStamp, m[2], time.Local)
			out = append(out, Backup{App: m[1], File: f.Name(), Size: info.Size(), Time: t})
		}
	}
	slices.SortFunc(out, func(a, b Backup) int { return b.Time.Compare(a.Time) })
	return out, nil
}

// PrepareBackup reserves backing up dockarr's database and every app's data
// now (or only apps), then copying them to the share.
func (s *Service) PrepareBackup(apps []string) (func(context.Context, io.Writer) error, error) {
	release, err := s.reserve("backups", "backup")
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, w io.Writer) error {
		defer release()
		return s.backupAll(ctx, w, apps)
	}, nil
}

func (s *Service) backupAll(ctx context.Context, w io.Writer, only []string) error {
	e, err := s.env(ctx)
	if err != nil {
		return err
	}
	if err := s.roomFor(ctx, w, map[string]int64{holdData: s.backupNeed(only)}, "Backing up"); err != nil {
		return err
	}
	stamp := time.Now().Format(backupStamp)
	var errs []error
	var made []string
	if len(only) == 0 {
		fmt.Fprintln(w, "Backing up dockarr's database")
		name := self + "-" + stamp + ".db"
		if err := s.backupSelf(ctx, name); err != nil {
			errs = append(errs, err)
		} else {
			made = append(made, self+"/"+name)
		}
	}
	for _, id := range s.backupApps(e) {
		if len(only) > 0 && !slices.Contains(only, id) {
			continue
		}
		name, err := s.backupApp(ctx, w, id, stamp)
		if err != nil {
			fmt.Fprintf(w, "Failed: %v\n", err)
			errs = append(errs, fmt.Errorf("%s: %w", s.AppName(id), err))
			continue
		}
		made = append(made, id+"/"+name)
	}
	s.pruneBackups(e)
	if err := s.copyToShare(ctx, w, e, made); err != nil {
		errs = append(errs, fmt.Errorf("copy to the share: %w", err))
	}
	return errors.Join(errs...)
}

func (s *Service) backupSelf(ctx context.Context, name string) error {
	dir := filepath.Join(s.stack.Paths().Backups, self)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("back up the database: %w", err)
	}
	return s.store.Backup(ctx, filepath.Join(dir, name))
}

// backupApp packs an app's data folder, with the app stopped unless other
// apps share its network (stopping gluetun would cut them off). It's
// started again if it was running.
func (s *Service) backupApp(ctx context.Context, w io.Writer, id, stamp string) (string, error) {
	p := s.stack.Paths()
	if err := os.MkdirAll(filepath.Join(p.Backups, id), 0o750); err != nil {
		return "", err
	}
	name := id + "-" + stamp + ".tar.gz"
	m, _ := s.stack.Catalog().Get(id)
	restart := s.pause(ctx, w, id)
	defer restart()
	fmt.Fprintf(w, "Backing up %s\n", s.AppName(id))
	var ex strings.Builder
	for _, x := range m.BackupExclude {
		ex.WriteString(" --exclude " + host.Quote("./"+x))
	}
	start := time.Now()
	stop := progress.Still(w, func(d time.Duration) string {
		return fmt.Sprintf("  … still backing up %s (%s)", s.AppName(id), d)
	})
	_, err := s.docker.Run(ctx, w, "run", "--rm", "--label", "io.dockarr.helper=backup",
		"--volume", filepath.Join(p.HostAppData, id)+":/src:ro", "--volume", filepath.Join(p.HostBackups, id)+":/dst",
		host.HelperImage, "sh", "-c", `cd /src || exit 1
tar -czf /dst/.part`+ex.String()+` . || { rm -f /dst/.part; exit 1; }
mv /dst/.part /dst/`+name)
	stop()
	if err == nil {
		size := ""
		if fi, e := os.Stat(filepath.Join(p.Backups, id, name)); e == nil {
			size = fmt.Sprintf("%.1f MB, ", float64(fi.Size())/1e6)
		}
		fmt.Fprintf(w, "  ✓ backed up (%s%s)\n", size, time.Since(start).Round(time.Second))
	}
	return name, err
}

// pause stops an app that's running, unless other apps share its network,
// and returns a function that starts it again.
func (s *Service) pause(ctx context.Context, w io.Writer, id string) func() {
	if st, _, _ := s.containerState(ctx, id); st != "running" || s.stack.HasSharers(id) {
		return func() {}
	}
	fmt.Fprintf(w, "Stopping %s while it's read\n", s.AppName(id))
	if _, err := s.docker.Run(ctx, w, "stop", s.stack.Container(id)); err != nil {
		return func() {}
	}
	return func() {
		fmt.Fprintf(w, "Starting %s\n", s.AppName(id))
		s.docker.Run(context.WithoutCancel(ctx), w, "start", s.stack.Container(id))
	}
}

// pruneBackups keeps the newest backup_keep of each app's backups on this
// server. Only files named like dockarr's backups are removed.
func (s *Service) pruneBackups(e *env) {
	keep := max(e.globalInt("backup_keep"), 1)
	all, _ := s.Backups()
	seen := map[string]int{}
	for _, b := range all { // newest first
		if seen[b.App]++; seen[b.App] > keep {
			os.Remove(filepath.Join(s.stack.Paths().Backups, b.App, b.File))
		}
	}
}

// PrepareRestore reserves putting an app's data back from one of its
// backups. The app's current data is backed up first, and what the backups
// leave out (caches, logs, Plex's artwork) is kept.
func (s *Service) PrepareRestore(app, file string) (func(context.Context, io.Writer) error, error) {
	m := backupFile.FindStringSubmatch(file)
	if m == nil || m[1] != app || m[3] != "tar.gz" {
		return nil, &InputError{"not one of that app's backups: " + file}
	}
	if _, err := os.Stat(filepath.Join(s.stack.Paths().Backups, app, file)); err != nil {
		return nil, &InputError{"that backup isn't on this server any more"}
	}
	mf, ok := s.stack.Catalog().Get(app)
	if !ok {
		return nil, &InputError{"unknown app " + app}
	}
	release, err := s.reserve("backups", "restore")
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, w io.Writer) error {
		defer release()
		fmt.Fprintln(w, "Backing up the current data first, so this can be undone")
		if _, err := s.backupApp(ctx, w, app, time.Now().Format(backupStamp)); err != nil {
			return fmt.Errorf("back up the current data first: %w", err)
		}
		return s.restoreApp(ctx, w, mf, file, true)
	}, nil
}

// restoreApp puts an app's data folder back from a backup, with the app
// stopped. It's started again if it was running and start is set.
func (s *Service) restoreApp(ctx context.Context, w io.Writer, mf *catalog.Manifest, file string, start bool) error {
	restart := s.pause(ctx, w, mf.ID)
	if start {
		defer restart()
	}
	var keep strings.Builder
	for _, x := range mf.BackupExclude {
		keep.WriteString(" " + host.Quote(x))
	}
	fmt.Fprintf(w, "Restoring %s from %s\n", s.AppName(mf.ID), file)
	p := s.stack.Paths()
	_, err := s.docker.Run(ctx, w, "run", "--rm", "--label", "io.dockarr.helper=backup",
		"--volume", p.HostAppData+":/appdata", "--volume", filepath.Join(p.HostBackups, mf.ID)+":/b:ro",
		host.HelperImage, "sh", "-c", restoreScript(mf.ID, file, keep.String()))
	return err
}

// restoreScript unpacks a backup next to an app's data folder, moves over
// what backups leave out, then swaps the folders. The old folder is removed
// only after the swap; it was backed up just before.
func restoreScript(app, file, keep string) string {
	a, n := host.Quote(app), host.Quote("."+app+".restoring")
	return `set -e
cd /appdata
rm -rf ` + n + `
mkdir ` + n + `
tar -xzf /b/` + host.Quote(file) + ` -C ` + n + `
for p in` + keep + `; do
  if [ -e ` + a + `/"$p" ]; then mkdir -p ` + n + `/"$(dirname "$p")"; rm -rf ` + n + `/"$p"; mv ` + a + `/"$p" ` + n + `/"$p"; fi
done
mv ` + a + ` ` + host.Quote("."+app+".old") + `
mv ` + n + ` ` + a + `
rm -rf ` + host.Quote("."+app+".old") + `
echo "Restored."`
}

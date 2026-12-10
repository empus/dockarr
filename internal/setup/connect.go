package setup

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/empus/dockarr/internal/wiring"
)

// What dockarr last sent the apps, so it can tell when settings changed
// since: settings that only reach the apps by connecting them (folders,
// categories, the recycle bin, logins to other services) make no compose
// change, so applying doesn't notice them.
const (
	wiredKey = "wiring.fingerprint" // the settings the apps were last connected with
	qbitKey  = "qbit.fingerprint"   // qBittorrent's settings last sent to it
)

// Connect sends the current settings to the running apps: it connects them,
// as after an apply, and syncs qBittorrent. It restarts nothing.
func (s *Service) Connect(ctx context.Context, w io.Writer) error {
	return errors.Join(s.Wire(ctx, w), s.SyncQbit(ctx, w))
}

// Wired reports whether the Apps step is done, so the apps were connected
// once and self-heal may restore what wiring set.
func (s *Service) Wired(ctx context.Context) bool {
	v, _ := s.stored(ctx, doneKey("apps"))
	return v == "true"
}

// Unsent reports whether settings changed since dockarr last sent them to
// the apps. Before setup first connects them, it reports false; after, an
// install from before dockarr noted what it sent counts as changed.
func (s *Service) Unsent(ctx context.Context) (bool, error) {
	e, err := s.env(ctx)
	if err != nil {
		return false, err
	}
	setUp, err := s.stored(ctx, doneKey("apps"))
	if err != nil {
		return false, err
	}
	for key, now := range map[string]string{wiredKey: wiring.Fingerprint(s.stack.Catalog(), e.cfg), qbitKey: qbitFingerprint(e)} {
		last, err := s.stored(ctx, key)
		if err != nil {
			return false, err
		}
		if (last != "" || setUp == "true") && last != now {
			return true, nil
		}
	}
	return false, nil
}

// rewire connects the apps when settings they use changed, such as the
// domain Seerr's address is on. A failure is reported without failing the
// step: Stack still offers Connect apps.
func (s *Service) rewire(ctx context.Context, w io.Writer) {
	if unsent, err := s.Unsent(ctx); err != nil || !unsent {
		return
	}
	fmt.Fprintln(w, "Connecting the apps, so they use the new names")
	if err := s.Connect(ctx, w); err != nil {
		fmt.Fprintf(w, "Couldn't connect the apps: %v. Stack → Connect apps tries again.\n", err)
	}
}

// wire connects the apps and notes the settings it used.
func (s *Service) wire(ctx context.Context, w io.Writer, e *env) error {
	if err := s.wirer.Wire(ctx, w, s.folders(e)); err != nil {
		return err
	}
	s.note(ctx, w, wiredKey, wiring.Fingerprint(s.stack.Catalog(), e.cfg))
	return nil
}

func qbitFingerprint(e *env) string {
	return "max_active_downloads=" + e.service(qbit, "max_active_downloads")
}

// note saves what was sent. Failing to only means Stack may offer to
// connect the apps again, so it's reported but isn't an error.
func (s *Service) note(ctx context.Context, w io.Writer, key, value string) {
	if err := s.saveStored(ctx, key, value); err != nil {
		fmt.Fprintf(w, "Couldn't note the settings sent: %v\n", err)
	}
}

// ConfigChanges is how connecting the apps would change the config files
// dockarr writes for them (qbit_manage's config.yml), as diffs.
func (s *Service) ConfigChanges(ctx context.Context) ([]wiring.ConfigChange, error) {
	e, err := s.env(ctx)
	if err != nil {
		return nil, err
	}
	return s.wirer.ConfigChanges(ctx, s.folders(e))
}

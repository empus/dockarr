package setup

import (
	"context"
	"io"

	"github.com/empus/dockarr/internal/wiring"
)

// The Live TV step deploys Tunarr, Dispatcharr and MediaMTX (whichever are
// on), sets them up and adds their tuners to Plex.

// setupLiveTV deploys and configures the Live TV apps, then registers them
// in Plex.
func (s *Service) setupLiveTV(ctx context.Context, w io.Writer, e *env, _ Input) error {
	switch {
	case e.global("plex_token") == "" || e.global("plex_host") == "":
		return &InputError{"set up Plex first (the Plex step)"}
	case e.on("dispatcharr") && e.global("app_password") == "":
		return &InputError{"set the app login password first (the Apps step)"}
	}
	if err := s.ensureLAN(ctx, w, e); err != nil {
		return err
	}
	if err := s.deploy(ctx, w, e, wiring.LiveTV...); err != nil {
		return err
	}
	return s.wirer.SetupLiveTV(ctx, w, s.folders(e))
}

// registerLiveTV adds the tuners to Plex, or turns on their new channels.
func (s *Service) registerLiveTV(ctx context.Context, w io.Writer, e *env, _ Input) error {
	if err := s.ensureLAN(ctx, w, e); err != nil {
		return err
	}
	return s.wirer.RegisterLiveTV(ctx, w)
}

func (s *Service) checkLiveTV(ctx context.Context, _ io.Writer, e *env) []Check {
	var out []Check
	if e.global("plex_token") == "" || e.global("plex_host") == "" {
		out = append(out, Check{ID: "plex", Label: "Plex", Status: Fail, Detail: "set up Plex first (the Plex step)"})
	}
	for _, f := range s.wirer.CheckLiveTV(ctx, s.folders(e)) {
		out = append(out, Check{ID: f.ID, Label: f.Label, Status: f.Status, Detail: f.Detail, Fix: f.Fix})
	}
	return out
}

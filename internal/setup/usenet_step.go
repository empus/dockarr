package setup

import (
	"context"
	"io"
)

// deployUsenet deploys SABnzbd, gives it the Usenet server, folders and
// categories, and adds it to Sonarr and Radarr.
func (s *Service) deployUsenet(ctx context.Context, w io.Writer, e *env, _ Input) error {
	if e.service("sabnzbd", "server_host") == "" {
		return &InputError{"enter your Usenet server above"}
	}
	if err := s.deploy(ctx, w, e, "sabnzbd"); err != nil {
		return err
	}
	return s.wirer.Wire(ctx, w, s.folders(e))
}

func (s *Service) checkUsenet(ctx context.Context, _ io.Writer, e *env) []Check {
	f := s.wirer.CheckSab(ctx, s.folders(e))
	c := Check{ID: f.ID, Label: f.Label, Status: f.Status, Detail: f.Detail}
	if c.Status == Fail {
		c.Fix = "deploy"
	}
	return []Check{c}
}

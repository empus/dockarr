package setup

import (
	"context"
	"fmt"
	"io"
)

// setupRequests deploys Seerr and sets it up end to end: your Plex account
// as its admin, the Plex server and libraries, Sonarr and Radarr, and its
// public address when the tunnel publishes it.
func (s *Service) setupRequests(ctx context.Context, w io.Writer, e *env, _ Input) error {
	if e.global("plex_token") == "" || e.global("plex_host") == "" {
		return &InputError{"set up Plex first (the Plex step)"}
	}
	if err := s.deploy(ctx, w, e, "seerr"); err != nil {
		return err
	}
	return s.wirer.SetupSeerr(ctx, w, s.folders(e), s.seerrURL(e))
}

// seerrURL is the address Seerr's users reach it at: its name on the domain,
// or its port on this server.
func (s *Service) seerrURL(e *env) string {
	for _, r := range s.routes(e) {
		if r.ID == "seerr" {
			return "https://" + r.Host
		}
	}
	if ip := e.global("lan_ip"); ip != "" {
		return fmt.Sprintf("http://%s:%s", ip, e.service("seerr", "port_5055"))
	}
	return ""
}

func (s *Service) checkRequests(ctx context.Context, _ io.Writer, e *env) []Check {
	f := s.wirer.CheckSeerr(ctx, s.folders(e))
	c := Check{ID: f.ID, Label: f.Label, Status: f.Status, Detail: f.Detail, Fix: "connect"}
	if c.Status == OK {
		c.Fix = ""
		if u := s.seerrURL(e); u != "" {
			c.Detail += "\nYour users open " + u
		}
	}
	return []Check{c}
}

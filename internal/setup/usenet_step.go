package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// deployUsenet creates usenet/ on the scratch disk if it's missing, deploys
// SABnzbd, gives it the Usenet server, folders and categories, and adds it
// to Sonarr and Radarr.
func (s *Service) deployUsenet(ctx context.Context, w io.Writer, e *env, _ Input) error {
	if e.service(sab, "server_host") == "" {
		return &InputError{"enter your Usenet server above"}
	}
	if s.routed(e, sab) && !s.vpnUp(ctx) {
		return errors.New("connect the VPN first (Settings → VPN), or turn off Route through the VPN in SABnzbd's settings")
	}
	if err := s.prepareFolder(ctx, w, e, "usenet"); err != nil {
		return fmt.Errorf("SABnzbd's folder on the scratch disk: %w", err)
	}
	if err := s.deploy(ctx, w, e, sab); err != nil {
		return err
	}
	return s.wire(ctx, w, e)
}

func (s *Service) checkUsenet(ctx context.Context, _ io.Writer, e *env) []Check {
	f := s.wirer.CheckSab(ctx, s.folders(e))
	c := Check{ID: f.ID, Label: f.Label, Status: f.Status, Detail: f.Detail}
	if c.Status == Fail {
		c.Fix = "deploy"
	}
	vpn := Check{ID: "sabnzbd.vpn", Label: "All its traffic goes through the VPN", Status: Skip}
	if st, _, err := s.containerState(ctx, sab); err == nil && st == "running" {
		vpn = s.onVPN(ctx, e, sab)
		vpn.ID = "sabnzbd.vpn" // shown with SABnzbd's own check on its page
	}
	return []Check{c, vpn}
}

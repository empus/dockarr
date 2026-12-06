package setup

import (
	"context"
	"io"
	"strings"
)

// checkServices checks the choice of services: the rest of the wizard sets
// up only what's turned on. The choice itself is made with the switches on
// the step (the Stack page's settings).
func (s *Service) checkServices(_ context.Context, _ io.Writer, e *env) []Check {
	on := func(id string) bool { sc := e.cfg.Services[id]; return sc != nil && sc.Enabled }
	var names []string
	for _, mf := range s.stack.Catalog().Services {
		if on(mf.ID) {
			names = append(names, mf.Name)
		}
	}
	chosen := Check{ID: "chosen", Label: "Services chosen", Status: OK, Detail: strings.Join(names, ", ")}
	library := Check{ID: "library", Label: "A library app", Status: OK, Detail: "Sonarr for TV, Radarr for movies"}
	switch {
	case !on("sonarr") && !on("radarr"):
		library.Status, library.Detail = Fail, "turn on Sonarr (TV), Radarr (movies) or both"
	case !on("sonarr"):
		library.Detail = "Radarr for movies; TV is off"
	case !on("radarr"):
		library.Detail = "Sonarr for TV; movies are off"
	}
	client := Check{ID: "client", Label: "A download client", Status: OK}
	switch {
	case on("qbittorrent") && on("sabnzbd"):
		client.Detail = "qBittorrent for torrents, SABnzbd for Usenet"
	case on("qbittorrent"):
		client.Detail = "qBittorrent for torrents"
	case on("sabnzbd"):
		client.Detail = "SABnzbd for Usenet"
	default:
		client.Status, client.Detail = Fail, "turn on qBittorrent (torrents), SABnzbd (Usenet) or both"
	}
	if len(names) == 0 {
		chosen.Status, chosen.Detail = Fail, "nothing is turned on"
	}
	return []Check{chosen, library, client}
}

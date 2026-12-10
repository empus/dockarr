package wiring

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/stack"
)

// unwired are shared settings Wire doesn't send to the apps.
var unwired = []string{"tz", "cloudflare_api_token", "lan_ip", "dockarr_subdomain", "plex_subdomain",
	"scratch_dir", "media_storage", "scratch_pause_pct", "scratch_resume_pct", "notify_repairs",
	"backup_daily", "backup_hour", "backup_keep", "backup_share", "backup_share_dir", "backup_encrypt", "backup_passphrase"}

// Fingerprint identifies the settings Wire sends to the apps: the shared
// ones it uses, and whether each app it connects (or connects them to) is
// on, with its settings. It changes when any of them does.
func Fingerprint(cat *catalog.Catalog, cfg *stack.Config) string {
	h := sha256.New()
	for _, k := range slices.Sorted(maps.Keys(cfg.Global)) {
		if !slices.Contains(unwired, k) {
			fmt.Fprintf(h, "%s=%s\n", k, cfg.Global[k])
		}
	}
	for _, id := range append(slices.Clone(wireOrder), "qbittorrent", "flaresolverr", "plex", "tunarr", "dispatcharr", "mediamtx") {
		sc := cfg.Services[id]
		// Live TV apps count only while on, so they don't change an existing
		// install's fingerprint.
		if sc == nil || (!sc.Enabled && slices.Contains(LiveTV, id)) {
			continue
		}
		fmt.Fprintf(h, "%s on=%v\n", id, sc.Enabled)
		// Not sent to the apps: the container's name and a port used only
		// without the VPN.
		skip := []string{catalog.ContainerNameKey}
		if mf, ok := cat.Get(id); ok {
			for _, p := range mf.Ports {
				if p.WithoutVPN {
					skip = append(skip, catalog.PortKey(p))
				}
			}
		}
		for _, k := range slices.Sorted(maps.Keys(sc.Values)) {
			if slices.Contains(skip, k) {
				continue
			}
			fmt.Fprintf(h, "%s.%s=%s\n", id, k, sc.Values[k])
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

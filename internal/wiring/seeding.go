package wiring

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// A seeding preset: how long Sonarr's and Radarr's torrents seed. Private
// torrents always seed at least 14 days, whatever their ratio, which meets
// the hit-and-run rules of most private trackers. At the limit qBittorrent
// stops the torrent; it stays in qBittorrent with its files.
type seedPreset struct {
	label                   string
	privateRatio            string
	privateDays, publicDays int
	publicRatio             string
}

var seedPresets = map[string]seedPreset{
	"balanced": {"balanced seeding limits", "2.0", 30, 7, "1.0"},
	"light":    {"light seeding limits", "1.0", 14, 2, "1.0"},
}

// privateMinDays is how long private torrents seed at least.
const privateMinDays = 14

// seedingLimits is qbit_manage's share_limits section for a preset, limited
// to the given categories, or "" to set no limits.
func seedingLimits(preset string, cats []string) string {
	p, ok := seedPresets[preset]
	if !ok {
		return ""
	}
	q := make([]string, len(cats))
	for i, c := range cats {
		q[i] = strconv.Quote(c)
	}
	in := "[" + strings.Join(q, ", ") + "]"
	return fmt.Sprintf(`share_limits:
  private:
    priority: 1
    include_all_tags: [private]
    categories: %s
    min_seeding_time: %dd
    max_ratio: %s
    max_seeding_time: %dd
    share_limit_action: Stop
    cleanup: false
    add_group_to_tag: false
  public:
    priority: 2
    exclude_any_tags: [private]
    categories: %s
    max_ratio: %s
    max_seeding_time: %dd
    share_limit_action: Stop
    cleanup: false
    add_group_to_tag: false
`, in, privateMinDays, p.privateRatio, p.privateDays, in, p.publicRatio, p.publicDays)
}

// seedingSummary describes a preset for the wiring's output.
func seedingSummary(preset string) string {
	if p, ok := seedPresets[preset]; ok {
		return p.label
	}
	return "tagging only, no seeding limits"
}

// stallRule is the Cleanuparr rule dockarr adds and turns on or off.
const stallRule = "Stalled (dockarr)"

// wireStalled turns Cleanuparr's queue cleaner and dockarr's stall rule on
// when replace_stalled is on: a download with no progress for 12 rounds (an
// hour) is removed through Sonarr or Radarr, which blocklist the release and
// search for another. Private torrents stay in qBittorrent, so they still
// count as seeding. When it's off, only dockarr's rule is turned off; other
// rules and the cleaner itself are left as they are.
func wireStalled(ctx context.Context, out io.Writer, a api, on bool) error {
	var rules []map[string]any
	if err := a.get(ctx, "/queue-rules/stall", &rules); err != nil {
		return fmt.Errorf("read the stall rules: %w", err)
	}
	var mine map[string]any
	for _, r := range rules {
		if r["name"] == stallRule {
			mine = r
		}
	}
	if !on {
		if mine == nil || mine["enabled"] != true {
			return nil
		}
		fmt.Fprintln(out, "  turning off Cleanuparr's stalled-download rule")
		mine["enabled"] = false
		return a.send(ctx, http.MethodPut, fmt.Sprintf("/queue-rules/stall/%v", mine["id"]), mine)
	}
	var qc map[string]any
	if err := a.get(ctx, "/configuration/queue_cleaner", &qc); err != nil {
		return fmt.Errorf("read the queue cleaner: %w", err)
	}
	if qc["enabled"] != true {
		fmt.Fprintln(out, "  turning on Cleanuparr's queue cleaner")
		qc["enabled"] = true
		if err := a.send(ctx, http.MethodPut, "/configuration/queue_cleaner", qc); err != nil {
			return fmt.Errorf("turn on the queue cleaner: %w", err)
		}
	}
	switch {
	case mine == nil:
		fmt.Fprintln(out, "  adding Cleanuparr's stalled-download rule")
		return a.send(ctx, http.MethodPost, "/queue-rules/stall", map[string]any{
			"name": stallRule, "enabled": true, "maxStrikes": 12, "privacyType": "Both", "contentType": "All",
			"minCompletionPercentage": 0, "maxCompletionPercentage": 100, "resetStrikesOnProgress": true,
			"minimumProgress": nil, "deletePrivateTorrentsFromClient": false, "changeCategory": false,
		})
	case mine["enabled"] != true:
		fmt.Fprintln(out, "  turning on Cleanuparr's stalled-download rule")
		mine["enabled"] = true
		return a.send(ctx, http.MethodPut, fmt.Sprintf("/queue-rules/stall/%v", mine["id"]), mine)
	}
	return nil
}

package nas

import (
	"fmt"
	"strings"
)

// Limits are when a reading becomes a problem.
type Limits struct {
	WarnPct, FullPct int    // how full a pool may get
	DiskTemp         int    // °C; 0 turns the check off
	Forward          string // the NAS's own alerts to pass on: "off", "critical" or "warning"
}

// Problem is something wrong with one part of the NAS. Subject names the
// part ("NAS pool 1", "NAS disk 2"); Message stays the same while the
// problem does, so it's sent once.
type Problem struct {
	Subject, Message string
}

// AlertsSubject is where the NAS's own alerts are sent.
const AlertsSubject = "NAS alerts"

// Problems lists what's wrong in a reading, one per subject except the
// NAS's own alerts, each sent on its own.
func Problems(s Reading, l Limits) []Problem {
	var out []Problem
	for _, p := range s.Pools {
		var why []string
		switch p.State {
		case Failed:
			why = append(why, p.Status+": the pool's data is at risk. Check it in the NAS's own app.")
		case Degraded:
			why = append(why, p.Status+": the pool is working without full redundancy until this finishes, so another disk failure would lose data.")
		}
		if pct := float64(p.Used) * 100 / float64(max(p.Total, 1)); p.Total > 0 && l.FullPct > 0 && pct >= float64(l.FullPct) {
			why = append(why, fmt.Sprintf("Over %d%% full.", l.FullPct))
		} else if p.Total > 0 && l.WarnPct > 0 && pct >= float64(l.WarnPct) {
			why = append(why, fmt.Sprintf("Over %d%% full.", l.WarnPct))
		}
		if p.LastScrub != "" {
			why = append(why, upper(p.LastScrub)+".")
		}
		if len(why) > 0 {
			out = append(out, Problem{"NAS " + strings.ToLower(p.Name[:1]) + p.Name[1:], strings.Join(why, " ")})
		}
	}
	for _, d := range s.Disks {
		var why []string
		if !d.OK {
			why = append(why, "Its state is "+strings.ToLower(d.Status)+".")
		}
		if d.Health != nil && *d.Health < 5 {
			why = append(why, fmt.Sprintf("The NAS rates its health %d of 5.", *d.Health))
		}
		if d.BadSectors != nil && *d.BadSectors > 0 {
			why = append(why, fmt.Sprintf("%d bad sectors.", *d.BadSectors))
		}
		if d.Uncorrectable != nil && *d.Uncorrectable > 0 {
			why = append(why, fmt.Sprintf("%d uncorrectable sectors.", *d.Uncorrectable))
		}
		if len(d.Risks) > 0 {
			why = append(why, "At risk: "+strings.Join(d.Risks, ", ")+".")
		}
		if d.Temp != nil && l.DiskTemp > 0 && *d.Temp > l.DiskTemp {
			why = append(why, fmt.Sprintf("Hotter than %d °C.", l.DiskTemp))
		}
		if len(why) > 0 {
			out = append(out, Problem{"NAS disk " + d.Slot, strings.Join(why, " ")})
		}
	}
	for _, a := range s.Alerts {
		if l.Forward == "warning" && a.Level != "info" || l.Forward == "critical" && a.Level == "critical" {
			out = append(out, Problem{AlertsSubject, a.Message})
		}
	}
	return out
}

func upper(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// TrackerLimit is a seeding limit for one tracker's torrents that wins over
// the seeding preset. A TypeTrackerLimits value is a JSON list of them.
type TrackerLimit struct {
	// Tracker is a keyword of the tracker's address, matched the way
	// qbit_manage matches its tracker section: the announce URL contains
	// it. "|" separates alternatives, e.g. "torrentleech.org|tleechreload".
	Tracker string `json:"tracker"`
	// MinDays is how long its torrents seed at least, whatever their ratio.
	MinDays int `json:"minDays,omitempty"`
	// Ratio stops a torrent at this ratio (after MinDays); nil for none.
	Ratio *float64 `json:"ratio,omitempty"`
	// MaxDays stops a torrent after this many days of seeding; nil for none.
	MaxDays *int `json:"maxDays,omitempty"`
}

// Keywords are the tracker's alternatives; the first names its tag.
func (l TrackerLimit) Keywords() []string { return strings.Split(l.Tracker, "|") }

var trackerKeyword = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,98}[a-z0-9])?$`)

// maxTrackerLimits caps how many overrides one setting holds.
const maxTrackerLimits = 50

// ParseTrackerLimits reads and checks a TypeTrackerLimits value. Days run
// up to a year, qbit_manage's longest seeding time.
func ParseTrackerLimits(v string) ([]TrackerLimit, error) {
	if v == "" {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(v)))
	dec.DisallowUnknownFields()
	var list []TrackerLimit
	if err := dec.Decode(&list); err != nil {
		return nil, errors.New("must be a list of tracker limits")
	}
	if len(list) > maxTrackerLimits {
		return nil, fmt.Errorf("at most %d trackers", maxTrackerLimits)
	}
	seen := map[string]bool{}
	for _, l := range list {
		for _, k := range l.Keywords() {
			switch {
			case !trackerKeyword.MatchString(k):
				return nil, fmt.Errorf("tracker %q: use part of its address, like tracker.example.org, in lower case", k)
			case k == "other":
				return nil, errors.New(`tracker "other" is qbit_manage's name for every other tracker`)
			case seen[k]:
				return nil, fmt.Errorf("tracker %q is listed twice", k)
			}
			seen[k] = true
		}
		switch {
		case l.MinDays < 0 || l.MinDays > 365:
			return nil, fmt.Errorf("%s: minimum seeding time must be 0 to 365 days", l.Tracker)
		case l.Ratio != nil && (*l.Ratio < 0.1 || *l.Ratio > 100):
			return nil, fmt.Errorf("%s: ratio must be 0.1 to 100", l.Tracker)
		case l.MaxDays != nil && (*l.MaxDays < 1 || *l.MaxDays > 365):
			return nil, fmt.Errorf("%s: maximum seeding time must be 1 to 365 days", l.Tracker)
		case l.MaxDays != nil && *l.MaxDays < l.MinDays:
			return nil, fmt.Errorf("%s: maximum seeding time is shorter than the minimum", l.Tracker)
		}
	}
	return list, nil
}

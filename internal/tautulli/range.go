package tautulli

import (
	"fmt"
	"time"
	_ "time/tzdata" // the browser's time zone, even where the system has no zoneinfo
)

const day = "2006-01-02"

// Range is a span of whole days in the viewer's time zone. A zero From
// means all time.
type Range struct {
	From, To time.Time // midnight of the first and last days
	Loc      *time.Location
}

// ParseRange reads a range: start..end dates ("YYYY-MM-DD", end defaulting
// to today), else the last days days including today, else (days 0) all
// time. tz is an IANA zone such as Europe/London; empty means UTC.
func ParseRange(days int, start, end, tz string, now time.Time) (Range, error) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return Range{}, fmt.Errorf("unknown time zone %q", tz)
	}
	now = now.In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	r := Range{To: today, Loc: loc}
	switch {
	case start != "":
		if r.From, err = time.ParseInLocation(day, start, loc); err != nil {
			return Range{}, fmt.Errorf("start: use YYYY-MM-DD")
		}
		if end != "" {
			if r.To, err = time.ParseInLocation(day, end, loc); err != nil {
				return Range{}, fmt.Errorf("end: use YYYY-MM-DD")
			}
		}
		if r.To.Before(r.From) {
			return Range{}, fmt.Errorf("the start is after the end")
		}
	case days > 0:
		r.From = today.AddDate(0, 0, 1-days)
	}
	return r, nil
}

// All reports whether the range is all time.
func (r Range) All() bool { return r.From.IsZero() }

// Contains reports whether a Unix time falls in the range.
func (r Range) Contains(unix int64) bool {
	return (r.All() || unix >= r.From.Unix()) && unix < r.To.AddDate(0, 0, 1).Unix()
}

// Dates are the range's first and last days as YYYY-MM-DD ("" for all
// time's start).
func (r Range) Dates() (from, to string) {
	if !r.All() {
		from = r.From.Format(day)
	}
	return from, r.To.Format(day)
}

// bounds are Tautulli's after/before dates for the range. Tautulli reads
// them in its own time zone, so wide is a day either side, for history
// that's filtered exactly afterwards. A range ending today always gets the
// extra day at the end: there are no plays after now to let in, and none
// of today's are lost to a time zone ahead of the viewer's.
func (r Range) bounds(wide bool) (after, before string) {
	pad := 0
	if wide {
		pad = 1
	}
	if !r.All() {
		after = r.From.AddDate(0, 0, -pad).Format(day)
	}
	end := 1 + pad // Tautulli's "before" is up to midnight starting that day
	if !wide && !r.To.Before(time.Now().In(r.Loc).AddDate(0, 0, -1)) {
		end++
	}
	return after, r.To.AddDate(0, 0, end).Format(day)
}

package irctext

import (
	"fmt"
	"time"
)

// Size is a byte count in decimal units, as the UI and NAS boxes show it:
// 842 MB, 8.4 GB, 123 GB.
func Size(n int64) string {
	units := []string{"B", "kB", "MB", "GB", "TB", "PB"}
	f, i := float64(n), 0
	for f >= 1000 && i < len(units)-1 {
		f /= 1000
		i++
	}
	if i == 0 || f >= 100 {
		return fmt.Sprintf("%.0f %s", f, units[i])
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

// Rate is bytes per second: 18.4 MB/s, or 512 kB/s.
func Rate(n int64) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.1f MB/s", float64(n)/1e6)
	}
	return fmt.Sprintf("%d kB/s", n/1000)
}

// Duration is a span such as 42m, 3h 12m or 2d 4h.
func Duration(d time.Duration) string {
	m := int((d + 30*time.Second) / time.Minute)
	if m < 1 {
		if d > 0 {
			return "<1m"
		}
		return "0m"
	}
	days, h := m/1440, m%1440/60
	switch {
	case days > 0 && h > 0:
		return fmt.Sprintf("%dd %dh", days, h)
	case days > 0:
		return fmt.Sprintf("%dd", days)
	case h > 0 && m%60 > 0:
		return fmt.Sprintf("%dh %dm", h, m%60)
	case h > 0:
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dm", m)
}

// Ago is how long before now t was: just now, 12m ago, 3h ago.
func Ago(t, now time.Time) string {
	if d := now.Sub(t); d >= time.Minute {
		return Duration(d) + " ago"
	}
	return "just now"
}

// Pct is a percentage: 7.5% below ten, 71% above.
func Pct(f float64) string {
	if f < 10 {
		return fmt.Sprintf("%.1f%%", f)
	}
	return fmt.Sprintf("%.0f%%", f)
}

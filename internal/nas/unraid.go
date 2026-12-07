package nas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// unraid reads Unraid (7.2 and later, or earlier with the Unraid Connect
// plugin) through its GraphQL API at /graphql, with an API key that has the
// Viewer role. The array is the core reading; the system, the parity check
// and the notifications are separate queries, so a field an older release
// lacks only leaves that part out.
type unraid struct {
	c   *client
	key string
}

const (
	unraidArray = `query { array { state
  capacity { kilobytes { total used free } }
  parities { name device size status temp numErrors }
  disks { name device size status temp numErrors }
  caches { name device size status temp numErrors } } }`
	unraidInfo   = `query { info { os { hostname uptime } versions { core { unraid } } } }`
	unraidParity = `query { array { parityCheckStatus { status progress running errors } } }`
	unraidNotes  = `query { notifications { list(filter: {type: UNREAD, offset: 0, limit: 50}) { title subject description importance timestamp } } }`
)

// urStatus names Unraid's disk states.
var urStatus = map[string]string{
	"DISK_OK": "Optimal", "DISK_DSBL": "Disabled", "DISK_NP_DSBL": "Missing and disabled", "DISK_INVALID": "Invalid",
	"DISK_WRONG": "Wrong disk", "DISK_NEW": "New", "DISK_NP_MISSING": "Missing", "DISK_DSBL_NEW": "Disabled, new",
}

// number reads a GraphQL number that may come as a string (Unraid's Long).
type number int64

func (n *number) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "null" || s == "" {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	*n = number(v)
	return err
}

type urDisk struct {
	Name      string  `json:"name"`
	Device    string  `json:"device"`
	Size      number  `json:"size"` // KiB
	Status    string  `json:"status"`
	Temp      *number `json:"temp"`
	NumErrors number  `json:"numErrors"`
}

type urArray struct {
	Array struct {
		State    string `json:"state"`
		Capacity struct {
			Kilobytes struct {
				Total, Used number
			} `json:"kilobytes"`
		} `json:"capacity"`
		Parities []urDisk `json:"parities"`
		Disks    []urDisk `json:"disks"`
		Caches   []urDisk `json:"caches"`
	} `json:"array"`
}

type urInfo struct {
	Info struct {
		OS struct {
			Hostname string `json:"hostname"`
			Uptime   string `json:"uptime"` // when it started
		} `json:"os"`
		Versions struct {
			Core struct {
				Unraid string `json:"unraid"`
			} `json:"core"`
		} `json:"versions"`
	} `json:"info"`
}

type urParity struct {
	Array struct {
		ParityCheckStatus *struct {
			Status   string  `json:"status"`
			Progress *number `json:"progress"`
			Running  bool    `json:"running"`
			Errors   *number `json:"errors"`
		} `json:"parityCheckStatus"`
	} `json:"array"`
}

type urNotes struct {
	Notifications struct {
		List []struct {
			Title       string `json:"title"`
			Subject     string `json:"subject"`
			Description string `json:"description"`
			Importance  string `json:"importance"`
			Timestamp   string `json:"timestamp"`
		} `json:"list"`
	} `json:"notifications"`
}

func (u *unraid) query(ctx context.Context, q string, out any) error {
	var resp struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message    string `json:"message"`
			Extensions struct {
				Code string `json:"code"`
			} `json:"extensions"`
		} `json:"errors"`
	}
	if err := u.c.postJSON(ctx, "/graphql", http.Header{"X-Api-Key": {u.key}}, map[string]string{"query": q}, &resp); err != nil {
		return err
	}
	if len(resp.Errors) > 0 {
		e := resp.Errors[0]
		if e.Extensions.Code == "UNAUTHENTICATED" || e.Extensions.Code == "FORBIDDEN" || strings.Contains(strings.ToLower(e.Message), "unauthorized") {
			return ErrAuth
		}
		return errors.New("the NAS's API refused the query: " + e.Message)
	}
	if err := json.Unmarshal(resp.Data, out); err != nil {
		return fmt.Errorf("the NAS sent an unexpected answer: %w", err)
	}
	return nil
}

func (u *unraid) Read(ctx context.Context) (Reading, error) {
	var a urArray
	if err := u.query(ctx, unraidArray, &a); err != nil {
		return Reading{}, err
	}
	// The rest is optional: an older release without a field leaves it out.
	var info urInfo
	var parity urParity
	var notes urNotes
	_ = u.query(ctx, unraidInfo, &info)
	_ = u.query(ctx, unraidParity, &parity)
	notesErr := u.query(ctx, unraidNotes, &notes)

	r := Reading{Pools: []Pool{}, Disks: []Disk{}, Alerts: []Alert{}, AlertsSupported: notesErr == nil}
	r.System = System{Name: info.Info.OS.Hostname, Model: "Unraid", Version: strings.TrimSpace("Unraid " + info.Info.Versions.Core.Unraid)}
	if t, err := time.Parse(time.RFC3339, info.Info.OS.Uptime); err == nil {
		r.System.Started = &t
	}

	arr := a.Array
	pool := Pool{Name: "Array", Total: int64(arr.Capacity.Kilobytes.Total) * 1024, Used: int64(arr.Capacity.Kilobytes.Used) * 1024}
	add := func(ds []urDisk, poolName string) (bad int) {
		for _, d := range ds {
			if d.Status == "DISK_NP" {
				continue // an empty slot
			}
			disk := Disk{Slot: d.Name, Model: d.Device, Pool: poolName, Size: int64(d.Size) * 1024,
				OK: d.Status == "DISK_OK", Status: urStatus[d.Status], Risks: []string{}}
			if disk.Status == "" {
				disk.Status = words(strings.ToLower(strings.TrimPrefix(d.Status, "DISK_")))
			}
			if d.Temp != nil && *d.Temp > 0 { // spun-down disks report none
				t := int(*d.Temp)
				disk.Temp = &t
			}
			if d.NumErrors > 0 {
				disk.Risks = append(disk.Risks, fmt.Sprintf("%d read errors", d.NumErrors))
			}
			if !disk.OK {
				bad++
			}
			r.Disks = append(r.Disks, disk)
		}
		return bad
	}
	bad := add(arr.Parities, "Array") + add(arr.Disks, "Array")
	add(arr.Caches, "Cache")
	switch {
	case arr.State != "STARTED":
		pool.State, pool.Status = Failed, "Array "+strings.ToLower(words(strings.ToLower(arr.State)))
	case bad > 0:
		pool.State, pool.Status = Degraded, fmt.Sprintf("%d disk%s disabled or missing, emulated from parity", bad, map[bool]string{true: "s"}[bad > 1])
	default:
		pool.State, pool.Status = Healthy, "Healthy"
	}
	if pc := parity.Array.ParityCheckStatus; pc != nil {
		if pc.Running {
			if pool.State == Healthy {
				pool.State = Busy
			}
			pool.Status = "Parity check"
			if pc.Progress != nil {
				p := int(*pc.Progress)
				pool.Progress = &p
			}
		} else if pc.Errors != nil && *pc.Errors > 0 {
			pool.LastScrub = fmt.Sprintf("the last parity check found %d errors", *pc.Errors)
		}
	}
	r.Pools = append(r.Pools, pool)

	for _, n := range notes.Notifications.List {
		level := map[string]string{"ALERT": "critical", "WARNING": "warning"}[n.Importance]
		if level == "" {
			level = "info"
		}
		msg := strings.TrimSpace(n.Subject + ": " + n.Description)
		if n.Description == "" {
			msg = n.Subject
		}
		if msg == "" {
			msg = n.Title
		}
		t, _ := time.Parse(time.RFC3339, n.Timestamp)
		r.Alerts = append(r.Alerts, Alert{Level: level, Message: msg, Time: t})
	}
	return r, nil
}

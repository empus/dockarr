package nas

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// unifi reads a UniFi UNAS through UniFi Drive's local API, with an API key
// from UniFi OS (Settings → Control Plane → Integrations). Ubiquiti doesn't
// publish this API; it's the one Drive's web UI uses. An API key reads the
// storage, the system and the network, but not the shares or notifications.
type unifi struct {
	c   *client
	key string
}

type unasStorage struct {
	Pools []struct {
		Number            int    `json:"number"`
		ID                string `json:"id"`
		PreferLevel       string `json:"preferLevel"`
		Status            string `json:"status"`
		Capacity          int64  `json:"capacity"`
		Usage             int64  `json:"usage"`
		ActiveRaidGroupID string `json:"activeRaidGroupId"`
		RaidGroups        []struct {
			ID           string `json:"id"`
			CurrentLevel string `json:"currentLevel"`
			IsSSDCache   bool   `json:"isSSDCache"`
			Progress     int    `json:"progress"`
		} `json:"raidGroups"`
		DataScrubbing struct {
			Status   string `json:"status"`
			Progress *int   `json:"progress"`
			Schedule struct {
				Enabled bool `json:"enabled"`
			} `json:"schedule"`
			LastTaskRun *struct {
				Status string `json:"status"`
			} `json:"lastTaskRun"`
		} `json:"dataScrubbing"`
	} `json:"pools"`
	Disks []struct {
		SlotID                   string            `json:"slotId"`
		PoolID                   string            `json:"poolId"`
		Model                    string            `json:"model"`
		Size                     int64             `json:"size"`
		State                    string            `json:"state"`
		Temperature              *int              `json:"temperature"`
		PowerOnHours             *int              `json:"powerOnHours"`
		BadSectorCount           *int64            `json:"badSectorCount"`
		UncorrectableSectorCount *int64            `json:"uncorrectableSectorCount"`
		HealthScore              *int              `json:"healthScore"`
		RiskReasons              []json.RawMessage `json:"riskReasons"`
	} `json:"disks"`
}

type unasDevice struct {
	Name            string `json:"name"`
	Model           string `json:"model"`
	Version         string `json:"version"`
	FirmwareVersion string `json:"firmwareVersion"`
	StartupTime     string `json:"startupTime"`
	CPU             struct {
		CurrentLoad *float64 `json:"currentload"`
		Temperature *float64 `json:"temperature"`
	} `json:"cpu"`
	Memory struct {
		Total     *int64 `json:"total"`
		Available *int64 `json:"available"`
	} `json:"memory"`
}

type unasNetwork struct {
	ReceiveKBPS  *float64 `json:"receiveKBPS"`
	TransmitKBPS *float64 `json:"transmitKBPS"`
}

func (u *unifi) Read(ctx context.Context) (Reading, error) {
	h := http.Header{"X-Api-Key": {u.key}}
	var st unasStorage
	if err := u.c.getJSON(ctx, "/proxy/drive/api/v2/storage", h, &st); err != nil {
		return Reading{}, err
	}
	var dev unasDevice
	if err := u.c.getJSON(ctx, "/proxy/drive/api/v2/systems/device-info", h, &dev); err != nil {
		return Reading{}, err
	}
	var net unasNetwork
	_ = u.c.getJSON(ctx, "/proxy/drive/api/v2/systems/network-io", h, &net) // optional

	snap := Reading{System: unasSystem(dev, net), Pools: []Pool{}, Disks: []Disk{}, Alerts: []Alert{}}
	names := map[string]string{}
	for _, p := range st.Pools {
		pool := unasPool(p.Status)
		pool.Name = fmt.Sprintf("Pool %d", p.Number)
		names[p.ID] = pool.Name
		pool.Level = strings.ToUpper(p.PreferLevel)
		pool.Total, pool.Used = p.Capacity, p.Usage
		for _, g := range p.RaidGroups {
			if g.ID == p.ActiveRaidGroupID {
				pool.Level = strings.ToUpper(g.CurrentLevel)
				if pool.State != Healthy && g.Progress > 0 {
					pool.Progress = &g.Progress
				}
			}
		}
		if s := p.DataScrubbing; s.Status == "inProgress" || s.Status == "paused" {
			if pool.State == Healthy {
				pool.State, pool.Status = Busy, "Scrubbing"
				if s.Status == "paused" {
					pool.Status = "Scrub paused"
				}
			}
			if s.Progress != nil {
				pool.Progress = s.Progress
			}
		}
		scheduled := p.DataScrubbing.Schedule.Enabled
		pool.ScrubScheduled = &scheduled
		if r := p.DataScrubbing.LastTaskRun; r != nil && (r.Status == "critical" || r.Status == "repaired") {
			pool.LastScrub = "the last scrub " + map[string]string{"critical": "found errors it couldn't repair", "repaired": "repaired errors"}[r.Status]
		}
		snap.Pools = append(snap.Pools, pool)
	}
	for _, d := range st.Disks {
		disk := Disk{
			Slot: d.SlotID, Model: d.Model, Pool: names[d.PoolID], Size: d.Size,
			OK: d.State == "optimal", Status: words(d.State), Temp: d.Temperature, PowerOnHours: d.PowerOnHours,
			BadSectors: d.BadSectorCount, Uncorrectable: d.UncorrectableSectorCount, Health: d.HealthScore, Risks: []string{},
		}
		for _, r := range d.RiskReasons {
			disk.Risks = append(disk.Risks, rawText(r))
		}
		snap.Disks = append(snap.Disks, disk)
	}
	return snap, nil
}

func unasSystem(d unasDevice, n unasNetwork) System {
	s := System{Name: d.Name, Model: unasModels[d.Model], CPUTemp: d.CPU.Temperature}
	if s.Model == "" {
		s.Model = d.Model
	}
	s.Version = strings.TrimSpace("UniFi OS " + d.FirmwareVersion + " · Drive " + d.Version)
	if l := d.CPU.CurrentLoad; l != nil {
		pct := *l * 100
		s.CPUPct = &pct
	}
	if t, a := d.Memory.Total, d.Memory.Available; t != nil && a != nil {
		total, used := *t*1024, (*t-*a)*1024 // KiB
		s.MemTotal, s.MemUsed = &total, &used
	}
	if n.ReceiveKBPS != nil && n.TransmitKBPS != nil {
		rx, tx := *n.ReceiveKBPS*1000, *n.TransmitKBPS*1000
		s.NetRx, s.NetTx = &rx, &tx
	}
	if t, err := time.Parse(time.RFC3339, d.StartupTime); err == nil {
		s.Started = &t
	}
	return s
}

// unasModels names the models whose codes are known.
var unasModels = map[string]string{"UNAS2B": "UNAS 2"}

// unasPool turns a pool's status into a state. Operations that restore
// redundancy count as degraded: until they finish, a disk failure loses data.
func unasPool(status string) Pool {
	p := Pool{Status: words(status)}
	switch status {
	case "fullyOperational":
		p.State, p.Status = Healthy, "Healthy"
	case "syncing", "expanding", "scrubbing", "scrubbingPaused":
		p.State = Busy
	case "replacing", "repairing", "degraded":
		p.State = Degraded
	default:
		p.State = Failed
	}
	return p
}

// words turns a status like "fullyOperational" or "at_risk" into "Fully operational".
func words(s string) string {
	var b strings.Builder
	for i, r := range s {
		switch {
		case r == '_' || r == '-':
			b.WriteRune(' ')
		case i > 0 && r >= 'A' && r <= 'Z':
			b.WriteRune(' ')
			b.WriteRune(r + 'a' - 'A')
		default:
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		return "Unknown"
	}
	return strings.ToUpper(out[:1]) + out[1:]
}

// rawText is a risk reason as text: a string as it is, anything else as JSON.
func rawText(r json.RawMessage) string {
	if s, err := strconv.Unquote(string(r)); err == nil {
		return words(s)
	}
	return string(r)
}

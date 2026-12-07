package nas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// truenas reads TrueNAS (25.04 and later) through its JSON-RPC 2.0 API over
// a WebSocket at /api/current, with an API key. Each reading opens one
// connection, signs in once and closes it, well inside TrueNAS's limit of 20
// sign-ins a minute. TrueNAS revokes a key sent without TLS, so only https
// addresses are allowed.
type truenas struct {
	c        *client
	username string
	key      string
}

type tnPool struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	Healthy   bool   `json:"healthy"`
	Size      int64  `json:"size"`
	Allocated int64  `json:"allocated"`
	Scan      *struct {
		Function   string   `json:"function"`
		State      string   `json:"state"`
		Percentage *float64 `json:"percentage"`
		Errors     int      `json:"errors"`
	} `json:"scan"`
	Topology struct {
		Data []tnVdev `json:"data"`
	} `json:"topology"`
}

type tnVdev struct {
	Type     string   `json:"type"`
	Disk     string   `json:"disk"`
	Status   string   `json:"status"`
	Children []tnVdev `json:"children"`
	Stats    struct {
		ReadErrors     int64 `json:"read_errors"`
		WriteErrors    int64 `json:"write_errors"`
		ChecksumErrors int64 `json:"checksum_errors"`
	} `json:"stats"`
}

type tnDisk struct {
	Name  string `json:"name"`
	Model string `json:"model"`
	Size  int64  `json:"size"`
}

type tnAlert struct {
	Level     string `json:"level"`
	Formatted string `json:"formatted"`
	Dismissed bool   `json:"dismissed"`
	Datetime  struct {
		Date int64 `json:"$date"`
	} `json:"datetime"`
}

type tnInfo struct {
	Version  string  `json:"version"`
	Hostname string  `json:"hostname"`
	Model    string  `json:"model"`
	Physmem  *int64  `json:"physmem"`
	Uptime   float64 `json:"uptime_seconds"`
}

func (t *truenas) Read(ctx context.Context) (Reading, error) {
	u := *t.c.base
	u.Scheme, u.Path = "wss", "/api/current"
	conn, resp, err := websocket.Dial(ctx, u.String(), &websocket.DialOptions{HTTPClient: t.c.http})
	if err != nil {
		if resp != nil && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) {
			return Reading{}, ErrAuth
		}
		if resp != nil {
			return Reading{}, fmt.Errorf("the NAS refused the connection to its API (HTTP %d); it needs TrueNAS 25.04 or later", resp.StatusCode)
		}
		return Reading{}, reachErr(err)
	}
	conn.SetReadLimit(maxBody)
	defer conn.CloseNow()
	rpc := &jsonRPC{conn: conn}

	if err := t.login(ctx, rpc); err != nil {
		return Reading{}, err
	}
	var info tnInfo
	var pools []tnPool
	var disks []tnDisk
	var alerts []tnAlert
	for _, call := range []struct {
		method string
		params any
		out    any
	}{
		{"system.info", []any{}, &info},
		{"pool.query", []any{}, &pools},
		{"disk.query", []any{}, &disks},
		{"alert.list", []any{}, &alerts},
	} {
		if err := rpc.call(ctx, call.method, call.params, call.out); err != nil {
			return Reading{}, err
		}
	}
	temps := map[string]*int{}
	_ = rpc.call(ctx, "disk.temperatures", []any{}, &temps) // optional: disks without sensors are left out
	conn.Close(websocket.StatusNormalClosure, "")
	return tnReading(info, pools, disks, temps, alerts), nil
}

// login signs in with the key: as its user where one is set (auth.login_ex),
// otherwise with the key alone (auth.login_with_api_key, which older
// releases need).
func (t *truenas) login(ctx context.Context, rpc *jsonRPC) error {
	if t.username == "" {
		var ok bool
		if err := rpc.call(ctx, "auth.login_with_api_key", []any{t.key}, &ok); err != nil {
			return err
		}
		if !ok {
			return ErrAuth
		}
		return nil
	}
	var res struct {
		ResponseType string `json:"response_type"`
	}
	params := []any{map[string]string{"mechanism": "API_KEY_PLAIN", "username": t.username, "api_key": t.key}}
	if err := rpc.call(ctx, "auth.login_ex", params, &res); err != nil {
		return err
	}
	if res.ResponseType != "SUCCESS" {
		return ErrAuth
	}
	return nil
}

func tnReading(info tnInfo, pools []tnPool, disks []tnDisk, temps map[string]*int, alerts []tnAlert) Reading {
	r := Reading{Pools: []Pool{}, Disks: []Disk{}, Alerts: []Alert{}, AlertsSupported: true}
	r.System = System{Name: info.Hostname, Model: info.Model, Version: "TrueNAS " + info.Version, MemTotal: info.Physmem}
	if r.System.Model == "" {
		r.System.Model = "TrueNAS"
	}
	if info.Uptime > 0 {
		started := time.Now().Add(-time.Duration(info.Uptime * float64(time.Second))).Truncate(time.Second)
		r.System.Started = &started
	}

	type member struct {
		pool, status string
		errs         []string
	}
	members := map[string]member{}
	for _, p := range pools {
		pool := Pool{Name: p.Name, Total: p.Size, Used: p.Allocated, Status: words(strings.ToLower(p.Status))}
		if len(p.Topology.Data) > 0 {
			pool.Level = strings.ToUpper(p.Topology.Data[0].Type)
		}
		switch {
		case p.Status == "ONLINE" && p.Healthy:
			pool.State, pool.Status = Healthy, "Healthy"
		case p.Status == "ONLINE", p.Status == "DEGRADED":
			pool.State = Degraded
		default:
			pool.State = Failed
		}
		if s := p.Scan; s != nil && s.State == "SCANNING" {
			if pool.State == Healthy {
				pool.State = Busy
			}
			pool.Status = map[string]string{"SCRUB": "Scrubbing", "RESILVER": "Resilvering"}[s.Function]
			if pool.Status == "" {
				pool.Status = words(strings.ToLower(s.Function))
			}
			if s.Percentage != nil {
				pct := int(*s.Percentage)
				pool.Progress = &pct
			}
		} else if s != nil && s.Function == "SCRUB" && s.Errors > 0 {
			pool.LastScrub = fmt.Sprintf("the last scrub found %d errors", s.Errors)
		}
		r.Pools = append(r.Pools, pool)
		var walk func([]tnVdev)
		walk = func(vs []tnVdev) {
			for _, v := range vs {
				if v.Disk != "" {
					m := member{pool: p.Name, status: v.Status}
					for _, e := range []struct {
						n     int64
						label string
					}{{v.Stats.ReadErrors, "read"}, {v.Stats.WriteErrors, "write"}, {v.Stats.ChecksumErrors, "checksum"}} {
						if e.n > 0 {
							m.errs = append(m.errs, fmt.Sprintf("%d %s errors", e.n, e.label))
						}
					}
					members[v.Disk] = m
				}
				walk(v.Children)
			}
		}
		walk(p.Topology.Data)
	}
	for _, d := range disks {
		m, inPool := members[d.Name]
		disk := Disk{Slot: d.Name, Model: d.Model, Pool: m.pool, Size: d.Size, OK: true, Status: "Not in a pool", Temp: temps[d.Name], Risks: []string{}}
		if inPool {
			disk.OK, disk.Status, disk.Risks = m.status == "ONLINE", words(strings.ToLower(m.status)), append(disk.Risks, m.errs...)
		}
		r.Disks = append(r.Disks, disk)
	}
	for _, a := range alerts {
		if a.Dismissed {
			continue
		}
		level := "info"
		switch a.Level {
		case "WARNING":
			level = "warning"
		case "ERROR", "CRITICAL", "ALERT", "EMERGENCY":
			level = "critical"
		}
		r.Alerts = append(r.Alerts, Alert{Level: level, Message: a.Formatted, Time: time.UnixMilli(a.Datetime.Date)})
	}
	return r
}

// jsonRPC sends JSON-RPC 2.0 calls over a WebSocket, one at a time.
type jsonRPC struct {
	conn *websocket.Conn
	id   int
}

func (j *jsonRPC) call(ctx context.Context, method string, params, out any) error {
	j.id++
	req, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": j.id, "method": method, "params": params})
	if err != nil {
		return err
	}
	if err := j.conn.Write(ctx, websocket.MessageText, req); err != nil {
		return reachErr(err)
	}
	for {
		_, b, err := j.conn.Read(ctx)
		if err != nil {
			return reachErr(err)
		}
		var resp struct {
			ID     *int            `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
				Data    struct {
					Reason string `json:"reason"`
				} `json:"data"`
			} `json:"error"`
		}
		if err := json.Unmarshal(b, &resp); err != nil {
			return fmt.Errorf("the NAS sent an unexpected answer to %s: %w", method, err)
		}
		if resp.ID == nil || *resp.ID != j.id {
			continue // an event, or an answer to something else
		}
		if e := resp.Error; e != nil {
			if strings.Contains(strings.ToLower(e.Data.Reason+e.Message), "not authenticated") {
				return ErrAuth
			}
			reason := e.Data.Reason
			if reason == "" {
				reason = e.Message
			}
			return errors.New("the NAS refused " + method + ": " + reason)
		}
		if err := json.Unmarshal(resp.Result, out); err != nil {
			return fmt.Errorf("the NAS sent an unexpected answer to %s: %w", method, err)
		}
		return nil
	}
}

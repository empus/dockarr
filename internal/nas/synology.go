package nas

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// synology reads Synology DSM 7 through its Web API (/webapi/entry.cgi). It
// signs in for each reading and signs out after, as a user in the
// administrators group (DSM shows storage only to them) without two-step
// verification. Synology documents only the sign-in; the storage and system
// APIs are the ones DSM's own UI and Home Assistant use.
type synology struct {
	c                  *client
	username, password string
}

type synoVolume struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	PoolPath string `json:"pool_path"`
	Size     struct {
		Total number `json:"total"`
		Used  number `json:"used"`
	} `json:"size"`
}

type synoPool struct {
	ID         string `json:"id"`
	DeviceType string `json:"device_type"`
	Progress   *struct {
		Percent number `json:"percent"`
		Step    string `json:"step"`
	} `json:"progress"`
}

type synoDisk struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Model            string  `json:"model"`
	UsedBy           string  `json:"used_by"`
	SizeTotal        number  `json:"size_total"`
	Status           string  `json:"status"`
	SmartStatus      string  `json:"smart_status"`
	Temp             *number `json:"temp"`
	ExceedBadSectors bool    `json:"exceed_bad_sector_thr"`
	BelowRemainLife  bool    `json:"below_remain_life_thr"`
}

type synoStorage struct {
	Volumes      []synoVolume `json:"volumes"`
	StoragePools []synoPool   `json:"storagePools"`
	Disks        []synoDisk   `json:"disks"`
}

type synoInfo struct {
	Model         string  `json:"model"`
	Temperature   *number `json:"temperature"`
	Uptime        number  `json:"uptime"`
	VersionString string  `json:"version_string"`
}

type synoUtil struct {
	CPU struct {
		User   number `json:"user_load"`
		System number `json:"system_load"`
		Other  number `json:"other_load"`
	} `json:"cpu"`
	Memory struct {
		MemorySize number `json:"memory_size"` // KiB
		AvailReal  number `json:"avail_real"`  // KiB
		Cached     number `json:"cached"`      // KiB
	} `json:"memory"`
	Network []struct {
		Device string `json:"device"`
		Rx     number `json:"rx"`
		Tx     number `json:"tx"`
	} `json:"network"`
}

// call runs one Web API method and decodes its data.
func (s *synology) call(ctx context.Context, form url.Values, out any) error {
	body := strings.NewReader(form.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.c.base.JoinPath("/webapi/entry.cgi").String(), body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.c.http.Do(req)
	if err != nil {
		return reachErr(err)
	}
	defer resp.Body.Close()
	ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if resp.StatusCode != http.StatusOK || ct == "text/html" {
		if resp.StatusCode >= 300 && resp.StatusCode < 400 || resp.StatusCode >= 502 || ct == "text/html" {
			return ErrUnavailable
		}
		return fmt.Errorf("the NAS answered %s with HTTP %d", form.Get("api"), resp.StatusCode)
	}
	var r struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Error   struct {
			Code int `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&r); err != nil {
		return fmt.Errorf("the NAS sent an unexpected answer to %s: %w", form.Get("api"), err)
	}
	if !r.Success {
		return synoErr(form.Get("api"), r.Error.Code)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(r.Data, out); err != nil {
		return fmt.Errorf("the NAS sent an unexpected answer to %s: %w", form.Get("api"), err)
	}
	return nil
}

// synoErr explains a DSM error code. Only a wrong password is ErrAuth, so
// it isn't retried: DSM's Auto Block counts failed sign-ins.
func synoErr(api string, code int) error {
	if api == "SYNO.API.Auth" {
		switch code {
		case 400:
			return ErrAuth
		case 407:
			return fmt.Errorf("the NAS blocked dockarr's IP after failed sign-ins; unblock it in DSM → Control Panel → Security → Protection")
		case 401:
			return fmt.Errorf("the NAS says dockarr's user is disabled")
		case 402:
			return fmt.Errorf("the NAS doesn't let dockarr's user sign in to DSM; allow DSM in the user's application permissions")
		case 403, 404, 406:
			return fmt.Errorf("dockarr's user has two-step verification, which dockarr can't answer; use a user without it")
		case 408, 409, 410:
			return fmt.Errorf("dockarr's user must change its password on the NAS first")
		}
	}
	if code == 105 {
		return fmt.Errorf("the NAS shows storage only to administrators; add dockarr's user to the administrators group")
	}
	return fmt.Errorf("the NAS refused %s (error %d)", api, code)
}

func (s *synology) Read(ctx context.Context) (Reading, error) {
	var auth struct {
		SID string `json:"sid"`
	}
	login := url.Values{"api": {"SYNO.API.Auth"}, "version": {"6"}, "method": {"login"}, "account": {s.username},
		"passwd": {s.password}, "session": {"dockarr"}, "format": {"sid"}}
	if err := s.call(ctx, login, &auth); err != nil {
		return Reading{}, err
	}
	defer s.call(context.WithoutCancel(ctx), url.Values{"api": {"SYNO.API.Auth"}, "version": {"6"}, "method": {"logout"}, "session": {"dockarr"}, "_sid": {auth.SID}}, nil)
	get := func(api, version, method string, out any) error {
		return s.call(ctx, url.Values{"api": {api}, "version": {version}, "method": {method}, "_sid": {auth.SID}}, out)
	}
	var st synoStorage
	if err := get("SYNO.Storage.CGI.Storage", "1", "load_info", &st); err != nil {
		return Reading{}, err
	}
	var info synoInfo
	var util synoUtil
	_ = get("SYNO.DSM.Info", "2", "getinfo", &info) // optional
	utilErr := get("SYNO.Core.System.Utilization", "1", "get", &util)
	return synoReading(st, info, util, utilErr == nil), nil
}

func synoReading(st synoStorage, info synoInfo, util synoUtil, haveUtil bool) Reading {
	r := Reading{Pools: []Pool{}, Disks: []Disk{}, Alerts: []Alert{}}
	r.System = System{Model: info.Model, Version: info.VersionString}
	if r.System.Model == "" {
		r.System.Model = "Synology"
	}
	r.System.Name = r.System.Model
	if t := info.Temperature; t != nil {
		v := float64(*t)
		r.System.CPUTemp = &v
	}
	if info.Uptime > 0 {
		started := time.Now().Add(-time.Duration(info.Uptime) * time.Second).Truncate(time.Second)
		r.System.Started = &started
	}
	if haveUtil {
		cpu := float64(util.CPU.User + util.CPU.System + util.CPU.Other)
		r.System.CPUPct = &cpu
		if m := util.Memory; m.MemorySize > 0 {
			total, used := int64(m.MemorySize)*1024, int64(m.MemorySize-m.AvailReal-m.Cached)*1024
			r.System.MemTotal, r.System.MemUsed = &total, &used
		}
		for _, n := range util.Network {
			if n.Device == "total" {
				rx, tx := float64(n.Rx), float64(n.Tx)
				r.System.NetRx, r.System.NetTx = &rx, &tx
			}
		}
	}

	pools := map[string]synoPool{}
	for _, p := range st.StoragePools {
		pools[p.ID] = p
	}
	names := map[string]string{} // storage pool → its volume's name
	for _, v := range st.Volumes {
		pool := Pool{Name: volumeName(v.ID), Total: int64(v.Size.Total), Used: int64(v.Size.Used), Status: words(v.Status)}
		names[v.PoolPath] = pool.Name
		sp := pools[v.PoolPath]
		pool.Level = synoLevel(sp.DeviceType)
		switch v.Status {
		case "normal":
			pool.State, pool.Status = Healthy, "Healthy"
		case "background_scrubbing", "data_scrubbing", "expanding", "migrating", "optimizing", "consistency_checking":
			pool.State = Busy
		case "degrade", "degraded", "repairing", "attention":
			pool.State = Degraded
		default:
			pool.State = Failed
		}
		if p := sp.Progress; p != nil && pool.State != Healthy && p.Percent > 0 {
			pct := int(p.Percent)
			pool.Progress = &pct
		}
		r.Pools = append(r.Pools, pool)
	}
	for _, d := range st.Disks {
		disk := Disk{Slot: d.Name, Model: strings.TrimSpace(d.Model), Pool: names[d.UsedBy], Size: int64(d.SizeTotal),
			Status: words(d.Status), Risks: []string{}}
		// A disk not in use yet (initialized or not) isn't a fault.
		usable := d.Status == "normal" || d.Status == "initialized" || d.Status == "not_initialized"
		disk.OK = usable && (d.SmartStatus == "" || d.SmartStatus == "normal")
		if d.Status == "normal" {
			disk.Status = "Optimal"
		}
		if d.SmartStatus != "" && d.SmartStatus != "normal" {
			disk.Risks = append(disk.Risks, "SMART "+strings.ToLower(words(d.SmartStatus)))
		}
		if d.ExceedBadSectors {
			disk.Risks = append(disk.Risks, "bad sectors over the limit")
		}
		if d.BelowRemainLife {
			disk.Risks = append(disk.Risks, "little life left")
		}
		if d.Temp != nil && *d.Temp > 0 {
			t := int(*d.Temp)
			disk.Temp = &t
		}
		r.Disks = append(r.Disks, disk)
	}
	return r
}

// synoLevel names a RAID type: "shr_2" becomes "SHR 2", "raid_5" "RAID 5".
func synoLevel(t string) string {
	if t == "shr_without_disk_protect" {
		return "SHR, no redundancy"
	}
	return strings.ToUpper(strings.ReplaceAll(t, "_", " "))
}

// volumeName turns "volume_1" into "Volume 1".
func volumeName(id string) string {
	if n, err := strconv.Atoi(strings.TrimPrefix(id, "volume_")); err == nil {
		return fmt.Sprintf("Volume %d", n)
	}
	return words(id)
}

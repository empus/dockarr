package wiring

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/plex"
)

// Live TV: Tunarr and Dispatcharr each look like an HDHomeRun tuner with an
// XMLTV guide, which Plex adds as a DVR (it needs Plex Pass); MediaMTX feeds
// Dispatcharr. dockarr adds each tuner to Plex at this server's LAN address,
// which works whether Plex runs in the stack or on another machine, and maps
// its channels to the guide. It never removes a tuner from Plex.

// LiveTV are the Live TV apps.
var LiveTV = []string{"tunarr", "dispatcharr", "mediamtx"}

// liveOrder is the order Wire configures them in, after the other apps:
// MediaMTX needs no setup, its streams become Dispatcharr channels.
var liveOrder = []string{"tunarr", "dispatcharr"}

// tuner is a Live TV app Plex tunes, with its device and guide paths.
type tuner struct{ id, title, device, guide string }

var tuners = []tuner{
	{"tunarr", "Tunarr", "", "/api/xmltv.xml"},
	// cachedlogos=false: a fresh guide, with the channels' own logo addresses.
	{"dispatcharr", "Dispatcharr", "/hdhr", "/output/epg?cachedlogos=false"},
}

// lanURL is where Plex reaches an app: this server's LAN address and the
// app's published web port (on Gluetun's container when it's in the VPN).
func (r *run) lanURL(id string) (string, error) {
	ip := r.cfg.Global["lan_ip"]
	if ip == "" {
		return "", errors.New("this server's LAN address isn't known yet; Deploy and connect finds it")
	}
	mf, _ := r.Stack.Catalog().Get(id)
	port := r.cfg.Services[id].Values[catalog.PortKey(catalog.Port{Container: mf.WebPort})]
	return "http://" + net.JoinHostPort(ip, port), nil
}

// SetupLiveTV configures the Live TV apps that are on and running, then
// adds their tuners to Plex.
func (w *Wirer) SetupLiveTV(ctx context.Context, out io.Writer, folders Folders) error {
	r, err := w.start(ctx, folders)
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range liveOrder {
		if !r.enabled(id) {
			continue
		}
		fmt.Fprintf(out, "› %s\n", r.name(id))
		if err := r.wireOne(ctx, out, id); err != nil {
			fmt.Fprintf(out, "  ✗ %v\n", err)
			errs = append(errs, fmt.Errorf("%s: %w", r.name(id), err))
		}
	}
	return errors.Join(append(errs, r.registerAll(ctx, out))...)
}

// RegisterLiveTV adds the tuners to Plex, or updates their channels there.
func (w *Wirer) RegisterLiveTV(ctx context.Context, out io.Writer) error {
	r, err := w.start(ctx, nil)
	if err != nil {
		return err
	}
	return r.registerAll(ctx, out)
}

func (r *run) registerAll(ctx context.Context, out io.Writer) error {
	pms := r.plexServer()
	if pms == nil {
		return errors.New("set up Plex first (Settings → Plex)")
	}
	var errs []error
	for _, t := range tuners {
		if !r.enabled(t.id) {
			continue
		}
		fmt.Fprintf(out, "› Plex: %s\n", t.title)
		if err := r.register(ctx, out, pms, t); err != nil {
			fmt.Fprintf(out, "  ✗ %v\n", err)
			errs = append(errs, fmt.Errorf("Plex: %s: %w", t.title, err))
		}
	}
	return errors.Join(errs...)
}

// findDVR returns Plex's DVR for a tuner address, and its device.
func findDVR(dvrs []plex.DVR, uri string) (plex.DVR, plex.Device, bool) {
	for _, d := range dvrs {
		for _, dev := range d.Devices {
			if strings.TrimSuffix(dev.URI, "/") == uri {
				return d, dev, true
			}
		}
	}
	return plex.DVR{}, plex.Device{}, false
}

// register adds a tuner and its guide to Plex unless it's there, reloads
// the guide, and turns on each of its channels that the guide has.
func (r *run) register(ctx context.Context, out io.Writer, pms *plex.PMS, t tuner) error {
	base, err := r.lanURL(t.id)
	if err != nil {
		return err
	}
	uri := base + t.device
	dvrs, err := pms.DVRs(ctx)
	if err != nil {
		return liveTVErr(err)
	}
	dvr, dev, ok := findDVR(dvrs, uri)
	if !ok {
		fmt.Fprintf(out, "  adding the tuner at %s\n", uri)
		if dev, err = pms.AddDevice(ctx, uri); err != nil {
			return fmt.Errorf("Plex can't add the tuner at %s (can it reach this server?): %w", uri, liveTVErr(err))
		}
		fmt.Fprintf(out, "  adding its guide, %s%s\n", base, t.guide)
		if dvr, err = pms.AddDVR(ctx, dev, plex.XMLTVLineup(base+t.guide, t.title)); err != nil {
			return liveTVErr(err)
		}
	}
	if t.id == "tunarr" && r.tunarrEmpty(ctx) {
		fmt.Fprintln(out, "  no channels in Tunarr yet; make one there, then Register in Plex again")
		return nil
	}
	if err := pms.ReloadGuide(ctx, dvr.Key); err != nil {
		return fmt.Errorf("reload the guide: %w", err)
	}
	// Plex reads a new guide in the background, so its channels can take a
	// few seconds to show.
	var chans []plex.DeviceChannel
	var match map[string]plex.GuideChannel
	for try := 0; ; try++ {
		if chans, err = pms.DeviceChannels(ctx, dev.Key); err != nil {
			return fmt.Errorf("list the tuner's channels: %w", err)
		}
		guide, err := pms.GuideChannels(ctx, dvr.Lineup)
		if err != nil {
			return fmt.Errorf("read the guide: %w", err)
		}
		if match = plex.MatchChannels(chans, guide); len(match) == len(chans) || try == 5 {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(r.Wait):
		}
	}
	if len(chans) == 0 {
		fmt.Fprintf(out, "  no channels yet; run Register in Plex again after making some in %s\n", t.title)
		return nil
	}
	if len(match) > 0 {
		if err := pms.MapChannels(ctx, dev.Key, match, slices.Collect(maps.Keys(match))); err != nil {
			return fmt.Errorf("turn on its channels: %w", err)
		}
	}
	fmt.Fprintf(out, "  %d of %s in Plex's guide\n", len(match), plural(len(chans), "channel"))
	if len(match) < len(chans) {
		return fmt.Errorf("%d channels aren't in the guide yet; give them guide data in %s, then register again", len(chans)-len(match), t.title)
	}
	return nil
}

// liveTVErr explains Plex refusing Live TV, which needs Plex Pass.
func liveTVErr(err error) error {
	if err != nil && (strings.Contains(err.Error(), "HTTP 403") || strings.Contains(err.Error(), "HTTP 401")) {
		return fmt.Errorf("Plex refused (Live TV needs Plex Pass on the server's account): %w", err)
	}
	return err
}

// checkTuner reports whether Plex has a tuner, and how many of its
// channels are on.
func (r *run) checkTuner(ctx context.Context, pms *plex.PMS, t tuner) Finding {
	f := Finding{ID: t.id + ".plex", Label: t.title + " in Plex", Status: Fail, Fix: "register"}
	base, err := r.lanURL(t.id)
	if err != nil {
		f.Detail, f.Fix = err.Error(), "deploy"
		return f
	}
	dvrs, err := pms.DVRs(ctx)
	if err != nil {
		f.Detail, f.Fix = "read Plex's Live TV: "+liveTVErr(err).Error(), ""
		return f
	}
	dvr, dev, ok := findDVR(dvrs, base+t.device)
	if !ok {
		f.Detail = "not added yet. Register in Plex adds it at " + base + t.device
		return f
	}
	// The list leaves out the channel mappings; the DVR itself has them.
	if full, err := pms.DVR(ctx, dvr.Key); err == nil {
		if _, d, ok := findDVR([]plex.DVR{full}, base+t.device); ok {
			dev = d
		}
	}
	switch {
	case dev.Status != "" && dev.Status != "alive":
		f.Detail = fmt.Sprintf("Plex can't reach the tuner at %s (%s)", dev.URI, dev.Status)
		return f
	}
	if t.id == "tunarr" && r.tunarrEmpty(ctx) {
		f.Status, f.Fix, f.Detail = OK, "", fmt.Sprintf("tuner at %s · no channels in Tunarr yet", dev.URI)
		return f
	}
	chans, err := pms.DeviceChannels(ctx, dev.Key)
	if err != nil {
		f.Detail = "list its channels: " + err.Error()
		return f
	}
	on, mapped := 0, map[string]bool{}
	for _, m := range dev.Mappings {
		mapped[m.DeviceID] = true
		if m.Enabled == "1" {
			on++
		}
	}
	f.Status, f.Fix, f.Detail = OK, "", fmt.Sprintf("tuner at %s · %d of %s on", dev.URI, min(on, len(chans)), plural(len(chans), "channel"))
	// Channels turned off in Plex stay off; only new ones are a problem.
	if n := len(slices.DeleteFunc(chans, func(c plex.DeviceChannel) bool { return mapped[c.Key] })); n > 0 {
		f.Status, f.Fix = Warn, "register"
		f.Detail += fmt.Sprintf("\n%s not in Plex yet: dockarr turns them on within a minute of their guide having them, or Register in Plex now", plural(n, "new channel"))
	}
	return f
}

// CheckLiveTV reports, for each Live TV app that's on, whether it's running
// and set up, and whether Plex has its tuner.
func (w *Wirer) CheckLiveTV(ctx context.Context, folders Folders) []Finding {
	r, err := w.start(ctx, folders)
	if err != nil {
		return []Finding{{ID: "config", Label: "Stack settings", Status: Fail, Detail: err.Error()}}
	}
	var out []Finding
	for _, id := range LiveTV {
		if !r.enabled(id) {
			continue
		}
		f := Finding{ID: id, Label: r.name(id), Status: Fail, Fix: "deploy"}
		if !r.running(ctx, id) {
			f.Detail = "not running. Deploy and connect starts it."
			out = append(out, f)
			continue
		}
		var c checker
		switch id {
		case "tunarr":
			r.checkTunarr(ctx, &c)
		case "dispatcharr":
			r.checkDispatcharr(ctx, &c)
		case "mediamtx":
			r.checkMediaMTX(ctx, &c)
		}
		f.Status, f.Detail = c.result()
		if f.Status != Fail || id == "mediamtx" {
			f.Fix = ""
		}
		out = append(out, f)
	}
	pms := r.plexServer()
	for _, t := range tuners {
		if !r.enabled(t.id) || !r.running(ctx, t.id) {
			continue
		}
		if pms == nil {
			out = append(out, Finding{ID: t.id + ".plex", Label: t.title + " in Plex", Status: Fail, Detail: "set up Plex first (Settings → Plex)"})
			continue
		}
		out = append(out, r.checkTuner(ctx, pms, t))
	}
	return out
}

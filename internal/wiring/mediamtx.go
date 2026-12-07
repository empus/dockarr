package wiring

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/empus/dockarr/internal/catalog"
	"github.com/empus/dockarr/internal/stack"
)

// MediaMTX receives live video (OBS, cameras) and serves it again over HLS.
// Each stream named in its settings becomes a Dispatcharr channel, numbered
// from 900, which Dispatcharr's ffmpeg reads from MediaMTX over the stack
// network; Plex tunes it through Dispatcharr like any other channel.

// FirstStreamChannel is the channel number of the first MediaMTX stream.
const FirstStreamChannel = 900

// StreamUser is the user OBS and cameras publish to MediaMTX as.
const StreamUser = "stream"

// LiveStream is one of MediaMTX's streams.
type LiveStream struct {
	Name    string `json:"name"`
	Path    string `json:"path" doc:"Its stream key in OBS, and its path on MediaMTX"`
	Channel int    `json:"channel" doc:"Its channel number in Dispatcharr and Plex"`
	Live    bool   `json:"live" doc:"Something is sending it now"`
}

// liveStreams are the streams named in MediaMTX's settings, in order, each
// with a path made of its name (Studio Cam → studio-cam).
func liveStreams(names string) []LiveStream {
	var out []LiveStream
	for _, n := range strings.Split(names, ",") {
		n = strings.TrimSpace(n)
		var b strings.Builder
		for _, r := range strings.ToLower(n) {
			switch {
			case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
				b.WriteRune(r)
			case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
				b.WriteByte('-')
			}
		}
		p := strings.TrimSuffix(b.String(), "-")
		if p == "" || slices.ContainsFunc(out, func(s LiveStream) bool { return s.Path == p }) {
			continue
		}
		out = append(out, LiveStream{Name: n, Path: p, Channel: FirstStreamChannel + len(out)})
	}
	return out
}

func (r *run) streams() []LiveStream {
	return liveStreams(r.cfg.Services["mediamtx"].Values["streams"])
}

// wireStreams adds each MediaMTX stream to Dispatcharr as a custom stream
// played through its FFmpeg profile, and a channel for it. Ones already
// there are left as they are, as are channels of streams no longer listed.
func (r *run) wireStreams(ctx context.Context, out io.Writer, a api) error {
	if !r.enabled("mediamtx") {
		return nil
	}
	var profiles []struct {
		ID            int
		Name, Command string
	}
	if err := a.get(ctx, "/core/streamprofiles/", &profiles); err != nil {
		return err
	}
	profile := 0
	for _, p := range profiles {
		if strings.EqualFold(p.Command, "ffmpeg") && (profile == 0 || strings.EqualFold(p.Name, "ffmpeg")) {
			profile = p.ID
		}
	}
	var errs []error
	for _, s := range r.streams() {
		if err := r.streamChannel(ctx, out, a, s, profile); err != nil {
			errs = append(errs, fmt.Errorf("stream %s: %w", s.Name, err))
		}
	}
	return errors.Join(errs...)
}

type dispatcharrStream struct {
	ID       int    `json:"id"`
	URL      string `json:"url"`
	IsCustom bool   `json:"is_custom"`
}

type dispatcharrChannel struct {
	ID      int     `json:"id"`
	Number  float64 `json:"channel_number"`
	Streams []int   `json:"streams"`
}

func (r *run) streamChannel(ctx context.Context, out io.Writer, a api, s LiveStream, profile int) error {
	src := r.url("mediamtx") + "/" + s.Path + "/index.m3u8"
	var found page[dispatcharrStream]
	if err := a.get(ctx, "/channels/streams/?page_size=100&search="+url.QueryEscape(s.Name), &found); err != nil {
		return err
	}
	id := 0
	for _, st := range found.Results {
		if st.IsCustom && st.URL == src {
			id = st.ID
		}
	}
	if id == 0 {
		body := map[string]any{"name": s.Name, "url": src, "is_custom": true}
		if profile != 0 {
			body["stream_profile_id"] = profile
		}
		var made dispatcharrStream
		if err := a.exchange(ctx, http.MethodPost, "/channels/streams/", body, &made); err != nil {
			return err
		}
		id = made.ID
	}
	var channels page[dispatcharrChannel]
	if err := a.get(ctx, "/channels/channels/?page_size=100&search="+url.QueryEscape(s.Name), &channels); err != nil {
		return err
	}
	if slices.ContainsFunc(channels.Results, func(c dispatcharrChannel) bool { return slices.Contains(c.Streams, id) }) {
		return nil
	}
	fmt.Fprintf(out, "  adding channel %d, %s, from MediaMTX\n", s.Channel, s.Name)
	err := a.send(ctx, http.MethodPost, "/channels/channels/from-stream/", map[string]any{"stream_id": id, "channel_number": s.Channel, "name": s.Name})
	if isStatus(err, http.StatusBadRequest) {
		return fmt.Errorf("Dispatcharr refused channel %d (%v); is that number taken?", s.Channel, err)
	}
	return err
}

// live reports whether something is sending a stream to MediaMTX now: its
// HLS playlist answers only then.
func (r *run) live(ctx context.Context, base, path string) bool {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/"+path+"/index.m3u8", nil)
	if err != nil {
		return false
	}
	res, err := r.HTTP.Do(req)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}

// StreamSetup is what OBS and cameras need to send video to MediaMTX. The
// password is the streaming password set in its settings: dockarr never
// shows it.
type StreamSetup struct {
	RTMP    string       `json:"rtmp,omitempty" doc:"OBS's server, e.g. rtmp://192.168.1.5:1935; empty until this server's address is known"`
	RTSP    string       `json:"rtsp,omitempty" doc:"Where cameras and encoders publish over RTSP"`
	Player  string       `json:"player,omitempty" doc:"Where a browser plays a stream: this plus its path"`
	User    string       `json:"user"`
	Streams []LiveStream `json:"streams"`
	// Channels reports whether the streams become channels: Dispatcharr is on.
	Channels bool `json:"channels"`
}

// Streams returns how to send video to MediaMTX, and which streams are live.
func (w *Wirer) Streams(ctx context.Context) (StreamSetup, error) {
	r, err := w.start(ctx, nil)
	if err != nil {
		return StreamSetup{}, err
	}
	if !r.enabled("mediamtx") {
		return StreamSetup{}, &Rejected{"turn on MediaMTX first"}
	}
	out := StreamSetup{User: StreamUser, Streams: r.streams(), Channels: r.enabled("dispatcharr")}
	if ip := r.cfg.Global["lan_ip"]; ip != "" {
		values := r.cfg.Services["mediamtx"].Values
		port := func(n int) string { return net.JoinHostPort(ip, values[catalog.PortKey(catalog.Port{Container: n})]) }
		out.RTMP, out.RTSP, out.Player = "rtmp://"+port(1935), "rtsp://"+port(8554), "http://"+port(8888)
	}
	for _, rt := range stack.Routes(r.Stack.Catalog(), r.cfg, r.Stack.Paths()) {
		if rt.ID == "mediamtx" {
			out.Player = "https://" + rt.Host
		}
	}
	if base, err := r.locate("mediamtx"); err == nil && r.running(ctx, "mediamtx") {
		for i, s := range out.Streams {
			out.Streams[i].Live = r.live(ctx, base, s.Path)
		}
	}
	return out, nil
}

// checkMediaMTX reports its streams, and which are live.
func (r *run) checkMediaMTX(ctx context.Context, c *checker) {
	base, err := r.locate("mediamtx")
	if err != nil {
		c.fail("%v", err)
		return
	}
	streams := r.streams()
	if len(streams) == 0 {
		c.fail("name at least one stream in its settings")
		return
	}
	var live []string
	for _, s := range streams {
		if r.live(ctx, base, s.Path) {
			live = append(live, s.Name)
		}
	}
	c.good(plural(len(streams), "stream"))
	if len(live) > 0 {
		c.good("live now: " + strings.Join(live, ", "))
	} else {
		c.good("nothing live now")
	}
	if !r.enabled("dispatcharr") {
		c.caution("turn on Dispatcharr too, so each stream becomes a channel in Plex")
	}
}

package wiring

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestLiveStreams(t *testing.T) {
	got := liveStreams(" Studio Cam, camera 2,, studio-cam ,Über!, ")
	want := []LiveStream{
		{Name: "Studio Cam", Path: "studio-cam", Channel: 900},
		{Name: "camera 2", Path: "camera-2", Channel: 901},
		{Name: "Über!", Path: "ber", Channel: 902},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

// Only lists that let in any address are narrowed; ones the user set are kept.
func TestOpenLists(t *testing.T) {
	got := openLists(map[string]any{"UI": "0.0.0.0/0,::/0", "XC_API": "192.168.1.0/24", "M3U_EPG": ""})
	if strings.Join(got, ",") != "UI,STREAMS" {
		t.Errorf("got %v", got)
	}
}

func TestCheckSource(t *testing.T) {
	ok := NewIPTVSource{Kind: KindXtream, Name: "P", URL: "http://p.example:8080", Username: "u", Password: "p"}
	if err := checkSource(ok); err != nil {
		t.Error(err)
	}
	for name, s := range map[string]NewIPTVSource{
		"kind":     {Kind: "rtsp", Name: "P", URL: "http://x"},
		"name":     {Kind: KindM3U, Name: " ", URL: "http://x"},
		"scheme":   {Kind: KindM3U, Name: "P", URL: "file:///etc/passwd"},
		"no host":  {Kind: KindGuide, Name: "P", URL: "http://"},
		"xc login": {Kind: KindXtream, Name: "P", URL: "http://x"},
		"streams":  {Kind: KindM3U, Name: "P", URL: "http://x", MaxStreams: 101},
	} {
		if err := checkSource(s); err == nil {
			t.Errorf("%s: accepted %+v", name, s)
		}
	}
}

// fakePlex is Plex's Live TV API with one tuner: its channels, its guide
// (as Plex reports Tunarr's: the number, with the XMLTV ID as the key) and
// the channel map it was last sent.
type fakePlex struct {
	mu       sync.Mutex
	lineup   string // the DVR's guide, once added
	uri      string // the tuner's address, once added
	calls    []string
	channels []string // the tuner's channel numbers
	guide    []string // the guide's
	mapped   string   // the last channel map, as sent
	mappings []any
}

func (f *fakePlex) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	reply := func(v any) { json.NewEncoder(w).Encode(map[string]any{"MediaContainer": v}) }
	dvrs := func() []any {
		if f.lineup == "" {
			return nil
		}
		dev := map[string]any{"key": "1", "uri": f.uri, "status": "alive", "ChannelMapping": f.mappings}
		return []any{map[string]any{"key": "2", "lineup": f.lineup, "Lineup": []any{map[string]any{"id": f.lineup}}, "Device": []any{dev}}}
	}
	q := r.URL.Query()
	switch r.Method + " " + r.URL.Path {
	case "GET /livetv/dvrs", "GET /livetv/dvrs/2":
		reply(map[string]any{"Dvr": dvrs()})
	case "POST /media/grabbers/devices":
		f.uri = q.Get("uri")
		reply(map[string]any{"Device": []any{map[string]any{"key": "1", "uuid": "device://tv.plex.grabbers.hdhomerun/Tunarr", "uri": f.uri}}})
	case "POST /livetv/dvrs":
		f.lineup = q.Get("lineup")
		reply(map[string]any{"Dvr": dvrs()})
	case "GET /media/grabbers/devices/1/channels":
		var chans []any
		for _, n := range f.channels {
			chans = append(chans, map[string]any{"key": n, "identifier": n})
		}
		reply(map[string]any{"DeviceChannel": chans})
	case "GET /livetv/epg/lineupchannels":
		var chans []any
		for _, n := range f.guide {
			chans = append(chans, map[string]any{"identifier": n, "channelVcn": n, "key": "C" + n + ".55.tunarr.com"})
		}
		reply(map[string]any{"Lineup": []any{map[string]any{"Channel": chans}}})
	case "PUT /media/grabbers/devices/1/channelmap":
		f.mapped = r.URL.RawQuery
		on := strings.Split(q.Get("channelsEnabled"), ",")
		f.mappings = nil
		for k, v := range q {
			if id, ok := strings.CutPrefix(k, "channelMapping["); ok {
				id = strings.TrimSuffix(id, "]")
				f.mappings = append(f.mappings, map[string]any{"deviceIdentifier": id, "lineupIdentifier": v[0],
					"channelKey": q.Get("channelMappingByKey[" + id + "]"), "enabled": map[bool]string{true: "1", false: "0"}[slices.Contains(on, id)]})
			}
		}
		reply(map[string]any{})
	default:
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/reloadGuide") {
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}
}

// Tunarr is added to Plex once, at this server's LAN address, with its
// guide. While Tunarr has no channels its placeholder is left off; once it
// has some, registering again maps every one. Nothing is ever deleted.
func TestRegisterLiveTV(t *testing.T) {
	w, stk, _ := newTestWirer(t, &recDocker{})
	ctx := context.Background()
	f := &fakePlex{channels: []string{"1"}, guide: []string{"0"}} // Tunarr's placeholder
	srv := httptest.NewServer(f)
	defer srv.Close()
	channels := "[]"
	tunarr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/channels" {
			w.Write([]byte(channels))
		}
	}))
	defer tunarr.Close()
	on := true
	stk.UpdateService(ctx, "tunarr", &on, map[string]string{"port_8000": port(tunarr)})
	stk.UpdateGlobal(ctx, map[string]string{"plex_host": "127.0.0.1", "plex_port": port(srv), "lan_ip": "127.0.0.1"})
	var out bytes.Buffer
	if err := w.RegisterLiveTV(ctx, &out); err != nil || f.mapped != "" || !strings.Contains(out.String(), "no channels in Tunarr yet") {
		t.Fatalf("empty Tunarr: %v, mapped %q\n%s", err, f.mapped, out.String())
	}
	channels = `[{"number":7},{"number":8}]`
	f.channels, f.guide = []string{"7", "8"}, []string{"7", "8"}
	if err := w.RegisterLiveTV(ctx, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	joined := strings.Join(f.calls, "\n")
	if n := strings.Count(joined, "POST /livetv/dvrs\n"); n != 1 {
		t.Errorf("created %d DVRs, want 1:\n%s", n, joined)
	}
	if strings.Contains(joined, "DELETE") {
		t.Errorf("deleted something:\n%s", joined)
	}
	if lineup := f.lineup; lineup != "lineup://tv.plex.providers.epg.xmltv/http%3A%2F%2F127.0.0.1%3A"+port(tunarr)+"%2Fapi%2Fxmltv.xml#Tunarr" {
		t.Errorf("lineup = %s", lineup)
	}
	for _, want := range []string{"channelMapping%5B7%5D=7", "channelMappingByKey%5B8%5D=C8.55.tunarr.com", "channelsEnabled=7%2C8"} {
		if !strings.Contains(f.mapped, want) {
			t.Errorf("channel map %q lacks %q", f.mapped, want)
		}
	}
}

// fakeDispatcharr is a new Dispatcharr: no admin, its network open.
type fakeDispatcharr struct {
	mu      sync.Mutex
	admin   map[string]any
	network map[string]any
	got     map[string]any
}

func (f *fakeDispatcharr) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var body map[string]any
	json.NewDecoder(r.Body).Decode(&body)
	f.got[r.Method+" "+r.URL.Path] = body
	reply := func(v any) { json.NewEncoder(w).Encode(v) }
	p := strings.TrimPrefix(r.URL.Path, "/api")
	if !strings.HasPrefix(p, "/accounts/") && r.Header.Get("Authorization") != "Bearer tok" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.Method + " " + p {
	case "GET /accounts/initialize-superuser/":
		reply(map[string]bool{"superuser_exists": f.admin != nil})
	case "POST /accounts/initialize-superuser/":
		f.admin = body
	case "POST /accounts/token/":
		if f.admin == nil || body["password"] != f.admin["password"] {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		reply(map[string]string{"access": "tok", "refresh": "r"})
	case "GET /core/settings/":
		reply([]any{map[string]any{"id": 6, "key": "network_access", "value": f.network}})
	case "PATCH /core/settings/6/":
		f.network = body["value"].(map[string]any)
	case "GET /core/streamprofiles/":
		reply([]any{map[string]any{"id": 2, "name": "Streamlink", "command": "streamlink"}, map[string]any{"id": 1, "name": "FFmpeg", "command": "ffmpeg"}})
	case "GET /channels/streams/", "GET /channels/channels/":
		reply(map[string]any{"count": 0, "results": []any{}})
	case "POST /channels/streams/":
		reply(map[string]any{"id": 5, "url": body["url"], "is_custom": true})
	case "GET /m3u/accounts/":
		reply([]any{map[string]any{"id": 3, "name": "Provider", "server_url": "http://iptv.example:8080/get.php?username=me&password=secret",
			"account_type": "STD", "username": "me", "password": "secret", "status": "success", "is_active": true}})
	case "GET /epg/sources/":
		reply([]any{map[string]any{"id": 1, "name": "Dummy", "source_type": "dummy"}})
	}
}

// Dispatcharr gets its admin from the app login, is limited to the local
// network, and gets a channel for each MediaMTX stream.
func TestWireDispatcharr(t *testing.T) {
	w, stk, _ := newTestWirer(t, &recDocker{})
	ctx := context.Background()
	f := &fakeDispatcharr{network: map[string]any{"UI": "0.0.0.0/0", "M3U_EPG": "192.168.1.0/24"}, got: map[string]any{}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	on := true
	stk.UpdateService(ctx, "dispatcharr", &on, map[string]string{"port_9191": port(srv)})
	stk.UpdateService(ctx, "mediamtx", &on, map[string]string{"streams": "Studio"})
	r, _ := w.start(ctx, nil)
	var out bytes.Buffer
	if err := r.wireDispatcharr(ctx, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if f.admin["password"] != "pw" {
		t.Errorf("admin = %v", f.admin)
	}
	if f.network["UI"] != localNetworks || f.network["STREAMS"] != localNetworks || f.network["M3U_EPG"] != "192.168.1.0/24" {
		t.Errorf("network = %v", f.network)
	}
	if s := f.got["POST /api/channels/streams/"].(map[string]any); s["url"] != "http://mediamtx:8888/studio/index.m3u8" || s["stream_profile_id"] != 1.0 {
		t.Errorf("stream = %v", s)
	}
	if c := f.got["POST /api/channels/channels/from-stream/"].(map[string]any); c["channel_number"] != 900.0 || c["stream_id"] != 5.0 || c["name"] != "Studio" {
		t.Errorf("channel = %v", c)
	}

	// Sources come back without their addresses' paths or logins.
	list, err := w.IPTVSources(ctx)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(list)
	if strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "get.php") || len(list) != 1 || list[0].Host != "iptv.example:8080" {
		t.Errorf("sources = %s", raw)
	}
}

func TestRedact(t *testing.T) {
	msg := "Max retries exceeded with url: /player_api.php?username=me&password=p%40ss&type=m3u (http://me:hunter2@x.example/get.php?token=abc) p@ss"
	got := redact(msg, "p@ss")
	for _, leak := range []string{"p%40ss", "p@ss", "hunter2", "abc"} {
		if strings.Contains(got, leak) {
			t.Errorf("%q leaks %q", got, leak)
		}
	}
	if !strings.Contains(got, "username=me") || !strings.Contains(got, "type=m3u") {
		t.Errorf("redacted too much: %q", got)
	}
}

// fakeTunarr is Tunarr with Plex added, its libraries all off.
type fakeTunarr struct {
	mu      sync.Mutex
	enabled map[string]bool
	puts    []string
}

func (f *fakeTunarr) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	reply := func(v any) { json.NewEncoder(w).Encode(v) }
	switch p := strings.TrimPrefix(r.URL.Path, "/api"); r.Method + " " + p {
	case "GET /version":
		reply(map[string]string{"tunarr": "1"})
	case "GET /media-sources":
		reply([]any{map[string]any{"id": "s1", "type": "plex", "uri": "http://127.0.0.1:" + r.Header.Get("X-Plex-Port")}})
	case "GET /media-sources/s1/libraries":
		var libs []any
		for _, l := range [][2]string{{"m", "2"}, {"t", "1"}, {"music", "3"}} {
			libs = append(libs, map[string]any{"id": l[0], "name": l[0], "externalKey": l[1], "enabled": f.enabled[l[0]]})
		}
		reply(libs)
	case "GET /plex-settings":
		reply(map[string]any{"streamPath": "direct"})
	case "GET /transcode_configs":
		reply([]any{map[string]any{"name": tunarrTranscode}})
	default:
		if id, ok := strings.CutPrefix(p, "/media-sources/s1/libraries/"); ok && r.Method == http.MethodPut {
			f.enabled[id] = true
			f.puts = append(f.puts, id)
			reply(map[string]any{})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}
}

// Tunarr gets Plex's TV and Movies libraries turned on, the ones in the
// share's folders, while none is on; after that, the choice is the user's.
func TestWireTunarrLibraries(t *testing.T) {
	w, stk, _ := newTestWirer(t, &recDocker{})
	ctx := context.Background()
	pms := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		loc := func(p string) []any { return []any{map[string]string{"path": p}} }
		json.NewEncoder(w).Encode(map[string]any{"MediaContainer": map[string]any{"Directory": []any{
			map[string]any{"key": "1", "type": "show", "Location": loc("/data/tv")},
			map[string]any{"key": "2", "type": "movie", "Location": loc("/data/movies/")},
			map[string]any{"key": "3", "type": "artist", "Location": loc("/data/music")},
		}}})
	}))
	defer pms.Close()
	f := &fakeTunarr{enabled: map[string]bool{}}
	tunarr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-Plex-Port", port(pms))
		f.ServeHTTP(w, r)
	}))
	defer tunarr.Close()
	on := true
	stk.UpdateService(ctx, "tunarr", &on, map[string]string{"port_8000": port(tunarr)})
	stk.UpdateGlobal(ctx, map[string]string{"plex_host": "127.0.0.1", "plex_port": port(pms)})
	r, err := w.start(ctx, func(_ context.Context, rel string) string { return rel })
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := r.wireTunarr(ctx, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if strings.Join(f.puts, ",") != "m,t" {
		t.Errorf("turned on %v\n%s", f.puts, out.String())
	}
	f.enabled = map[string]bool{"music": true}
	f.puts = nil
	if err := r.wireTunarr(ctx, &out); err != nil || f.puts != nil {
		t.Errorf("changed the user's choice: %v %v", err, f.puts)
	}
}

// The self-heal job turns on a tuner's new channels once the guide has
// them, keeping channels turned off in Plex off, and doesn't read the guide
// every minute for a channel it lacks.
func TestHealChannels(t *testing.T) {
	w, stk, _ := newTestWirer(t, &recDocker{})
	ctx := context.Background()
	f := &fakePlex{channels: []string{"7", "8"}, guide: []string{"7", "8"}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	tunarr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"number":7}]`))
	}))
	defer tunarr.Close()
	on := true
	stk.UpdateService(ctx, "tunarr", &on, map[string]string{"port_8000": port(tunarr)})
	stk.UpdateGlobal(ctx, map[string]string{"plex_host": "127.0.0.1", "plex_port": port(srv), "lan_ip": "127.0.0.1"})
	var out bytes.Buffer
	if err := w.RegisterLiveTV(ctx, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	// The user turns 8 off in Plex; Tunarr gets 9, in the guide, and 10, not.
	f.mappings[slices.IndexFunc(f.mappings, func(m any) bool { return m.(map[string]any)["deviceIdentifier"] == "8" })].(map[string]any)["enabled"] = "0"
	f.channels, f.guide = []string{"7", "8", "9", "10"}, []string{"7", "8", "9"}
	var notes []string
	note := func(app, msg string, ok bool) { notes = append(notes, app+": "+msg) }
	r, _ := w.start(ctx, nil)
	r.healChannels(ctx, note)
	if !strings.Contains(f.mapped, "channelsEnabled=7%2C9&") && !strings.HasSuffix(f.mapped, "channelsEnabled=7%2C9") {
		t.Errorf("channel map %q: want 7 and 9 on, 8 kept off", f.mapped)
	}
	if !strings.Contains(f.mapped, "channelMapping%5B8%5D=8") {
		t.Errorf("channel map %q dropped 8's mapping", f.mapped)
	}
	if strings.Join(notes, "|") != "Tunarr: turned on 1 new channel in Plex" {
		t.Errorf("notes = %v", notes)
	}
	// 10 isn't in the guide: the next rounds don't read it again.
	f.calls, notes = nil, nil
	r.healChannels(ctx, note)
	r.healChannels(ctx, note)
	if n := strings.Count(strings.Join(f.calls, "\n"), "lineupchannels"); n != 1 || notes != nil {
		t.Errorf("read the guide %d times, notes %v", n, notes)
	}
}

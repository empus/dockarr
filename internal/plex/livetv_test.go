package plex

import "testing"

func TestXMLTVLineup(t *testing.T) {
	got := XMLTVLineup("http://192.168.1.5:9191/output/epg?cachedlogos=false", "Dispatcharr")
	want := "lineup://tv.plex.providers.epg.xmltv/http%3A%2F%2F192.168.1.5%3A9191%2Foutput%2Fepg%3Fcachedlogos%3Dfalse#Dispatcharr"
	if got != want {
		t.Errorf("got %s", got)
	}
}

// Channels pair by number, whether the guide gives it as the identifier or
// the channel's number (Plex reads Tunarr's from its guide's display names);
// ones the guide lacks stay off. Tunarr's placeholder (tuner channel 1, guide
// C0.0.tunarr.com) matches nothing.
func TestMatchChannels(t *testing.T) {
	device := []DeviceChannel{{Key: "7", Identifier: "7"}, {Key: "900", Identifier: "900"}, {Key: "5", Identifier: "5"}, {Key: "1", Identifier: "1"}}
	tunarr := GuideChannel{Key: "C7.55.tunarr.com", Identifier: "7", Number: "7"}
	guide := []GuideChannel{
		{Key: "C17.56.tunarr.com", Identifier: "17", Number: "17"},
		tunarr,
		{Key: "studio", Identifier: "x", Number: "900"},
		{Key: "C0.0.tunarr.com", Identifier: "C0.0.tunarr.com", Number: "C0.0.tunarr.com"},
	}
	m := MatchChannels(device, guide)
	if len(m) != 2 || m["7"] != tunarr || m["900"].Key != "studio" {
		t.Errorf("got %+v", m)
	}
}

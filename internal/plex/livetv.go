package plex

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// Live TV: Plex's own web app adds a tuner (an HDHomeRun-style device such
// as Tunarr or Dispatcharr) and its XMLTV guide through these endpoints. They
// need Plex Pass. dockarr only adds and updates tuners, never removes them:
// removing a DVR while its tuner is running can hang Plex's Live TV until
// Plex restarts.

// Device is a tuner Plex knows.
type Device struct {
	Key      string    `json:"key"`
	UUID     string    `json:"uuid"`
	URI      string    `json:"uri"`
	Status   string    `json:"status"` // "alive" while Plex reaches it
	Make     string    `json:"make"`
	Mappings []Mapping `json:"ChannelMapping"`
}

// Mapping is a tuner channel's guide channel in Plex, on or off.
type Mapping struct {
	DeviceID   string `json:"deviceIdentifier"` // the tuner channel
	ChannelKey string `json:"channelKey"`       // the guide channel's key
	LineupID   string `json:"lineupIdentifier"` // and its identifier
	Enabled    string `json:"enabled"`          // "1" when on
}

// DVR is a tuner with its guide.
type DVR struct {
	Key     string   `json:"key"`
	Lineup  string   `json:"lineup"`
	Title   string   `json:"lineupTitle"`
	Devices []Device `json:"Device"`
	// Plex also lists the guide as Lineup, an array. encoding/json matches
	// keys case-insensitively, so without this field it would land in Lineup
	// above and fail; with it, each key goes to its exact match.
	Guides []struct {
		ID string `json:"id"`
	} `json:"Lineup"`
}

// DeviceChannel is a channel a tuner offers.
type DeviceChannel struct {
	Key        string `json:"key"`
	Identifier string `json:"identifier"` // its number
	Name       string `json:"name"`
}

// GuideChannel is a channel in a guide.
type GuideChannel struct {
	Key        string `json:"key"`        // the XMLTV channel ID
	Identifier string `json:"identifier"` // its number
	Number     string `json:"channelVcn"`
	Title      string `json:"title"`
}

// XMLTVLineup is the guide Plex reads from an XMLTV URL, named title.
func XMLTVLineup(guideURL, title string) string {
	return "lineup://tv.plex.providers.epg.xmltv/" + url.QueryEscape(guideURL) + "#" + url.PathEscape(title)
}

// DVRs lists the tuners with their guides.
func (p *PMS) DVRs(ctx context.Context) ([]DVR, error) {
	var out struct {
		MediaContainer struct{ Dvr []DVR }
	}
	err := p.call(ctx, http.MethodGet, "/livetv/dvrs", nil, &out)
	return out.MediaContainer.Dvr, err
}

// DVR returns one DVR, with its devices' channel mappings.
func (p *PMS) DVR(ctx context.Context, key string) (DVR, error) {
	var out struct {
		MediaContainer struct{ Dvr []DVR }
	}
	if err := p.call(ctx, http.MethodGet, "/livetv/dvrs/"+url.PathEscape(key), nil, &out); err != nil {
		return DVR{}, err
	}
	if len(out.MediaContainer.Dvr) == 0 {
		return DVR{}, fmt.Errorf("Plex has no DVR %s", key)
	}
	return out.MediaContainer.Dvr[0], nil
}

// AddDevice adds a tuner by its address (Plex reads its discover.json), or
// returns it if Plex has it already.
func (p *PMS) AddDevice(ctx context.Context, uri string) (Device, error) {
	var out struct {
		MediaContainer struct{ Device []Device }
	}
	if err := p.call(ctx, http.MethodPost, "/media/grabbers/devices", url.Values{"uri": {uri}}, &out); err != nil {
		return Device{}, err
	}
	if len(out.MediaContainer.Device) == 0 {
		return Device{}, fmt.Errorf("Plex found no tuner at %s", uri)
	}
	return out.MediaContainer.Device[0], nil
}

// AddDVR creates a DVR for a device, with a guide (see XMLTVLineup).
func (p *PMS) AddDVR(ctx context.Context, device Device, lineup string) (DVR, error) {
	var out struct {
		MediaContainer struct{ Dvr []DVR }
	}
	q := url.Values{"device": {device.UUID}, "lineup": {lineup}, "language": {"eng"}}
	if err := p.call(ctx, http.MethodPost, "/livetv/dvrs", q, &out); err != nil {
		return DVR{}, err
	}
	if len(out.MediaContainer.Dvr) == 0 {
		return DVR{}, fmt.Errorf("Plex didn't create the DVR")
	}
	return out.MediaContainer.Dvr[0], nil
}

// ReloadGuide has Plex read a DVR's guide again.
func (p *PMS) ReloadGuide(ctx context.Context, dvrKey string) error {
	return p.call(ctx, http.MethodPost, "/livetv/dvrs/"+url.PathEscape(dvrKey)+"/reloadGuide", nil, nil)
}

// DeviceChannels lists the channels a tuner offers.
func (p *PMS) DeviceChannels(ctx context.Context, deviceKey string) ([]DeviceChannel, error) {
	var out struct {
		MediaContainer struct{ DeviceChannel []DeviceChannel }
	}
	err := p.call(ctx, http.MethodGet, "/media/grabbers/devices/"+url.PathEscape(deviceKey)+"/channels", nil, &out)
	return out.MediaContainer.DeviceChannel, err
}

// GuideChannels lists the channels in a guide.
func (p *PMS) GuideChannels(ctx context.Context, lineup string) ([]GuideChannel, error) {
	var out struct {
		MediaContainer struct {
			Lineup []struct{ Channel []GuideChannel }
		}
	}
	err := p.call(ctx, http.MethodGet, "/livetv/epg/lineupchannels", url.Values{"lineup": {lineup}}, &out)
	var all []GuideChannel
	for _, l := range out.MediaContainer.Lineup {
		all = append(all, l.Channel...)
	}
	return all, err
}

// MapChannels sets a tuner's channel map in Plex: each tuner channel's
// guide channel (by device channel key), with the ones in on turned on and
// the rest off. Plex's own app sends the whole map, so to holds every
// mapped channel, not only the ones changing.
func (p *PMS) MapChannels(ctx context.Context, deviceKey string, to map[string]GuideChannel, on []string) error {
	q := url.Values{}
	for k, g := range to {
		q.Set("channelMapping["+k+"]", g.Identifier)
		q.Set("channelMappingByKey["+k+"]", g.Key)
	}
	slices.Sort(on)
	q.Set("channelsEnabled", strings.Join(on, ","))
	return p.call(ctx, http.MethodPut, "/media/grabbers/devices/"+url.PathEscape(deviceKey)+"/channelmap", q, nil)
}

// MatchChannels pairs each tuner channel with the guide channel of the same
// number, by device channel key. The guide gives the number as its
// identifier or channel number.
func MatchChannels(device []DeviceChannel, guide []GuideChannel) map[string]GuideChannel {
	out := map[string]GuideChannel{}
	for _, d := range device {
		for _, g := range guide {
			if d.Identifier != "" && (g.Identifier == d.Identifier || g.Number == d.Identifier) {
				out[d.Key] = g
				break
			}
		}
	}
	return out
}

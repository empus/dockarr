package plex

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Tag is one of an item's genres, directors or cast.
type Tag struct {
	Tag string `json:"tag"`
}

// Media is one version of an item's file.
type Media struct {
	VideoResolution string `json:"videoResolution"`
	VideoCodec      string `json:"videoCodec"`
	AudioCodec      string `json:"audioCodec"`
	AudioChannels   int    `json:"audioChannels"`
	Container       string `json:"container"`
	Bitrate         int    `json:"bitrate"` // kbit/s
	Parts           []struct {
		Size int64 `json:"size"`
	} `json:"Part"`
}

// Metadata is a library item: a movie, show, season, episode, artist, album,
// track or photo. Which fields are set depends on its type.
type Metadata struct {
	RatingKey            string  `json:"ratingKey"`
	Type                 string  `json:"type"`
	Title                string  `json:"title"`
	ParentTitle          string  `json:"parentTitle"`
	GrandparentTitle     string  `json:"grandparentTitle"`
	ParentRatingKey      string  `json:"parentRatingKey"`
	GrandparentRatingKey string  `json:"grandparentRatingKey"`
	Index                int     `json:"index"`
	ParentIndex          int     `json:"parentIndex"`
	Summary              string  `json:"summary"`
	Tagline              string  `json:"tagline"`
	Year                 int     `json:"year"`
	Thumb                string  `json:"thumb"`
	ParentThumb          string  `json:"parentThumb"`
	GrandparentThumb     string  `json:"grandparentThumb"`
	Duration             int64   `json:"duration"` // milliseconds
	ContentRating        string  `json:"contentRating"`
	Studio               string  `json:"studio"`
	Aired                string  `json:"originallyAvailableAt"` // YYYY-MM-DD
	AddedAt              int64   `json:"addedAt"`
	Rating               float64 `json:"rating"`
	RatingImage          string  `json:"ratingImage"`
	AudienceRating       float64 `json:"audienceRating"`
	AudienceRatingImage  string  `json:"audienceRatingImage"`
	Library              string  `json:"librarySectionTitle"`
	ChildCount           int     `json:"childCount"`
	LeafCount            int     `json:"leafCount"`
	ViewedLeafCount      int     `json:"viewedLeafCount"`
	Genres               []Tag   `json:"Genre"`
	Directors            []Tag   `json:"Director"`
	Roles                []Tag   `json:"Role"`
	GUIDs                []struct {
		ID string `json:"id"`
	} `json:"Guid"`
	Media []Media `json:"Media"`
	// Plex also sends "guid" (its own ID, a string) and "Rating" (a list).
	// Go matches JSON names regardless of case, so without fields of their
	// own they'd land in Guid and rating, and fail to decode.
	PlexGUID string     `json:"guid"`
	Ratings  []struct{} `json:"Rating"`
}

// IDs returns the item's IDs in other databases, by scheme: tvdb, tmdb, imdb.
func (m Metadata) IDs() map[string]string {
	out := map[string]string{}
	for _, g := range m.GUIDs {
		if scheme, id, ok := strings.Cut(g.ID, "://"); ok && id != "" {
			out[scheme] = id
		}
	}
	return out
}

// Metadata returns a library item by its rating key, with its IDs in other
// databases.
func (p *PMS) Metadata(ctx context.Context, key string) (Metadata, error) {
	var out struct {
		MediaContainer struct{ Metadata []Metadata }
	}
	if err := p.call(ctx, http.MethodGet, "/library/metadata/"+url.PathEscape(key), url.Values{"includeGuids": {"1"}}, &out); err != nil {
		return Metadata{}, err
	}
	if len(out.MediaContainer.Metadata) == 0 {
		return Metadata{}, ErrNotFound
	}
	return out.MediaContainer.Metadata[0], nil
}

// Children returns a show's seasons or a season's episodes.
func (p *PMS) Children(ctx context.Context, key string) ([]Metadata, error) {
	var out struct {
		MediaContainer struct{ Metadata []Metadata }
	}
	err := p.call(ctx, http.MethodGet, "/library/metadata/"+url.PathEscape(key)+"/children", nil, &out)
	return out.MediaContainer.Metadata, err
}

// Search finds library items whose title matches query, of every type.
func (p *PMS) Search(ctx context.Context, query string) ([]Metadata, error) {
	var out struct {
		MediaContainer struct {
			Hub []struct {
				Metadata []Metadata
			}
		}
	}
	if err := p.call(ctx, http.MethodGet, "/hubs/search", url.Values{"query": {query}, "limit": {"10"}}, &out); err != nil {
		return nil, err
	}
	var all []Metadata
	for _, h := range out.MediaContainer.Hub {
		all = append(all, h.Metadata...)
	}
	return all, nil
}

// Photo returns a library image (e.g. an item's thumb path) resized to fit
// width × height.
func (p *PMS) Photo(ctx context.Context, path string, width, height int) ([]byte, string, error) {
	q := url.Values{"url": {path}, "width": {strconv.Itoa(width)}, "height": {strconv.Itoa(height)},
		"minSize": {"1"}, "upscale": {"1"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL+"/photo/:/transcode?"+q.Encode(), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("X-Plex-Token", p.Token)
	res, err := p.HTTP.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	kind := res.Header.Get("Content-Type")
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(kind, "image/") {
		return nil, "", fmt.Errorf("Plex image: HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	return data, kind, err
}

// WebURL is the item's page in the server's own web app, on the LAN.
func (p *PMS) WebURL(machineID, key string) string {
	return p.URL + "/web/index.html#!/server/" + url.PathEscape(machineID) + "/details?key=" +
		url.QueryEscape("/library/metadata/"+key)
}

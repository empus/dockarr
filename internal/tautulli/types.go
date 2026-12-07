package tautulli

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// Num is a number Tautulli may send as a number, a numeric string, "" or
// null (e.g. rating_key and users_watched vary by command).
type Num float64

func (n *Num) UnmarshalJSON(b []byte) error {
	b = bytes.Trim(b, `"`)
	f, err := strconv.ParseFloat(string(b), 64)
	if err != nil {
		f = 0 // "", null and the like
	}
	*n = Num(f)
	return nil
}

// Text is a string Tautulli may send as a number or null.
type Text string

func (t *Text) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*t = Text(s)
		return nil
	}
	if string(b) == "null" {
		*t = ""
		return nil
	}
	*t = Text(b)
	return nil
}

// Play is one row of Tautulli's history: a play, or with grouping on,
// consecutive plays of the same item.
type Play struct {
	ID               Num  `json:"row_id" doc:"The history row"`
	Started          Num  `json:"started" doc:"Unix time"`
	Stopped          Num  `json:"stopped" doc:"Unix time"`
	PlaySeconds      Num  `json:"play_duration" doc:"Time watched, without pauses"`
	PausedSeconds    Num  `json:"paused_counter"`
	UserID           Num  `json:"user_id"`
	User             Text `json:"friendly_name"`
	Platform         Text `json:"platform"`
	Product          Text `json:"product"`
	Player           Text `json:"player"`
	Location         Text `json:"location" doc:"lan or wan"`
	Live             Num  `json:"live"`
	MediaType        Text `json:"media_type" doc:"movie, episode, track, …"`
	RatingKey        Num  `json:"rating_key"`
	FullTitle        Text `json:"full_title"`
	Title            Text `json:"title"`
	ParentTitle      Text `json:"parent_title"`
	GrandparentTitle Text `json:"grandparent_title"`
	MediaIndex       Num  `json:"media_index"`
	ParentMediaIndex Num  `json:"parent_media_index"`
	Year             Num  `json:"year"`
	Thumb            Text `json:"thumb" doc:"Plex image path, for /api/stats/image"`
	Decision         Text `json:"transcode_decision" doc:"direct play, copy or transcode"`
	PercentComplete  Num  `json:"percent_complete"`
	WatchedStatus    Num  `json:"watched_status" doc:"1 watched, 0.5 partly, 0 not"`
}

// Card is one of Tautulli's home statistics: a top list such as the most
// watched movies or the most active users.
type Card struct {
	ID    string    `json:"stat_id" doc:"e.g. top_movies, popular_tv, top_users, most_concurrent"`
	Title string    `json:"stat_title"`
	Rows  []CardRow `json:"rows"`
}

// CardRow is one entry of a Card. Which fields are set depends on the card.
type CardRow struct {
	Title            Text `json:"title"`
	GrandparentTitle Text `json:"grandparent_title,omitempty"`
	Year             Num  `json:"year,omitempty"`
	Plays            Num  `json:"total_plays"`
	Seconds          Num  `json:"total_duration,omitempty"`
	Users            Num  `json:"users_watched,omitempty"`
	LastPlay         Num  `json:"last_play,omitempty" doc:"Unix time"`
	RatingKey        Num  `json:"rating_key,omitempty"`
	Thumb            Text `json:"thumb,omitempty"`
	GrandparentThumb Text `json:"grandparent_thumb,omitempty"`
	MediaType        Text `json:"media_type,omitempty"`
	User             Text `json:"friendly_name,omitempty"`
	UserID           Num  `json:"user_id,omitempty"`
	UserThumb        Text `json:"user_thumb,omitempty"`
	Platform         Text `json:"platform,omitempty"`
	Section          Text `json:"section_name,omitempty"`
	SectionType      Text `json:"section_type,omitempty"`
	Count            Num  `json:"count,omitempty" doc:"most_concurrent: the number of streams"`
	Started          Text `json:"started,omitempty" doc:"most_concurrent: when"`
}

// User is a Plex user Tautulli knows, with all-time totals.
type User struct {
	ID         Num  `json:"user_id"`
	Name       Text `json:"friendly_name"`
	Username   Text `json:"username"`
	Thumb      Text `json:"user_thumb"`
	Plays      Num  `json:"plays"`
	Seconds    Num  `json:"duration"`
	LastSeen   Num  `json:"last_seen" doc:"Unix time"`
	LastPlayed Text `json:"last_played"`
	Platform   Text `json:"platform"`
	Player     Text `json:"player"`
	IsActive   Num  `json:"is_active"`
}

// Library is a Plex library section with its totals.
type Library struct {
	ID         Num  `json:"section_id"`
	Name       Text `json:"section_name"`
	Type       Text `json:"section_type" doc:"movie, show, artist, photo"`
	Count      Num  `json:"count" doc:"Movies, shows or artists"`
	Parents    Num  `json:"parent_count" doc:"Seasons or albums"`
	Children   Num  `json:"child_count" doc:"Episodes or tracks"`
	Plays      Num  `json:"plays"`
	Seconds    Num  `json:"duration"`
	LastPlayed Text `json:"last_played"`
	LastPlay   Num  `json:"last_accessed" doc:"Unix time"`
	Thumb      Text `json:"thumb"`
}

// Session is a stream playing now.
type Session struct {
	Key              Text `json:"session_key"`
	RatingKey        Num  `json:"rating_key" doc:"The item in Plex"`
	Live             Num  `json:"live" doc:"1 for live TV"`
	User             Text `json:"friendly_name"`
	UserThumb        Text `json:"user_thumb"`
	MediaType        Text `json:"media_type"`
	FullTitle        Text `json:"full_title"`
	Title            Text `json:"title"`
	GrandparentTitle Text `json:"grandparent_title"`
	ParentMediaIndex Num  `json:"parent_media_index"`
	MediaIndex       Num  `json:"media_index"`
	Year             Num  `json:"year"`
	Thumb            Text `json:"thumb"`
	GrandparentThumb Text `json:"grandparent_thumb"`
	State            Text `json:"state" doc:"playing, paused or buffering"`
	Progress         Num  `json:"progress_percent"`
	ViewOffset       Num  `json:"view_offset" doc:"Milliseconds"`
	Duration         Num  `json:"duration" doc:"Milliseconds"`
	Player           Text `json:"player"`
	Platform         Text `json:"platform"`
	Product          Text `json:"product"`
	Decision         Text `json:"transcode_decision"`
	Quality          Text `json:"quality_profile"`
	Resolution       Text `json:"stream_video_full_resolution"`
	Bandwidth        Num  `json:"bandwidth" doc:"kbit/s"`
	Location         Text `json:"location"`
}

// Activity is what Plex is streaming now.
type Activity struct {
	Streams      Num       `json:"stream_count"`
	DirectPlay   Num       `json:"stream_count_direct_play"`
	DirectStream Num       `json:"stream_count_direct_stream"`
	Transcode    Num       `json:"stream_count_transcode"`
	Bandwidth    Num       `json:"total_bandwidth" doc:"kbit/s"`
	LAN          Num       `json:"lan_bandwidth" doc:"kbit/s"`
	WAN          Num       `json:"wan_bandwidth" doc:"kbit/s"`
	Sessions     []Session `json:"sessions"`
}

package model

import (
	"strconv"
	"time"

	"github.com/dta32/dta32-site-backend/helper"
)

// ListenSubmission is a ListenBrainz POST /1/submit-listens body, as sent by Pano Scrobbler on
// Android. See https://listenbrainz.readthedocs.io/en/latest/users/json.html
type ListenSubmission struct {
	ListenType string     `json:"listen_type"` // single | playing_now | import
	Payload    []LBListen `json:"payload"`
}

type LBListen struct {
	ListenedAt    *int64          `json:"listened_at"` // Unix seconds; absent for playing_now
	TrackMetadata LBTrackMetadata `json:"track_metadata"`
}

type LBTrackMetadata struct {
	ArtistName     string           `json:"artist_name"`
	TrackName      string           `json:"track_name"`
	ReleaseName    string           `json:"release_name"`
	AdditionalInfo LBAdditionalInfo `json:"additional_info"`
}

// LBAdditionalInfo keeps only the optional fields we use; the rest is ignored.
type LBAdditionalInfo struct {
	DurationMs        *float64 `json:"duration_ms"`
	Duration          *float64 `json:"duration"` // seconds
	ReleaseArtistName string   `json:"release_artist_name"`
}

// DurationMs is the track length in ms, or 0 when unknown or implausible.
func (m LBTrackMetadata) DurationMs() int {
	ms := 0.0
	switch ai := m.AdditionalInfo; {
	case ai.DurationMs != nil:
		ms = *ai.DurationMs
	case ai.Duration != nil:
		ms = *ai.Duration * 1000
	}
	if ms <= 0 || ms >= float64(24*time.Hour/time.Millisecond) {
		return 0
	}
	return int(ms)
}

// ListenClientID is a deterministic id for a ListenBrainz listen, so a client retrying a
// submission never stores the same play twice.
func ListenClientID(artist, title string, listenedAt int64) string {
	return seededUUID("listenbrainz|" + helper.ArtistKey(artist) + "|" + helper.TitleKey(title) + "|" + strconv.FormatInt(listenedAt, 10))
}

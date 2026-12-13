package model

import (
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/dta32/dta32-site-backend/helper"
)

// ScrobbleTrack is one play or now-playing track as sent to Last.fm (track.scrobble /
// track.updateNowPlaying), using the spellings the client originally reported.
type ScrobbleTrack struct {
	Artist      string
	Title       string
	Album       string
	AlbumArtist string
	DurationMs  int
	PlayedAt    time.Time // scrobble only
}

// OutboxItem is one pending row of music_lastfm_outbox.
type OutboxItem struct {
	ListenID int64
	Track    ScrobbleTrack
}

// LastFMMaxAge: Last.fm rejects scrobbles older than 14 days; keep a day of margin.
const LastFMMaxAge = 13 * 24 * time.Hour

// LiveScrobble is one play reported by Apple Music Presence (POST /v3/music/scrobbles).
type LiveScrobble struct {
	ClientID    string    `json:"client_id"`
	Artist      string    `json:"artist"`
	Title       string    `json:"title"`
	Album       string    `json:"album,omitempty"`
	AlbumArtist string    `json:"album_artist,omitempty"`
	DurationMs  int       `json:"duration_ms,omitempty"`
	PlayedAt    time.Time `json:"played_at"`
	PlayedMs    *int      `json:"played_ms,omitempty"`
	AppleID     string    `json:"apple_id,omitempty"`
}

type ScrobbleResult struct {
	ClientID string `json:"client_id"`
	Status   string `json:"status"` // accepted | duplicate
	TrackID  int64  `json:"-"`
}

// LibraryItem is one song from an iOS Shortcuts "Find Music" snapshot, after lenient parsing
// (service.ParseLibraryItem).
type LibraryItem struct {
	Title       string
	Artist      string
	Album       string
	AlbumArtist string
	DurationMs  int
	PlayCount   int
	LastPlayed  time.Time // roughly when the last play ENDED
}

// Key identifies a library song across snapshots (no persistent ID is exposed to Shortcuts).
func (it LibraryItem) Key() string {
	return helper.ArtistKey(it.Artist) + "|" + helper.TitleKey(it.Title) + "|" + helper.AlbumKey(it.Album)
}

// PlayedAt is the estimated start: last played minus the song's length.
func (it LibraryItem) PlayedAt() time.Time {
	return it.LastPlayed.Add(-time.Duration(it.DurationMs) * time.Millisecond).UTC()
}

// ClientID is a deterministic UUID-shaped id for (song, last played), so a replayed snapshot
// can never insert the same play twice even if the state table were lost.
func (it LibraryItem) ClientID() string {
	return seededUUID("ios_library|" + it.Key() + "|" + it.LastPlayed.UTC().Format(time.RFC3339))
}

// seededUUID is a UUID-shaped hash of seed, for sources whose plays carry no id of their own.
func seededUUID(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	b := sum[:16]
	b[6] = (b[6] & 0x0f) | 0x50 // version 5-style
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122 variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// CoverWindow is how far from an iPhone play's estimated start another source's listen of the
// same track may be and still count as the same play (iCloud copies Mac plays to the library).
func CoverWindow(durationMs int) time.Duration {
	return time.Duration(durationMs)*time.Millisecond + 2*time.Minute
}

// LibraryInput pairs a parsed item with its position in the request.
type LibraryInput struct {
	Index int
	Item  LibraryItem
}

// LibrarySyncResult is the per-item outcome of POST /v3/music/library-sync.
type LibrarySyncResult struct {
	Index  int    `json:"index"`
	Status string `json:"status"` // accepted | duplicate | covered | invalid
	Error  string `json:"error,omitempty"`
}

type LibrarySyncTotals struct {
	Accepted          int `json:"accepted"`
	Duplicate         int `json:"duplicate"`
	Covered           int `json:"covered"`
	Invalid           int `json:"invalid"`
	ExtraPlaysDropped int `json:"extra_plays_dropped"`
}

// EnrichItem is a track waiting for an iTunes lookup.
type EnrichItem struct {
	ID     int64
	Artist string
	Title  string
}

// DedupeRow is the slice of a listen that dedupe needs. Rows already marked as duplicates
// are not passed in; their winners are, so new imports can still attach to them.
type DedupeRow struct {
	ID        int64
	Source    Source
	PlayedAt  time.Time
	Artist    string // artist key
	TitleKey  string
	HasMBID   bool
	ArtistSet map[string]struct{} // filled by service.Dedupe
}

// DedupeMark says Loser is the same play as Winner.
type DedupeMark struct {
	Loser, Winner int64
}

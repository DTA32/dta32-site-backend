package model

import (
	"encoding/json"
	"time"
)

type Source string

const (
	SourceAppleMusic Source = "apple_music"
	SourceIOSLibrary Source = "ios_library"
	SourceSpotify    Source = "spotify"
	SourceLastFM     Source = "lastfm"
)

// Precedence decides which row survives when dedupe links plays from different sources.
// Lower wins: Apple Music Presence reports a live play with real listened time; an iOS library
// snapshot has an exact time but no listened time; Spotify knows listened time; Last.fm neither.
func (s Source) Precedence() int {
	switch s {
	case SourceAppleMusic:
		return 0
	case SourceIOSLibrary:
		return 1
	case SourceSpotify:
		return 2
	default:
		return 3
	}
}

// Listen is one play as it is written to the listens table.
type Listen struct {
	PlayedAt    time.Time // start of play, UTC
	Artist      string
	Title       string
	Album       string // "" = null
	AlbumArtist string // "" = null
	ArtistKey   string
	TitleKey    string
	AlbumKey    string // "" = null
	DurationMs  *int
	PlayedMs    *int
	Source      Source
	SourceRef   string // "" = null
	MBID        string // "" = null
	Private     bool
	Raw         json.RawMessage
}

// ArtworkSeed is an image URL found in an import, cached in track_meta until iTunes enrichment runs.
type ArtworkSeed struct {
	ArtistKey  string
	TitleKey   string
	ArtworkURL string
}

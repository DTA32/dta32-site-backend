package importer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/model"
)

type spotifyPlay struct {
	TS            string  `json:"ts"`
	MsPlayed      int     `json:"ms_played"`
	TrackName     *string `json:"master_metadata_track_name"`
	ArtistName    *string `json:"master_metadata_album_artist_name"`
	AlbumName     *string `json:"master_metadata_album_album_name"`
	TrackURI      *string `json:"spotify_track_uri"`
	ReasonEnd     string  `json:"reason_end"`
	IncognitoMode bool    `json:"incognito_mode"`
}

// SpotifyFiles lists the audio history files in an Extended Streaming History folder.
// Video and podcast-only files are ignored.
func SpotifyFiles(dir string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "Streaming_History_Audio_*.json"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no Streaming_History_Audio_*.json in %s", dir)
	}
	sort.Strings(files)
	return files, nil
}

// ReadSpotify streams every play from the given files. No minimum duration (decision D12):
// any row with a track name is a play. Rows without one are podcasts/audiobooks and are counted
// as skipped. Spotify's ts is when playback ENDED, so played_at = ts - ms_played.
func ReadSpotify(files []string, emit func(model.Listen) error) (Stats, error) {
	st := NewStats()
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			return st, err
		}
		err = decodeArray(fh, func(raw json.RawMessage) error {
			var p spotifyPlay
			if err := json.Unmarshal(raw, &p); err != nil {
				return fmt.Errorf("%s: %w", filepath.Base(f), err)
			}
			if p.TrackName == nil || *p.TrackName == "" || p.ArtistName == nil || *p.ArtistName == "" {
				st.Skipped["podcast/audiobook/no metadata"]++
				return nil
			}
			end, err := time.Parse(time.RFC3339, p.TS)
			if err != nil {
				return fmt.Errorf("%s: ts %q: %w", filepath.Base(f), p.TS, err)
			}
			l := model.Listen{
				PlayedAt:    end.UTC(),
				Artist:      *p.ArtistName,
				Title:       *p.TrackName,
				AlbumArtist: *p.ArtistName,
				ArtistKey:   helper.ArtistKey(*p.ArtistName),
				TitleKey:    helper.TitleKey(*p.TrackName),
				Source:      model.SourceSpotify,
				Private:     p.IncognitoMode,
				Raw:         raw,
			}
			// A handful of export rows carry garbage negative ms_played: keep the play, treat the
			// listened time as unknown and use ts as the start.
			if p.MsPlayed >= 0 {
				played := p.MsPlayed
				l.PlayedMs = &played
				l.PlayedAt = end.Add(-time.Duration(played) * time.Millisecond).UTC()
			} else {
				st.Skipped["negative ms_played (kept, time unknown)"]++
			}
			if p.AlbumName != nil {
				l.Album = *p.AlbumName
				l.AlbumKey = helper.AlbumKey(*p.AlbumName)
			}
			if p.TrackURI != nil {
				l.SourceRef = *p.TrackURI
			}
			st.add(l)
			return emit(l)
		})
		fh.Close()
		if err != nil {
			return st, err
		}
	}
	return st, nil
}

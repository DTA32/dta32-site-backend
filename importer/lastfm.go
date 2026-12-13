package importer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/model"
)

// Last.fm's "no image" placeholder; never cache it as artwork.
const lastfmBlankImage = "2a96cbd8b46e442fc41c2b86b821562f"

type lfText struct {
	MBID string `json:"mbid"`
	Text string `json:"#text"`
}

type lfTrack struct {
	Artist lfText `json:"artist"`
	Album  lfText `json:"album"`
	Name   string `json:"name"`
	MBID   string `json:"mbid"`
	URL    string `json:"url"`
	Image  []struct {
		Size string `json:"size"`
		Text string `json:"#text"`
	} `json:"image"`
	Attr *struct {
		NowPlaying string `json:"nowplaying"`
	} `json:"@attr"`
	Date *struct {
		UTS string `json:"uts"`
	} `json:"date"`
}

type lfPage struct {
	// An array normally, but a single object when a page holds exactly one track.
	Track json.RawMessage `json:"track"`
}

// ReadLastFM streams a Last.fm export: a JSON array of user.getrecenttracks pages.
// The "now playing" entry repeated at the top of each page is skipped. date.uts is the
// start of play, to the second.
func ReadLastFM(path string, emit func(model.Listen) error, seed func(model.ArtworkSeed)) (Stats, error) {
	st := NewStats()
	fh, err := os.Open(path)
	if err != nil {
		return st, err
	}
	defer fh.Close()

	err = decodeArray(fh, func(rawPage json.RawMessage) error {
		var page lfPage
		if err := json.Unmarshal(rawPage, &page); err != nil {
			return err
		}
		var tracks []json.RawMessage
		switch t := bytes.TrimSpace(page.Track); {
		case len(t) == 0 || bytes.Equal(t, []byte("null")):
			return nil
		case t[0] == '{':
			tracks = []json.RawMessage{t}
		default:
			if err := json.Unmarshal(t, &tracks); err != nil {
				return err
			}
		}
		for _, raw := range tracks {
			var tr lfTrack
			if err := json.Unmarshal(raw, &tr); err != nil {
				return err
			}
			if tr.Attr != nil && tr.Attr.NowPlaying == "true" {
				st.Skipped["now playing entry"]++
				continue
			}
			if tr.Date == nil || tr.Name == "" || tr.Artist.Text == "" {
				st.Skipped["no date/title/artist"]++
				continue
			}
			uts, err := strconv.ParseInt(tr.Date.UTS, 10, 64)
			if err != nil {
				return fmt.Errorf("uts %q: %w", tr.Date.UTS, err)
			}
			l := model.Listen{
				PlayedAt:  time.Unix(uts, 0).UTC(),
				Artist:    tr.Artist.Text,
				Title:     tr.Name,
				ArtistKey: helper.ArtistKey(tr.Artist.Text),
				TitleKey:  helper.TitleKey(tr.Name),
				Source:    model.SourceLastFM,
				SourceRef: tr.URL,
				MBID:      tr.MBID,
				Raw:       stripImages(raw),
			}
			if tr.Album.Text != "" {
				l.Album = tr.Album.Text
				l.AlbumKey = helper.AlbumKey(tr.Album.Text)
			}
			if seed != nil {
				for _, img := range tr.Image {
					if img.Size == "extralarge" && img.Text != "" && !strings.Contains(img.Text, lastfmBlankImage) {
						seed(model.ArtworkSeed{ArtistKey: l.ArtistKey, TitleKey: l.TitleKey, ArtworkURL: img.Text})
					}
				}
			}
			st.add(l)
			if err := emit(l); err != nil {
				return err
			}
		}
		return nil
	})
	return st, err
}

// stripImages drops the four image URLs from the stored raw record; they are ~70% of each
// record's size and the useful one is cached in track_meta.
func stripImages(raw json.RawMessage) json.RawMessage {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return raw
	}
	delete(m, "image")
	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return out
}

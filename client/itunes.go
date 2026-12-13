// Package client talks to external services: iTunes Search and the Last.fm API.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/dta32/dta32-site-backend/helper"
)

// ErrRateLimited means iTunes answered 403/429; back off for a while.
var ErrRateLimited = errors.New("itunes: rate limited")

type ITunes struct {
	HTTP    *http.Client
	Country string
}

func NewITunes() *ITunes {
	return &ITunes{HTTP: &http.Client{Timeout: 10 * time.Second}, Country: "ID"}
}

type ITunesMatch struct {
	ArtworkURL string
	LinkURL    string
	DurationMs int
}

type itunesResult struct {
	ArtistName      string `json:"artistName"`
	TrackName       string `json:"trackName"`
	TrackViewURL    string `json:"trackViewUrl"`
	ArtworkURL100   string `json:"artworkUrl100"`
	TrackTimeMillis int    `json:"trackTimeMillis"`
}

// Lookup searches iTunes for artist + title and returns the best match, or nil when no result
// has the same title key and an overlapping artist (a wrong cover is worse than none).
func (c *ITunes) Lookup(ctx context.Context, artist, title string) (*ITunesMatch, error) {
	q := url.Values{
		"term":    {artist + " " + title},
		"country": {c.Country},
		"media":   {"music"},
		"entity":  {"musicTrack"},
		"limit":   {"10"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://itunes.apple.com/search?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, ErrRateLimited
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("itunes: HTTP %d", resp.StatusCode)
	}
	var body struct {
		Results []itunesResult `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}

	wantTitle, wantArtists := helper.TitleKey(title), helper.ArtistSet(artist)
	for _, r := range body.Results {
		if helper.TitleKey(r.TrackName) != wantTitle || !helper.ArtistsOverlap(wantArtists, helper.ArtistSet(r.ArtistName)) {
			continue
		}
		return &ITunesMatch{
			ArtworkURL: strings.Replace(r.ArtworkURL100, "100x100bb", "600x600bb", 1),
			LinkURL:    r.TrackViewURL,
			DurationMs: r.TrackTimeMillis,
		}, nil
	}
	return nil, nil
}

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/model"
	"github.com/dta32/dta32-site-backend/repository"
)

// MusicService is the music diary behind /v3/music: public stats, Apple Music Presence's live
// writes and the iPhone library sync. Writes nudge the Last.fm forwarder and queue missing
// artwork for the iTunes enricher; reads never call iTunes inline.
type MusicService struct {
	repo       *repository.MusicRepository
	nowPlaying *NowPlaying
	enricher   *Enricher  // optional
	forwarder  *Forwarder // optional
	loc        *time.Location

	rewindMu    sync.Mutex
	rewindCache map[int]rewindEntry
}

type rewindEntry struct {
	at time.Time
	rw model.Rewind
}

func NewMusicService(repo *repository.MusicRepository, enricher *Enricher, forwarder *Forwarder, loc *time.Location) *MusicService {
	return &MusicService{repo: repo, nowPlaying: &NowPlaying{}, enricher: enricher, forwarder: forwarder, loc: loc}
}

// MaxLibraryItems caps one iPhone snapshot; the shortcut's Find Music limit should stay at or below 300.
const MaxLibraryItems = 500

// RecentResult is GET /v3/music/recent's data.
type RecentResult struct {
	Items []model.RecentListen `json:"items"`
}

// TopResult is GET /v3/music/top/:kind's data. Pinned is only set for tracks.
type TopResult struct {
	Period Period               `json:"period"`
	Items  []model.TopItem      `json:"items"`
	Pinned *[]model.PinnedTrack `json:"pinned,omitempty"`
}

func (s *MusicService) Recent(ctx context.Context, limit int) (RecentResult, error) {
	items, err := s.repo.Recent(ctx, limit)
	for _, it := range items {
		s.want(it.ID, it.ArtworkURL)
	}
	return RecentResult{Items: items}, err
}

// Top ranks tracks, artists or albums over a period (see ParsePeriod). An unknown kind is ErrNotFound.
func (s *MusicService) Top(ctx context.Context, kind, period string, limit int) (TopResult, error) {
	p, err := ParsePeriod(period, time.Now(), s.loc)
	if err != nil {
		return TopResult{}, inputErr(err.Error())
	}
	res := TopResult{Period: p}
	switch kind {
	case "tracks":
		res.Items, err = s.repo.TopTracks(ctx, p.From, p.To, limit)
		if err != nil {
			return res, err
		}
		for _, it := range res.Items {
			s.want(it.ID, it.ArtworkURL)
		}
		pins, err := s.repo.Pinned(ctx)
		res.Pinned = &pins
		return res, err
	case "artists":
		res.Items, err = s.repo.TopArtists(ctx, p.From, p.To, limit)
	case "albums":
		res.Items, err = s.repo.TopAlbums(ctx, p.From, p.To, limit)
	default:
		return res, ErrNotFound
	}
	return res, err
}

func (s *MusicService) Overview(ctx context.Context) (model.Overview, error) {
	return s.repo.Overview(ctx, s.loc)
}

// CurrentYear in the report timezone; rewind years run up to it.
func (s *MusicService) CurrentYear() int { return time.Now().In(s.loc).Year() }

// Rewind is cached in memory: the current year changes all the time (1 h), past years only on
// imports (24 h).
func (s *MusicService) Rewind(ctx context.Context, year int) (model.Rewind, error) {
	ttl := 24 * time.Hour
	if year == s.CurrentYear() {
		ttl = time.Hour
	}
	s.rewindMu.Lock()
	e, hit := s.rewindCache[year]
	s.rewindMu.Unlock()
	if hit && time.Since(e.at) <= ttl {
		return e.rw, nil
	}
	rw, err := s.repo.Rewind(ctx, year, s.loc)
	if err != nil {
		return rw, err
	}
	s.rewindMu.Lock()
	if s.rewindCache == nil {
		s.rewindCache = map[int]rewindEntry{}
	}
	s.rewindCache[year] = rewindEntry{at: time.Now(), rw: rw}
	s.rewindMu.Unlock()
	return rw, nil
}

// NowPlaying returns what is playing, joined with the catalogue for artwork and links.
func (s *MusicService) NowPlaying(ctx context.Context) model.NowPlaying {
	now := time.Now()
	np := s.nowPlaying.Get(now)
	if np == nil {
		return model.NowPlaying{IsPlaying: false}
	}
	track := &model.TrackRef{Artist: np.Artist, Title: np.Title}
	if np.Album != "" {
		track.Album = &np.Album
	}
	if np.DurationMs > 0 {
		d := np.DurationMs
		track.DurationMs = &d
	}
	if t, err := s.repo.TrackByKeys(ctx, helper.ArtistKey(np.Artist), helper.TitleKey(np.Title)); err != nil {
		slog.Warn("now playing: track lookup", "err", err)
	} else if t != nil {
		track.ID, track.ArtworkURL, track.LinkURL = t.ID, t.ArtworkURL, t.LinkURL
		if track.DurationMs == nil {
			track.DurationMs = t.DurationMs
		}
		s.want(t.ID, t.ArtworkURL)
	}
	started := np.StartedAt
	progress := now.Sub(started).Milliseconds()
	if track.DurationMs != nil && progress > int64(*track.DurationMs) {
		progress = int64(*track.DurationMs)
	}
	return model.NowPlaying{IsPlaying: true, Track: track, StartedAt: &started, ProgressMs: &progress}
}

// NowPlayingRequest is POST /v3/music/now-playing's body.
type NowPlayingRequest struct {
	Artist      string     `json:"artist"`
	Title       string     `json:"title"`
	Album       string     `json:"album"`
	AlbumArtist string     `json:"album_artist"`
	DurationMs  int        `json:"duration_ms"`
	StartedAt   *time.Time `json:"started_at"` // defaults to now
}

// SetNowPlaying stores the track in memory and forwards it to Last.fm once (never retried).
func (s *MusicService) SetNowPlaying(req NowPlayingRequest) error {
	req.Artist, req.Title = strings.TrimSpace(req.Artist), strings.TrimSpace(req.Title)
	if req.Artist == "" || req.Title == "" || req.DurationMs < 0 {
		return inputErr("artist and title are required")
	}
	started := time.Now()
	if req.StartedAt != nil && !req.StartedAt.IsZero() && req.StartedAt.Before(started.Add(time.Minute)) {
		started = *req.StartedAt
	}
	s.nowPlaying.Set(NowPlayingTrack{Artist: req.Artist, Title: req.Title, Album: req.Album, DurationMs: req.DurationMs, StartedAt: started})
	if s.forwarder != nil {
		s.forwarder.NowPlaying(model.ScrobbleTrack{Artist: req.Artist, Title: req.Title, Album: req.Album, AlbumArtist: req.AlbumArtist, DurationMs: req.DurationMs})
	}
	return nil
}

func (s *MusicService) ClearNowPlaying() { s.nowPlaying.Clear() }

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Scrobble stores live plays from Apple Music Presence (1–50, idempotent on client_id) and queues
// them for Last.fm.
func (s *MusicService) Scrobble(ctx context.Context, items []model.LiveScrobble) ([]model.ScrobbleResult, error) {
	if len(items) == 0 || len(items) > 50 {
		return nil, inputErr("send 1 to 50 scrobbles")
	}
	now := time.Now()
	for i, it := range items {
		if msg := validateScrobble(it, now); msg != "" {
			return nil, inputErr(fmt.Sprintf("scrobbles[%d]: %s", i, msg))
		}
		items[i].Artist = strings.TrimSpace(it.Artist)
		items[i].Title = strings.TrimSpace(it.Title)
	}
	results, err := s.repo.InsertLiveScrobbles(ctx, items, now)
	if err != nil {
		return nil, err
	}
	for _, r := range results {
		if r.Status == "accepted" && s.enricher != nil {
			s.enricher.Want(r.TrackID)
		}
	}
	if s.forwarder != nil {
		s.forwarder.Kick()
	}
	return results, nil
}

func validateScrobble(s model.LiveScrobble, now time.Time) string {
	switch {
	case !uuidRe.MatchString(s.ClientID):
		return "client_id must be a UUID"
	case strings.TrimSpace(s.Artist) == "" || strings.TrimSpace(s.Title) == "":
		return "artist and title are required"
	case s.PlayedAt.IsZero():
		return "played_at is required (RFC 3339)"
	case s.PlayedAt.After(now.Add(5 * time.Minute)):
		return "played_at is in the future"
	case s.DurationMs < 0 || (s.PlayedMs != nil && *s.PlayedMs < 0):
		return "durations must not be negative"
	}
	return ""
}

// LibrarySyncResult is POST /v3/music/library-sync's data.
type LibrarySyncResult struct {
	Totals  model.LibrarySyncTotals   `json:"totals"`
	Results []model.LibrarySyncResult `json:"results"`
}

// LibrarySync records an iOS Shortcuts library snapshot (decision D19). The batch fails only for
// too many items; each unparseable item is reported as "invalid".
func (s *MusicService) LibrarySync(ctx context.Context, device string, raw []json.RawMessage) (LibrarySyncResult, error) {
	if len(raw) > MaxLibraryItems {
		return LibrarySyncResult{}, inputErr("too many items (max 500); lower the Find Music limit")
	}
	device = strings.TrimSpace(device)
	if device == "" {
		device = "iphone"
	}
	if len(device) > 64 {
		device = device[:64]
	}

	now := time.Now()
	var inputs []model.LibraryInput
	var invalid []model.LibrarySyncResult
	for i, item := range raw {
		it, err := ParseLibraryItem(item, now)
		if err != nil {
			invalid = append(invalid, model.LibrarySyncResult{Index: i, Status: "invalid", Error: err.Error()})
			continue
		}
		inputs = append(inputs, model.LibraryInput{Index: i, Item: it})
	}

	results, totals, newTracks, err := s.repo.ApplyLibrarySync(ctx, device, inputs, now)
	if err != nil {
		return LibrarySyncResult{}, err
	}
	totals.Invalid = len(invalid)
	if s.enricher != nil {
		for _, id := range newTracks {
			s.enricher.Want(id)
		}
	}
	if totals.Accepted > 0 && s.forwarder != nil {
		s.forwarder.Kick()
	}
	return LibrarySyncResult{Totals: totals, Results: mergeByIndex(results, invalid)}, nil
}

func mergeByIndex(a, b []model.LibrarySyncResult) []model.LibrarySyncResult {
	out := make([]model.LibrarySyncResult, 0, len(a)+len(b))
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		if j >= len(b) || (i < len(a) && a[i].Index < b[j].Index) {
			out = append(out, a[i])
			i++
		} else {
			out = append(out, b[j])
			j++
		}
	}
	return out
}

// want queues a track without artwork for iTunes lookup.
func (s *MusicService) want(trackID int64, artwork *string) {
	if s.enricher != nil && artwork == nil && trackID > 0 {
		s.enricher.Want(trackID)
	}
}

package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/dta32/dta32-site-backend/model"
)

// MaxListensPerSubmission caps an "import" submission (ListenBrainz allows 1000).
const MaxListensPerSubmission = 1000

// SubmitListens takes a ListenBrainz submission (Pano Scrobbler on Android, playing Apple Music)
// and feeds it through the same paths as Apple Music Presence: playing_now → SetNowPlaying,
// single/import → Scrobble, so plays are stored as apple_music and queued for Last.fm.
func (s *MusicService) SubmitListens(ctx context.Context, sub model.ListenSubmission) error {
	switch sub.ListenType {
	case "playing_now":
		if len(sub.Payload) != 1 {
			return inputErr("playing_now takes exactly one listen")
		}
		md := sub.Payload[0].TrackMetadata
		return s.SetNowPlaying(NowPlayingRequest{
			Artist: md.ArtistName, Title: md.TrackName, Album: md.ReleaseName,
			AlbumArtist: md.AdditionalInfo.ReleaseArtistName, DurationMs: md.DurationMs(),
		})
	case "single", "import":
	default:
		return inputErr("listen_type must be single, playing_now or import")
	}
	switch n := len(sub.Payload); {
	case n == 0:
		return inputErr("payload is empty")
	case sub.ListenType == "single" && n != 1:
		return inputErr("single takes exactly one listen")
	case n > MaxListensPerSubmission:
		return inputErr(fmt.Sprintf("send at most %d listens", MaxListensPerSubmission))
	}

	now := time.Now()
	items := make([]model.LiveScrobble, 0, len(sub.Payload))
	for i, l := range sub.Payload {
		if l.ListenedAt == nil || *l.ListenedAt <= 0 {
			return inputErr(fmt.Sprintf("payload[%d]: listened_at is required", i))
		}
		md := l.TrackMetadata
		artist, title := strings.TrimSpace(md.ArtistName), strings.TrimSpace(md.TrackName)
		it := model.LiveScrobble{
			ClientID: model.ListenClientID(artist, title, *l.ListenedAt),
			Artist:   artist, Title: title, Album: strings.TrimSpace(md.ReleaseName),
			AlbumArtist: strings.TrimSpace(md.AdditionalInfo.ReleaseArtistName),
			DurationMs:  md.DurationMs(), PlayedAt: time.Unix(*l.ListenedAt, 0),
		}
		if msg := validateScrobble(it, now); msg != "" {
			return inputErr(fmt.Sprintf("payload[%d]: %s", i, msg))
		}
		items = append(items, it)
	}
	for start := 0; start < len(items); start += 50 {
		if _, err := s.Scrobble(ctx, items[start:min(start+50, len(items))]); err != nil {
			return err
		}
	}
	return nil
}

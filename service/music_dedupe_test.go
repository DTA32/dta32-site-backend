package service

import (
	"github.com/dta32/dta32-site-backend/helper"

	"testing"
	"time"

	"github.com/dta32/dta32-site-backend/model"
)

var t0 = time.Date(2025, 3, 1, 10, 0, 0, 0, time.UTC)

func row(id int64, src model.Source, offset time.Duration, artist, title string) model.DedupeRow {
	return model.DedupeRow{ID: id, Source: src, PlayedAt: t0.Add(offset), Artist: artist, TitleKey: helper.TitleKey(title)}
}

func marks(res DedupeResult) map[int64]int64 {
	m := map[int64]int64{}
	for _, mk := range res.Marks {
		m[mk.Loser] = mk.Winner
	}
	return m
}

func TestDedupeSpotifyWinsOverLastFM(t *testing.T) {
	res := Dedupe([]model.DedupeRow{
		row(1, model.SourceLastFM, 5*time.Second, "LANY", "Somebody"),
		row(2, model.SourceSpotify, 0, "Lany", "Somebody"),
	}, DefaultPasses)
	if got := marks(res); len(got) != 1 || got[1] != 2 {
		t.Fatalf("want lastfm#1 → spotify#2, got %v", got)
	}
}

func TestDedupeNeverMergesSameSource(t *testing.T) {
	res := Dedupe([]model.DedupeRow{
		row(1, model.SourceSpotify, 0, "Hindia", "Membasuh"),
		row(2, model.SourceSpotify, 10*time.Second, "Hindia", "Membasuh"),
	}, DefaultPasses)
	if len(res.Marks) != 0 {
		t.Fatalf("same-source rows merged: %v", res.Marks)
	}
}

func TestDedupeOneToOneNearestFirst(t *testing.T) {
	// Song on repeat: two Spotify plays and two scrobbles; each scrobble pairs with its own play.
	res := Dedupe([]model.DedupeRow{
		row(1, model.SourceSpotify, 0, "Hindia", "Membasuh"),
		row(2, model.SourceSpotify, 300*time.Second, "Hindia", "Membasuh"),
		row(3, model.SourceLastFM, 2*time.Second, "Hindia", "Membasuh"),
		row(4, model.SourceLastFM, 301*time.Second, "Hindia", "Membasuh"),
	}, DefaultPasses)
	got := marks(res)
	if got[3] != 1 || got[4] != 2 || len(got) != 2 {
		t.Fatalf("got %v", got)
	}
}

func TestDedupeLeftoverScrobbleStays(t *testing.T) {
	// Two scrobbles, one Spotify play: the farther scrobble is a separate play.
	res := Dedupe([]model.DedupeRow{
		row(1, model.SourceSpotify, 0, "Joji", "Sanctuary"),
		row(2, model.SourceLastFM, 1*time.Second, "Joji", "Sanctuary"),
		row(3, model.SourceLastFM, 90*time.Second, "Joji", "Sanctuary"),
	}, DefaultPasses)
	got := marks(res)
	if got[2] != 1 || len(got) != 1 {
		t.Fatalf("got %v", got)
	}
}

func TestDedupeArtistMismatchNeedsTightWindow(t *testing.T) {
	rows := []model.DedupeRow{
		row(1, model.SourceSpotify, 0, "Various Artists", "Lagu"),
		row(2, model.SourceLastFM, 20*time.Second, "Hindia", "Lagu"),
		row(3, model.SourceSpotify, time.Hour, "Various Artists", "Lagu"),
		row(4, model.SourceLastFM, time.Hour+90*time.Second, "Hindia", "Lagu"),
	}
	got := marks(Dedupe(rows, DefaultPasses))
	if got[2] != 1 {
		t.Fatalf("title-only match within 30s should link: %v", got)
	}
	if _, ok := got[4]; ok {
		t.Fatalf("title-only match at 90s must not link: %v", got)
	}
}

func TestDedupeChainCollapsesToAppleMusic(t *testing.T) {
	// Apple Music scrobble forwarded to Last.fm, then re-imported from a Last.fm export.
	res := Dedupe([]model.DedupeRow{
		row(1, model.SourceLastFM, 0, "Bernadya", "Untungnya"),
		row(2, model.SourceAppleMusic, 1*time.Second, "Bernadya", "Untungnya"),
	}, DefaultPasses)
	if got := marks(res); got[1] != 2 {
		t.Fatalf("got %v", got)
	}
}

func TestDedupeTitleVariants(t *testing.T) {
	res := Dedupe([]model.DedupeRow{
		row(1, model.SourceSpotify, 0, "Kendrick Lamar", "luther (with SZA)"),
		row(2, model.SourceLastFM, 3*time.Second, "Kendrick Lamar, SZA", "luther"),
	}, DefaultPasses)
	if got := marks(res); got[2] != 1 {
		t.Fatalf("got %v", got)
	}
}

func TestDedupeAppleMusicBeatsIOSLibrary(t *testing.T) {
	res := Dedupe([]model.DedupeRow{
		row(1, model.SourceIOSLibrary, 0, "Hindia", "Membasuh"),
		row(2, model.SourceAppleMusic, 20*time.Second, "Hindia", "Membasuh"),
		row(3, model.SourceSpotify, 10*time.Second, "Hindia", "Membasuh"),
	}, DefaultPasses)
	got := marks(res)
	if got[1] != 2 || got[3] != 2 {
		t.Fatalf("want ios#1 and spotify#3 → apple_music#2, got %v", got)
	}
}

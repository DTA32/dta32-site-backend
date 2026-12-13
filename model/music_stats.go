package model

import "time"

// API response shapes. Nullable strings are pointers so they serialise as null, not "".

type TrackRef struct {
	ID         int64   `json:"id"`
	Artist     string  `json:"artist"`
	Title      string  `json:"title"`
	Album      *string `json:"album,omitempty"`
	ArtworkURL *string `json:"artwork_url"`
	LinkURL    *string `json:"link_url"`
	DurationMs *int    `json:"duration_ms"`
}

type RecentListen struct {
	TrackRef
	PlayedAt time.Time `json:"played_at"`
	Source   string    `json:"source"`
}

type TopItem struct {
	Rank       int     `json:"rank"`
	ID         int64   `json:"id"`
	Artist     string  `json:"artist"`
	Title      *string `json:"title,omitempty"` // tracks
	Album      *string `json:"album,omitempty"` // albums
	Plays      int     `json:"plays"`
	Minutes    int     `json:"minutes"`
	ArtworkURL *string `json:"artwork_url"`
	LinkURL    *string `json:"link_url,omitempty"`
}

type PinnedTrack struct {
	Artist     string  `json:"artist"`
	Title      string  `json:"title"`
	ArtworkURL *string `json:"artwork_url"`
	LinkURL    *string `json:"link_url"`
}

type Totals struct {
	Plays            int `json:"plays"`
	Minutes          int `json:"minutes"`
	EstimatedMinutes int `json:"estimated_minutes"` // part of Minutes from track length or the 3:30 fallback
	Artists          int `json:"artists"`
	Tracks           int `json:"tracks"`
	Albums           int `json:"albums"`
}

type Overview struct {
	Totals
	FirstListen *time.Time     `json:"first_listen"`
	LastListen  *time.Time     `json:"last_listen"`
	PerSource   map[string]int `json:"per_source"`
	PerYear     map[int]int    `json:"per_year"`
}

type Streak struct {
	Days int    `json:"days"`
	From string `json:"from"`
	To   string `json:"to"`
}

type DayLoop struct {
	Date  string   `json:"date"`
	Plays int      `json:"plays"`
	Track TrackRef `json:"track"`
}

type NewArtist struct {
	Artist     string    `json:"artist"`
	Plays      int       `json:"plays"`
	FirstHeard time.Time `json:"first_heard"`
}

type Rewind struct {
	Year          int            `json:"year"`
	Totals        Totals         `json:"totals"`
	TopArtists    []TopItem      `json:"top_artists"`
	TopTracks     []TopItem      `json:"top_tracks"`
	TopAlbums     []TopItem      `json:"top_albums"`
	PerMonth      [12]int        `json:"plays_per_month"`
	Heatmap       [7][24]int     `json:"heatmap"` // [weekday Mon=0][hour], local time
	LongestStreak *Streak        `json:"longest_streak"`
	TopNewArtist  *NewArtist     `json:"top_new_artist"`
	MostLooped    *DayLoop       `json:"most_looped"`
	FirstTrack    *RecentListen  `json:"first_track"`
	LastTrack     *RecentListen  `json:"last_track"`
	PerSource     map[string]int `json:"per_source"`
	GeneratedAt   time.Time      `json:"generated_at"`
}

type NowPlaying struct {
	IsPlaying  bool       `json:"is_playing"`
	Track      *TrackRef  `json:"track"`
	StartedAt  *time.Time `json:"started_at"`
	ProgressMs *int64     `json:"progress_ms"`
}

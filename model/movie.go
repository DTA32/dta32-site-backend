package model

import "time"

// Movie is one item of GET /v3/movies. WatchedOn is null for films only marked as watched.
type Movie struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Year        *int     `json:"year"`
	Poster      string   `json:"poster"`
	WatchedOn   *Date    `json:"watched_on"`
	Rating      *float64 `json:"rating"` // 0.5-5 in halves; null when not rated
	Review      string   `json:"review"`
	HasSpoilers bool     `json:"has_spoilers"`
	Rewatch     bool     `json:"rewatch"`
	URL         string   `json:"url"`
}

// SyncedMovie is a Letterboxd diary entry, or a film from the CSV export (ExternalID "").
type SyncedMovie struct {
	ExternalID  string
	FilmSlug    string
	Title       string
	Year        *int
	WatchedOn   *time.Time
	Rating      *float64
	Review      string
	HasSpoilers bool
	Rewatch     bool
	URL         string
	ImageSource string
}

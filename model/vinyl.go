package model

import "time"

// Vinyl is one record in GET /v3/vinyls.
type Vinyl struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Year   *int   `json:"year"`
	Cover  string `json:"cover"`
	URL    string `json:"url"`
}

// VinylShelf is GET /v3/vinyls' data.
type VinylShelf struct {
	Total int     `json:"total"`
	Items []Vinyl `json:"items"`
}

// SyncedVinyl is a record fetched from a Discogs collection.
type SyncedVinyl struct {
	ExternalID  string
	Title       string
	Artist      string
	Year        *int
	URL         string
	ImageSource string
	AddedAt     time.Time
}

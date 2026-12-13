package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL string
	Location    *time.Location
	AppPort     string
	WriteToken  string
	SyncToken   string // LIBRARY_SYNC_TOKEN, only for POST /v3/music/library-sync
	// MessageOrigins replaces the browser origins allowed to POST /v3/messages (MESSAGE_ORIGINS,
	// comma-separated), e.g. to add http://localhost:3000 locally. Empty = the two production sites.
	MessageOrigins []string

	LastFMAPIKey     string
	LastFMAPISecret  string
	LastFMSessionKey string
}

// Load reads .env when present (local dev) and then the process environment.
func Load() (*Config, error) {
	_ = godotenv.Load()

	tz := os.Getenv("TZ")
	if tz == "" {
		tz = "Asia/Jakarta"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("TZ %q: %w", tz, err)
	}
	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}
	cfg := &Config{
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		Location:         loc,
		AppPort:          port,
		WriteToken:       os.Getenv("WRITE_TOKEN"),
		SyncToken:        os.Getenv("LIBRARY_SYNC_TOKEN"),
		LastFMAPIKey:     os.Getenv("LASTFM_API_KEY"),
		LastFMAPISecret:  os.Getenv("LASTFM_API_SECRET"),
		LastFMSessionKey: os.Getenv("LASTFM_SESSION_KEY"),
	}
	for _, o := range strings.Split(os.Getenv("MESSAGE_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			cfg.MessageOrigins = append(cfg.MessageOrigins, o)
		}
	}
	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	return cfg, nil
}

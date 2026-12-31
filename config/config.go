package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL string
	AppPort     string
	// MessageOrigins replaces the browser origins allowed to POST /v3/messages (MESSAGE_ORIGINS,
	// comma-separated), e.g. to add http://localhost:3000 locally. Empty = the two production sites.
	MessageOrigins []string

	// The rest is only used by sync and the imports, never by serve.

	// R2 holds the copies of covers and posters. Without the three R2 credentials, rows are saved
	// without images.
	R2AccountID, R2AccessKeyID, R2SecretAccessKey string
	R2Bucket, R2PublicURL                         string

	DiscogsToken string
	// Cookies of a logged-in X account (any account), auth_token and ct0.
	TwitterAuthToken, TwitterCSRFToken string
}

// Load reads .env when present (local dev) and then the process environment.
func Load() (*Config, error) {
	_ = godotenv.Load()

	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}
	cfg := &Config{
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		AppPort:           port,
		R2AccountID:       os.Getenv("R2_ACCOUNT_ID"),
		R2AccessKeyID:     os.Getenv("R2_ACCESS_KEY_ID"),
		R2SecretAccessKey: os.Getenv("R2_SECRET_ACCESS_KEY"),
		R2Bucket:          "dta32",
		R2PublicURL:       "https://static.dta32.my.id",
		DiscogsToken:      os.Getenv("DISCOGS_TOKEN"),
		TwitterAuthToken:  os.Getenv("TWITTER_AUTH_TOKEN"),
		TwitterCSRFToken:  os.Getenv("TWITTER_CT0"),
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

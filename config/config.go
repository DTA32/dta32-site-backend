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
}

// Load reads .env when present (local dev) and then the process environment.
func Load() (*Config, error) {
	_ = godotenv.Load()

	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8080"
	}
	cfg := &Config{DatabaseURL: os.Getenv("DATABASE_URL"), AppPort: port}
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

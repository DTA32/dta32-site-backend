// Package client talks to external services: the platforms `sync` reads from, and R2.
package client

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Discogs rejects requests without a User-Agent of their own; the others accept anything.
const userAgent = "personal-site-sync/1.0"

const maxBody = 20 << 20

var httpClient = &http.Client{Timeout: 30 * time.Second}

type response struct {
	Body        []byte
	ContentType string
	URL         string // after redirects
}

// get fetches url; any status but 200 is an error. header values are optional extras.
func get(ctx context.Context, url string, header map[string]string) (*response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBody {
		return nil, fmt.Errorf("GET %s: larger than %d MB", url, maxBody>>20)
	}
	return &response{Body: body, ContentType: resp.Header.Get("Content-Type"), URL: resp.Request.URL.String()}, nil
}

// pause waits d between requests to the same site, or until ctx ends.
func pause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

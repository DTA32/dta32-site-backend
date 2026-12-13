package client

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dta32/dta32-site-backend/model"
)

const lastfmEndpoint = "https://ws.audioscrobbler.com/2.0/"

// LastFMError is an API error ({"error": code, "message": ...}) or a transport failure.
type LastFMError struct {
	Code    int // API error code; 0 for HTTP/network errors
	Status  int // HTTP status, when known
	Message string
}

func (e *LastFMError) Error() string {
	if e.Code != 0 {
		return fmt.Sprintf("last.fm error %d: %s", e.Code, e.Message)
	}
	if e.Status != 0 {
		return fmt.Sprintf("last.fm HTTP %d", e.Status)
	}
	return "last.fm: " + e.Message
}

// Retryable follows Last.fm's guidance: 11 service offline, 16 temporary error, 29 rate limit,
// plus 5xx, 429 and network failures.
func (e *LastFMError) Retryable() bool {
	switch {
	case e.Code == 11 || e.Code == 16 || e.Code == 29:
		return true
	case e.Code == 0 && (e.Status == 0 || e.Status >= 500 || e.Status == 429):
		return true
	}
	return false
}

// InvalidSession is error 9: the session key was revoked and needs a new `lastfm-auth`.
func (e *LastFMError) InvalidSession() bool { return e.Code == 9 }

func AsLastFMError(err error) *LastFMError {
	var lf *LastFMError
	if errors.As(err, &lf) {
		return lf
	}
	return nil
}

type LastFM struct {
	APIKey     string
	Secret     string
	SessionKey string
	HTTP       *http.Client
	Endpoint   string // tests point this at a fake server
}

func NewLastFM(apiKey, secret, sessionKey string) *LastFM {
	return &LastFM{APIKey: apiKey, Secret: secret, SessionKey: sessionKey, HTTP: &http.Client{Timeout: 20 * time.Second}, Endpoint: lastfmEndpoint}
}

func (c *LastFM) Configured() bool { return c.APIKey != "" && c.Secret != "" && c.SessionKey != "" }

// ScrobbleOutcome is Last.fm's verdict on one submitted scrobble.
type ScrobbleOutcome struct {
	IgnoredCode    int
	IgnoredMessage string
}

func (o ScrobbleOutcome) Accepted() bool { return o.IgnoredCode == 0 }

func trackParams(t model.ScrobbleTrack, idx int) url.Values {
	key := func(name string) string {
		if idx < 0 {
			return name
		}
		return fmt.Sprintf("%s[%d]", name, idx)
	}
	v := url.Values{key("artist"): {t.Artist}, key("track"): {t.Title}}
	if t.Album != "" {
		v.Set(key("album"), t.Album)
	}
	if t.AlbumArtist != "" && t.AlbumArtist != t.Artist {
		v.Set(key("albumArtist"), t.AlbumArtist)
	}
	if t.DurationMs > 0 {
		v.Set(key("duration"), strconv.Itoa((t.DurationMs+500)/1000))
	}
	return v
}

// UpdateNowPlaying is fire-and-forget: Last.fm says failed now-playing calls must not be retried.
func (c *LastFM) UpdateNowPlaying(ctx context.Context, t model.ScrobbleTrack) error {
	p := trackParams(t, -1)
	p.Set("sk", c.SessionKey)
	_, err := c.call(ctx, "track.updateNowPlaying", p, true)
	return err
}

// Scrobble submits up to 50 tracks and returns one outcome per input, in order.
func (c *LastFM) Scrobble(ctx context.Context, tracks []model.ScrobbleTrack) ([]ScrobbleOutcome, error) {
	if len(tracks) == 0 || len(tracks) > 50 {
		return nil, fmt.Errorf("scrobble batch size %d, want 1..50", len(tracks))
	}
	p := url.Values{"sk": {c.SessionKey}}
	for i, t := range tracks {
		for k, v := range trackParams(t, i) {
			p[k] = v
		}
		p.Set(fmt.Sprintf("timestamp[%d]", i), strconv.FormatInt(t.PlayedAt.Unix(), 10))
	}
	body, err := c.call(ctx, "track.scrobble", p, true)
	if err != nil {
		return nil, err
	}
	return parseScrobbleOutcomes(body, len(tracks))
}

func parseScrobbleOutcomes(body []byte, expected int) ([]ScrobbleOutcome, error) {
	var resp struct {
		Scrobbles struct {
			Scrobble json.RawMessage `json:"scrobble"`
		} `json:"scrobbles"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, &LastFMError{Message: "decoding scrobble response: " + err.Error(), Status: 200}
	}
	// An object for a single scrobble, an array for several.
	var items []json.RawMessage
	raw := strings.TrimSpace(string(resp.Scrobbles.Scrobble))
	switch {
	case strings.HasPrefix(raw, "["):
		if err := json.Unmarshal(resp.Scrobbles.Scrobble, &items); err != nil {
			return nil, err
		}
	case strings.HasPrefix(raw, "{"):
		items = []json.RawMessage{resp.Scrobbles.Scrobble}
	}
	if len(items) != expected {
		return nil, &LastFMError{Message: fmt.Sprintf("expected %d scrobble results, got %d", expected, len(items)), Status: 200}
	}
	out := make([]ScrobbleOutcome, len(items))
	for i, it := range items {
		var s struct {
			Ignored struct {
				Code json.RawMessage `json:"code"` // "0" or 0
				Text string          `json:"#text"`
			} `json:"ignoredMessage"`
		}
		if err := json.Unmarshal(it, &s); err != nil {
			return nil, err
		}
		code, _ := strconv.Atoi(strings.Trim(string(s.Ignored.Code), `"`))
		out[i] = ScrobbleOutcome{IgnoredCode: code, IgnoredMessage: s.Ignored.Text}
	}
	return out, nil
}

// GetToken and SessionFromToken implement desktop auth for the `lastfm-auth` command.
func (c *LastFM) GetToken(ctx context.Context) (string, error) {
	body, err := c.call(ctx, "auth.getToken", url.Values{}, false)
	if err != nil {
		return "", err
	}
	var r struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &r); err != nil || r.Token == "" {
		return "", fmt.Errorf("auth.getToken: no token in response")
	}
	return r.Token, nil
}

func (c *LastFM) AuthURL(token string) string {
	return "https://www.last.fm/api/auth/?" + url.Values{"api_key": {c.APIKey}, "token": {token}}.Encode()
}

// SessionFromToken returns (username, session key). Error 14 means the user hasn't approved yet.
func (c *LastFM) SessionFromToken(ctx context.Context, token string) (string, string, error) {
	body, err := c.call(ctx, "auth.getSession", url.Values{"token": {token}}, false)
	if err != nil {
		return "", "", err
	}
	var r struct {
		Session struct {
			Name string `json:"name"`
			Key  string `json:"key"`
		} `json:"session"`
	}
	if err := json.Unmarshal(body, &r); err != nil || r.Session.Key == "" {
		return "", "", fmt.Errorf("auth.getSession: no session in response")
	}
	return r.Session.Name, r.Session.Key, nil
}

// Sign builds api_sig: every param except format/callback, sorted by name, name+value
// concatenated, then the shared secret, MD5 hex.
func Sign(params url.Values, secret string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		if k != "format" && k != "callback" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteString(params.Get(k))
	}
	b.WriteString(secret)
	sum := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func (c *LastFM) call(ctx context.Context, method string, params url.Values, post bool) ([]byte, error) {
	if c.APIKey == "" || c.Secret == "" {
		return nil, &LastFMError{Code: -1, Message: "LASTFM_API_KEY / LASTFM_API_SECRET not set"}
	}
	params.Set("method", method)
	params.Set("api_key", c.APIKey)
	params.Set("api_sig", Sign(params, c.Secret))
	params.Set("format", "json")

	var req *http.Request
	var err error
	if post {
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, strings.NewReader(params.Encode()))
		if err == nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		}
	} else {
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, c.Endpoint+"?"+params.Encode(), nil)
	}
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "dta32-site-backend/1.0")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, &LastFMError{Message: err.Error()}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, &LastFMError{Message: err.Error(), Status: resp.StatusCode}
	}
	var apiErr struct {
		Error   int    `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &apiErr) == nil && apiErr.Error != 0 {
		return nil, &LastFMError{Code: apiErr.Error, Message: apiErr.Message, Status: resp.StatusCode}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &LastFMError{Status: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}
	}
	return body, nil
}

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dta32/dta32-site-backend/handler"
	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/service"
)

// testRouter wires handlers without a database: only paths that never reach a repository are
// exercised here (validation, auth, CORS, routing). The DB paths are covered end to end.
func testRouter() http.Handler {
	music := service.NewMusicService(nil, nil, nil, time.UTC)
	h := Handlers{
		Health:  handler.NewHealthHandler(nil),
		Music:   handler.NewMusicHandler(music, "sync"),
		Blog:    handler.NewBlogHandler(nil),
		Contact: handler.NewContactHandler(nil),
		Quote:   handler.NewQuoteHandler(nil),
		Message: handler.NewMessageHandler(service.NewMessageService(nil, helper.NewRateLimiter(3, time.Hour))),
	}
	return Router(h, RouterConfig{WriteToken: "secret", SyncToken: "sync"})
}

func do(r http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func envelope(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || len(body) != 2 {
		t.Fatalf("not a {data, message} envelope: %s", w.Body.String())
	}
	return body
}

func TestMessageCORSAndValidation(t *testing.T) {
	r := testRouter()

	w := do(r, http.MethodOptions, "/v3/messages", "", map[string]string{"Origin": "https://mraditya.my.id"})
	if w.Code != 204 || w.Header().Get("Access-Control-Allow-Origin") != "https://mraditya.my.id" {
		t.Fatalf("preflight: %d %q", w.Code, w.Header().Get("Access-Control-Allow-Origin"))
	}
	w = do(r, http.MethodOptions, "/v3/messages", "", map[string]string{"Origin": "https://evil.example"})
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("unknown origin allowed")
	}

	w = do(r, http.MethodPost, "/v3/messages", `{"name":"x","email":"bad","content":"y"}`, map[string]string{"Content-Type": "application/json"})
	if body := envelope(t, w); w.Code != 400 || body["message"] != "Email is not valid!" || body["data"] != nil {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	w = do(r, http.MethodPost, "/v3/messages", `not json`, nil)
	if body := envelope(t, w); w.Code != 400 || body["message"] != "Invalid request body" {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
}

func TestTokens(t *testing.T) {
	r := testRouter()
	for _, c := range []struct {
		method, path, auth string
		want               int
	}{
		{"GET", "/v3/music/token-check", "Bearer secret", 200},
		{"GET", "/v3/music/token-check", "Bearer nope", 401},
		{"GET", "/v3/music/token-check", "", 401},
		{"POST", "/v3/music/library-sync", "Bearer secret", 401}, // tokens aren't interchangeable
		{"POST", "/v3/music/scrobbles", "Bearer sync", 401},
	} {
		w := do(r, c.method, c.path, "{}", map[string]string{"Authorization": c.auth})
		if w.Code != c.want {
			t.Errorf("%s %s %q: got %d want %d", c.method, c.path, c.auth, w.Code, c.want)
		}
		envelope(t, w)
	}
}

func TestValidationAndRouting(t *testing.T) {
	r := testRouter()
	cases := []struct {
		method, path, body string
		want               int
		message            string
	}{
		{"GET", "/v3/nothing", "", 404, "Not found"},
		{"GET", "/v1/recent", "", 404, "Not found"},
		{"GET", "/v3/music/top/nope", "", 404, "want /v3/music/top/tracks, /artists or /albums"},
		{"GET", "/v3/music/top/tracks?period=bogus", "", 400, ""},
		{"GET", "/v3/music/recent?limit=0", "", 400, "limit must be between 1 and 100"},
		{"GET", "/v3/blog?page=abc", "", 400, "page must be between 1 and 100000"},
		{"POST", "/v3/music/scrobbles", `{"scrobbles":[]}`, 400, "send 1 to 50 scrobbles"},
		{"POST", "/v3/music/scrobbles", `{"scrobbles":[{"client_id":"x","artist":"a","title":"t","played_at":"2026-01-01T00:00:00Z"}]}`, 400, "scrobbles[0]: client_id must be a UUID"},
		{"POST", "/v3/music/now-playing", `{"artist":""}`, 400, "artist and title are required"},
	}
	for _, c := range cases {
		w := do(r, c.method, c.path, c.body, map[string]string{"Authorization": "Bearer secret", "Content-Type": "application/json"})
		body := envelope(t, w)
		if w.Code != c.want || (c.message != "" && body["message"] != c.message) {
			t.Errorf("%s %s: got %d %v", c.method, c.path, w.Code, body["message"])
		}
	}
}

func TestListenBrainz(t *testing.T) {
	r := testRouter()
	lb := func(method, path, body, auth string) (int, map[string]any) {
		w := do(r, method, path, body, map[string]string{"Authorization": auth, "Content-Type": "application/json"})
		var m map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
			t.Fatalf("%s %s: not JSON: %s", method, path, w.Body.String())
		}
		return w.Code, m
	}

	if code, m := lb("GET", "/v3/music/listenbrainz/1/validate-token", "", "Token sync"); code != 200 || m["valid"] != true || m["user_name"] != "dta32" {
		t.Errorf("valid token: %d %v", code, m)
	}
	if code, m := lb("GET", "/v3/music/listenbrainz/1/validate-token?token=sync", "", ""); code != 200 || m["valid"] != true {
		t.Errorf("query token: %d %v", code, m)
	}
	if code, m := lb("GET", "/v3/music/listenbrainz/1/validate-token", "", "Token secret"); code != 200 || m["valid"] != false {
		t.Errorf("wrong token: %d %v", code, m)
	}
	if code, _ := lb("GET", "/v3/music/listenbrainz/1/validate-token", "", ""); code != 400 {
		t.Errorf("no token: %d", code)
	}

	np := `{"listen_type":"playing_now","payload":[{"track_metadata":{"artist_name":"Hindia","track_name":"Evaluasi","release_name":"Menari","additional_info":{"duration_ms":245000}}}]}`
	if code, _ := lb("POST", "/v3/music/listenbrainz/1/submit-listens", np, "Token secret"); code != 401 {
		t.Errorf("WRITE_TOKEN accepted on submit-listens: %d", code) // tokens aren't interchangeable
	}
	if code, m := lb("POST", "/v3/music/listenbrainz/1/submit-listens", np, "Token nope"); code != 401 || m["error"] != "invalid token" {
		t.Errorf("bad token: %d %v", code, m)
	}
	if code, m := lb("POST", "/v3/music/listenbrainz/1/submit-listens", np, "Token sync"); code != 200 || m["status"] != "ok" {
		t.Fatalf("playing_now: %d %v", code, m)
	}

	for _, c := range []struct{ body, msg string }{
		{`{"listen_type":"nope","payload":[]}`, "listen_type must be single, playing_now or import"},
		{`{"listen_type":"single","payload":[]}`, "payload is empty"},
		{`{"listen_type":"single","payload":[{"track_metadata":{"artist_name":"a","track_name":"t"}}]}`, "payload[0]: listened_at is required"},
		{`{"listen_type":"single","payload":[{"listened_at":1796903296,"track_metadata":{"artist_name":"","track_name":"t"}}]}`, "payload[0]: artist and title are required"},
	} {
		if code, m := lb("POST", "/v3/music/listenbrainz/1/submit-listens", c.body, "Bearer sync"); code != 400 || m["error"] != c.msg {
			t.Errorf("%s: %d %v", c.body, code, m)
		}
	}
}

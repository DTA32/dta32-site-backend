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
// exercised here (validation, CORS, routing). The DB paths are covered end to end.
func testRouter() http.Handler {
	h := Handlers{
		Health:  handler.NewHealthHandler(nil),
		Blog:    handler.NewBlogHandler(service.NewBlogService(nil)),
		Contact: handler.NewContactHandler(nil),
		Quote:   handler.NewQuoteHandler(nil),
		Message: handler.NewMessageHandler(service.NewMessageService(nil, helper.NewRateLimiter(3, time.Hour))),
		Book:    handler.NewBookHandler(service.NewBookService(nil)),
		Movie:   handler.NewMovieHandler(nil),
		Vinyl:   handler.NewVinylHandler(nil),
		Photo:   handler.NewPhotoHandler(nil),
	}
	return Router(h, RouterConfig{})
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

func TestValidationAndRouting(t *testing.T) {
	r := testRouter()
	cases := []struct {
		method, path, body string
		want               int
		message            string
	}{
		{"GET", "/v3/nothing", "", 404, "Not found"},
		{"GET", "/v1/recent", "", 404, "Not found"},
		{"GET", "/v3/music/recent", "", 404, "Not found"}, // served by dta32-site-backend-music
		{"GET", "/v3/blog?page=abc", "", 400, "page must be between 1 and 100000"},
		{"GET", "/v3/blog?source=site,myspace", "", 400, "source must be a comma-separated list of site, medium, devto and twitter"},
		{"GET", "/v3/books?shelf=abandoned", "", 400, "shelf must be currently-reading, read or to-read"},
		{"GET", "/v3/movies?limit=51", "", 400, "limit must be between 1 and 50"},
		{"GET", "/v3/photos?page=0", "", 400, "page must be between 1 and 100000"},
	}
	for _, c := range cases {
		w := do(r, c.method, c.path, c.body, map[string]string{"Content-Type": "application/json"})
		body := envelope(t, w)
		if w.Code != c.want || (c.message != "" && body["message"] != c.message) {
			t.Errorf("%s %s: got %d %v", c.method, c.path, w.Code, body["message"])
		}
	}
}

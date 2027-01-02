package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	twitterscraper "github.com/imperatrona/twitter-scraper"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseMedium(t *testing.T) {
	posts, err := parseMedium(fixture(t, "medium.xml"))
	if err != nil || len(posts) != 1 {
		t.Fatalf("%d posts, %v", len(posts), err)
	}
	p := posts[0]
	if p.ExternalID != "0a1b2c3d4e5f" || p.Slug != "running-k3s-at-home-0a1b2c3d4e5f" ||
		p.URL != "https://medium.com/@dta32/running-k3s-at-home-0a1b2c3d4e5f" ||
		p.Title != "Running k3s at home & on a VPS" || p.Category != "Software Engineering" ||
		p.ImageSource != "https://cdn-images-1.medium.com/max/1024/cover.jpeg" {
		t.Errorf("got %+v", p)
	}
	for _, want := range []string{"### Why", "**fun**", "```\nkubectl get pods\n```", "![graph](https://cdn-images-1.medium.com/max/1024/graph.png)", "https://medium.com/media/abc/href"} {
		if !strings.Contains(p.Content, want) {
			t.Errorf("content lacks %q:\n%s", want, p.Content)
		}
	}
	for _, not := range []string{"cover.jpeg", "my rack", "_/stat"} {
		if strings.Contains(p.Content, not) {
			t.Errorf("content still has %q:\n%s", not, p.Content)
		}
	}
}

func TestDevtoMarkdown(t *testing.T) {
	got := devtoMarkdown("---\ntitle: x\n---\nHi\n{% embed https://dev.to/a/b %}\n{% cta %}\n```liquid\n{% raw %}\n```\n---\nend")
	want := "Hi\n<https://dev.to/a/b>\n\n```liquid\n{% raw %}\n```\n---\nend"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestParseLetterboxd(t *testing.T) {
	movies, err := parseLetterboxd(fixture(t, "letterboxd.xml"))
	if err != nil || len(movies) != 5 { // the list is skipped
		t.Fatalf("%d movies, %v", len(movies), err)
	}
	m := movies[0]
	if m.ExternalID != "1644052177" || m.FilmSlug != "avengers-doomsday" || m.Title != "Avengers: Doomsday" || *m.Year != 2026 ||
		m.WatchedOn.Format(time.DateOnly) != "2026-12-19" || m.Rating != nil || m.Review != "too fast, marvel." || m.HasSpoilers ||
		!strings.Contains(m.ImageSource, "avengers-doomsday-0-600") {
		t.Errorf("got %+v", m)
	}
	if r := movies[1].Review; r != "odysseus should've read about lotus flower first in percy jackson and sea of the monsters" {
		t.Errorf("review %q", r)
	}
	if m := movies[2]; !m.HasSpoilers || m.Review != "all of doctor strange efforts just for nothing" {
		t.Errorf("spoilers: %+v", m)
	}
	if m := movies[4]; m.FilmSlug != "dune-part-two" || *m.Rating != 4.5 || !m.Rewatch || m.Review != "" {
		t.Errorf("logged without a review: %+v", m)
	}
}

func TestParseGoodreads(t *testing.T) {
	script := string(fixture(t, "goodreads-read.js"))
	books, err := parseGoodreads(script, "read")
	if err != nil || len(books) != 2 {
		t.Fatalf("%d books, %v", len(books), err)
	}
	b := books[0]
	if b.ExternalID != "8655151532" || b.Title != "The Sea of Monsters" || b.Author != "Rick Riordan" || *b.Rating != 4 ||
		b.URL != "https://www.goodreads.com/review/show/8655151532" || !strings.HasSuffix(b.Review, "haven't read the first chapter") ||
		b.ImageSource != "https://i.gr-assets.com/images/S/compressed.photo.goodreads.com/books/1530819367l/40727118.jpg" {
		t.Errorf("got %+v", b)
	}
	if books[1].Position != 1 || books[1].Author != "Pramoedya Ananta Toer" {
		t.Errorf("got %+v", books[1])
	}

	reading, err := parseGoodreads(string(fixture(t, "goodreads-reading.js")), "currently-reading")
	if err != nil || len(reading) != 1 || reading[0].Rating != nil || reading[0].Review != "" {
		t.Errorf("reading %+v, %v", reading, err)
	}
	if _, err := parseGoodreads(script, "to-read"); err == nil {
		t.Error("accepted another shelf's answer")
	}
	if _, err := parseGoodreads("<html>sign in</html>", "read"); err == nil {
		t.Error("accepted a page that isn't the widget")
	}
}

func TestDiscogsVinyls(t *testing.T) {
	var p discogsPage
	if err := json.Unmarshal(fixture(t, "discogs.json"), &p); err != nil {
		t.Fatal(err)
	}
	v := p.vinyls()
	if len(v) != 2 { // the CD is skipped
		t.Fatalf("%d vinyls", len(v))
	}
	if v[0].ExternalID != "9001" || v[0].Artist != "Hindia" || *v[0].Year != 2025 || v[0].URL != "https://www.discogs.com/release/101" {
		t.Errorf("got %+v", v[0])
	}
	if v[1].Artist != "MALIQ & D'Essentials & Perunggu" || v[1].Year != nil || v[1].ImageSource != "" {
		t.Errorf("got %+v", v[1])
	}
}

func TestTweetArticle(t *testing.T) {
	a, ok := TweetArticle("mraditya32", "1", "a &amp; b https://dta32.my.id https://pbs.twimg.com/media/x.jpg", "https://pbs.twimg.com/media/x.jpg", time.Now())
	if !ok || a.ImageSource != "https://pbs.twimg.com/media/x.jpg" || a.Content != "a & b https://dta32.my.id" || a.Slug != "" || a.URL != "https://x.com/mraditya32/status/1" {
		t.Errorf("got %+v", a)
	}
	if a, ok := TweetArticle("u", "2", "https://pbs.twimg.com/media/x.jpg", "https://pbs.twimg.com/media/x.jpg", time.Now()); !ok || a.Content != "" {
		t.Errorf("photo only: %v %+v", ok, a)
	}
	if _, ok := TweetArticle("u", "3", " ", "", time.Now()); ok {
		t.Error("kept an empty tweet")
	}
}

func TestTweetImage(t *testing.T) {
	photo, video, gif := twitterscraper.Photo{URL: "p1"}, twitterscraper.Video{Preview: "v"}, twitterscraper.GIF{Preview: "g"}
	for want, tw := range map[string]*twitterscraper.Tweet{
		"p1": {Photos: []twitterscraper.Photo{photo, {URL: "p2"}}, Videos: []twitterscraper.Video{video}},
		"v":  {Videos: []twitterscraper.Video{video}},
		"g":  {GIFs: []twitterscraper.GIF{gif}},
		"":   {},
	} {
		if got := tweetImage(tw); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestWithQuote(t *testing.T) {
	quote := func(text string, q *twitterscraper.Tweet) string {
		return withQuote(&twitterscraper.Tweet{Text: text, QuotedStatus: q})
	}
	q := &twitterscraper.Tweet{ID: "9", Username: "someone", Text: "a &amp; b\nline two https://pbs.twimg.com/media/x.jpg"}
	for _, c := range []struct{ name, got, want string }{
		{"no quote", quote("hi", nil), "hi"},
		{"quote", quote("can confirm", q), "can confirm\nRT @someone: a &amp; b\nline two"},
		{"link to the quoted tweet dropped", quote("can confirm https://twitter.com/someone/status/9", q), "can confirm\nRT @someone: a &amp; b\nline two"},
		{"other links kept", quote("see https://x.com/a/status/99", q), "see https://x.com/a/status/99\nRT @someone: a &amp; b\nline two"},
		{"quoted media only", quote("wow", &twitterscraper.Tweet{ID: "9", Username: "someone", Text: "https://pbs.twimg.com/media/x.jpg"}), "wow\nRT @someone: https://x.com/someone/status/9"},
		{"quoted tweet gone", quote("wow", &twitterscraper.Tweet{}), "wow"},
	} {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, c.got, c.want)
		}
	}
	if a, _ := TweetArticle("u", "1", quote("can confirm", q), "", time.Now()); a.Content != "can confirm\nRT @someone: a & b\nline two" {
		t.Errorf("article: %q", a.Content)
	}
}

func TestR2Put(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		auth := r.Header.Get("Authorization")
		if r.Method != http.MethodPut || r.URL.Path != "/dta32/covers/books/1.jpg" || string(body) != "img" ||
			r.Header.Get("Content-Type") != "image/jpeg" || !strings.Contains(auth, "Credential=key/") || !strings.Contains(auth, "/auto/s3/aws4_request") {
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer srv.Close()
	r2 := &R2{Endpoint: srv.URL, Bucket: "dta32", AccessKey: "key", SecretKey: "secret"}
	if err := r2.Put(context.Background(), "covers/books/1.jpg", "image/jpeg", []byte("img")); err != nil {
		t.Error(err)
	}
	if err := r2.Put(context.Background(), "other", "image/jpeg", nil); err == nil {
		t.Error("a 403 is not an error")
	}
}

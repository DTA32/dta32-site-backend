package client

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/dta32/dta32-site-backend/model"
)

// LetterboxdDiary reads a user's RSS feed: recent films logged with a date, reviewed or not. Films
// only marked as watched aren't in it (`import letterboxd` seeds those).
func LetterboxdDiary(ctx context.Context, user string) ([]model.SyncedMovie, error) {
	resp, err := get(ctx, "https://letterboxd.com/"+url.PathEscape(user)+"/rss/", nil)
	if err != nil {
		return nil, err
	}
	return parseLetterboxd(resp.Body)
}

type letterboxdFeed struct {
	XMLName xml.Name `xml:"rss"`
	Items   []struct {
		Title       string   `xml:"title"`
		Link        string   `xml:"link"`
		GUID        string   `xml:"guid"`
		Description string   `xml:"description"`
		WatchedDate string   `xml:"https://letterboxd.com watchedDate"`
		Rewatch     string   `xml:"https://letterboxd.com rewatch"`
		FilmTitle   string   `xml:"https://letterboxd.com filmTitle"`
		FilmYear    *int     `xml:"https://letterboxd.com filmYear"`
		Rating      *float64 `xml:"https://letterboxd.com memberRating"`
	} `xml:"channel>item"`
}

var (
	// An entry's guid changes from -watch- to -review- when a review is added; the number stays.
	letterboxdEntry = regexp.MustCompile(`^letterboxd-(watch|review)-(\d+)$`)
	filmInURL       = regexp.MustCompile(`/film/([^/]+)/`)
)

func parseLetterboxd(body []byte) ([]model.SyncedMovie, error) {
	var feed letterboxdFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("letterboxd feed: %w", err)
	}
	movies := []model.SyncedMovie{}
	for _, it := range feed.Items {
		guid := letterboxdEntry.FindStringSubmatch(it.GUID)
		if guid == nil { // a list
			continue
		}
		film := filmInURL.FindStringSubmatch(it.Link)
		if film == nil {
			return nil, fmt.Errorf("letterboxd link %q has no film", it.Link)
		}
		m := model.SyncedMovie{
			ExternalID:  guid[2],
			FilmSlug:    film[1],
			Title:       it.FilmTitle,
			Year:        it.FilmYear,
			Rating:      it.Rating,
			Rewatch:     it.Rewatch == "Yes",
			URL:         it.Link,
			HasSpoilers: strings.HasSuffix(it.Title, "(contains spoilers)"),
		}
		if it.WatchedDate != "" { // a review can be posted without a date
			d, err := time.Parse(time.DateOnly, it.WatchedDate)
			if err != nil {
				return nil, fmt.Errorf("letterboxd date: %w", err)
			}
			m.WatchedOn = &d
		}
		doc, err := html.Parse(strings.NewReader(it.Description))
		if err != nil {
			return nil, err
		}
		if img := first(doc, isTag("img")); img != nil {
			m.ImageSource = attr(img, "src")
		}
		if guid[1] == "review" {
			m.Review = letterboxdReview(doc)
		}
		movies = append(movies, m)
	}
	return movies, nil
}

// letterboxdReview is the description without the poster and the spoiler warning.
func letterboxdReview(doc *html.Node) string {
	var parts []string
	for n := first(doc, isTag("body")).FirstChild; n != nil; n = n.NextSibling {
		if t := text(n); t != "" && t != "This review may contain spoilers." {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n\n")
}

// LetterboxdFilm is what a film's public page adds to a row of the CSV export.
type LetterboxdFilm struct{ Slug, URL, Poster string }

// The poster in the page's JSON-LD: the only "image" on Letterboxd's own image host.
var filmPoster = regexp.MustCompile(`"image":"(https://a\.ltrbxd\.com/[^"]+)"`)

// LetterboxdFilmPage follows a boxd.it short link from the export to the film's page.
func LetterboxdFilmPage(ctx context.Context, link string) (LetterboxdFilm, error) {
	if err := pause(ctx, time.Second); err != nil {
		return LetterboxdFilm{}, err
	}
	resp, err := get(ctx, link, nil)
	if err != nil {
		return LetterboxdFilm{}, err
	}
	film := filmInURL.FindStringSubmatch(resp.URL)
	if film == nil {
		return LetterboxdFilm{}, fmt.Errorf("%s leads to %s, not a film", link, resp.URL)
	}
	f := LetterboxdFilm{Slug: film[1], URL: resp.URL}
	if poster := filmPoster.FindSubmatch(resp.Body); poster != nil {
		f.Poster = string(poster[1])
	}
	return f, nil
}

package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/dta32/dta32-site-backend/client"
	"github.com/dta32/dta32-site-backend/model"
	"github.com/dta32/dta32-site-backend/repository"
)

// Radit's accounts.
const (
	mediumUser     = "dta32"
	devtoUser      = "dta32"
	letterboxdUser = "dta32"
	goodreadsUser  = "179107715" // dta32; the widget 404s with the name attached
	discogsUser    = "dta32"
	TwitterUser    = "mraditya32"
)

var jakarta = time.FixedZone("WIB", 7*60*60)

// latestTweets is how many tweets a sync reads. Older ones come from `import tweets`.
const latestTweets = 10

// SyncCredentials are the logins some platforms need; a platform without its own is skipped.
type SyncCredentials struct {
	DiscogsToken     string
	TwitterAuthToken string
	TwitterCSRFToken string
}

// SyncService copies posts, books, movies and records from other platforms into the database.
type SyncService struct {
	blog   *repository.BlogRepository
	books  *repository.BookRepository
	movies *repository.MovieRepository
	vinyls *repository.VinylRepository
	images *ImageStore
	creds  SyncCredentials
}

func NewSyncService(blog *repository.BlogRepository, books *repository.BookRepository, movies *repository.MovieRepository,
	vinyls *repository.VinylRepository, images *ImageStore, creds SyncCredentials) *SyncService {
	return &SyncService{blog: blog, books: books, movies: movies, vinyls: vinyls, images: images, creds: creds}
}

// SyncSources is every platform, in the order `sync all` runs them.
var SyncSources = []string{"medium", "devto", "letterboxd", "goodreads", "discogs", "twitter"}

var errNoCredentials = errors.New("credentials not set")

// Run syncs one platform, or every one for "all". With "all", a platform that fails doesn't stop
// the others, and one without credentials is skipped; the returned error lists the failures.
func (s *SyncService) Run(ctx context.Context, source string) error {
	if source != "all" {
		return s.run(ctx, source)
	}
	var failed []error
	for _, src := range SyncSources {
		switch err := s.run(ctx, src); {
		case errors.Is(err, errNoCredentials):
			slog.Warn("skipped", "source", src, "why", err)
		case err != nil:
			slog.Error("sync failed", "source", src, "err", err)
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

func (s *SyncService) run(ctx context.Context, source string) error {
	var n int
	var err error
	switch source {
	case "medium":
		n, err = s.syncArticles(ctx, model.SourceMedium, func() ([]model.SyncedArticle, error) {
			return client.MediumPosts(ctx, mediumUser)
		})
	case "devto":
		n, err = s.syncArticles(ctx, model.SourceDevto, func() ([]model.SyncedArticle, error) {
			return client.DevtoPosts(ctx, devtoUser)
		})
	case "twitter":
		if s.creds.TwitterAuthToken == "" || s.creds.TwitterCSRFToken == "" {
			return fmt.Errorf("twitter: %w", errNoCredentials)
		}
		n, err = s.syncArticles(ctx, model.SourceTwitter, func() ([]model.SyncedArticle, error) {
			return client.Tweets(ctx, TwitterUser, s.creds.TwitterAuthToken, s.creds.TwitterCSRFToken, latestTweets)
		})
	case "letterboxd":
		n, err = s.syncMovies(ctx)
	case "goodreads":
		n, err = s.syncBooks(ctx)
	case "discogs":
		if s.creds.DiscogsToken == "" {
			return fmt.Errorf("discogs: %w", errNoCredentials)
		}
		n, err = s.syncVinyls(ctx)
	default:
		return fmt.Errorf("unknown source %q; use all, %s", source, strings.Join(SyncSources, ", "))
	}
	if err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}
	slog.Info("synced", "source", source, "items", n)
	return nil
}

// checkEmpty treats an empty answer as a failure when there used to be items: the platform more
// likely changed or blocked us than lost everything.
func checkEmpty(fetched, stored int) error {
	if fetched == 0 && stored > 0 {
		return fmt.Errorf("returned nothing, but %d items are stored; nothing changed", stored)
	}
	return nil
}

func (s *SyncService) syncArticles(ctx context.Context, source string, fetch func() ([]model.SyncedArticle, error)) (int, error) {
	articles, err := fetch()
	if err != nil {
		return 0, err
	}
	stored, err := s.blog.Images(ctx, source)
	if err != nil {
		return 0, err
	}
	if err := checkEmpty(len(articles), len(stored)); err != nil {
		return 0, err
	}
	return len(articles), s.saveArticles(ctx, articles, stored)
}

// ImportTweets stores tweets from an X archive and returns how many were new. Ones already stored
// keep their text, because the sync's version has the text of quoted tweets and the archive lacks
// it; they only get their image when it is missing.
func (s *SyncService) ImportTweets(ctx context.Context, tweets []model.SyncedArticle) (int, error) {
	stored, err := s.blog.Images(ctx, model.SourceTwitter)
	if err != nil {
		return 0, err
	}
	var added []model.SyncedArticle
	for _, t := range tweets {
		old, has := stored[t.ExternalID]
		if !has {
			added = append(added, t)
			continue
		}
		if old.URL != "" || t.ImageSource == "" {
			continue
		}
		if img := s.articleImage(ctx, t, old); img.URL != "" {
			if err := s.blog.SetImage(ctx, t.Source, t.ExternalID, img); err != nil {
				return 0, err
			}
		}
	}
	return len(added), s.saveArticles(ctx, added, nil)
}

func (s *SyncService) articleImage(ctx context.Context, a model.SyncedArticle, stored repository.StoredImage) repository.StoredImage {
	return s.images.Keep(ctx, "blog", a.Source+"-"+a.ExternalID, a.ImageSource, stored)
}

// saveArticles stores articles oldest first, so that ids break ties between posts of one day.
func (s *SyncService) saveArticles(ctx context.Context, articles []model.SyncedArticle, stored map[string]repository.StoredImage) error {
	slices.SortStableFunc(articles, func(a, b model.SyncedArticle) int { return a.Date.Compare(b.Date) })
	for _, a := range articles {
		a.Date = a.Date.In(jakarta) // date_created is a day; use the one Radit posted on
		img := s.articleImage(ctx, a, stored[a.ExternalID])
		if err := s.blog.Save(ctx, a, img); err != nil {
			return fmt.Errorf("save %s: %w", a.URL, err)
		}
	}
	return nil
}

func (s *SyncService) syncMovies(ctx context.Context) (int, error) {
	movies, err := client.LetterboxdDiary(ctx, letterboxdUser)
	if err != nil {
		return 0, err
	}
	stored, err := s.movies.Images(ctx)
	if err != nil {
		return 0, err
	}
	if err := checkEmpty(len(movies), len(stored)); err != nil {
		return 0, err
	}
	for _, m := range slices.Backward(movies) { // oldest first, as for articles
		img := s.images.Keep(ctx, "movies", m.FilmSlug, m.ImageSource, stored[m.ExternalID])
		if err := s.movies.Save(ctx, m, img); err != nil {
			return 0, fmt.Errorf("save %s: %w", m.URL, err)
		}
	}
	return len(movies), nil
}

// SeedMovie stores one film from the Letterboxd export that has no diary entry. It reports false
// when there was nothing to do.
func (s *SyncService) SeedMovie(ctx context.Context, title string, year *int, link string, rating *float64) (bool, error) {
	if has, err := s.movies.HasFilm(ctx, title, year); err != nil || has {
		return false, err
	}
	film, err := client.LetterboxdFilmPage(ctx, link)
	if err != nil {
		return false, err
	}
	img := s.images.Keep(ctx, "movies", film.Slug, film.Poster, repository.StoredImage{})
	return s.movies.SaveSeed(ctx, model.SyncedMovie{
		FilmSlug: film.Slug, Title: title, Year: year, Rating: rating, URL: film.URL,
	}, img)
}

func (s *SyncService) syncBooks(ctx context.Context) (int, error) {
	var books []model.SyncedBook
	complete := true
	for _, shelf := range []string{model.ShelfReading, model.ShelfRead, model.ShelfToRead} {
		list, err := client.GoodreadsShelf(ctx, goodreadsUser, shelf)
		if err != nil {
			return 0, err
		}
		complete = complete && len(list) < client.GoodreadsShelfMax
		books = append(books, list...)
	}
	stored, err := s.books.Images(ctx)
	if err != nil {
		return 0, err
	}
	if err := checkEmpty(len(books), len(stored)); err != nil {
		return 0, err
	}
	ids := make([]string, 0, len(books))
	for _, b := range books {
		img := s.images.Keep(ctx, "books", b.ExternalID, b.ImageSource, stored[b.ExternalID])
		if err := s.books.Save(ctx, b, img); err != nil {
			return 0, fmt.Errorf("save %s: %w", b.URL, err)
		}
		ids = append(ids, b.ExternalID)
	}
	if complete { // a full shelf may hide older books, so only then is a missing one really gone
		if n, err := s.books.MarkRemovedExcept(ctx, ids); err != nil {
			return 0, err
		} else if n > 0 {
			slog.Info("hid books no longer on Goodreads", "count", n)
		}
	}
	return len(books), nil
}

func (s *SyncService) syncVinyls(ctx context.Context) (int, error) {
	vinyls, err := client.DiscogsVinyls(ctx, discogsUser, s.creds.DiscogsToken)
	if err != nil {
		return 0, err
	}
	stored, err := s.vinyls.Images(ctx)
	if err != nil {
		return 0, err
	}
	if err := checkEmpty(len(vinyls), len(stored)); err != nil {
		return 0, err
	}
	ids := make([]string, 0, len(vinyls))
	for _, v := range vinyls {
		img := s.images.Keep(ctx, "vinyls", v.ExternalID, v.ImageSource, stored[v.ExternalID])
		if err := s.vinyls.Save(ctx, v, img); err != nil {
			return 0, fmt.Errorf("save %s: %w", v.URL, err)
		}
		ids = append(ids, v.ExternalID)
	}
	if n, err := s.vinyls.MarkRemovedExcept(ctx, ids); err != nil {
		return 0, err
	} else if n > 0 {
		slog.Info("hid records no longer on Discogs", "count", n)
	}
	return len(vinyls), nil
}

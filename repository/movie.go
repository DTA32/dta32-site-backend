package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/model"
)

type MovieRepository struct{ db *pgxpool.Pool }

func NewMovieRepository(db *pgxpool.Pool) *MovieRepository { return &MovieRepository{db: db} }

// Active lists active movies, latest watched first; films without a watch date come last.
func (r *MovieRepository) Active(ctx context.Context, page, limit int) ([]model.Movie, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, title, year, poster, watched_on, rating::float8, review, has_spoilers, rewatch, url
		FROM movies m WHERE active
		ORDER BY watched_on DESC NULLS LAST, m.id DESC
		LIMIT $1 OFFSET $2`, limit, (page-1)*limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (model.Movie, error) {
		var m model.Movie
		var watched *time.Time
		err := r.Scan(&m.ID, &m.Title, &m.Year, &m.Poster, &watched, &m.Rating, &m.Review, &m.HasSpoilers, &m.Rewatch, &m.URL)
		m.WatchedOn = model.DatePtr(watched)
		return m, err
	})
}

// Images returns the poster of every logged movie, by external id.
func (r *MovieRepository) Images(ctx context.Context) (map[string]StoredImage, error) {
	return storedImages(ctx, r.db, `SELECT external_id, poster, image_source FROM movies WHERE external_id IS NOT NULL`)
}

// Save adds a diary entry or updates everything but active. It replaces the film's seed, if any.
func (r *MovieRepository) Save(ctx context.Context, m model.SyncedMovie, img StoredImage) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO movies (external_id, film_slug, title, year, watched_on, rating, review, has_spoilers, rewatch, url, poster, image_source)
			VALUES ($1, $2, $3, $4, $5, $6::float8, $7, $8, $9, $10, $11, $12)
			ON CONFLICT (external_id) DO UPDATE SET
				film_slug = EXCLUDED.film_slug, title = EXCLUDED.title, year = EXCLUDED.year,
				watched_on = EXCLUDED.watched_on, rating = EXCLUDED.rating, review = EXCLUDED.review,
				has_spoilers = EXCLUDED.has_spoilers, rewatch = EXCLUDED.rewatch, url = EXCLUDED.url,
				poster = EXCLUDED.poster, image_source = EXCLUDED.image_source`,
			m.ExternalID, m.FilmSlug, m.Title, m.Year, m.WatchedOn, m.Rating, m.Review, m.HasSpoilers, m.Rewatch, m.URL, img.URL, img.Source); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM movies WHERE film_slug = $1 AND external_id IS NULL`, m.FilmSlug)
		return err
	})
}

// HasFilm reports whether a film needs no seeding: it is logged, or seeded with a poster.
func (r *MovieRepository) HasFilm(ctx context.Context, title string, year *int) (bool, error) {
	var has bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM movies
			WHERE title = $1 AND year IS NOT DISTINCT FROM $2 AND (external_id IS NOT NULL OR poster <> ''))`,
		title, year).Scan(&has)
	return has, err
}

// SaveSeed adds a film from the CSV export unless it has a diary entry, and reports whether it did.
func (r *MovieRepository) SaveSeed(ctx context.Context, m model.SyncedMovie, img StoredImage) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		INSERT INTO movies (film_slug, title, year, rating, url, poster, image_source)
		SELECT $1, $2, $3, $4::float8, $5, $6, $7
		WHERE NOT EXISTS (SELECT 1 FROM movies WHERE film_slug = $1 AND external_id IS NOT NULL)
		ON CONFLICT (film_slug) WHERE external_id IS NULL DO UPDATE SET
			title = EXCLUDED.title, year = EXCLUDED.year, rating = EXCLUDED.rating, url = EXCLUDED.url,
			poster = EXCLUDED.poster, image_source = EXCLUDED.image_source`,
		m.FilmSlug, m.Title, m.Year, m.Rating, m.URL, img.URL, img.Source)
	return tag.RowsAffected() > 0, err
}

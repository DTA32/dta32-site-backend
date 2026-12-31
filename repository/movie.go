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

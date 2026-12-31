package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/model"
)

type PhotoRepository struct{ db *pgxpool.Pool }

func NewPhotoRepository(db *pgxpool.Pool) *PhotoRepository { return &PhotoRepository{db: db} }

// Active lists active photos by position, then newest first.
func (r *PhotoRepository) Active(ctx context.Context, page, limit int) ([]model.Photo, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, image, caption, taken_on
		FROM photos p WHERE active
		ORDER BY position, taken_on DESC NULLS LAST, p.id DESC
		LIMIT $1 OFFSET $2`, limit, (page-1)*limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (model.Photo, error) {
		var p model.Photo
		var taken *time.Time
		err := r.Scan(&p.ID, &p.Image, &p.Caption, &taken)
		p.TakenOn = model.DatePtr(taken)
		return p, err
	})
}

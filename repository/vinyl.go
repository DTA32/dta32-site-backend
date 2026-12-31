package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/model"
)

type VinylRepository struct{ db *pgxpool.Pool }

func NewVinylRepository(db *pgxpool.Pool) *VinylRepository { return &VinylRepository{db: db} }

// Active lists every active record, latest added first.
func (r *VinylRepository) Active(ctx context.Context) ([]model.Vinyl, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, title, artist, year, cover, url
		FROM vinyls v WHERE active ORDER BY added_at DESC, v.id DESC`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (model.Vinyl, error) {
		var v model.Vinyl
		err := r.Scan(&v.ID, &v.Title, &v.Artist, &v.Year, &v.Cover, &v.URL)
		return v, err
	})
}

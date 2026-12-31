package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/model"
)

type VinylRepository struct{ db *pgxpool.Pool }

func NewVinylRepository(db *pgxpool.Pool) *VinylRepository { return &VinylRepository{db: db} }

// Active lists every active, not removed record, latest added first.
func (r *VinylRepository) Active(ctx context.Context) ([]model.Vinyl, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, title, artist, year, cover, url
		FROM vinyls v WHERE active AND removed_at IS NULL ORDER BY added_at DESC, v.id DESC`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (model.Vinyl, error) {
		var v model.Vinyl
		err := r.Scan(&v.ID, &v.Title, &v.Artist, &v.Year, &v.Cover, &v.URL)
		return v, err
	})
}

// Images returns every stored record's cover, by external id.
func (r *VinylRepository) Images(ctx context.Context) (map[string]StoredImage, error) {
	return storedImages(ctx, r.db, `SELECT external_id, cover, image_source FROM vinyls`)
}

// Save adds a record or updates everything but active.
func (r *VinylRepository) Save(ctx context.Context, v model.SyncedVinyl, img StoredImage) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO vinyls (external_id, title, artist, year, url, added_at, cover, image_source)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (external_id) DO UPDATE SET
			title = EXCLUDED.title, artist = EXCLUDED.artist, year = EXCLUDED.year, url = EXCLUDED.url,
			added_at = EXCLUDED.added_at, cover = EXCLUDED.cover, image_source = EXCLUDED.image_source, removed_at = NULL`,
		v.ExternalID, v.Title, v.Artist, v.Year, v.URL, v.AddedAt, img.URL, img.Source)
	return err
}

// MarkRemovedExcept hides records no longer in the Discogs collection. Save brings one back.
func (r *VinylRepository) MarkRemovedExcept(ctx context.Context, externalIDs []string) (int64, error) {
	tag, err := r.db.Exec(ctx, `UPDATE vinyls SET removed_at = now() WHERE removed_at IS NULL AND external_id <> ALL($1)`, externalIDs)
	return tag.RowsAffected(), err
}

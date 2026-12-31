package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// StoredImage is a synced row's image: our copy's URL and the original it was made from.
type StoredImage struct{ URL, Source string }

// storedImages reads (external id, image, image_source) rows into a map. Its keys are also every
// row already synced.
func storedImages(ctx context.Context, db *pgxpool.Pool, query string, args ...any) (map[string]StoredImage, error) {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	out := map[string]StoredImage{}
	var id string
	var img StoredImage
	_, err = pgx.ForEachRow(rows, []any{&id, &img.URL, &img.Source}, func() error {
		out[id] = img
		return nil
	})
	return out, err
}

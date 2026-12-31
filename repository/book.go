package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/model"
)

type BookRepository struct{ db *pgxpool.Pool }

func NewBookRepository(db *pgxpool.Pool) *BookRepository { return &BookRepository{db: db} }

// Active lists active, not removed books on the given shelves: currently reading first, then read, then
// to-read, each in Goodreads' order.
func (r *BookRepository) Active(ctx context.Context, shelves []string) ([]model.Book, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, title, author, cover, shelf, rating, review, url
		FROM books b WHERE active AND removed_at IS NULL AND shelf = ANY($1)
		ORDER BY array_position(ARRAY['currently-reading', 'read', 'to-read'], shelf), position, b.id`, shelves)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (model.Book, error) {
		var b model.Book
		err := r.Scan(&b.ID, &b.Title, &b.Author, &b.Cover, &b.Shelf, &b.Rating, &b.Review, &b.URL)
		return b, err
	})
}

// Images returns every stored book's cover, by external id.
func (r *BookRepository) Images(ctx context.Context) (map[string]StoredImage, error) {
	return storedImages(ctx, r.db, `SELECT external_id, cover, image_source FROM books`)
}

// Save adds a book or updates everything but active.
func (r *BookRepository) Save(ctx context.Context, b model.SyncedBook, img StoredImage) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO books (external_id, title, author, shelf, rating, review, url, position, cover, image_source)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (external_id) DO UPDATE SET
			title = EXCLUDED.title, author = EXCLUDED.author, shelf = EXCLUDED.shelf, rating = EXCLUDED.rating,
			review = EXCLUDED.review, url = EXCLUDED.url, position = EXCLUDED.position,
			cover = EXCLUDED.cover, image_source = EXCLUDED.image_source, removed_at = NULL`,
		b.ExternalID, b.Title, b.Author, b.Shelf, b.Rating, b.Review, b.URL, b.Position, img.URL, img.Source)
	return err
}

// MarkRemovedExcept hides books no longer on any Goodreads shelf. Save brings one back.
func (r *BookRepository) MarkRemovedExcept(ctx context.Context, externalIDs []string) (int64, error) {
	tag, err := r.db.Exec(ctx, `UPDATE books SET removed_at = now() WHERE removed_at IS NULL AND external_id <> ALL($1)`, externalIDs)
	return tag.RowsAffected(), err
}

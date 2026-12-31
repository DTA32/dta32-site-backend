package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/model"
)

type BookRepository struct{ db *pgxpool.Pool }

func NewBookRepository(db *pgxpool.Pool) *BookRepository { return &BookRepository{db: db} }

// Active lists active books on the given shelves: currently reading first, then read, then
// to-read, each in Goodreads' order.
func (r *BookRepository) Active(ctx context.Context, shelves []string) ([]model.Book, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, title, author, cover, shelf, rating, review, url
		FROM books b WHERE active AND shelf = ANY($1)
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

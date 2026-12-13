package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/model"
)

type QuoteRepository struct{ db *pgxpool.Pool }

func NewQuoteRepository(db *pgxpool.Pool) *QuoteRepository { return &QuoteRepository{db: db} }

// Active lists active quotes in insertion order.
func (r *QuoteRepository) Active(ctx context.Context) ([]model.Quote, error) {
	rows, err := r.db.Query(ctx, `SELECT id, content, active FROM quotes WHERE active ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.Quote])
}

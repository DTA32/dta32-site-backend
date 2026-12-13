package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/model"
)

type ContactRepository struct{ db *pgxpool.Pool }

func NewContactRepository(db *pgxpool.Pool) *ContactRepository { return &ContactRepository{db: db} }

// Active lists active contacts in insertion order. The id is cast to text for the v2 shape, so
// ORDER BY must name the column (c.id), or Postgres would sort the text output (1, 10, 11, 2…).
func (r *ContactRepository) Active(ctx context.Context) ([]model.Contact, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id::text, active, icon, link, platform, username FROM contacts c WHERE active ORDER BY c.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (model.Contact, error) {
		var c model.Contact
		err := r.Scan(&c.ID, &c.Active, &c.Icon, &c.Link, &c.Platform, &c.Username)
		return c, err
	})
}

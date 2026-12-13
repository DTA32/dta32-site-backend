package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/model"
)

type MessageRepository struct{ db *pgxpool.Pool }

func NewMessageRepository(db *pgxpool.Pool) *MessageRepository { return &MessageRepository{db: db} }

func (r *MessageRepository) Insert(ctx context.Context, m model.Message) error {
	_, err := r.db.Exec(ctx, `INSERT INTO messages (name, email, content) VALUES ($1, $2, $3)`, m.Name, m.Email, m.Content)
	return err
}

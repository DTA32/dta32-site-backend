package service

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// HealthService backs /healthz: the database.
type HealthService struct{ db *pgxpool.Pool }

func NewHealthService(db *pgxpool.Pool) *HealthService { return &HealthService{db: db} }

type Health struct {
	Status string `json:"status"`
}

// Check returns an error only when the database is unreachable.
func (s *HealthService) Check(ctx context.Context) (Health, error) {
	if err := s.db.Ping(ctx); err != nil {
		return Health{}, err
	}
	return Health{Status: "ok"}, nil
}

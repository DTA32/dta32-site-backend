package service

import (
	"context"

	"github.com/dta32/dta32-site-backend/repository"
)

type QuoteService struct{ repo *repository.QuoteRepository }

func NewQuoteService(repo *repository.QuoteRepository) *QuoteService {
	return &QuoteService{repo: repo}
}

// List returns the active quotes' text, as v2 did.
func (s *QuoteService) List(ctx context.Context) ([]string, error) {
	quotes, err := s.repo.Active(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(quotes))
	for i, q := range quotes {
		out[i] = q.Content
	}
	return out, nil
}

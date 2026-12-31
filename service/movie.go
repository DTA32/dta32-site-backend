package service

import (
	"context"

	"github.com/dta32/dta32-site-backend/model"
	"github.com/dta32/dta32-site-backend/repository"
)

type MovieService struct{ repo *repository.MovieRepository }

func NewMovieService(repo *repository.MovieRepository) *MovieService {
	return &MovieService{repo: repo}
}

func (s *MovieService) List(ctx context.Context, page, limit int) ([]model.Movie, error) {
	return s.repo.Active(ctx, page, limit)
}

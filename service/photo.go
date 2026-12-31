package service

import (
	"context"

	"github.com/dta32/dta32-site-backend/model"
	"github.com/dta32/dta32-site-backend/repository"
)

type PhotoService struct{ repo *repository.PhotoRepository }

func NewPhotoService(repo *repository.PhotoRepository) *PhotoService {
	return &PhotoService{repo: repo}
}

func (s *PhotoService) List(ctx context.Context, page, limit int) ([]model.Photo, error) {
	return s.repo.Active(ctx, page, limit)
}

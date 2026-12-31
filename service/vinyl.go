package service

import (
	"context"

	"github.com/dta32/dta32-site-backend/model"
	"github.com/dta32/dta32-site-backend/repository"
)

type VinylService struct{ repo *repository.VinylRepository }

func NewVinylService(repo *repository.VinylRepository) *VinylService {
	return &VinylService{repo: repo}
}

func (s *VinylService) Shelf(ctx context.Context) (model.VinylShelf, error) {
	items, err := s.repo.Active(ctx)
	return model.VinylShelf{Total: len(items), Items: items}, err
}

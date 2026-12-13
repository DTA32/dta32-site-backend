package service

import (
	"context"

	"github.com/dta32/dta32-site-backend/model"
	"github.com/dta32/dta32-site-backend/repository"
)

type ContactService struct{ repo *repository.ContactRepository }

func NewContactService(repo *repository.ContactRepository) *ContactService {
	return &ContactService{repo: repo}
}

func (s *ContactService) List(ctx context.Context) ([]model.Contact, error) {
	return s.repo.Active(ctx)
}

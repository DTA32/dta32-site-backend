package service

import (
	"context"

	"github.com/dta32/dta32-site-backend/model"
	"github.com/dta32/dta32-site-backend/repository"
)

type BookService struct{ repo *repository.BookRepository }

func NewBookService(repo *repository.BookRepository) *BookService { return &BookService{repo: repo} }

// List returns one shelf, or all of them when shelf is "".
func (s *BookService) List(ctx context.Context, shelf string) ([]model.Book, error) {
	switch shelf {
	case "":
		return s.repo.Active(ctx, []string{model.ShelfReading, model.ShelfRead, model.ShelfToRead})
	case model.ShelfReading, model.ShelfRead, model.ShelfToRead:
		return s.repo.Active(ctx, []string{shelf})
	}
	return nil, inputErr("shelf must be currently-reading, read or to-read")
}

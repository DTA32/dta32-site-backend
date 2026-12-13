package service

import (
	"context"
	"strings"

	"github.com/dta32/dta32-site-backend/model"
	"github.com/dta32/dta32-site-backend/repository"
)

// BlogService serves the blog (v2: /api/v2/blog/*), keeping v2's request params and data.
type BlogService struct{ repo *repository.BlogRepository }

func NewBlogService(repo *repository.BlogRepository) *BlogService { return &BlogService{repo: repo} }

func (s *BlogService) List(ctx context.Context, q model.BlogQuery) ([]model.ArticlePreview, error) {
	q.Category = strings.TrimSpace(q.Category)
	return s.repo.Articles(ctx, q)
}

// Article returns the active article with this slug, or ErrNotFound.
func (s *BlogService) Article(ctx context.Context, slug string) (*model.Article, error) {
	a, err := s.repo.Article(ctx, slug)
	if err == nil && a == nil {
		return nil, ErrNotFound
	}
	return a, err
}

func (s *BlogService) Categories(ctx context.Context) ([]string, error) {
	return s.repo.CategoryNames(ctx)
}

// CategoryDescription finds a category by its URL slug: dashes stand for spaces, any case.
func (s *BlogService) CategoryDescription(ctx context.Context, slug string) (string, error) {
	d, err := s.repo.CategoryDescription(ctx, strings.ReplaceAll(slug, "-", " "))
	if err != nil {
		return "", err
	}
	if d == nil {
		return "", ErrNotFound
	}
	return *d, nil
}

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

// defaultSources is GET /v3/blog without ?source=.
var defaultSources = []string{model.SourceSite, model.SourceMedium, model.SourceDevto, model.SourceTwitter}

// previewTweets is how many tweets ?preview=true keeps. There are far more tweets than articles, so
// without a cap they'd fill the home page's blog row.
const previewTweets = 3

// List returns one page of article previews. sources is a comma-separated list of model.Source*
// values, "" = all. preview keeps only the latest tweets.
func (s *BlogService) List(ctx context.Context, q model.BlogQuery, sources string, preview bool) (*model.ArticleList, error) {
	q.Category = strings.TrimSpace(q.Category)
	if preview {
		q.MaxTweets = previewTweets
	}
	q.Sources = defaultSources
	if sources != "" {
		q.Sources = strings.Split(sources, ",")
		for _, src := range q.Sources {
			switch src {
			case model.SourceSite, model.SourceMedium, model.SourceDevto, model.SourceTwitter:
			default:
				return nil, inputErr("source must be a comma-separated list of site, medium, devto and twitter")
			}
		}
	}
	total, err := s.repo.CountArticles(ctx, q)
	if err != nil {
		return nil, err
	}
	items, err := s.repo.Articles(ctx, q)
	if err != nil {
		return nil, err
	}
	return &model.ArticleList{Total: total, Items: items}, nil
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

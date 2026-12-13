package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/model"
)

// BlogRepository reads blog_articles and blog_categories (migrations/002_site.sql).
type BlogRepository struct{ db *pgxpool.Pool }

func NewBlogRepository(db *pgxpool.Pool) *BlogRepository { return &BlogRepository{db: db} }

// Articles lists active articles, newest first. Category matches case-insensitively; "" = all.
func (r *BlogRepository) Articles(ctx context.Context, q model.BlogQuery) ([]model.ArticlePreview, error) {
	rows, err := r.db.Query(ctx, `
		SELECT slug, image, category, title, left(content, 200)
		FROM blog_articles
		WHERE active AND ($1 = '' OR lower(category) = lower($1))
		ORDER BY date_created DESC, id DESC
		LIMIT $2 OFFSET $3`, q.Category, q.Limit, (q.Page-1)*q.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (model.ArticlePreview, error) {
		var p model.ArticlePreview
		err := r.Scan(&p.Slug, &p.Image, &p.Category, &p.Title, &p.Description)
		return p, err
	})
}

// Article returns the active article with this slug, or nil.
func (r *BlogRepository) Article(ctx context.Context, slug string) (*model.Article, error) {
	var a model.Article
	var created time.Time
	err := r.db.QueryRow(ctx, `
		SELECT id::text, active, category, content, date_created, image, slug, title
		FROM blog_articles WHERE slug = $1 AND active`, slug).
		Scan(&a.ID, &a.Active, &a.Category, &a.Content, &created, &a.Image, &a.Slug, &a.Title)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	a.DateCreated = model.Date(created)
	return &a, err
}

// CategoryNames returns every blog category name in insertion order.
func (r *BlogRepository) CategoryNames(ctx context.Context) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT name FROM blog_categories ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// CategoryDescription finds a category by case-insensitive name; nil when absent.
func (r *BlogRepository) CategoryDescription(ctx context.Context, name string) (*string, error) {
	var d string
	err := r.db.QueryRow(ctx, `SELECT description FROM blog_categories WHERE lower(name) = lower($1)`, name).Scan(&d)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &d, err
}

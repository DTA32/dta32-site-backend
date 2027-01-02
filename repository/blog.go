package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/model"
)

// BlogRepository reads blog_articles and blog_categories (migrations/002_site.sql, 003_social.sql).
type BlogRepository struct{ db *pgxpool.Pool }

func NewBlogRepository(db *pgxpool.Pool) *BlogRepository { return &BlogRepository{db: db} }

// matchingArticles selects the articles of a model.BlogQuery, before paging: $1 category, $2 sources,
// $3 max tweets. The tweets are counted over the whole list, so pages don't repeat or skip any.
const matchingArticles = `
	FROM blog_articles
	WHERE active AND source = ANY($2) AND ($1 = '' OR lower(category) = lower($1))
	  AND ($3 = 0 OR source <> 'twitter' OR id IN (
		SELECT id FROM blog_articles
		WHERE active AND source = 'twitter' AND ($1 = '' OR lower(category) = lower($1))
		ORDER BY date_created DESC, id DESC
		LIMIT $3))`

// CountArticles returns how many articles match q on all pages together.
func (r *BlogRepository) CountArticles(ctx context.Context, q model.BlogQuery) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT count(*)`+matchingArticles, q.Category, q.Sources, q.MaxTweets).Scan(&n)
	return n, err
}

// Articles lists one page of the active articles from q.Sources, newest first. Category matches
// case-insensitively; "" = all.
func (r *BlogRepository) Articles(ctx context.Context, q model.BlogQuery) ([]model.ArticlePreview, error) {
	rows, err := r.db.Query(ctx, `
		SELECT slug, image, category, title,
		       CASE WHEN source = 'twitter' THEN content ELSE left(content, 200) END,
		       date_created, source, source_url`+matchingArticles+`
		ORDER BY date_created DESC, id DESC
		LIMIT $4 OFFSET $5`, q.Category, q.Sources, q.MaxTweets, q.Limit, (q.Page-1)*q.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (model.ArticlePreview, error) {
		var p model.ArticlePreview
		var created time.Time
		err := r.Scan(&p.Slug, &p.Image, &p.Category, &p.Title, &p.Description, &created, &p.Source, &p.SourceURL)
		p.DateCreated = model.Date(created)
		return p, err
	})
}

// Article returns the active article with this slug, or nil. Tweets have no slug, so never match.
func (r *BlogRepository) Article(ctx context.Context, slug string) (*model.Article, error) {
	var a model.Article
	var created time.Time
	err := r.db.QueryRow(ctx, `
		SELECT id::text, active, category, content, date_created, image, slug, title, source, source_url
		FROM blog_articles WHERE slug = $1 AND active`, slug).
		Scan(&a.ID, &a.Active, &a.Category, &a.Content, &created, &a.Image, &a.Slug, &a.Title, &a.Source, &a.SourceURL)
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

// Images returns the stored image of every article synced from source, by external id.
func (r *BlogRepository) Images(ctx context.Context, source string) (map[string]StoredImage, error) {
	return storedImages(ctx, r.db, `SELECT external_id, image, image_source FROM blog_articles WHERE source = $1`, source)
}

// SetImage gives an article already stored its image.
func (r *BlogRepository) SetImage(ctx context.Context, source, externalID string, img StoredImage) error {
	_, err := r.db.Exec(ctx, `
		UPDATE blog_articles SET image = $3, image_source = $4 WHERE source = $1 AND external_id = $2`,
		source, externalID, img.URL, img.Source)
	return err
}

// Save adds a synced article or updates its text and image. Slug, category, date and active are
// only set on insert: links must not break, and Radit may change the others by SQL.
func (r *BlogRepository) Save(ctx context.Context, a model.SyncedArticle, img StoredImage) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO blog_articles
			(source, external_id, slug, title, category, content, source_url, date_created, image, image_source)
		VALUES ($1, $2, nullif($3, ''), $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (source, external_id) DO UPDATE SET
			title = EXCLUDED.title, content = EXCLUDED.content, source_url = EXCLUDED.source_url,
			image = EXCLUDED.image, image_source = EXCLUDED.image_source`,
		a.Source, a.ExternalID, a.Slug, a.Title, a.Category, a.Content, a.URL, a.Date, img.URL, img.Source)
	return err
}

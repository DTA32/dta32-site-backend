package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/importer"
)

// SiteImportCounts is inserted/skipped per table for `import site`.
type SiteImportCounts map[string][2]int

// ImportSite loads a Mongo export into the site tables in one transaction. Rows that already exist
// (matched by natural key) are skipped and never overwritten, so it can re-run to pick up new
// messages: articles by slug, categories by name (any case), contacts by platform+username+link,
// quotes by content, messages by email+content+created_at.
func ImportSite(ctx context.Context, db *pgxpool.Pool, d importer.SiteData) (SiteImportCounts, error) {
	out := SiteImportCounts{}
	tx, err := db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	count := func(table string, tag pgconn.CommandTag, err error) error {
		if err != nil {
			return fmt.Errorf("%s: %w", table, err)
		}
		c := out[table]
		if tag.RowsAffected() > 0 {
			c[0]++
		} else {
			c[1]++
		}
		out[table] = c
		return nil
	}
	for _, a := range d.Articles {
		tag, err := tx.Exec(ctx, `
			INSERT INTO blog_articles (slug, title, category, content, image, date_created, active)
			VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (slug) DO NOTHING`,
			a.Slug, a.Title, a.Category, a.Content, a.Image, a.DateCreated, a.Active)
		if err := count("blog_articles", tag, err); err != nil {
			return nil, err
		}
	}
	for _, c := range d.Categories {
		tag, err := tx.Exec(ctx, `
			INSERT INTO blog_categories (name, description) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			c.Name, c.Description)
		if err := count("blog_categories", tag, err); err != nil {
			return nil, err
		}
	}
	for _, c := range d.Contacts {
		tag, err := tx.Exec(ctx, `
			INSERT INTO contacts (platform, username, icon, link, active)
			SELECT $1, $2, $3, $4, $5
			WHERE NOT EXISTS (SELECT 1 FROM contacts WHERE platform = $1 AND username = $2 AND link = $4)`,
			c.Platform, c.Username, c.Icon, c.Link, c.Active)
		if err := count("contacts", tag, err); err != nil {
			return nil, err
		}
	}
	for _, q := range d.Quotes {
		tag, err := tx.Exec(ctx, `
			INSERT INTO quotes (content, active) SELECT $1, $2
			WHERE NOT EXISTS (SELECT 1 FROM quotes WHERE content = $1)`, q.Content, q.Active)
		if err := count("quotes", tag, err); err != nil {
			return nil, err
		}
	}
	for _, m := range d.Messages {
		tag, err := tx.Exec(ctx, `
			INSERT INTO messages (name, email, content, created_at) SELECT $1, $2, $3, $4
			WHERE NOT EXISTS (SELECT 1 FROM messages WHERE email = $2 AND content = $3 AND created_at = $4)`,
			m.Name, m.Email, m.Content, m.CreatedAt)
		if err := count("messages", tag, err); err != nil {
			return nil, err
		}
	}
	return out, tx.Commit(ctx)
}

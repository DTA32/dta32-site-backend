package model

import "time"

// Blog types keep dta32-site's v2 response shapes (decision D25) and only add fields to them, except
// ArticleList: v2 returned the bare array.

// Date renders like v2's Prisma @db.Date output: 2024-02-29T00:00:00.000Z.
type Date time.Time

func (d Date) MarshalJSON() ([]byte, error) {
	return []byte(`"` + time.Time(d).UTC().Format("2006-01-02T15:04:05.000Z") + `"`), nil
}

// DatePtr converts a nullable date column.
func DatePtr(t *time.Time) *Date {
	if t == nil {
		return nil
	}
	d := Date(*t)
	return &d
}

// Where a blog article comes from (blog_articles.source).
const (
	SourceSite    = "site"
	SourceMedium  = "medium"
	SourceDevto   = "devto"
	SourceTwitter = "twitter"
)

type Article struct {
	ID          string `json:"id"`
	Active      bool   `json:"active"`
	Category    string `json:"category"`
	Content     string `json:"content"`
	DateCreated Date   `json:"date_created"`
	Image       string `json:"image"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Source      string `json:"source"`
	SourceURL   string `json:"source_url"` // the original on Medium or DEV; "" for the site's own
}

// ArticleList is GET /v3/blog's data: one page of items, and how many there are on all pages.
type ArticleList struct {
	Total int              `json:"total"`
	Items []ArticlePreview `json:"items"`
}

// ArticlePreview is one item of GET /v3/blog. Description is the first 200 characters of content,
// or a tweet's whole text. Tweets have no page here: Slug is null and Title empty.
type ArticlePreview struct {
	Slug        *string `json:"slug"`
	Image       string  `json:"image"`
	Category    string  `json:"category"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	DateCreated Date    `json:"date_created"`
	Source      string  `json:"source"`
	SourceURL   string  `json:"source_url"`
}

// BlogQuery is GET /v3/blog's paging and filters.
type BlogQuery struct {
	Page      int
	Limit     int
	Category  string   // "" = all; matched case-insensitively
	Sources   []string // Source* values
	MaxTweets int      // only the latest this many tweets, over all pages; 0 = all
}

// SyncedArticle is a post or tweet fetched from another platform.
type SyncedArticle struct {
	Source      string
	ExternalID  string
	Slug        string // "" for tweets
	Title       string
	Category    string
	Content     string // markdown; plain text for tweets
	URL         string
	ImageSource string
	Date        time.Time
}

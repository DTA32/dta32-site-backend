package model

import "time"

// Blog types keep dta32-site's v2 response shapes (decision D25).

// Date renders like v2's Prisma @db.Date output: 2024-02-29T00:00:00.000Z.
type Date time.Time

func (d Date) MarshalJSON() ([]byte, error) {
	return []byte(`"` + time.Time(d).UTC().Format("2006-01-02T15:04:05.000Z") + `"`), nil
}

type Article struct {
	ID          string `json:"id"`
	Active      bool   `json:"active"`
	Category    string `json:"category"`
	Content     string `json:"content"`
	DateCreated Date   `json:"date_created"`
	Image       string `json:"image"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
}

// ArticlePreview is one item of GET /v3/blog; Description is the first 200 characters of content.
type ArticlePreview struct {
	Slug        string `json:"slug"`
	Image       string `json:"image"`
	Category    string `json:"category"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// BlogQuery is GET /v3/blog's paging and filter.
type BlogQuery struct {
	Page     int
	Limit    int
	Category string // "" = all; matched case-insensitively
}

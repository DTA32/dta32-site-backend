package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/dta32/dta32-site-backend/model"
)

type devtoPost struct {
	ID           int       `json:"id"`
	Title        string    `json:"title"`
	Slug         string    `json:"slug"`
	URL          string    `json:"url"`
	CanonicalURL string    `json:"canonical_url"`
	CoverImage   string    `json:"cover_image"`
	Tags         []string  `json:"tag_list"`
	PublishedAt  time.Time `json:"published_at"`
}

// DevtoPosts lists a user's published posts through DEV's public API, then fetches each one's
// markdown. Cross-posts (canonical URL elsewhere) are skipped: the original is synced or lives here.
func DevtoPosts(ctx context.Context, user string) ([]model.SyncedArticle, error) {
	resp, err := get(ctx, "https://dev.to/api/articles?per_page=100&username="+url.QueryEscape(user), nil)
	if err != nil {
		return nil, err
	}
	var list []devtoPost
	if err := json.Unmarshal(resp.Body, &list); err != nil {
		return nil, fmt.Errorf("dev.to list: %w", err)
	}
	posts := make([]model.SyncedArticle, 0, len(list))
	for _, p := range list {
		if p.CanonicalURL != "" && p.CanonicalURL != p.URL {
			continue
		}
		if err := pause(ctx, time.Second); err != nil {
			return nil, err
		}
		resp, err := get(ctx, fmt.Sprintf("https://dev.to/api/articles/%d", p.ID), nil)
		if err != nil {
			return nil, err
		}
		var full struct {
			Body string `json:"body_markdown"`
		}
		if err := json.Unmarshal(resp.Body, &full); err != nil {
			return nil, fmt.Errorf("dev.to post %d: %w", p.ID, err)
		}
		posts = append(posts, devtoArticle(p, full.Body))
	}
	return posts, nil
}

func devtoArticle(p devtoPost, body string) model.SyncedArticle {
	category := "DEV"
	if len(p.Tags) > 0 {
		category = tagName(p.Tags[0])
	}
	return model.SyncedArticle{
		Source:      model.SourceDevto,
		ExternalID:  fmt.Sprint(p.ID),
		Slug:        p.Slug,
		Title:       p.Title,
		Category:    category,
		Content:     devtoMarkdown(body),
		URL:         p.URL,
		ImageSource: p.CoverImage,
		Date:        p.PublishedAt,
	}
}

var (
	frontMatter = regexp.MustCompile(`(?s)\A---\r?\n.*?\r?\n---\r?\n`)
	liquidTag   = regexp.MustCompile(`\{%-?\s*(.*?)\s*-?%\}`)
)

// devtoMarkdown drops front matter and turns DEV's embeds ({% embed https://… %}) into plain
// links. Other liquid tags mean nothing outside DEV and are removed. Code blocks are left alone.
func devtoMarkdown(body string) string {
	lines := strings.Split(frontMatter.ReplaceAllString(body, ""), "\n")
	fence := ""
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = trimmed[:3]
			continue
		}
		lines[i] = liquidTag.ReplaceAllStringFunc(line, func(tag string) string {
			if link := urlInText.FindString(tag); link != "" {
				return "<" + link + ">"
			}
			return ""
		})
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

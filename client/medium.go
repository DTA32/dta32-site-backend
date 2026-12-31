package client

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2"
	"golang.org/x/net/html"

	"github.com/dta32/dta32-site-backend/model"
)

// MediumPosts reads a user's RSS feed: their latest 10 posts, with the full text except for
// member-only posts, which Medium cuts short.
func MediumPosts(ctx context.Context, user string) ([]model.SyncedArticle, error) {
	resp, err := get(ctx, "https://medium.com/feed/@"+url.PathEscape(user), nil)
	if err != nil {
		return nil, err
	}
	return parseMedium(resp.Body)
}

type mediumFeed struct {
	XMLName xml.Name `xml:"rss"`
	Items   []struct {
		Title      string   `xml:"title"`
		Link       string   `xml:"link"`
		GUID       string   `xml:"guid"`
		Categories []string `xml:"category"`
		PubDate    string   `xml:"pubDate"`
		Content    string   `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
	} `xml:"channel>item"`
}

func parseMedium(body []byte) ([]model.SyncedArticle, error) {
	var feed mediumFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("medium feed: %w", err)
	}
	posts := make([]model.SyncedArticle, 0, len(feed.Items))
	for _, it := range feed.Items {
		link, err := url.Parse(strings.TrimSpace(it.Link))
		if err != nil {
			return nil, fmt.Errorf("medium link %q: %w", it.Link, err)
		}
		link.RawQuery = "" // ?source=rss-…
		published, err := time.Parse(time.RFC1123, it.PubDate)
		if err != nil {
			return nil, fmt.Errorf("medium date %q: %w", it.PubDate, err)
		}
		content, cover, err := mediumContent(it.Content)
		if err != nil {
			return nil, err
		}
		category := "Medium"
		if len(it.Categories) > 0 {
			category = tagName(it.Categories[0])
		}
		posts = append(posts, model.SyncedArticle{
			Source:      model.SourceMedium,
			ExternalID:  path.Base(it.GUID), // https://medium.com/p/<id>
			Slug:        path.Base(link.Path),
			Title:       html.UnescapeString(it.Title),
			Category:    category,
			Content:     content,
			URL:         link.String(),
			ImageSource: cover,
			Date:        published,
		})
	}
	return posts, nil
}

var urlInText = regexp.MustCompile(`https://[^\s"'<>]+`)

// mediumContent converts a post to markdown and picks its first image as the cover. When the post
// opens with that image it is taken out of the text, because the page shows the cover on top.
func mediumContent(src string) (markdown, cover string, err error) {
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		return "", "", err
	}
	var drop []*html.Node
	seenText := false
	walk(doc, func(n *html.Node) bool {
		if n.Type == html.TextNode && strings.TrimSpace(n.Data) != "" {
			seenText = true
		}
		if n.Type != html.ElementNode {
			return true
		}
		switch n.Data {
		case "img":
			img := attr(n, "src")
			if strings.Contains(img, "medium.com/_/stat") { // view counter
				drop = append(drop, n)
			} else if cover == "" {
				cover = img
				if !seenText {
					if n.Parent.Data == "figure" {
						n = n.Parent
					}
					drop = append(drop, n)
				}
			}
			return false
		case "figure":
			// A leading figure's caption must not count as text before its own image.
			if img := first(n, isTag("img")); img != nil && cover == "" && !seenText {
				cover = attr(img, "src")
				drop = append(drop, n)
				return false
			}
		case "iframe":
			// Embeds: the parser keeps an iframe's inner HTML as text, with a link in it.
			link := attr(n, "src")
			if link == "" && n.FirstChild != nil {
				link = urlInText.FindString(n.FirstChild.Data)
			}
			if link == "" {
				drop = append(drop, n)
				return false
			}
			n.Data, n.DataAtom = "a", 0
			n.Attr = []html.Attribute{{Key: "href", Val: link}}
			for n.FirstChild != nil {
				n.RemoveChild(n.FirstChild)
			}
			n.AppendChild(&html.Node{Type: html.TextNode, Data: link})
			return false
		}
		return true
	})
	for _, n := range drop {
		n.Parent.RemoveChild(n)
	}
	md, err := htmltomarkdown.ConvertNode(doc)
	return strings.TrimSpace(string(md)), cover, err
}

package client

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/dta32/dta32-site-backend/model"
)

// GoodreadsShelfMax is the most books the widget returns for one shelf.
const GoodreadsShelfMax = 100

// GoodreadsShelf reads one of a user's shelves through the widget Goodreads offers for embedding
// on other sites: a script holding the shelf as an HTML string. The shelf RSS feeds are gone since
// October 2026 and shelf pages need a login. The widget has no read dates and cuts long reviews.
func GoodreadsShelf(ctx context.Context, userID, shelf string) ([]model.SyncedBook, error) {
	q := url.Values{
		"shelf": {shelf}, "sort": {"date_read"}, "order": {"d"},
		"num_books": {strconv.Itoa(GoodreadsShelfMax)}, "cover_size": {"medium"},
		"show_title": {"1"}, "show_author": {"1"}, "show_cover": {"1"}, "show_rating": {"1"}, "show_review": {"1"},
		// Goodreads caches the answer per widget_id and ignores every other parameter after that,
		// shelf included, so each request needs a new one.
		"widget_id": {strconv.FormatInt(time.Now().UnixNano(), 10)},
	}
	resp, err := get(ctx, "https://www.goodreads.com/review/custom_widget/"+url.PathEscape(userID)+".books?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	return parseGoodreads(string(resp.Body), shelf)
}

const widgetStart = "var widget_code = '"

// coverSize is the resize suffix in cover URLs; without it they serve the full image.
var coverSize = regexp.MustCompile(`\._S[XY]\d+_`)

func parseGoodreads(script, shelf string) ([]model.SyncedBook, error) {
	_, rest, ok := strings.Cut(script, widgetStart)
	if !ok {
		return nil, errors.New("goodreads widget: no widget_code in the script")
	}
	markup, err := jsString(rest)
	if err != nil {
		return nil, fmt.Errorf("goodreads widget: %w", err)
	}
	doc, err := html.Parse(strings.NewReader(markup))
	if err != nil {
		return nil, err
	}
	// The header links to the shelf shown. Anything else means a cached or default list.
	header := first(doc, func(n *html.Node) bool {
		link, err := url.Parse(attr(n, "href"))
		return err == nil && strings.HasPrefix(link.Path, "/review/list/") && link.Query().Get("shelf") == shelf
	})
	if header == nil {
		return nil, fmt.Errorf("goodreads widget: answer is not the %q shelf", shelf)
	}

	books := []model.SyncedBook{}
	var bad error
	walk(doc, func(n *html.Node) bool {
		if !part("each_container")(n) {
			return true
		}
		b, err := goodreadsBook(n)
		if err != nil {
			bad = err
		}
		b.Shelf, b.Position = shelf, len(books)
		books = append(books, b)
		return false
	})
	return books, bad
}

// part matches one of the widget's divs: gr_custom_<name>_<widget_id>.
func part(name string) func(*html.Node) bool {
	return func(n *html.Node) bool {
		return n.Type == html.ElementNode && strings.HasPrefix(attr(n, "class"), "gr_custom_"+name+"_")
	}
}

func goodreadsBook(n *html.Node) (model.SyncedBook, error) {
	var b model.SyncedBook
	title := first(n, part("title"))
	if title == nil {
		return b, errors.New("goodreads widget: a book has no title")
	}
	link := first(title, isTag("a"))
	if link == nil {
		return b, errors.New("goodreads widget: a book has no link")
	}
	review, err := url.Parse(attr(link, "href"))
	if err != nil {
		return b, err
	}
	review.RawQuery = ""
	b.Title, b.URL, b.ExternalID = text(title), review.String(), path.Base(review.Path)
	if _, err := strconv.ParseInt(b.ExternalID, 10, 64); err != nil {
		return b, fmt.Errorf("goodreads widget: no review id in %q", b.URL)
	}
	if author := first(n, part("author")); author != nil {
		b.Author = strings.TrimSpace(strings.TrimPrefix(text(author), "by"))
		if a := first(author, isTag("a")); a != nil {
			b.Author = text(a)
		}
	}
	if r := first(n, part("review")); r != nil {
		b.Review = text(r)
	}
	if cover := first(n, part("book_container")); cover != nil {
		if img := first(cover, isTag("img")); img != nil && !strings.Contains(attr(img, "src"), "nophoto") {
			b.ImageSource = coverSize.ReplaceAllString(attr(img, "src"), "")
		}
	}
	if stars := first(n, part("rating")); stars != nil {
		rating := 0
		walk(stars, func(n *html.Node) bool {
			if n.Type == html.ElementNode && strings.HasSuffix(attr(n, "src"), "star_active.png") {
				rating++
			}
			return true
		})
		if rating > 0 {
			b.Rating = &rating
		}
	}
	return b, nil
}

// jsString decodes a single-quoted JavaScript string; s starts right after the opening quote.
func jsString(s string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			return b.String(), nil
		case '\\':
			i++
			if i == len(s) {
				return "", errors.New("unterminated string")
			}
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
			case 't':
				b.WriteByte('\t')
			case 'u':
				if i+4 >= len(s) {
					return "", errors.New("bad \\u escape")
				}
				r, err := strconv.ParseUint(s[i+1:i+5], 16, 32)
				if err != nil {
					return "", fmt.Errorf("bad \\u escape: %w", err)
				}
				b.WriteRune(rune(r))
				i += 4
			default: // \" \' \/ \\
				b.WriteByte(s[i])
			}
		default:
			b.WriteByte(s[i])
		}
	}
	return "", errors.New("unterminated string")
}

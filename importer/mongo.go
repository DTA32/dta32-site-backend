package importer

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

// Site content from dta32-site's Mongo Atlas database (decision D24), as written by
//   mongoexport --uri "$MONGO_URL" -c <collection> -o <dir>/<collection>.json
// one Extended JSON document per line (relaxed or canonical). --jsonArray output also works.

type SiteArticle struct {
	Slug, Title, Category, Content, Image string
	DateCreated                           time.Time
	Active                                bool
}

type SiteCategory struct{ Name, Description string }

type SiteContact struct {
	Platform, Username, Icon, Link string
	Active                         bool
}

type SiteQuote struct {
	Content string
	Active  bool
}

type SiteMessage struct {
	Name, Email, Content string
	CreatedAt            time.Time // the ObjectId's timestamp; Mongo stored no date
}

type SiteData struct {
	Articles   []SiteArticle
	Categories []SiteCategory
	Contacts   []SiteContact
	Quotes     []SiteQuote
	Messages   []SiteMessage
}

func (d SiteData) String() string {
	return fmt.Sprintf("articles %d, categories %d, contacts %d, quotes %d, messages %d\n",
		len(d.Articles), len(d.Categories), len(d.Contacts), len(d.Quotes), len(d.Messages))
}

type oid struct {
	OID string `json:"$oid"`
}

// Time is the creation time embedded in the first 4 bytes of an ObjectId.
func (o oid) Time() (time.Time, error) {
	b, err := hex.DecodeString(o.OID)
	if err != nil || len(b) != 12 {
		return time.Time{}, fmt.Errorf("bad ObjectId %q", o.OID)
	}
	return time.Unix(int64(b[0])<<24|int64(b[1])<<16|int64(b[2])<<8|int64(b[3]), 0).UTC(), nil
}

// ejsonDate accepts {"$date":"2024-02-29T00:00:00Z"} (relaxed), {"$date":{"$numberLong":"…"}}
// (canonical) and {"$date": 1709164800000}.
type ejsonDate struct{ time.Time }

func (d *ejsonDate) UnmarshalJSON(b []byte) error {
	var w struct {
		Date json.RawMessage `json:"$date"`
	}
	if err := json.Unmarshal(b, &w); err != nil {
		return err
	}
	var s string
	if json.Unmarshal(w.Date, &s) == nil {
		t, err := time.Parse(time.RFC3339Nano, s)
		d.Time = t.UTC()
		return err
	}
	var nl struct {
		N string `json:"$numberLong"`
	}
	var ms int64
	if json.Unmarshal(w.Date, &nl) == nil && nl.N != "" {
		n, err := strconv.ParseInt(nl.N, 10, 64)
		if err != nil {
			return err
		}
		ms = n
	} else if err := json.Unmarshal(w.Date, &ms); err != nil {
		return fmt.Errorf("unsupported $date %s", w.Date)
	}
	d.Time = time.UnixMilli(ms).UTC()
	return nil
}

// ReadSite loads <dir>/{article,blog_category,contact,quote,message}.json. A missing file is an
// error, so a partial export can't silently skip a collection. Rows come back in ObjectId order,
// which is Mongo's insertion order.
func ReadSite(dir string) (SiteData, error) {
	var d SiteData
	type article struct {
		ID          oid       `json:"_id"`
		Slug        string    `json:"slug"`
		Title       string    `json:"title"`
		Category    string    `json:"category"`
		Content     string    `json:"content"`
		Image       string    `json:"image"`
		DateCreated ejsonDate `json:"date_created"`
		Active      bool      `json:"active"`
	}
	type category struct {
		ID          oid    `json:"_id"`
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	type contact struct {
		ID       oid    `json:"_id"`
		Platform string `json:"platform"`
		Username string `json:"username"`
		Icon     string `json:"icon"`
		Link     string `json:"link"`
		Active   bool   `json:"active"`
	}
	type quote struct {
		ID      oid    `json:"_id"`
		Content string `json:"content"`
		Active  bool   `json:"active"`
	}
	type message struct {
		ID      oid    `json:"_id"`
		Name    string `json:"name"`
		Email   string `json:"email"`
		Content string `json:"content"`
	}

	var arts []article
	var cats []category
	var cons []contact
	var qs []quote
	var msgs []message
	for name, dst := range map[string]any{"article": &arts, "blog_category": &cats, "contact": &cons, "quote": &qs, "message": &msgs} {
		if err := readEJSON(filepath.Join(dir, name+".json"), dst); err != nil {
			return d, err
		}
	}
	sortByOID(arts, func(a article) string { return a.ID.OID })
	sortByOID(cats, func(a category) string { return a.ID.OID })
	sortByOID(cons, func(a contact) string { return a.ID.OID })
	sortByOID(qs, func(a quote) string { return a.ID.OID })
	sortByOID(msgs, func(a message) string { return a.ID.OID })

	for _, a := range arts {
		if a.Slug == "" || a.DateCreated.IsZero() {
			return d, fmt.Errorf("article %s: slug and date_created are required", a.ID.OID)
		}
		d.Articles = append(d.Articles, SiteArticle{a.Slug, a.Title, a.Category, a.Content, a.Image, a.DateCreated.Time, a.Active})
	}
	for _, c := range cats {
		d.Categories = append(d.Categories, SiteCategory{c.Name, c.Description})
	}
	for _, c := range cons {
		d.Contacts = append(d.Contacts, SiteContact{c.Platform, c.Username, c.Icon, c.Link, c.Active})
	}
	for _, q := range qs {
		d.Quotes = append(d.Quotes, SiteQuote{q.Content, q.Active})
	}
	for _, m := range msgs {
		t, err := m.ID.Time()
		if err != nil {
			return d, fmt.Errorf("message: %w", err)
		}
		d.Messages = append(d.Messages, SiteMessage{m.Name, m.Email, m.Content, t})
	}
	return d, nil
}

// readEJSON decodes either one document per line or a single JSON array into dst (*[]T).
func readEJSON(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	br := bufio.NewReader(f)
	first, err := firstNonSpace(br)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	dec := json.NewDecoder(br)
	if first == '[' {
		if err := dec.Decode(dst); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		return nil
	}
	// Decode each document into a json.RawMessage, then gather them as an array.
	var docs []json.RawMessage
	for dec.More() {
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return fmt.Errorf("%s: document %d: %w", path, len(docs)+1, err)
		}
		docs = append(docs, raw)
	}
	arr, _ := json.Marshal(docs)
	if err := json.Unmarshal(arr, dst); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// firstNonSpace peeks at the first non-whitespace byte without consuming it. An empty file reads as
// an empty line-delimited export.
func firstNonSpace(br *bufio.Reader) (byte, error) {
	for {
		b, err := br.Peek(1)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0, nil
			}
			return 0, err
		}
		switch b[0] {
		case ' ', '\t', '\r', '\n':
			_, _ = br.ReadByte()
		default:
			return b[0], nil
		}
	}
}

func sortByOID[T any](s []T, id func(T) string) {
	sort.SliceStable(s, func(i, j int) bool { return id(s[i]) < id(s[j]) })
}

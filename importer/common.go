// Package importer reads listening-history exports into model.Listen rows.
package importer

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/dta32/dta32-site-backend/model"
)

// decodeArray streams the elements of a top-level JSON array without loading the whole file.
func decodeArray(r io.Reader, each func(json.RawMessage) error) error {
	dec := json.NewDecoder(r)
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(json.Delim); !ok || d != '[' {
		return fmt.Errorf("expected a JSON array, got %v", tok)
	}
	for dec.More() {
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return err
		}
		if err := each(raw); err != nil {
			return err
		}
	}
	_, err = dec.Token()
	return err
}

// Stats summarises what a reader produced, for dry runs and import logs.
type Stats struct {
	Rows     int
	Private  int
	First    time.Time
	Last     time.Time
	PerYear  map[int]int
	Skipped  map[string]int
	Examples []model.Listen
}

func (s *Stats) add(l model.Listen) {
	if s.PerYear == nil {
		s.PerYear = map[int]int{}
	}
	s.Rows++
	if l.Private {
		s.Private++
	}
	if s.First.IsZero() || l.PlayedAt.Before(s.First) {
		s.First = l.PlayedAt
	}
	if l.PlayedAt.After(s.Last) {
		s.Last = l.PlayedAt
	}
	s.PerYear[l.PlayedAt.Year()]++
	if len(s.Examples) < 3 {
		s.Examples = append(s.Examples, l)
	}
}

func (s Stats) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "plays: %d (private: %d)\n", s.Rows, s.Private)
	if s.Rows > 0 {
		fmt.Fprintf(&b, "range: %s → %s (UTC)\n", s.First.Format(time.DateTime), s.Last.Format(time.DateTime))
	}
	years := make([]int, 0, len(s.PerYear))
	for y := range s.PerYear {
		years = append(years, y)
	}
	sort.Ints(years)
	for _, y := range years {
		fmt.Fprintf(&b, "  %d: %d\n", y, s.PerYear[y])
	}
	for reason, n := range s.Skipped {
		fmt.Fprintf(&b, "skipped (%s): %d\n", reason, n)
	}
	for _, e := range s.Examples {
		fmt.Fprintf(&b, "  e.g. %s  %s — %s  [%s | %s]\n", e.PlayedAt.Format(time.DateTime), e.Artist, e.Title, e.ArtistKey, e.TitleKey)
	}
	return b.String()
}

// NewStats returns an empty Stats ready for readers.
func NewStats() Stats { return Stats{PerYear: map[int]int{}, Skipped: map[string]int{}} }

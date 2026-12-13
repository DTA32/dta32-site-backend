package service

import (
	"github.com/dta32/dta32-site-backend/model"

	"encoding/json"
	"strings"
	"testing"
	"time"
)

var syncNow = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

func TestParseLibraryItemLenient(t *testing.T) {
	raw := `{"title":"Membasuh","artist":"Hindia","album":"Menari Dengan Bayangan","duration_s":"245,6","play_count":"12","last_played":"2026-12-13T18:30:00+07:00"}`
	it, err := ParseLibraryItem(json.RawMessage(raw), syncNow)
	if err != nil {
		t.Fatal(err)
	}
	if it.DurationMs != 245600 || it.PlayCount != 12 {
		t.Fatalf("numbers: %+v", it)
	}
	if want := time.Date(2026, 12, 13, 11, 25, 54, 400e6, time.UTC); !it.PlayedAt().Equal(want) {
		t.Fatalf("played_at %v want %v", it.PlayedAt(), want)
	}
	// numbers as numbers, title as a number
	it, err = ParseLibraryItem(json.RawMessage(`{"title":1985,"artist":"Hotel Apache","duration_s":213.4,"play_count":3,"last_played":"2026-12-13T10:00:00Z"}`), syncNow)
	if err != nil || it.Title != "1985" || it.DurationMs != 213400 {
		t.Fatalf("%+v %v", it, err)
	}
}

func TestParseLibraryItemRejects(t *testing.T) {
	cases := map[string]string{
		`{"artist":"Hindia","play_count":1,"last_played":"2026-12-13T10:00:00Z"}`:                           "title",
		`{"title":"X","artist":"Y","play_count":"many","last_played":"2026-12-13T10:00:00Z"}`:               "play_count",
		`{"title":"X","artist":"Y","play_count":1,"last_played":"2026-12-13 10:00"}`:                        "offset",
		`{"title":"X","artist":"Y","play_count":1,"last_played":"2026-12-14T10:00:00Z"}`:                    "future",
		`{"title":"X","artist":"Y","duration_s":"abc","play_count":1,"last_played":"2026-12-13T10:00:00Z"}`: "duration_s",
		`"just a string"`: "object",
	}
	for raw, want := range cases {
		if _, err := ParseLibraryItem(json.RawMessage(raw), syncNow); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want error containing %q", raw, err, want)
		}
	}
}

func TestLibraryKeyAndClientID(t *testing.T) {
	a := model.LibraryItem{Artist: "LANY", Title: "Malibu Nights", Album: "Malibu Nights", LastPlayed: syncNow}
	b := model.LibraryItem{Artist: "Lany", Title: "Malibu Nights ", Album: "malibu nights", LastPlayed: syncNow.In(time.FixedZone("WIB", 7*3600))}
	if a.Key() != b.Key() || a.ClientID() != b.ClientID() {
		t.Fatalf("same song + same instant must give the same key/id: %s %s", a.ClientID(), b.ClientID())
	}
	c := a
	c.LastPlayed = syncNow.Add(time.Second)
	if c.ClientID() == a.ClientID() {
		t.Fatal("different last_played must give a different id")
	}
	if !uuidShape(a.ClientID()) {
		t.Fatalf("not UUID-shaped: %s", a.ClientID())
	}
}

func uuidShape(s string) bool {
	parts := strings.Split(s, "-")
	return len(parts) == 5 && len(parts[0]) == 8 && len(parts[1]) == 4 && len(parts[2]) == 4 && len(parts[3]) == 4 && len(parts[4]) == 12
}

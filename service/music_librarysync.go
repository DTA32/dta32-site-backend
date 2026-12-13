package service

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/dta32/dta32-site-backend/model"
)

// flexNumber accepts 213, 213.4, "213" and "213.4" (Shortcuts often sends numbers as text,
// sometimes with a decimal comma).
func flexNumber(raw json.RawMessage) (float64, bool) {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0, false
	}
	if s[0] == '"' {
		var str string
		if json.Unmarshal(raw, &str) != nil {
			return 0, false
		}
		s = strings.ReplaceAll(strings.TrimSpace(str), ",", ".")
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func flexString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	if f, ok := flexNumber(raw); ok { // a title like 1985 may arrive as a number
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return ""
}

var lastPlayedLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05Z0700",
	"2006-01-02T15:04Z07:00",
	"2006-01-02 15:04:05 -0700",
	"2006-01-02 15:04:05Z07:00",
}

// ParseLastPlayed requires an explicit offset: a naive local time would be guessed wrong.
func ParseLastPlayed(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range lastPlayedLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("last_played %q: want ISO 8601 with offset, e.g. 2026-12-13T08:15:00+07:00", s)
}

// ParseLibraryItem validates one raw snapshot item. Any problem rejects only this item.
func ParseLibraryItem(raw json.RawMessage, now time.Time) (model.LibraryItem, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return model.LibraryItem{}, fmt.Errorf("item is not a JSON object")
	}
	it := model.LibraryItem{
		Title:       flexString(m["title"]),
		Artist:      flexString(m["artist"]),
		Album:       flexString(m["album"]),
		AlbumArtist: flexString(m["album_artist"]),
	}
	if it.Title == "" || it.Artist == "" {
		return it, fmt.Errorf("title and artist are required")
	}
	if d, ok := flexNumber(m["duration_s"]); ok && d >= 0 && d < 24*3600 {
		it.DurationMs = int(math.Round(d * 1000))
	} else if _, present := m["duration_s"]; present && !ok {
		return it, fmt.Errorf("duration_s must be a number of seconds")
	}
	if pc, ok := flexNumber(m["play_count"]); ok && pc >= 0 {
		it.PlayCount = int(pc)
	} else {
		return it, fmt.Errorf("play_count must be a non-negative number")
	}
	lp, err := ParseLastPlayed(flexString(m["last_played"]))
	if err != nil {
		return it, err
	}
	if lp.After(now.Add(5 * time.Minute)) {
		return it, fmt.Errorf("last_played is in the future")
	}
	it.LastPlayed = lp
	return it, nil
}

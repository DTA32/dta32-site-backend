package service

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Period is a half-open [From, To) range of play start times.
type Period struct {
	Key   string    `json:"key"`
	Label string    `json:"label"`
	From  time.Time `json:"from"`
	To    time.Time `json:"to"`
}

// ParsePeriod understands: this_month (default), last_month, month:YYYY-MM, 7d, 30d, 90d,
// this_year, year:YYYY, all. Calendar periods use loc (Asia/Jakarta by default).
func ParsePeriod(s string, now time.Time, loc *time.Location) (Period, error) {
	if s == "" {
		s = "this_month"
	}
	now = now.In(loc)
	monthStart := func(y int, m time.Month) time.Time { return time.Date(y, m, 1, 0, 0, 0, 0, loc) }
	month := func(start time.Time) Period {
		return Period{Key: s, Label: start.Format("January 2006"), From: start, To: start.AddDate(0, 1, 0)}
	}
	year := func(y int) Period {
		start := time.Date(y, 1, 1, 0, 0, 0, 0, loc)
		return Period{Key: s, Label: strconv.Itoa(y), From: start, To: start.AddDate(1, 0, 0)}
	}

	switch {
	case s == "this_month":
		return month(monthStart(now.Year(), now.Month())), nil
	case s == "last_month":
		return month(monthStart(now.Year(), now.Month()).AddDate(0, -1, 0)), nil
	case strings.HasPrefix(s, "month:"):
		t, err := time.ParseInLocation("2006-01", strings.TrimPrefix(s, "month:"), loc)
		if err != nil {
			return Period{}, fmt.Errorf("period %q: want month:YYYY-MM", s)
		}
		return month(t), nil
	case s == "this_year":
		return year(now.Year()), nil
	case strings.HasPrefix(s, "year:"):
		y, err := strconv.Atoi(strings.TrimPrefix(s, "year:"))
		if err != nil || y < 2000 || y > 2100 {
			return Period{}, fmt.Errorf("period %q: want year:YYYY", s)
		}
		return year(y), nil
	case s == "all":
		return Period{Key: s, Label: "All time", From: time.Date(2000, 1, 1, 0, 0, 0, 0, loc), To: now.Add(24 * time.Hour)}, nil
	case strings.HasSuffix(s, "d"):
		n, err := strconv.Atoi(strings.TrimSuffix(s, "d"))
		if err != nil || n < 1 || n > 3660 {
			return Period{}, fmt.Errorf("period %q: want Nd with 1 <= N <= 3660", s)
		}
		return Period{Key: s, Label: fmt.Sprintf("Last %d days", n), From: now.AddDate(0, 0, -n), To: now.Add(time.Minute)}, nil
	}
	return Period{}, fmt.Errorf("unknown period %q", s)
}

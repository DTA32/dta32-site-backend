package service

import (
	"testing"
	"time"
)

func TestParsePeriod(t *testing.T) {
	jkt, _ := time.LoadLocation("Asia/Jakarta")
	// 2026-12-31 18:30 UTC is already 2027-01-01 01:30 in Jakarta.
	now := time.Date(2026, 12, 31, 18, 30, 0, 0, time.UTC)

	cases := []struct {
		in, label, from, to string
	}{
		{"", "January 2027", "2027-01-01", "2027-02-01"},
		{"last_month", "December 2026", "2026-12-01", "2027-01-01"},
		{"month:2025-02", "February 2025", "2025-02-01", "2025-03-01"},
		{"this_year", "2027", "2027-01-01", "2028-01-01"},
		{"year:2024", "2024", "2024-01-01", "2025-01-01"},
	}
	for _, c := range cases {
		p, err := ParsePeriod(c.in, now, jkt)
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if p.Label != c.label || p.From.Format("2006-01-02") != c.from || p.To.Format("2006-01-02") != c.to {
			t.Errorf("%q = %s %s..%s, want %s %s..%s", c.in, p.Label, p.From.Format("2006-01-02"), p.To.Format("2006-01-02"), c.label, c.from, c.to)
		}
		if p.From.Location() != jkt {
			t.Errorf("%q: from not in Jakarta time", c.in)
		}
	}

	p, err := ParsePeriod("7d", now, jkt)
	if err != nil || p.To.Sub(p.From) < 7*24*time.Hour {
		t.Fatalf("7d: %v %v", p, err)
	}
	for _, bad := range []string{"month:2025", "year:abc", "0d", "forever"} {
		if _, err := ParsePeriod(bad, now, jkt); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}

package helper

import (
	"testing"
	"time"
)

func TestRateLimiterThreePerHour(t *testing.T) {
	l := NewRateLimiter(3, time.Hour)
	t0 := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		if ok, _ := l.Allow("1.2.3.4", t0.Add(time.Duration(i)*time.Minute)); !ok {
			t.Fatalf("message %d refused", i+1)
		}
	}
	ok, wait := l.Allow("1.2.3.4", t0.Add(10*time.Minute))
	if ok || wait != 50*time.Minute {
		t.Fatalf("4th: ok=%v wait=%v, want refused with 50m", ok, wait)
	}
	if ok, _ := l.Allow("5.6.7.8", t0.Add(10*time.Minute)); !ok {
		t.Fatal("another IP must not be affected")
	}
	// The first message expires exactly one hour later.
	if ok, _ := l.Allow("1.2.3.4", t0.Add(time.Hour)); !ok {
		t.Fatal("refused after the oldest message expired")
	}
	if ok, _ := l.Allow("1.2.3.4", t0.Add(time.Hour)); ok {
		t.Fatal("allowed a 4th message inside the window")
	}
}

func TestRateLimiterPrunesKeys(t *testing.T) {
	l := NewRateLimiter(3, time.Hour)
	t0 := time.Now()
	l.Allow("a", t0)
	l.mu.Lock()
	l.prune("a", t0.Add(2*time.Hour))
	n := len(l.hits)
	l.mu.Unlock()
	if n != 0 {
		t.Fatalf("expired key kept: %d keys", n)
	}
}

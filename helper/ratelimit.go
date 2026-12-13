package helper

import (
	"context"
	"sync"
	"time"
)

// RateLimiter allows Max events per key in any rolling Window, in memory (single replica, D4).
// A restart forgets everything, which is fine for a contact form.
type RateLimiter struct {
	Max    int
	Window time.Duration

	mu   sync.Mutex
	hits map[string][]time.Time
}

func NewRateLimiter(max int, window time.Duration) *RateLimiter {
	return &RateLimiter{Max: max, Window: window, hits: map[string][]time.Time{}}
}

// Allow records an event for key and reports true, or reports false and how long until the oldest
// counted event expires.
func (l *RateLimiter) Allow(key string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	recent := l.prune(key, now)
	if len(recent) >= l.Max {
		return false, recent[0].Add(l.Window).Sub(now)
	}
	l.hits[key] = append(recent, now)
	return true, 0
}

// prune drops expired events of key; the caller holds mu.
func (l *RateLimiter) prune(key string, now time.Time) []time.Time {
	ts := l.hits[key]
	i := 0
	for i < len(ts) && !ts[i].After(now.Add(-l.Window)) {
		i++
	}
	ts = ts[i:]
	if len(ts) == 0 {
		delete(l.hits, key)
		return nil
	}
	l.hits[key] = ts
	return ts
}

// Sweep removes expired keys every interval until ctx ends, so the map can't grow without bound.
func (l *RateLimiter) Sweep(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			l.mu.Lock()
			for k := range l.hits {
				l.prune(k, now)
			}
			l.mu.Unlock()
		}
	}
}

package service

import (
	"sync"
	"time"
)

// NowPlayingTrack is what a client reports as playing.
type NowPlayingTrack struct {
	Artist     string
	Title      string
	Album      string
	DurationMs int
	StartedAt  time.Time
}

// NowPlaying is held in memory only (decision D4): one user, one replica. It expires at the
// end of the track (+30 s grace) so a client that dies mid-song doesn't leave it stuck.
type NowPlaying struct {
	mu      sync.Mutex
	track   *NowPlayingTrack
	expires time.Time
}

const nowPlayingGrace = 30 * time.Second

// Fallback lifetime when the client sent no duration.
const nowPlayingDefault = 10 * time.Minute

func (n *NowPlaying) Set(t NowPlayingTrack) {
	n.mu.Lock()
	defer n.mu.Unlock()
	life := nowPlayingDefault
	if t.DurationMs > 0 {
		life = time.Duration(t.DurationMs)*time.Millisecond + nowPlayingGrace
	}
	n.track = &t
	n.expires = t.StartedAt.Add(life)
}

func (n *NowPlaying) Clear() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.track = nil
}

// Get returns the current track, or nil when nothing is playing or it has expired.
func (n *NowPlaying) Get(now time.Time) *NowPlayingTrack {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.track == nil || now.After(n.expires) {
		return nil
	}
	t := *n.track
	return &t
}

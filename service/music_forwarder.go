package service

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/dta32/dta32-site-backend/client"
	"github.com/dta32/dta32-site-backend/model"
)

type OutboxStore interface {
	Pending(ctx context.Context, limit int, now time.Time) ([]model.OutboxItem, error)
	Mark(ctx context.Context, listenID int64, state, lastError string, attempted bool) error
	Counts(ctx context.Context) (map[string]int, error)
}

// ForwarderState is reported on /healthz.
type ForwarderState string

const (
	ForwarderDisabled    ForwarderState = "disabled"     // Last.fm credentials not configured
	ForwarderOK          ForwarderState = "ok"           //
	ForwarderBackoff     ForwarderState = "backoff"      // temporary failure, retrying
	ForwarderNeedsReauth ForwarderState = "needs_reauth" // error 9: run `dta32-site-backend lastfm-auth`
)

// Forwarder drains the Last.fm outbox in batches of 50: every 30 s, and right after a write.
// Temporary failures back off 30 s → 30 min. A revoked session stops forwarding until the
// session key is replaced (rows stay pending, nothing is lost).
type Forwarder struct {
	Store    OutboxStore
	LastFM   *client.LastFM
	Interval time.Duration

	kick chan struct{}

	mu        sync.Mutex
	state     ForwarderState
	lastError string
	backoff   time.Duration
}

const (
	minBackoff = 30 * time.Second
	maxBackoff = 30 * time.Minute
)

func NewForwarder(store OutboxStore, lf *client.LastFM) *Forwarder {
	f := &Forwarder{Store: store, LastFM: lf, Interval: 30 * time.Second, kick: make(chan struct{}, 1), backoff: minBackoff, state: ForwarderOK}
	if lf == nil || !lf.Configured() {
		f.state = ForwarderDisabled
	}
	return f
}

// Kick asks for a flush soon. Never blocks.
func (f *Forwarder) Kick() {
	select {
	case f.kick <- struct{}{}:
	default:
	}
}

func (f *Forwarder) Status() (ForwarderState, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state, f.lastError
}

func (f *Forwarder) set(state ForwarderState, lastErr string) {
	f.mu.Lock()
	f.state, f.lastError = state, lastErr
	f.mu.Unlock()
}

// NowPlaying forwards track.updateNowPlaying once, in the background, never retried.
func (f *Forwarder) NowPlaying(t model.ScrobbleTrack) {
	if st, _ := f.Status(); st == ForwarderDisabled || st == ForwarderNeedsReauth {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := f.LastFM.UpdateNowPlaying(ctx, t); err != nil {
			slog.Info("last.fm now playing failed (not retried)", "err", err)
			if lf := client.AsLastFMError(err); lf != nil && lf.InvalidSession() {
				f.set(ForwarderNeedsReauth, lf.Error())
			}
		}
	}()
}

func (f *Forwarder) Run(ctx context.Context) {
	if st, _ := f.Status(); st == ForwarderDisabled {
		slog.Warn("last.fm forwarder disabled: LASTFM_API_KEY / LASTFM_API_SECRET / LASTFM_SESSION_KEY not set; scrobbles stay pending")
		return
	}
	wait := time.Duration(0)
	for {
		select {
		case <-ctx.Done():
			return
		case <-f.kick:
		case <-time.After(wait):
		}
		wait = f.Interval
		if st, _ := f.Status(); st == ForwarderNeedsReauth {
			continue
		}
		if retryIn := f.flush(ctx); retryIn > 0 {
			wait = retryIn
		}
	}
}

// flush sends batches until the outbox is empty. It returns a retry delay after a temporary failure.
func (f *Forwarder) flush(ctx context.Context) time.Duration {
	for {
		items, err := f.Store.Pending(ctx, 50, time.Now())
		if err != nil {
			slog.Error("forwarder: load pending", "err", err)
			return minBackoff
		}
		if len(items) == 0 {
			return 0
		}
		tracks := make([]model.ScrobbleTrack, len(items))
		for i, it := range items {
			tracks[i] = it.Track
		}
		outcomes, err := f.LastFM.Scrobble(ctx, tracks)
		if err != nil {
			if ctx.Err() != nil {
				return 0
			}
			lf := client.AsLastFMError(err)
			switch {
			case lf != nil && lf.InvalidSession():
				slog.Error("forwarder: Last.fm session revoked; run `dta32-site-backend lastfm-auth` and update LASTFM_SESSION_KEY")
				f.set(ForwarderNeedsReauth, lf.Error())
				return 0
			case lf != nil && lf.Retryable():
				for _, it := range items {
					_ = f.Store.Mark(ctx, it.ListenID, "pending", lf.Error(), true)
				}
				f.mu.Lock()
				delay := f.backoff
				f.backoff = min(f.backoff*2, maxBackoff)
				f.state, f.lastError = ForwarderBackoff, lf.Error()
				f.mu.Unlock()
				slog.Warn("forwarder: temporary failure, backing off", "err", err, "retry_in", delay)
				return delay
			default:
				// A request Last.fm will never accept: retrying won't help. Record and move on.
				slog.Error("forwarder: dropping batch", "count", len(items), "err", err)
				for _, it := range items {
					_ = f.Store.Mark(ctx, it.ListenID, "failed", err.Error(), true)
				}
				continue
			}
		}
		for i, it := range items {
			if outcomes[i].Accepted() {
				_ = f.Store.Mark(ctx, it.ListenID, "sent", "", true)
			} else {
				_ = f.Store.Mark(ctx, it.ListenID, "ignored", outcomes[i].IgnoredMessage, true)
			}
		}
		f.mu.Lock()
		f.backoff = minBackoff
		f.state, f.lastError = ForwarderOK, ""
		f.mu.Unlock()
		slog.Info("forwarder: sent to last.fm", "count", len(items))
	}
}

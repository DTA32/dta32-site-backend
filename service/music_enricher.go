package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/dta32/dta32-site-backend/client"
	"github.com/dta32/dta32-site-backend/model"
)

// EnrichStore is what the enricher needs from the database (repository functions satisfy it).
type EnrichStore interface {
	Next(ctx context.Context, limit int) ([]model.EnrichItem, error)
	ByID(ctx context.Context, id int64) (*model.EnrichItem, error)
	Save(ctx context.Context, id int64, artwork, link string, durationMs int) error
}

// Enricher looks tracks up on iTunes one at a time at a fixed pace (iTunes allows ~20/min).
// Tracks a read endpoint needed jump the queue through Want.
type Enricher struct {
	Store    EnrichStore
	ITunes   *client.ITunes
	Interval time.Duration
	Backoff  time.Duration
	wanted   chan int64
	batch    []model.EnrichItem
}

func NewEnricher(store EnrichStore, itunes *client.ITunes) *Enricher {
	return &Enricher{Store: store, ITunes: itunes, Interval: 4 * time.Second, Backoff: 5 * time.Minute, wanted: make(chan int64, 256)}
}

// Want asks for a track to be looked up soon. Never blocks; drops the request when the queue is full.
func (e *Enricher) Want(id int64) {
	select {
	case e.wanted <- id:
	default:
	}
}

// Run loops until ctx ends. With limit > 0 it stops after that many lookups (the CLI uses this).
func (e *Enricher) Run(ctx context.Context, limit int) (done int, err error) {
	tick := time.NewTicker(e.Interval)
	defer tick.Stop()
	for limit <= 0 || done < limit {
		item, err := e.next(ctx)
		if err != nil {
			slog.Error("enricher: pick next", "err", err)
		}
		if item == nil {
			if limit > 0 {
				return done, nil // nothing left
			}
			select { // idle: wait for a wanted track or re-check in a minute
			case <-ctx.Done():
				return done, nil
			case id := <-e.wanted:
				e.Want(id)
			case <-time.After(time.Minute):
			}
			continue
		}
		match, err := e.ITunes.Lookup(ctx, item.Artist, item.Title)
		switch {
		case errors.Is(err, client.ErrRateLimited):
			slog.Warn("enricher: iTunes rate limited, backing off", "for", e.Backoff)
			e.batch = append([]model.EnrichItem{*item}, e.batch...)
			select {
			case <-ctx.Done():
				return done, nil
			case <-time.After(e.Backoff):
			}
			continue
		case err != nil:
			if ctx.Err() != nil {
				return done, nil
			}
			slog.Warn("enricher: lookup failed", "track", item.ID, "err", err)
		default:
			var art, link string
			var dur int
			if match != nil {
				art, link, dur = match.ArtworkURL, match.LinkURL, match.DurationMs
			}
			if err := e.Store.Save(ctx, item.ID, art, link, dur); err != nil {
				slog.Error("enricher: save", "track", item.ID, "err", err)
			}
			slog.Debug("enricher: looked up", "track", item.ID, "artist", item.Artist, "title", item.Title, "found", match != nil)
			done++
		}
		select {
		case <-ctx.Done():
			return done, nil
		case <-tick.C:
		}
	}
	return done, nil
}

func (e *Enricher) next(ctx context.Context) (*model.EnrichItem, error) {
	for {
		select {
		case id := <-e.wanted:
			it, err := e.Store.ByID(ctx, id)
			if err != nil {
				return nil, err
			}
			if it != nil {
				return it, nil
			}
			continue // already looked up
		default:
		}
		break
	}
	if len(e.batch) == 0 {
		b, err := e.Store.Next(ctx, 50)
		if err != nil {
			return nil, err
		}
		e.batch = b
	}
	if len(e.batch) == 0 {
		return nil, nil
	}
	it := e.batch[0]
	e.batch = e.batch[1:]
	return &it, nil
}

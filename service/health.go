package service

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/repository"
)

// HealthService backs /healthz: the database, and the Last.fm forwarder's state and queue.
type HealthService struct {
	db        *pgxpool.Pool
	outbox    *repository.MusicOutboxRepository
	forwarder *Forwarder // optional
}

func NewHealthService(db *pgxpool.Pool, outbox *repository.MusicOutboxRepository, forwarder *Forwarder) *HealthService {
	return &HealthService{db: db, outbox: outbox, forwarder: forwarder}
}

// LastFMHealth is the forwarder part of /healthz.
type LastFMHealth struct {
	State     ForwarderState `json:"state"`
	LastError string         `json:"last_error,omitempty"`
	Outbox    map[string]int `json:"outbox"`
}

type Health struct {
	Status string        `json:"status"`
	LastFM *LastFMHealth `json:"lastfm,omitempty"`
}

// Check returns an error only when the database is unreachable.
func (s *HealthService) Check(ctx context.Context) (Health, error) {
	if err := s.db.Ping(ctx); err != nil {
		return Health{}, err
	}
	h := Health{Status: "ok"}
	if s.forwarder != nil {
		state, lastErr := s.forwarder.Status()
		lf := &LastFMHealth{State: state, LastError: lastErr}
		if counts, err := s.outbox.Counts(ctx); err == nil {
			lf.Outbox = counts
		}
		h.LastFM = lf
	}
	return h, nil
}

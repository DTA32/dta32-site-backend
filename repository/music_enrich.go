package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/model"
)

// MusicEnrichRepository feeds the iTunes enricher (satisfies service.EnrichStore).
type MusicEnrichRepository struct{ db *pgxpool.Pool }

func NewMusicEnrichRepository(db *pgxpool.Pool) *MusicEnrichRepository {
	return &MusicEnrichRepository{db: db}
}

// Next returns tracks never looked up (or not found more than 30 days ago),
// most played first, so the tracks the site shows get artwork first.
func (r *MusicEnrichRepository) Next(ctx context.Context, limit int) ([]model.EnrichItem, error) {
	rows, err := r.db.Query(ctx, `
		SELECT t.id, a.name, t.title
		FROM music_tracks t
		JOIN music_artists a ON a.id = t.artist_id
		LEFT JOIN (SELECT track_id, count(*) AS n FROM music_listens WHERE duplicate_of IS NULL AND NOT private GROUP BY track_id) p
		  ON p.track_id = t.id
		WHERE t.looked_up_at IS NULL
		   OR (t.link_url IS NULL AND t.looked_up_at < now() - interval '30 days')
		ORDER BY COALESCE(p.n, 0) DESC, t.id
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.EnrichItem])
}

func (r *MusicEnrichRepository) ByID(ctx context.Context, id int64) (*model.EnrichItem, error) {
	var t model.EnrichItem
	err := r.db.QueryRow(ctx, `
		SELECT t.id, a.name, t.title FROM music_tracks t JOIN music_artists a ON a.id = t.artist_id
		WHERE t.id = $1 AND (t.looked_up_at IS NULL OR (t.link_url IS NULL AND t.looked_up_at < now() - interval '30 days'))`, id).
		Scan(&t.ID, &t.Artist, &t.Title)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return &t, err
}

// Save records a lookup. iTunes artwork (600px) replaces Last.fm's (300px), and its
// duration replaces the Spotify-derived estimate but never a duration Apple Music reported.
func (r *MusicEnrichRepository) Save(ctx context.Context, id int64, artwork, link string, durationMs int) error {
	_, err := r.db.Exec(ctx, `
		UPDATE music_tracks SET
		  looked_up_at = now(),
		  artwork_url  = COALESCE(NULLIF($2, ''), artwork_url),
		  link_url     = COALESCE(NULLIF($3, ''), link_url),
		  duration_ms  = CASE WHEN $4 > 0 AND duration_src IS DISTINCT FROM 'apple_music' THEN $4 ELSE duration_ms END,
		  duration_src = CASE WHEN $4 > 0 AND duration_src IS DISTINCT FROM 'apple_music' THEN 'itunes' ELSE duration_src END
		WHERE id = $1`, id, artwork, link, durationMs)
	return err
}

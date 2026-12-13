package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/model"
)

// DedupeCandidates loads every listen not already marked as a duplicate.
// Artist is the artist key; helper.ArtistSet splits it for matching.
func DedupeCandidates(ctx context.Context, db *pgxpool.Pool) ([]model.DedupeRow, error) {
	rows, err := db.Query(ctx, `
		SELECT l.id, l.source, l.played_at, a.key, t.key
		FROM music_listens l JOIN music_tracks t ON t.id = l.track_id JOIN music_artists a ON a.id = t.artist_id
		WHERE l.duplicate_of IS NULL`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (model.DedupeRow, error) {
		var d model.DedupeRow
		var src string
		err := r.Scan(&d.ID, &src, &d.PlayedAt, &d.Artist, &d.TitleKey)
		d.Source = model.Source(src)
		return d, err
	})
}

// ApplyDedupe writes duplicate_of for every mark.
func ApplyDedupe(ctx context.Context, db *pgxpool.Pool, marks []model.DedupeMark) (int64, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE mark (loser bigint, winner bigint) ON COMMIT DROP`); err != nil {
		return 0, err
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"mark"}, []string{"loser", "winner"},
		pgx.CopyFromSlice(len(marks), func(i int) ([]any, error) { return []any{marks[i].Loser, marks[i].Winner}, nil })); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `UPDATE music_listens l SET duplicate_of = m.winner FROM mark m WHERE l.id = m.loser AND l.duplicate_of IS NULL`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), tx.Commit(ctx)
}

// ResetDedupe clears every duplicate_of, so rules can be re-tuned and re-run from scratch.
func ResetDedupe(ctx context.Context, db *pgxpool.Pool) (int64, error) {
	tag, err := db.Exec(ctx, `UPDATE music_listens SET duplicate_of = NULL WHERE duplicate_of IS NOT NULL`)
	return tag.RowsAffected(), err
}

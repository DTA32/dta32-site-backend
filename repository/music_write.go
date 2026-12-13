package repository

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/model"

	"github.com/dta32/dta32-site-backend/helper"
)

// catalog upserts artists, tracks and albums inside one transaction. The newest play's spelling
// becomes the display name, and a duration reported by Apple (Music on the Mac or the iPhone
// library) beats every other source.
type catalog struct {
	ctx context.Context
	tx  pgx.Tx
}

func (c catalog) artist(name string) (int64, error) {
	var id int64
	err := c.tx.QueryRow(c.ctx, `INSERT INTO music_artists (key, name) VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET name = EXCLUDED.name RETURNING id`, helper.ArtistKey(name), name).Scan(&id)
	return id, err
}

func (c catalog) track(artistID int64, title string, durationMs int) (int64, error) {
	var id int64
	err := c.tx.QueryRow(c.ctx, `
		INSERT INTO music_tracks (artist_id, key, title, duration_ms, duration_src)
		VALUES ($1, $2, $3, NULLIF($4, 0), CASE WHEN $4 > 0 THEN 'apple_music' END)
		ON CONFLICT (artist_id, key) DO UPDATE SET
		  title        = EXCLUDED.title,
		  duration_ms  = COALESCE(EXCLUDED.duration_ms, music_tracks.duration_ms),
		  duration_src = COALESCE(EXCLUDED.duration_src, music_tracks.duration_src)
		RETURNING id`, artistID, helper.TitleKey(title), title, durationMs).Scan(&id)
	return id, err
}

// album returns nil when there is no album name.
func (c catalog) album(artistID int64, artist, album, albumArtist string) (*int64, error) {
	if album == "" {
		return nil, nil
	}
	albumArtistID := artistID
	if albumArtist != "" && helper.ArtistKey(albumArtist) != helper.ArtistKey(artist) {
		var err error
		if albumArtistID, err = c.artist(albumArtist); err != nil {
			return nil, err
		}
	}
	var id int64
	err := c.tx.QueryRow(c.ctx, `INSERT INTO music_albums (artist_id, key, title) VALUES ($1, $2, $3)
		ON CONFLICT (artist_id, key) DO UPDATE SET title = EXCLUDED.title RETURNING id`,
		albumArtistID, helper.AlbumKey(album), album).Scan(&id)
	return &id, err
}

func outboxState(playedAt, now time.Time) string {
	if now.Sub(playedAt) > model.LastFMMaxAge {
		return "too_old"
	}
	return "pending"
}

// InsertLiveScrobbles stores plays from Apple Music Presence in one transaction. Each accepted
// play gets a Last.fm outbox row. Replays of the same client_id (app retries) come back as
// "duplicate".
//
// If an iPhone library-sync listen already covers the same play (the Mac's offline queue
// flushed after the phone's snapshot), the live scrobble wins: the iPhone row becomes its
// duplicate, its outbox row is cancelled if still pending, and if it already reached Last.fm
// the live scrobble is not forwarded again.
func (r *MusicRepository) InsertLiveScrobbles(ctx context.Context, items []model.LiveScrobble, now time.Time) ([]model.ScrobbleResult, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	cat := catalog{ctx: ctx, tx: tx}

	results := make([]model.ScrobbleResult, 0, len(items))
	for _, it := range items {
		artistID, err := cat.artist(it.Artist)
		if err != nil {
			return nil, err
		}
		trackID, err := cat.track(artistID, it.Title, it.DurationMs)
		if err != nil {
			return nil, err
		}
		albumID, err := cat.album(artistID, it.Artist, it.Album, it.AlbumArtist)
		if err != nil {
			return nil, err
		}

		raw, err := json.Marshal(it)
		if err != nil {
			return nil, err
		}
		var listenID int64
		err = tx.QueryRow(ctx, `
			INSERT INTO music_listens (track_id, album_id, played_at, played_ms, source, source_ref, client_id, raw)
			VALUES ($1, $2, $3, $4, 'apple_music', NULLIF($5, ''), $6, $7)
			ON CONFLICT DO NOTHING RETURNING id`,
			trackID, albumID, it.PlayedAt.UTC(), it.PlayedMs, it.AppleID, it.ClientID, raw).Scan(&listenID)
		if errors.Is(err, pgx.ErrNoRows) {
			results = append(results, model.ScrobbleResult{ClientID: it.ClientID, Status: "duplicate", TrackID: trackID})
			continue
		}
		if err != nil {
			return nil, err
		}

		alreadySent, err := supersedeIOS(ctx, tx, listenID, trackID, it.PlayedAt, it.DurationMs)
		if err != nil {
			return nil, err
		}
		if !alreadySent {
			if _, err := tx.Exec(ctx, `INSERT INTO music_lastfm_outbox (listen_id, state) VALUES ($1, $2)`,
				listenID, outboxState(it.PlayedAt, now)); err != nil {
				return nil, err
			}
		}
		results = append(results, model.ScrobbleResult{ClientID: it.ClientID, Status: "accepted", TrackID: trackID})
	}
	return results, tx.Commit(ctx)
}

// supersedeIOS marks iPhone library-sync listens of the same play as duplicates of the live one.
// It reports whether any of them was already sent to Last.fm.
func supersedeIOS(ctx context.Context, tx pgx.Tx, liveID, trackID int64, playedAt time.Time, durationMs int) (bool, error) {
	win := model.CoverWindow(durationMs)
	rows, err := tx.Query(ctx, `
		UPDATE music_listens SET duplicate_of = $1
		WHERE source = 'ios_library' AND duplicate_of IS NULL AND track_id = $2
		  AND played_at BETWEEN $3 AND $4
		RETURNING id`, liveID, trackID, playedAt.Add(-win), playedAt.Add(win))
	if err != nil {
		return false, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil || len(ids) == 0 {
		return false, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE music_lastfm_outbox SET state = 'ignored', last_error = 'superseded by apple_music scrobble', updated_at = now()
		WHERE listen_id = ANY($1) AND state = 'pending'`, ids); err != nil {
		return false, err
	}
	var sent bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM music_lastfm_outbox WHERE listen_id = ANY($1) AND state = 'sent')`, ids).Scan(&sent)
	return sent, err
}

// ApplyLibrarySync turns an iOS library snapshot into listens (decision D19):
//   - only a last_played newer than the stored state is a new play; anything else is "duplicate";
//   - a listen of the same track from another source within ±(duration + 2 min) of the estimated
//     start means the play is already recorded (iCloud copies Mac plays into the library): "covered";
//   - a play count that rose by more than one still yields one listen; the rest are counted, never
//     given invented timestamps;
//   - accepted listens are forwarded to Last.fm like live scrobbles.
//
// Items are processed oldest first so the state only moves forward.
func (r *MusicRepository) ApplyLibrarySync(ctx context.Context, device string, items []model.LibraryInput, now time.Time) ([]model.LibrarySyncResult, model.LibrarySyncTotals, []int64, error) {
	var totals model.LibrarySyncTotals
	var newTracks []int64
	sort.SliceStable(items, func(i, j int) bool { return items[i].Item.LastPlayed.Before(items[j].Item.LastPlayed) })

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, totals, nil, err
	}
	defer tx.Rollback(ctx)
	cat := catalog{ctx: ctx, tx: tx}

	results := make([]model.LibrarySyncResult, 0, len(items))
	for _, in := range items {
		it := in.Item
		key := it.Key()

		var prevPlayed time.Time
		var prevCount int
		err := tx.QueryRow(ctx, `SELECT last_played, play_count FROM music_library_play_state WHERE key = $1 FOR UPDATE`, key).
			Scan(&prevPlayed, &prevCount)
		hasState := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, totals, nil, err
		}
		if hasState && !it.LastPlayed.After(prevPlayed) {
			results = append(results, model.LibrarySyncResult{Index: in.Index, Status: "duplicate"})
			totals.Duplicate++
			continue
		}
		if hasState && it.PlayCount-prevCount > 1 {
			totals.ExtraPlaysDropped += it.PlayCount - prevCount - 1
		}
		saveState := func() error {
			_, err := tx.Exec(ctx, `
				INSERT INTO music_library_play_state (key, last_played, play_count, updated_at) VALUES ($1, $2, $3, now())
				ON CONFLICT (key) DO UPDATE SET last_played = EXCLUDED.last_played, play_count = EXCLUDED.play_count, updated_at = now()`,
				key, it.LastPlayed, it.PlayCount)
			return err
		}

		artistID, err := cat.artist(it.Artist)
		if err != nil {
			return nil, totals, nil, err
		}
		trackID, err := cat.track(artistID, it.Title, it.DurationMs)
		if err != nil {
			return nil, totals, nil, err
		}
		playedAt := it.PlayedAt()
		win := model.CoverWindow(it.DurationMs)

		var covered bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM music_listens
			  WHERE track_id = $1 AND duplicate_of IS NULL AND source <> 'ios_library'
			    AND played_at BETWEEN $2 AND $3)`, trackID, playedAt.Add(-win), playedAt.Add(win)).Scan(&covered); err != nil {
			return nil, totals, nil, err
		}
		if covered {
			if err := saveState(); err != nil {
				return nil, totals, nil, err
			}
			results = append(results, model.LibrarySyncResult{Index: in.Index, Status: "covered"})
			totals.Covered++
			continue
		}

		albumID, err := cat.album(artistID, it.Artist, it.Album, it.AlbumArtist)
		if err != nil {
			return nil, totals, nil, err
		}
		// Same keys as live scrobbles, so repository.RefreshNames and the forwarder read it as-is.
		raw, err := json.Marshal(map[string]any{
			"artist": it.Artist, "title": it.Title, "album": it.Album, "album_artist": it.AlbumArtist,
			"duration_ms": it.DurationMs, "play_count": it.PlayCount, "last_played": it.LastPlayed, "device": device,
		})
		if err != nil {
			return nil, totals, nil, err
		}
		var listenID int64
		err = tx.QueryRow(ctx, `
			INSERT INTO music_listens (track_id, album_id, played_at, source, source_ref, client_id, raw)
			VALUES ($1, $2, $3, 'ios_library', NULLIF($4, ''), $5, $6)
			ON CONFLICT DO NOTHING RETURNING id`,
			trackID, albumID, playedAt, device, it.ClientID(), raw).Scan(&listenID)
		if errors.Is(err, pgx.ErrNoRows) {
			if err := saveState(); err != nil {
				return nil, totals, nil, err
			}
			results = append(results, model.LibrarySyncResult{Index: in.Index, Status: "duplicate"})
			totals.Duplicate++
			continue
		}
		if err != nil {
			return nil, totals, nil, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO music_lastfm_outbox (listen_id, state) VALUES ($1, $2)`, listenID, outboxState(playedAt, now)); err != nil {
			return nil, totals, nil, err
		}
		if err := saveState(); err != nil {
			return nil, totals, nil, err
		}
		results = append(results, model.LibrarySyncResult{Index: in.Index, Status: "accepted"})
		totals.Accepted++
		newTracks = append(newTracks, trackID)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, totals, nil, err
	}
	sort.Slice(results, func(i, j int) bool { return results[i].Index < results[j].Index })
	return results, totals, newTracks, nil
}

// MusicOutboxRepository is the Last.fm forwarding queue (satisfies service.OutboxStore).
type MusicOutboxRepository struct{ db *pgxpool.Pool }

func NewMusicOutboxRepository(db *pgxpool.Pool) *MusicOutboxRepository {
	return &MusicOutboxRepository{db: db}
}

// Pending returns the oldest pending scrobbles, as the app originally sent them.
// Rows that have aged past Last.fm's limit are moved to too_old first.
func (o *MusicOutboxRepository) Pending(ctx context.Context, limit int, now time.Time) ([]model.OutboxItem, error) {
	if _, err := o.db.Exec(ctx, `
		UPDATE music_lastfm_outbox ob SET state = 'too_old', updated_at = now()
		FROM music_listens l WHERE l.id = ob.listen_id AND ob.state = 'pending' AND l.played_at < $1`,
		now.Add(-model.LastFMMaxAge)); err != nil {
		return nil, err
	}
	rows, err := o.db.Query(ctx, `
		SELECT ob.listen_id, l.raw->>'artist', l.raw->>'title', COALESCE(l.raw->>'album', ''),
		       COALESCE(l.raw->>'album_artist', ''), COALESCE((l.raw->>'duration_ms')::int, 0), l.played_at
		FROM music_lastfm_outbox ob JOIN music_listens l ON l.id = ob.listen_id
		WHERE ob.state = 'pending'
		ORDER BY l.played_at
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (model.OutboxItem, error) {
		var x model.OutboxItem
		err := r.Scan(&x.ListenID, &x.Track.Artist, &x.Track.Title, &x.Track.Album, &x.Track.AlbumArtist, &x.Track.DurationMs, &x.Track.PlayedAt)
		return x, err
	})
}

// Mark records a final or retry outcome for one outbox row.
func (o *MusicOutboxRepository) Mark(ctx context.Context, listenID int64, state, lastError string, attempted bool) error {
	inc := 0
	if attempted {
		inc = 1
	}
	_, err := o.db.Exec(ctx, `
		UPDATE music_lastfm_outbox SET state = $2, last_error = NULLIF($3, ''), attempts = attempts + $4, updated_at = now()
		WHERE listen_id = $1`, listenID, state, lastError, inc)
	return err
}

func (o *MusicOutboxRepository) Counts(ctx context.Context) (map[string]int, error) {
	rows, err := o.db.Query(ctx, `SELECT state, count(*)::int FROM music_lastfm_outbox GROUP BY state`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var s string
		var n int
		if err := rows.Scan(&s, &n); err != nil {
			return nil, err
		}
		out[s] = n
	}
	return out, rows.Err()
}

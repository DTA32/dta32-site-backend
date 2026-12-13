package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/model"
)

// Importer buffers listens and writes them in chunks. Each chunk is COPYed into a temp table,
// then artists, tracks, albums and listens are upserted from it in one transaction, so a
// re-run of the same export inserts nothing new (ON CONFLICT DO NOTHING on listens).
type Importer struct {
	db       *pgxpool.Pool
	buf      []model.Listen
	seeds    map[[2]string]string
	Inserted int64
	Seen     int64
}

const chunkSize = 10000

func NewImporter(db *pgxpool.Pool) *Importer {
	return &Importer{db: db, seeds: map[[2]string]string{}}
}

func (im *Importer) Add(ctx context.Context, l model.Listen) error {
	im.buf = append(im.buf, l)
	if len(im.buf) >= chunkSize {
		return im.flush(ctx)
	}
	return nil
}

// Seed remembers an artwork URL for a track; the first one seen wins (exports are newest first).
func (im *Importer) Seed(s model.ArtworkSeed) {
	k := [2]string{s.ArtistKey, s.TitleKey}
	if _, ok := im.seeds[k]; !ok {
		im.seeds[k] = s.ArtworkURL
	}
}

// Close flushes what is left and applies artwork seeds.
func (im *Importer) Close(ctx context.Context) error {
	if err := im.flush(ctx); err != nil {
		return err
	}
	return im.applySeeds(ctx)
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

var stageCols = []string{"played_at", "artist", "artist_key", "album_artist", "album_artist_key",
	"title", "title_key", "album", "album_key", "played_ms", "source", "source_ref", "mbid", "private", "raw"}

func (im *Importer) flush(ctx context.Context) error {
	if len(im.buf) == 0 {
		return nil
	}
	rows := im.buf
	im.buf = im.buf[:0]

	tx, err := im.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE stage (
		played_at timestamptz, artist text, artist_key text, album_artist text, album_artist_key text,
		title text, title_key text, album text, album_key text, played_ms int, source text,
		source_ref text, mbid text, private boolean, raw text) ON COMMIT DROP`); err != nil {
		return err
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"stage"}, stageCols, pgx.CopyFromSlice(len(rows), func(i int) ([]any, error) {
		l := rows[i]
		var albumArtistKey any
		if l.AlbumArtist != "" {
			albumArtistKey = l.ArtistKey
			if l.AlbumArtist != l.Artist {
				albumArtistKey = helper.ArtistKey(l.AlbumArtist)
			}
		}
		var playedMs any
		if l.PlayedMs != nil {
			playedMs = *l.PlayedMs
		}
		return []any{l.PlayedAt, l.Artist, l.ArtistKey, nullable(l.AlbumArtist), albumArtistKey,
			l.Title, l.TitleKey, nullable(l.Album), nullable(l.AlbumKey), playedMs, string(l.Source),
			nullable(l.SourceRef), nullable(l.MBID), l.Private, string(l.Raw)}, nil
	}))
	if err != nil {
		return fmt.Errorf("copy: %w", err)
	}

	stmts := []string{
		`INSERT INTO music_artists (key, name)
		 SELECT DISTINCT ON (k) k, n FROM (
		   SELECT artist_key AS k, artist AS n FROM stage
		   UNION ALL
		   SELECT album_artist_key, album_artist FROM stage WHERE album_artist_key IS NOT NULL
		 ) s ORDER BY k
		 ON CONFLICT (key) DO NOTHING`,
		`INSERT INTO music_tracks (artist_id, key, title, mbid)
		 SELECT DISTINCT ON (a.id, s.title_key) a.id, s.title_key, s.title, s.mbid
		 FROM stage s JOIN music_artists a ON a.key = s.artist_key
		 ORDER BY a.id, s.title_key, s.mbid NULLS LAST
		 ON CONFLICT (artist_id, key) DO UPDATE SET mbid = EXCLUDED.mbid
		 WHERE music_tracks.mbid IS NULL AND EXCLUDED.mbid IS NOT NULL`,
		`INSERT INTO music_albums (artist_id, key, title)
		 SELECT DISTINCT ON (a.id, s.album_key) a.id, s.album_key, s.album
		 FROM stage s JOIN music_artists a ON a.key = COALESCE(s.album_artist_key, s.artist_key)
		 WHERE s.album_key IS NOT NULL
		 ORDER BY a.id, s.album_key
		 ON CONFLICT (artist_id, key) DO NOTHING`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(ctx, q); err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO music_listens (track_id, album_id, played_at, played_ms, source, source_ref, private, raw)
		SELECT t.id, al.id, s.played_at, s.played_ms, s.source, s.source_ref, s.private, s.raw::jsonb
		FROM stage s
		JOIN music_artists a  ON a.key = s.artist_key
		JOIN music_tracks t   ON t.artist_id = a.id AND t.key = s.title_key
		LEFT JOIN music_artists aa ON aa.key = COALESCE(s.album_artist_key, s.artist_key)
		LEFT JOIN music_albums al  ON al.artist_id = aa.id AND al.key = s.album_key
		ON CONFLICT DO NOTHING`)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	im.Inserted += tag.RowsAffected()
	im.Seen += int64(len(rows))
	return nil
}

func (im *Importer) applySeeds(ctx context.Context) error {
	if len(im.seeds) == 0 {
		return nil
	}
	tx, err := im.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE seed (artist_key text, title_key text, url text) ON COMMIT DROP`); err != nil {
		return err
	}
	rows := make([][]any, 0, len(im.seeds))
	for k, url := range im.seeds {
		rows = append(rows, []any{k[0], k[1], url})
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"seed"}, []string{"artist_key", "title_key", "url"}, pgx.CopyFromRows(rows)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE music_tracks t SET artwork_url = s.url
		FROM seed s JOIN music_artists a ON a.key = s.artist_key
		WHERE t.artist_id = a.id AND t.key = s.title_key AND t.artwork_url IS NULL`); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SpotifyDurations fills music_tracks.duration_ms with the median ms_played of plays Spotify marked
// "trackdone", unless a better source (Apple Music, iTunes) already set it.
func SpotifyDurations(ctx context.Context, db *pgxpool.Pool) (int64, error) {
	tag, err := db.Exec(ctx, `
		UPDATE music_tracks t SET duration_ms = d.ms, duration_src = 'spotify_trackdone'
		FROM (
		  SELECT track_id, percentile_disc(0.5) WITHIN GROUP (ORDER BY played_ms) AS ms
		  FROM music_listens
		  WHERE source = 'spotify' AND raw->>'reason_end' = 'trackdone' AND played_ms > 0
		  GROUP BY track_id
		) d
		WHERE t.id = d.track_id AND (t.duration_src IS NULL OR t.duration_src = 'spotify_trackdone')
		  AND t.duration_ms IS DISTINCT FROM d.ms`)
	return tag.RowsAffected(), err
}

// Raw-record paths per source, used to recover display spellings.
const (
	rawArtist = `CASE l.source WHEN 'spotify' THEN l.raw->>'master_metadata_album_artist_name'
	                           WHEN 'lastfm'  THEN l.raw->'artist'->>'#text'
	                           ELSE l.raw->>'artist' END`
	rawTitle = `CASE l.source WHEN 'spotify' THEN l.raw->>'master_metadata_track_name'
	                          WHEN 'lastfm'  THEN l.raw->>'name'
	                          ELSE l.raw->>'title' END`
	rawAlbum = `CASE l.source WHEN 'spotify' THEN l.raw->>'master_metadata_album_album_name'
	                          WHEN 'lastfm'  THEN l.raw->'album'->>'#text'
	                          ELSE l.raw->>'album' END`
)

// RefreshNames sets each artist/track/album display name to the spelling used by its most
// recent play: services fix capitalisation over time, so the latest spelling is the best one.
func RefreshNames(ctx context.Context, db *pgxpool.Pool) (map[string]int64, error) {
	q := map[string]string{
		"artists": `UPDATE music_artists x SET name = b.v FROM (
			SELECT DISTINCT ON (t.artist_id) t.artist_id AS id, ` + rawArtist + ` AS v
			FROM music_listens l JOIN music_tracks t ON t.id = l.track_id
			WHERE ` + rawArtist + ` <> '' ORDER BY t.artist_id, l.played_at DESC) b
			WHERE x.id = b.id AND x.name <> b.v`,
		"tracks": `UPDATE music_tracks x SET title = b.v FROM (
			SELECT DISTINCT ON (l.track_id) l.track_id AS id, ` + rawTitle + ` AS v
			FROM music_listens l WHERE ` + rawTitle + ` <> '' ORDER BY l.track_id, l.played_at DESC) b
			WHERE x.id = b.id AND x.title <> b.v`,
		"albums": `UPDATE music_albums x SET title = b.v FROM (
			SELECT DISTINCT ON (l.album_id) l.album_id AS id, ` + rawAlbum + ` AS v
			FROM music_listens l WHERE l.album_id IS NOT NULL AND ` + rawAlbum + ` <> ''
			ORDER BY l.album_id, l.played_at DESC) b
			WHERE x.id = b.id AND x.title <> b.v`,
	}
	out := map[string]int64{}
	for _, table := range []string{"artists", "tracks", "albums"} {
		tag, err := db.Exec(ctx, q[table])
		if err != nil {
			return out, fmt.Errorf("%s: %w", table, err)
		}
		out[table] = tag.RowsAffected()
	}
	return out, nil
}

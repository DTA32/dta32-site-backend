package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/model"
)

// Every public read goes through these filters: no duplicates, no private (incognito) plays.
const (
	publicFrom = `
		FROM music_listens l
		JOIN music_tracks t  ON t.id = l.track_id
		JOIN music_artists a ON a.id = t.artist_id
		LEFT JOIN music_albums al ON al.id = l.album_id
		WHERE l.duplicate_of IS NULL AND NOT l.private`
	inRange = ` AND l.played_at >= $1 AND l.played_at < $2`
	// Listened time: real when the source knew it, else track length, else 3:30.
	minutesExpr = `COALESCE(l.played_ms, t.duration_ms, 210000)`
)

// MusicRepository holds the music diary's queries for the HTTP API: public reads (recent, top,
// stats, rewind) and live writes (scrobbles, iPhone library sync).
type MusicRepository struct{ db *pgxpool.Pool }

func NewMusicRepository(db *pgxpool.Pool) *MusicRepository { return &MusicRepository{db: db} }

func (s *MusicRepository) Recent(ctx context.Context, limit int) ([]model.RecentListen, error) {
	rows, err := s.db.Query(ctx, `
		SELECT t.id, a.name, t.title, al.title, t.artwork_url, t.link_url, t.duration_ms, l.played_at, l.source`+
		publicFrom+` ORDER BY l.played_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanRecent)
}

func scanRecent(r pgx.CollectableRow) (model.RecentListen, error) {
	var x model.RecentListen
	err := r.Scan(&x.ID, &x.Artist, &x.Title, &x.Album, &x.ArtworkURL, &x.LinkURL, &x.DurationMs, &x.PlayedAt, &x.Source)
	return x, err
}

func (s *MusicRepository) TopTracks(ctx context.Context, from, to time.Time, limit int) ([]model.TopItem, error) {
	rows, err := s.db.Query(ctx, `
		SELECT t.id, a.name, t.title, count(*), (sum(`+minutesExpr+`) / 60000)::int, t.artwork_url, t.link_url`+
		publicFrom+inRange+`
		GROUP BY t.id, a.name
		ORDER BY count(*) DESC, sum(`+minutesExpr+`) DESC, t.id
		LIMIT $3`, from, to, limit)
	if err != nil {
		return nil, err
	}
	return ranked(pgx.CollectRows(rows, func(r pgx.CollectableRow) (model.TopItem, error) {
		var x model.TopItem
		err := r.Scan(&x.ID, &x.Artist, &x.Title, &x.Plays, &x.Minutes, &x.ArtworkURL, &x.LinkURL)
		return x, err
	}))
}

// TopArtists uses the artwork of each artist's most played track in the range.
func (s *MusicRepository) TopArtists(ctx context.Context, from, to time.Time, limit int) ([]model.TopItem, error) {
	rows, err := s.db.Query(ctx, `
		WITH per_track AS (
		  SELECT a.id AS artist_id, a.name, t.id AS track_id, t.artwork_url,
		         count(*) AS n, sum(`+minutesExpr+`) AS ms`+
		publicFrom+inRange+`
		  GROUP BY a.id, a.name, t.id
		)
		SELECT artist_id, name, sum(n)::int, (sum(ms) / 60000)::int,
		       (array_agg(artwork_url ORDER BY n DESC) FILTER (WHERE artwork_url IS NOT NULL))[1]
		FROM per_track
		GROUP BY artist_id, name
		ORDER BY sum(n) DESC, sum(ms) DESC, artist_id
		LIMIT $3`, from, to, limit)
	if err != nil {
		return nil, err
	}
	return ranked(pgx.CollectRows(rows, func(r pgx.CollectableRow) (model.TopItem, error) {
		var x model.TopItem
		err := r.Scan(&x.ID, &x.Artist, &x.Plays, &x.Minutes, &x.ArtworkURL)
		return x, err
	}))
}

// TopAlbums groups by album (album artist), using the artwork of its most played track.
func (s *MusicRepository) TopAlbums(ctx context.Context, from, to time.Time, limit int) ([]model.TopItem, error) {
	rows, err := s.db.Query(ctx, `
		WITH per_track AS (
		  SELECT al.id AS album_id, t.artwork_url, count(*) AS n, sum(`+minutesExpr+`) AS ms`+
		publicFrom+inRange+` AND l.album_id IS NOT NULL
		  GROUP BY al.id, t.id
		)
		SELECT al.id, aa.name, al.title, sum(p.n)::int, (sum(p.ms) / 60000)::int,
		       (array_agg(p.artwork_url ORDER BY p.n DESC) FILTER (WHERE p.artwork_url IS NOT NULL))[1]
		FROM per_track p
		JOIN music_albums al ON al.id = p.album_id
		JOIN music_artists aa ON aa.id = al.artist_id
		GROUP BY al.id, aa.name, al.title
		ORDER BY sum(p.n) DESC, sum(p.ms) DESC, al.id
		LIMIT $3`, from, to, limit)
	if err != nil {
		return nil, err
	}
	return ranked(pgx.CollectRows(rows, func(r pgx.CollectableRow) (model.TopItem, error) {
		var x model.TopItem
		err := r.Scan(&x.ID, &x.Artist, &x.Album, &x.Plays, &x.Minutes, &x.ArtworkURL)
		return x, err
	}))
}

func ranked(items []model.TopItem, err error) ([]model.TopItem, error) {
	for i := range items {
		items[i].Rank = i + 1
	}
	if items == nil {
		items = []model.TopItem{}
	}
	return items, err
}

// Pinned returns active pins, with artwork and link falling back to the matching track's.
func (s *MusicRepository) Pinned(ctx context.Context) ([]model.PinnedTrack, error) {
	rows, err := s.db.Query(ctx, `SELECT artist, title, artwork_url, link_url FROM music_pinned_tracks WHERE active ORDER BY sort_order, id`)
	if err != nil {
		return nil, err
	}
	pins, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (model.PinnedTrack, error) {
		var x model.PinnedTrack
		err := r.Scan(&x.Artist, &x.Title, &x.ArtworkURL, &x.LinkURL)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	for i, p := range pins {
		if p.ArtworkURL != nil && p.LinkURL != nil {
			continue
		}
		t, err := s.TrackByKeys(ctx, helper.ArtistKey(p.Artist), helper.TitleKey(p.Title))
		if err != nil {
			return nil, err
		}
		if t != nil {
			if p.ArtworkURL == nil {
				pins[i].ArtworkURL = t.ArtworkURL
			}
			if p.LinkURL == nil {
				pins[i].LinkURL = t.LinkURL
			}
		}
	}
	if pins == nil {
		pins = []model.PinnedTrack{}
	}
	return pins, nil
}

func (s *MusicRepository) Totals(ctx context.Context, from, to time.Time) (model.Totals, error) {
	var x model.Totals
	err := s.db.QueryRow(ctx, `
		SELECT count(*)::int,
		       COALESCE(sum(`+minutesExpr+`) / 60000, 0)::int,
		       COALESCE(sum(`+minutesExpr+`) FILTER (WHERE l.played_ms IS NULL) / 60000, 0)::int,
		       count(DISTINCT a.id)::int, count(DISTINCT t.id)::int, count(DISTINCT l.album_id)::int`+
		publicFrom+inRange, from, to).Scan(&x.Plays, &x.Minutes, &x.EstimatedMinutes, &x.Artists, &x.Tracks, &x.Albums)
	return x, err
}

func (s *MusicRepository) Overview(ctx context.Context, loc *time.Location) (model.Overview, error) {
	var o model.Overview
	var err error
	if o.Totals, err = s.Totals(ctx, time.Unix(0, 0), time.Now().Add(24*time.Hour)); err != nil {
		return o, err
	}
	if err = s.db.QueryRow(ctx, `SELECT min(l.played_at), max(l.played_at)`+publicFrom).Scan(&o.FirstListen, &o.LastListen); err != nil {
		return o, err
	}
	if o.PerSource, err = s.countBy(ctx, `l.source`, time.Unix(0, 0), time.Now().Add(24*time.Hour)); err != nil {
		return o, err
	}
	o.PerYear = map[int]int{}
	rows, err := s.db.Query(ctx, `SELECT extract(year FROM l.played_at AT TIME ZONE $1)::int, count(*)::int`+
		publicFrom+` GROUP BY 1`, loc.String())
	if err != nil {
		return o, err
	}
	defer rows.Close()
	for rows.Next() {
		var y, n int
		if err := rows.Scan(&y, &n); err != nil {
			return o, err
		}
		o.PerYear[y] = n
	}
	return o, rows.Err()
}

func (s *MusicRepository) countBy(ctx context.Context, expr string, from, to time.Time) (map[string]int, error) {
	rows, err := s.db.Query(ctx, `SELECT `+expr+`, count(*)::int`+publicFrom+inRange+` GROUP BY 1`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

// Rewind builds the year-in-review. loc decides months, days and hours.
func (s *MusicRepository) Rewind(ctx context.Context, year int, loc *time.Location) (model.Rewind, error) {
	from := time.Date(year, 1, 1, 0, 0, 0, 0, loc)
	to := from.AddDate(1, 0, 0)
	tz := loc.String()
	rw := model.Rewind{Year: year, GeneratedAt: time.Now().UTC()}
	var err error

	if rw.Totals, err = s.Totals(ctx, from, to); err != nil {
		return rw, err
	}
	if rw.TopArtists, err = s.TopArtists(ctx, from, to, 5); err != nil {
		return rw, err
	}
	if rw.TopTracks, err = s.TopTracks(ctx, from, to, 5); err != nil {
		return rw, err
	}
	if rw.TopAlbums, err = s.TopAlbums(ctx, from, to, 5); err != nil {
		return rw, err
	}
	if rw.PerSource, err = s.countBy(ctx, `l.source`, from, to); err != nil {
		return rw, err
	}

	// Plays per month and the weekday × hour heatmap, in local time.
	rows, err := s.db.Query(ctx, `
		SELECT extract(month FROM lt)::int, extract(isodow FROM lt)::int, extract(hour FROM lt)::int, count(*)::int
		FROM (SELECT l.played_at AT TIME ZONE $3 AS lt`+publicFrom+inRange+`) x
		GROUP BY 1, 2, 3`, from, to, tz)
	if err != nil {
		return rw, err
	}
	for rows.Next() {
		var m, dow, h, n int
		if err := rows.Scan(&m, &dow, &h, &n); err != nil {
			rows.Close()
			return rw, err
		}
		rw.PerMonth[m-1] += n
		rw.Heatmap[dow-1][h] += n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return rw, err
	}

	// Longest run of consecutive local days with at least one play (gaps and islands).
	var st model.Streak
	var sFrom, sTo time.Time
	err = s.db.QueryRow(ctx, `
		WITH d AS (SELECT DISTINCT (l.played_at AT TIME ZONE $3)::date AS day`+publicFrom+inRange+`),
		     g AS (SELECT day, day - (row_number() OVER (ORDER BY day))::int AS grp FROM d)
		SELECT count(*)::int, min(day), max(day) FROM g GROUP BY grp ORDER BY count(*) DESC, min(day) LIMIT 1`,
		from, to, tz).Scan(&st.Days, &sFrom, &sTo)
	if err == nil {
		st.From, st.To = sFrom.Format(time.DateOnly), sTo.Format(time.DateOnly)
		rw.LongestStreak = &st
	} else if err != pgx.ErrNoRows {
		return rw, err
	}

	// Most played artist whose first-ever public play falls in this year.
	var na model.NewArtist
	err = s.db.QueryRow(ctx, `
		WITH first AS (
		  SELECT t.artist_id, min(l.played_at) AS f
		  FROM music_listens l JOIN music_tracks t ON t.id = l.track_id
		  WHERE l.duplicate_of IS NULL AND NOT l.private
		  GROUP BY t.artist_id
		), y AS (
		  SELECT a.id, a.name, count(*)::int AS n`+publicFrom+inRange+`
		  GROUP BY a.id, a.name
		)
		SELECT y.name, y.n, first.f FROM y JOIN first ON first.artist_id = y.id
		WHERE first.f >= $1 AND first.f < $2
		ORDER BY y.n DESC, y.id LIMIT 1`, from, to).Scan(&na.Artist, &na.Plays, &na.FirstHeard)
	if err == nil {
		rw.TopNewArtist = &na
	} else if err != pgx.ErrNoRows {
		return rw, err
	}

	// The track played most times on a single local day.
	var dl model.DayLoop
	var day time.Time
	err = s.db.QueryRow(ctx, `
		SELECT (l.played_at AT TIME ZONE $3)::date, count(*)::int, t.id, a.name, t.title, t.artwork_url, t.link_url, t.duration_ms`+
		publicFrom+inRange+`
		GROUP BY 1, t.id, a.name
		ORDER BY count(*) DESC, 1 LIMIT 1`, from, to, tz).
		Scan(&day, &dl.Plays, &dl.Track.ID, &dl.Track.Artist, &dl.Track.Title, &dl.Track.ArtworkURL, &dl.Track.LinkURL, &dl.Track.DurationMs)
	if err == nil {
		dl.Date = day.Format(time.DateOnly)
		rw.MostLooped = &dl
	} else if err != pgx.ErrNoRows {
		return rw, err
	}

	for _, order := range []string{"ASC", "DESC"} {
		rows, err := s.db.Query(ctx, `
			SELECT t.id, a.name, t.title, al.title, t.artwork_url, t.link_url, t.duration_ms, l.played_at, l.source`+
			publicFrom+inRange+` ORDER BY l.played_at `+order+` LIMIT 1`, from, to)
		if err != nil {
			return rw, err
		}
		list, err := pgx.CollectRows(rows, scanRecent)
		if err != nil {
			return rw, err
		}
		if len(list) == 1 {
			if order == "ASC" {
				rw.FirstTrack = &list[0]
			} else {
				rw.LastTrack = &list[0]
			}
		}
	}
	if rw.TopArtists == nil {
		rw.TopArtists = []model.TopItem{}
	}
	return rw, nil
}

// TrackByKeys finds a track for now-playing enrichment.
func (s *MusicRepository) TrackByKeys(ctx context.Context, artistKey, titleKey string) (*model.TrackRef, error) {
	var x model.TrackRef
	err := s.db.QueryRow(ctx, `
		SELECT t.id, a.name, t.title, t.artwork_url, t.link_url, t.duration_ms
		FROM music_tracks t JOIN music_artists a ON a.id = t.artist_id WHERE a.key = $1 AND t.key = $2`, artistKey, titleKey).
		Scan(&x.ID, &x.Artist, &x.Title, &x.ArtworkURL, &x.LinkURL, &x.DurationMs)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return &x, err
}

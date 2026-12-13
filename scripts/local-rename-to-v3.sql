-- Run once, by hand, on a database created by the old migrations 001_init.sql + 002_library_sync.sql
-- (Radit's local music_diary). It renames everything to exactly what migrations/001_music.sql creates
-- on a fresh database, keeping the data. Fresh databases never need this.
--
--   psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/local-rename-to-v3.sql
--   go run ./cmd/dta32-site-backend migrate      # then applies only 002_site.sql
--
-- Runs in one transaction; it aborts without changes if music_listens already exists.

BEGIN;

DO $$ BEGIN
  IF to_regclass('public.music_listens') IS NOT NULL THEN
    RAISE EXCEPTION 'already renamed (music_listens exists)';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM schema_migrations WHERE name = '002_library_sync.sql') THEN
    RAISE EXCEPTION 'expected migrations 001_init.sql and 002_library_sync.sql to be applied';
  END IF;
END $$;

-- Tables
ALTER TABLE artists RENAME TO music_artists;
ALTER TABLE albums RENAME TO music_albums;
ALTER TABLE tracks RENAME TO music_tracks;
ALTER TABLE listens RENAME TO music_listens;
ALTER TABLE lastfm_outbox RENAME TO music_lastfm_outbox;
ALTER TABLE pinned_tracks RENAME TO music_pinned_tracks;
ALTER TABLE library_play_state RENAME TO music_library_play_state;

-- Constraints (renaming a unique/primary key constraint renames its index too)
ALTER TABLE music_artists RENAME CONSTRAINT artists_key_key TO music_artists_key_key;
ALTER TABLE music_artists RENAME CONSTRAINT artists_pkey TO music_artists_pkey;
ALTER TABLE music_albums RENAME CONSTRAINT albums_artist_id_fkey TO music_albums_artist_id_fkey;
ALTER TABLE music_albums RENAME CONSTRAINT albums_artist_id_key_key TO music_albums_artist_id_key_key;
ALTER TABLE music_albums RENAME CONSTRAINT albums_pkey TO music_albums_pkey;
ALTER TABLE music_tracks RENAME CONSTRAINT tracks_artist_id_fkey TO music_tracks_artist_id_fkey;
ALTER TABLE music_tracks RENAME CONSTRAINT tracks_artist_id_key_key TO music_tracks_artist_id_key_key;
ALTER TABLE music_tracks RENAME CONSTRAINT tracks_duration_src_check TO music_tracks_duration_src_check;
ALTER TABLE music_tracks RENAME CONSTRAINT tracks_pkey TO music_tracks_pkey;
ALTER TABLE music_listens RENAME CONSTRAINT listens_album_id_fkey TO music_listens_album_id_fkey;
ALTER TABLE music_listens RENAME CONSTRAINT listens_client_id_key TO music_listens_client_id_key;
ALTER TABLE music_listens RENAME CONSTRAINT listens_duplicate_of_fkey TO music_listens_duplicate_of_fkey;
ALTER TABLE music_listens RENAME CONSTRAINT listens_pkey TO music_listens_pkey;
ALTER TABLE music_listens RENAME CONSTRAINT listens_source_check TO music_listens_source_check;
ALTER TABLE music_listens RENAME CONSTRAINT listens_source_played_at_track_id_key TO music_listens_source_played_at_track_id_key;
ALTER TABLE music_listens RENAME CONSTRAINT listens_track_id_fkey TO music_listens_track_id_fkey;
ALTER TABLE music_lastfm_outbox RENAME CONSTRAINT lastfm_outbox_listen_id_fkey TO music_lastfm_outbox_listen_id_fkey;
ALTER TABLE music_lastfm_outbox RENAME CONSTRAINT lastfm_outbox_pkey TO music_lastfm_outbox_pkey;
ALTER TABLE music_lastfm_outbox RENAME CONSTRAINT lastfm_outbox_state_check TO music_lastfm_outbox_state_check;
ALTER TABLE music_pinned_tracks RENAME CONSTRAINT pinned_tracks_pkey TO music_pinned_tracks_pkey;
ALTER TABLE music_library_play_state RENAME CONSTRAINT library_play_state_pkey TO music_library_play_state_pkey;

-- Plain indexes
ALTER INDEX tracks_key RENAME TO music_tracks_key;
ALTER INDEX listens_public_played_at RENAME TO music_listens_public_played_at;
ALTER INDEX listens_track RENAME TO music_listens_track;
ALTER INDEX lastfm_outbox_pending RENAME TO music_lastfm_outbox_pending;

-- Sequences
ALTER SEQUENCE artists_id_seq RENAME TO music_artists_id_seq;
ALTER SEQUENCE albums_id_seq RENAME TO music_albums_id_seq;
ALTER SEQUENCE tracks_id_seq RENAME TO music_tracks_id_seq;
ALTER SEQUENCE listens_id_seq RENAME TO music_listens_id_seq;
ALTER SEQUENCE pinned_tracks_id_seq RENAME TO music_pinned_tracks_id_seq;

-- Migration history: the two old files are now one.
DELETE FROM schema_migrations WHERE name IN ('001_init.sql', '002_library_sync.sql');
INSERT INTO schema_migrations (name) VALUES ('001_music.sql');

COMMIT;

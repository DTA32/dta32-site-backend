-- 001_music: music diary. Normalised catalogue (artists, albums, tracks), listens, Last.fm outbox,
-- pins and the iPhone library-sync state. Every table is prefixed music_ (decision D23).
--
-- An existing database created by the old 001_init.sql + 002_library_sync.sql is converted to this
-- schema by scripts/local-rename-to-v3.sql instead.
--
-- `key` columns hold service.ArtistKey/AlbumKey/TitleKey output and are what everything
-- groups and joins on. `name`/`title` are display spellings: the most common raw spelling,
-- recomputed from listens.raw by `dta32-site-backend refresh-names` (runs after every import).

CREATE TABLE music_artists (
  id   bigserial PRIMARY KEY,
  key  text NOT NULL UNIQUE,
  name text NOT NULL
);

CREATE TABLE music_albums (
  id        bigserial PRIMARY KEY,
  artist_id bigint NOT NULL REFERENCES music_artists(id),  -- album artist (track artist when unknown)
  key       text NOT NULL,
  title     text NOT NULL,
  UNIQUE (artist_id, key)
);

-- A track is a song by an artist, independent of the album it was played from.
CREATE TABLE music_tracks (
  id           bigserial PRIMARY KEY,
  artist_id    bigint NOT NULL REFERENCES music_artists(id),
  key          text NOT NULL,
  title        text NOT NULL,
  mbid         text,
  duration_ms  int,
  duration_src text CHECK (duration_src IN ('apple_music','itunes','spotify_trackdone')),
  artwork_url  text,
  link_url     text,
  looked_up_at timestamptz,   -- null = iTunes enrichment never tried
  UNIQUE (artist_id, key)
);
CREATE INDEX music_tracks_key ON music_tracks (key);

CREATE TABLE music_listens (
  id           bigserial PRIMARY KEY,
  track_id     bigint NOT NULL REFERENCES music_tracks(id),
  album_id     bigint REFERENCES music_albums(id),
  played_at    timestamptz NOT NULL,           -- START of play, UTC
  played_ms    int,                            -- actually listened, when the source knows
  source       text NOT NULL CHECK (source IN ('apple_music','ios_library','spotify','lastfm')),
  source_ref   text,                           -- spotify uri / last.fm url / apple persistent id
  client_id    uuid UNIQUE,                    -- Apple Music Presence Scrobble.id (idempotent retries)
  private      boolean NOT NULL DEFAULT false, -- hidden from public reads (Spotify incognito)
  duplicate_of bigint REFERENCES music_listens(id),  -- set by dedupe; stats read rows WHERE duplicate_of IS NULL
  raw          jsonb NOT NULL,                 -- original record as received
  created_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (source, played_at, track_id)
);
CREATE INDEX music_listens_public_played_at ON music_listens (played_at DESC) WHERE duplicate_of IS NULL AND NOT private;
CREATE INDEX music_listens_track ON music_listens (track_id, played_at);

-- Only live scrobbles (from Apple Music Presence) get a row; imports are already on Last.fm or too old.
CREATE TABLE music_lastfm_outbox (
  listen_id  bigint PRIMARY KEY REFERENCES music_listens(id),
  state      text NOT NULL DEFAULT 'pending'
             CHECK (state IN ('pending','sent','ignored','failed','too_old')),
  attempts   int NOT NULL DEFAULT 0,
  last_error text,
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX music_lastfm_outbox_pending ON music_lastfm_outbox (listen_id) WHERE state = 'pending';

-- Managed by SQL only (decision D13).
CREATE TABLE music_pinned_tracks (
  id          bigserial PRIMARY KEY,
  artist      text NOT NULL,
  title       text NOT NULL,
  artwork_url text,             -- optional override, else tracks.artwork_url
  link_url    text,
  sort_order  int NOT NULL DEFAULT 0,
  active      boolean NOT NULL DEFAULT true,
  created_at  timestamptz NOT NULL DEFAULT now()
);

-- iPhone plays via an iOS Shortcuts library snapshot (POST /v3/music/library-sync, decision D19).
-- Last seen state of each library song, so a re-sent snapshot produces nothing new.
-- key = ArtistKey | TitleKey | AlbumKey: Shortcuts exposes no persistent song ID.
CREATE TABLE music_library_play_state (
  key         text PRIMARY KEY,
  last_played timestamptz NOT NULL,
  play_count  int NOT NULL,
  updated_at  timestamptz NOT NULL DEFAULT now()
);

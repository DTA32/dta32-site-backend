-- 003_social: content synced from other platforms (`dta32-site-backend sync`), plus photos.
-- Images are copied to R2; image_source keeps the original URL so one is only fetched again when
-- it changes. Sync never writes `active`, so a row hidden by SQL stays hidden. Books and vinyls
-- gone from their platform get removed_at instead of being deleted, and lose it if they come back.

-- Medium and DEV posts are full articles with a page of their own. Tweets only appear in lists:
-- no slug, empty title, the text in content.
ALTER TABLE blog_articles
  ADD COLUMN source text NOT NULL DEFAULT 'site'
    CONSTRAINT blog_articles_source CHECK (source IN ('site', 'medium', 'devto', 'twitter')),
  ADD COLUMN external_id  text,                      -- post or tweet id; NULL for the site's own
  ADD COLUMN source_url   text NOT NULL DEFAULT '',  -- the original, '' for the site's own
  ADD COLUMN image_source text NOT NULL DEFAULT '',
  ALTER COLUMN slug DROP NOT NULL,
  ADD CONSTRAINT blog_articles_external_id CHECK ((source = 'site') = (external_id IS NULL)),
  ADD CONSTRAINT blog_articles_slug CHECK ((source = 'twitter') = (slug IS NULL));
CREATE UNIQUE INDEX blog_articles_external ON blog_articles (source, external_id);

-- Goodreads
CREATE TABLE books (
  id           bigserial PRIMARY KEY,
  external_id  text NOT NULL UNIQUE,                 -- Goodreads review id
  title        text NOT NULL,
  author       text NOT NULL,
  cover        text NOT NULL DEFAULT '',
  image_source text NOT NULL DEFAULT '',
  shelf        text NOT NULL CHECK (shelf IN ('currently-reading', 'read', 'to-read')),
  rating       smallint CHECK (rating BETWEEN 1 AND 5),
  review       text NOT NULL DEFAULT '',
  url          text NOT NULL,
  position     int NOT NULL,                         -- place on its shelf, latest first
  active       boolean NOT NULL DEFAULT true,
  removed_at   timestamptz                           -- set by sync when gone from Goodreads
);

-- Letterboxd: diary entries from the RSS feed, plus films only marked as watched, seeded from
-- the CSV export (external_id and watched_on NULL). Logging a seeded film replaces its seed.
CREATE TABLE movies (
  id           bigserial PRIMARY KEY,
  external_id  text UNIQUE,                          -- Letterboxd diary entry id
  film_slug    text NOT NULL,
  title        text NOT NULL,
  year         smallint,
  poster       text NOT NULL DEFAULT '',
  image_source text NOT NULL DEFAULT '',
  watched_on   date,
  rating       numeric(2,1) CHECK (rating BETWEEN 0.5 AND 5),
  review       text NOT NULL DEFAULT '',
  has_spoilers boolean NOT NULL DEFAULT false,
  rewatch      boolean NOT NULL DEFAULT false,
  url          text NOT NULL,
  active       boolean NOT NULL DEFAULT true
);
CREATE UNIQUE INDEX movies_seed ON movies (film_slug) WHERE external_id IS NULL;
CREATE INDEX movies_listing ON movies (watched_on DESC NULLS LAST, id DESC) WHERE active;

-- Discogs
CREATE TABLE vinyls (
  id           bigserial PRIMARY KEY,
  external_id  text NOT NULL UNIQUE,                 -- Discogs instance id (one per copy owned)
  title        text NOT NULL,
  artist       text NOT NULL,
  year         smallint,
  cover        text NOT NULL DEFAULT '',
  image_source text NOT NULL DEFAULT '',
  url          text NOT NULL,
  added_at     timestamptz NOT NULL,
  active       boolean NOT NULL DEFAULT true,
  removed_at   timestamptz                           -- set by sync when gone from Discogs
);

-- Photos are uploaded to R2 by hand and managed by SQL, like the rest of the site's own content.
CREATE TABLE photos (
  id       bigserial PRIMARY KEY,
  image    text NOT NULL UNIQUE,                     -- https://static.dta32.my.id/photos/...
  caption  text NOT NULL DEFAULT '',
  taken_on date,
  position int NOT NULL DEFAULT 0,                   -- lowest first, then newest
  active   boolean NOT NULL DEFAULT true
);

-- 002_site: dta32-site content, moved from Mongo Atlas (decision D24). Managed by SQL only (D27),
-- except messages, which the contact forms on dta32.my.id and mraditya.my.id write.
-- `dta32-site-backend import site` loads a mongoexport of the old collections.

CREATE TABLE blog_articles (
  id           bigserial PRIMARY KEY,
  slug         text NOT NULL UNIQUE,
  title        text NOT NULL,
  category     text NOT NULL,
  content      text NOT NULL,          -- markdown
  image        text NOT NULL DEFAULT '',
  date_created date NOT NULL,
  active       boolean NOT NULL DEFAULT true
);
CREATE INDEX blog_articles_listing ON blog_articles (date_created DESC, id DESC) WHERE active;
CREATE INDEX blog_articles_category ON blog_articles (lower(category)) WHERE active;

CREATE TABLE blog_categories (
  id          bigserial PRIMARY KEY,
  name        text NOT NULL,
  description text NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX blog_categories_name ON blog_categories (lower(name));

CREATE TABLE contacts (
  id       bigserial PRIMARY KEY,
  platform text NOT NULL,
  username text NOT NULL,
  icon     text NOT NULL DEFAULT '',
  link     text NOT NULL,
  active   boolean NOT NULL DEFAULT true
);

CREATE TABLE quotes (
  id      bigserial PRIMARY KEY,
  content text NOT NULL,
  active  boolean NOT NULL DEFAULT true
);

CREATE TABLE messages (
  id         bigserial PRIMARY KEY,
  name       text NOT NULL,
  email      text NOT NULL,
  content    text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()  -- imported rows: the Mongo ObjectId's timestamp
);
CREATE INDEX messages_created_at ON messages (created_at DESC);

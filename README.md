# dta32-site-backend

The API behind https://dta32.my.id and https://mraditya.my.id, served at `https://api.dta32.my.id`. Every route is under `/v3`, grouped by domain:

| Domain | Routes | What |
|---|---|---|
| Blog | `/v3/blog*` | Articles and categories |
| Contacts | `/v3/contacts` | Links shown on dta32.my.id |
| Quotes | `/v3/quotes` | Quote graffiti behind the blog section |
| Messages | `/v3/messages` | Contact forms on both sites |
| Books | `/v3/books` | Goodreads shelves |
| Movies | `/v3/movies` | Letterboxd diary |
| Vinyls | `/v3/vinyls` | Discogs collection |
| Photos | `/v3/photos` | Photos on R2 |
| Health | `/healthz` | Database status |

Medium and DEV posts, tweets, books, movies and vinyls are copied into Postgres once a day by the [`sync` command](#sync); no request ever waits on another platform.

Blog, contacts, quotes and messages moved here from dta32-site's Next.js `/api/v2` routes and Mongo Atlas.

**Music lives in [dta32-site-backend-music](https://github.com/DTA32/dta32-site-backend-music).** This repo started as the "music-diary" scrobble service and served it under `/v3/music` until the split. Envoy now sends `api.dta32.my.id/music/*` to that service, so this one can roll out with no downtime. The old `/v3/music/*` paths answer 404 here.

Docs kept outside the repo, in `~/code`:
- `dta32-site-backend-PLAN.md`: design, decisions (D1–D27) and rollout (music parts now apply to dta32-site-backend-music).
- `dta32-site-backend-DEPLOY.md`: deployment and the first-deploy runbook.

## Stack

Go 1.26 · gin · Postgres (pgx v5) · plain SQL migrations embedded in the binary (applied on `serve` start).

## Layout

Requests flow **router → handler → service → repository**, with one file per domain in each layer (`blog`, `contact`, `quote`, `message`, `book`, `movie`, `vinyl`, `photo`, `health`), like bandung-coffeeshop-be.

```
cmd/dta32-site-backend/
  main.go        entry point: dispatches subcommands
  router.go      Router (every route) and runServe (wiring + the rate limiter's sweep)
  cmd.go         the other subcommands: migrate, sync, import
handler/         gin handlers per domain; parse the request, call the service, map errors to status codes
service/         business logic per domain; sync.go (platform sync), image.go (copies to R2)
client/          calls to Medium, DEV, Letterboxd, Goodreads, Discogs, X and R2
repository/      Postgres queries per domain (site_import.go for the Mongo import)
model/           types per domain (blog.go, contact.go, quote.go, message.go)
middleware/      CORS, request log
helper/          {data, message} responses, query params, rate limiter
importer/        readers for the Mongo export, the Letterboxd CSV export and the X archive
migrations/      002_site.sql, 003_social.sql: embedded, applied by `migrate` and `serve`
                 (001_music.sql moved to dta32-site-backend-music; numbering continues at 004)
config/          env / .env loading
```

## Local setup

```sh
cp .env.example .env              # set DATABASE_URL
createdb -h localhost -U postgres dta32_site
go run ./cmd/dta32-site-backend migrate
go run ./cmd/dta32-site-backend serve      # :8080 (APP_PORT), applies migrations first
```

## Response format

Every response body, `/healthz` included, is `{"data": …, "message": …}`. The HTTP status code says whether it worked; errors have `data: null` and a `message`. Unknown routes answer 404 `Not found`.

## Blog

Tables `blog_articles` and `blog_categories`. GETs are public (CORS `*`) and cached for 60 s; each keeps the request params and `data` of the v2 route it replaces, except that the list was a bare array.

| Endpoint | v2 route | `data` |
|---|---|---|
| `GET /v3/blog?page=1&limit=8&category=&source=&preview=` | `/api/v2/blog/get` | `{total, items: [{slug, image, category, title, description, date_created, source, source_url}]}`: active articles, newest first; `description` = first 200 characters; `category` is case-insensitive; `limit` max 50 |
| `GET /v3/blog/:slug` | `/api/v2/blog/[slug]` | `{id, active, category, content, date_created, image, slug, title, source, source_url}`; 404 `Article not found` |
| `GET /v3/blog/categories` | `/api/v2/blog/category` | `[name]` |
| `GET /v3/blog/categories/:slug` | `/api/v2/blog/category/[slug]` | the description; dashes in the slug stand for spaces; 404 `Category not found` |

`source` is `site`, `medium`, `devto` or `twitter`. Medium and DEV posts have a page here like the site's own, with `content` as markdown and `source_url` pointing at the original.

`source` can be a comma-separated list; without it the list has every source. `preview=true` keeps only the 3 latest tweets (3 in total, not per page), for the blog row on the home page: there are far more tweets than articles.

`total` is how many posts match `category`, `source` and `preview` on all pages together, also on a page past the end (where `items` is `[]`).

Tweets have no page here. They come with `slug: null`, an empty `title` and the whole text in `description`, and their first photo (or a video's preview frame) in `image`. A tweet has text, an image or both, so either can be `""`. Link them to `source_url`.

Articles are written with SQL:

```sql
INSERT INTO blog_articles (slug, title, category, content, image, date_created)
VALUES ('my-post', 'My post', 'Example', '# Markdown…', 'https://static.dta32.my.id/…', current_date);
```

Synced posts keep the slug, category and `active` they were first saved with, so those can be changed by SQL (e.g. a category that matches one of the site's tags). Title, text and cover follow the original.

## Books, movies, vinyls, photos

Public GETs, cached 60 s, active rows only. Hide one with SQL: `UPDATE movies SET active = false WHERE id = 3;`. The sync never changes `active`.

| Endpoint | `data` |
|---|---|
| `GET /v3/books?shelf=` | `[{id, title, author, cover, shelf, rating, review, url}]`: currently reading, then read, then want to read, latest first. `shelf` picks one of `currently-reading`, `read`, `to-read` |
| `GET /v3/movies?page=1&limit=20` | `[{id, title, year, poster, watched_on, rating, review, has_spoilers, rewatch, url}]`: latest watched first, films without a date last; `limit` max 50 |
| `GET /v3/vinyls` | `{total, items: [{id, title, artist, year, cover, url}]}`: latest added first |
| `GET /v3/photos?page=1&limit=20` | `[{id, image, caption, taken_on}]`: by `position`, then newest; `limit` max 50 |

`rating`, `year`, `watched_on` and `taken_on` can be `null`; `cover` and `poster` can be `""`.

Photos are added by hand. Remove the location first (`exiftool -gps:all= photo.jpg`), because the bucket is public, then upload to the `dta32` R2 bucket under `photos/` and add a row:

```sql
INSERT INTO photos (image, caption, taken_on) VALUES ('https://static.dta32.my.id/photos/field-trip.webp', 'field trip', '2026-12-20');
```

## Sync

```sh
go run ./cmd/dta32-site-backend sync all         # or one of: medium devto letterboxd goodreads discogs twitter
```

In production a CronJob runs `sync all` daily at 04:00 WIB on the homeserver, whose residential IP is less likely to be blocked. A platform that fails doesn't stop the others, keeps its stored rows and makes the job fail. An empty answer from a platform that had items counts as a failure.

| Source | How | Limits |
|---|---|---|
| Medium | RSS | latest 10 posts; member-only posts are cut short; replies to other people's posts may show up as posts |
| DEV | public API | cross-posts (canonical URL elsewhere) are skipped; embeds become links |
| Letterboxd | RSS | recent films logged with a date; see the import below for the rest |
| Goodreads | embeddable widget (HTML) | 100 books per shelf, no read dates, long reviews are cut |
| Discogs | API, `DISCOGS_TOKEN` | vinyl formats only |
| X | web API with a login cookie, [twitter-scraper](https://github.com/imperatrona/twitter-scraper) | latest 10 tweets, without replies and retweets |

Books and vinyls that disappear from their platform are soft-deleted: `removed_at` is set, the API leaves them out, and they return if they reappear there. Posts, tweets and movies always stay.

Covers and posters are copied to the `dta32` R2 bucket under `covers/` and served from `static.dta32.my.id`. If a copy fails, the row is saved without it and the next sync tries again. Images inside posts still load from Medium and DEV.

A quote tweet gets the quoted text on a new line, like old hand-written retweets: `can confirm`, then `RT @someone: …`. Imported archive tweets keep a link to the quoted tweet instead, because the archive doesn't have its text.

`import tweets` also fills in the image of a tweet already stored without one.

**X cookies:** log in to x.com with the spare account, then copy `auth_token` and `ct0` from the browser's dev tools (Application → Cookies). Logging that session out ends them; `sync` then fails for `twitter`.

### Imports

Both can run again safely and take `--dry-run`.

```sh
# Films only marked as watched: Letterboxd → Settings → Data → Export, unzipped.
# Opens each new film's page for its poster, about one a second.
go run ./cmd/dta32-site-backend import letterboxd ~/Downloads/letterboxd-export

# Older tweets: only data/tweets.js from the X archive. The rest of the archive has private data.
go run ./cmd/dta32-site-backend import tweets ~/Downloads/twitter-archive/data/tweets.js
```

Seeded films have no watch date. Logging one on Letterboxd replaces the seed.

## Contacts

Table `contacts`. `GET /v3/contacts` (v2: `/api/v2/contact`) returns `[{id, active, icon, link, platform, username}]`, active only, in insertion order; cached 60 s. Edited with SQL.

## Quotes

Table `quotes`. `GET /v3/quotes` (v2: `/api/v2/quote`) returns the active quotes' text as `[content]`; cached 60 s. Edited with SQL, e.g. `UPDATE quotes SET active = false WHERE id = 3;`.

## Messages

Table `messages`. `POST /v3/messages` (v2: `/api/v2/message`) takes `{name, email, content}`:
- 201 `Message sent successfully!`
- 400 `One or more field is empty!`, `Email is not valid!` or `Field too long` (name 100, email 254, content 5000)
- 429 `Too many messages, try again later.` with `Retry-After`

Browser origins `https://dta32.my.id` and `https://mraditya.my.id` may POST (override with `MESSAGE_ORIGINS`, e.g. to add `http://localhost:3000` locally). Each client IP gets 3 messages per rolling hour, in memory; the IP is `CF-Connecting-IP` (the host is behind Cloudflare), else the first `X-Forwarded-For` hop.

```sql
SELECT name, email, content, created_at FROM messages ORDER BY created_at DESC LIMIT 20;
```

## Importing from Mongo Atlas

Blog, contacts, quotes and messages came from dta32-site's Mongo Atlas database:

```sh
mkdir -m 700 mongo-export      # gitignored; holds names and emails from the contact form
for c in article blog_category contact quote message; do
  mongoexport --uri "mongodb+srv://<read-only user>:<pw>@dta32.nywwagk.mongodb.net/dta32-site" -c $c -o mongo-export/$c.json
done
go run ./cmd/dta32-site-backend import site mongo-export --dry-run
go run ./cmd/dta32-site-backend import site mongo-export
rm -r mongo-export
```

Existing rows are matched by natural key and never overwritten: articles by slug, categories by name, contacts by platform + username + link, quotes by content, messages by email + content + time. Message times come from the Mongo ObjectId (Mongo stored no date). The `song` collection is not imported; pins live in dta32-site-backend-music's `music_pinned_tracks`.

## Health

`GET /healthz`: 503 `db down` when Postgres is unreachable; otherwise `data: {status: "ok"}`.

## Tests

```sh
go vet ./... && go test ./...
```

No database or network needed: message validation, the rate limiter, the platform parsers (on saved answers in `client/testdata`), the import readers, and the router (CORS, validation, routing).

## Deployment

Production runs on the `dta32-kube` cluster at `https://api.dta32.my.id`, built by Woodpecker and rolled out by Flux image automation with a zero-downtime `RollingUpdate`. See `~/code/dta32-site-backend-DEPLOY.md` for the manifests and the first-deploy runbook.

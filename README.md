# dta32-site-backend

The API behind https://dta32.my.id and https://mraditya.my.id, served at `https://api.dta32.my.id`. Every route is under `/v3`, grouped by domain:

| Domain | Routes | What |
|---|---|---|
| Blog | `/v3/blog*` | Articles and categories |
| Contacts | `/v3/contacts` | Links shown on dta32.my.id |
| Quotes | `/v3/quotes` | Quote graffiti behind the blog section |
| Messages | `/v3/messages` | Contact forms on both sites |
| Health | `/healthz` | Database status |

Blog, contacts, quotes and messages moved here from dta32-site's Next.js `/api/v2` routes and Mongo Atlas.

**Music lives in [dta32-site-backend-music](https://github.com/DTA32/dta32-site-backend-music).** This repo started as the "music-diary" scrobble service and served it under `/v3/music` until the split. Envoy now sends `api.dta32.my.id/music/*` to that service, so this one can roll out with no downtime. The old `/v3/music/*` paths answer 404 here.

Docs kept outside the repo, in `~/code`:
- `dta32-site-backend-PLAN.md`: design, decisions (D1–D27) and rollout (music parts now apply to dta32-site-backend-music).
- `dta32-site-backend-DEPLOY.md`: deployment and the first-deploy runbook.

## Stack

Go 1.26 · gin · Postgres (pgx v5) · plain SQL migrations embedded in the binary (applied on `serve` start).

## Layout

Requests flow **router → handler → service → repository**, with one file per domain in each layer (`blog`, `contact`, `quote`, `message`, `health`), like bandung-coffeeshop-be.

```
cmd/dta32-site-backend/
  main.go        entry point: dispatches subcommands
  router.go      Router (every route) and runServe (wiring + the rate limiter's sweep)
  cmd.go         the other subcommands: migrate, import site
handler/         gin handlers per domain; parse the request, call the service, map errors to status codes
service/         business logic per domain
repository/      Postgres queries per domain (site_import.go for the Mongo import)
model/           types per domain (blog.go, contact.go, quote.go, message.go)
middleware/      CORS, request log
helper/          {data, message} responses, query params, rate limiter
importer/        streaming reader for the Mongo export
migrations/      002_site.sql: embedded, applied by `migrate` and `serve` (001_music.sql moved to
                 dta32-site-backend-music; numbering continues at 003)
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

Tables `blog_articles` and `blog_categories`. GETs are public (CORS `*`) and cached for 60 s; each keeps the request params and `data` of the v2 route it replaces.

| Endpoint | v2 route | `data` |
|---|---|---|
| `GET /v3/blog?page=1&limit=8&category=` | `/api/v2/blog/get` | `[{slug, image, category, title, description}]`: active articles, newest first; `description` = first 200 characters; `category` is case-insensitive; `limit` max 50 |
| `GET /v3/blog/:slug` | `/api/v2/blog/[slug]` | `{id, active, category, content, date_created, image, slug, title}`; 404 `Article not found` |
| `GET /v3/blog/categories` | `/api/v2/blog/category` | `[name]` |
| `GET /v3/blog/categories/:slug` | `/api/v2/blog/category/[slug]` | the description; dashes in the slug stand for spaces; 404 `Category not found` |

Articles are written with SQL:

```sql
INSERT INTO blog_articles (slug, title, category, content, image, date_created)
VALUES ('my-post', 'My post', 'Example', '# Markdown…', 'https://static.dta32.my.id/…', current_date);
```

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

No database or network needed: message validation, the rate limiter, the Mongo export reader, and the router (CORS, validation, routing).

## Deployment

Production runs on the `dta32-kube` cluster at `https://api.dta32.my.id`, built by Woodpecker and rolled out by Flux image automation with a zero-downtime `RollingUpdate`. See `~/code/dta32-site-backend-DEPLOY.md` for the manifests and the first-deploy runbook.

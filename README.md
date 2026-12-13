# dta32-site-backend

The API behind https://dta32.my.id and https://mraditya.my.id, served at `https://api.dta32.my.id`. Every route is under `/v3`, grouped by domain:

| Domain | Routes | What |
|---|---|---|
| Music | `/v3/music/*` | Self-hosted scrobble service and source of truth for Radit's listening history. Apple Music Presence and an iPhone shortcut send plays here, the server forwards them to Last.fm, and the sites read now playing, top tracks and rewind stats. Spotify and Last.fm exports can be imported. |
| Blog | `/v3/blog*` | Articles and categories |
| Contacts | `/v3/contacts` | Links shown on dta32.my.id |
| Quotes | `/v3/quotes` | Quote graffiti behind the blog section |
| Messages | `/v3/messages` | Contact forms on both sites |
| Health | `/healthz` | Database and Last.fm forwarder status |

Blog, contacts, quotes and messages moved here from dta32-site's Next.js `/api/v2` routes and Mongo Atlas. The service started as "music-diary"; older notes may still use that name.

Docs kept outside the repo, in `~/code`:
- `dta32-site-backend-PLAN.md`: design, decisions (D1–D27) and rollout.
- `dta32-site-backend-DEPLOY.md`: deployment and the first-deploy runbook.
- `dta32-site-backend-IPHONE_SHORTCUT.md`: building the iPhone scrobbling shortcut.

## Stack

Go 1.26 · gin · Postgres (pgx v5) · plain SQL migrations embedded in the binary (applied on `serve` start).

## Layout

Requests flow **router → handler → service → repository**, with one file per domain in each layer (`music`, `blog`, `contact`, `quote`, `message`, `health`), like bandung-coffeeshop-be.

```
cmd/dta32-site-backend/
  main.go        entry point: dispatches subcommands
  router.go      Router (every route) and runServe (wiring + background workers)
  cmd.go         the other subcommands: migrate, import, dedupe, enrich, refresh-names, lastfm-auth
handler/         gin handlers per domain; parse the request, call the service, map errors to status codes
service/         business logic per domain; music_* files hold the music helpers (dedupe, periods,
                 library-sync parsing, now playing, iTunes enricher, Last.fm forwarder)
repository/      Postgres queries per domain (music_* for music; site_import.go for the Mongo import)
model/           types per domain (music*.go, blog.go, contact.go, quote.go, message.go)
client/          external services: iTunes Search, Last.fm API
middleware/      bearer tokens, CORS, request log
helper/          {data, message} responses, query params, music key normalisation, rate limiter
importer/        streaming readers for the Spotify, Last.fm and Mongo exports
migrations/      001_music.sql, 002_site.sql: embedded, applied by `migrate` and `serve`
scripts/         one-off SQL (local-rename-to-v3.sql)
config/          env / .env loading
```

## Local setup

```sh
cp .env.example .env              # set DATABASE_URL
createdb -h localhost -U postgres dta32_site
go run ./cmd/dta32-site-backend migrate
go run ./cmd/dta32-site-backend serve      # :8080 (APP_PORT), applies migrations first
```

A database created before the rename (old `001_init.sql` + `002_library_sync.sql`, unprefixed tables) is converted in place, keeping its data:

```sh
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f scripts/local-rename-to-v3.sql
go run ./cmd/dta32-site-backend migrate     # applies 002_site.sql
```

## Response format

Every response body, `/healthz` included, is `{"data": …, "message": …}`. The HTTP status code says whether it worked; errors have `data: null` and a `message`. Unknown routes answer 404 `Not found`.

## Music

Tables are prefixed `music_` (`music_artists`, `music_tracks`, `music_albums`, `music_listens`, `music_lastfm_outbox`, `music_pinned_tracks`, `music_library_play_state`).

### Reads

Public (CORS `*`). Duplicates and private plays are always excluded, and periods use `TZ` (default Asia/Jakarta).

| Endpoint | `data` |
|---|---|
| `GET /v3/music/now-playing` | `{is_playing, track, started_at, progress_ms}`; in memory, expires at track end + 30 s |
| `GET /v3/music/recent?limit=20` | `{items}`: latest plays (max 100) |
| `GET /v3/music/top/{tracks,artists,albums}?period=&limit=10` | `{period, items}`. `period`: `this_month` (default), `last_month`, `month:YYYY-MM`, `Nd`, `this_year`, `year:YYYY`, `all`. Tracks also return `pinned` (rows of `music_pinned_tracks`). |
| `GET /v3/music/stats/overview` | all-time totals, per source, per year |
| `GET /v3/music/stats/rewind?year=YYYY` | totals, top 5s, per month, weekday×hour heatmap, longest streak, top new artist, most-looped day, first/last track; cached 1 h (current year) / 24 h |

Read endpoints never call iTunes inline. A track without artwork returns `artwork_url: null` and is queued for the enricher, which runs inside `serve`: one iTunes lookup (`country=ID`) about every 4 s, most-played first. A hit stores 600 px artwork, the Apple Music link and the track length; a miss is retried after 30 days. `go run ./cmd/dta32-site-backend enrich --limit 200` warms the cache now.

### Writes from Apple Music Presence

Need `Authorization: Bearer $WRITE_TOKEN`; they answer 503 while `WRITE_TOKEN` is unset.

| Endpoint | Body | Result |
|---|---|---|
| `POST /v3/music/scrobbles` | `{"scrobbles":[{client_id (UUID), artist, title, album?, album_artist?, duration_ms?, played_at (RFC 3339, start), played_ms?, apple_id?}]}`, 1–50 items | `data: {"results":[{client_id, status: accepted\|duplicate}]}`. Re-sending a `client_id` is safe. |
| `POST /v3/music/now-playing` | `{artist, title, album?, album_artist?, duration_ms?, started_at?}` | 204; also sent once to Last.fm `track.updateNowPlaying` |
| `DELETE /v3/music/now-playing` | none | 204 (pause/stop) |
| `GET /v3/music/token-check` | none | `data: {"ok": true}`; checks the URL and token without writing (the app's "Test connection") |

### iPhone library sync

The iOS shortcut (`~/code/dta32-site-backend-IPHONE_SHORTCUT.md`) uses `Authorization: Bearer $LIBRARY_SYNC_TOKEN`. `WRITE_TOKEN` is not accepted here; this token is accepted only here and on the Android ListenBrainz routes below.

| Endpoint | Body | Result |
|---|---|---|
| `POST /v3/music/library-sync` | `{"device":"iphone","items":[{title, artist, album?, album_artist?, duration_s, play_count, last_played (ISO 8601 with offset)}]}`, up to 500 items. Numbers may be strings. | `data: {"totals":{accepted, duplicate, covered, invalid, extra_plays_dropped}, "results":[{index, status, error?}]}` |

Rules (PLAN §7b):
- Only a `last_played` newer than the stored state is a new play.
- A play is `covered` when another source already has that track within ±(duration + 2 min).
- A play-count jump of more than 1 still yields one listen.
- A late Mac scrobble supersedes the phone's copy.

### Android (Pano Scrobbler, ListenBrainz-compatible)

Apple Music on Android can't scrobble by itself, so the [Pano Scrobbler](https://github.com/kawaiiDango/pano-scrobbler) app reads what's playing and sends it here as a **custom ListenBrainz server**. In Pano, add a ListenBrainz-compatible account with API URL `https://api.dta32.my.id/v3/music/listenbrainz/` (keep the trailing slash) and `LIBRARY_SYNC_TOKEN` as the token (the same one the iPhone shortcut uses). Turn off Pano's own Last.fm account, because the forwarder already sends these plays to Last.fm.

Pano appends `1/...` to that URL. These routes answer in ListenBrainz's shapes, not the `{data, message}` envelope. The token comes as `Authorization: Token <LIBRARY_SYNC_TOKEN>` (`Bearer` works too).

| Endpoint | Body | Result |
|---|---|---|
| `GET /v3/music/listenbrainz/1/validate-token` | token in the header or `?token=` | `{"code":200,"message":"Token valid.","valid":true,"user_name":"dta32"}`; a wrong token is still 200 with `valid: false` |
| `POST /v3/music/listenbrainz/1/submit-listens` | `{"listen_type":"single"\|"import"\|"playing_now","payload":[{"listened_at", "track_metadata":{artist_name, track_name, release_name?, additional_info:{duration_ms? or duration?, release_artist_name?}}}]}`; `import` takes up to 1000 | `{"status":"ok"}`; errors are `{"code", "error"}` |

`playing_now` goes to the same now-playing as the Mac app. `single`/`import` are stored as `apple_music` listens and queued for Last.fm. Each listen gets a `client_id` derived from artist, title and `listened_at`, so a retried submission is a duplicate rather than a second play.

### Last.fm forwarding

Each accepted scrobble gets a `music_lastfm_outbox` row. The forwarder sends pending rows in batches of 50, every 30 s and right after a write.
- Temporary errors (11, 16, 29, 5xx, network) back off from 30 s up to 30 min.
- Error 9 (revoked session) pauses forwarding with `needs_reauth` and keeps the rows pending.
- Other errors mark the row `failed`.
- Plays older than 13 days are marked `too_old`, because Last.fm rejects anything past 14 days.

Without `LASTFM_API_KEY`, `LASTFM_API_SECRET` and `LASTFM_SESSION_KEY` the forwarder is disabled and rows simply wait.

Getting a session key (once):
1. Use a Last.fm API account at https://www.last.fm/api/account/create. Either reuse Apple Music Presence's key/secret or create a separate one.
2. Put `LASTFM_API_KEY` and `LASTFM_API_SECRET` in `.env`, then run `go run ./cmd/dta32-site-backend lastfm-auth`. Open the printed URL and click Allow. The command prints `LASTFM_SESSION_KEY=…`, which never expires.

### Importing listening history

Every import can be re-run safely: rows already present are skipped. `--dry-run` parses and reports without touching the database.

```sh
go run ./cmd/dta32-site-backend import spotify "~/Downloads/Spotify Extended Streaming History" --dry-run
go run ./cmd/dta32-site-backend import spotify "~/Downloads/Spotify Extended Streaming History"
go run ./cmd/dta32-site-backend import lastfm ~/Downloads/recenttracks-<user>-<ts>.json
go run ./cmd/dta32-site-backend dedupe --dry-run    # review the report first
go run ./cmd/dta32-site-backend dedupe
```

- **Spotify:** request "Extended streaming history" from Spotify's privacy page. Only `Streaming_History_Audio_*.json` is read. Incognito plays are imported as private and hidden from public reads.
- **Last.fm:** a JSON array of `user.getrecenttracks` pages (the `recenttracks-<user>-<ts>.json` export format).
- **Dedupe** links the same play across sources by title, overlapping artists and start time (±120 s, then ±600 s, then title-only ±30 s). The survivor is chosen by Apple Music > iPhone library > Spotify > Last.fm. Nothing is deleted: `dedupe --reset` clears every mark.
- After each import, `refresh-names` sets display names to the spelling of the most recent play.

### Pinned tracks

Shown on the site next to top tracks; managed with SQL:

```sql
INSERT INTO music_pinned_tracks (artist, title, sort_order) VALUES ('Hindia', 'Membasuh', 1);
UPDATE music_pinned_tracks SET active = false WHERE id = 1;   -- unpin
```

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

Existing rows are matched by natural key and never overwritten: articles by slug, categories by name, contacts by platform + username + link, quotes by content, messages by email + content + time. Message times come from the Mongo ObjectId (Mongo stored no date). The `song` collection is not imported; pins live in `music_pinned_tracks`.

## Health

`GET /healthz`: 503 `db down` when Postgres is unreachable; otherwise `data: {status: "ok", lastfm: {state, last_error?, outbox}}`, where `state` is the forwarder's `ok`, `backoff`, `needs_reauth` or `disabled` and `outbox` counts rows per state.

## Tests

```sh
go vet ./... && go test ./...
```

No database or network needed: music keys, dedupe, periods, library-sync parsing, the Last.fm client and forwarder (fake server), message validation, the rate limiter, the Mongo export reader, and the router (auth, CORS, validation, routing).

## Deployment

Production runs on the `dta32-kube` cluster at `https://api.dta32.my.id`, built by Woodpecker and rolled out by Flux image automation. See `~/code/dta32-site-backend-DEPLOY.md` for the manifests and the first-deploy runbook.

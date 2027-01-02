# dta32-site-backend — agent notes

The API for dta32.my.id and mraditya.my.id at `api.dta32.my.id`, every route under `/v3`, split by domain: blog, contacts, quotes, messages, books, movies, vinyls, photos (plus `/healthz`). The first four came from dta32-site's Next.js `/api/v2` + Mongo Atlas.

**Music is not here any more.** This repo began as music-diary and served `/v3/music` until it was split into `~/code/dta32-site-backend-music` (Envoy routes `/music` there; `/v3/music` is gone and 404s here). Don't add music code back: this app now runs with `RollingUpdate` and may have 2 pods during a rollout, which the music forwarder and in-memory now playing can't tolerate. Any new domain that needs a background worker or a single writer should get the same treatment.

Read `~/code/dta32-site-backend-PLAN.md` first (kept outside the repo). Its decision table (D1–D27) is locked; §12 covers the move from dta32-site. Deployment: `~/code/dta32-site-backend-DEPLOY.md`. README.md is the human doc.

## Structure

- Flow is **router → handler → service → repository**, one file per domain in each layer (`blog`, `contact`, `quote`, `message`, `book`, `movie`, `vinyl`, `photo`, `health`), following bandung-coffeeshop-be. A new domain gets `model/<d>.go`, `repository/<d>.go` (`<D>Repository`), `service/<d>.go` (`<D>Service`), `handler/<d>.go` (`<D>Handler`), routes in `cmd/dta32-site-backend/router.go` and wiring in its `newHandlers`.
- Handlers never touch repositories; services never touch gin. Handlers map service errors with `fail()`: `*service.InputError` → 400, `service.ErrNotFound` → 404, anything else → 500.
- `cmd/dta32-site-backend`: `main.go` is only the subcommand switch, `router.go` holds `Router` + `runServe`, `cmd.go` the other subcommands. CLI subcommands may call repositories/services directly.
- Calls to external services go in `client/`: a fetch function plus a pure parse function, tested on saved answers in `client/testdata`. `service/sync.go` ties them to the repositories. `repository` must never import `service` (cycle).
- Types shared by layers live in `model/`. Request/response shapes that only one service uses may stay in that service.

## Gotchas: all domains

- **Response shape (D22).** Every body, `/healthz` included, is `{"data": …, "message": …}` via `helper.Respond`/`RespondMessage`/`Error`. Never add a `status` field; use HTTP status codes.
- **Migrations.** `002_site.sql` and `003_social.sql` are here; `001_music.sql` moved to dta32-site-backend-music. Prod's `schema_migrations` still lists `001_music.sql`, which the runner ignores. Next number is `004_*`, and it must not collide with a music migration name, in case both apps share a local database.
- Prod's database is `dta32_site`; music has its own `dta32_music`. The `music_*` tables left in `dta32_site` after the split are dropped by hand once the music service is verified (cutover runbook). Radit's local DB `music_diary` holds both apps' tables.

## Gotchas: blog, contacts, quotes, messages

- **They keep v2's request params and `data`** (D25) so the frontends only change URLs and status handling. Exception: `GET /v3/blog` is `{total, items}`, where v2 had the bare array. Check a change against the v2 route's behaviour (PLAN §12.2) before altering a field.
- **Casting ids to text breaks ORDER BY id.** Postgres resolves `ORDER BY id` to the output column, so `SELECT id::text … ORDER BY id` sorts as text (1, 10, 11, 2). Qualify it (`ORDER BY c.id`).
- **`messages` holds personal data** (names, emails). Mongo exports go in the gitignored `mongo-export/` or the scratchpad, never into the repo; never print message rows into docs.
- **Message rate limit** (`helper.RateLimiter`, used by `MessageService`) is in memory (3 per IP per hour) keyed on `CF-Connecting-IP`; only valid messages count; it resets on restart.

## Gotchas: sync

- **It is a CronJob (`sync all`), not a goroutine in `serve`**, because `serve` may run 2 pods during a rollout. `serve` never calls another platform. `sync` never migrates.
- **Sync never writes `active`**, and never the slug, category or date of an existing article.
- **An empty answer is a failure when rows exist** (`checkEmpty`). Books and vinyls missing from a complete list get `removed_at` (never a DELETE; `active` stays Radit's switch); everything else is only ever added or updated.
- **Goodreads:** shelf RSS is gone (October 2026) and shelf pages need a login, so it reads the embed widget. It caches by `widget_id` and then ignores `shelf`, so send a new id each time and check the shelf in the header. The user id must be the bare number.
- **Letterboxd:** only the RSS feed and film pages answer; every profile page is behind a Cloudflare challenge. Adding a review changes an entry's guid from `letterboxd-watch-N` to `letterboxd-review-N`, so `external_id` is just N.
- **X:** without a login, UserTweets returns only highlights, an empty list for this account. Never print or commit the cookies. Never commit anything from an X archive.
- **Tweets have `slug` NULL** (a CHECK ties it to `source = 'twitter'`) so clients can't link them by slug. `GET /v3/blog` without `?source=` returns only the 3 latest.

## Conventions

- Radit runs infra (kubectl/flux/cluster DB) himself: write runbooks, don't execute them. Read-only kubectl is fine.
- `secret.yaml` stays untracked but is NOT gitignored (cross-repo convention).
- Keep local verification light: `go vet ./... && go test ./...`; imports against the local Postgres only when asked.
- Plan and deploy runbook docs live in `~/code/dta32-site-backend-*.md`, not in the repo.

# dta32-site-backend — agent notes

Formerly music-diary. The API for dta32.my.id and mraditya.my.id at `api.dta32.my.id`, every route under `/v3`, split by domain: music, blog, contacts, quotes, messages (plus `/healthz`). Blog, contacts, quotes and messages came from dta32-site's Next.js `/api/v2` + Mongo Atlas.

Read `~/code/dta32-site-backend-PLAN.md` first (kept outside the repo). Its decision table (D1–D27) is locked; §12 covers the move from dta32-site. Deployment: `~/code/dta32-site-backend-DEPLOY.md`. README.md is the human doc.

## Structure

- Flow is **router → handler → service → repository**, one file per domain in each layer (`music`, `blog`, `contact`, `quote`, `message`, `health`), following bandung-coffeeshop-be. A new domain gets `model/<d>.go`, `repository/<d>.go` (`<D>Repository`), `service/<d>.go` (`<D>Service`), `handler/<d>.go` (`<D>Handler`), routes in `cmd/dta32-site-backend/router.go` and wiring in its `newHandlers`.
- Handlers never touch repositories; services never touch gin. Handlers map service errors with `fail()`: `*service.InputError` → 400, `service.ErrNotFound` → 404, anything else → 500.
- `cmd/dta32-site-backend`: `main.go` is only the subcommand switch, `router.go` holds `Router` + `runServe`, `cmd.go` the other subcommands. CLI subcommands may call repositories/services directly.
- Calls to external services live in `client/` (iTunes, Last.fm). Music key normalisation (`helper.ArtistKey/TitleKey/AlbumKey`) is in `helper/` because repository, importer, client and service all need it; `repository` must never import `service` (cycle).
- Types shared by layers live in `model/` (e.g. `model.LiveScrobble`, `model.LibraryItem`, `model.OutboxItem`, `model.DedupeRow`). Request/response shapes that only one service uses may stay in that service (`service.NowPlayingRequest`, `service.TopResult`).

## Gotchas: all domains

- **Response shape (D22).** Every body, `/healthz` included, is `{"data": …, "message": …}` via `helper.Respond`/`RespondMessage`/`Error`. Never add a `status` field; use HTTP status codes.
- **Migrations.** `migrations/001_music.sql` + `002_site.sql` build a fresh DB; `scripts/local-rename-to-v3.sql` converted Radit's pre-rename local DB. A new migration must keep fresh and renamed DBs identical (compare `pg_dump --schema-only`).
- Radit's local DB is still named `music_diary` (holds the real imported data); prod's will be `dta32_site`.

## Gotchas: music

- **Tables are `music_*`.**
- **Time semantics differ per source.** `music_listens.played_at` is always the START of play. Spotify's `ts` is the END, so the importer subtracts `ms_played`. Last.fm `date.uts` is already the start.
- **Spotify's export has garbage rows**: exact duplicate entries (dropped by the unique key) and a few negative `ms_played` values (kept with `played_ms = NULL`, `played_at = ts`).
- **The Last.fm export repeats the "now playing" track at the top of every page** (`@attr.nowplaying`); skip it. `track` can be a single object instead of an array.
- **Last.fm image `2a96cbd8b46e442fc41c2b86b821562f` is the blank placeholder.** Never store it as artwork.
- **Keys vs names.** Everything joins and groups on `key` columns (`helper.ArtistKey/TitleKey/AlbumKey`). Display names are recomputed from `music_listens.raw` by `repository.RefreshNames` (latest play's spelling). If you change a raw JSON shape, update the `rawArtist/rawTitle/rawAlbum` CASE expressions in `repository/music_import.go`.
- **Changing normalisation rules** changes keys. Existing rows keep their old keys until a re-key job exists; for now, re-create the DB and re-import (imports are idempotent and take seconds).
- **Dedupe never deletes**: it sets `duplicate_of`. Every stats query must filter `duplicate_of IS NULL AND NOT private`.
- **Imports write no `music_lastfm_outbox` rows.** Only live scrobbles and library-sync plays are forwarded. Never point a local test server at Radit's real Last.fm session; leave the LASTFM_* vars empty locally (the forwarder disables itself). Delete test listens before a `pg_dump`: a pending outbox row would be forwarded in prod.
- The forwarder sends the client's original spellings from `music_listens.raw` (`artist`, `title`, `album`, `album_artist`, `duration_ms`), not the catalogue names.
- **Two write tokens.** `WRITE_TOKEN` is for Apple Music Presence (`/v3/music/scrobbles`, `/v3/music/now-playing`, `/v3/music/token-check`); `LIBRARY_SYNC_TOKEN` is for the phones: `/v3/music/library-sync` (iPhone shortcut) and the ListenBrainz-compatible `/v3/music/listenbrainz/1/*` (Pano Scrobbler on Android, sent as `Token <t>`). Both store it in plain text on a phone. Keep the two tokens separate.
- **`/v3/music/listenbrainz/1/*` is the one exception to D22.** Those routes mimic ListenBrainz (`{"status":"ok"}`, errors `{"code","error"}`) because Pano parses them; keep their `ListenBrainz*` handlers (in `handler/music.go`) off the `helper.Respond` helpers. Their listens are stored as `apple_music` (it is Apple Music, so the Mac/iPhone overlap rules apply) with `model.ListenClientID` so retries stay idempotent.
- **`ios_library` plays have no listened time** (`played_ms` NULL) and an estimated start (`last_played − duration`). Live Mac scrobbles supersede them; see PLAN §7b.
- **Read endpoints never call iTunes inline.** `MusicService` calls `Enricher.Want(trackID)` and returns `artwork_url: null`.
- Artist credits are whole strings (`MALIQ & D'Essentials & Perunggu` is its own artist key). Splitting into individual artists is only used for dedupe matching, not for stats yet.

## Gotchas: blog, contacts, quotes, messages

- **They keep v2's request params and `data`** (D25) so the frontends only change URLs and status handling. Check a change against the v2 route's behaviour (PLAN §12.2) before altering a field.
- **Casting ids to text breaks ORDER BY id.** Postgres resolves `ORDER BY id` to the output column, so `SELECT id::text … ORDER BY id` sorts as text (1, 10, 11, 2). Qualify it (`ORDER BY c.id`).
- **`messages` holds personal data** (names, emails). Mongo exports go in the gitignored `mongo-export/` or the scratchpad, never into the repo; never print message rows into docs.
- **Message rate limit** (`helper.RateLimiter`, used by `MessageService`) is in memory (3 per IP per hour) keyed on `CF-Connecting-IP`; only valid messages count; it resets on restart.

## Conventions

- Radit runs infra (kubectl/flux/cluster DB) himself: write runbooks, don't execute them. Read-only kubectl is fine.
- `secret.yaml` stays untracked but is NOT gitignored (cross-repo convention).
- Keep local verification light: `go vet ./... && go test ./...`; imports against the local Postgres only when asked.
- Plan, deploy runbook and iPhone shortcut docs live in `~/code/dta32-site-backend-*.md`, not in the repo.

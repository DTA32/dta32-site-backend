// dta32-site-backend: the API for dta32.my.id and mraditya.my.id at api.dta32.my.id (music, blog,
// contacts, quotes, messages). See README.md.
//
// main.go dispatches subcommands; router.go holds the HTTP router and `serve`; cmd.go the rest.
package main

import (
	"context"
	"fmt"
	"os"
	_ "time/tzdata" // TZ=Asia/Jakarta works in a distroless image

	"github.com/jackc/pgx/v5/pgxpool"
)

const usage = `usage:
  dta32-site-backend serve                               HTTP API + iTunes enricher + Last.fm forwarder
  dta32-site-backend lastfm-auth                         one-time: get a Last.fm session key for the server
  dta32-site-backend enrich [--limit N]                  look up artwork/links/durations now (default 50)
  dta32-site-backend migrate
  dta32-site-backend import spotify <dir>  [--dry-run]   Spotify Extended Streaming History folder
  dta32-site-backend import lastfm  <file> [--dry-run]   Last.fm recenttracks JSON export
  dta32-site-backend import site    <dir>  [--dry-run]   mongoexport of dta32-site's collections
  dta32-site-backend dedupe [--dry-run] [--reset]        link the same play across sources
  dta32-site-backend refresh-names                       display names = spelling of the latest play
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx := context.Background()
	var err error
	switch os.Args[1] {
	case "serve":
		err = runServe(ctx)
	case "lastfm-auth":
		err = runLastFMAuth(ctx)
	case "enrich":
		err = runEnrich(ctx, os.Args[2:])
	case "migrate":
		err = runMigrate(ctx)
	case "import":
		err = runImport(ctx, os.Args[2:])
	case "dedupe":
		err = runDedupe(ctx, os.Args[2:])
	case "refresh-names":
		err = withDB(ctx, func(db *pgxpool.Pool) error { return refreshNames(ctx, db) })
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

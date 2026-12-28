// dta32-site-backend: the API for dta32.my.id and mraditya.my.id at api.dta32.my.id (blog,
// contacts, quotes, messages). Music lives in dta32-site-backend-music. See README.md.
//
// main.go dispatches subcommands; router.go holds the HTTP router and `serve`; cmd.go the rest.
package main

import (
	"context"
	"fmt"
	"os"
)

const usage = `usage:
  dta32-site-backend serve                            HTTP API
  dta32-site-backend migrate
  dta32-site-backend import site <dir> [--dry-run]    mongoexport of dta32-site's collections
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
	case "migrate":
		err = runMigrate(ctx)
	case "import":
		err = runImport(ctx, os.Args[2:])
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

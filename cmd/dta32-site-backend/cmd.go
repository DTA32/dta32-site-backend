package main

// Subcommands other than serve (see router.go): migrations and the Mongo site import.

import (
	"context"
	"flag"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/config"
	"github.com/dta32/dta32-site-backend/importer"
	"github.com/dta32/dta32-site-backend/migrations"
	"github.com/dta32/dta32-site-backend/repository"
)

func withDB(ctx context.Context, fn func(*pgxpool.Pool) error) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := repository.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	return fn(db)
}

func runMigrate(ctx context.Context) error {
	return withDB(ctx, func(db *pgxpool.Pool) error {
		applied, err := migrations.Up(ctx, db)
		for _, n := range applied {
			fmt.Println("applied", n)
		}
		if err == nil && len(applied) == 0 {
			fmt.Println("up to date")
		}
		return err
	})
}

func runImport(ctx context.Context, args []string) error {
	if len(args) < 2 || args[0] != "site" {
		return fmt.Errorf("usage: import site <dir> [--dry-run]\n%s", usage)
	}
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "parse and report, write nothing")
	if err := fs.Parse(args[2:]); err != nil {
		return err
	}
	return importSite(ctx, args[1], *dry)
}

// importSite loads a mongoexport of dta32-site's Mongo collections (~/code/dta32-site-backend-PLAN.md §12.4). Re-runnable.
func importSite(ctx context.Context, dir string, dry bool) error {
	d, err := importer.ReadSite(dir)
	if err != nil {
		return err
	}
	if dry {
		fmt.Printf("DRY RUN site %s\n%s", dir, d)
		return nil
	}
	return withDB(ctx, func(db *pgxpool.Pool) error {
		if _, err := migrations.Up(ctx, db); err != nil {
			return err
		}
		n, err := repository.ImportSite(ctx, db, d)
		if err != nil {
			return err
		}
		for _, t := range []string{"blog_articles", "blog_categories", "contacts", "quotes", "messages"} {
			fmt.Printf("%-16s inserted %3d  already there %3d\n", t, n[t][0], n[t][1])
		}
		return nil
	})
}

package main

// Subcommands other than serve (see router.go): migrations, the platform sync and the imports.

import (
	"context"
	"flag"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/client"
	"github.com/dta32/dta32-site-backend/config"
	"github.com/dta32/dta32-site-backend/importer"
	"github.com/dta32/dta32-site-backend/migrations"
	"github.com/dta32/dta32-site-backend/model"
	"github.com/dta32/dta32-site-backend/repository"
	"github.com/dta32/dta32-site-backend/service"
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

// withSync runs fn with a SyncService. Unlike the site import it doesn't migrate: in production
// that is serve's job, and the sync may run before a rollout has finished.
func withSync(ctx context.Context, fn func(*service.SyncService) error) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	return withDB(ctx, func(db *pgxpool.Pool) error {
		var r2 *client.R2
		if cfg.R2AccountID != "" && cfg.R2AccessKeyID != "" && cfg.R2SecretAccessKey != "" {
			r2 = &client.R2{
				Endpoint: "https://" + cfg.R2AccountID + ".r2.cloudflarestorage.com", Bucket: cfg.R2Bucket,
				AccessKey: cfg.R2AccessKeyID, SecretKey: cfg.R2SecretAccessKey,
			}
		} else {
			slog.Warn("R2 credentials not set: new rows are saved without images")
		}
		return fn(service.NewSyncService(
			repository.NewBlogRepository(db), repository.NewBookRepository(db), repository.NewMovieRepository(db),
			repository.NewVinylRepository(db), service.NewImageStore(r2, cfg.R2PublicURL),
			service.SyncCredentials{
				DiscogsToken: cfg.DiscogsToken, TwitterAuthToken: cfg.TwitterAuthToken, TwitterCSRFToken: cfg.TwitterCSRFToken,
			}))
	})
}

func runSync(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: sync all|<source>\n%s", usage)
	}
	return withSync(ctx, func(s *service.SyncService) error { return s.Run(ctx, args[0]) })
}

func runImport(ctx context.Context, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: import site|letterboxd|tweets <path> [--dry-run]\n%s", usage)
	}
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "parse and report, write nothing")
	if err := fs.Parse(args[2:]); err != nil {
		return err
	}
	switch args[0] {
	case "site":
		return importSite(ctx, args[1], *dry)
	case "letterboxd":
		return importLetterboxd(ctx, args[1], *dry)
	case "tweets":
		return importTweets(ctx, args[1], *dry)
	}
	return fmt.Errorf("unknown import %q\n%s", args[0], usage)
}

// importLetterboxd seeds the films that are only marked as watched, from an unzipped Letterboxd
// export. It opens each new film's page for its poster, about one a second. Re-runnable.
func importLetterboxd(ctx context.Context, dir string, dry bool) error {
	films, err := importer.ReadLetterboxd(dir)
	if err != nil {
		return err
	}
	if dry {
		fmt.Printf("DRY RUN letterboxd %s: %d watched films\n", dir, len(films))
		return nil
	}
	return withSync(ctx, func(s *service.SyncService) error {
		added, failed := 0, 0
		for _, f := range films {
			ok, err := s.SeedMovie(ctx, f.Title, f.Year, f.Link, f.Rating)
			if err != nil {
				fmt.Printf("%s: %v\n", f.Title, err)
				failed++
			} else if ok {
				added++
			}
		}
		fmt.Printf("films: added %d  already there %d  failed %d\n", added, len(films)-added-failed, failed)
		if failed > 0 {
			return fmt.Errorf("%d films failed; run the import again to retry them", failed)
		}
		return nil
	})
}

// importTweets loads older tweets from an X archive's data/tweets.js. Re-runnable.
func importTweets(ctx context.Context, path string, dry bool) error {
	archived, err := importer.ReadTweets(path)
	if err != nil {
		return err
	}
	var tweets []model.SyncedArticle
	for _, t := range archived {
		if a, ok := client.TweetArticle(service.TwitterUser, t.ID, t.Text, t.Date); ok {
			tweets = append(tweets, a)
		}
	}
	fmt.Printf("tweets: %d with text, without replies and retweets\n", len(tweets))
	if dry {
		return nil
	}
	return withSync(ctx, func(s *service.SyncService) error {
		added, err := s.ImportTweets(ctx, tweets)
		if err == nil {
			fmt.Printf("tweets: added %d  already there %d\n", added, len(tweets)-added)
		}
		return err
	})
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

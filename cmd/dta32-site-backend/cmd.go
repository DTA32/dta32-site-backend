package main

// Subcommands other than serve (see router.go): migrations, imports, dedupe, enrichment and the
// one-time Last.fm auth.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"math/rand"
	"os"
	"os/signal"
	"sort"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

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

func refreshNames(ctx context.Context, db *pgxpool.Pool) error {
	n, err := repository.RefreshNames(ctx, db)
	if err != nil {
		return err
	}
	fmt.Printf("display names updated: artists %d, tracks %d, albums %d\n", n["artists"], n["tracks"], n["albums"])
	return nil
}

func runImport(ctx context.Context, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("import needs a source and a path\n%s", usage)
	}
	kind, path := args[0], args[1]
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "parse and report, write nothing")
	if err := fs.Parse(args[2:]); err != nil {
		return err
	}
	if kind == "site" {
		return importSite(ctx, path, *dry)
	}

	read := func(emit func(model.Listen) error, seed func(model.ArtworkSeed)) (importer.Stats, error) {
		switch kind {
		case "spotify":
			files, err := importer.SpotifyFiles(path)
			if err != nil {
				return importer.Stats{}, err
			}
			return importer.ReadSpotify(files, emit)
		case "lastfm":
			return importer.ReadLastFM(path, emit, seed)
		default:
			return importer.Stats{}, fmt.Errorf("unknown source %q (spotify|lastfm|site)", kind)
		}
	}

	if *dry {
		st, err := read(func(model.Listen) error { return nil }, nil)
		if err != nil {
			return err
		}
		fmt.Printf("DRY RUN %s %s\n%s", kind, path, st)
		return nil
	}

	return withDB(ctx, func(db *pgxpool.Pool) error {
		im := repository.NewImporter(db)
		start := time.Now()
		st, err := read(func(l model.Listen) error { return im.Add(ctx, l) }, im.Seed)
		if err != nil {
			return err
		}
		if err := im.Close(ctx); err != nil {
			return err
		}
		fmt.Printf("%s%d read, %d inserted, %d already present (%s)\n",
			st, im.Seen, im.Inserted, im.Seen-im.Inserted, time.Since(start).Round(time.Millisecond))
		if kind == "spotify" {
			n, err := repository.SpotifyDurations(ctx, db)
			if err != nil {
				return err
			}
			fmt.Printf("track durations from Spotify 'trackdone' plays: %d\n", n)
		}
		return refreshNames(ctx, db)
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

func runDedupe(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("dedupe", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "report, write nothing")
	reset := fs.Bool("reset", false, "clear all duplicate_of first (with --dry-run: report as if cleared)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return withDB(ctx, func(db *pgxpool.Pool) error {
		if *reset && !*dry {
			n, err := repository.ResetDedupe(ctx, db)
			if err != nil {
				return err
			}
			fmt.Printf("reset: cleared %d duplicate marks\n", n)
		}
		rows, err := repository.DedupeCandidates(ctx, db)
		if err != nil {
			return err
		}
		if *reset && *dry {
			fmt.Println("note: --reset with --dry-run reports only on rows not yet marked")
		}
		res := service.Dedupe(rows, service.DefaultPasses)
		report(rows, res)
		if *dry {
			fmt.Println("DRY RUN: nothing written")
			return nil
		}
		n, err := repository.ApplyDedupe(ctx, db, res.Marks)
		if err != nil {
			return err
		}
		fmt.Printf("marked %d listens as duplicates\n", n)
		return nil
	})
}

func report(rows []model.DedupeRow, res service.DedupeResult) {
	fmt.Printf("candidates: %d listens, %d pairs, %d to mark as duplicate\n", len(rows), len(res.Pairs), len(res.Marks))

	perPass := map[int]int{}
	hist := map[int]int{}
	matched := map[int64]bool{}
	for _, p := range res.Pairs {
		perPass[p.Pass]++
		b := int(p.Delta/(30*time.Second)) * 30
		hist[b]++
		matched[p.A], matched[p.B] = true, true
	}
	for i, pass := range service.DefaultPasses {
		fmt.Printf("  pass %-28s %6d\n", pass.Name, perPass[i])
	}
	fmt.Println("Δ start (s)   pairs")
	var buckets []int
	for b := range hist {
		buckets = append(buckets, b)
	}
	sort.Ints(buckets)
	for _, b := range buckets {
		fmt.Printf("  %4d-%-4d   %6d\n", b, b+29, hist[b])
	}

	// Unmatched per source per month, only for months where more than one source has plays.
	type cell struct{ total, unmatched int }
	months := map[string]map[model.Source]*cell{}
	for _, r := range rows {
		m := r.PlayedAt.UTC().Format("2006-01")
		if months[m] == nil {
			months[m] = map[model.Source]*cell{}
		}
		c := months[m][r.Source]
		if c == nil {
			c = &cell{}
			months[m][r.Source] = c
		}
		c.total++
		if !matched[r.ID] {
			c.unmatched++
		}
	}
	var keys []string
	for m, srcs := range months {
		if len(srcs) > 1 {
			keys = append(keys, m)
		}
	}
	sort.Strings(keys)
	sources := []model.Source{model.SourceSpotify, model.SourceLastFM, model.SourceAppleMusic}
	fmt.Println("overlap months: unmatched/total per source")
	fmt.Printf("  %-7s  %-15s  %-15s  %-15s\n", "month", "spotify", "lastfm", "apple_music")
	for _, m := range keys {
		fmt.Printf("  %-7s", m)
		for _, s := range sources {
			if c := months[m][s]; c != nil {
				fmt.Printf("  %-15s", fmt.Sprintf("%d/%d", c.unmatched, c.total))
			} else {
				fmt.Printf("  %-15s", "-")
			}
		}
		fmt.Println()
	}

	// Random unmatched samples inside overlap months, to eyeball missed matches.
	overlap := map[string]bool{}
	for _, m := range keys {
		overlap[m] = true
	}
	var pool []model.DedupeRow
	for _, r := range rows {
		if !matched[r.ID] && overlap[r.PlayedAt.UTC().Format("2006-01")] {
			pool = append(pool, r)
		}
	}
	rng := rand.New(rand.NewSource(1))
	rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	fmt.Println("unmatched samples in overlap months:")
	for _, r := range pool[:min(20, len(pool))] {
		fmt.Printf("  %-11s %s  %s — %s\n", r.Source, r.PlayedAt.UTC().Format(time.DateTime), r.Artist, r.TitleKey)
	}
}

func runEnrich(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("enrich", flag.ContinueOnError)
	limit := fs.Int("limit", 50, "number of tracks to look up")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return withDB(ctx, func(db *pgxpool.Pool) error {
		ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
		slog.SetLogLoggerLevel(slog.LevelDebug)
		e := service.NewEnricher(repository.NewMusicEnrichRepository(db), client.NewITunes())
		n, err := e.Run(ctx, *limit)
		fmt.Printf("looked up %d tracks\n", n)
		return err
	})
}

// runLastFMAuth runs Last.fm desktop auth once and prints the session key for LASTFM_SESSION_KEY.
// Needs LASTFM_API_KEY and LASTFM_API_SECRET; no database.
func runLastFMAuth(ctx context.Context) error {
	_ = godotenv.Load()
	key, secret := os.Getenv("LASTFM_API_KEY"), os.Getenv("LASTFM_API_SECRET")
	if key == "" || secret == "" {
		return errors.New("set LASTFM_API_KEY and LASTFM_API_SECRET first (env or .env)")
	}
	lf := client.NewLastFM(key, secret, "")
	token, err := lf.GetToken(ctx)
	if err != nil {
		return err
	}
	fmt.Println("1. Open this URL, sign in as the Last.fm account to scrobble to, and click Allow:")
	fmt.Println("   " + lf.AuthURL(token))
	fmt.Println("2. Waiting for approval (up to 5 minutes)...")
	deadline := time.Now().Add(5 * time.Minute)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(3 * time.Second):
		}
		user, sk, err := lf.SessionFromToken(ctx, token)
		if lfe := client.AsLastFMError(err); lfe != nil && lfe.Code == 14 {
			continue // not approved yet
		}
		if err != nil {
			return err
		}
		fmt.Printf("\nApproved for Last.fm user %q. Put this in the server's secret (it does not expire):\n\nLASTFM_SESSION_KEY=%s\n", user, sk)
		return nil
	}
	return errors.New("timed out waiting for approval; run lastfm-auth again")
}

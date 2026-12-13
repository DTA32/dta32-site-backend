package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dta32/dta32-site-backend/client"
	"github.com/dta32/dta32-site-backend/config"
	"github.com/dta32/dta32-site-backend/handler"
	"github.com/dta32/dta32-site-backend/helper"
	"github.com/dta32/dta32-site-backend/middleware"
	"github.com/dta32/dta32-site-backend/migrations"
	"github.com/dta32/dta32-site-backend/repository"
	"github.com/dta32/dta32-site-backend/service"
)

// Handlers is everything the router serves, one handler per domain.
type Handlers struct {
	Health  *handler.HealthHandler
	Music   *handler.MusicHandler
	Blog    *handler.BlogHandler
	Contact *handler.ContactHandler
	Quote   *handler.QuoteHandler
	Message *handler.MessageHandler
}

// RouterConfig is what the router needs besides the handlers.
type RouterConfig struct {
	WriteToken     string   // Apple Music Presence
	SyncToken      string   // phones: iPhone library sync and Android ListenBrainz (LIBRARY_SYNC_TOKEN)
	MessageOrigins []string // browser origins allowed to POST /v3/messages; empty = defaults
}

// Router maps every route: router → handler → service → repository, per domain.
func Router(h Handlers, cfg RouterConfig) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), middleware.RequestLog(), middleware.CORS(cfg.MessageOrigins))
	r.NoRoute(func(c *gin.Context) { helper.Error(c, http.StatusNotFound, "Not found") })

	r.GET("/healthz", h.Health.Health)
	v3 := r.Group("/v3")

	// Music
	music := v3.Group("/music")
	music.GET("/now-playing", h.Music.NowPlaying)
	music.GET("/recent", h.Music.Recent)
	music.GET("/top/:kind", h.Music.Top)
	music.GET("/stats/overview", h.Music.Overview)
	music.GET("/stats/rewind", h.Music.Rewind)

	write := music.Group("", middleware.RequireToken(cfg.WriteToken, "WRITE_TOKEN"))
	write.POST("/scrobbles", h.Music.PostScrobbles)
	write.POST("/now-playing", h.Music.PostNowPlaying)
	write.DELETE("/now-playing", h.Music.DeleteNowPlaying)
	write.GET("/token-check", h.Music.TokenCheck)

	music.POST("/library-sync", middleware.RequireToken(cfg.SyncToken, "LIBRARY_SYNC_TOKEN"), h.Music.LibrarySync)

	// ListenBrainz-compatible subset for Pano Scrobbler on Android (LIBRARY_SYNC_TOKEN). Pano's API URL is
	// https://api.dta32.my.id/v3/music/listenbrainz/ and it appends 1/...; answers use ListenBrainz's shapes.
	lb := music.Group("/listenbrainz/1")
	lb.GET("/validate-token", h.Music.ListenBrainzValidateToken)
	lb.POST("/submit-listens", middleware.RequireListenBrainzToken(cfg.SyncToken, "LIBRARY_SYNC_TOKEN"), h.Music.ListenBrainzSubmit)

	// Blog, contacts, quotes and messages: migrated from dta32-site's /api/v2
	v3.GET("/blog", h.Blog.List)
	v3.GET("/blog/categories", h.Blog.Categories)
	v3.GET("/blog/categories/:slug", h.Blog.Category)
	v3.GET("/blog/:slug", h.Blog.Article)
	v3.GET("/contacts", h.Contact.List)
	v3.GET("/quotes", h.Quote.List)
	v3.POST("/messages", h.Message.Send)
	return r
}

func newHandlers(db *pgxpool.Pool, music *service.MusicService, forwarder *service.Forwarder, limiter *helper.RateLimiter, syncToken string) Handlers {
	return Handlers{
		Health:  handler.NewHealthHandler(service.NewHealthService(db, repository.NewMusicOutboxRepository(db), forwarder)),
		Music:   handler.NewMusicHandler(music, syncToken),
		Blog:    handler.NewBlogHandler(service.NewBlogService(repository.NewBlogRepository(db))),
		Contact: handler.NewContactHandler(service.NewContactService(repository.NewContactRepository(db))),
		Quote:   handler.NewQuoteHandler(service.NewQuoteService(repository.NewQuoteRepository(db))),
		Message: handler.NewMessageHandler(service.NewMessageService(repository.NewMessageRepository(db), limiter)),
	}
}

// runServe starts the HTTP API plus its background workers: the iTunes enricher, the Last.fm
// forwarder and the message rate limiter's sweep. Migrations are applied first.
func runServe(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := repository.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if applied, err := migrations.Up(ctx, db); err != nil {
		return err
	} else if len(applied) > 0 {
		slog.Info("migrations applied", "names", applied)
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	enricher := service.NewEnricher(repository.NewMusicEnrichRepository(db), client.NewITunes())
	go func() {
		n, _ := enricher.Run(ctx, 0)
		slog.Info("enricher stopped", "lookups", n)
	}()

	lastFM := client.NewLastFM(cfg.LastFMAPIKey, cfg.LastFMAPISecret, cfg.LastFMSessionKey)
	forwarder := service.NewForwarder(repository.NewMusicOutboxRepository(db), lastFM)
	go forwarder.Run(ctx)
	if cfg.WriteToken == "" {
		slog.Warn("WRITE_TOKEN not set: write endpoints answer 503")
	}

	limiter := helper.NewRateLimiter(3, time.Hour)
	go limiter.Sweep(ctx, 10*time.Minute)

	music := service.NewMusicService(repository.NewMusicRepository(db), enricher, forwarder, cfg.Location)
	router := Router(newHandlers(db, music, forwarder, limiter, cfg.SyncToken), RouterConfig{
		WriteToken: cfg.WriteToken, SyncToken: cfg.SyncToken, MessageOrigins: cfg.MessageOrigins,
	})

	srv := &http.Server{Addr: ":" + cfg.AppPort, Handler: router, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	slog.Info("listening", "addr", srv.Addr, "tz", cfg.Location.String())
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

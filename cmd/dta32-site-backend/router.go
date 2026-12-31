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
	Blog    *handler.BlogHandler
	Contact *handler.ContactHandler
	Quote   *handler.QuoteHandler
	Message *handler.MessageHandler
	Book    *handler.BookHandler
	Movie   *handler.MovieHandler
	Vinyl   *handler.VinylHandler
	Photo   *handler.PhotoHandler
}

// RouterConfig is what the router needs besides the handlers.
type RouterConfig struct {
	MessageOrigins []string // browser origins allowed to POST /v3/messages; empty = defaults
}

// Router maps every route: router → handler → service → repository, per domain. Music lives in
// dta32-site-backend-music; Envoy sends /music there. The old /v3/music paths 404 here.
func Router(h Handlers, cfg RouterConfig) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), middleware.RequestLog(), middleware.CORS(cfg.MessageOrigins))
	r.NoRoute(func(c *gin.Context) { helper.Error(c, http.StatusNotFound, "Not found") })

	r.GET("/healthz", h.Health.Health)
	v3 := r.Group("/v3")

	// Blog, contacts, quotes and messages: migrated from dta32-site's /api/v2
	v3.GET("/blog", h.Blog.List)
	v3.GET("/blog/categories", h.Blog.Categories)
	v3.GET("/blog/categories/:slug", h.Blog.Category)
	v3.GET("/blog/:slug", h.Blog.Article)
	v3.GET("/contacts", h.Contact.List)
	v3.GET("/quotes", h.Quote.List)
	v3.POST("/messages", h.Message.Send)

	// Filled by the sync command (Goodreads, Letterboxd, Discogs), except photos, which are SQL only
	v3.GET("/books", h.Book.List)
	v3.GET("/movies", h.Movie.List)
	v3.GET("/vinyls", h.Vinyl.List)
	v3.GET("/photos", h.Photo.List)
	return r
}

func newHandlers(db *pgxpool.Pool, limiter *helper.RateLimiter) Handlers {
	return Handlers{
		Health:  handler.NewHealthHandler(service.NewHealthService(db)),
		Blog:    handler.NewBlogHandler(service.NewBlogService(repository.NewBlogRepository(db))),
		Contact: handler.NewContactHandler(service.NewContactService(repository.NewContactRepository(db))),
		Quote:   handler.NewQuoteHandler(service.NewQuoteService(repository.NewQuoteRepository(db))),
		Message: handler.NewMessageHandler(service.NewMessageService(repository.NewMessageRepository(db), limiter)),
		Book:    handler.NewBookHandler(service.NewBookService(repository.NewBookRepository(db))),
		Movie:   handler.NewMovieHandler(service.NewMovieService(repository.NewMovieRepository(db))),
		Vinyl:   handler.NewVinylHandler(service.NewVinylService(repository.NewVinylRepository(db))),
		Photo:   handler.NewPhotoHandler(service.NewPhotoService(repository.NewPhotoRepository(db))),
	}
}

// runServe starts the HTTP API and the message rate limiter's sweep. Migrations are applied first.
// It holds no state worth keeping between replicas except the in-memory rate limit, so it can roll
// out with RollingUpdate.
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

	limiter := helper.NewRateLimiter(3, time.Hour)
	go limiter.Sweep(ctx, 10*time.Minute)

	router := Router(newHandlers(db, limiter), RouterConfig{MessageOrigins: cfg.MessageOrigins})

	srv := &http.Server{Addr: ":" + cfg.AppPort, Handler: router, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	slog.Info("listening", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

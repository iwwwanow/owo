package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/iwwwanow/owo/internal/config"
	"github.com/iwwwanow/owo/internal/content"
	"github.com/iwwwanow/owo/internal/imagecache"
	"github.com/iwwwanow/owo/internal/render"
	"github.com/iwwwanow/owo/internal/server"
	"github.com/iwwwanow/owo/internal/site"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second
)

func defaultListenAndServe(srv *http.Server) error {
	return srv.ListenAndServe()
}

func defaultShutdown(srv *http.Server, ctx context.Context) error {
	return srv.Shutdown(ctx)
}

var (
	getenv         = os.Getenv
	logger         = slog.Default()
	exitFunc       = os.Exit
	listenAndServe = defaultListenAndServe
	shutdown       = defaultShutdown
	notifyContext  = signal.NotifyContext
)

// @title           owo
// @version         dev
// @description     File-based portfolio web server HTTP API.
// @description     The server renders HTML pages from files in PUBLIC_DIR; the same routes expose a JSON page-items API (?api), raw files (?static), image resizing, SEO routes (/robots.txt, /sitemap.xml) and token-protected admin routes (/backup, /cache/clear).
// @BasePath        /
// @schemes         http https
// @securityDefinitions.apikey BearerAuth
// @in              header
// @name            Authorization
// @description     Bearer token from the ADMIN_TOKEN environment variable: "Bearer <token>".
func main() {
	if err := run(); err != nil {
		logger.Error("owo server failed", "error", err)
		exitFunc(1)
	}
}

func run() error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}

	store := content.NewStore(cfg.PublicDir)
	siteService := site.NewService(store)
	renderer, err := render.New(cfg.TemplatesDir)
	if err != nil {
		return err
	}
	imageCache := imagecache.New(cfg.PublicDir, cfg.CacheDir)
	handler := server.New(
		store,
		siteService,
		renderer,
		imageCache,
		cfg.StaticDir,
		cfg.PublicURL,
		cfg.AdminToken,
		cfg.BackupMaxBytes,
		cfg.BackupMaxFiles,
		logger,
	)

	httpServer := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           handler.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	cleanupCtx, cancelCleanup := context.WithCancel(context.Background())
	cleanupDone := make(chan struct{})
	go func() {
		defer close(cleanupDone)
		imageCache.RunCleanup(cleanupCtx, cfg.CacheCleanupInterval, logger)
	}()
	defer func() {
		cancelCleanup()
		<-cleanupDone
	}()

	logger.Info("server starting", "addr", httpServer.Addr)
	return serve(httpServer)
}

func serve(httpServer *http.Server) error {
	listenErr := make(chan error, 1)
	go func() {
		listenErr <- listenAndServe(httpServer)
	}()

	ctx, stop := notifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-listenErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil

	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		if err := shutdown(httpServer, shutdownCtx); err != nil {
			return err
		}
		err := <-listenErr
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

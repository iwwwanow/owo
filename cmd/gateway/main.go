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

	"github.com/iwwwanow/owo/internal/apps/gateway"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/serviceclient"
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
	dial           = serviceclient.Dial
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
		logger.Error("owo gateway failed", "error", err)
		exitFunc(1)
	}
}

func run() error {
	cfg, err := LoadGateway(getenv)
	if err != nil {
		return err
	}

	coreConn, err := dial(cfg.CoreAddr)
	if err != nil {
		return err
	}
	defer func() { _ = coreConn.Close() }()
	rendererConn, err := dial(cfg.RendererAddr)
	if err != nil {
		return err
	}
	defer func() { _ = rendererConn.Close() }()

	coreClient := serviceclient.New(coreConn)
	rendererClient := serviceclient.New(rendererConn)

	features := domain.Catalog(domain.ServiceGateway)
	for i := range features {
		if cfg.DisabledFeatures[features[i].ID] {
			features[i].Enabled = false
		}
	}
	registrar := serviceclient.NewRegistrar(serviceclient.RegistrarOptions{
		Registry: coreClient.Registry,
		Service:  domain.ServiceGateway,
		Features: features,
		Logger:   logger,
	})
	registrarCtx, cancelRegistrar := context.WithCancel(context.Background())
	registrarDone := make(chan struct{})
	go func() {
		defer close(registrarDone)
		registrar.Run(registrarCtx)
	}()
	defer func() {
		cancelRegistrar()
		<-registrarDone
	}()

	handler := gateway.New(gateway.Options{
		Features:              coreClient,
		Core:                  coreClient,
		Renderer:              rendererClient,
		Extensions:            coreClient,
		Modules:               coreClient,
		StaticDir:             cfg.StaticDir,
		PublicURL:             cfg.PublicURL,
		AdminToken:            cfg.AdminToken,
		ModuleMaxRequestBytes: cfg.ModuleMaxRequestBytes,
		Logger:                logger,
	})

	httpServer := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           handler.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	logger.Info("gateway starting", "addr", httpServer.Addr)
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

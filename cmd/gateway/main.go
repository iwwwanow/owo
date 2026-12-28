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
	"github.com/iwwwanow/owo/internal/domain"
	"github.com/iwwwanow/owo/internal/gateway"
	"github.com/iwwwanow/owo/internal/serviceclient"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 30 * time.Second
	idleTimeout       = 60 * time.Second
	shutdownTimeout   = 10 * time.Second

	defaultCoreAddr     = "127.0.0.1:9001"
	defaultRendererAddr = "127.0.0.1:9002"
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
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	disabled, err := config.ParseDisabledFeatures(domain.ServiceGateway, getenv(config.EnvDisabledFeatures))
	if err != nil {
		return err
	}

	coreAddr := getenv("CORE_ADDR")
	if coreAddr == "" {
		coreAddr = defaultCoreAddr
	}
	rendererAddr := getenv("RENDERER_ADDR")
	if rendererAddr == "" {
		rendererAddr = defaultRendererAddr
	}

	coreConn, err := dial(coreAddr)
	if err != nil {
		return err
	}
	defer func() { _ = coreConn.Close() }()
	rendererConn, err := dial(rendererAddr)
	if err != nil {
		return err
	}
	defer func() { _ = rendererConn.Close() }()

	coreClient := serviceclient.New(coreConn)
	rendererClient := serviceclient.New(rendererConn)

	features := domain.Catalog(domain.ServiceGateway)
	for i := range features {
		if disabled[features[i].ID] {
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
		Features:   coreClient,
		Core:       coreClient,
		Renderer:   rendererClient,
		StaticDir:  cfg.StaticDir,
		PublicURL:  cfg.PublicURL,
		AdminToken: cfg.AdminToken,
		Logger:     logger,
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

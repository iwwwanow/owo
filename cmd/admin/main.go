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

	"github.com/iwwwanow/owo/internal/apps/admin"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/serviceclient"
)

const (
	readHeaderTimeout  = 5 * time.Second
	idleTimeout        = 60 * time.Second
	shutdownTimeout    = 10 * time.Second
	startupSFTPTimeout = 5 * time.Second
)

type adminBackend interface {
	admin.FileBackend
	ResolveRoot(context.Context) (string, error)
}

func defaultListenAndServe(srv *http.Server) error {
	return srv.ListenAndServe()
}

func defaultShutdown(srv *http.Server, ctx context.Context) error {
	return srv.Shutdown(ctx)
}

func defaultNewBackend(cfg AdminConfig) (adminBackend, error) {
	return admin.NewSFTPBackend(admin.SFTPOptions{
		Addr:           cfg.SFTPAddr,
		User:           cfg.SFTPUser,
		KeyPath:        cfg.SFTPKeyPath,
		KnownHostsPath: cfg.SFTPKnownHosts,
		Root:           cfg.SFTPRoot,
		Timeout:        cfg.SFTPTimeout,
	})
}

var (
	getenv         = os.Getenv
	logger         = slog.Default()
	exitFunc       = os.Exit
	listenAndServe = defaultListenAndServe
	shutdown       = defaultShutdown
	notifyContext  = signal.NotifyContext
	dial           = serviceclient.Dial
	newBackend     = defaultNewBackend
)

func main() {
	if err := run(); err != nil {
		logger.Error("owo admin failed", "error", err)
		exitFunc(1)
	}
}

func run() error {
	cfg, err := LoadAdmin(getenv)
	if err != nil {
		return err
	}
	backend, err := newBackend(cfg)
	if err != nil {
		return err
	}
	coreConn, err := dial(cfg.CoreAddr)
	if err != nil {
		return err
	}
	defer func() { _ = coreConn.Close() }()
	coreClient := serviceclient.New(coreConn)

	features := domain.Catalog(domain.ServiceAdmin)
	for i := range features {
		if cfg.DisabledFeatures[features[i].ID] {
			features[i].Enabled = false
		}
	}
	registrar := serviceclient.NewRegistrar(serviceclient.RegistrarOptions{
		Registry: coreClient.Registry,
		Service:  domain.ServiceAdmin,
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

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), startupSFTPTimeout)
	root, resolveErr := backend.ResolveRoot(startupCtx)
	if resolveErr != nil {
		logger.Warn("sftp unavailable at startup", "error", resolveErr)
	} else {
		logger.Info("sftp root resolved", "configured_root", cfg.SFTPRoot, "actual_root", root)
		if cleanupErr := backend.CleanupTemps(startupCtx); cleanupErr != nil {
			logger.Warn("admin temp cleanup failed", "error", cleanupErr)
		}
	}
	cancelStartup()

	handler := admin.New(admin.Options{
		Backend:        backend,
		Features:       coreClient,
		PublicURL:      cfg.PublicURL,
		PreviewBaseURL: cfg.PreviewBaseURL,
		GatewayURL:     cfg.GatewayURL,
		AdminToken:     cfg.AdminToken,
		StaticDir:      cfg.StaticDir,
		MaxEditBytes:   cfg.MaxEditBytes,
		MaxUploadBytes: cfg.MaxUploadBytes,
		Logger:         logger,
	})
	httpServer := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           handler.Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}

	logger.Info("admin starting", "addr", httpServer.Addr)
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

package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	core "github.com/iwwwanow/owo/internal/apps/core"
	"github.com/iwwwanow/owo/internal/apps/core/content"
	"github.com/iwwwanow/owo/internal/apps/core/events"
	extmgr "github.com/iwwwanow/owo/internal/apps/core/extensions"
	"github.com/iwwwanow/owo/internal/apps/core/gitstate"
	"github.com/iwwwanow/owo/internal/apps/core/imagecache"
	"github.com/iwwwanow/owo/internal/apps/core/registry"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/keystore"
	"github.com/iwwwanow/owo/internal/packages/layout"
	"google.golang.org/grpc"
)

var ensureLayout = func(paths layout.Paths) error { return paths.Ensure() }

var (
	getenv          = os.Getenv
	logger          = slog.Default()
	exitFunc        = os.Exit
	notifyContext   = signal.NotifyContext
	listen          = net.Listen
	newGRPCServer   = grpc.NewServer
	shutdownTimeout = 10 * time.Second
	gracefulStop    = func(s *grpc.Server) { s.GracefulStop() }
)

func main() {
	if err := run(); err != nil {
		logger.Error("owo core failed", "error", err)
		exitFunc(1)
	}
}

func run() error {
	cfg, err := LoadCore(getenv)
	if err != nil {
		return err
	}
	if err := ensureLayout(cfg.Layout); err != nil {
		return err
	}
	reg := registry.New(registry.Options{
		LeaseTTL:         cfg.FeatureLeaseTTL,
		DisabledFeatures: cfg.DisabledFeatures,
	})
	addr := cfg.ListenAddr
	listener, err := listen("tcp", addr)
	if err != nil {
		return err
	}
	extManager := extmgr.New(extmgr.Options{
		Paths:                    cfg.Layout,
		Logger:                   logger,
		CommunityCatalogURL:      cfg.CommunityCatalogURL,
		CatalogArchiveMaxBytes:   cfg.CatalogArchiveMaxBytes,
		CatalogExtractedMaxBytes: cfg.CatalogExtractedMaxBytes,
		CatalogMaxFiles:          cfg.CatalogMaxFiles,
		CatalogHTTPTimeout:       cfg.CatalogHTTPTimeout,
	})
	if err := extManager.Recover(); err != nil {
		return err
	}
	keys := keystore.New(cfg.Layout.Keys)
	grpcServer := newGRPCServer()
	contracts.RegisterServiceRegistryServer(grpcServer, registry.NewGRPCServer(reg))
	contracts.RegisterCoreServer(grpcServer, core.NewGRPCServer(core.Options{
		Store:          content.NewStore(cfg.Layout.Uploads),
		Cache:          imagecache.New(cfg.Layout.Uploads, cfg.Layout.Cache),
		Registry:       reg,
		Git:            gitstate.New(gitstate.Options{PullTTL: cfg.GitPullTTL, BackoffMin: cfg.GitBackoffMin, BackoffMax: cfg.GitBackoffMax}),
		Events:         events.New(events.Options{}),
		Keys:           keys,
		BackupMaxBytes: cfg.BackupMaxBytes,
		BackupMaxFiles: cfg.BackupMaxFiles,
		Logger:         logger,
	}))
	contracts.RegisterExtensionManagerServer(grpcServer, extmgr.NewGRPCServer(extmgr.GRPCServerOptions{Manager: extManager, Registry: reg}))
	logger.Info("core starting", "addr", addr)
	return serve(grpcServer, listener)
}

func serve(grpcServer *grpc.Server, listener net.Listener) error {
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- grpcServer.Serve(listener)
	}()

	ctx, stop := notifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serveErr:
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			return err
		}
		return nil

	case <-ctx.Done():
		stopped := make(chan struct{})
		stopFn := gracefulStop
		go func() {
			stopFn(grpcServer)
			close(stopped)
		}()
		timer := time.NewTimer(shutdownTimeout)
		defer timer.Stop()
		select {
		case <-stopped:
		case <-timer.C:
			grpcServer.Stop()
		}
		err := <-serveErr
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			return err
		}
		return nil
	}
}

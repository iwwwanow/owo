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
	"github.com/iwwwanow/owo/internal/apps/core/gitstate"
	"github.com/iwwwanow/owo/internal/apps/core/imagecache"
	"github.com/iwwwanow/owo/internal/apps/core/registry"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"google.golang.org/grpc"
)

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
	reg := registry.New(registry.Options{
		LeaseTTL:         cfg.FeatureLeaseTTL,
		DisabledFeatures: cfg.DisabledFeatures,
	})
	addr := cfg.ListenAddr
	listener, err := listen("tcp", addr)
	if err != nil {
		return err
	}
	grpcServer := newGRPCServer()
	contracts.RegisterServiceRegistryServer(grpcServer, registry.NewGRPCServer(reg))
	contracts.RegisterCoreServer(grpcServer, core.NewGRPCServer(core.Options{
		Store:          content.NewStore(cfg.PublicDir),
		Cache:          imagecache.New(cfg.PublicDir, cfg.CacheDir),
		Registry:       reg,
		Git:            gitstate.New(gitstate.Options{PullTTL: cfg.GitPullTTL, BackoffMin: cfg.GitBackoffMin, BackoffMax: cfg.GitBackoffMax}),
		Events:         events.New(events.Options{}),
		BackupMaxBytes: cfg.BackupMaxBytes,
		BackupMaxFiles: cfg.BackupMaxFiles,
		Logger:         logger,
	}))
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

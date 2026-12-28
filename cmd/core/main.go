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

	"github.com/iwwwanow/owo/internal/config"
	"github.com/iwwwanow/owo/internal/contracts"
	core "github.com/iwwwanow/owo/internal/core"
	"github.com/iwwwanow/owo/internal/core/content"
	"github.com/iwwwanow/owo/internal/core/imagecache"
	"github.com/iwwwanow/owo/internal/core/registry"
	"google.golang.org/grpc"
)

const defaultCoreListen = "127.0.0.1:9001"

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
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	reg, err := registry.NewFromEnv(getenv, nil)
	if err != nil {
		return err
	}
	addr := getenv("CORE_LISTEN_ADDR")
	if addr == "" {
		addr = defaultCoreListen
	}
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

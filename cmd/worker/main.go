package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/iwwwanow/owo/internal/config"
	"github.com/iwwwanow/owo/internal/domain"
	"github.com/iwwwanow/owo/internal/serviceclient"
	"github.com/iwwwanow/owo/internal/worker"
)

const defaultCoreAddr = "127.0.0.1:9001"

var (
	getenv        = os.Getenv
	logger        = slog.Default()
	exitFunc      = os.Exit
	notifyContext = signal.NotifyContext
	dial          = serviceclient.Dial
)

func main() {
	if err := run(); err != nil {
		logger.Error("owo worker failed", "error", err)
		exitFunc(1)
	}
}

func run() error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	disabled, err := config.ParseDisabledFeatures(domain.ServiceWorker, getenv(config.EnvDisabledFeatures))
	if err != nil {
		return err
	}
	coreAddr := getenv("CORE_ADDR")
	if coreAddr == "" {
		coreAddr = defaultCoreAddr
	}
	coreConn, err := dial(coreAddr)
	if err != nil {
		return err
	}
	defer func() { _ = coreConn.Close() }()
	client := serviceclient.New(coreConn)

	features := domain.Catalog(domain.ServiceWorker)
	for i := range features {
		if disabled[features[i].ID] {
			features[i].Enabled = false
		}
	}
	registrar := serviceclient.NewRegistrar(serviceclient.RegistrarOptions{
		Registry: client.Registry,
		Service:  domain.ServiceWorker,
		Features: features,
		Logger:   logger,
	})
	cleanup := worker.New(worker.Options{
		Features: client,
		Cache:    client,
		Interval: cfg.CacheCleanupInterval,
		Logger:   logger,
	})

	ctx, stop := notifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	registrarDone := make(chan struct{})
	go func() {
		defer close(registrarDone)
		registrar.Run(ctx)
	}()
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		cleanup.Run(ctx)
	}()

	logger.Info("worker starting", "core_addr", coreAddr)
	<-ctx.Done()
	<-workerDone
	<-registrarDone
	return nil
}

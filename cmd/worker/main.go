package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/iwwwanow/owo/internal/apps/worker"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/serviceclient"
)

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
	cfg, err := LoadWorker(getenv)
	if err != nil {
		return err
	}
	coreConn, err := dial(cfg.CoreAddr)
	if err != nil {
		return err
	}
	defer func() { _ = coreConn.Close() }()
	client := serviceclient.New(coreConn)

	features := domain.Catalog(domain.ServiceWorker)
	for i := range features {
		if cfg.DisabledFeatures[features[i].ID] {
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
	gitWorker := worker.NewGitWorker(worker.GitWorkerOptions{
		Core:          client,
		Features:      client,
		Root:          cfg.PublicDir,
		DBPath:        cfg.WorkerDBPath,
		ScanInterval:  cfg.ScanInterval,
		PollInterval:  cfg.WorkerPollInterval,
		WatchDebounce: cfg.GitWatchDebounce,
		PullTimeout:   cfg.GitPullTimeout,
		BackoffMin:    cfg.GitBackoffMin,
		BackoffMax:    cfg.GitBackoffMax,
		Logger:        logger,
	})
	privateWorker := worker.NewPrivateWorker(worker.PrivateOptions{
		UploadsDir:   cfg.PublicDir,
		PrivateDir:   cfg.PrivateDir,
		KeysDir:      cfg.KeysDir,
		ScanInterval: cfg.PrivateScanInterval,
		Logger:       logger,
		Features:     client,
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
	gitDone := make(chan struct{})
	go func() {
		defer close(gitDone)
		gitWorker.Run(ctx)
	}()
	privateDone := make(chan struct{})
	go func() {
		defer close(privateDone)
		privateWorker.Run(ctx)
	}()

	logger.Info("worker starting", "core_addr", cfg.CoreAddr)
	<-ctx.Done()
	<-workerDone
	<-gitDone
	<-privateDone
	<-registrarDone
	return nil
}

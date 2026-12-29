package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	core "github.com/iwwwanow/owo/internal/apps/core"
	"github.com/iwwwanow/owo/internal/apps/core/content"
	"github.com/iwwwanow/owo/internal/apps/core/events"
	extmgr "github.com/iwwwanow/owo/internal/apps/core/extensions"
	"github.com/iwwwanow/owo/internal/apps/core/gitstate"
	"github.com/iwwwanow/owo/internal/apps/core/imagecache"
	"github.com/iwwwanow/owo/internal/apps/core/modules"
	"github.com/iwwwanow/owo/internal/apps/core/registry"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/keystore"
	"github.com/iwwwanow/owo/internal/packages/layout"
	"google.golang.org/grpc"
)

var ensureLayout = func(paths layout.Paths) error { return paths.Ensure() }

var (
	openEventStore   = events.Open
	newModuleRuntime = modules.New
	reloadModules    = func(rt *modules.Runtime) error { return rt.Reload() }
	syncSubscribers  = func(st *events.Store, subs map[string][]string) error { return st.SyncSubscribers(subs) }
	recordStarted    = func(st *events.Store) error { return st.RecordInstanceStarted() }
	dispatchDelivery = func(ctx context.Context, rt *modules.Runtime, d events.Delivery) error {
		return rt.DispatchEvent(ctx, d.Subscriber, d.Name, d.EventID, d.Payload)
	}
	moduleReloadInterval = 2 * time.Second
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
	eventStore, err := openEventStore(events.Options{
		DBPath:      filepath.Join(cfg.Layout.Data, "events.db"),
		MaxAttempts: int(cfg.EventMaxAttempts),
		Logger:      logger,
	})
	if err != nil {
		return err
	}
	defer func() { _ = eventStore.Close() }()
	moduleRuntime := newModuleRuntime(modules.Options{
		Paths:  cfg.Layout,
		Logger: logger,
		Events: moduleEventSink{store: eventStore},
		Limits: &modules.Limits{
			RequestTimeout:   cfg.ModuleRequestTimeout,
			MaxInstructions:  int(cfg.ModuleMaxInstructions),
			MaxRequestBytes:  int(cfg.ModuleMaxRequestBytes),
			MaxResponseBytes: int(cfg.ModuleMaxResponseBytes),
			MaxDataBytes:     cfg.ModuleMaxDataBytes,
			HTTPTimeout:      cfg.ModuleHTTPTimeout,
			MaxHTTPBytes:     cfg.ModuleHTTPMaxBytes,
		},
	})
	defer func() { _ = moduleRuntime.Close() }()
	if err := reloadModules(moduleRuntime); err != nil {
		logger.Warn("initial module reload failed", "error", err)
	}
	if err := syncSubscribers(eventStore, moduleRuntime.Subscriptions()); err != nil {
		logger.Warn("sync event subscribers failed", "error", err)
	}
	if err := recordStarted(eventStore); err != nil {
		logger.Warn("record instance started failed", "error", err)
	}
	grpcServer := newGRPCServer()
	contracts.RegisterServiceRegistryServer(grpcServer, registry.NewGRPCServer(reg))
	contracts.RegisterCoreServer(grpcServer, core.NewGRPCServer(core.Options{
		Store:          content.NewStore(cfg.Layout.Uploads),
		Cache:          imagecache.New(cfg.Layout.Uploads, cfg.Layout.Cache),
		Registry:       reg,
		Git:            gitstate.New(gitstate.Options{PullTTL: cfg.GitPullTTL, BackoffMin: cfg.GitBackoffMin, BackoffMax: cfg.GitBackoffMax}),
		Events:         eventStore,
		Keys:           keys,
		Paths:          cfg.Layout,
		BackupMaxBytes: cfg.BackupMaxBytes,
		BackupMaxFiles: cfg.BackupMaxFiles,
		Logger:         logger,
	}))
	contracts.RegisterExtensionManagerServer(grpcServer, extmgr.NewGRPCServer(extmgr.GRPCServerOptions{Manager: extManager, Registry: reg}))
	contracts.RegisterServerModulesServer(grpcServer, core.NewModulesServer(moduleRuntime, reg))

	bgCtx, cancelBg := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		runEventLoop(bgCtx, eventStore, cfg.EventPollInterval, moduleRuntime)
	}()
	go func() {
		defer wg.Done()
		runModuleWatcher(bgCtx, moduleRuntime, eventStore, moduleReloadInterval, logger)
	}()
	defer func() {
		cancelBg()
		wg.Wait()
	}()
	logger.Info("core starting", "addr", addr)
	return serve(grpcServer, listener)
}

type moduleEventSink struct {
	store *events.Store
}

func (s moduleEventSink) Emit(name string, payload map[string]any) error {
	return s.store.Emit(name, payload)
}

func runEventLoop(ctx context.Context, store *events.Store, interval time.Duration, rt *modules.Runtime) {
	store.Run(ctx, interval, func(ctx context.Context, d events.Delivery) error {
		return dispatchDelivery(ctx, rt, d)
	})
}

func runModuleWatcher(ctx context.Context, rt *modules.Runtime, store *events.Store, interval time.Duration, logger *slog.Logger) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := reloadModules(rt); err != nil {
				logger.Warn("module reload failed", "error", err)
				continue
			}
			if err := syncSubscribers(store, rt.Subscriptions()); err != nil {
				logger.Warn("sync event subscribers failed", "error", err)
			}
		}
	}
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

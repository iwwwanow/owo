package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/apps/core/events"
	"github.com/iwwwanow/owo/internal/apps/core/modules"
	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/layout"
	"google.golang.org/grpc"
)

func saveGlobals(t *testing.T) {
	t.Helper()
	oldGetenv := getenv
	oldLogger := logger
	oldExit := exitFunc
	oldNotify := notifyContext
	oldListen := listen
	oldNew := newGRPCServer
	oldTimeout := shutdownTimeout
	oldGraceful := gracefulStop
	oldEnsureLayout := ensureLayout
	ensureLayout = func(layout.Paths) error { return nil }
	t.Cleanup(func() {
		ensureLayout = oldEnsureLayout
		getenv = oldGetenv
		logger = oldLogger
		exitFunc = oldExit
		notifyContext = oldNotify
		listen = oldListen
		newGRPCServer = oldNew
		shutdownTimeout = oldTimeout
		gracefulStop = oldGraceful
	})
}

func mapGetenv(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func canceledNotify() {
	notifyContext = func(context.Context, ...os.Signal) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return ctx, func() {}
	}
}

func TestMainWiring(t *testing.T) {
	saveGlobals(t)
	logger = slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("success default address", func(t *testing.T) {
		canceledNotify()
		root := t.TempDir()
		getenv = mapGetenv(map[string]string{"OWO_ROOT": root})
		ensureLayout = func(p layout.Paths) error { return p.Ensure() }
		var gotAddr string
		listen = func(network, addr string) (net.Listener, error) {
			gotAddr = addr
			return net.Listen(network, "127.0.0.1:0")
		}
		exitCode := -1
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != -1 {
			t.Fatalf("exit code = %d, want no exit", exitCode)
		}
		if gotAddr != config.DefaultCoreAddr {
			t.Errorf("listen addr = %q, want %q", gotAddr, config.DefaultCoreAddr)
		}
	})

	t.Run("success custom address and env", func(t *testing.T) {
		canceledNotify()
		root := t.TempDir()
		ensureLayout = func(p layout.Paths) error { return p.Ensure() }
		getenv = mapGetenv(map[string]string{
			"CORE_LISTEN_ADDR":      "127.0.0.1:0",
			"OWO_ROOT":              root,
			"PUBLIC_DIR":            root,
			"CACHE_DIR":             root,
			"FEATURE_LEASE_TTL":     "1m",
			"OWO_DISABLED_FEATURES": "core.cache",
		})
		var gotAddr string
		listen = func(network, addr string) (net.Listener, error) {
			gotAddr = addr
			return net.Listen(network, "127.0.0.1:0")
		}
		exitCode := -1
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != -1 {
			t.Fatalf("exit code = %d, want no exit", exitCode)
		}
		if gotAddr != "127.0.0.1:0" {
			t.Errorf("listen addr = %q", gotAddr)
		}
	})

	t.Run("config error", func(t *testing.T) {
		getenv = mapGetenv(map[string]string{"BACKUP_MAX_BYTES": "bad"})
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != 1 {
			t.Fatalf("exit code = %d, want 1", exitCode)
		}
	})

	t.Run("registry error", func(t *testing.T) {
		getenv = mapGetenv(map[string]string{"FEATURE_LEASE_TTL": "bad"})
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != 1 {
			t.Fatalf("exit code = %d, want 1", exitCode)
		}
	})

	t.Run("extension recover error", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "uploads"), 0o755); err != nil {
			t.Fatal(err)
		}
		tmpRoot := filepath.Join(root, "uploads", ".owo.tmp")
		if err := os.MkdirAll(tmpRoot, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(tmpRoot, 0o000); err != nil {
			t.Fatal(err)
		}
		getenv = mapGetenv(map[string]string{"OWO_ROOT": root})
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }
		main()
		_ = os.Chmod(tmpRoot, 0o700)
		if exitCode != 1 {
			t.Fatalf("exit code = %d, want 1", exitCode)
		}
		getenv = mapGetenv(nil)
	})

	t.Run("layout error", func(t *testing.T) {
		ensureLayout = func(layout.Paths) error { return errors.New("layout failed") }
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != 1 {
			t.Fatalf("exit code = %d, want 1", exitCode)
		}
		ensureLayout = func(layout.Paths) error { return nil }
	})

	t.Run("listen error", func(t *testing.T) {
		getenv = mapGetenv(map[string]string{})
		listen = func(string, string) (net.Listener, error) {
			return nil, errors.New("listen failed")
		}
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != 1 {
			t.Fatalf("exit code = %d, want 1", exitCode)
		}
	})
}

func TestEnsureLayoutDefault(t *testing.T) {
	root := t.TempDir()
	paths := layout.FromEnv(mapGetenv(map[string]string{"OWO_ROOT": root}))
	if err := ensureLayout(paths); err != nil {
		t.Fatalf("ensureLayout: %v", err)
	}
}

func TestServe(t *testing.T) {
	saveGlobals(t)
	logger = slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("serve error", func(t *testing.T) {
		notifyContext = func(context.Context, ...os.Signal) (context.Context, context.CancelFunc) {
			return context.Background(), func() {}
		}
		lis, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		_ = lis.Close()
		if err := serve(grpc.NewServer(), lis); err == nil {
			t.Fatal("serve expected error")
		}
	})

	t.Run("already stopped server", func(t *testing.T) {
		notifyContext = func(context.Context, ...os.Signal) (context.Context, context.CancelFunc) {
			return context.Background(), func() {}
		}
		lis, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		srv := grpc.NewServer()
		srv.Stop()
		if err := serve(srv, lis); err != nil {
			t.Fatalf("serve error: %v", err)
		}
	})

	t.Run("graceful shutdown", func(t *testing.T) {
		canceledNotify()
		lis, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		if err := serve(grpc.NewServer(), lis); err != nil {
			t.Fatalf("serve error: %v", err)
		}
	})

	t.Run("shutdown then serve error", func(t *testing.T) {
		canceledNotify()
		lis, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		gracefulStop = func(*grpc.Server) { _ = lis.Close() }
		if err := serve(grpc.NewServer(), lis); err == nil {
			t.Fatal("serve expected error after listener closed")
		}
	})

	t.Run("shutdown timeout forces stop", func(t *testing.T) {
		canceledNotify()
		lis, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		release := make(chan struct{})
		defer close(release)
		shutdownTimeout = 10 * time.Millisecond
		gracefulStop = func(*grpc.Server) { <-release }
		if err := serve(grpc.NewServer(), lis); err != nil {
			t.Fatalf("serve error: %v", err)
		}
	})
}

func TestMainWiringErrorsAndBackground(t *testing.T) {
	saveGlobals(t)
	logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	oldOpen := openEventStore
	oldNew := newModuleRuntime
	oldReload := reloadModules
	oldSync := syncSubscribers
	oldStarted := recordStarted
	oldDispatch := dispatchDelivery
	oldInterval := moduleReloadInterval
	t.Cleanup(func() {
		openEventStore = oldOpen
		newModuleRuntime = oldNew
		reloadModules = oldReload
		syncSubscribers = oldSync
		recordStarted = oldStarted
		dispatchDelivery = oldDispatch
		moduleReloadInterval = oldInterval
	})
	setupSuccess := func(t *testing.T) func() {
		root := t.TempDir()
		getenv = mapGetenv(map[string]string{"OWO_ROOT": root})
		ensureLayout = func(p layout.Paths) error { return p.Ensure() }
		canceledNotify()
		listen = func(network, addr string) (net.Listener, error) { return net.Listen(network, "127.0.0.1:0") }
		return func() {
			exitCode := -1
			exitFunc = func(code int) { exitCode = code }
			main()
			if exitCode != -1 {
				t.Fatalf("exit code = %d", exitCode)
			}
		}
	}
	// Open events error.
	openEventStore = func(events.Options) (*events.Store, error) { return nil, errors.New("open failed") }
	run := setupSuccess(t)
	_ = run
	exitCode := -1
	exitFunc = func(code int) { exitCode = code }
	main()
	if exitCode != 1 {
		t.Fatalf("open error exit code = %d, want 1", exitCode)
	}
	openEventStore = oldOpen

	// Reload initial error and sync/started errors.
	reloadModules = func(*modules.Runtime) error { return errors.New("reload failed") }
	syncSubscribers = func(*events.Store, map[string][]string) error { return errors.New("sync failed") }
	recordStarted = func(*events.Store) error { return errors.New("started failed") }
	run = setupSuccess(t)
	run()
	reloadModules = oldReload
	syncSubscribers = oldSync
	recordStarted = oldStarted

	// Watcher loop: error branch and success/sync error branches.
	ctx, cancel := context.WithCancel(context.Background())
	rt := &modules.Runtime{}
	store, err := events.Open(events.Options{DBPath: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	reloadModules = func(*modules.Runtime) error { return errors.New("reload loop error") }
	moduleReloadInterval = time.Millisecond
	watcherDone := make(chan struct{})
	go func() {
		runModuleWatcher(ctx, rt, store, time.Millisecond, logger)
		close(watcherDone)
	}()
	time.Sleep(5 * time.Millisecond)
	cancel()
	<-watcherDone
	_ = store.Close()
	// Success reload + sync error.
	reloadModules = func(*modules.Runtime) error { return nil }
	syncSubscribers = func(*events.Store, map[string][]string) error { return errors.New("sync loop error") }
	ctx2, cancel2 := context.WithCancel(context.Background())
	closed, _ := events.Open(events.Options{DBPath: ":memory:"})
	_ = closed.Close()
	watcherDone2 := make(chan struct{})
	go func() {
		runModuleWatcher(ctx2, rt, closed, time.Millisecond, logger)
		close(watcherDone2)
	}()
	time.Sleep(5 * time.Millisecond)
	cancel2()
	<-watcherDone2
	reloadModules = oldReload
	syncSubscribers = oldSync

	// runEventLoop invokes the delivery callback.
	loopStore, err := events.Open(events.Options{DBPath: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	if err := loopStore.SyncSubscribers(map[string][]string{"missing": {"resource.changed"}}); err != nil {
		t.Fatal(err)
	}
	loopCtx, loopCancel := context.WithCancel(context.Background())
	if _, err := loopStore.RecordResourceChanges(events.SourceGit, []string{"repo/a"}); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		runEventLoop(loopCtx, loopStore, time.Millisecond, rt)
		close(done)
	}()
	time.Sleep(10 * time.Millisecond)
	loopCancel()
	<-done
	_ = loopStore.Close()
	// dispatchDelivery and moduleEventSink.Emit.
	if err := dispatchDelivery(context.Background(), rt, events.Delivery{Subscriber: "missing", Name: "x"}); err == nil {
		t.Fatal("expected dispatch error")
	}
	emitter := moduleEventSink{store: closed}
	if err := emitter.Emit("unknown.event", map[string]any{}); err == nil {
		t.Fatal("expected emit error")
	}
}

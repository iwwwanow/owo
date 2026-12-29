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
		getenv = mapGetenv(map[string]string{})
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
		getenv = mapGetenv(map[string]string{
			"CORE_LISTEN_ADDR":      "127.0.0.1:0",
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

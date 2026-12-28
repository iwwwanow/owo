package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/serviceclient"
	"google.golang.org/grpc"
)

func saveGlobals(t *testing.T) {
	t.Helper()
	oldGetenv := getenv
	oldLogger := logger
	oldExit := exitFunc
	oldNotify := notifyContext
	oldDial := dial
	t.Cleanup(func() {
		getenv = oldGetenv
		logger = oldLogger
		exitFunc = oldExit
		notifyContext = oldNotify
		dial = oldDial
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
		dial = func(addr string) (*grpc.ClientConn, error) {
			gotAddr = addr
			return serviceclient.Dial("passthrough:///127.0.0.1:1")
		}
		exitCode := -1
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != -1 {
			t.Fatalf("exit code = %d, want no exit", exitCode)
		}
		if gotAddr != config.DefaultCoreAddr {
			t.Errorf("core addr = %q, want %q", gotAddr, config.DefaultCoreAddr)
		}
	})

	t.Run("success custom address and disabled feature", func(t *testing.T) {
		canceledNotify()
		getenv = mapGetenv(map[string]string{
			"CORE_ADDR":              "127.0.0.1:9201",
			"OWO_DISABLED_FEATURES":  "worker.cache-cleanup",
			"CACHE_CLEANUP_INTERVAL": "1h",
		})
		var gotAddr string
		dial = func(addr string) (*grpc.ClientConn, error) {
			gotAddr = addr
			return serviceclient.Dial("passthrough:///127.0.0.1:1")
		}
		exitCode := -1
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != -1 {
			t.Fatalf("exit code = %d, want no exit", exitCode)
		}
		if gotAddr != "127.0.0.1:9201" {
			t.Errorf("core addr = %q", gotAddr)
		}
	})

	t.Run("config error", func(t *testing.T) {
		getenv = mapGetenv(map[string]string{"CACHE_CLEANUP_INTERVAL": "bad"})
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != 1 {
			t.Fatalf("exit code = %d, want 1", exitCode)
		}
	})

	t.Run("disabled features error", func(t *testing.T) {
		getenv = mapGetenv(map[string]string{"OWO_DISABLED_FEATURES": "nope"})
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != 1 {
			t.Fatalf("exit code = %d, want 1", exitCode)
		}
	})

	t.Run("dial error", func(t *testing.T) {
		getenv = mapGetenv(map[string]string{})
		dial = func(string) (*grpc.ClientConn, error) { return nil, errors.New("dial failed") }
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != 1 {
			t.Fatalf("exit code = %d, want 1", exitCode)
		}
	})
}

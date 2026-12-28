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

	"github.com/iwwwanow/owo/internal/serviceclient"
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
	oldDial := dial
	oldTimeout := shutdownTimeout
	oldGraceful := gracefulStop
	t.Cleanup(func() {
		getenv = oldGetenv
		logger = oldLogger
		exitFunc = oldExit
		notifyContext = oldNotify
		listen = oldListen
		newGRPCServer = oldNew
		dial = oldDial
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

func repoTemplatesDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "web", "templates"))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestMainWiring(t *testing.T) {
	saveGlobals(t)
	logger = slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("success defaults", func(t *testing.T) {
		canceledNotify()
		getenv = mapGetenv(map[string]string{"TEMPLATES_DIR": repoTemplatesDir(t)})
		var gotAddr, gotDial string
		listen = func(network, addr string) (net.Listener, error) {
			gotAddr = addr
			return net.Listen(network, "127.0.0.1:0")
		}
		dial = func(addr string) (*grpc.ClientConn, error) {
			gotDial = addr
			return serviceclient.Dial("passthrough:///127.0.0.1:1")
		}
		exitCode := -1
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != -1 {
			t.Fatalf("exit code = %d, want no exit", exitCode)
		}
		if gotAddr != defaultRendererListen {
			t.Errorf("renderer addr = %q, want %q", gotAddr, defaultRendererListen)
		}
		if gotDial != defaultCoreAddr {
			t.Errorf("core addr = %q, want %q", gotDial, defaultCoreAddr)
		}
	})

	t.Run("success custom addresses and disabled feature", func(t *testing.T) {
		canceledNotify()
		getenv = mapGetenv(map[string]string{
			"TEMPLATES_DIR":         repoTemplatesDir(t),
			"CORE_ADDR":             "127.0.0.1:9101",
			"RENDERER_LISTEN_ADDR":  "127.0.0.1:9102",
			"OWO_DISABLED_FEATURES": "renderer.sitemap",
		})
		var gotAddr, gotDial string
		listen = func(network, addr string) (net.Listener, error) {
			gotAddr = addr
			return net.Listen(network, "127.0.0.1:0")
		}
		dial = func(addr string) (*grpc.ClientConn, error) {
			gotDial = addr
			return serviceclient.Dial("passthrough:///127.0.0.1:1")
		}
		exitCode := -1
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != -1 {
			t.Fatalf("exit code = %d, want no exit", exitCode)
		}
		if gotAddr != "127.0.0.1:9102" || gotDial != "127.0.0.1:9101" {
			t.Errorf("addrs = %q %q", gotAddr, gotDial)
		}
	})

	t.Run("config error", func(t *testing.T) {
		getenv = mapGetenv(map[string]string{"PORT": "bad"})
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
		getenv = mapGetenv(map[string]string{"TEMPLATES_DIR": repoTemplatesDir(t)})
		dial = func(string) (*grpc.ClientConn, error) { return nil, errors.New("dial failed") }
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != 1 {
			t.Fatalf("exit code = %d, want 1", exitCode)
		}
	})

	t.Run("template error", func(t *testing.T) {
		getenv = mapGetenv(map[string]string{"TEMPLATES_DIR": filepath.Join(t.TempDir(), "missing")})
		dial = func(string) (*grpc.ClientConn, error) {
			return serviceclient.Dial("passthrough:///127.0.0.1:1")
		}
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != 1 {
			t.Fatalf("exit code = %d, want 1", exitCode)
		}
	})

	t.Run("listen error", func(t *testing.T) {
		getenv = mapGetenv(map[string]string{"TEMPLATES_DIR": repoTemplatesDir(t)})
		dial = func(string) (*grpc.ClientConn, error) {
			return serviceclient.Dial("passthrough:///127.0.0.1:1")
		}
		listen = func(string, string) (net.Listener, error) { return nil, errors.New("listen failed") }
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != 1 {
			t.Fatalf("exit code = %d, want 1", exitCode)
		}
	})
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

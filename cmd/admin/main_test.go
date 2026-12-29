package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/apps/admin"
	"github.com/iwwwanow/owo/internal/packages/serviceclient"
	"google.golang.org/grpc"
)

func saveGlobals(t *testing.T) {
	t.Helper()
	oldGetenv := getenv
	oldLogger := logger
	oldExit := exitFunc
	oldListen := listenAndServe
	oldShutdown := shutdown
	oldNotify := notifyContext
	oldDial := dial
	oldBackend := newBackend
	t.Cleanup(func() {
		getenv = oldGetenv
		logger = oldLogger
		exitFunc = oldExit
		listenAndServe = oldListen
		shutdown = oldShutdown
		notifyContext = oldNotify
		dial = oldDial
		newBackend = oldBackend
	})
}

type fakeAdminBackend struct {
	admin.FileBackend
	root          string
	resolveErr    error
	cleanupErr    error
	cleanupCalled bool
}

func (f *fakeAdminBackend) ResolveRoot(context.Context) (string, error) {
	return f.root, f.resolveErr
}

func (f *fakeAdminBackend) CleanupTemps(context.Context) error {
	f.cleanupCalled = true
	return f.cleanupErr
}

func canceledNotify() {
	notifyContext = func(context.Context, ...os.Signal) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return ctx, func() {}
	}
}

func TestDefaultRuntimeWrappers(t *testing.T) {
	if err := defaultListenAndServe(&http.Server{Addr: "127.0.0.1:-1"}); err == nil {
		t.Fatal("defaultListenAndServe expected error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := defaultShutdown(&http.Server{}, ctx); err != nil {
		t.Fatalf("defaultShutdown error: %v", err)
	}
	if _, err := defaultNewBackend(AdminConfig{}); err == nil {
		t.Fatal("defaultNewBackend with empty config expected error")
	}
}

func TestMainWiring(t *testing.T) {
	saveGlobals(t)
	logger = slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("success with defaults and cleanup", func(t *testing.T) {
		canceledNotify()
		getenv = envMap(minimalEnv())
		backend := &fakeAdminBackend{root: "/var/www/owo/uploads"}
		newBackend = func(cfg AdminConfig) (adminBackend, error) {
			if cfg.Port != DefaultAdminPort || cfg.SFTPRoot != DefaultSFTPRoot {
				t.Errorf("unexpected cfg: %+v", cfg)
			}
			return backend, nil
		}
		dial = func(addr string) (*grpc.ClientConn, error) {
			return serviceclient.Dial("passthrough:///127.0.0.1:1")
		}
		var captured *http.Server
		listenAndServe = func(srv *http.Server) error {
			captured = srv
			return nil
		}
		exitCode := -1
		exitFunc = func(code int) { exitCode = code }

		main()

		if exitCode != -1 {
			t.Fatalf("exit code = %d, want no exit", exitCode)
		}
		if captured == nil {
			t.Fatal("server was not started")
		}
		if captured.Addr != ":3001" {
			t.Errorf("Addr = %q, want :3001", captured.Addr)
		}
		if captured.ReadHeaderTimeout != readHeaderTimeout || captured.ReadTimeout != 0 ||
			captured.WriteTimeout != 0 || captured.IdleTimeout != idleTimeout {
			t.Errorf("timeouts = %v/%v/%v/%v", captured.ReadHeaderTimeout, captured.ReadTimeout, captured.WriteTimeout, captured.IdleTimeout)
		}
		if captured.Handler == nil || !backend.cleanupCalled {
			t.Fatalf("handler=%v cleanupCalled=%v", captured.Handler != nil, backend.cleanupCalled)
		}
	})

	t.Run("sftp unavailable startup and cleanup error", func(t *testing.T) {
		canceledNotify()
		env := minimalEnv()
		env["ADMIN_PORT"] = "3101"
		env["OWO_DISABLED_FEATURES"] = "admin.panel"
		getenv = envMap(env)
		backend := &fakeAdminBackend{root: "/actual", cleanupErr: errors.New("cleanup failed")}
		newBackend = func(AdminConfig) (adminBackend, error) { return backend, nil }
		dial = func(string) (*grpc.ClientConn, error) {
			return serviceclient.Dial("passthrough:///127.0.0.1:1")
		}
		var captured *http.Server
		listenAndServe = func(srv *http.Server) error {
			captured = srv
			return nil
		}
		exitCode := -1
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != -1 || captured == nil || captured.Addr != ":3101" || !backend.cleanupCalled {
			t.Fatalf("exit=%d captured=%v cleanup=%v", exitCode, captured != nil, backend.cleanupCalled)
		}

		backend = &fakeAdminBackend{resolveErr: errors.New("sftp down")}
		newBackend = func(AdminConfig) (adminBackend, error) { return backend, nil }
		listenAndServe = func(srv *http.Server) error {
			captured = srv
			return nil
		}
		main()
		if backend.cleanupCalled {
			t.Fatal("cleanup must not be called when ResolveRoot fails")
		}
	})

	t.Run("config error", func(t *testing.T) {
		getenv = envMap(map[string]string{"ADMIN_PORT": "bad"})
		listenCalled := false
		newBackend = func(AdminConfig) (adminBackend, error) {
			t.Fatal("newBackend must not be called")
			return nil, nil
		}
		listenAndServe = func(*http.Server) error { listenCalled = true; return nil }
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != 1 || listenCalled {
			t.Fatalf("exit=%d listen=%v", exitCode, listenCalled)
		}
	})

	t.Run("backend error", func(t *testing.T) {
		getenv = envMap(minimalEnv())
		newBackend = func(AdminConfig) (adminBackend, error) { return nil, errors.New("bad key") }
		listenCalled := false
		listenAndServe = func(*http.Server) error { listenCalled = true; return nil }
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != 1 || listenCalled {
			t.Fatalf("exit=%d listen=%v", exitCode, listenCalled)
		}
	})

	t.Run("dial error", func(t *testing.T) {
		getenv = envMap(minimalEnv())
		newBackend = func(AdminConfig) (adminBackend, error) { return &fakeAdminBackend{}, nil }
		dial = func(string) (*grpc.ClientConn, error) { return nil, errors.New("core dial failed") }
		listenCalled := false
		listenAndServe = func(*http.Server) error { listenCalled = true; return nil }
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }
		main()
		if exitCode != 1 || listenCalled {
			t.Fatalf("exit=%d listen=%v", exitCode, listenCalled)
		}
	})
}

func TestServe(t *testing.T) {
	saveGlobals(t)
	logger = slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("listen returns nil", func(t *testing.T) {
		notifyContext = func(context.Context, ...os.Signal) (context.Context, context.CancelFunc) {
			return context.Background(), func() {}
		}
		listenAndServe = func(*http.Server) error { return nil }
		if err := serve(&http.Server{}); err != nil {
			t.Fatalf("serve error: %v", err)
		}
	})

	t.Run("listen returns ErrServerClosed", func(t *testing.T) {
		notifyContext = func(context.Context, ...os.Signal) (context.Context, context.CancelFunc) {
			return context.Background(), func() {}
		}
		listenAndServe = func(*http.Server) error { return http.ErrServerClosed }
		if err := serve(&http.Server{}); err != nil {
			t.Fatalf("serve error: %v", err)
		}
	})

	t.Run("listen returns other error", func(t *testing.T) {
		notifyContext = func(context.Context, ...os.Signal) (context.Context, context.CancelFunc) {
			return context.Background(), func() {}
		}
		listenAndServe = func(*http.Server) error { return errors.New("listen failed") }
		if err := serve(&http.Server{}); err == nil {
			t.Fatal("serve expected error")
		}
	})

	t.Run("shutdown path succeeds", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		shutdownCalled := make(chan struct{})
		notifyContext = func(context.Context, ...os.Signal) (context.Context, context.CancelFunc) {
			return ctx, cancel
		}
		listenAndServe = func(*http.Server) error {
			cancel()
			<-shutdownCalled
			return http.ErrServerClosed
		}
		shutdown = func(*http.Server, context.Context) error {
			close(shutdownCalled)
			return nil
		}
		if err := serve(&http.Server{}); err != nil {
			t.Fatalf("serve error: %v", err)
		}
	})

	t.Run("shutdown error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		shutdownCalled := make(chan struct{})
		notifyContext = func(context.Context, ...os.Signal) (context.Context, context.CancelFunc) {
			return ctx, cancel
		}
		listenAndServe = func(*http.Server) error {
			cancel()
			<-shutdownCalled
			return http.ErrServerClosed
		}
		shutdown = func(*http.Server, context.Context) error {
			close(shutdownCalled)
			return errors.New("shutdown failed")
		}
		if err := serve(&http.Server{}); err == nil {
			t.Fatal("serve expected shutdown error")
		}
	})

	t.Run("shutdown then listen error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		shutdownCalled := make(chan struct{})
		notifyContext = func(context.Context, ...os.Signal) (context.Context, context.CancelFunc) {
			return ctx, cancel
		}
		listenAndServe = func(*http.Server) error {
			cancel()
			<-shutdownCalled
			return errors.New("listen error after shutdown")
		}
		shutdown = func(*http.Server, context.Context) error {
			close(shutdownCalled)
			return nil
		}
		if err := serve(&http.Server{}); err == nil {
			t.Fatal("serve expected listen error")
		}
	})
}

var _ = time.Second

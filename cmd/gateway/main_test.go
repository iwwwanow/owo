package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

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
	t.Cleanup(func() {
		getenv = oldGetenv
		logger = oldLogger
		exitFunc = oldExit
		listenAndServe = oldListen
		shutdown = oldShutdown
		notifyContext = oldNotify
		dial = oldDial
	})
}

func mapGetenv(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func TestDefaultRuntimeWrappers(t *testing.T) {
	if err := defaultListenAndServe(&http.Server{Addr: "127.0.0.1:-1"}); err == nil {
		t.Fatal("defaultListenAndServe with invalid port expected error")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := defaultShutdown(&http.Server{}, ctx); err != nil {
		t.Fatalf("defaultShutdown error: %v", err)
	}
}

func TestMainWiring(t *testing.T) {
	saveGlobals(t)
	logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	notifyContext = func(context.Context, ...os.Signal) (context.Context, context.CancelFunc) {
		return context.Background(), func() {}
	}

	t.Run("success with defaults", func(t *testing.T) {
		getenv = mapGetenv(map[string]string{
			"PORT":                  "8080",
			"STATIC_DIR":            t.TempDir(),
			"ADMIN_TOKEN":           "wiring-token",
			"OWO_DISABLED_FEATURES": "gateway.assets",
		})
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
			t.Fatal("ListenAndServe was not called")
		}
		if captured.Addr != ":8080" {
			t.Errorf("Addr = %q, want :8080", captured.Addr)
		}
		if captured.ReadHeaderTimeout != readHeaderTimeout ||
			captured.ReadTimeout != readTimeout ||
			captured.WriteTimeout != writeTimeout ||
			captured.IdleTimeout != idleTimeout {
			t.Errorf("timeouts = %v/%v/%v/%v", captured.ReadHeaderTimeout, captured.ReadTimeout, captured.WriteTimeout, captured.IdleTimeout)
		}
		if captured.Handler == nil {
			t.Fatal("Handler is nil")
		}
		for _, path := range []string{"/", "/assets/style.css", "/backup", "/cache/clear", "/robots.txt", "/sitemap.xml", "/plain.txt?static"} {
			rec := httptest.NewRecorder()
			captured.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusNotFound {
				t.Errorf("fail-closed %s status = %d, want 404", path, rec.Code)
			}
		}
	})

	t.Run("success with custom addresses", func(t *testing.T) {
		getenv = mapGetenv(map[string]string{
			"PORT":          "9090",
			"STATIC_DIR":    t.TempDir(),
			"CORE_ADDR":     "127.0.0.1:1",
			"RENDERER_ADDR": "127.0.0.1:2",
		})
		var captured *http.Server
		listenAndServe = func(srv *http.Server) error {
			captured = srv
			return nil
		}
		exitCode := -1
		exitFunc = func(code int) { exitCode = code }

		main()

		if exitCode != -1 || captured == nil {
			t.Fatalf("exit=%d captured=%v", exitCode, captured != nil)
		}
	})

	t.Run("config error", func(t *testing.T) {
		getenv = mapGetenv(map[string]string{"PORT": "not-a-port"})
		listenCalled := false
		listenAndServe = func(*http.Server) error {
			listenCalled = true
			return nil
		}
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }

		main()

		if exitCode != 1 {
			t.Fatalf("exit code = %d, want 1", exitCode)
		}
		if listenCalled {
			t.Fatal("ListenAndServe must not be called on config error")
		}
	})

	t.Run("disabled features error", func(t *testing.T) {
		getenv = mapGetenv(map[string]string{
			"PORT":                  "8080",
			"OWO_DISABLED_FEATURES": "unknown.feature",
		})
		listenCalled := false
		listenAndServe = func(*http.Server) error {
			listenCalled = true
			return nil
		}
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }

		main()

		if exitCode != 1 {
			t.Fatalf("exit code = %d, want 1", exitCode)
		}
		if listenCalled {
			t.Fatal("ListenAndServe must not be called on disabled features error")
		}
	})

	t.Run("core dial error", func(t *testing.T) {
		getenv = mapGetenv(map[string]string{"PORT": "8080"})
		dial = func(string) (*grpc.ClientConn, error) {
			return nil, errors.New("core dial failed")
		}
		listenCalled := false
		listenAndServe = func(*http.Server) error {
			listenCalled = true
			return nil
		}
		exitCode := 0
		exitFunc = func(code int) { exitCode = code }

		main()

		if exitCode != 1 || listenCalled {
			t.Fatalf("exit=%d listen=%v", exitCode, listenCalled)
		}
	})

	t.Run("renderer dial error", func(t *testing.T) {
		getenv = mapGetenv(map[string]string{"PORT": "8080"})
		calls := 0
		dial = func(addr string) (*grpc.ClientConn, error) {
			calls++
			if calls == 1 {
				return serviceclient.Dial(addr)
			}
			return nil, errors.New("renderer dial failed")
		}
		listenCalled := false
		listenAndServe = func(*http.Server) error {
			listenCalled = true
			return nil
		}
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

	t.Run("listen error", func(t *testing.T) {
		notifyContext = func(context.Context, ...os.Signal) (context.Context, context.CancelFunc) {
			return context.Background(), func() {}
		}
		done := make(chan struct{})
		listenAndServe = func(*http.Server) error {
			defer close(done)
			return errors.New("listen failed")
		}
		err := serve(&http.Server{})
		<-done
		if err == nil || err.Error() != "listen failed" {
			t.Fatalf("serve error = %v, want listen failed", err)
		}
	})

	canceledContext := func(t *testing.T, signals *[]os.Signal) context.Context {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		notifyContext = func(_ context.Context, got ...os.Signal) (context.Context, context.CancelFunc) {
			if signals != nil {
				*signals = append([]os.Signal(nil), got...)
			}
			return ctx, func() {}
		}
		return ctx
	}

	t.Run("shutdown success", func(t *testing.T) {
		var signals []os.Signal
		canceledContext(t, &signals)
		release := make(chan struct{})
		started := make(chan struct{})
		done := make(chan struct{})
		shutdownCalled := false

		listenAndServe = func(*http.Server) error {
			close(started)
			defer close(done)
			<-release
			return http.ErrServerClosed
		}
		shutdown = func(_ *http.Server, ctx context.Context) error {
			shutdownCalled = true
			if deadline, ok := ctx.Deadline(); !ok {
				t.Error("shutdown context has no deadline")
			} else if remaining := time.Until(deadline); remaining <= 0 || remaining > shutdownTimeout {
				t.Errorf("shutdown deadline in %v, want within %v", remaining, shutdownTimeout)
			}
			close(release)
			return nil
		}

		if err := serve(&http.Server{}); err != nil {
			t.Fatalf("serve error: %v", err)
		}
		<-started
		<-done
		if !shutdownCalled {
			t.Fatal("Shutdown was not called")
		}
		if len(signals) != 2 {
			t.Fatalf("signals = %v, want SIGINT and SIGTERM", signals)
		}
	})

	t.Run("shutdown error", func(t *testing.T) {
		canceledContext(t, nil)
		release := make(chan struct{})
		started := make(chan struct{})
		done := make(chan struct{})
		listenAndServe = func(*http.Server) error {
			close(started)
			defer close(done)
			<-release
			return http.ErrServerClosed
		}
		shutdown = func(*http.Server, context.Context) error {
			close(release)
			return errors.New("shutdown failed")
		}
		err := serve(&http.Server{})
		<-started
		<-done
		if err == nil || err.Error() != "shutdown failed" {
			t.Fatalf("serve error = %v, want shutdown failed", err)
		}
	})

	t.Run("shutdown then listen error", func(t *testing.T) {
		canceledContext(t, nil)
		release := make(chan struct{})
		started := make(chan struct{})
		done := make(chan struct{})
		listenAndServe = func(*http.Server) error {
			close(started)
			defer close(done)
			<-release
			return errors.New("listen failed after shutdown")
		}
		shutdown = func(*http.Server, context.Context) error {
			close(release)
			return nil
		}
		err := serve(&http.Server{})
		<-started
		<-done
		if err == nil || err.Error() != "listen failed after shutdown" {
			t.Fatalf("serve error = %v, want listen failed after shutdown", err)
		}
	})
}

package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func repoTemplatesDir(t *testing.T) string {
	t.Helper()

	dir, err := filepath.Abs(filepath.Join("..", "..", "web", "templates"))
	if err != nil {
		t.Fatalf("abs templates path: %v", err)
	}
	return dir
}

func saveGlobals(t *testing.T) {
	t.Helper()

	oldGetenv := getenv
	oldLogger := logger
	oldExit := exitFunc
	oldListen := listenAndServe
	oldShutdown := shutdown
	oldNotify := notifyContext
	t.Cleanup(func() {
		getenv = oldGetenv
		logger = oldLogger
		exitFunc = oldExit
		listenAndServe = oldListen
		shutdown = oldShutdown
		notifyContext = oldNotify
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

	t.Run("success", func(t *testing.T) {
		root := t.TempDir()
		uploads := filepath.Join(root, "uploads")
		static := filepath.Join(root, "static")
		cache := filepath.Join(root, "cache")
		for _, dir := range []string{uploads, static, cache} {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		writeTestFile(t, filepath.Join(uploads, "hello.txt"), "hello")
		writeTestFile(t, filepath.Join(static, "probe.css"), "probe")
		writeTestFile(t, filepath.Join(uploads, "photo.png"), "not used")

		getenv = mapGetenv(map[string]string{
			"PORT":          "8080",
			"PUBLIC_DIR":    uploads,
			"STATIC_DIR":    static,
			"CACHE_DIR":     cache,
			"TEMPLATES_DIR": repoTemplatesDir(t),
			"ADMIN_TOKEN":   "wiring-token",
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

		rec := httptest.NewRecorder()
		captured.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/probe.css", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "probe" {
			t.Errorf("static wiring = %d %q", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		captured.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/hello.txt?static", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "hello" {
			t.Errorf("uploads wiring = %d %q", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		captured.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "card-hello.txt") {
			t.Errorf("root page = %d %q", rec.Code, rec.Body.String())
		}

		rec = httptest.NewRecorder()
		captured.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/backup", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("unauthorized backup = %d, want 401", rec.Code)
		}
		req := httptest.NewRequest(http.MethodGet, "/backup", nil)
		req.Header.Set("Authorization", "Bearer wiring-token")
		rec = httptest.NewRecorder()
		captured.Handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("authorized backup = %d, want 200", rec.Code)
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

	t.Run("renderer error", func(t *testing.T) {
		root := t.TempDir()
		getenv = mapGetenv(map[string]string{
			"PORT":          "8080",
			"PUBLIC_DIR":    filepath.Join(root, "uploads"),
			"STATIC_DIR":    filepath.Join(root, "static"),
			"CACHE_DIR":     filepath.Join(root, "cache"),
			"TEMPLATES_DIR": filepath.Join(root, "missing-templates"),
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
			t.Fatal("ListenAndServe must not be called on renderer error")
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

func TestMainCacheCleanup(t *testing.T) {
	saveGlobals(t)
	logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	notifyContext = func(context.Context, ...os.Signal) (context.Context, context.CancelFunc) {
		return context.Background(), func() {}
	}

	root := t.TempDir()
	uploads := filepath.Join(root, "uploads")
	static := filepath.Join(root, "static")
	cache := filepath.Join(root, "cache")
	for _, dir := range []string{uploads, static, cache} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, filepath.Join(cache, "10x10", "photo.png"), "cached")

	getenv = mapGetenv(map[string]string{
		"PORT":                   "8080",
		"PUBLIC_DIR":             uploads,
		"STATIC_DIR":             static,
		"CACHE_DIR":              cache,
		"TEMPLATES_DIR":          repoTemplatesDir(t),
		"CACHE_CLEANUP_INTERVAL": "5ms",
	})

	listenAndServe = func(*http.Server) error {
		deadline := time.After(2 * time.Second)
		for {
			entries, err := os.ReadDir(cache)
			if err == nil && len(entries) == 0 {
				return nil
			}
			select {
			case <-deadline:
				return errors.New("cache was not cleaned")
			case <-time.After(5 * time.Millisecond):
			}
		}
	}
	exitCode := -1
	exitFunc = func(code int) { exitCode = code }

	main()

	if exitCode != -1 {
		t.Fatalf("exit code = %d, want no exit", exitCode)
	}
	entries, err := os.ReadDir(cache)
	if err != nil {
		t.Fatalf("read cache dir: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("cache entries after run = %v, want empty", entries)
	}
}

package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal"
)

func TestRecoveryMiddleware(t *testing.T) {
	t.Run("passes through", func(t *testing.T) {
		handler := recoveryMiddleware(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		})
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
			t.Fatalf("pass-through = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("recovers panic", func(t *testing.T) {
		handler := recoveryMiddleware(func(w http.ResponseWriter, r *http.Request) {
			panic("boom")
		})
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("recovered status = %d, want 500", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "internal server error") {
			t.Fatalf("recovered body = %q", rec.Body.String())
		}
	})
}

func TestMainWiring(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		oldRenderer, oldPort, oldLaunch, oldMux := newRenderer, getServerPort, launchServer, rootMux
		t.Cleanup(func() {
			newRenderer, getServerPort, launchServer, rootMux = oldRenderer, oldPort, oldLaunch, oldMux
		})

		mux := http.NewServeMux()
		rootMux = mux
		newRenderer = internal.NewRenderer
		getServerPort = func() int { return 8080 }
		launched := -1
		launchServer = func(port int) { launched = port }

		main()

		if launched != 8080 {
			t.Fatalf("launchServer port = %d, want 8080", launched)
		}
		_, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, "/", nil))
		if pattern != "/" {
			t.Fatalf("root handler pattern = %q, want /", pattern)
		}
	})

	t.Run("renderer error", func(t *testing.T) {
		oldRenderer, oldPort, oldLaunch, oldMux := newRenderer, getServerPort, launchServer, rootMux
		t.Cleanup(func() {
			newRenderer, getServerPort, launchServer, rootMux = oldRenderer, oldPort, oldLaunch, oldMux
		})

		rootMux = http.NewServeMux()
		newRenderer = func() (*internal.Renderer, error) {
			return nil, errors.New("boom")
		}
		getServerPort = func() int { return 8080 }
		launched := false
		launchServer = func(port int) { launched = true }

		main()

		if launched {
			t.Fatal("launchServer must not be called when renderer fails")
		}
	})
}

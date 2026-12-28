package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGatewayRecoveryMiddleware(t *testing.T) {
	t.Run("passes through", func(t *testing.T) {
		s := newFakeGateway(nil, nil, nil)
		handler := s.recoveryMiddleware(func(w http.ResponseWriter, r *http.Request) {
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
		s := newFakeGateway(nil, nil, nil)
		handler := s.recoveryMiddleware(func(w http.ResponseWriter, r *http.Request) {
			panic("boom")
		})
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("recovered status = %d, want 500", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Errorf("recovered Content-Type = %q", ct)
		}
		if !strings.Contains(rec.Body.String(), "500 Internal Server Error") {
			t.Errorf("recovered body = %q", rec.Body.String())
		}
	})

	t.Run("recovers panic after response started", func(t *testing.T) {
		s := newFakeGateway(nil, nil, nil)
		handler := s.recoveryMiddleware(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("partial"))
			panic("boom")
		})
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("recovered status = %d, want 200", rec.Code)
		}
		if rec.Body.String() != "partial" {
			t.Fatalf("recovered body = %q", rec.Body.String())
		}
	})

	t.Run("recovers panic after body write", func(t *testing.T) {
		s := newFakeGateway(nil, nil, nil)
		handler := s.recoveryMiddleware(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("partial"))
			panic("boom")
		})
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("recovered status = %d, want 200", rec.Code)
		}
		if rec.Body.String() != "partial" {
			t.Fatalf("recovered body = %q", rec.Body.String())
		}
	})

	t.Run("falls back to plain 500 when error page fails", func(t *testing.T) {
		rendererClient := &fakeRenderer{renderErrorPage: func(context.Context, int, string, string, string, string, string) (string, error) {
			return "", status.Error(codes.Internal, "render down")
		}}
		s := newFakeGateway(nil, nil, rendererClient)
		handler := s.recoveryMiddleware(func(w http.ResponseWriter, r *http.Request) {
			panic("boom")
		})
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("fallback status = %d, want 500", rec.Code)
		}
		if rec.Body.String() != "internal server error\n" {
			t.Fatalf("fallback body = %q", rec.Body.String())
		}
	})

	t.Run("falls back to 404 when error page feature unavailable", func(t *testing.T) {
		rendererClient := &fakeRenderer{renderErrorPage: func(context.Context, int, string, string, string, string, string) (string, error) {
			return "", status.Error(codes.FailedPrecondition, "inactive")
		}}
		s := newFakeGateway(nil, nil, rendererClient)
		handler := s.recoveryMiddleware(func(w http.ResponseWriter, r *http.Request) {
			panic("boom")
		})
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("fallback status = %d, want 404", rec.Code)
		}
	})
}

func TestGatewayRenderErrorPageDetails(t *testing.T) {
	var gotCode int
	var gotStatusText, gotMessage, gotPath, gotHost, gotBase string
	rendererClient := &fakeRenderer{renderErrorPage: func(_ context.Context, code int, statusText, message, path, host, baseURL string) (string, error) {
		gotCode = code
		gotStatusText = statusText
		gotMessage = message
		gotPath = path
		gotHost = host
		gotBase = baseURL
		return "<html>err</html>", nil
	}}
	s := New(Options{Features: activeFeatures(), Core: &fakeCore{}, Renderer: rendererClient, Logger: discardLogger()})
	req := httptest.NewRequest(http.MethodGet, "/missing", nil)
	req.Host = "example.test"
	rec := httptest.NewRecorder()
	s.renderErrorPage(rec, req, http.StatusNotFound, "/missing")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
	if gotCode != http.StatusNotFound || gotStatusText != "404 Not Found" || gotMessage != "Page not found." ||
		gotPath != "/missing" || gotHost != "example.test" || gotBase != "http://example.test" {
		t.Errorf("args = %d %q %q %q %q %q", gotCode, gotStatusText, gotMessage, gotPath, gotHost, gotBase)
	}

	rec = httptest.NewRecorder()
	s.renderErrorPage(rec, req, http.StatusInternalServerError, "")
	if gotStatusText != "500 Internal Server Error" || gotMessage != "Internal server error." {
		t.Errorf("500 args = %q %q", gotStatusText, gotMessage)
	}
}

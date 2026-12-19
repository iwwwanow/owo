package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewDefaultsLogger(t *testing.T) {
	s, _, _, _ := setupServerTest(t)
	withoutLogger := New(s.store, s.site, s.renderer, s.cache, s.staticDir, s.adminToken, s.backupMaxBytes, s.backupMaxFiles, nil)
	if withoutLogger.logger == nil {
		t.Fatal("New with nil logger should use default logger")
	}
}

func TestHandler(t *testing.T) {
	s, _, _, _ := setupServerTest(t)

	handler := s.Handler()
	mux, ok := handler.(*http.ServeMux)
	if !ok {
		t.Fatalf("Handler() = %T, want *http.ServeMux", handler)
	}
	_, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, "/", nil))
	if pattern != "/" {
		t.Fatalf("root handler pattern = %q, want /", pattern)
	}
}

func TestRecoveryMiddleware(t *testing.T) {
	s, _, _, _ := setupServerTest(t)

	t.Run("passes through", func(t *testing.T) {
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
		handler := s.recoveryMiddleware(func(w http.ResponseWriter, r *http.Request) {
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

func TestResourceRoutes(t *testing.T) {
	s, uploads, static, cache := setupServerTest(t)
	process := s.Handler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/page", nil)
	req.Host = "my.host:8080"
	process.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /page status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("GET /page Content-Type = %q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"<h5>my.host:8080</h5>",
		`<h1 id="page">Page</h1>`,
		"/page/.meta/index.css?static",
		"/page/.meta/index.js?static",
		"card-page-child.txt",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET /page body missing %q\n%s", want, body)
		}
	}

	rec = httptest.NewRecorder()
	process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "card-plain.txt") {
		t.Errorf("GET / body missing card-plain.txt\n%s", rec.Body.String())
	}

	// Handler render error maps to 500.
	badTemplates := t.TempDir()
	writeTemplateSet(t, badTemplates, map[string]string{
		"index.html.tmpl": "{{ .MissingField }}",
	})
	badServer := newTestServer(t, uploads, static, cache, badTemplates)
	rec = httptest.NewRecorder()
	badServer.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/page", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("render error status = %d, want 500", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "MissingField") {
		t.Errorf("render error body = %q", rec.Body.String())
	}
}

func TestTraversalPathsRejected(t *testing.T) {
	s, _, _, _ := setupServerTest(t)

	cases := []struct {
		name  string
		path  string
		query string
	}{
		{"resource path", "/../outside", ""},
		{"static upload path", "/../outside", "static"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.URL.Path = tc.path
			req.URL.RawQuery = tc.query
			rec := httptest.NewRecorder()
			s.processRequest(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404", rec.Code)
			}
		})
	}
}

func TestRedirects(t *testing.T) {
	s, _, _, _ := setupServerTest(t)
	process := s.Handler()

	cases := []struct {
		path     string
		location string
	}{
		{"/linked", "/Tsel/fail%20one.jpg"},
		{"/internal.link", "/Tsel/fail%20one.jpg"},
		{"/external-https.link", "https://example.com/path?x=1"},
		{"/external-http.link", "http://example.com/x"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusFound {
			t.Errorf("%s status = %d, want 302", tc.path, rec.Code)
			continue
		}
		if loc := rec.Header().Get("Location"); loc != tc.location {
			t.Errorf("%s Location = %q, want %q", tc.path, loc, tc.location)
		}
	}

	rec := httptest.NewRecorder()
	process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/empty.link", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("empty link status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "<h5>example.com</h5>") {
		t.Errorf("empty link body = %s", rec.Body.String())
	}
}

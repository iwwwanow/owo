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
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = "my.host:8080"
		handler(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("recovered status = %d, want 500", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Errorf("recovered Content-Type = %q", ct)
		}
		body := rec.Body.String()
		for _, want := range []string{
			`<h1 id="error-500">500 Internal Server Error</h1>`,
			`<h5>my.host:8080</h5>`,
			`href="/"`,
			`<footer class="grid footer">`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("recovered body missing %q\n%s", want, body)
			}
		}
		if strings.Contains(body, "boom") {
			t.Errorf("recovered body leaked panic details: %q", body)
		}
	})

	t.Run("recovers panic after response started", func(t *testing.T) {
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
			t.Fatalf("recovered body = %q, want partial", rec.Body.String())
		}
	})

	t.Run("recovers panic after body write", func(t *testing.T) {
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
			t.Fatalf("recovered body = %q, want partial", rec.Body.String())
		}
	})

	t.Run("falls back to plain 500 when error page fails", func(t *testing.T) {
		_, uploads, static, cache := setupServerTest(t)
		badTemplates := t.TempDir()
		writeTemplateSet(t, badTemplates, map[string]string{
			"pages/error.page.html.tmpl": `{{ define "error_page" }}{{ .MissingField }}{{ end }}`,
		})
		badServer := newTestServer(t, uploads, static, cache, badTemplates)
		handler := badServer.recoveryMiddleware(func(w http.ResponseWriter, r *http.Request) {
			panic("boom")
		})
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("fallback status = %d, want 500", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
			t.Errorf("fallback Content-Type = %q", ct)
		}
		if rec.Body.String() != "internal server error\n" {
			t.Fatalf("fallback body = %q", rec.Body.String())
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

	// Handler render error maps to 500 HTML without leaking the error text.
	badTemplates := t.TempDir()
	writeTemplateSet(t, badTemplates, map[string]string{
		"index.html.tmpl":            "{{ .MissingField }}",
		"pages/error.page.html.tmpl": `{{ define "error_page" }}<h1 id="error-{{ .StatusCode }}">{{ .StatusText }}</h1>{{ end }}`,
	})
	badServer := newTestServer(t, uploads, static, cache, badTemplates)
	rec = httptest.NewRecorder()
	badServer.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/page", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("render error status = %d, want 500", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("render error Content-Type = %q", ct)
	}
	if body := rec.Body.String(); !strings.Contains(body, `<h1 id="error-500">500 Internal Server Error</h1>`) {
		t.Errorf("render error body = %q", body)
	} else if strings.Contains(body, "MissingField") {
		t.Errorf("render error body leaked error text = %q", body)
	}

	// Missing resource returns 404 HTML in the shared layout.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/missing", nil)
	req.Host = "my.host:8080"
	process.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing resource status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("missing resource Content-Type = %q", ct)
	}
	body = rec.Body.String()
	for _, want := range []string{
		`<h1 id="error-404">404 Not Found</h1>`,
		`<h5>my.host:8080</h5>`,
		`<header class="grid header">`,
		`<footer class="grid footer">`,
		`<code>/missing</code>`,
		`href="/"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing resource body missing %q\n%s", want, body)
		}
	}

	// Requested 404 path is HTML-escaped.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.URL.Path = `/<script>alert(1)</script>`
	process.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("escaped path status = %d, want 404", rec.Code)
	}
	body = rec.Body.String()
	if !strings.Contains(body, `&lt;script&gt;alert(1)&lt;/script&gt;`) {
		t.Errorf("escaped path missing from body\n%s", body)
	}
	if strings.Contains(body, `<script>alert(1)</script>`) {
		t.Errorf("unescaped path in body\n%s", body)
	}

	// Missing .link resource returns 404 HTML.
	rec = httptest.NewRecorder()
	process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing.link", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing link status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("missing link Content-Type = %q", ct)
	}

	// ?static traversal stays plain 404.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.URL.Path = "/../outside"
	req.URL.RawQuery = "static"
	s.processRequest(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("static traversal status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("static traversal Content-Type = %q", ct)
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
			wantType := "text/plain; charset=utf-8"
			if tc.query == "" {
				wantType = "text/html; charset=utf-8"
			}
			if ct := rec.Header().Get("Content-Type"); ct != wantType {
				t.Errorf("Content-Type = %q, want %q", ct, wantType)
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

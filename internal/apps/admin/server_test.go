package admin

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

func TestStaticAndSecurityHeaders(t *testing.T) {
	backend := &stubBackend{}
	server := newTestServer(t, backend, activeFeatureSource(), nil)
	handler := server.Handler()

	t.Run("index and assets", func(t *testing.T) {
		resp := doRequest(t, handler, http.MethodGet, "/", nil, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET / = %d", resp.StatusCode)
		}
		if body := responseBody(t, resp); body != "<html>admin</html>" {
			t.Errorf("body = %q", body)
		}
		csp := resp.Header.Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'self'", "frame-src https://preview.example", "frame-ancestors 'none'", "base-uri 'self'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("CSP missing %q: %q", want, csp)
			}
		}
		if strings.Contains(csp, "unsafe-eval") {
			t.Errorf("CSP must not include unsafe-eval: %q", csp)
		}
		if resp.Header.Get("X-Content-Type-Options") != "nosniff" || resp.Header.Get("Referrer-Policy") != "same-origin" {
			t.Errorf("security headers = %v", resp.Header)
		}
		if resp.Header.Get("Cache-Control") != "no-cache" {
			t.Errorf("index cache = %q", resp.Header.Get("Cache-Control"))
		}

		resp = doRequest(t, handler, http.MethodGet, "/assets/app.js", nil, nil)
		if resp.StatusCode != http.StatusOK || responseBody(t, resp) != "console.log(1)" {
			t.Fatalf("asset status = %d", resp.StatusCode)
		}
		if resp.Header.Get("Cache-Control") != "public, max-age=31536000, immutable" {
			t.Errorf("asset cache = %q", resp.Header.Get("Cache-Control"))
		}
		resp = doRequest(t, handler, http.MethodHead, "/assets/app.js", nil, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("HEAD asset = %d", resp.StatusCode)
		}
	})

	t.Run("spa fallback and missing assets", func(t *testing.T) {
		resp := doRequest(t, handler, http.MethodGet, "/files/some/page", nil, nil)
		if resp.StatusCode != http.StatusOK || responseBody(t, resp) != "<html>admin</html>" {
			t.Fatalf("fallback status = %d", resp.StatusCode)
		}
		resp = doRequest(t, handler, http.MethodGet, "/assets/missing.js", nil, nil)
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("missing asset = %d", resp.StatusCode)
		}
	})

	t.Run("method, backslash, nul and bad static layout", func(t *testing.T) {
		resp := doRequest(t, handler, http.MethodPost, "/", nil, map[string]string{"Origin": "https://admin.example"})
		if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != "GET, HEAD" {
			t.Fatalf("POST / = %d allow=%q", resp.StatusCode, resp.Header.Get("Allow"))
		}
		for _, target := range []string{"/a%5Cb", "/a%00b"} {
			resp = doRequest(t, handler, http.MethodGet, target, nil, nil)
			if resp.StatusCode != http.StatusNotFound {
				t.Errorf("%s status = %d, want 404", target, resp.StatusCode)
			}
		}
	})

	t.Run("static edge cases", func(t *testing.T) {
		dir := t.TempDir()
		writeStaticFile(t, filepath.Join(dir, "index.html"), "index")
		writeStaticFile(t, filepath.Join(dir, "assets", "inner.txt"), "inner")
		if err := os.Symlink("inner.txt", filepath.Join(dir, "assets", "inside.link")); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(t.TempDir(), "outside.txt")
		writeStaticFile(t, outside, "secret")
		if err := os.Symlink(outside, filepath.Join(dir, "assets", "outside.link")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("missing", filepath.Join(dir, "assets", "broken.link")); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(dir, "assets", "subdir"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("subdir", filepath.Join(dir, "assets", "dirlink")); err != nil {
			t.Fatal(err)
		}
		unreadable := filepath.Join(dir, "assets", "unreadable.txt")
		writeStaticFile(t, unreadable, "no")
		if err := os.Chmod(unreadable, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(unreadable, 0o600) })
		edge := newTestServer(t, &stubBackend{}, activeFeatureSource(), func(o *Options) { o.StaticDir = dir })
		edgeHandler := edge.Handler()

		if resp := doRequest(t, edgeHandler, http.MethodGet, "/assets/inside.link", nil, nil); resp.StatusCode != http.StatusOK || responseBody(t, resp) != "inner" {
			t.Errorf("inside symlink status = %d", resp.StatusCode)
		}
		for _, target := range []string{"/assets/outside.link", "/assets/broken.link", "/assets/subdir", "/assets/dirlink", "/assets/unreadable.txt"} {
			if resp := doRequest(t, edgeHandler, http.MethodGet, target, nil, nil); resp.StatusCode != http.StatusNotFound {
				t.Errorf("%s status = %d, want 404", target, resp.StatusCode)
			}
		}

		emptyDir := newTestServer(t, &stubBackend{}, activeFeatureSource(), func(o *Options) { o.StaticDir = t.TempDir() })
		if resp := doRequest(t, emptyDir.Handler(), http.MethodGet, "/", nil, nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("empty static root status = %d", resp.StatusCode)
		}
		missingDir := newTestServer(t, &stubBackend{}, activeFeatureSource(), func(o *Options) { o.StaticDir = filepath.Join(t.TempDir(), "missing") })
		if resp := doRequest(t, missingDir.Handler(), http.MethodGet, "/", nil, nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("missing static root status = %d", resp.StatusCode)
		}
		noDir := newTestServer(t, &stubBackend{}, activeFeatureSource(), func(o *Options) { o.StaticDir = "" })
		if resp := doRequest(t, noDir.Handler(), http.MethodGet, "/", nil, nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("empty StaticDir status = %d", resp.StatusCode)
		}
		// A symlinked static root is resolved and confined to the real root.
		linkedRoot := filepath.Join(t.TempDir(), "static-link")
		if err := os.Symlink(dir, linkedRoot); err != nil {
			t.Fatal(err)
		}
		symlinkRoot := newTestServer(t, &stubBackend{}, activeFeatureSource(), func(o *Options) { o.StaticDir = linkedRoot })
		if resp := doRequest(t, symlinkRoot.Handler(), http.MethodGet, "/", nil, nil); resp.StatusCode != http.StatusOK {
			t.Errorf("symlinked static root status = %d", resp.StatusCode)
		}
	})
}

func writeStaticFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestNewDefaults(t *testing.T) {
	server := New(Options{})
	if server.logger == nil || server.maxEditBytes != 2<<20 || server.maxUploadBytes != 1<<30 || server.httpClient == nil {
		t.Fatalf("defaults not applied: logger=%v maxEdits=%d maxUpload=%d client=%v", server.logger != nil, server.maxEditBytes, server.maxUploadBytes, server.httpClient != nil)
	}
	if !withinStaticRoot("/", "/any/file") {
		t.Error("withinStaticRoot root slash")
	}
}

func TestHealthAndAPISecurity(t *testing.T) {
	backend := &stubBackend{list: func(context.Context, string) ([]FileEntry, error) { return nil, nil }}
	features := activeFeatureSource()
	server := newTestServer(t, backend, features, nil)
	handler := server.Handler()

	resp := doRequest(t, handler, http.MethodGet, "/api/health", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", resp.StatusCode)
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("API Cache-Control = %q", resp.Header.Get("Cache-Control"))
	}
	body := decodeJSONMap(t, resp)
	if body["status"] != "ok" {
		t.Errorf("health = %v", body)
	}

	features.statuses = map[string]domain.FeatureStatus{
		domain.FeatureAdminPanel: {ID: domain.FeatureAdminPanel, State: domain.FeatureStateActive, Enabled: true},
		domain.FeatureAdminExtensions: {ID: domain.FeatureAdminExtensions, State: domain.FeatureStateInactive,
			Reason: domain.FeatureReasonDependencyInactive + ": gateway.extensions"},
	}
	resp = doRequest(t, handler, http.MethodGet, "/api/health", nil, nil)
	body = decodeJSONMap(t, resp)
	if body["status"] != "degraded" {
		t.Errorf("degraded health = %v", body)
	}

	features.statuses = nil
	features.err = errors.New("core down")
	resp = doRequest(t, handler, http.MethodGet, "/api/health", nil, nil)
	body = decodeJSONMap(t, resp)
	if body["status"] != "degraded" {
		t.Errorf("error health = %v", body)
	}
	features.err = nil

	resp = doRequest(t, handler, http.MethodPost, "/api/health", strings.NewReader(""), map[string]string{"Origin": "https://admin.example"})
	if resp.StatusCode != http.StatusMethodNotAllowed || resp.Header.Get("Allow") != http.MethodGet {
		t.Fatalf("POST health = %d allow=%q", resp.StatusCode, resp.Header.Get("Allow"))
	}
	resp = doRequest(t, handler, http.MethodGet, "/api/unknown", nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown api = %d", resp.StatusCode)
	}
}

func TestSameOriginForMutations(t *testing.T) {
	backend := &stubBackend{mkdir: func(context.Context, string) error { return nil }}
	handler := newTestServer(t, backend, activeFeatureSource(), nil).Handler()
	body := func() *strings.Reader { return strings.NewReader(`{"path":"dir"}`) }

	cases := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"matching origin", map[string]string{"Origin": "https://admin.example"}, http.StatusCreated},
		{"wrong origin", map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		{"missing both", nil, http.StatusForbidden},
		{"sec fetch same origin", map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusCreated},
		{"sec fetch cross site", map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"origin wins over sec fetch", map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "same-origin"}, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := doRequest(t, handler, http.MethodPost, "/api/files/mkdir", body(), tc.headers)
			if resp.StatusCode != tc.want {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.want)
			}
		})
	}
}

func TestFeatureGatingAllRoutes(t *testing.T) {
	backend := &stubBackend{}
	inactive := &featureSourceStub{statuses: map[string]domain.FeatureStatus{
		domain.FeatureAdminPanel:      {ID: domain.FeatureAdminPanel, State: domain.FeatureStateInactive},
		domain.FeatureAdminExtensions: {ID: domain.FeatureAdminExtensions, State: domain.FeatureStateInactive},
	}}
	handler := newTestServer(t, backend, inactive, nil).Handler()
	origin := map[string]string{"Origin": "https://admin.example"}
	cases := []struct {
		method string
		target string
		body   string
		header map[string]string
	}{
		{http.MethodGet, "/api/files", "", nil},
		{http.MethodDelete, "/api/files?path=x", "", origin},
		{http.MethodGet, "/api/files/stat?path=x", "", nil},
		{http.MethodGet, "/api/file?path=x", "", nil},
		{http.MethodPut, "/api/file?path=x", `{}`, origin},
		{http.MethodPost, "/api/files/create", `{}`, origin},
		{http.MethodPost, "/api/files/mkdir", `{}`, origin},
		{http.MethodPost, "/api/files/rename", `{}`, origin},
		{http.MethodPost, "/api/files/upload?path=x", "", origin},
		{http.MethodGet, "/api/files/download?path=x", "", nil},
		{http.MethodPost, "/api/files/symlink", `{}`, origin},
		{http.MethodDelete, "/api/files/symlink?path=x", "", origin},
		{http.MethodGet, "/api/preview?path=x", "", nil},
		{http.MethodGet, "/api/backup", "", nil},
		{http.MethodPost, "/api/cache/clear", "", origin},
		{http.MethodGet, "/api/extensions", "", nil},
	}
	for _, tc := range cases {
		resp := doRequest(t, handler, tc.method, tc.target, strings.NewReader(tc.body), tc.header)
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("%s %s status = %d, want 503", tc.method, tc.target, resp.StatusCode)
		}
	}

	// Feature lookup error branch.
	featuresErr := &featureSourceStub{err: errors.New("core down")}
	resp := doRequest(t, newTestServer(t, backend, featuresErr, nil).Handler(), http.MethodGet, "/api/files", nil, nil)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("feature error status = %d", resp.StatusCode)
	}

	// Empty admin token fail-closed for proxy routes.
	noToken := newTestServer(t, backend, activeFeatureSource(), func(o *Options) { o.AdminToken = "" })
	noTokenHandler := noToken.Handler()
	for _, tc := range []struct {
		method, target string
		header         map[string]string
	}{
		{http.MethodGet, "/api/extensions", nil},
		{http.MethodGet, "/api/backup", nil},
		{http.MethodPost, "/api/cache/clear", origin},
	} {
		resp = doRequest(t, noTokenHandler, tc.method, tc.target, nil, tc.header)
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("no token %s %s = %d", tc.method, tc.target, resp.StatusCode)
		}
	}
}

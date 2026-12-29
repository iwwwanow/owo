package admin

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type upstreamCapture struct {
	method  string
	uri     string
	body    string
	headers http.Header
}

func newCaptureServer(t *testing.T, status int, body string) (*httptest.Server, *upstreamCapture) {
	t.Helper()
	capture := &upstreamCapture{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		capture.method = r.Method
		capture.uri = r.RequestURI
		capture.body = string(data)
		capture.headers = r.Header.Clone()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="x.zip"`)
		w.Header().Set("Allow", "GET, POST")
		w.Header().Set("WWW-Authenticate", "Bearer")
		w.Header().Set("Retry-After", "5")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server, capture
}

func TestExtensionsProxy(t *testing.T) {
	upstream, capture := newCaptureServer(t, http.StatusOK, `{"ok":true}`)
	server := newTestServer(t, &stubBackend{}, activeFeatureSource(), func(o *Options) {
		o.GatewayURL = upstream.URL
		o.AdminToken = "gateway-secret-token"
	})
	handler := server.Handler()

	resp := doRequest(t, handler, http.MethodGet, "/api/extensions?x=1", nil, nil)
	if resp.StatusCode != http.StatusOK || responseBody(t, resp) != `{"ok":true}` {
		t.Fatalf("extensions proxy status=%d", resp.StatusCode)
	}
	if capture.method != http.MethodGet || capture.uri != "/admin/extensions?x=1" {
		t.Errorf("upstream = %s %s", capture.method, capture.uri)
	}
	if capture.headers.Get("Authorization") != "Bearer gateway-secret-token" {
		t.Errorf("upstream auth = %q", capture.headers.Get("Authorization"))
	}
	if resp.Header.Get("Content-Type") != "application/json" ||
		resp.Header.Get("Content-Disposition") != `attachment; filename="x.zip"` ||
		resp.Header.Get("Allow") != "GET, POST" || resp.Header.Get("WWW-Authenticate") != "Bearer" ||
		resp.Header.Get("Retry-After") != "5" {
		t.Errorf("proxied headers = %v", resp.Header)
	}
	if resp.Header.Get("Content-Security-Policy") == "" || resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("admin security headers missing: %v", resp.Header)
	}
	if strings.Contains(responseBody(t, resp), "gateway-secret-token") {
		t.Error("admin token leaked in response")
	}

	// Mutating proxy request forwards method, body, content type and auth.
	resp = doRequest(t, handler, http.MethodPost, "/api/extensions/install",
		strings.NewReader(`{"path":"demo"}`),
		map[string]string{"Origin": "https://admin.example", "Content-Type": "application/json", "Accept": "application/json"})
	if resp.StatusCode != http.StatusOK || capture.method != http.MethodPost || capture.uri != "/admin/extensions/install" ||
		capture.body != `{"path":"demo"}` || capture.headers.Get("Content-Type") != "application/json" ||
		capture.headers.Get("Accept") != "application/json" {
		t.Errorf("install proxy method=%s uri=%s body=%q headers=%v", capture.method, capture.uri, capture.body, capture.headers)
	}

	// Escaped paths are forwarded as-is.
	escapedCases := []struct {
		target string
		want   string
	}{
		{"/api/extensions/item/a%2fb", "/admin/extensions/item/a%2fb"},
		{"/api/extensions/item/a%2e%2eb", "/admin/extensions/item/a%2e%2eb"},
		{"/api/extensions/item/a%5Cb", "/admin/extensions/item/a%5Cb"},
		{"/api/extensions/item/a%00b", "/admin/extensions/item/a%00b"},
		{"/api/extensions/item/a%20b?q=%2f", "/admin/extensions/item/a%20b?q=%2f"},
	}
	for _, tc := range escapedCases {
		doRequest(t, handler, http.MethodGet, tc.target, nil, nil)
		if capture.uri != tc.want {
			t.Errorf("escaped %s -> %s, want %s", tc.target, capture.uri, tc.want)
		}
	}

	// Upstream error status and headers pass through.
	errUpstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", "GET")
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	defer errUpstream.Close()
	errServer := newTestServer(t, &stubBackend{}, activeFeatureSource(), func(o *Options) {
		o.GatewayURL = errUpstream.URL
	})
	resp = doRequest(t, errServer.Handler(), http.MethodGet, "/api/extensions", nil, nil)
	if resp.StatusCode != http.StatusUnauthorized || resp.Header.Get("Allow") != "GET" || resp.Header.Get("WWW-Authenticate") != "Bearer" {
		t.Errorf("upstream error proxy = %d headers=%v", resp.StatusCode, resp.Header)
	}

	// Request construction failure and connection failure.
	badGateway := newTestServer(t, &stubBackend{}, activeFeatureSource(), func(o *Options) { o.GatewayURL = "://bad" })
	resp = doRequest(t, badGateway.Handler(), http.MethodGet, "/api/extensions", nil, nil)
	if resp.StatusCode != http.StatusBadGateway {
		t.Errorf("bad gateway url status = %d", resp.StatusCode)
	}
	down := newTestServer(t, &stubBackend{}, activeFeatureSource(), func(o *Options) { o.GatewayURL = "http://127.0.0.1:1" })
	resp = doRequest(t, down.Handler(), http.MethodGet, "/api/extensions", nil, nil)
	if resp.StatusCode != http.StatusBadGateway {
		t.Errorf("gateway down status = %d", resp.StatusCode)
	}

	// Stream copy error is handled without panicking.
	streamUpstream, _ := newCaptureServer(t, http.StatusOK, "streamed body")
	streamServer := newTestServer(t, &stubBackend{}, activeFeatureSource(), func(o *Options) { o.GatewayURL = streamUpstream.URL })
	request := httptest.NewRequest(http.MethodGet, "/api/extensions", nil)
	streamServer.Handler().ServeHTTP(&failingHeaderWriter{header: http.Header{}}, request)
}

func TestBackupAndCacheProxy(t *testing.T) {
	upstream, capture := newCaptureServer(t, http.StatusOK, "backup-bytes")
	handler := newTestServer(t, &stubBackend{}, activeFeatureSource(), func(o *Options) {
		o.GatewayURL = upstream.URL
	}).Handler()

	resp := doRequest(t, handler, http.MethodGet, "/api/backup", nil, nil)
	if resp.StatusCode != http.StatusOK || capture.method != http.MethodGet || capture.uri != "/backup" {
		t.Fatalf("backup proxy status=%d method=%s uri=%s", resp.StatusCode, capture.method, capture.uri)
	}
	if capture.headers.Get("Authorization") != "Bearer gateway-secret-token" {
		t.Errorf("backup auth = %q", capture.headers.Get("Authorization"))
	}
	resp = doRequest(t, handler, http.MethodGet, "/api/backup/uploads?x=1", nil, nil)
	if resp.StatusCode != http.StatusOK || capture.uri != "/backup/uploads?x=1" {
		t.Errorf("backup uploads uri = %s", capture.uri)
	}

	resp = doRequest(t, handler, http.MethodPost, "/api/cache/clear", strings.NewReader(""),
		map[string]string{"Origin": "https://admin.example"})
	if resp.StatusCode != http.StatusOK || capture.method != http.MethodPost || capture.uri != "/cache/clear" {
		t.Fatalf("cache proxy status=%d method=%s uri=%s", resp.StatusCode, capture.method, capture.uri)
	}

	// Proxy errors for backup and cache.
	bad := newTestServer(t, &stubBackend{}, activeFeatureSource(), func(o *Options) { o.GatewayURL = "://bad" }).Handler()
	if resp := doRequest(t, bad, http.MethodGet, "/api/backup", nil, nil); resp.StatusCode != http.StatusBadGateway {
		t.Errorf("backup bad gateway = %d", resp.StatusCode)
	}
	if resp := doRequest(t, bad, http.MethodPost, "/api/cache/clear", nil, map[string]string{"Origin": "https://admin.example"}); resp.StatusCode != http.StatusBadGateway {
		t.Errorf("cache bad gateway = %d", resp.StatusCode)
	}
}

// Ensure the proxy client is not accidentally given a short total timeout and
// that long operations extend deadlines.
func TestProxyDeadlineExtension(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer upstream.Close()
	server := newTestServer(t, &stubBackend{}, activeFeatureSource(), func(o *Options) {
		o.GatewayURL = upstream.URL
		o.HTTPClient = &http.Client{Timeout: 30 * time.Second}
	})
	recorder := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	request := httptest.NewRequest(http.MethodGet, "/api/extensions", nil)
	server.Handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || recorder.writeCalls == 0 {
		t.Fatalf("proxy deadline extension code=%d calls=%d", recorder.Code, recorder.writeCalls)
	}
}

var _ = context.Background
var _ = errors.New

package gateway

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGatewaySEORoutes(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	process := stack.server.Handler()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/robots.txt", nil)
	req.Host = "example.test"
	process.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("robots status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("robots Content-Type = %q", ct)
	}
	wantRobots := "User-agent: *\nAllow: /\nSitemap: http://example.test/sitemap.xml\n"
	if rec.Body.String() != wantRobots {
		t.Errorf("robots = %q, want %q", rec.Body.String(), wantRobots)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil)
	req.Host = "example.test"
	process.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("sitemap status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/xml; charset=utf-8" {
		t.Errorf("sitemap Content-Type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "<loc>http://example.test/page</loc>") {
		t.Errorf("sitemap body missing page loc: %s", rec.Body.String())
	}

	for _, route := range []string{"/robots.txt", "/sitemap.xml"} {
		rec := httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, route, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("HEAD %s status = %d, want 200", route, rec.Code)
		}
		rec = httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, route, nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s status = %d, want 405", route, rec.Code)
		}
		if allow := rec.Header().Get("Allow"); allow != "GET, HEAD" {
			t.Errorf("POST %s Allow = %q", route, allow)
		}
	}
}

func TestGatewayBaseURL(t *testing.T) {
	cases := []struct {
		name      string
		publicURL string
		mutate    func(r *http.Request)
		want      string
	}{
		{
			name:   "host",
			mutate: func(r *http.Request) { r.Host = "example.test" },
			want:   "http://example.test",
		},
		{
			name: "tls",
			mutate: func(r *http.Request) {
				r.Host = "example.test"
				r.TLS = &tls.ConnectionState{}
			},
			want: "https://example.test",
		},
		{
			name: "forwarded https",
			mutate: func(r *http.Request) {
				r.Host = "example.test"
				r.Header.Set("X-Forwarded-Proto", " HTTPS , http")
			},
			want: "https://example.test",
		},
		{
			name: "forwarded invalid",
			mutate: func(r *http.Request) {
				r.Host = "example.test"
				r.Header.Set("X-Forwarded-Proto", "ftp")
			},
			want: "http://example.test",
		},
		{
			name: "forwarded empty",
			mutate: func(r *http.Request) {
				r.Host = "example.test"
				r.Header.Set("X-Forwarded-Proto", " ")
			},
			want: "http://example.test",
		},
		{
			name:      "public url",
			publicURL: "https://public.example/",
			mutate:    func(r *http.Request) { r.Host = "example.test" },
			want:      "https://public.example",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rendererClient := &fakeRenderer{renderRobots: func(_ context.Context, baseURL string) (string, error) {
				return baseURL, nil
			}}
			s := New(Options{Features: activeFeatures(), Core: &fakeCore{}, Renderer: rendererClient, Logger: discardLogger(), PublicURL: tc.publicURL})
			req := httptest.NewRequest(http.MethodGet, "/robots.txt", nil)
			tc.mutate(req)
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || rec.Body.String() != tc.want {
				t.Fatalf("base URL = %d %q, want %q", rec.Code, rec.Body.String(), tc.want)
			}
		})
	}
}

func activeFeatures() FeatureSource {
	return featureSourceFunc(func(id string) (domain.FeatureStatus, bool, error) {
		return domain.FeatureStatus{ID: id, State: domain.FeatureStateActive}, true, nil
	})
}

func TestGatewaySEORouteErrors(t *testing.T) {
	cases := []struct {
		name     string
		core     *fakeCore
		renderer *fakeRenderer
		path     string
		wantCode int
		wantBody string
	}{
		{
			name: "robots failed precondition",
			renderer: &fakeRenderer{renderRobots: func(context.Context, string) (string, error) {
				return "", status.Error(codes.FailedPrecondition, "inactive")
			}},
			path:     "/robots.txt",
			wantCode: http.StatusNotFound,
			wantBody: "404 page not found",
		},
		{
			name:     "robots internal",
			renderer: &fakeRenderer{renderRobots: func(context.Context, string) (string, error) { return "", status.Error(codes.Internal, "boom") }},
			path:     "/robots.txt",
			wantCode: http.StatusInternalServerError,
			wantBody: "Internal Server Error",
		},
		{
			name: "sitemap list failed precondition",
			core: &fakeCore{listSitemapEntries: func(context.Context) ([]domain.SitemapEntry, error) {
				return nil, status.Error(codes.FailedPrecondition, "inactive")
			}},
			path:     "/sitemap.xml",
			wantCode: http.StatusNotFound,
			wantBody: "404 page not found",
		},
		{
			name:     "sitemap list internal",
			core:     &fakeCore{listSitemapEntries: func(context.Context) ([]domain.SitemapEntry, error) { return nil, status.Error(codes.Internal, "boom") }},
			path:     "/sitemap.xml",
			wantCode: http.StatusInternalServerError,
			wantBody: "Internal Server Error",
		},
		{
			name: "sitemap render failed precondition",
			core: &fakeCore{listSitemapEntries: func(context.Context) ([]domain.SitemapEntry, error) { return nil, nil }},
			renderer: &fakeRenderer{renderSitemap: func(context.Context, []domain.SitemapEntry, string) (string, error) {
				return "", status.Error(codes.FailedPrecondition, "inactive")
			}},
			path:     "/sitemap.xml",
			wantCode: http.StatusNotFound,
			wantBody: "404 page not found",
		},
		{
			name: "sitemap render internal",
			core: &fakeCore{listSitemapEntries: func(context.Context) ([]domain.SitemapEntry, error) { return nil, nil }},
			renderer: &fakeRenderer{renderSitemap: func(context.Context, []domain.SitemapEntry, string) (string, error) {
				return "", status.Error(codes.Internal, "boom")
			}},
			path:     "/sitemap.xml",
			wantCode: http.StatusInternalServerError,
			wantBody: "Internal Server Error",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newFakeGateway(nil, tc.core, tc.renderer)
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantCode, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Errorf("body = %q, want contains %q", rec.Body.String(), tc.wantBody)
			}
		})
	}
}

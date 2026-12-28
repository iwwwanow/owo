package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

func TestGatewayFeatureStatusBranches(t *testing.T) {
	cases := []struct {
		name     string
		features FeatureSource
		wantCode int
	}{
		{
			name: "status error",
			features: featureSourceFunc(func(string) (domain.FeatureStatus, bool, error) {
				return domain.FeatureStatus{}, false, errors.New("core down")
			}),
			wantCode: http.StatusNotFound,
		},
		{
			name: "missing status",
			features: featureSourceFunc(func(string) (domain.FeatureStatus, bool, error) {
				return domain.FeatureStatus{}, false, nil
			}),
			wantCode: http.StatusNotFound,
		},
		{
			name: "inactive empty reason",
			features: featureSourceFunc(func(id string) (domain.FeatureStatus, bool, error) {
				return domain.FeatureStatus{ID: id, State: domain.FeatureStateInactive}, true, nil
			}),
			wantCode: http.StatusNotFound,
		},
		{
			name: "inactive reason",
			features: featureSourceFunc(func(id string) (domain.FeatureStatus, bool, error) {
				return domain.FeatureStatus{ID: id, State: domain.FeatureStateInactive, Reason: "disabled by config"}, true, nil
			}),
			wantCode: http.StatusNotFound,
		},
		{
			name:     "active",
			features: activeFeatures(),
			wantCode: http.StatusOK,
		},
	}
	page := domain.PageData{Resource: domain.PageResource{Type: "html"}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			coreClient := &fakeCore{getPageData: func(context.Context, string, string) (domain.PageData, error) {
				return page, nil
			}}
			s := newFakeGateway(tc.features, coreClient, nil)
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantCode)
			}
		})
	}
}

func TestGatewayFeatureGatingRoutes(t *testing.T) {
	cases := []struct {
		name       string
		disabled   map[string]bool
		path       string
		method     string
		withToken  bool
		wantCode   int
		extraCheck func(t *testing.T, stack *testStack)
	}{
		{
			name: "robots disabled", disabled: map[string]bool{domain.FeatureGatewayRobots: true},
			path: "/robots.txt", method: http.MethodPost, wantCode: http.StatusNotFound,
		},
		{
			name: "sitemap disabled", disabled: map[string]bool{domain.FeatureGatewaySitemap: true},
			path: "/sitemap.xml", method: http.MethodGet, wantCode: http.StatusNotFound,
		},
		{
			name: "backup disabled before auth", disabled: map[string]bool{domain.FeatureGatewayBackup: true},
			path: "/backup", method: http.MethodPost, withToken: true, wantCode: http.StatusNotFound,
		},
		{
			name: "cache disabled before auth", disabled: map[string]bool{domain.FeatureGatewayCache: true},
			path: "/cache/clear", method: http.MethodGet, wantCode: http.StatusNotFound,
		},
		{
			name: "files disabled static", disabled: map[string]bool{domain.FeatureGatewayFiles: true},
			path: "/plain.txt?static", method: http.MethodGet, wantCode: http.StatusNotFound,
		},
		{
			name: "files disabled static and api stays 404", disabled: map[string]bool{domain.FeatureGatewayFiles: true},
			path: "/plain.txt?static&api", method: http.MethodGet, wantCode: http.StatusNotFound,
			extraCheck: func(t *testing.T, stack *testStack) {
				rec := httptest.NewRecorder()
				stack.server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/plain.txt?api", nil))
				if rec.Code != http.StatusOK {
					t.Fatalf("api while files disabled = %d, want 200", rec.Code)
				}
			},
		},
		{
			name: "assets disabled", disabled: map[string]bool{domain.FeatureGatewayAssets: true},
			path: "/assets/style.css", method: http.MethodGet, wantCode: http.StatusNotFound,
		},
		{
			name: "api disabled", disabled: map[string]bool{domain.FeatureGatewayAPI: true},
			path: "/page?api", method: http.MethodGet, wantCode: http.StatusNotFound,
			extraCheck: func(t *testing.T, stack *testStack) {
				rec := httptest.NewRecorder()
				stack.server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/page", nil))
				if rec.Code != http.StatusOK {
					t.Fatalf("page while api disabled = %d, want 200", rec.Code)
				}
			},
		},
		{
			name: "pages disabled", disabled: map[string]bool{domain.FeatureGatewayPages: true},
			path: "/page", method: http.MethodGet, wantCode: http.StatusNotFound,
			extraCheck: func(t *testing.T, stack *testStack) {
				rec := httptest.NewRecorder()
				stack.server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/page?api", nil))
				if rec.Code != http.StatusOK {
					t.Fatalf("api while pages disabled = %d, want 200", rec.Code)
				}
			},
		},
		{
			name: "renderer pages dependency disables gateway pages", disabled: map[string]bool{domain.FeatureRendererPages: true},
			path: "/page", method: http.MethodGet, wantCode: http.StatusNotFound,
			extraCheck: func(t *testing.T, stack *testStack) {
				rec := httptest.NewRecorder()
				stack.server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/page?api", nil))
				if rec.Code != http.StatusOK {
					t.Fatalf("api while renderer pages disabled = %d, want 200", rec.Code)
				}
			},
		},
		{
			name: "core pages dependency disables api", disabled: map[string]bool{domain.FeatureCorePages: true},
			path: "/page?api", method: http.MethodGet, wantCode: http.StatusNotFound,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stack := newTestStack(t, stackOptions{disabled: tc.disabled})
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.withToken {
				req = authorizedRequest(tc.method, tc.path)
			}
			rec := httptest.NewRecorder()
			stack.server.Handler().ServeHTTP(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantCode, rec.Body.String())
			}
			if tc.extraCheck != nil {
				tc.extraCheck(t, stack)
			}
		})
	}
}

func TestGatewaySEORoutesIndependentOfCorePages(t *testing.T) {
	stack := newTestStack(t, stackOptions{disabled: map[string]bool{domain.FeatureCorePages: true}})
	process := stack.server.Handler()
	for _, path := range []string{"/robots.txt", "/sitemap.xml"} {
		rec := httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s while core.pages disabled = %d, want 200", path, rec.Code)
		}
	}
}

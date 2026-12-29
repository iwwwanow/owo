package gateway

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/serviceclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type failingBody struct{}

func (failingBody) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (failingBody) Close() error             { return nil }

func TestGatewayBackupEdges(t *testing.T) {
	s := newFakeGateway(nil, &fakeCore{}, nil)
	rec := httptest.NewRecorder()
	s.handleBackup(rec, httptest.NewRequest(http.MethodGet, "/backup/a/b", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("nested group status = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	s.handleBackup(rec, httptest.NewRequest(http.MethodGet, "/backup/", nil))
	if rec.Code != http.StatusInternalServerError {
		// fakeCore index returns Unimplemented -> 500
		t.Fatalf("index unimplemented status = %d", rec.Code)
	}
	s.core = &fakeCore{backupIndex: func(context.Context) ([]serviceclient.BackupGroupInfo, error) {
		return nil, status.Error(codes.FailedPrecondition, "inactive")
	}}
	rec = httptest.NewRecorder()
	s.handleBackup(rec, httptest.NewRequest(http.MethodGet, "/backup", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("index failed precondition = %d", rec.Code)
	}
}

func TestGatewayModuleRouteEdges(t *testing.T) {
	s := New(Options{Features: activeFeatures(), Core: &fakeCore{}, Renderer: &fakeRenderer{}, Modules: nil, StaticDir: t0StaticDir, AdminToken: testAdminToken, Logger: discardLogger()})
	rec := httptest.NewRecorder()
	if s.handleModuleRoute(rec, httptest.NewRequest(http.MethodGet, "/x", nil), "x") {
		t.Fatal("nil modules should not match")
	}
	mods := &fakeModules{}
	s.modules = mods

	custom := New(Options{Features: activeFeatures(), ModuleMaxRequestBytes: 123, StaticDir: t0StaticDir, Logger: discardLogger()})
	if custom.moduleMaxRequestBytes != 123 {
		t.Fatalf("module max request bytes = %d", custom.moduleMaxRequestBytes)
	}
	s.moduleMaxRequestBytes = 4
	rec = httptest.NewRecorder()
	if !s.handleModuleRoute(rec, httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("12345")), "x") || rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body = %d %s", rec.Code, rec.Body.String())
	}
	s.moduleMaxRequestBytes = 1 << 20

	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	req.Body = failingBody{}
	rec = httptest.NewRecorder()
	if !s.handleModuleRoute(rec, req, "x") || rec.Code != http.StatusBadRequest {
		t.Fatalf("body error = %v %d", rec.Code, rec.Code)
	}

	for _, tc := range []struct {
		err  error
		code int
		hit  bool
	}{
		{status.Error(codes.FailedPrecondition, "off"), 0, false},
		{status.Error(codes.InvalidArgument, "bad"), http.StatusBadRequest, true},
		{status.Error(codes.OutOfRange, "limit"), http.StatusRequestEntityTooLarge, true},
		{status.Error(codes.ResourceExhausted, "limit"), http.StatusRequestEntityTooLarge, true},
		{status.Error(codes.Internal, "boom"), http.StatusInternalServerError, true},
	} {
		mods.invoke = func(context.Context, string, string, string, []byte) (serviceclient.ModuleRouteResponse, error) {
			return serviceclient.ModuleRouteResponse{}, tc.err
		}
		rec = httptest.NewRecorder()
		hit := s.handleModuleRoute(rec, httptest.NewRequest(http.MethodGet, "/x", nil), "x")
		if hit != tc.hit || (tc.hit && rec.Code != tc.code) {
			t.Fatalf("err %v -> hit=%v code=%d", tc.err, hit, rec.Code)
		}
	}
	mods.invoke = func(context.Context, string, string, string, []byte) (serviceclient.ModuleRouteResponse, error) {
		return serviceclient.ModuleRouteResponse{Matched: true}, nil
	}
	rec = httptest.NewRecorder()
	if !s.handleModuleRoute(rec, httptest.NewRequest(http.MethodGet, "/x", nil), "x") || rec.Code != http.StatusOK {
		t.Fatalf("default status = %d", rec.Code)
	}
	mods.invoke = func(context.Context, string, string, string, []byte) (serviceclient.ModuleRouteResponse, error) {
		return serviceclient.ModuleRouteResponse{Matched: true, Status: 201, Headers: map[string]string{"Content-Type": "text/plain"}, Body: []byte("ok")}, nil
	}
	rec = httptest.NewRecorder()
	if !s.handleModuleRoute(rec, httptest.NewRequest(http.MethodGet, "/x", nil), "x") || rec.Code != 201 || rec.Body.String() != "ok" {
		t.Fatalf("explicit response = %d %q", rec.Code, rec.Body.String())
	}
}

func TestGatewayOpenAPIFeatureDisabled(t *testing.T) {
	disabled := featureSourceFunc(func(id string) (domain.FeatureStatus, bool, error) {
		if id == domain.FeatureGatewayAPI {
			return domain.FeatureStatus{ID: id, State: domain.FeatureStateInactive}, true, nil
		}
		return domain.FeatureStatus{ID: id, State: domain.FeatureStateActive}, true, nil
	})
	s := New(Options{Features: disabled, Core: &fakeCore{}, Renderer: &fakeRenderer{}, StaticDir: t0StaticDir, Logger: discardLogger()})
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled openapi status = %d", rec.Code)
	}
	_ = io.Discard
	_ = strings.Builder{}
}

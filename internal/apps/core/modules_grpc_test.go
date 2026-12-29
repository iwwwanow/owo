package core

import (
	"context"
	"os"
	"testing"

	"github.com/iwwwanow/owo/internal/apps/core/modules"
	"github.com/iwwwanow/owo/internal/apps/core/registry"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/layout"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestModulesGRPCServer(t *testing.T) {
	active := registry.New(registry.Options{})
	disabled := registry.New(registry.Options{DisabledFeatures: map[string]bool{domain.FeatureCoreServerModules: true}})
	paths := layout.FromEnv(func(string) string { return "" })
	rt := modules.New(modules.Options{Paths: layout.Paths{Root: t.TempDir(), Uploads: t.TempDir(), Data: t.TempDir(), Logs: t.TempDir(), Private: t.TempDir(), Keys: t.TempDir()}})
	_ = paths
	srv := NewModulesServer(rt, active)
	ctx := context.Background()

	resp, err := srv.InvokeRoute(ctx, &contracts.InvokeRouteRequest{Method: "GET", Path: "/missing"})
	if err != nil || resp.GetMatched() {
		t.Fatalf("not matched = %+v, %v", resp, err)
	}
	// Invalid query and invalid path error branches.
	if _, err := srv.InvokeRoute(ctx, &contracts.InvokeRouteRequest{Method: "GET", Path: "/x", Query: "%zz"}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid query code = %v", status.Code(err))
	}
	if _, err := srv.InvokeRoute(ctx, &contracts.InvokeRouteRequest{Method: "GET", Path: "/../bad"}); err == nil {
		t.Fatal("expected path error")
	}
	spec, err := srv.GetOpenAPI(ctx, &contracts.GetOpenAPIRequest{})
	if err != nil || len(spec.GetSpec()) == 0 {
		t.Fatalf("GetOpenAPI = %q, %v", spec.GetSpec(), err)
	}

	nilSrv := NewModulesServer(nil, active)
	if _, err := nilSrv.InvokeRoute(ctx, &contracts.InvokeRouteRequest{}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("nil invoke code = %v", status.Code(err))
	}
	if _, err := nilSrv.GetOpenAPI(ctx, &contracts.GetOpenAPIRequest{}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("nil openapi code = %v", status.Code(err))
	}
	disabledSrv := NewModulesServer(rt, disabled)
	if _, err := disabledSrv.InvokeRoute(ctx, &contracts.InvokeRouteRequest{}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("disabled code = %v", status.Code(err))
	}
}

func TestModulesGRPCServerMatchedRoute(t *testing.T) {
	root := t.TempDir()
	paths := layout.FromEnv(func(key string) string {
		if key == "OWO_ROOT" {
			return root
		}
		return ""
	})
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	meta := paths.Uploads + "/m/.meta"
	if err := os.MkdirAll(meta, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "name: demo\ntype: server\nversion: \"1\"\napiVersion: 1\nenabled: true\ntrusted: false\n"
	if err := os.WriteFile(meta+"/config.yaml", []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	luaSrc := "-- OWO\nowo.route{method=\"GET\", path=\"/hello\", handler=function() return {ok=true} end}\n"
	if err := os.WriteFile(meta+"/index.lua", []byte(luaSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	rt := modules.New(modules.Options{Paths: paths})
	if err := rt.Reload(); err != nil {
		t.Fatal(err)
	}
	reg := registry.New(registry.Options{})
	srv := NewModulesServer(rt, reg)
	resp, err := srv.InvokeRoute(context.Background(), &contracts.InvokeRouteRequest{Method: "GET", Path: "/m/hello"})
	if err != nil || !resp.GetMatched() || resp.GetStatus() != 200 || string(resp.GetBody()) != `{"ok":true}` {
		t.Fatalf("matched = %+v, %v", resp, err)
	}
	if resp.GetHeaders()["Content-Type"] == "" {
		t.Errorf("missing content-type header: %+v", resp.GetHeaders())
	}
	disabled := registry.New(registry.Options{DisabledFeatures: map[string]bool{domain.FeatureCoreServerModules: true}})
	_, err = NewModulesServer(rt, disabled).GetOpenAPI(context.Background(), &contracts.GetOpenAPIRequest{})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("disabled openapi code = %v", status.Code(err))
	}
	_ = rt.Close()
}

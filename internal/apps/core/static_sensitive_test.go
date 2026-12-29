package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/iwwwanow/owo/internal/apps/core/content"
	"github.com/iwwwanow/owo/internal/apps/core/events"
	"github.com/iwwwanow/owo/internal/apps/core/registry"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func mustOpenEvents(t *testing.T) *events.Store {
	t.Helper()
	st, err := events.Open(events.Options{DBPath: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestSensitiveUploadPolicy(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "ok.txt"), "ok")
	writeTestFile(t, filepath.Join(root, ".env"), "SECRET=1")
	writeTestFile(t, filepath.Join(root, "sub", ".env.local"), "SECRET=2")
	if err := os.Symlink(".env", filepath.Join(root, "alias-env")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("ok.txt", filepath.Join(root, "alias-ok")); err != nil {
		t.Fatal(err)
	}
	store := content.NewStore(root)
	if res := store.Resource(".env"); res.Path != "" {
		t.Errorf("resource .env = %+v", res)
	}
	if res := store.Resource("alias-env"); res.Path != "" {
		t.Errorf("resource alias-env = %+v", res)
	}
	if res := store.Resource("sub/.env.local"); res.Path != "" {
		t.Errorf("resource nested env = %+v", res)
	}
	if res := store.Resource("alias-ok"); res.Path != "alias-ok" {
		t.Errorf("resource alias-ok = %+v", res)
	}
	if _, err := store.ReadFile(".env"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ReadFile .env = %v", err)
	}
	if _, err := store.ReadFile("ok.txt"); err != nil {
		t.Errorf("ReadFile ok = %v", err)
	}
	children := store.Children(store.Resource(""))
	for _, c := range children {
		if c.Name == ".env" {
			t.Errorf("children exposed .env: %+v", children)
		}
	}
	srv := newCoreServer(t, root, "", nil)
	for _, p := range []string{".env", "alias-env", "sub/.env.local"} {
		if _, ok := srv.safeStaticPath(root, p); ok {
			t.Errorf("safeStaticPath(%q) allowed", p)
		}
	}
	if p, ok := srv.safeStaticPath(root, "ok.txt"); !ok || p == "" {
		t.Errorf("safeStaticPath ok = %q %v", p, ok)
	}
	if p, ok := srv.safeStaticPath(root, "alias-ok"); !ok || p == "" {
		t.Errorf("safeStaticPath alias ok = %q %v", p, ok)
	}
}

func workerRegistry(t *testing.T, disabled ...string) *registry.Registry {
	t.Helper()
	reg := registry.New(registry.Options{DisabledFeatures: map[string]bool{}})
	for _, id := range disabled {
		reg = registry.New(registry.Options{DisabledFeatures: map[string]bool{id: true}})
	}
	if len(disabled) == 0 {
		if _, _, err := reg.Register(registry.RegisterRequest{Service: domain.ServiceWorker, InstanceID: "w", Features: domain.Catalog(domain.ServiceWorker)}); err != nil {
			t.Fatal(err)
		}
	} else if len(disabled) == 1 && disabled[0] == domain.FeatureWorkerGit {
		// keep worker features inactive except no need to register; worker.git inactive
	} else {
		if _, _, err := reg.Register(registry.RegisterRequest{Service: domain.ServiceWorker, InstanceID: "w", Features: domain.Catalog(domain.ServiceWorker)}); err != nil {
			t.Fatal(err)
		}
	}
	return reg
}

func TestReportEventFeatureGating(t *testing.T) {
	ready := func(options *Options) {
		options.Events = mustOpenEvents(t)
		options.Registry = workerRegistry(t)
	}
	srv := newCoreServer(t, t.TempDir(), "", ready)
	ctx := context.Background()
	req := &contracts.ReportResourceChangesRequest{Source: "git", Paths: []string{"repo/a"}}
	if _, err := srv.ReportResourceDeletes(ctx, req); err != nil {
		t.Fatalf("delete ok: %v", err)
	}
	if _, err := srv.ReportResourceDeletes(ctx, &contracts.ReportResourceChangesRequest{Source: "bad", Paths: []string{"a"}}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("delete invalid = %v", status.Code(err))
	}
	// worker.git inactive.
	disabledGit := newCoreServer(t, t.TempDir(), "", func(o *Options) {
		ready(o)
		o.Registry = workerRegistry(t, domain.FeatureWorkerGit)
	})
	if _, err := disabledGit.ReportResourceChanges(ctx, req); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("changes git disabled = %v", status.Code(err))
	}
	if _, err := disabledGit.ReportResourceDeletes(ctx, req); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("deletes git disabled = %v", status.Code(err))
	}
	// core.events inactive.
	disabledEvents := newCoreServer(t, t.TempDir(), "", func(o *Options) {
		ready(o)
		o.Registry = workerRegistry(t, domain.FeatureCoreEvents)
	})
	if _, err := disabledEvents.ReportResourceChanges(ctx, req); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("changes events disabled = %v", status.Code(err))
	}
	if _, err := disabledEvents.ReportResourceDeletes(ctx, req); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("deletes events disabled = %v", status.Code(err))
	}
}

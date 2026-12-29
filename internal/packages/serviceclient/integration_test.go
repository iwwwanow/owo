package serviceclient_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/iwwwanow/owo/internal/apps/core"
	"github.com/iwwwanow/owo/internal/apps/core/content"
	"github.com/iwwwanow/owo/internal/apps/core/imagecache"
	"github.com/iwwwanow/owo/internal/apps/core/registry"
	"github.com/iwwwanow/owo/internal/apps/renderer"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/serviceclient"
	"google.golang.org/grpc"
)

type registryFeatureSource struct {
	registry *registry.Registry
}

func (s registryFeatureSource) FeatureStatus(_ context.Context, featureID string) (domain.FeatureStatus, bool, error) {
	status, ok := s.registry.Status(featureID)
	return status, ok, nil
}

func writeIntegrationFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCoreRendererGRPCIntegration(t *testing.T) {
	root := t.TempDir()
	uploads := filepath.Join(root, "uploads")
	cacheDir := filepath.Join(root, "cache")
	for _, dir := range []string{uploads, cacheDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeIntegrationFile(t, filepath.Join(uploads, "plain.txt"), "plain")
	writeIntegrationFile(t, filepath.Join(uploads, "page", domain.MetaDirName, domain.StaticMdName), "# Page\n")
	writeIntegrationFile(t, filepath.Join(uploads, "page", domain.MetaDirName, domain.StaticCssName), "body{}")
	writeIntegrationFile(t, filepath.Join(uploads, "page", "child.txt"), "child")

	reg := registry.New(registry.Options{LeaseTTL: time.Minute})
	if _, _, err := reg.Register(registry.RegisterRequest{
		Service:    domain.ServiceRenderer,
		InstanceID: "renderer-1",
		Features:   domain.Catalog(domain.ServiceRenderer),
	}); err != nil {
		t.Fatalf("register renderer: %v", err)
	}

	templatesDir, err := filepath.Abs(filepath.Join("..", "..", "..", "web", "templates"))
	if err != nil {
		t.Fatal(err)
	}
	htmlRenderer, err := renderer.New(templatesDir)
	if err != nil {
		t.Fatalf("renderer.New: %v", err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	grpcServer := grpc.NewServer()
	contracts.RegisterServiceRegistryServer(grpcServer, registry.NewGRPCServer(reg))
	contracts.RegisterCoreServer(grpcServer, core.NewGRPCServer(core.Options{
		Store:          content.NewStore(uploads),
		Cache:          imagecache.New(uploads, cacheDir),
		Registry:       reg,
		BackupMaxBytes: 1 << 30,
		BackupMaxFiles: 10000,
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
	}))
	contracts.RegisterRendererServer(grpcServer, renderer.NewGRPCServer(htmlRenderer, registryFeatureSource{registry: reg}))
	go func() { _ = grpcServer.Serve(listener) }()
	t.Cleanup(func() {
		grpcServer.Stop()
		_ = listener.Close()
	})

	conn, err := serviceclient.Dial("passthrough:///" + listener.Addr().String())
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	client := serviceclient.New(conn)
	t.Cleanup(func() { _ = client.Close() })
	ctx := context.Background()

	statuses, err := client.ListFeatures(ctx)
	if err != nil {
		t.Fatalf("ListFeatures: %v", err)
	}
	active := make(map[string]domain.FeatureState)
	for _, status := range statuses {
		active[status.ID] = status.State
	}
	if active[domain.FeatureCorePages] != domain.FeatureStateActive ||
		active[domain.FeatureRendererPages] != domain.FeatureStateActive {
		t.Errorf("feature states = %+v", active)
	}

	page, err := client.GetPageData(ctx, "page", "example.test")
	if err != nil {
		t.Fatalf("GetPageData: %v", err)
	}
	html, err := client.RenderResourcePage(ctx, page, "example.test", "https://example.test")
	if err != nil {
		t.Fatalf("RenderResourcePage: %v", err)
	}
	for _, want := range []string{
		"<title>page</title>",
		`<meta name="description" content="Page" />`,
		`<link rel="canonical" href="https://example.test/page" />`,
		`<h1 id="page">Page</h1>`,
		"/page/.meta/index.css?static",
		"card-page-child.txt",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered page missing %q\n%s", want, html)
		}
	}

	errorHTML, err := client.RenderErrorPage(ctx, 404, "404 Not Found", "Page not found.", "/missing", "example.test", "https://example.test")
	if err != nil {
		t.Fatalf("RenderErrorPage: %v", err)
	}
	if !strings.Contains(errorHTML, `<h1 id="error-404">404 Not Found</h1>`) {
		t.Errorf("error page = %s", errorHTML)
	}

	upload, err := client.OpenUpload(ctx, serviceclient.OpenUploadRequest{Path: "plain.txt", Offset: 1, Length: 3})
	if err != nil {
		t.Fatalf("OpenUpload: %v", err)
	}
	data, err := io.ReadAll(upload)
	if err != nil {
		t.Fatalf("OpenUpload Read: %v", err)
	}
	_ = upload.Close()
	if string(data) != "lai" || upload.Metadata().Filename != "plain.txt" ||
		upload.Metadata().Size != 5 || upload.Metadata().ContentType != "text/plain; charset=utf-8" {
		t.Errorf("upload = %q %+v", data, upload.Metadata())
	}

	entries, err := client.ListSitemapEntries(ctx)
	if err != nil {
		t.Fatalf("ListSitemapEntries: %v", err)
	}
	sitemap, err := client.RenderSitemap(ctx, entries, "https://example.test")
	if err != nil {
		t.Fatalf("RenderSitemap: %v", err)
	}
	for _, want := range []string{
		"<loc>https://example.test/</loc>",
		"<loc>https://example.test/page</loc>",
		"<loc>https://example.test/page/child.txt</loc>",
	} {
		if !strings.Contains(sitemap, want) {
			t.Errorf("sitemap missing %q\n%s", want, sitemap)
		}
	}

	robots, err := client.RenderRobots(ctx, "https://example.test")
	if err != nil {
		t.Fatalf("RenderRobots: %v", err)
	}
	if robots != "User-agent: *\nAllow: /\nSitemap: https://example.test/sitemap.xml\n" {
		t.Errorf("robots = %q", robots)
	}

	backup, err := client.Backup(ctx)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	backupData, err := io.ReadAll(backup)
	if err != nil {
		t.Fatalf("Backup Read: %v", err)
	}
	_ = backup.Close()
	if !strings.HasPrefix(backup.Metadata().Filename, "owo-backup-") {
		t.Errorf("backup filename = %q", backup.Metadata().Filename)
	}
	zr, err := zip.NewReader(bytes.NewReader(backupData), int64(len(backupData)))
	if err != nil {
		t.Fatalf("backup zip: %v", err)
	}
	foundPlain := false
	for _, f := range zr.File {
		if f.Name == "uploads/plain.txt" {
			foundPlain = true
		}
	}
	if !foundPlain {
		t.Error("backup zip missing plain.txt")
	}

	writeIntegrationFile(t, filepath.Join(cacheDir, "10x10", "cached.png"), "cached")
	if err := client.ClearCache(ctx); err != nil {
		t.Fatalf("ClearCache: %v", err)
	}
	if entries, err := os.ReadDir(cacheDir); err != nil || len(entries) != 0 {
		t.Errorf("cache after clear = %v, err = %v", entries, err)
	}
}

package core

import (
	"context"
	"image/color"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/disintegration/imaging"
	"github.com/iwwwanow/owo/internal/apps/core/content"
	"github.com/iwwwanow/owo/internal/apps/core/imagecache"
	"github.com/iwwwanow/owo/internal/apps/core/registry"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func writeTestFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func makeTestPNG(t *testing.T, path string, width, height int) {
	t.Helper()
	img := imaging.New(width, height, color.RGBA{R: 255, A: 255})
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", path, err)
	}
	if err := imaging.Save(img, path); err != nil {
		t.Fatalf("save png %s: %v", path, err)
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newCoreServer(t *testing.T, uploads, cacheDir string, opts func(*Options)) *Server {
	t.Helper()
	if cacheDir == "" {
		cacheDir = filepath.Join(t.TempDir(), "cache")
		if err := os.MkdirAll(cacheDir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	reg := registry.New(registry.Options{LeaseTTL: time.Minute})
	options := Options{
		Store:          content.NewStore(uploads),
		Cache:          imagecache.New(uploads, cacheDir),
		Registry:       reg,
		BackupMaxBytes: 1 << 30,
		BackupMaxFiles: 10000,
		Logger:         discardLogger(),
	}
	if opts != nil {
		opts(&options)
	}
	return NewGRPCServer(options)
}

func setupCore(t *testing.T) (*Server, string, string) {
	t.Helper()
	root := t.TempDir()
	uploads := filepath.Join(root, "uploads")
	cache := filepath.Join(root, "cache")
	for _, dir := range []string{uploads, cache} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, filepath.Join(uploads, "plain.txt"), "plain")
	writeTestFile(t, filepath.Join(uploads, "файл.txt"), "cyrillic")
	writeTestFile(t, filepath.Join(uploads, "!top.txt"), "top")
	writeTestFile(t, filepath.Join(uploads, "#bottom.txt"), "bottom")
	writeTestFile(t, filepath.Join(uploads, ".hidden.txt"), "hidden")
	writeTestFile(t, filepath.Join(uploads, "page", domain.MetaDirName, domain.StaticMdName), "# Page\n")
	writeTestFile(t, filepath.Join(uploads, "page", domain.MetaDirName, domain.StaticCssName), "body{}")
	writeTestFile(t, filepath.Join(uploads, "page", "child.txt"), "child")
	writeTestFile(t, filepath.Join(uploads, "_docs", "!pin.txt"), "pin")
	writeTestFile(t, filepath.Join(uploads, "_docs", "#old.txt"), "old")
	writeTestFile(t, filepath.Join(uploads, "_docs", "guide.md"), "# guide")
	writeTestFile(t, filepath.Join(uploads, "_docs", ".secret.txt"), "secret")
	makeTestPNG(t, filepath.Join(uploads, "photo.png"), 20, 20)
	writeTestFile(t, filepath.Join(uploads, "bad.jpg"), "not an image")
	writeTestFile(t, filepath.Join(uploads, "bad.jpeg"), "not an image")
	writeTestFile(t, filepath.Join(uploads, "bad.webp"), "not an image")
	writeTestFile(t, filepath.Join(uploads, "anim.gif"), "not an image")
	writeTestFile(t, filepath.Join(uploads, "clip.mp4"), "video")
	writeTestFile(t, filepath.Join(uploads, "clip.webm"), "video")
	writeTestFile(t, filepath.Join(uploads, "movie.mov"), "video")
	writeTestFile(t, filepath.Join(uploads, "target.txt"), "target")
	if err := os.Symlink("target.txt", filepath.Join(uploads, "alias.txt")); err != nil {
		t.Fatal(err)
	}
	srv := newCoreServer(t, uploads, cache, nil)
	return srv, uploads, cache
}

type fakeRegistry struct {
	status domain.FeatureStatus
	ok     bool
}

func (f fakeRegistry) Status(string) (domain.FeatureStatus, bool) {
	return f.status, f.ok
}

func featureDetail(t *testing.T, err error) *contracts.FeatureUnavailable {
	t.Helper()
	st := status.Convert(err)
	if st.Code() != codes.FailedPrecondition {
		t.Fatalf("code = %v, want FailedPrecondition (%v)", st.Code(), err)
	}
	for _, detail := range st.Details() {
		if unavailable, ok := detail.(*contracts.FeatureUnavailable); ok {
			return unavailable
		}
	}
	t.Fatalf("missing FeatureUnavailable detail in %v", err)
	return nil
}

func TestNewGRPCServerDefaults(t *testing.T) {
	store := content.NewStore(t.TempDir())
	srv := NewGRPCServer(Options{Store: store})
	if srv.logger == nil {
		t.Fatal("default logger is nil")
	}
	withoutStore := NewGRPCServer(Options{})
	if withoutStore.logger == nil {
		t.Fatal("default logger without store is nil")
	}
}

func TestRequireFeature(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reg    FeatureRegistry
		reason string
	}{
		{"missing", fakeRegistry{ok: false}, "feature inactive"},
		{"inactive without reason", fakeRegistry{ok: true, status: domain.FeatureStatus{State: domain.FeatureStateInactive}}, "feature inactive"},
		{"inactive with reason", fakeRegistry{ok: true, status: domain.FeatureStatus{State: domain.FeatureStateInactive, Reason: "disabled by config"}}, "disabled by config"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := &Server{registry: tc.reg}
			err := srv.requireFeature(domain.FeatureCorePages)
			detail := featureDetail(t, err)
			if detail.GetReason() != tc.reason || detail.GetFeatureId() != domain.FeatureCorePages {
				t.Errorf("detail = %+v", detail)
			}
		})
	}
	active := &Server{registry: fakeRegistry{ok: true, status: domain.FeatureStatus{State: domain.FeatureStateActive}}}
	if err := active.requireFeature(domain.FeatureCorePages); err != nil {
		t.Fatalf("active feature error: %v", err)
	}
}

func TestGetPageData(t *testing.T) {
	srv, uploads, _ := setupCore(t)
	ctx := context.Background()

	rootResp, err := srv.GetPageData(ctx, &contracts.GetPageDataRequest{Host: "example.test"})
	if err != nil {
		t.Fatalf("GetPageData root error: %v", err)
	}
	page := rootResp.GetPage()
	if page.GetHeader().GetTitle() != "example.test" {
		t.Errorf("header title = %q", page.GetHeader().GetTitle())
	}
	if page.GetPage().GetCover() != "anim.gif" {
		t.Errorf("page cover = %q", page.GetPage().GetCover())
	}
	if page.GetResource().GetPath() != "" || page.GetResource().GetName() != "uploads" ||
		page.GetResource().GetKind() != string(domain.KindDir) ||
		page.GetResource().GetCoverPath() != "anim.gif" ||
		page.GetResource().GetType() != string(domain.KindDir) {
		t.Errorf("root resource = %+v", page.GetResource())
	}
	if len(page.GetResources()) == 0 || len(page.GetHiddenResources()) != 1 ||
		page.GetHiddenResources()[0].GetPath() != ".hidden.txt" {
		t.Errorf("root resources = %+v hidden = %+v", page.GetResources(), page.GetHiddenResources())
	}
	if len(page.GetDemotedResources()) != 1 || page.GetDemotedResources()[0].GetPath() != "%23bottom.txt" {
		t.Errorf("root demoted = %+v", page.GetDemotedResources())
	}
	if len(page.GetSections()) != 1 || page.GetSections()[0].GetLabel() != "docs" ||
		page.GetSections()[0].GetSlug() != "docs" {
		t.Fatalf("root sections = %+v", page.GetSections())
	}
	if len(page.GetSections()[0].GetResources()) != 2 || len(page.GetSections()[0].GetDemoted()) != 1 {
		t.Errorf("docs section = %+v", page.GetSections()[0])
	}
	item := page.GetResources()[0]
	if item.GetId() == "" || item.GetPath() == "" || item.GetTitle() == "" ||
		item.GetBadge() == "" || !item.GetExpanded() {
		t.Errorf("first resource = %+v", item)
	}

	pageResp, err := srv.GetPageData(ctx, &contracts.GetPageDataRequest{Path: "page", Host: "host"})
	if err != nil {
		t.Fatalf("GetPageData page error: %v", err)
	}
	res := pageResp.GetPage().GetResource()
	if res.GetType() != "html" || !res.GetMarkdownLoaded() || string(res.GetMarkdown()) != "# Page\n" ||
		res.GetPath() != "page" || res.GetName() != "page" || res.GetKind() != string(domain.KindDir) {
		t.Errorf("page resource = %+v", res)
	}
	if pageResp.GetPage().GetPage().GetCss() != "page/.meta/index.css" {
		t.Errorf("page css = %q", pageResp.GetPage().GetPage().GetCss())
	}

	// Invalid uploads config logs a warning and falls back to defaults.
	writeTestFile(t, filepath.Join(uploads, domain.ConfigFileJSON), `{"hide-items": "yes"}`)
	if _, err := srv.GetPageData(ctx, &contracts.GetPageDataRequest{Host: "host"}); err != nil {
		t.Fatalf("GetPageData invalid config error: %v", err)
	}

	for _, tc := range []struct {
		name string
		req  *contracts.GetPageDataRequest
	}{
		{"traversal", &contracts.GetPageDataRequest{Path: "../outside"}},
		{"missing", &contracts.GetPageDataRequest{Path: "missing"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := srv.GetPageData(ctx, tc.req); status.Code(err) != codes.NotFound {
				t.Errorf("code = %v, want NotFound (%v)", status.Code(err), err)
			}
		})
	}

	disabled := newCoreServer(t, uploads, "", func(o *Options) {
		o.Registry = registry.New(registry.Options{DisabledFeatures: map[string]bool{domain.FeatureCorePages: true}})
	})
	_, err = disabled.GetPageData(ctx, &contracts.GetPageDataRequest{})
	detail := featureDetail(t, err)
	if detail.GetFeatureId() != domain.FeatureCorePages || detail.GetReason() != domain.FeatureReasonDisabled {
		t.Errorf("disabled detail = %+v", detail)
	}
}

func TestListSitemapEntries(t *testing.T) {
	srv, uploads, _ := setupCore(t)
	ctx := context.Background()

	outsideDir := t.TempDir()
	writeTestFile(t, filepath.Join(outsideDir, "secret.txt"), "secret")
	if err := os.Symlink(filepath.Join(outsideDir, "secret.txt"), filepath.Join(uploads, "external.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing-target", filepath.Join(uploads, "broken.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("page", filepath.Join(uploads, "linked-dir")); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(uploads, domain.ConfigFileJSON), `{"hide-items": false}`)

	resp, err := srv.ListSitemapEntries(ctx, &contracts.ListSitemapEntriesRequest{})
	if err != nil {
		t.Fatalf("ListSitemapEntries error: %v", err)
	}
	paths := make(map[string]*contracts.SitemapEntry)
	for _, entry := range resp.GetEntries() {
		paths[entry.GetPath()] = entry
	}
	for _, want := range []string{"", "plain.txt", "page", "page/child.txt", "alias.txt", "linked-dir"} {
		entry, ok := paths[want]
		if !ok {
			t.Errorf("sitemap missing %q in %v", want, paths)
			continue
		}
		if entry.GetLastMod() == nil {
			t.Errorf("entry %q missing last_mod", want)
		}
	}
	for _, unwanted := range []string{"config.json", ".hidden.txt", "external.txt", "broken.txt", "alias.txt/child.txt"} {
		if _, ok := paths[unwanted]; ok {
			t.Errorf("sitemap includes %q", unwanted)
		}
	}

	t.Run("limit", func(t *testing.T) {
		old := sitemapMaxURLs
		sitemapMaxURLs = 2
		defer func() { sitemapMaxURLs = old }()
		resp, err := srv.ListSitemapEntries(ctx, &contracts.ListSitemapEntriesRequest{})
		if err != nil {
			t.Fatalf("ListSitemapEntries limit error: %v", err)
		}
		if len(resp.GetEntries()) != 2 {
			t.Errorf("entries = %d, want 2", len(resp.GetEntries()))
		}
	})

	t.Run("missing root", func(t *testing.T) {
		missingRoot := filepath.Join(t.TempDir(), "missing")
		missing := newCoreServer(t, missingRoot, "", nil)
		resp, err := missing.ListSitemapEntries(ctx, &contracts.ListSitemapEntriesRequest{})
		if err != nil {
			t.Fatalf("ListSitemapEntries missing root error: %v", err)
		}
		if len(resp.GetEntries()) != 1 || resp.GetEntries()[0].GetPath() != "" || resp.GetEntries()[0].GetLastMod() != nil {
			t.Errorf("missing root entries = %+v", resp.GetEntries())
		}
	})

	t.Run("feature disabled", func(t *testing.T) {
		disabled := newCoreServer(t, uploads, "", func(o *Options) {
			o.Registry = registry.New(registry.Options{DisabledFeatures: map[string]bool{domain.FeatureCoreSitemap: true}})
		})
		_, err := disabled.ListSitemapEntries(ctx, &contracts.ListSitemapEntriesRequest{})
		detail := featureDetail(t, err)
		if detail.GetFeatureId() != domain.FeatureCoreSitemap {
			t.Errorf("detail = %+v", detail)
		}
	})
}

func TestClearCache(t *testing.T) {
	srv, uploads, cache := setupCore(t)
	ctx := context.Background()
	writeTestFile(t, filepath.Join(cache, "10x10", "photo.png"), "cached")
	if _, err := srv.ClearCache(ctx, &contracts.ClearCacheRequest{}); err != nil {
		t.Fatalf("ClearCache error: %v", err)
	}
	entries, err := os.ReadDir(cache)
	if err != nil {
		t.Fatalf("read cache: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("cache entries after clear = %v", entries)
	}

	t.Run("error", func(t *testing.T) {
		blocker := filepath.Join(t.TempDir(), "blocker")
		writeTestFile(t, blocker, "x")
		blocked := newCoreServer(t, uploads, filepath.Join(blocker, "cache"), nil)
		_, err := blocked.ClearCache(ctx, &contracts.ClearCacheRequest{})
		if status.Code(err) != codes.Internal {
			t.Errorf("code = %v, want Internal (%v)", status.Code(err), err)
		}
	})

	t.Run("feature disabled", func(t *testing.T) {
		disabled := newCoreServer(t, uploads, "", func(o *Options) {
			o.Registry = registry.New(registry.Options{DisabledFeatures: map[string]bool{domain.FeatureCoreCache: true}})
		})
		_, err := disabled.ClearCache(ctx, &contracts.ClearCacheRequest{})
		detail := featureDetail(t, err)
		if detail.GetFeatureId() != domain.FeatureCoreCache {
			t.Errorf("detail = %+v", detail)
		}
	})
}

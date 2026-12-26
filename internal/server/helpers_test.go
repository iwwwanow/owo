package server

import (
	"image/color"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/disintegration/imaging"

	"github.com/iwwwanow/owo/internal/config"
	"github.com/iwwwanow/owo/internal/content"
	"github.com/iwwwanow/owo/internal/domain"
	"github.com/iwwwanow/owo/internal/imagecache"
	"github.com/iwwwanow/owo/internal/render"
	"github.com/iwwwanow/owo/internal/site"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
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

func repoTemplatesDir(t *testing.T) string {
	t.Helper()

	dir, err := filepath.Abs(filepath.Join("..", "..", "web", "templates"))
	if err != nil {
		t.Fatalf("abs templates path: %v", err)
	}
	return dir
}

const testAdminToken = "test-admin-token"

func newTestServer(t *testing.T, uploads, static, cacheDir, templatesDir string) *Server {
	t.Helper()

	if templatesDir == "" {
		templatesDir = repoTemplatesDir(t)
	}

	store := content.NewStore(uploads)
	renderer, err := render.New(templatesDir)
	if err != nil {
		t.Fatalf("render.New: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	return New(
		store,
		site.NewService(store),
		renderer,
		imagecache.New(uploads, cacheDir),
		static,
		"",
		testAdminToken,
		config.DefaultBackupMaxBytes,
		config.DefaultBackupMaxFiles,
		logger,
	)
}

func authorizedRequest(method, target string) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	req.Header.Set("Authorization", "Bearer "+testAdminToken)
	return req
}

func setupServerTest(t *testing.T) (*Server, string, string, string) {
	t.Helper()

	root := t.TempDir()
	uploads := filepath.Join(root, "uploads")
	static := filepath.Join(root, "static")
	cache := filepath.Join(root, "cache")
	for _, dir := range []string{uploads, static, cache} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	s := newTestServer(t, uploads, static, cache, "")

	writeTestFile(t, filepath.Join(uploads, "plain.txt"), "plain")
	writeTestFile(t, filepath.Join(uploads, "файл.txt"), "cyrillic")
	writeTestFile(t, filepath.Join(uploads, "page", domain.MetaDirName, domain.StaticMdName), "# Page\n")
	writeTestFile(t, filepath.Join(uploads, "page", domain.MetaDirName, domain.StaticCssName), "body{}")
	writeTestFile(t, filepath.Join(uploads, "page", domain.MetaDirName, domain.StaticJsName), "console.log(1)")
	writeTestFile(t, filepath.Join(uploads, "page", "child.txt"), "child")
	makeTestPNG(t, filepath.Join(uploads, "photo.png"), 20, 20)
	writeTestFile(t, filepath.Join(uploads, "bad.jpg"), "not an image")
	writeTestFile(t, filepath.Join(uploads, "bad.jpeg"), "not an image")
	writeTestFile(t, filepath.Join(uploads, "bad.webp"), "not an image")
	writeTestFile(t, filepath.Join(uploads, "anim.gif"), "not an image")

	writeTestFile(t, filepath.Join(uploads, "target.txt"), "target text")
	writeTestFile(t, filepath.Join(uploads, "target-dir", "child.txt"), "target child")
	writeTestFile(t, filepath.Join(uploads, "target-dir", domain.MetaDirName, domain.StaticMdName), "# Target\n")
	writeTestFile(t, filepath.Join(uploads, "target-dir", domain.MetaDirName, domain.StaticCssName), ".target{}")
	makeTestPNG(t, filepath.Join(uploads, "target-dir", domain.MetaDirName, "cover.png"), 20, 20)
	if err := os.Symlink("target.txt", filepath.Join(uploads, "alias.txt")); err != nil {
		t.Fatalf("symlink alias.txt: %v", err)
	}
	if err := os.Symlink("target-dir", filepath.Join(uploads, "alias-dir")); err != nil {
		t.Fatalf("symlink alias-dir: %v", err)
	}

	writeTestFile(t, filepath.Join(static, "style.css"), "css")
	writeTestFile(t, filepath.Join(static, "app.js"), "js")
	writeTestFile(t, filepath.Join(static, "img.png"), "png")
	writeTestFile(t, filepath.Join(static, "img.jpg"), "jpg")
	writeTestFile(t, filepath.Join(static, "img.jpeg"), "jpeg")
	writeTestFile(t, filepath.Join(static, "icon.svg"), "<svg></svg>")
	writeTestFile(t, filepath.Join(static, "video.mp4"), "mp4")
	writeTestFile(t, filepath.Join(static, "clip.webm"), "webm")
	writeTestFile(t, filepath.Join(static, "movie.mov"), "mov")
	writeTestFile(t, filepath.Join(static, "data.bin"), "bin")

	return s, uploads, static, cache
}

var testTemplateFiles = []string{
	"index.html.tmpl",
	"pages/resource.page.html.tmpl",
	"pages/error.page.html.tmpl",
	"fragments/head.fragment.html.tmpl",
	"fragments/header.fragment.html.tmpl",
	"fragments/content.fragment.html.tmpl",
	"fragments/footer.fragment.html.tmpl",
	"components/card.component.html.tmpl",
	"components/iframe.component.html.tmpl",
	"components/html.component.html.tmpl",
	"components/image.component.html.tmpl",
	"components/code.component.html.tmpl",
	"components/hr.component.html.tmpl",
	"components/video.component.html.tmpl",
}

func writeTemplateSet(t *testing.T, dir string, overrides map[string]string) {
	t.Helper()

	for _, name := range testTemplateFiles {
		content, ok := overrides[name]
		if !ok {
			content = ""
		}
		writeTestFile(t, filepath.Join(dir, name), content)
	}
}

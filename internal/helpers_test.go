package internal

import (
	"os"
	"path/filepath"
	"testing"
)

func setupTestDirs(t *testing.T) (uploads, static, cache string) {
	t.Helper()

	root := t.TempDir()
	uploads = filepath.Join(root, "uploads")
	static = filepath.Join(root, "static")
	cache = filepath.Join(root, "cache")
	for _, dir := range []string{uploads, static, cache} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	oldUploads, oldStatic, oldCache := UploadsDir, StaticDir, CacheDir
	UploadsDir, StaticDir, CacheDir = uploads, static, cache
	t.Cleanup(func() {
		UploadsDir, StaticDir, CacheDir = oldUploads, oldStatic, oldCache
	})

	return uploads, static, cache
}

func repoTemplateFiles(t *testing.T) []string {
	t.Helper()

	root, err := filepath.Abs(filepath.Join("..", "web", "templates"))
	if err != nil {
		t.Fatalf("abs templates path: %v", err)
	}

	return []string{
		filepath.Join(root, "index.html.tmpl"),
		filepath.Join(root, "pages", "resource.page.html.tmpl"),
		filepath.Join(root, "fragments", "head.fragment.html.tmpl"),
		filepath.Join(root, "fragments", "header.fragment.html.tmpl"),
		filepath.Join(root, "fragments", "content.fragment.html.tmpl"),
		filepath.Join(root, "fragments", "footer.fragment.html.tmpl"),
		filepath.Join(root, "components", "card.component.html.tmpl"),
		filepath.Join(root, "components", "iframe.component.html.tmpl"),
		filepath.Join(root, "components", "html.component.html.tmpl"),
		filepath.Join(root, "components", "image.component.html.tmpl"),
		filepath.Join(root, "components", "code.component.html.tmpl"),
		filepath.Join(root, "components", "hr.component.html.tmpl"),
		filepath.Join(root, "components", "video.component.html.tmpl"),
	}
}

func useTemplates(t *testing.T, files ...string) {
	t.Helper()

	if len(files) == 0 {
		files = repoTemplateFiles(t)
	}
	old := templates
	templates = files
	t.Cleanup(func() {
		templates = old
	})
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

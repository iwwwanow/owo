package imagecache

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/disintegration/imaging"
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

func setupCache(t *testing.T) (*Cache, string, string) {
	t.Helper()

	root := t.TempDir()
	uploads := filepath.Join(root, "uploads")
	cacheDir := filepath.Join(root, "cache")
	for _, dir := range []string{uploads, cacheDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	return New(uploads, cacheDir), uploads, cacheDir
}

func TestResizedPathNoResize(t *testing.T) {
	cache, uploads, _ := setupCache(t)
	writeTestFile(t, filepath.Join(uploads, "photo.png"), "x")

	cases := []struct {
		width  string
		height string
	}{
		{"", ""},
		{"0", "0"},
		{"bad", ""},
	}
	for _, tc := range cases {
		got, err := cache.ResizedPath("photo.png", tc.width, tc.height)
		if err != nil {
			t.Fatalf("ResizedPath(%q,%q) error: %v", tc.width, tc.height, err)
		}
		if got != filepath.Join(uploads, "photo.png") {
			t.Errorf("ResizedPath(%q,%q) = %q", tc.width, tc.height, got)
		}
	}
}

func TestResizedPathCacheAndResize(t *testing.T) {
	cache, uploads, cacheDir := setupCache(t)

	cached := filepath.Join(cacheDir, "10x20", "existing.png")
	writeTestFile(t, cached, "cached")
	got, err := cache.ResizedPath("existing.png", "10", "20")
	if err != nil {
		t.Fatal(err)
	}
	if got != cached {
		t.Errorf("cached path = %q, want %q", got, cached)
	}

	writeTestFile(t, filepath.Join(uploads, "anim.gif"), "gif")
	got, err = cache.ResizedPath("anim.gif", "10", "20")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(uploads, "anim.gif") {
		t.Errorf("gif path = %q", got)
	}

	makeTestPNG(t, filepath.Join(uploads, "photo.png"), 40, 20)
	got, err = cache.ResizedPath("photo.png", "10", "10")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(cacheDir, "10x10", "photo.png")
	if got != want {
		t.Errorf("resized path = %q, want %q", got, want)
	}
	resized, err := imaging.Open(got)
	if err != nil {
		t.Fatalf("open resized: %v", err)
	}
	if bounds := resized.Bounds(); bounds.Dx() != 10 || bounds.Dy() != 10 {
		t.Errorf("resized bounds = %v", bounds)
	}

	// Second call hits the cache.
	got, err = cache.ResizedPath("photo.png", "10", "10")
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("cached second path = %q, want %q", got, want)
	}
}

func TestResizedPathErrors(t *testing.T) {
	cache, uploads, cacheDir := setupCache(t)

	if _, err := cache.ResizedPath("missing.png", "10", "10"); err == nil {
		t.Error("expected open error for missing image")
	}

	makeTestPNG(t, filepath.Join(uploads, "mkdir.png"), 20, 20)
	if err := os.WriteFile(filepath.Join(cacheDir, "10x10"), []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.ResizedPath("mkdir.png", "10", "10"); err == nil {
		t.Error("expected mkdir error when cache path parent is a file")
	}

	if err := os.Remove(filepath.Join(cacheDir, "10x10")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cacheDir, "10x10"), 0o755); err != nil {
		t.Fatal(err)
	}
	makeTestPNG(t, filepath.Join(uploads, "save.png"), 20, 20)
	blocker := filepath.Join(t.TempDir(), "blocker")
	writeTestFile(t, blocker, "x")
	if err := os.Symlink(filepath.Join(blocker, "nope"), filepath.Join(cacheDir, "10x10", "save.png")); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.ResizedPath("save.png", "10", "10"); err == nil {
		t.Error("expected save error when cache target cannot be created")
	}
}

func TestClear(t *testing.T) {
	cache, _, cacheDir := setupCache(t)
	writeTestFile(t, filepath.Join(cacheDir, "10x10", "photo.png"), "cached")

	if err := cache.Clear(); err != nil {
		t.Fatalf("Clear error: %v", err)
	}
	if _, err := os.Stat(cacheDir); !os.IsNotExist(err) {
		t.Errorf("cache dir still exists after clear: %v", err)
	}

	blocker := filepath.Join(t.TempDir(), "blocker")
	writeTestFile(t, blocker, "x")
	broken := New(filepath.Join(t.TempDir(), "uploads"), filepath.Join(blocker, "cache"))
	if err := broken.Clear(); err == nil {
		t.Fatal("expected clear error when cache path is under a file")
	}
}

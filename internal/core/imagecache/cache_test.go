package imagecache

import (
	"bytes"
	"context"
	"image/color"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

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
	info, err := os.Stat(cacheDir)
	if err != nil {
		t.Fatalf("cache dir missing after clear: %v", err)
	}
	if !info.IsDir() {
		t.Fatal("cache path is not a directory after clear")
	}
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		t.Fatalf("read cache dir after clear: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("cache dir is not empty after clear: %v", entries)
	}

	blocker := filepath.Join(t.TempDir(), "blocker")
	writeTestFile(t, blocker, "x")
	broken := New(filepath.Join(t.TempDir(), "uploads"), filepath.Join(blocker, "cache"))
	if err := broken.Clear(); err == nil {
		t.Fatal("expected clear error when cache path is under a file")
	}

	if err := os.RemoveAll(cacheDir); err != nil {
		t.Fatal(err)
	}
	if err := cache.Clear(); err != nil {
		t.Fatalf("Clear on missing dir error: %v", err)
	}
	if entries, err := os.ReadDir(cacheDir); err != nil || len(entries) != 0 {
		t.Fatalf("cache dir after Clear on missing dir = %v, %v", entries, err)
	}

	writeTestFile(t, filepath.Join(cacheDir, "10x10", "photo.png"), "cached")
	oldRemoveAll := removeAll
	removeAll = func(string) error { return os.ErrPermission }
	defer func() { removeAll = oldRemoveAll }()
	if err := cache.Clear(); err == nil {
		t.Fatal("expected clear error when removing a cache entry fails")
	}
	removeAll = oldRemoveAll

	linkCacheDir := filepath.Join(t.TempDir(), "cache-link")
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing-target"), linkCacheDir); err != nil {
		t.Fatal(err)
	}
	brokenLink := New(filepath.Join(t.TempDir(), "uploads"), linkCacheDir)
	if err := brokenLink.Clear(); err == nil {
		t.Fatal("expected create error when cache dir path is a dangling symlink")
	}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestRunCleanup(t *testing.T) {
	t.Run("clears on interval and stops on cancel", func(t *testing.T) {
		cache, _, cacheDir := setupCache(t)
		writeTestFile(t, filepath.Join(cacheDir, "10x10", "photo.png"), "cached")

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			cache.RunCleanup(ctx, 5*time.Millisecond, nil)
		}()

		deadline := time.After(2 * time.Second)
		for {
			entries, err := os.ReadDir(cacheDir)
			if err == nil && len(entries) == 0 {
				break
			}
			select {
			case <-deadline:
				t.Fatalf("cache was not cleared, entries=%v err=%v", entries, err)
			case <-time.After(5 * time.Millisecond):
			}
		}

		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("RunCleanup did not stop after cancel")
		}
	})

	t.Run("logs clear errors and continues", func(t *testing.T) {
		root := t.TempDir()
		blocker := filepath.Join(root, "blocker")
		writeTestFile(t, blocker, "x")
		cache := New(filepath.Join(root, "uploads"), filepath.Join(blocker, "cache"))
		buf := &lockedBuffer{}
		logger := slog.New(slog.NewTextHandler(buf, nil))

		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			cache.RunCleanup(ctx, 5*time.Millisecond, logger)
		}()

		deadline := time.After(2 * time.Second)
		for strings.Count(buf.String(), "image cache cleanup failed") < 2 {
			select {
			case <-deadline:
				t.Fatalf("expected repeated cleanup warnings, got %q", buf.String())
			case <-time.After(5 * time.Millisecond):
			}
		}

		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("RunCleanup did not stop after cancel")
		}
	})
}

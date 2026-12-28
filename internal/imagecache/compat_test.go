package imagecache

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompatibilityWrapper(t *testing.T) {
	root := t.TempDir()
	uploads := filepath.Join(root, "uploads")
	cacheDir := filepath.Join(root, "cache")
	for _, dir := range []string{uploads, cacheDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if cache := New(uploads, cacheDir); cache == nil {
		t.Fatal("New returned nil")
	}
}

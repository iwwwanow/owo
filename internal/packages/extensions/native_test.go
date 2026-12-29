package extensions

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNativeExtensionsCatalog(t *testing.T) {
	root := filepath.Join("..", "..", "..", "extensions")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read native extensions root: %v", err)
	}
	checked := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		checked++
		dir := filepath.Join(root, entry.Name())
		data, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
		if err != nil {
			t.Errorf("%s config.yaml: %v", entry.Name(), err)
			continue
		}
		parsed, err := ParseConfig(data)
		if err != nil {
			t.Errorf("%s config.yaml: %v", entry.Name(), err)
			continue
		}
		if parsed.Manifest.Type != TypeClient {
			t.Errorf("%s type = %q, want client", entry.Name(), parsed.Manifest.Type)
		}
		if err := CheckExtensionMarker(root, entry.Name(), parsed.Manifest.Type); err != nil {
			t.Errorf("%s marker: %v", entry.Name(), err)
		}
	}
	if checked == 0 {
		t.Fatal("native extensions catalog is empty")
	}
}

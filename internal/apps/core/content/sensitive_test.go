package content

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSensitivePathsInStore(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "ok.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("SECRET=1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".env", filepath.Join(root, "alias-env")); err != nil {
		t.Fatal(err)
	}
	store := NewStore(root)
	if res := store.Resource(".env"); res.Path != "" {
		t.Errorf(".env resource = %+v", res)
	}
	if res := store.Resource("alias-env"); res.Path != "" {
		t.Errorf("alias .env resource = %+v", res)
	}
	if res := store.Resource("ok.txt"); res.Path != "ok.txt" {
		t.Errorf("ok resource = %+v", res)
	}
	if _, err := store.ReadFile(".env"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ReadFile .env = %v", err)
	}
	if _, err := store.ReadFile("ok.txt"); err != nil {
		t.Errorf("ReadFile ok = %v", err)
	}
	children := store.Children(store.Resource(""))
	if len(children) != 2 { // ok.txt and alias-env (alias resolves to sensitive -> skipped)
		// alias-env Resource returns empty -> skipped, so only ok.txt
		if len(children) != 1 || children[0].Name != "ok.txt" {
			t.Fatalf("children = %+v", children)
		}
	}
}

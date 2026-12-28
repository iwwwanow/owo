package content

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func TestCompatibilityWrappers(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "файл.png")
	if err := os.WriteFile(file, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := NewStore(root)
	if store.Root() != root {
		t.Errorf("Root() = %q, want %q", store.Root(), root)
	}
	store.SetLogger(slog.Default())

	cfg, err := store.Config()
	if err != nil || cfg != DefaultConfig() {
		t.Errorf("Config() = %+v, %v", cfg, err)
	}
	if len(ConfigFileNames) != 3 || !IsConfigFile(ConfigFileJSON) || IsConfigFile("other") {
		t.Error("config file compatibility helpers failed")
	}

	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if Classify("a.png", info) != KindImage || !IsVideoExt("a.mp4") || IsVideoExt("a.png") {
		t.Error("classify wrappers failed")
	}
	if TransliterateToLatin("файл") != "fail" {
		t.Errorf("TransliterateToLatin = %q", TransliterateToLatin("файл"))
	}
	if TransliteratePathSegments("ф/файл.png") != "f/fail.png" {
		t.Errorf("TransliteratePathSegments = %q", TransliteratePathSegments("ф/файл.png"))
	}
	if got := ResolveTransliteratedPath(root, "fail.png"); got != "файл.png" {
		t.Errorf("ResolveTransliteratedPath = %q", got)
	}
	if _, _, err := ResolveWithinRoot(root, file); err != nil {
		t.Errorf("ResolveWithinRoot error: %v", err)
	}
	if _, err := SafeJoin(root, "../x"); err == nil {
		t.Error("SafeJoin accepted traversal")
	}
}

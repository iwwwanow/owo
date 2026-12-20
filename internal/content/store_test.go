package content

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreRootAndResource(t *testing.T) {
	store, root := setupStore(t)
	if store.Root() != root {
		t.Fatalf("Root() = %q, want %q", store.Root(), root)
	}

	writeTestFile(t, filepath.Join(root, "photo.PNG"), "x")
	if err := os.Mkdir(filepath.Join(root, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}

	image := store.Resource("photo.PNG")
	if image.Path != "photo.PNG" || image.Name != "photo.PNG" || image.Kind != KindImage {
		t.Fatalf("unexpected image data: %+v", image)
	}
	if image.FullPath != filepath.Join(root, "photo.PNG") {
		t.Fatalf("FullPath = %q", image.FullPath)
	}

	dir := store.Resource("folder")
	if dir.Kind != KindDir || dir.Name != "folder" || dir.Path != "folder" {
		t.Fatalf("unexpected dir data: %+v", dir)
	}

	missing := store.Resource("missing")
	if missing.FullPath != filepath.Join(root, "missing") {
		t.Fatalf("missing FullPath = %q", missing.FullPath)
	}
	if missing.Path != "" || missing.Name != "" || missing.Kind != "" {
		t.Fatalf("missing should leave fields empty: %+v", missing)
	}
}

func TestStoreLinks(t *testing.T) {
	store, root := setupStore(t)

	writeTestFile(t, filepath.Join(root, "dir", MetaDirName, StaticLinkName), "  Tsel/fail.jpg  \n")
	writeTestFile(t, filepath.Join(root, "plain.link"), " target/path \n")

	if got := store.ResourceLink("dir"); got != "Tsel/fail.jpg" {
		t.Fatalf("ResourceLink = %q, want Tsel/fail.jpg", got)
	}
	if got := store.ResourceLink("missing"); got != "" {
		t.Fatalf("ResourceLink missing = %q, want empty", got)
	}
	if got := store.FileLinkTarget("plain.link"); got != "target/path" {
		t.Fatalf("FileLinkTarget = %q, want target/path", got)
	}
	if got := store.FileLinkTarget("missing.link"); got != "" {
		t.Fatalf("FileLinkTarget missing = %q, want empty", got)
	}
}

func TestStoreReadFile(t *testing.T) {
	store, root := setupStore(t)
	writeTestFile(t, filepath.Join(root, "docs", "index.md"), "# Doc")

	content, err := store.ReadFile("docs/index.md")
	if err != nil {
		t.Fatalf("ReadFile error: %v", err)
	}
	if string(content) != "# Doc" {
		t.Fatalf("ReadFile content = %q", content)
	}
	if _, err := store.ReadFile("missing.md"); err == nil {
		t.Fatal("ReadFile missing expected error")
	}
}

func TestStoreChildren(t *testing.T) {
	store, root := setupStore(t)

	writeTestFile(t, filepath.Join(root, "Цель", "файл один.jpg"), "image")
	writeTestFile(t, filepath.Join(root, "dir-linked", MetaDirName, StaticLinkName), "Tsel/fail odin.jpg\n")
	writeTestFile(t, filepath.Join(root, "dir-with-cover", MetaDirName, StaticLinkName), "Tsel/fail odin.jpg")
	writeTestFile(t, filepath.Join(root, "dir-with-cover", MetaDirName, "cover.PNG"), "cover")
	writeTestFile(t, filepath.Join(root, "dir-fallback-linked", MetaDirName, StaticLinkName), "Tsel")
	writeTestFile(t, filepath.Join(root, "dir-fallback-own", MetaDirName, StaticLinkName), "Tsel")
	writeTestFile(t, filepath.Join(root, "dir-fallback-own", "own.jpg"), "own")
	writeTestFile(t, filepath.Join(root, "target-link.link"), "Tsel/fail%20odin.jpg\n")
	writeTestFile(t, filepath.Join(root, "external.link"), "https://example.com/a b")
	writeTestFile(t, filepath.Join(root, "plain.txt"), "text")

	rootResource := store.Resource("")
	children := store.Children(rootResource)

	byName := make(map[string]Resource, len(children))
	for _, child := range children {
		byName[child.Name] = child
	}

	linked, ok := byName["dir-linked"]
	if !ok {
		t.Fatalf("missing dir-linked child; got %v", byName)
	}
	if linked.LinkTarget != "Tsel/fail odin.jpg" {
		t.Errorf("dir-linked LinkTarget = %q", linked.LinkTarget)
	}
	if linked.Static.CoverPath != "Цель/файл один.jpg" {
		t.Errorf("dir-linked inherited cover = %q", linked.Static.CoverPath)
	}

	withCover, ok := byName["dir-with-cover"]
	if !ok {
		t.Fatalf("missing dir-with-cover child")
	}
	if withCover.Static.CoverPath != "dir-with-cover/.meta/cover.PNG" {
		t.Errorf("dir-with-cover should keep own cover, got %q", withCover.Static.CoverPath)
	}

	fallbackLinked, ok := byName["dir-fallback-linked"]
	if !ok {
		t.Fatalf("missing dir-fallback-linked child")
	}
	if fallbackLinked.Static.CoverPath != "Цель/файл один.jpg" {
		t.Errorf("dir-fallback-linked inherited fallback cover = %q", fallbackLinked.Static.CoverPath)
	}

	fallbackOwn, ok := byName["dir-fallback-own"]
	if !ok {
		t.Fatalf("missing dir-fallback-own child")
	}
	if fallbackOwn.Static.CoverPath != "dir-fallback-own/own.jpg" {
		t.Errorf("dir-fallback-own fallback cover = %q", fallbackOwn.Static.CoverPath)
	}

	targetLink, ok := byName["target-link.link"]
	if !ok {
		t.Fatalf("missing target-link.link child")
	}
	if targetLink.Kind != KindLink {
		t.Errorf("target-link kind = %q", targetLink.Kind)
	}
	if targetLink.LinkTarget != "Tsel/fail%20odin.jpg" {
		t.Errorf("target-link LinkTarget = %q", targetLink.LinkTarget)
	}
	if targetLink.Static.CoverPath != "Цель/файл один.jpg" {
		t.Errorf("target-link inherited cover = %q", targetLink.Static.CoverPath)
	}

	external, ok := byName["external.link"]
	if !ok {
		t.Fatalf("missing external.link child")
	}
	if external.LinkTarget != "https://example.com/a b" {
		t.Errorf("external LinkTarget = %q", external.LinkTarget)
	}

	// Nonexistent full path is tolerated (ReadDir error yields no children).
	missing := Resource{Path: "missing", FullPath: filepath.Join(root, "missing")}
	if missingChildren := store.Children(missing); len(missingChildren) != 0 {
		t.Errorf("missing children = %v, want empty", missingChildren)
	}
}

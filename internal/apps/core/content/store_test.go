package content

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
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
	if image.TargetName != "photo.PNG" {
		t.Fatalf("TargetName = %q", image.TargetName)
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

	store.SetLogger(nil)
	if store.logger == nil {
		t.Fatal("SetLogger(nil) should restore default logger")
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

func TestStoreSymlinkAliases(t *testing.T) {
	store, root := setupStore(t)
	var logs bytes.Buffer
	store.SetLogger(slog.New(slog.NewTextHandler(&logs, nil)))

	writeTestFile(t, filepath.Join(root, "target", "file.txt"), "target text")
	writeTestFile(t, filepath.Join(root, "target", "photo.png"), "pngdata")
	writeTestFile(t, filepath.Join(root, "target", MetaDirName, StaticMdName), "# Target")
	writeTestFile(t, filepath.Join(root, "target", MetaDirName, "cover.png"), "cover")
	writeTestFile(t, filepath.Join(root, "target.txt"), "root target")
	writeTestFile(t, filepath.Join(root, "plain.link"), "ordinary link file")
	outside := filepath.Join(t.TempDir(), "outside.txt")
	writeTestFile(t, outside, "outside secret")

	if err := os.Symlink("target/file.txt", filepath.Join(root, "alias.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target/photo.png", filepath.Join(root, "image-alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target", filepath.Join(root, "alias-dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.txt", filepath.Join(root, "text-alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".", filepath.Join(root, "self-loop")); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(root, "nested", "file.txt"), "nested")
	if err := os.Symlink("..", filepath.Join(root, "nested", "up")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "external.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing-target", filepath.Join(root, "broken.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("cycle-b", filepath.Join(root, "cycle-a")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("cycle-a", filepath.Join(root, "cycle-b")); err != nil {
		t.Fatal(err)
	}

	alias := store.Resource("alias.txt")
	if alias.Path != "alias.txt" || alias.Name != "alias.txt" || alias.TargetName != "file.txt" {
		t.Fatalf("alias identity = %+v", alias)
	}
	if alias.FullPath != filepath.Join(root, "alias.txt") {
		t.Errorf("alias FullPath = %q", alias.FullPath)
	}
	if alias.Kind != KindText || alias.Static.Content != "target text" || alias.Meta.Description != "target text" {
		t.Errorf("alias content/meta = %+v", alias)
	}

	imageAlias := store.Resource("image-alias")
	if imageAlias.Kind != KindImage || imageAlias.Name != "image-alias" || imageAlias.TargetName != "photo.png" {
		t.Errorf("image alias = %+v", imageAlias)
	}
	if imageAlias.Static.CoverPath != "target/photo.png" {
		t.Errorf("image alias cover = %q, want target/photo.png", imageAlias.Static.CoverPath)
	}

	textAlias := store.Resource("text-alias")
	if textAlias.Kind != KindText || textAlias.Name != "text-alias" || textAlias.TargetName != "target.txt" {
		t.Errorf("text alias = %+v", textAlias)
	}
	if textAlias.Static.Content != "root target" || textAlias.Meta.Description != "root target" {
		t.Errorf("text alias content/meta = %+v", textAlias)
	}

	dirAlias := store.Resource("alias-dir")
	if dirAlias.Kind != KindDir || dirAlias.Path != "alias-dir" || dirAlias.Name != "alias-dir" || dirAlias.TargetName != "target" {
		t.Errorf("dir alias = %+v", dirAlias)
	}
	if dirAlias.Static.MdPath != "target/.meta/index.md" {
		t.Errorf("dir alias MdPath = %q", dirAlias.Static.MdPath)
	}
	if dirAlias.Static.CoverPath != "target/.meta/cover.png" {
		t.Errorf("dir alias CoverPath = %q", dirAlias.Static.CoverPath)
	}

	child := store.Resource("alias-dir/file.txt")
	if child.Path != "alias-dir/file.txt" || child.Name != "file.txt" || child.TargetName != "file.txt" {
		t.Errorf("alias child identity = %+v", child)
	}
	if child.Kind != KindText || child.Meta.Description != "target text" || child.Static.Content != "target text" {
		t.Errorf("alias child content = %+v", child)
	}

	for _, name := range []string{"self-loop", "nested/up"} {
		resource := store.Resource(name)
		if resource.Path != "" || resource.Name != "" || resource.Kind != "" {
			t.Errorf("ancestor alias %s should be hidden: %+v", name, resource)
		}
	}

	for _, name := range []string{"external.txt", "broken.txt", "cycle-a", "cycle-b"} {
		resource := store.Resource(name)
		if resource.Path != "" || resource.Name != "" || resource.Kind != "" {
			t.Errorf("invalid symlink %s should be hidden: %+v", name, resource)
		}
		if resource.FullPath != filepath.Join(root, name) {
			t.Errorf("invalid symlink %s FullPath = %q", name, resource.FullPath)
		}
	}

	plainLink := store.Resource("plain.link")
	if plainLink.Kind != KindOther || plainLink.Static.Content != "ordinary link file" {
		t.Errorf("plain.link should be an ordinary file: %+v", plainLink)
	}

	logged := logs.String()
	for _, want := range []string{"uploads path rejected", "invalid symlink in uploads"} {
		if !strings.Contains(logged, want) {
			t.Errorf("logs missing %q:\n%s", want, logged)
		}
	}
}

func TestStoreChildrenSymlinks(t *testing.T) {
	store, root := setupStore(t)
	var logs bytes.Buffer
	store.SetLogger(slog.New(slog.NewTextHandler(&logs, nil)))

	writeTestFile(t, filepath.Join(root, "target", "file.txt"), "target text")
	writeTestFile(t, filepath.Join(root, "target", MetaDirName, "cover.png"), "cover")
	writeTestFile(t, filepath.Join(root, "plain.txt"), "text")
	outside := filepath.Join(t.TempDir(), "outside.txt")
	writeTestFile(t, outside, "outside")

	if err := os.Symlink("target/file.txt", filepath.Join(root, "alias.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target", filepath.Join(root, "alias-dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "external.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing-target", filepath.Join(root, "broken.txt")); err != nil {
		t.Fatal(err)
	}

	children := store.Children(store.Resource(""))
	byName := make(map[string]Resource, len(children))
	for _, child := range children {
		byName[child.Name] = child
	}

	alias, ok := byName["alias.txt"]
	if !ok {
		t.Fatalf("missing alias.txt child; got %v", byName)
	}
	if alias.Path != "alias.txt" || alias.TargetName != "file.txt" || alias.Meta.Description != "target text" {
		t.Errorf("alias child = %+v", alias)
	}

	aliasDir, ok := byName["alias-dir"]
	if !ok {
		t.Fatalf("missing alias-dir child; got %v", byName)
	}
	if aliasDir.Path != "alias-dir" || aliasDir.Kind != KindDir || aliasDir.Static.CoverPath != "target/.meta/cover.png" {
		t.Errorf("alias dir child = %+v", aliasDir)
	}

	if _, ok := byName["external.txt"]; ok {
		t.Errorf("external symlink should be skipped: %v", byName["external.txt"])
	}
	if _, ok := byName["broken.txt"]; ok {
		t.Errorf("broken symlink should be skipped: %v", byName["broken.txt"])
	}

	dirChildren := store.Children(aliasDir)
	var fileChild *Resource
	for i := range dirChildren {
		if dirChildren[i].Name == "file.txt" {
			fileChild = &dirChildren[i]
		}
	}
	if fileChild == nil {
		t.Fatalf("alias-dir children = %+v, want file.txt", dirChildren)
	}
	if fileChild.Path != "alias-dir/file.txt" || fileChild.Meta.Description != "target text" {
		t.Errorf("alias-dir file child = %+v", *fileChild)
	}

	// Nonexistent full path is tolerated (ReadDir error yields no children).
	missing := Resource{Path: "missing", FullPath: filepath.Join(root, "missing")}
	if missingChildren := store.Children(missing); len(missingChildren) != 0 {
		t.Errorf("missing children = %v, want empty", missingChildren)
	}

	logged := logs.String()
	if !strings.Contains(logged, "uploads path rejected") || !strings.Contains(logged, "invalid symlink in uploads") {
		t.Errorf("children warnings = %q", logged)
	}
}

func TestChildrenSkipsGitDirectory(t *testing.T) {
	store, root := setupStore(t)
	for _, dir := range []string{filepath.Join(root, "repo", ".git"), filepath.Join(root, ".git")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, filepath.Join(root, "repo", "file.txt"), "x")
	if got := store.Children(store.Resource("")); len(got) != 1 || got[0].Name != "repo" {
		t.Fatalf("root children = %+v, want only repo", got)
	}
	if got := store.Children(store.Resource("repo")); len(got) != 1 || got[0].Name != "file.txt" {
		t.Fatalf("repo children = %+v, want only file.txt", got)
	}
}

func TestStoreSkipsServiceTmp(t *testing.T) {
	store, root := setupStore(t)
	writeTestFile(t, filepath.Join(root, ".owo.tmp", "secret.txt"), "secret")
	writeTestFile(t, filepath.Join(root, "visible.txt"), "visible")

	if got := store.Resource(".owo.tmp/secret.txt"); got.Path != "" || got.Name != "" {
		t.Errorf("service tmp resource should be hidden: %+v", got)
	}
	if got := store.Resource(".owo.tmp"); got.Path != "" || got.Name != "" {
		t.Errorf("service tmp dir resource should be hidden: %+v", got)
	}
	children := store.Children(store.Resource(""))
	if len(children) != 1 || children[0].Name != "visible.txt" {
		t.Errorf("children = %+v, want only visible.txt", children)
	}
}

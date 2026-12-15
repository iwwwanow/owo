package internal

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/disintegration/imaging"
)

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

func TestRepositoryLinks(t *testing.T) {
	uploads, _, _ := setupTestDirs(t)

	writeTestFile(t, filepath.Join(uploads, "dir", MetaDirName, StaticLinkName), "  Tsel/fail.jpg  \n")
	writeTestFile(t, filepath.Join(uploads, "plain.link"), " target/path \n")

	if got := GetResourceLink("dir"); got != "Tsel/fail.jpg" {
		t.Fatalf("GetResourceLink = %q, want Tsel/fail.jpg", got)
	}
	if got := GetResourceLink("missing"); got != "" {
		t.Fatalf("GetResourceLink missing = %q, want empty", got)
	}
	if got := GetFileLinkTarget("plain.link"); got != "target/path" {
		t.Fatalf("GetFileLinkTarget = %q, want target/path", got)
	}
	if got := GetFileLinkTarget("missing.link"); got != "" {
		t.Fatalf("GetFileLinkTarget missing = %q, want empty", got)
	}
}

func TestSetResourceData(t *testing.T) {
	uploads, _, _ := setupTestDirs(t)
	writeTestFile(t, filepath.Join(uploads, "photo.PNG"), "x")
	if err := os.Mkdir(filepath.Join(uploads, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}

	repo := NewRepository()
	if repo == nil {
		t.Fatal("NewRepository returned nil")
	}

	var image ResourceData
	repo.SetResourceData("photo.PNG", &image)
	if image.Path != "photo.PNG" || image.Name != "photo.PNG" || image.Type != fileTypeImage {
		t.Fatalf("unexpected image data: %+v", image)
	}
	if image.FullPath != filepath.Join(uploads, "photo.PNG") {
		t.Fatalf("FullPath = %q", image.FullPath)
	}

	var dir ResourceData
	repo.SetResourceData("folder", &dir)
	if dir.Type != fileTypeDir || dir.Name != "folder" || dir.Path != "folder" {
		t.Fatalf("unexpected dir data: %+v", dir)
	}

	var missing ResourceData
	repo.SetResourceData("missing", &missing)
	if missing.FullPath != filepath.Join(uploads, "missing") {
		t.Fatalf("missing FullPath = %q", missing.FullPath)
	}
	if missing.Path != "" || missing.Name != "" || missing.Type != "" {
		t.Fatalf("missing should leave fields empty: %+v", missing)
	}
}

func TestSetResourceStaticDataAndMetaData(t *testing.T) {
	uploads, _, _ := setupTestDirs(t)
	writeTestFile(t, filepath.Join(uploads, "text.txt"), "text content")
	writeTestFile(t, filepath.Join(uploads, "other.bin"), "other content")

	repo := NewRepository()
	missing := filepath.Join(uploads, "missing.bin")

	t.Run("image", func(t *testing.T) {
		data := ResourceData{Type: fileTypeImage, Path: "photo.png"}
		repo.SetResourceStaticData(&data, &data.Static)
		if data.Static.CoverPath != "photo.png" {
			t.Fatalf("image cover = %q", data.Static.CoverPath)
		}
	})

	t.Run("video", func(t *testing.T) {
		data := ResourceData{Type: fileTypeVideo, Path: "clip.mp4"}
		repo.SetResourceStaticData(&data, &data.Static)
		if data.Static.CoverPath != "clip.mp4" {
			t.Fatalf("video cover = %q", data.Static.CoverPath)
		}
	})

	t.Run("text", func(t *testing.T) {
		data := ResourceData{
			Type:     fileTypeText,
			Path:     "text.txt",
			FullPath: filepath.Join(uploads, "text.txt"),
		}
		repo.SetResourceStaticData(&data, &data.Static)
		repo.SetResourceMetaData(&data, &data.Meta)
		if data.Static.Content != "text content" {
			t.Fatalf("text content = %q", data.Static.Content)
		}
		if data.Meta.Description != "text content" {
			t.Fatalf("text description = %q", data.Meta.Description)
		}
	})

	t.Run("other", func(t *testing.T) {
		data := ResourceData{
			Type:     fileTypeOther,
			FullPath: filepath.Join(uploads, "other.bin"),
		}
		repo.SetResourceStaticData(&data, &data.Static)
		repo.SetResourceMetaData(&data, &data.Meta)
		if data.Static.Content != "other content" {
			t.Fatalf("other content = %q", data.Static.Content)
		}
		if data.Meta.Description != "other content" {
			t.Fatalf("other description = %q", data.Meta.Description)
		}
	})

	t.Run("missing other", func(t *testing.T) {
		data := ResourceData{Type: fileTypeOther, FullPath: missing}
		repo.SetResourceStaticData(&data, &data.Static)
		if data.Static.Content != "" {
			t.Fatalf("missing other content = %q", data.Static.Content)
		}
	})

	t.Run("missing text metadata", func(t *testing.T) {
		data := ResourceData{Type: fileTypeText, FullPath: missing}
		repo.SetResourceMetaData(&data, &data.Meta)
		if data.Meta.Description != "" {
			t.Fatalf("missing text description = %q", data.Meta.Description)
		}
	})

	t.Run("directory", func(t *testing.T) {
		data := ResourceData{Type: fileTypeDir, Path: "folder", FullPath: filepath.Join(uploads, "folder")}
		repo.SetResourceStaticData(&data, &data.Static)
		repo.SetResourceMetaData(&data, &data.Meta)
		if data.Meta.Description != "" {
			t.Fatalf("directory description should stay empty: %q", data.Meta.Description)
		}
	})
}

func TestDirectoryStaticData(t *testing.T) {
	uploads, _, _ := setupTestDirs(t)
	repo := NewRepository()

	full := filepath.Join(uploads, "full")
	for _, name := range []string{StaticHtmlName, StaticCssName, StaticJsName, StaticMdName, "cover.png"} {
		writeTestFile(t, filepath.Join(full, MetaDirName, name), "data")
	}

	var fullData ResourceData
	repo.SetResourceData("full", &fullData)
	repo.SetResourceStaticData(&fullData, &fullData.Static)
	if fullData.Static.HtmlPath != "full/.meta/index.html" {
		t.Errorf("HtmlPath = %q", fullData.Static.HtmlPath)
	}
	if fullData.Static.CssPath != "full/.meta/index.css" {
		t.Errorf("CssPath = %q", fullData.Static.CssPath)
	}
	if fullData.Static.JsPath != "full/.meta/index.js" {
		t.Errorf("JsPath = %q", fullData.Static.JsPath)
	}
	if fullData.Static.MdPath != "full/.meta/index.md" {
		t.Errorf("MdPath = %q", fullData.Static.MdPath)
	}
	if fullData.Static.CoverPath != "full/.meta/cover.png" {
		t.Errorf("CoverPath = %q", fullData.Static.CoverPath)
	}

	// Covers skip branches in findDirectoryCover and its empty result.
	loop := filepath.Join(uploads, "loopcover")
	if err := os.MkdirAll(filepath.Join(loop, MetaDirName, "aaa"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(loop, MetaDirName, "cover.txt"), "not valid")
	writeTestFile(t, filepath.Join(loop, MetaDirName, "notcover.png"), "wrong prefix")
	writeTestFile(t, filepath.Join(loop, MetaDirName, "cover-noext"), "wrong ext")

	var loopData ResourceData
	repo.SetResourceData("loopcover", &loopData)
	repo.SetResourceStaticData(&loopData, &loopData.Static)
	if loopData.Static.CoverPath != "" {
		t.Errorf("loopcover CoverPath = %q, want empty", loopData.Static.CoverPath)
	}

	// No .meta directory at all.
	noMeta := filepath.Join(uploads, "nometa")
	if err := os.Mkdir(noMeta, 0o755); err != nil {
		t.Fatal(err)
	}
	var noMetaData ResourceData
	repo.SetResourceData("nometa", &noMetaData)
	repo.SetResourceStaticData(&noMetaData, &noMetaData.Static)
	if noMetaData.Static.HtmlPath != "" || noMetaData.Static.CoverPath != "" {
		t.Errorf("nometa should have no static data: %+v", noMetaData.Static)
	}
	if got := findDirectoryCover("nometa", noMeta); got != "" {
		t.Errorf("findDirectoryCover without .meta = %q, want empty", got)
	}

	// .meta is a file, so ReadDir inside findDirectoryCover fails.
	metaFile := filepath.Join(uploads, "metafile")
	writeTestFile(t, filepath.Join(metaFile, MetaDirName), "not a dir")
	var metaFileData ResourceData
	repo.SetResourceData("metafile", &metaFileData)
	repo.SetResourceStaticData(&metaFileData, &metaFileData.Static)
	if metaFileData.Static.CoverPath != "" || metaFileData.Static.MdPath != "" {
		t.Errorf("metafile static = %+v", metaFileData.Static)
	}
}

func TestGetFileType(t *testing.T) {
	root := t.TempDir()

	cases := []struct {
		name string
		want string
	}{
		{"a.jpg", fileTypeImage},
		{"a.jpeg", fileTypeImage},
		{"a.png", fileTypeImage},
		{"a.gif", fileTypeImage},
		{"a.webp", fileTypeImage},
		{"a.bmp", fileTypeImage},
		{"a.JPG", fileTypeImage},
		{"a.mp4", fileTypeVideo},
		{"a.webm", fileTypeVideo},
		{"a.mov", fileTypeVideo},
		{"a.txt", fileTypeText},
		{"a.md", fileTypeText},
		{"a.csv", fileTypeText},
		{"a.json", fileTypeText},
		{"a.xml", fileTypeText},
		{"a.html", fileTypeText},
		{"a.css", fileTypeText},
		{"a.js", fileTypeText},
		{"a.link", fileTypeLink},
		{"a.bin", fileTypeOther},
		{"noext", fileTypeOther},
	}

	for _, tc := range cases {
		path := filepath.Join(root, tc.name)
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := getFileType(tc.name, info); got != tc.want {
			t.Errorf("getFileType(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}

	dirPath := filepath.Join(root, "dir.jpg")
	if err := os.Mkdir(dirPath, 0o755); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dirPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := getFileType("dir.jpg", info); got != fileTypeDir {
		t.Errorf("getFileType(dir) = %q, want %q", got, fileTypeDir)
	}
}

func TestGetStaticFileData(t *testing.T) {
	repo := NewRepository()
	data := repo.GetStaticFileData("/srv/static", "css/index.css")
	if data.Path != "/srv/static/css/index.css" {
		t.Errorf("Path = %q", data.Path)
	}
	if data.Ext != ".css" {
		t.Errorf("Ext = %q", data.Ext)
	}
}

func TestSetChildResourcesData(t *testing.T) {
	uploads, _, _ := setupTestDirs(t)
	repo := NewRepository()

	writeTestFile(t, filepath.Join(uploads, "Цель", "файл один.jpg"), "image")
	writeTestFile(t, filepath.Join(uploads, "dir-linked", MetaDirName, StaticLinkName), "Tsel/fail odin.jpg\n")
	writeTestFile(t, filepath.Join(uploads, "dir-with-cover", MetaDirName, StaticLinkName), "Tsel/fail odin.jpg")
	writeTestFile(t, filepath.Join(uploads, "dir-with-cover", MetaDirName, "cover.PNG"), "cover")
	writeTestFile(t, filepath.Join(uploads, "target-link.link"), "Tsel/fail%20odin.jpg\n")
	writeTestFile(t, filepath.Join(uploads, "external.link"), "https://example.com/a b")
	writeTestFile(t, filepath.Join(uploads, "plain.txt"), "text")

	var root ResourceData
	repo.SetResourceData("", &root)
	var children []ResourceData
	repo.SetChildResourcesData(&root, &children)

	byName := make(map[string]ResourceData, len(children))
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

	targetLink, ok := byName["target-link.link"]
	if !ok {
		t.Fatalf("missing target-link.link child")
	}
	if targetLink.Type != fileTypeLink {
		t.Errorf("target-link type = %q", targetLink.Type)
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

	// Nonexistent full path is tolerated (ReadDir error is ignored).
	missing := ResourceData{Path: "missing", FullPath: filepath.Join(uploads, "missing")}
	var missingChildren []ResourceData
	repo.SetChildResourcesData(&missing, &missingChildren)
	if len(missingChildren) != 0 {
		t.Errorf("missing children = %v, want empty", missingChildren)
	}
}

func TestGetResizedImagePathNoResize(t *testing.T) {
	uploads, _, _ := setupTestDirs(t)
	repo := NewRepository()
	writeTestFile(t, filepath.Join(uploads, "photo.png"), "x")

	got, err := repo.GetResizedImagePath("photo.png", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(uploads, "photo.png") {
		t.Errorf("no-size path = %q", got)
	}

	got, err = repo.GetResizedImagePath("photo.png", "0", "0")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(uploads, "photo.png") {
		t.Errorf("zero-size path = %q", got)
	}

	got, err = repo.GetResizedImagePath("photo.png", "bad", "")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(uploads, "photo.png") {
		t.Errorf("invalid-size path = %q", got)
	}
}

func TestGetResizedImagePathCacheAndResize(t *testing.T) {
	uploads, _, cache := setupTestDirs(t)
	repo := NewRepository()

	cached := filepath.Join(cache, "10x20", "existing.png")
	writeTestFile(t, cached, "cached")
	got, err := repo.GetResizedImagePath("existing.png", "10", "20")
	if err != nil {
		t.Fatal(err)
	}
	if got != cached {
		t.Errorf("cached path = %q, want %q", got, cached)
	}

	writeTestFile(t, filepath.Join(uploads, "anim.gif"), "gif")
	got, err = repo.GetResizedImagePath("anim.gif", "10", "20")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(uploads, "anim.gif") {
		t.Errorf("gif path = %q", got)
	}

	makeTestPNG(t, filepath.Join(uploads, "photo.png"), 40, 20)
	got, err = repo.GetResizedImagePath("photo.png", "10", "10")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(cache, "10x10", "photo.png")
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
	got, err = repo.GetResizedImagePath("photo.png", "10", "10")
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("cached second path = %q, want %q", got, want)
	}
}

func TestGetResizedImagePathErrors(t *testing.T) {
	uploads, _, cache := setupTestDirs(t)
	repo := NewRepository()

	if _, err := repo.GetResizedImagePath("missing.png", "10", "10"); err == nil {
		t.Error("expected open error for missing image")
	}

	makeTestPNG(t, filepath.Join(uploads, "mkdir.png"), 20, 20)
	if err := os.WriteFile(filepath.Join(cache, "10x10"), []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetResizedImagePath("mkdir.png", "10", "10"); err == nil {
		t.Error("expected mkdir error when cache path parent is a file")
	}

	if err := os.Remove(filepath.Join(cache, "10x10")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cache, "10x10"), 0o755); err != nil {
		t.Fatal(err)
	}
	makeTestPNG(t, filepath.Join(uploads, "save.png"), 20, 20)
	blocker := filepath.Join(t.TempDir(), "blocker")
	writeTestFile(t, blocker, "x")
	if err := os.Symlink(filepath.Join(blocker, "nope"), filepath.Join(cache, "10x10", "save.png")); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetResizedImagePath("save.png", "10", "10"); err == nil {
		t.Error("expected save error when cache target cannot be created")
	}
}

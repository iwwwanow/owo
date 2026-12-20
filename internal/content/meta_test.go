package content

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDirectoryStaticData(t *testing.T) {
	store, root := setupStore(t)

	full := filepath.Join(root, "full")
	for _, name := range []string{
		StaticHtmlName, StaticCssName, StaticJsName, StaticMdName, "cover.png",
		StaticHeaderMdName, StaticHeaderHtmlName, StaticFooterMdName, StaticFooterHtmlName,
	} {
		writeTestFile(t, filepath.Join(full, MetaDirName, name), "data")
	}

	fullData := store.Resource("full")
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
	if fullData.Static.Header.MdPath != "full/.meta/header.md" {
		t.Errorf("Header.MdPath = %q", fullData.Static.Header.MdPath)
	}
	if fullData.Static.Header.HtmlPath != "full/.meta/header.html" {
		t.Errorf("Header.HtmlPath = %q", fullData.Static.Header.HtmlPath)
	}
	if fullData.Static.Footer.MdPath != "full/.meta/footer.md" {
		t.Errorf("Footer.MdPath = %q", fullData.Static.Footer.MdPath)
	}
	if fullData.Static.Footer.HtmlPath != "full/.meta/footer.html" {
		t.Errorf("Footer.HtmlPath = %q", fullData.Static.Footer.HtmlPath)
	}

	// Covers skip branches in findDirectoryCover and its empty result.
	loop := filepath.Join(root, "loopcover")
	if err := os.MkdirAll(filepath.Join(loop, MetaDirName, "aaa"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(loop, MetaDirName, "cover.txt"), "not valid")
	writeTestFile(t, filepath.Join(loop, MetaDirName, "notcover.png"), "wrong prefix")
	writeTestFile(t, filepath.Join(loop, MetaDirName, "cover-noext"), "wrong ext")

	loopData := store.Resource("loopcover")
	if loopData.Static.CoverPath != "" {
		t.Errorf("loopcover CoverPath = %q, want empty", loopData.Static.CoverPath)
	}

	// No .meta directory at all.
	noMeta := filepath.Join(root, "nometa")
	if err := os.Mkdir(noMeta, 0o755); err != nil {
		t.Fatal(err)
	}
	noMetaData := store.Resource("nometa")
	if noMetaData.Static.HtmlPath != "" || noMetaData.Static.CoverPath != "" ||
		noMetaData.Static.Header.MdPath != "" || noMetaData.Static.Header.HtmlPath != "" ||
		noMetaData.Static.Footer.MdPath != "" || noMetaData.Static.Footer.HtmlPath != "" {
		t.Errorf("nometa should have no static data: %+v", noMetaData.Static)
	}
	if got := findDirectoryCover("nometa", noMeta); got != "" {
		t.Errorf("findDirectoryCover without .meta = %q, want empty", got)
	}

	// .meta is a file, so ReadDir inside findDirectoryCover fails.
	metaFile := filepath.Join(root, "metafile")
	writeTestFile(t, filepath.Join(metaFile, MetaDirName), "not a dir")
	metaFileData := store.Resource("metafile")
	if metaFileData.Static.CoverPath != "" || metaFileData.Static.MdPath != "" {
		t.Errorf("metafile static = %+v", metaFileData.Static)
	}
}

func TestDirectoryCoverFallback(t *testing.T) {
	store, root := setupStore(t)

	t.Run("first image without .meta", func(t *testing.T) {
		dir := filepath.Join(root, "plain")
		writeTestFile(t, filepath.Join(dir, "b.jpg"), "b")
		writeTestFile(t, filepath.Join(dir, "a.PNG"), "a")
		writeTestFile(t, filepath.Join(dir, "cover.txt"), "not an image")
		writeTestFile(t, filepath.Join(dir, ".hidden.jpg"), "hidden")
		writeTestFile(t, filepath.Join(dir, "nested", "0.png"), "nested")

		data := store.Resource("plain")
		if data.Static.CoverPath != "plain/a.PNG" {
			t.Errorf("CoverPath = %q, want plain/a.PNG", data.Static.CoverPath)
		}
	})

	t.Run("first image with .meta but no cover", func(t *testing.T) {
		dir := filepath.Join(root, "withmeta")
		writeTestFile(t, filepath.Join(dir, MetaDirName, StaticMdName), "# Page")
		writeTestFile(t, filepath.Join(dir, "photo.jpeg"), "photo")

		data := store.Resource("withmeta")
		if data.Static.MdPath != "withmeta/.meta/index.md" {
			t.Errorf("MdPath = %q", data.Static.MdPath)
		}
		if data.Static.CoverPath != "withmeta/photo.jpeg" {
			t.Errorf("CoverPath = %q, want withmeta/photo.jpeg", data.Static.CoverPath)
		}
	})

	t.Run("explicit cover wins", func(t *testing.T) {
		dir := filepath.Join(root, "explicit")
		writeTestFile(t, filepath.Join(dir, MetaDirName, "cover.png"), "cover")
		writeTestFile(t, filepath.Join(dir, "a.png"), "image")

		data := store.Resource("explicit")
		if data.Static.CoverPath != "explicit/.meta/cover.png" {
			t.Errorf("CoverPath = %q, want explicit/.meta/cover.png", data.Static.CoverPath)
		}
	})

	t.Run("explicit video cover wins", func(t *testing.T) {
		dir := filepath.Join(root, "explicit-video")
		writeTestFile(t, filepath.Join(dir, MetaDirName, "cover.mp4"), "cover")
		writeTestFile(t, filepath.Join(dir, "a.png"), "image")

		data := store.Resource("explicit-video")
		if data.Static.CoverPath != "explicit-video/.meta/cover.mp4" {
			t.Errorf("CoverPath = %q, want explicit-video/.meta/cover.mp4", data.Static.CoverPath)
		}
	})

	t.Run("meta file does not block fallback", func(t *testing.T) {
		dir := filepath.Join(root, "metafile-image")
		writeTestFile(t, filepath.Join(dir, MetaDirName), "not a dir")
		writeTestFile(t, filepath.Join(dir, "photo.webp"), "image")

		data := store.Resource("metafile-image")
		if data.Static.CoverPath != "metafile-image/photo.webp" {
			t.Errorf("CoverPath = %q, want metafile-image/photo.webp", data.Static.CoverPath)
		}
	})

	t.Run("marker images are visible fallback candidates", func(t *testing.T) {
		dir := filepath.Join(root, "markers")
		writeTestFile(t, filepath.Join(dir, "z.png"), "image")
		writeTestFile(t, filepath.Join(dir, "!photo.png"), "pinned image")

		data := store.Resource("markers")
		if data.Static.CoverPath != "markers/!photo.png" {
			t.Errorf("CoverPath = %q, want markers/!photo.png", data.Static.CoverPath)
		}
	})

	t.Run("no visible images", func(t *testing.T) {
		dir := filepath.Join(root, "noimages")
		writeTestFile(t, filepath.Join(dir, ".hidden.jpg"), "hidden")
		writeTestFile(t, filepath.Join(dir, "nested", "photo.png"), "nested")
		writeTestFile(t, filepath.Join(dir, "cover.txt"), "text")

		data := store.Resource("noimages")
		if data.Static.CoverPath != "" {
			t.Errorf("CoverPath = %q, want empty", data.Static.CoverPath)
		}
	})

	t.Run("read dir error", func(t *testing.T) {
		if got := findFirstDirectoryImage("missing", filepath.Join(root, "missing")); got != "" {
			t.Errorf("findFirstDirectoryImage(missing) = %q, want empty", got)
		}
	})
}

func TestResourceStaticAndMetaData(t *testing.T) {
	store, root := setupStore(t)
	writeTestFile(t, filepath.Join(root, "text.txt"), "text content")
	writeTestFile(t, filepath.Join(root, "other.bin"), "other content")
	writeTestFile(t, filepath.Join(root, "clip.mp4"), "video")
	writeTestFile(t, filepath.Join(root, "photo.png"), "image")
	writeTestFile(t, filepath.Join(root, "link.link"), "target/path")
	missing := filepath.Join(root, "missing.bin")

	t.Run("image", func(t *testing.T) {
		data := store.Resource("photo.png")
		if data.Static.CoverPath != "photo.png" {
			t.Fatalf("image cover = %q", data.Static.CoverPath)
		}
	})

	t.Run("video", func(t *testing.T) {
		data := store.Resource("clip.mp4")
		if data.Static.CoverPath != "clip.mp4" {
			t.Fatalf("video cover = %q", data.Static.CoverPath)
		}
	})

	t.Run("text", func(t *testing.T) {
		data := store.Resource("text.txt")
		if data.Static.Content != "text content" {
			t.Fatalf("text content = %q", data.Static.Content)
		}
		if data.Meta.Description != "text content" {
			t.Fatalf("text description = %q", data.Meta.Description)
		}
	})

	t.Run("other", func(t *testing.T) {
		data := store.Resource("other.bin")
		if data.Static.Content != "other content" {
			t.Fatalf("other content = %q", data.Static.Content)
		}
		if data.Meta.Description != "other content" {
			t.Fatalf("other description = %q", data.Meta.Description)
		}
	})

	t.Run("link file is ordinary other content", func(t *testing.T) {
		data := store.Resource("link.link")
		if data.Kind != KindOther || data.Static.Content != "target/path" {
			t.Fatalf("link resource = %+v", data)
		}
	})

	t.Run("missing other", func(t *testing.T) {
		data := Resource{Kind: KindOther, FullPath: missing}
		applyStatic(&data)
		if data.Static.Content != "" {
			t.Fatalf("missing other content = %q", data.Static.Content)
		}
	})

	t.Run("missing text metadata", func(t *testing.T) {
		data := Resource{Kind: KindText, FullPath: missing}
		applyMeta(&data)
		if data.Meta.Description != "" {
			t.Fatalf("missing text description = %q", data.Meta.Description)
		}
	})

	t.Run("directory", func(t *testing.T) {
		data := Resource{Kind: KindDir, Path: "folder", FullPath: filepath.Join(root, "folder")}
		applyStatic(&data)
		applyMeta(&data)
		if data.Meta.Description != "" {
			t.Fatalf("directory description should stay empty: %q", data.Meta.Description)
		}
	})
}

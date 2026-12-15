package content

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDirectoryStaticData(t *testing.T) {
	store, root := setupStore(t)

	full := filepath.Join(root, "full")
	for _, name := range []string{StaticHtmlName, StaticCssName, StaticJsName, StaticMdName, "cover.png"} {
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
	if noMetaData.Static.HtmlPath != "" || noMetaData.Static.CoverPath != "" {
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

	t.Run("link content", func(t *testing.T) {
		data := store.Resource("link.link")
		if data.Kind != KindLink || data.Static.Content != "target/path" {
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

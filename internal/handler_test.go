package internal

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestHandleResource(t *testing.T) {
	uploads, _, _ := setupTestDirs(t)
	useTemplates(t)

	writeTestFile(t, filepath.Join(uploads, "page", MetaDirName, StaticMdName), "# Hello\n\n[link](https://example.com)\n")
	writeTestFile(t, filepath.Join(uploads, "page", MetaDirName, StaticCssName), "body{}")
	writeTestFile(t, filepath.Join(uploads, "page", MetaDirName, "cover.png"), "cover")
	writeTestFile(t, filepath.Join(uploads, "page", "item.txt"), "item content")
	writeTestFile(t, filepath.Join(uploads, "page", "_Section One", "child.txt"), "child content")
	writeTestFile(t, filepath.Join(uploads, "page", "_Section One", ".hidden.txt"), "hidden")

	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(*renderer, *NewRepository())

	html, err := handler.HandleResource("page", "example.com:8080")
	if err != nil {
		t.Fatalf("HandleResource error: %v", err)
	}
	page := string(html)

	for _, want := range []string{
		"<h5>example.com:8080</h5>",
		"/page/.meta/index.css?static",
		`<h1 id="hello">Hello</h1>`,
		`href="https://example.com"`,
		`id="card-page-item.txt"`,
		"/page/item.txt",
		"item.txt",
		"Section One",
		"section-one",
		`id="card-page-_Section%20One-child.txt"`,
		"hidden",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("rendered page missing %q\n%s", want, page)
		}
	}

	// Missing resource still renders a page with the host header.
	html, err = handler.HandleResource("no-such", "fallback.host")
	if err != nil {
		t.Fatalf("HandleResource missing error: %v", err)
	}
	if !strings.Contains(string(html), "<h5>fallback.host</h5>") {
		t.Errorf("missing resource page missing host header:\n%s", html)
	}
}

func TestHandleStaticAndResize(t *testing.T) {
	uploads, _, cache := setupTestDirs(t)
	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(*renderer, *NewRepository())

	staticData := handler.HandleStatic("/srv/static", "css/app.css")
	if staticData.Path != "/srv/static/css/app.css" || staticData.Ext != ".css" {
		t.Errorf("HandleStatic = %+v", staticData)
	}

	makeTestPNG(t, filepath.Join(uploads, "photo.png"), 20, 20)
	resized := handler.HandleImageResize("photo.png", "10", "10")
	wantPath := filepath.Join(cache, "10x10", "photo.png")
	if resized.Path != wantPath || resized.Ext != ".png" {
		t.Errorf("HandleImageResize = %+v, want path %q", resized, wantPath)
	}

	fallback := handler.HandleImageResize("missing.png", "10", "10")
	if fallback.Path != filepath.Join(uploads, "missing.png") || fallback.Ext != ".png" {
		t.Errorf("HandleImageResize fallback = %+v", fallback)
	}
}

func TestMapDataToPropsBranches(t *testing.T) {
	uploads, _, _ := setupTestDirs(t)
	writeTestFile(t, filepath.Join(uploads, "docs", MetaDirName, StaticMdName), "# Markdown")
	renderer, err := NewRenderer()
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(*renderer, *NewRepository())

	t.Run("image and video content path", func(t *testing.T) {
		for _, typ := range []string{fileTypeImage, fileTypeVideo} {
			props := ResourcePageProps{}
			data := ResourceData{Name: "файл.png", Path: "dir/файл.png", Type: typ}
			handler.mapDataToProps(&props, &data, nil)
			if props.Resource.ContentPath != "dir/fail.png" {
				t.Errorf("%s ContentPath = %q", typ, props.Resource.ContentPath)
			}
			if props.Resources == nil || props.HiddenResources == nil || props.Sections == nil {
				t.Errorf("%s slices should be initialized: %+v", typ, props)
			}
		}
	})

	t.Run("markdown and sections", func(t *testing.T) {
		props := ResourcePageProps{}
		data := ResourceData{
			Name:   "_root",
			Path:   "docs",
			Type:   fileTypeDir,
			Meta:   MetaData{Title: "Page title", Description: "Page desc"},
			Static: StaticData{HtmlPath: "docs/.meta/index.html", CssPath: "css/стиль.css", JsPath: "js/скрипт.js", CoverPath: "c.png", MdPath: "docs/.meta/index.md"},
		}
		children := []ResourceData{
			{Name: ".hidden", Path: "docs/.hidden", Type: fileTypeText},
			{
				Name:     "_Мой раздел",
				Path:     "docs/_Мой раздел",
				Type:     fileTypeDir,
				FullPath: filepath.Join(uploads, "docs", "_Мой раздел"),
				Static:   StaticData{CoverPath: "docs/_Мой раздел/cover.mp4"},
			},
			{
				Name:       "a.link",
				Path:       "docs/a.link",
				Type:       fileTypeLink,
				Static:     StaticData{CoverPath: "docs/a.link/cover.webm"},
				Meta:       MetaData{Description: "link desc"},
				LinkTarget: "target",
			},
			{Name: "note.txt", Path: "docs/note.txt", Type: fileTypeText},
		}

		// Populate real section children on disk.
		writeTestFile(t, filepath.Join(uploads, "docs", "_Мой раздел", "grand.txt"), "grand")
		writeTestFile(t, filepath.Join(uploads, "docs", "_Мой раздел", ".hidden.txt"), "hidden")
		writeTestFile(t, filepath.Join(uploads, "docs", "_Мой раздел", "g.link"), "https://example.com")
		writeTestFile(t, filepath.Join(uploads, "docs", "_Мой раздел", "movie.mov"), "video")
		writeTestFile(t, filepath.Join(uploads, "docs", "_Мой раздел", "sub", "x.txt"), "x")

		handler.mapDataToProps(&props, &data, &children)

		if props.Page.Title != "Page title" || props.Page.Description != "Page desc" {
			t.Errorf("Page meta = %+v", props.Page)
		}
		if props.Page.Html != "docs/.meta/index.html" || props.Page.Css != "css/stil.css" || props.Page.Js != "js/skript.js" || props.Page.Cover != "c.png" {
			t.Errorf("Page static = %+v", props.Page)
		}
		if props.Resource.Type != "html" || !strings.Contains(string(props.Resource.HtmlContent), "Markdown") {
			t.Errorf("Resource markdown = %+v", props.Resource)
		}
		if len(props.Resources) != 0 {
			t.Errorf("root starting with _ should move resources to hidden: %+v", props.Resources)
		}
		if len(props.HiddenResources) != 3 {
			t.Errorf("HiddenResources len = %d, want 3: %+v", len(props.HiddenResources), props.HiddenResources)
		}
		if len(props.Sections) != 1 {
			t.Fatalf("Sections = %+v", props.Sections)
		}
		section := props.Sections[0]
		if section.Label != "Мой раздел" || section.Slug != "moi-razdel" {
			t.Errorf("section label/slug = %q/%q", section.Label, section.Slug)
		}
		if len(section.Resources) != 4 {
			t.Fatalf("section resources = %+v", section.Resources)
		}
		byPath := make(map[string]ChildResourceProps)
		for _, r := range section.Resources {
			byPath[r.Path] = r
		}
		gcPrefix := "docs/_Moi%20razdel/"
		if r := byPath[gcPrefix+"g.link"]; r.Title != "g" {
			t.Errorf("grandchild link title = %q", r.Title)
		}
		if r := byPath[gcPrefix+"movie.mov"]; !r.CoverIsVideo {
			t.Errorf("movie.mov CoverIsVideo = false, props = %+v", r)
		}
		if r := byPath[gcPrefix+"sub"]; !r.IsDir {
			t.Errorf("sub IsDir = false, props = %+v", r)
		}
		if _, ok := byPath[gcPrefix+".hidden.txt"]; ok {
			t.Errorf("hidden grandchild should be skipped")
		}

		// The root child link logic is tested separately without the _root move.
		props2 := ResourcePageProps{}
		rootData := ResourceData{Name: "root", Type: fileTypeDir}
		linkChild := ResourceData{
			Name:   "a.link",
			Path:   "a.link",
			Type:   fileTypeLink,
			Static: StaticData{CoverPath: "cover.webm"},
			Meta:   MetaData{Description: "desc"},
		}
		handler.mapDataToProps(&props2, &rootData, &[]ResourceData{linkChild})
		if len(props2.Resources) != 1 {
			t.Fatalf("Resources = %+v", props2.Resources)
		}
		if got := props2.Resources[0]; got.ID != "card-a.link" || got.Title != "a" || got.Cover != "cover.webm" || !got.CoverIsVideo || got.Description != "desc" {
			t.Errorf("link card props = %+v", got)
		}
	})

	t.Run("markdown read error", func(t *testing.T) {
		props := ResourcePageProps{}
		data := ResourceData{Name: "docs", Type: fileTypeDir, Static: StaticData{MdPath: "missing.md"}}
		handler.mapDataToProps(&props, &data, &[]ResourceData{})
		if props.Resource.Type != "html" || props.Resource.HtmlContent != "" {
			t.Errorf("missing markdown props = %+v", props.Resource)
		}
	})
}

func TestIsVideoExt(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"a.mp4", true},
		{"a.MP4", true},
		{"a.webm", true},
		{"a.mov", true},
		{"a.jpg", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := isVideoExt(tc.path); got != tc.want {
			t.Errorf("isVideoExt(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestConvertMDToHTML(t *testing.T) {
	out := string(convertMDToHTML([]byte("# Title\n\n[site](https://example.com)\n\n**bold**\n")))
	for _, want := range []string{
		`<h1 id="title">Title</h1>`,
		`<a href="https://example.com" target="_blank">site</a>`,
		`<strong>bold</strong>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("convertMDToHTML missing %q\ngot: %s", want, out)
		}
	}
	if got := string(convertMDToHTML(nil)); got != "" {
		t.Errorf("convertMDToHTML(nil) = %q, want empty", got)
	}
}

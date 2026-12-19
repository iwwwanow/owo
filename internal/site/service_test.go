package site

import (
	"errors"
	"testing"

	"github.com/iwwwanow/owo/internal/content"
)

type fakeReader struct {
	resources  map[string]content.Resource
	children   map[string][]content.Resource
	files      map[string][]byte
	readErrors map[string]error
}

func (f *fakeReader) Resource(path string) content.Resource {
	return f.resources[path]
}

func (f *fakeReader) Children(resource content.Resource) []content.Resource {
	return f.children[resource.Path]
}

func (f *fakeReader) ReadFile(path string) ([]byte, error) {
	if err := f.readErrors[path]; err != nil {
		return nil, err
	}
	data, ok := f.files[path]
	if !ok {
		return nil, errors.New("file not found")
	}
	return data, nil
}

func TestResourcePageBuildsProps(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]content.Resource{
			"docs": {
				Name: "docs",
				Path: "docs",
				Kind: content.KindDir,
				Meta: content.Meta{Title: "Page title", Description: "Page desc"},
				Static: content.Static{
					HtmlPath:  "docs/.meta/index.html",
					CssPath:   "css/стиль.css",
					JsPath:    "js/скрипт.js",
					CoverPath: "c.png",
					MdPath:    "docs/.meta/index.md",
				},
			},
		},
		files: map[string][]byte{
			"docs/.meta/index.md": []byte("# Markdown"),
		},
		children: map[string][]content.Resource{
			"docs": {
				{Name: ".hidden", Path: "docs/.hidden", Kind: content.KindText},
				{
					Name:   "_Мой раздел",
					Path:   "docs/_Мой раздел",
					Kind:   content.KindDir,
					Static: content.Static{CoverPath: "docs/_Мой раздел/cover.mp4"},
				},
				{
					Name:       "a.link",
					Path:       "docs/a.link",
					Kind:       content.KindLink,
					Static:     content.Static{CoverPath: "docs/a.link/cover.webm"},
					Meta:       content.Meta{Description: "link desc"},
					LinkTarget: "target",
				},
				{Name: "note.txt", Path: "docs/note.txt", Kind: content.KindText},
				{Name: "_note.txt", Path: "docs/_note.txt", Kind: content.KindText},
			},
			"docs/_Мой раздел": {
				{Name: ".hidden.txt", Path: "docs/_Мой раздел/.hidden.txt", Kind: content.KindText},
				{
					Name:       "g.link",
					Path:       "docs/_Мой раздел/g.link",
					Kind:       content.KindLink,
					Meta:       content.Meta{Description: "grandchild link"},
					Static:     content.Static{CoverPath: "docs/_Мой раздел/g.link/cover.webm"},
					LinkTarget: "https://example.com",
				},
				{
					Name:   "movie.mov",
					Path:   "docs/_Мой раздел/movie.mov",
					Kind:   content.KindVideo,
					Static: content.Static{CoverPath: "docs/_Мой раздел/movie.mov"},
				},
				{
					Name:   "sub",
					Path:   "docs/_Мой раздел/sub",
					Kind:   content.KindDir,
					Static: content.Static{CoverPath: "docs/_Мой раздел/sub"},
				},
			},
		},
	}

	service := NewService(reader)
	props := service.ResourcePage("docs", "example.com:8080", Config{})

	if props.Header.Title != "example.com:8080" {
		t.Errorf("Header.Title = %q", props.Header.Title)
	}
	if props.Page.Title != "Page title" || props.Page.Description != "Page desc" {
		t.Errorf("Page meta = %+v", props.Page)
	}
	if props.Page.Html != "docs/.meta/index.html" ||
		props.Page.Css != "css/stil.css" ||
		props.Page.Js != "js/skript.js" ||
		props.Page.Cover != "c.png" {
		t.Errorf("Page static = %+v", props.Page)
	}
	if props.Resource.Type != "html" || string(props.Resource.Markdown) != "# Markdown" {
		t.Errorf("Resource markdown = %+v", props.Resource)
	}
	if len(props.HiddenResources) != 1 {
		t.Fatalf("HiddenResources = %+v", props.HiddenResources)
	}
	if got := props.HiddenResources[0]; got.ID != "card-docs-.hidden" || got.Path != "docs/.hidden" || got.Title != ".hidden" {
		t.Errorf("hidden child = %+v", got)
	}
	if len(props.Resources) != 3 {
		t.Fatalf("Resources = %+v", props.Resources)
	}
	byPath := make(map[string]ChildResource, len(props.Resources))
	for _, resource := range props.Resources {
		byPath[resource.Path] = resource
	}
	link := byPath["docs/a.link"]
	if link.ID != "card-docs-a.link" || link.Title != "a" ||
		link.Description != "link desc" || link.Cover != "docs/a.link/cover.webm" ||
		!link.CoverIsVideo || link.IsDir {
		t.Errorf("link card props = %+v", link)
	}
	if got := byPath["docs/note.txt"]; got.Title != "note.txt" || got.ID != "card-docs-note.txt" {
		t.Errorf("note card props = %+v", got)
	}
	if got := byPath["docs/_note.txt"]; got.Title != "_note.txt" || got.IsDir {
		t.Errorf("underscore file card props = %+v", got)
	}

	if len(props.Sections) != 1 {
		t.Fatalf("Sections = %+v", props.Sections)
	}
	section := props.Sections[0]
	if section.Label != "Мой раздел" || section.Slug != "moi-razdel" {
		t.Errorf("section label/slug = %q/%q", section.Label, section.Slug)
	}
	if len(section.Resources) != 3 {
		t.Fatalf("section resources = %+v", section.Resources)
	}
	sectionByPath := make(map[string]ChildResource, len(section.Resources))
	for _, resource := range section.Resources {
		sectionByPath[resource.Path] = resource
	}
	gcPrefix := "docs/_Moi%20razdel/"
	if got := sectionByPath[gcPrefix+"g.link"]; got.Title != "g" || got.Description != "grandchild link" || !got.CoverIsVideo || got.IsDir {
		t.Errorf("link grandchild = %+v", got)
	}
	if got := sectionByPath[gcPrefix+"movie.mov"]; !got.CoverIsVideo || got.Title != "movie.mov" {
		t.Errorf("video grandchild = %+v", got)
	}
	if got := sectionByPath[gcPrefix+"sub"]; !got.IsDir || got.CoverIsVideo {
		t.Errorf("dir grandchild = %+v", got)
	}
}

func TestResourcePageRootUnderscoreMovesResourcesToHidden(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]content.Resource{
			"root": {
				Name: "_root",
				Path: "root",
				Kind: content.KindDir,
			},
		},
		children: map[string][]content.Resource{
			"root": {
				{Name: ".hidden", Path: "root/.hidden", Kind: content.KindText},
				{Name: "note.txt", Path: "root/note.txt", Kind: content.KindText},
				{Name: "other.txt", Path: "root/other.txt", Kind: content.KindText},
			},
		},
	}

	props := NewService(reader).ResourcePage("root", "host", Config{})
	if len(props.Resources) != 0 {
		t.Errorf("Resources = %+v, want empty", props.Resources)
	}
	if len(props.HiddenResources) != 3 {
		t.Fatalf("HiddenResources = %+v, want 3", props.HiddenResources)
	}
	if props.HiddenResources[0].Title != ".hidden" ||
		props.HiddenResources[1].Title != "note.txt" ||
		props.HiddenResources[2].Title != "other.txt" {
		t.Errorf("HiddenResources order = %+v", props.HiddenResources)
	}
}

func TestResourcePageMarkdownReadError(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]content.Resource{
			"docs": {
				Name:   "docs",
				Path:   "docs",
				Kind:   content.KindDir,
				Static: content.Static{MdPath: "missing.md"},
			},
		},
		readErrors: map[string]error{"missing.md": errors.New("read failed")},
	}

	props := NewService(reader).ResourcePage("docs", "host", Config{})
	if props.Resource.Type != "html" {
		t.Errorf("Resource.Type = %q, want html", props.Resource.Type)
	}
	if props.Resource.Markdown != nil {
		t.Errorf("Resource.Markdown = %q, want nil", props.Resource.Markdown)
	}
}

func TestResourcePageContentPaths(t *testing.T) {
	for _, kind := range []content.Kind{content.KindImage, content.KindVideo} {
		t.Run(string(kind), func(t *testing.T) {
			reader := &fakeReader{
				resources: map[string]content.Resource{
					"dir": {
						Name:   "файл.png",
						Path:   "dir/файл.png",
						Kind:   kind,
						Static: content.Static{Content: "raw"},
					},
				},
			}

			props := NewService(reader).ResourcePage("dir", "host", Config{})
			if props.Resource.Type != string(kind) {
				t.Errorf("Resource.Type = %q, want %q", props.Resource.Type, kind)
			}
			if props.Resource.ContentPath != "dir/fail.png" {
				t.Errorf("Resource.ContentPath = %q", props.Resource.ContentPath)
			}
			if props.Resource.Content != "raw" {
				t.Errorf("Resource.Content = %q", props.Resource.Content)
			}
			if props.Resources == nil || props.HiddenResources == nil || props.Sections == nil {
				t.Errorf("slices should be initialized: %+v", props)
			}
		})
	}
}

func TestResourcePageHiddenItemsConfig(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]content.Resource{
			"root":        {Name: "root", Path: "root", Kind: content.KindDir},
			"hidden-page": {Name: "_hidden", Path: "hidden-page", Kind: content.KindDir},
		},
		children: map[string][]content.Resource{
			"root": {
				{Name: ".hidden", Path: "root/.hidden", Kind: content.KindText},
				{Name: "note.txt", Path: "root/note.txt", Kind: content.KindText},
				{
					Name: "_section",
					Path: "root/_section",
					Kind: content.KindDir,
				},
			},
			"root/_section": {
				{Name: ".grandchild", Path: "root/_section/.grandchild", Kind: content.KindText},
				{Name: "visible.txt", Path: "root/_section/visible.txt", Kind: content.KindText},
			},
			"hidden-page": {
				{Name: ".dot.txt", Path: "hidden-page/.dot.txt", Kind: content.KindText},
				{Name: "child.txt", Path: "hidden-page/child.txt", Kind: content.KindText},
			},
		},
	}

	service := NewService(reader)

	props := service.ResourcePage("root", "host", Config{HideItems: true})
	if !props.Config.HideItems {
		t.Fatalf("PageData.Config = %+v, want HideItems true", props.Config)
	}
	if len(props.HiddenResources) != 0 {
		t.Fatalf("HiddenResources = %+v, want empty", props.HiddenResources)
	}
	for _, resource := range props.Resources {
		if resource.Title == ".hidden" {
			t.Fatalf("dot child leaked into Resources: %+v", props.Resources)
		}
	}
	if len(props.Sections) != 1 || len(props.Sections[0].Resources) != 1 {
		t.Fatalf("Sections = %+v, want one section with one resource", props.Sections)
	}
	if props.Sections[0].Resources[0].Title != "visible.txt" {
		t.Fatalf("section resources = %+v", props.Sections[0].Resources)
	}

	hiddenPage := service.ResourcePage("hidden-page", "host", Config{HideItems: true})
	if len(hiddenPage.Resources) != 0 {
		t.Fatalf("hidden page Resources = %+v, want empty", hiddenPage.Resources)
	}
	if len(hiddenPage.HiddenResources) != 1 || hiddenPage.HiddenResources[0].Title != "child.txt" {
		t.Fatalf("hidden page HiddenResources = %+v, want inherited child.txt", hiddenPage.HiddenResources)
	}
}

func TestResourcePageTextContent(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]content.Resource{
			"plain": {
				Name:   "plain.txt",
				Path:   "plain.txt",
				Kind:   content.KindText,
				Static: content.Static{Content: "plain content"},
			},
		},
	}

	props := NewService(reader).ResourcePage("plain", "host", Config{})
	if props.Resource.Type != string(content.KindText) {
		t.Errorf("Resource.Type = %q", props.Resource.Type)
	}
	if props.Resource.Content != "plain content" {
		t.Errorf("Resource.Content = %q", props.Resource.Content)
	}
	if props.Resource.ContentPath != "" {
		t.Errorf("Resource.ContentPath = %q, want empty", props.Resource.ContentPath)
	}
}

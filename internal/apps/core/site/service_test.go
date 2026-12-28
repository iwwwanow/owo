package site

import (
	"errors"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

type fakeReader struct {
	resources  map[string]domain.Resource
	children   map[string][]domain.Resource
	files      map[string][]byte
	readErrors map[string]error
}

func (f *fakeReader) Resource(path string) domain.Resource {
	return f.resources[path]
}

func (f *fakeReader) Children(resource domain.Resource) []domain.Resource {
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
		resources: map[string]domain.Resource{
			"docs": {
				Name: "docs",
				Path: "docs",
				Kind: domain.KindDir,
				Meta: domain.Meta{Title: "Page title", Description: "Page desc"},
				Static: domain.Static{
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
		children: map[string][]domain.Resource{
			"docs": {
				{Name: ".hidden", Path: "docs/.hidden", Kind: domain.KindText},
				{
					Name:   "_Мой раздел",
					Path:   "docs/_Мой раздел",
					Kind:   domain.KindDir,
					Static: domain.Static{CoverPath: "docs/_Мой раздел/cover.mp4"},
				},
				{
					Name:   "a.link",
					Path:   "docs/a.link",
					Kind:   domain.KindOther,
					Static: domain.Static{CoverPath: "docs/a.link/cover.webm"},
					Meta:   domain.Meta{Description: "link desc"},
				},
				{Name: "note.txt", Path: "docs/note.txt", Kind: domain.KindText},
				{Name: "_note.txt", Path: "docs/_note.txt", Kind: domain.KindText},
			},
			"docs/_Мой раздел": {
				{Name: ".hidden.txt", Path: "docs/_Мой раздел/.hidden.txt", Kind: domain.KindText},
				{
					Name:   "g.link",
					Path:   "docs/_Мой раздел/g.link",
					Kind:   domain.KindOther,
					Meta:   domain.Meta{Description: "grandchild link"},
					Static: domain.Static{CoverPath: "docs/_Мой раздел/g.link/cover.webm"},
				},
				{
					Name:   "movie.mov",
					Path:   "docs/_Мой раздел/movie.mov",
					Kind:   domain.KindVideo,
					Static: domain.Static{CoverPath: "docs/_Мой раздел/movie.mov"},
				},
				{
					Name:   "sub",
					Path:   "docs/_Мой раздел/sub",
					Kind:   domain.KindDir,
					Static: domain.Static{CoverPath: "docs/_Мой раздел/sub"},
				},
			},
		},
	}

	service := NewService(reader)
	props := service.ResourcePage("docs", "example.com:8080", domain.PageConfig{})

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
	byPath := make(map[string]domain.ChildResource, len(props.Resources))
	for _, resource := range props.Resources {
		byPath[resource.Path] = resource
	}
	link := byPath["docs/a.link"]
	if link.ID != "card-docs-a.link" || link.Title != "a.link" ||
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
	sectionByPath := make(map[string]domain.ChildResource, len(section.Resources))
	for _, resource := range section.Resources {
		sectionByPath[resource.Path] = resource
	}
	gcPrefix := "docs/_Moi%20razdel/"
	if got := sectionByPath[gcPrefix+"g.link"]; got.Title != "g.link" || got.Description != "grandchild link" || !got.CoverIsVideo || got.IsDir {
		t.Errorf("link grandchild = %+v", got)
	}
	if got := sectionByPath[gcPrefix+"movie.mov"]; !got.CoverIsVideo || got.Title != "movie.mov" {
		t.Errorf("video grandchild = %+v", got)
	}
	if got := sectionByPath[gcPrefix+"sub"]; !got.IsDir || got.CoverIsVideo {
		t.Errorf("dir grandchild = %+v", got)
	}
}

func TestResourcePageHeaderFooterExtensions(t *testing.T) {
	newReader := func() *fakeReader {
		return &fakeReader{
			resources: map[string]domain.Resource{
				"docs": {
					Name: "docs",
					Path: "docs",
					Kind: domain.KindDir,
					Static: domain.Static{
						Header: domain.Extension{
							MdPath:   "docs/.meta/header.md",
							HtmlPath: "docs/.meta/header.html",
						},
						Footer: domain.Extension{
							MdPath:   "docs/.meta/footer.md",
							HtmlPath: "docs/.meta/footer.html",
						},
					},
				},
				"bare": {Name: "bare", Path: "bare", Kind: domain.KindDir},
				"broken": {
					Name: "broken",
					Path: "broken",
					Kind: domain.KindDir,
					Static: domain.Static{
						Header: domain.Extension{
							MdPath:   "broken/header.md",
							HtmlPath: "broken/header.html",
						},
						Footer: domain.Extension{
							MdPath:   "broken/footer.md",
							HtmlPath: "broken/footer.html",
						},
					},
				},
			},
			files: map[string][]byte{
				"docs/.meta/header.md":   []byte("Header *md*"),
				"docs/.meta/header.html": []byte("<b>header html</b>"),
				"docs/.meta/footer.md":   []byte("Footer md"),
				"docs/.meta/footer.html": []byte("<i>footer html</i>"),
			},
			readErrors: map[string]error{
				"broken/header.md":   errors.New("read failed"),
				"broken/header.html": errors.New("read failed"),
				"broken/footer.md":   errors.New("read failed"),
				"broken/footer.html": errors.New("read failed"),
			},
		}
	}

	t.Run("flags enabled load markdown and html", func(t *testing.T) {
		props := NewService(newReader()).ResourcePage("docs", "host", domain.PageConfig{
			HeaderExtendContent: true,
			FooterExtendContent: true,
		})
		if string(props.Header.Extension.Markdown) != "Header *md*" {
			t.Errorf("header markdown = %q", props.Header.Extension.Markdown)
		}
		if props.Header.Extension.HTML != "<b>header html</b>" {
			t.Errorf("header html = %q", props.Header.Extension.HTML)
		}
		if string(props.Footer.Markdown) != "Footer md" {
			t.Errorf("footer markdown = %q", props.Footer.Markdown)
		}
		if props.Footer.HTML != "<i>footer html</i>" {
			t.Errorf("footer html = %q", props.Footer.HTML)
		}
	})

	t.Run("flags disabled leave extensions empty", func(t *testing.T) {
		props := NewService(newReader()).ResourcePage("docs", "host", domain.PageConfig{})
		if props.Header.Extension.Markdown != nil || props.Header.Extension.HTML != "" {
			t.Errorf("header extension = %+v, want empty", props.Header.Extension)
		}
		if props.Footer.Markdown != nil || props.Footer.HTML != "" {
			t.Errorf("footer extension = %+v, want empty", props.Footer)
		}
	})

	t.Run("flags enabled without files", func(t *testing.T) {
		props := NewService(newReader()).ResourcePage("bare", "host", domain.PageConfig{
			HeaderExtendContent: true,
			FooterExtendContent: true,
		})
		if props.Header.Extension.Markdown != nil || props.Header.Extension.HTML != "" ||
			props.Footer.Markdown != nil || props.Footer.HTML != "" {
			t.Errorf("bare extensions = %+v / %+v, want empty", props.Header.Extension, props.Footer)
		}
	})

	t.Run("read errors leave extensions empty", func(t *testing.T) {
		props := NewService(newReader()).ResourcePage("broken", "host", domain.PageConfig{
			HeaderExtendContent: true,
			FooterExtendContent: true,
		})
		if props.Header.Extension.Markdown != nil || props.Header.Extension.HTML != "" ||
			props.Footer.Markdown != nil || props.Footer.HTML != "" {
			t.Errorf("broken extensions = %+v / %+v, want empty", props.Header.Extension, props.Footer)
		}
	})
}

func TestResourcePageRootUnderscoreMovesResourcesToHidden(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]domain.Resource{
			"root": {
				Name: "_root",
				Path: "root",
				Kind: domain.KindDir,
			},
		},
		children: map[string][]domain.Resource{
			"root": {
				{Name: ".hidden", Path: "root/.hidden", Kind: domain.KindText},
				{Name: "note.txt", Path: "root/note.txt", Kind: domain.KindText},
				{Name: "other.txt", Path: "root/other.txt", Kind: domain.KindText},
			},
		},
	}

	props := NewService(reader).ResourcePage("root", "host", domain.PageConfig{})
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
		resources: map[string]domain.Resource{
			"docs": {
				Name:   "docs",
				Path:   "docs",
				Kind:   domain.KindDir,
				Static: domain.Static{MdPath: "missing.md"},
			},
		},
		readErrors: map[string]error{"missing.md": errors.New("read failed")},
	}

	props := NewService(reader).ResourcePage("docs", "host", domain.PageConfig{})
	if props.Resource.Type != "html" {
		t.Errorf("Resource.Type = %q, want html", props.Resource.Type)
	}
	if props.Resource.Markdown != nil {
		t.Errorf("Resource.Markdown = %q, want nil", props.Resource.Markdown)
	}
}

func TestResourcePageContentPaths(t *testing.T) {
	for _, kind := range []domain.Kind{domain.KindImage, domain.KindVideo} {
		t.Run(string(kind), func(t *testing.T) {
			reader := &fakeReader{
				resources: map[string]domain.Resource{
					"dir": {
						Name:   "файл.png",
						Path:   "dir/файл.png",
						Kind:   kind,
						Static: domain.Static{Content: "raw"},
					},
				},
			}

			props := NewService(reader).ResourcePage("dir", "host", domain.PageConfig{})
			if props.Resource.Type != string(kind) {
				t.Errorf("Resource.Type = %q, want %q", props.Resource.Type, kind)
			}
			if props.Resource.ContentPath != "dir/fail.png" {
				t.Errorf("Resource.ContentPath = %q", props.Resource.ContentPath)
			}
			if props.Resource.Content != "raw" {
				t.Errorf("Resource.Content = %q", props.Resource.Content)
			}
			if props.Resources == nil || props.DemotedResources == nil || props.HiddenResources == nil || props.Sections == nil {
				t.Errorf("slices should be initialized: %+v", props)
			}
		})
	}
}

func TestResourcePageHiddenItemsConfig(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]domain.Resource{
			"root":        {Name: "root", Path: "root", Kind: domain.KindDir},
			"hidden-page": {Name: "_hidden", Path: "hidden-page", Kind: domain.KindDir},
		},
		children: map[string][]domain.Resource{
			"root": {
				{Name: ".hidden", Path: "root/.hidden", Kind: domain.KindText},
				{Name: "note.txt", Path: "root/note.txt", Kind: domain.KindText},
				{
					Name: "_section",
					Path: "root/_section",
					Kind: domain.KindDir,
				},
			},
			"root/_section": {
				{Name: ".grandchild", Path: "root/_section/.grandchild", Kind: domain.KindText},
				{Name: "visible.txt", Path: "root/_section/visible.txt", Kind: domain.KindText},
			},
			"hidden-page": {
				{Name: ".dot.txt", Path: "hidden-page/.dot.txt", Kind: domain.KindText},
				{Name: "child.txt", Path: "hidden-page/child.txt", Kind: domain.KindText},
			},
		},
	}

	service := NewService(reader)

	props := service.ResourcePage("root", "host", domain.PageConfig{HideItems: true})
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

	hiddenPage := service.ResourcePage("hidden-page", "host", domain.PageConfig{HideItems: true})
	if len(hiddenPage.Resources) != 0 {
		t.Fatalf("hidden page Resources = %+v, want empty", hiddenPage.Resources)
	}
	if len(hiddenPage.HiddenResources) != 1 || hiddenPage.HiddenResources[0].Title != "child.txt" {
		t.Fatalf("hidden page HiddenResources = %+v, want inherited child.txt", hiddenPage.HiddenResources)
	}
}

func TestResourcePageNamingMarkersAndOrdering(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]domain.Resource{
			"root": {Name: "root", Path: "root", Kind: domain.KindDir},
		},
		children: map[string][]domain.Resource{
			"root": {
				{Name: "!featured", Path: "root/!featured", Kind: domain.KindDir},
				{Name: "!link.link", Path: "root/!link.link", Kind: domain.KindOther},
				{Name: "!top.txt", Path: "root/!top.txt", Kind: domain.KindText},
				{Name: "!.dotname", Path: "root/!.dotname", Kind: domain.KindText},
				{Name: "!folder", Path: "root/!folder", Kind: domain.KindDir},
				{Name: "#bottom.txt", Path: "root/#bottom.txt", Kind: domain.KindText},
				{Name: "#link.link", Path: "root/#link.link", Kind: domain.KindOther},
				{Name: "#old", Path: "root/#old", Kind: domain.KindDir},
				{Name: ".hidden", Path: "root/.hidden", Kind: domain.KindText},
				{Name: "a-folder", Path: "root/a-folder", Kind: domain.KindDir},
				{Name: "z-folder", Path: "root/z-folder", Kind: domain.KindDir},
				{Name: "alpha.txt", Path: "root/alpha.txt", Kind: domain.KindText},
				{Name: "zeta.txt", Path: "root/zeta.txt", Kind: domain.KindText},
			},
		},
	}

	props := NewService(reader).ResourcePage("root", "host", domain.PageConfig{})

	if len(props.Resources) != 9 {
		t.Fatalf("Resources = %+v, want 9", props.Resources)
	}
	wantOrder := []struct {
		title    string
		path     string
		id       string
		isDir    bool
		expanded bool
		divider  bool
	}{
		{"featured", "root/%21featured", "card-root-%21featured", true, true, false},
		{"link.link", "root/%21link.link", "card-root-%21link.link", false, true, false},
		{"top.txt", "root/%21top.txt", "card-root-%21top.txt", false, true, false},
		{".dotname", "root/%21.dotname", "card-root-%21.dotname", false, true, false},
		{"folder", "root/%21folder", "card-root-%21folder", true, true, false},
		{"a-folder", "root/a-folder", "card-root-a-folder", true, false, false},
		{"z-folder", "root/z-folder", "card-root-z-folder", true, false, false},
		{"alpha.txt", "root/alpha.txt", "card-root-alpha.txt", false, false, true},
		{"zeta.txt", "root/zeta.txt", "card-root-zeta.txt", false, false, false},
	}
	for i, want := range wantOrder {
		got := props.Resources[i]
		if got.Title != want.title || got.Path != want.path || got.ID != want.id ||
			got.IsDir != want.isDir || got.Expanded != want.expanded || got.DividerBefore != want.divider {
			t.Errorf("Resources[%d] = %+v, want title=%q path=%q id=%q isDir=%v expanded=%v divider=%v",
				i, got, want.title, want.path, want.id, want.isDir, want.expanded, want.divider)
		}
	}

	if len(props.DemotedResources) != 3 {
		t.Fatalf("DemotedResources = %+v, want 3", props.DemotedResources)
	}
	wantDemoted := []struct {
		title string
		path  string
		id    string
		isDir bool
	}{
		{"bottom.txt", "root/%23bottom.txt", "card-root-%23bottom.txt", false},
		{"link.link", "root/%23link.link", "card-root-%23link.link", false},
		{"old", "root/%23old", "card-root-%23old", true},
	}
	for i, want := range wantDemoted {
		got := props.DemotedResources[i]
		if got.Title != want.title || got.Path != want.path || got.ID != want.id || got.IsDir != want.isDir || got.Expanded {
			t.Errorf("DemotedResources[%d] = %+v, want %+v", i, got, want)
		}
	}

	if len(props.HiddenResources) != 1 || props.HiddenResources[0].Title != ".hidden" {
		t.Fatalf("HiddenResources = %+v, want only .hidden", props.HiddenResources)
	}
}

func TestResourcePageDividerOnlyBetweenDirsAndFiles(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]domain.Resource{
			"files": {Name: "files", Path: "files", Kind: domain.KindDir},
			"dirs":  {Name: "dirs", Path: "dirs", Kind: domain.KindDir},
			"mixed": {Name: "mixed", Path: "mixed", Kind: domain.KindDir},
		},
		children: map[string][]domain.Resource{
			"files": {
				{Name: "b.txt", Path: "files/b.txt", Kind: domain.KindText},
				{Name: "a.txt", Path: "files/a.txt", Kind: domain.KindText},
			},
			"dirs": {
				{Name: "b", Path: "dirs/b", Kind: domain.KindDir},
				{Name: "a", Path: "dirs/a", Kind: domain.KindDir},
			},
			"mixed": {
				{Name: "dir", Path: "mixed/dir", Kind: domain.KindDir},
				{Name: "file.txt", Path: "mixed/file.txt", Kind: domain.KindText},
			},
		},
	}
	service := NewService(reader)

	files := service.ResourcePage("files", "host", domain.PageConfig{})
	if len(files.Resources) != 2 || files.Resources[0].DividerBefore || files.Resources[1].DividerBefore {
		t.Errorf("files-only dividers = %+v, want none", files.Resources)
	}
	dirs := service.ResourcePage("dirs", "host", domain.PageConfig{})
	if len(dirs.Resources) != 2 || dirs.Resources[0].DividerBefore || dirs.Resources[1].DividerBefore {
		t.Errorf("dirs-only dividers = %+v, want none", dirs.Resources)
	}
	mixed := service.ResourcePage("mixed", "host", domain.PageConfig{})
	if len(mixed.Resources) != 2 || mixed.Resources[0].Title != "dir" || mixed.Resources[0].DividerBefore ||
		mixed.Resources[1].Title != "file.txt" || !mixed.Resources[1].DividerBefore {
		t.Errorf("mixed resources = %+v, want dir then file with divider", mixed.Resources)
	}
}

func TestResourcePageSectionMarkersAndSeparation(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]domain.Resource{
			"root": {Name: "root", Path: "root", Kind: domain.KindDir},
		},
		children: map[string][]domain.Resource{
			"root": {
				{Name: "_!x", Path: "root/_!x", Kind: domain.KindDir},
				{Name: "_plain", Path: "root/_plain", Kind: domain.KindDir},
				{Name: "plain.txt", Path: "root/plain.txt", Kind: domain.KindText},
			},
			"root/_!x": {
				{Name: ".skip.txt", Path: "root/_!x/.skip.txt", Kind: domain.KindText},
				{Name: "!boost.txt", Path: "root/_!x/!boost.txt", Kind: domain.KindText},
				{Name: "#demote.txt", Path: "root/_!x/#demote.txt", Kind: domain.KindText},
				{Name: "sub", Path: "root/_!x/sub", Kind: domain.KindDir},
				{Name: "note.txt", Path: "root/_!x/note.txt", Kind: domain.KindText},
			},
			"root/_plain": {},
		},
	}

	props := NewService(reader).ResourcePage("root", "host", domain.PageConfig{})
	if len(props.Sections) != 2 {
		t.Fatalf("Sections = %+v, want 2", props.Sections)
	}
	section := props.Sections[0]
	if section.Label != "!x" {
		t.Errorf("section.Label = %q, want !x", section.Label)
	}
	if len(section.Resources) != 3 {
		t.Fatalf("section.Resources = %+v, want 3", section.Resources)
	}
	if got := section.Resources[0]; got.Title != "boost.txt" || !got.Expanded || got.DividerBefore {
		t.Errorf("section boost = %+v", got)
	}
	if got := section.Resources[1]; got.Title != "sub" || !got.IsDir || got.Expanded || got.DividerBefore {
		t.Errorf("section dir = %+v", got)
	}
	if got := section.Resources[2]; got.Title != "note.txt" || !got.DividerBefore || got.Expanded {
		t.Errorf("section file = %+v", got)
	}
	if len(section.Demoted) != 1 || section.Demoted[0].Title != "demote.txt" {
		t.Fatalf("section.Demoted = %+v, want demote.txt", section.Demoted)
	}
	plain := props.Sections[1]
	if len(plain.Resources) != 0 || plain.Demoted == nil || len(plain.Demoted) != 0 {
		t.Errorf("plain section = %+v, want empty initialized slices", plain)
	}
	if len(props.Resources) != 1 || props.Resources[0].Title != "plain.txt" {
		t.Fatalf("page Resources = %+v, want plain.txt", props.Resources)
	}
}

func TestResourcePageUnderscoreMovesDemotedAndResetsExpanded(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]domain.Resource{
			"root": {Name: "_root", Path: "root", Kind: domain.KindDir},
		},
		children: map[string][]domain.Resource{
			"root": {
				{Name: ".hidden", Path: "root/.hidden", Kind: domain.KindText},
				{Name: "!top.txt", Path: "root/!top.txt", Kind: domain.KindText},
				{Name: "note.txt", Path: "root/note.txt", Kind: domain.KindText},
				{Name: "#bottom.txt", Path: "root/#bottom.txt", Kind: domain.KindText},
			},
		},
	}

	props := NewService(reader).ResourcePage("root", "host", domain.PageConfig{})
	if len(props.Resources) != 0 || len(props.DemotedResources) != 0 {
		t.Fatalf("visible lists = %+v / %+v, want empty", props.Resources, props.DemotedResources)
	}
	if len(props.HiddenResources) != 4 {
		t.Fatalf("HiddenResources = %+v, want 4", props.HiddenResources)
	}
	want := []struct {
		title    string
		expanded bool
	}{
		{".hidden", false},
		{"top.txt", false},
		{"note.txt", false},
		{"bottom.txt", false},
	}
	for i, w := range want {
		if got := props.HiddenResources[i]; got.Title != w.title || got.Expanded != w.expanded {
			t.Errorf("HiddenResources[%d] = %+v, want title=%q expanded=%v", i, got, w.title, w.expanded)
		}
	}
}

func TestResourcePageMarkersWithHideItems(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]domain.Resource{
			"root": {Name: "root", Path: "root", Kind: domain.KindDir},
		},
		children: map[string][]domain.Resource{
			"root": {
				{Name: ".hidden", Path: "root/.hidden", Kind: domain.KindText},
				{Name: "!top.txt", Path: "root/!top.txt", Kind: domain.KindText},
				{Name: "#bottom.txt", Path: "root/#bottom.txt", Kind: domain.KindText},
				{Name: "plain.txt", Path: "root/plain.txt", Kind: domain.KindText},
			},
		},
	}
	service := NewService(reader)

	shown := service.ResourcePage("root", "host", domain.PageConfig{HideItems: false})
	if len(shown.HiddenResources) != 1 || shown.HiddenResources[0].Title != ".hidden" {
		t.Fatalf("HideItems false HiddenResources = %+v", shown.HiddenResources)
	}
	if len(shown.Resources) != 2 || shown.Resources[0].Title != "top.txt" || shown.Resources[1].Title != "plain.txt" {
		t.Fatalf("HideItems false Resources = %+v", shown.Resources)
	}
	if len(shown.DemotedResources) != 1 || shown.DemotedResources[0].Title != "bottom.txt" {
		t.Fatalf("HideItems false DemotedResources = %+v", shown.DemotedResources)
	}

	hidden := service.ResourcePage("root", "host", domain.PageConfig{HideItems: true})
	if len(hidden.HiddenResources) != 0 {
		t.Fatalf("HideItems true HiddenResources = %+v, want empty", hidden.HiddenResources)
	}
	if len(hidden.Resources) != 2 || hidden.Resources[0].Title != "top.txt" || hidden.Resources[1].Title != "plain.txt" {
		t.Fatalf("HideItems true Resources = %+v", hidden.Resources)
	}
	if len(hidden.DemotedResources) != 1 || hidden.DemotedResources[0].Title != "bottom.txt" {
		t.Fatalf("HideItems true DemotedResources = %+v", hidden.DemotedResources)
	}
}

func TestResourcePageTextContent(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]domain.Resource{
			"plain": {
				Name:   "plain.txt",
				Path:   "plain.txt",
				Kind:   domain.KindText,
				Static: domain.Static{Content: "plain content"},
			},
		},
	}

	props := NewService(reader).ResourcePage("plain", "host", domain.PageConfig{})
	if props.Resource.Type != string(domain.KindText) {
		t.Errorf("Resource.Type = %q", props.Resource.Type)
	}
	if props.Resource.Content != "plain content" {
		t.Errorf("Resource.Content = %q", props.Resource.Content)
	}
	if props.Resource.ContentPath != "" {
		t.Errorf("Resource.ContentPath = %q, want empty", props.Resource.ContentPath)
	}
}

func TestResourcePageBadges(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]domain.Resource{
			"root": {Name: "root", Path: "root", Kind: domain.KindDir},
		},
		children: map[string][]domain.Resource{
			"root": {
				{Name: "note.md", Path: "root/note.md", Kind: domain.KindText},
				{Name: "style.css", Path: "root/style.css", Kind: domain.KindText},
				{Name: "app.js", Path: "root/app.js", Kind: domain.KindText},
				{Name: "plain.txt", Path: "root/plain.txt", Kind: domain.KindText},
				{Name: "data.json", Path: "root/data.json", Kind: domain.KindText},
				{Name: "page.html", Path: "root/page.html", Kind: domain.KindText},
				{Name: "index.custom", Path: "root/index.custom", Kind: domain.KindOther},
				{Name: "README", Path: "root/README", Kind: domain.KindText},
				{Name: ".hidden.md", Path: "root/.hidden.md", Kind: domain.KindText},
				{Name: "#old.css", Path: "root/#old.css", Kind: domain.KindText},
				{Name: "!top.js", Path: "root/!top.js", Kind: domain.KindText},
				{Name: "dir", Path: "root/dir", Kind: domain.KindDir},
				{Name: "photo.png", Path: "root/photo.png", Kind: domain.KindImage},
				{Name: "clip.mp4", Path: "root/clip.mp4", Kind: domain.KindVideo},
				{Name: "link.link", Path: "root/link.link", Kind: domain.KindOther},
				{Name: "alias", Path: "root/alias", Kind: domain.KindText, TargetName: "target.md"},
				{Name: "blob.bin", Path: "root/blob.bin", Kind: domain.KindOther},
			},
		},
	}

	props := NewService(reader).ResourcePage("root", "host", domain.PageConfig{})

	byTitle := make(map[string]domain.ChildResource)
	for _, resource := range props.Resources {
		byTitle[resource.Title] = resource
	}
	for _, resource := range props.DemotedResources {
		byTitle[resource.Title] = resource
	}
	for _, resource := range props.HiddenResources {
		byTitle[resource.Title] = resource
	}

	wantBadges := map[string]string{
		"note.md":      "md",
		"style.css":    "css",
		"app.js":       "js",
		"plain.txt":    "txt",
		"data.json":    "json",
		"page.html":    "html",
		"README":       "",
		"index.custom": "",
		".hidden.md":   "md",
		"old.css":      "css",
		"top.js":       "js",
		"dir":          "",
		"photo.png":    "",
		"clip.mp4":     "",
		"link.link":    "",
		"alias":        "md",
		"blob.bin":     "",
	}
	for title, want := range wantBadges {
		got, ok := byTitle[title]
		if !ok {
			t.Errorf("missing card %q", title)
			continue
		}
		if got.Badge != want {
			t.Errorf("card %q badge = %q, want %q", title, got.Badge, want)
		}
	}
	if got := byTitle["note.md"]; got.Path != "root/note.md" || got.ID != "card-root-note.md" {
		t.Errorf("note.md path/id changed: %+v", got)
	}
}

func TestResourcePageGitLookupAndDotGit(t *testing.T) {
	reader := &fakeReader{
		resources: map[string]domain.Resource{
			"my repo": {Name: "my repo", Path: "my repo", Kind: domain.KindDir},
		},
		children: map[string][]domain.Resource{
			"my repo": {
				{Name: ".git", Path: "my repo/.git", Kind: domain.KindDir},
				{Name: "sub repo", Path: "my repo/sub repo", Kind: domain.KindDir},
				{Name: "!top", Path: "my repo/!top", Kind: domain.KindDir},
				{Name: "#low", Path: "my repo/#low", Kind: domain.KindDir},
				{Name: "_section", Path: "my repo/_section", Kind: domain.KindDir},
			},
			"my repo/_section": {
				{Name: ".git", Path: "my repo/_section/.git", Kind: domain.KindDir},
				{Name: "inside", Path: "my repo/_section/inside", Kind: domain.KindDir},
			},
		},
	}
	lookup := func(path string) (bool, bool) {
		switch path {
		case "my repo":
			return true, false
		case "my repo/sub repo":
			return true, true
		case "my repo/#low":
			return true, true
		default:
			return false, false
		}
	}
	props := NewService(reader).ResourcePageWithGit("my repo", "host", domain.PageConfig{}, lookup)
	if !props.Resource.IsGit || props.Resource.GitFailed {
		t.Fatalf("resource git = %+v", props.Resource)
	}
	if len(props.Resources) != 2 {
		t.Fatalf("Resources = %+v", props.Resources)
	}
	for _, item := range props.Resources {
		switch item.Title {
		case "sub repo":
			if !item.IsGit || !item.GitFailed || item.Path != "my%20repo/sub%20repo" {
				t.Errorf("sub repo card = %+v", item)
			}
		case "top":
			if item.IsGit || item.GitFailed {
				t.Errorf("top card = %+v", item)
			}
		}
	}
	if len(props.DemotedResources) != 1 || !props.DemotedResources[0].IsGit || !props.DemotedResources[0].GitFailed {
		t.Fatalf("demoted = %+v", props.DemotedResources)
	}
	if len(props.Sections) != 1 {
		t.Fatalf("Sections = %+v", props.Sections)
	}
	section := props.Sections[0]
	if len(section.Resources) != 1 || section.Resources[0].Title != "inside" {
		t.Fatalf("section resources = %+v", section.Resources)
	}
	if section.Resources[0].IsGit {
		t.Errorf("section child unexpectedly git: %+v", section.Resources[0])
	}
	// Hidden .git is skipped even without hide-items.
	props = NewService(reader).ResourcePageWithGit("my repo", "host", domain.PageConfig{HideItems: false}, nil)
	for _, item := range props.HiddenResources {
		if item.Title == ".git" {
			t.Fatalf("hidden .git leaked: %+v", props.HiddenResources)
		}
	}
}

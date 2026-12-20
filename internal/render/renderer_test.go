package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/site"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func repoTemplatesDir(t *testing.T) string {
	t.Helper()

	dir, err := filepath.Abs(filepath.Join("..", "..", "web", "templates"))
	if err != nil {
		t.Fatalf("abs templates path: %v", err)
	}
	return dir
}

func writeTemplateSet(t *testing.T, dir string, overrides map[string]string) {
	t.Helper()

	for _, name := range templateFiles {
		content, ok := overrides[name]
		if !ok {
			content = ""
		}
		writeTestFile(t, filepath.Join(dir, name), content)
	}
}

func TestNew(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		renderer, err := New(repoTemplatesDir(t))
		if err != nil {
			t.Fatalf("New error: %v", err)
		}
		if renderer == nil || renderer.tmpl == nil {
			t.Fatal("New returned empty renderer")
		}
	})

	t.Run("missing template", func(t *testing.T) {
		if _, err := New(t.TempDir()); err == nil {
			t.Fatal("expected missing template error")
		}
	})

	t.Run("parse error", func(t *testing.T) {
		dir := t.TempDir()
		writeTemplateSet(t, dir, map[string]string{
			"pages/resource.page.html.tmpl": "{{",
		})
		if _, err := New(dir); err == nil {
			t.Fatal("expected parse error")
		}
	})
}

func TestRenderResourcePage(t *testing.T) {
	renderer, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	props := site.PageData{
		Header: site.Header{Title: "example.test"},
		Page: site.Page{
			Title:       "Page title",
			Description: "Page description",
			Html:        "embed.html",
			Css:         "style.css",
			Js:          "app.js",
		},
		Resource: site.Resource{
			Type:     "html",
			Markdown: []byte("# hello\n"),
		},
		Resources: []site.ChildResource{
			{ID: "card-a", Path: "a", Title: "A", Cover: "a.png", IsDir: true},
		},
		HiddenResources: []site.ChildResource{
			{ID: "card-hidden", Path: ".hidden", Title: ".hidden"},
		},
		Sections: []site.Section{
			{Label: "Section", Slug: "section", Resources: []site.ChildResource{{ID: "card-b", Path: "b", Title: "B"}}},
		},
	}

	out, err := renderer.RenderResourcePage(props)
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	page := string(out)
	for _, want := range []string{
		"<title>Page title</title>",
		`<meta name="description" content="Page description" />`,
		"<h5>example.test</h5>",
		`href="/style.css?static"`,
		`src="/app.js?static"`,
		`<iframe src="embed.html?static"`,
		`<h1 id="hello">hello</h1>`,
		`id="card-a"`,
		"card__dir-badge",
		`src="/a.png?static&width=190&height=288"`,
		`srcset="`,
		`id="grid-hidden"`,
		`id="grid-section"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("rendered page missing %q\n%s", want, page)
		}
	}
	if strings.Contains(page, `<hr text="footer" />`) {
		t.Errorf("rendered page without files has unexpected divider\n%s", page)
	}
}

func TestRenderResourcePageNamingMarkers(t *testing.T) {
	renderer, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	props := site.PageData{
		Resources: []site.ChildResource{
			{ID: "card-boost", Path: "%21boost.txt", Title: "boost.txt", Expanded: true},
			{ID: "card-dir", Path: "dir", Title: "dir", IsDir: true},
			{ID: "card-file", Path: "file.txt", Title: "file.txt", DividerBefore: true},
		},
		DemotedResources: []site.ChildResource{
			{ID: "card-demoted", Path: "%23old.txt", Title: "old.txt"},
		},
		HiddenResources: []site.ChildResource{
			{ID: "card-hidden", Path: ".hidden", Title: ".hidden"},
		},
		Sections: []site.Section{
			{
				Label: "Section",
				Slug:  "section",
				Resources: []site.ChildResource{
					{ID: "card-sdir", Path: "sdir", Title: "sdir", IsDir: true},
					{ID: "card-sfile", Path: "sfile.txt", Title: "sfile.txt", DividerBefore: true},
				},
				Demoted: []site.ChildResource{
					{ID: "card-sdemoted", Path: "%23sold.txt", Title: "sold.txt"},
				},
			},
		},
	}

	out, err := renderer.RenderResourcePage(props)
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	page := string(out)
	for _, want := range []string{
		`<a id="card-boost" class="card__wrapper border_light card--span-2" href="/%21boost.txt">`,
		`<a id="card-dir" class="card__wrapper border_light" href="/dir">`,
		`<a id="card-file" class="card__wrapper border_light" href="/file.txt">`,
		`id="grid-demoted" class="grid grid--hidden"`,
		`<a id="card-demoted" class="card__wrapper border_light" href="/%23old.txt">`,
		`id="grid-section-demoted" class="grid grid--hidden"`,
		`<a id="card-sdemoted" class="card__wrapper border_light" href="/%23sold.txt">`,
		`id="grid-hidden" class="grid grid--hidden"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("rendered page missing %q\n%s", want, page)
		}
	}
	if got := strings.Count(page, `<hr text="footer" />`); got != 2 {
		t.Errorf("divider count = %d, want 2\n%s", got, page)
	}
	if strings.Index(page, `id="grid-section"`) > strings.Index(page, `id="grid-demoted"`) ||
		strings.Index(page, `id="grid-demoted"`) > strings.Index(page, `id="grid-hidden"`) {
		t.Errorf("grid order wrong: section/demoted/hidden\n%s", page)
	}
	dirIndex := strings.Index(page, `id="card-dir"`)
	fileIndex := strings.Index(page, `id="card-file"`)
	dividerIndex := strings.Index(page[dirIndex:fileIndex], `<hr text="footer" />`)
	if dividerIndex < 0 {
		t.Errorf("missing divider between directory and file\n%s", page)
	}
}

func TestRenderResourcePageOnlyDemoted(t *testing.T) {
	renderer, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	out, err := renderer.RenderResourcePage(site.PageData{
		DemotedResources: []site.ChildResource{{ID: "card-demoted", Path: "%23old.txt", Title: "old.txt"}},
	})
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	page := string(out)
	if strings.Contains(page, `id="grid-common"`) {
		t.Errorf("only-demoted page should not render grid-common\n%s", page)
	}
	if !strings.Contains(page, `id="grid-demoted" class="grid grid--hidden"`) ||
		!strings.Contains(page, `id="card-demoted"`) {
		t.Errorf("only-demoted page missing demoted grid/card\n%s", page)
	}
}

func TestRenderResourcePageConfigTemplate(t *testing.T) {
	dir := t.TempDir()
	writeTemplateSet(t, dir, map[string]string{
		"index.html.tmpl": "{{ .Config.HideItems }}",
	})
	renderer, err := New(dir)
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	out, err := renderer.RenderResourcePage(site.PageData{Config: site.Config{HideItems: true}})
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	if string(out) != "true" {
		t.Fatalf("rendered config = %q, want true", out)
	}
}

func TestRenderErrorPage(t *testing.T) {
	renderer, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	out, err := renderer.RenderErrorPage(site.ErrorPageData{
		Header:     site.Header{Title: "example.test"},
		Page:       site.Page{Title: "404 Not Found"},
		StatusCode: 404,
		StatusText: "404 Not Found",
		Message:    "Page not found.",
		Path:       `/<tag>&`,
	})
	if err != nil {
		t.Fatalf("RenderErrorPage error: %v", err)
	}
	page := string(out)
	for _, want := range []string{
		`<!doctype html>`,
		`<title>404 Not Found</title>`,
		`<h5>example.test</h5>`,
		`<h1 id="error-404">404 Not Found</h1>`,
		`Page not found.`,
		`<code>/&lt;tag&gt;&amp;</code>`,
		`<a href="/">Home</a>`,
		`<footer class="grid footer">`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("rendered error page missing %q\n%s", want, page)
		}
	}
	if strings.Contains(page, `<tag>`) {
		t.Errorf("rendered error page did not escape path\n%s", page)
	}
}

func TestRenderErrorPageExecuteError(t *testing.T) {
	dir := t.TempDir()
	writeTemplateSet(t, dir, map[string]string{
		"pages/error.page.html.tmpl": `{{ define "error_page" }}{{ .MissingField }}{{ end }}`,
	})
	renderer, err := New(dir)
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	out, err := renderer.RenderErrorPage(site.ErrorPageData{})
	if err == nil {
		t.Fatalf("expected execute error, got output %q", out)
	}
	if out != "" {
		t.Errorf("error output = %q, want empty", out)
	}
}

func TestRenderResourcePageExecuteError(t *testing.T) {
	dir := t.TempDir()
	writeTemplateSet(t, dir, map[string]string{
		"index.html.tmpl": "{{ .MissingField }}",
	})
	renderer, err := New(dir)
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	out, err := renderer.RenderResourcePage(site.PageData{})
	if err == nil {
		t.Fatalf("expected execute error, got output %q", out)
	}
	if out != "" {
		t.Errorf("error output = %q, want empty", out)
	}
}

func TestRenderResourcePageBadges(t *testing.T) {
	renderer, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	out, err := renderer.RenderResourcePage(site.PageData{
		Resources: []site.ChildResource{
			{ID: "card-note", Path: "note.md", Title: "note.md", Badge: "md"},
			{ID: "card-style", Path: "style.css", Title: "style.css", Badge: "css", Expanded: true},
			{ID: "card-app", Path: "app.js", Title: "app.js", Badge: "js", Cover: "cover.png"},
			{ID: "card-dir", Path: "dir", Title: "dir", IsDir: true},
			{ID: "card-plain", Path: "plain.txt", Title: "plain.txt"},
		},
	})
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	page := string(out)
	for _, want := range []string{
		`<h6 class="card__dir-badge border_dashed">md</h6>`,
		`<h6 class="card__dir-badge border_dashed">css</h6>`,
		`<h6 class="card__dir-badge border_dashed">js</h6>`,
		`<h6 class="card__dir-badge border_dashed">directory</h6>`,
		`<a id="card-style" class="card__wrapper border_light card--span-2" href="/style.css">`,
		`src="/cover.png?static&width=190&height=288"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("rendered page missing %q\n%s", want, page)
		}
	}
	plainStart := strings.Index(page, `id="card-plain"`)
	if plainStart < 0 {
		t.Fatalf("missing card-plain\n%s", page)
	}
	plainEnd := strings.Index(page[plainStart:], `</a>`)
	if plainEnd < 0 {
		t.Fatalf("missing closing card-plain tag\n%s", page)
	}
	if strings.Contains(page[plainStart:plainStart+plainEnd], "card__dir-badge") {
		t.Errorf("plain card unexpectedly has a badge\n%s", page[plainStart:plainStart+plainEnd])
	}
}

func TestRenderResourcePageVideo(t *testing.T) {
	renderer, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	out, err := renderer.RenderResourcePage(site.PageData{
		Resource: site.Resource{Type: "video", ContentPath: "clip.mp4"},
		Resources: []site.ChildResource{
			{ID: "card-video", Path: "clip.mp4", Title: "clip.mp4", Cover: "clip.mp4", CoverIsVideo: true},
			{ID: "card-dir", Path: "dir", Title: "dir", IsDir: true, Cover: "dir/.meta/cover.webm", CoverIsVideo: true},
		},
	})
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	page := string(out)
	for _, want := range []string{
		`<video src="/clip.mp4?static" controls autoplay loop muted playsinline style="max-width: 100%;"></video>`,
		`src="/clip.mp4?static"`,
		`src="/dir/.meta/cover.webm?static"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("rendered page missing %q\n%s", want, page)
		}
	}
	if strings.Contains(page, `src="/clip.mp4?static&width=190&height=288"`) {
		t.Errorf("video card should not use image resize URL\n%s", page)
	}
}

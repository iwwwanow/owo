package renderer

import (
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

func renderPage(r *Renderer, page domain.PageData) (template.HTML, error) {
	return r.RenderResourcePageWithSEO(page, SEO{})
}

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

	dir, err := filepath.Abs(filepath.Join("..", "..", "..", "web", "templates"))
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

	props := domain.PageData{
		Header: domain.Header{Title: "example.test"},
		Page: domain.Page{
			Title:       "Page title",
			Description: "Page description",
			Html:        "embed.html",
			Css:         "style.css",
			Js:          "app.js",
		},
		Resource: domain.PageResource{
			Type:     "html",
			Markdown: []byte("# hello\n"),
		},
		Resources: []domain.ChildResource{
			{ID: "card-a", Path: "a", Title: "A", Cover: "a.png", IsDir: true},
		},
		HiddenResources: []domain.ChildResource{
			{ID: "card-hidden", Path: ".hidden", Title: ".hidden"},
		},
		Sections: []domain.Section{
			{Label: "Section", Slug: "section", Resources: []domain.ChildResource{{ID: "card-b", Path: "b", Title: "B"}}},
		},
	}

	out, err := renderPage(renderer, props)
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

func TestRenderResourcePageHeaderFooterExtensions(t *testing.T) {
	renderer, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	props := domain.PageData{
		Header: domain.Header{
			Title: "example.test",
			Extension: domain.PageExtension{
				Markdown: []byte("Header **md** & co\n"),
				HTML:     `<span class="raw-header">raw header</span>`,
			},
		},
		Footer: domain.PageExtension{
			Markdown: []byte("Footer _md_ & co\n"),
			HTML:     `<span class="raw-footer">raw footer</span>`,
		},
	}

	out, err := renderPage(renderer, props)
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	page := string(out)
	headerStart := strings.Index(page, `<header class="grid header">`)
	headerEnd := strings.Index(page, `</header>`)
	if headerStart < 0 || headerEnd < 0 {
		t.Fatalf("missing header element\n%s", page)
	}
	header := page[headerStart:headerEnd]
	titleIndex := strings.Index(header, `<h5>example.test</h5>`)
	headerMDIndex := strings.Index(header, `<strong>md</strong> &amp; co`)
	headerHTMLIndex := strings.Index(header, `<span class="raw-header">raw header</span>`)
	if titleIndex < 0 || headerMDIndex < 0 || headerHTMLIndex < 0 ||
		!(titleIndex < headerMDIndex && headerMDIndex < headerHTMLIndex) {
		t.Errorf("header extension order/content wrong:\n%s", header)
	}

	footerStart := strings.Index(page, `<footer class="grid footer">`)
	footerEnd := strings.Index(page, `</footer>`)
	if footerStart < 0 || footerEnd < 0 {
		t.Fatalf("missing footer element\n%s", page)
	}
	footer := page[footerStart:footerEnd]
	dividerIndex := strings.Index(footer, `<legend>`)
	footerMDIndex := strings.Index(footer, `<em>md</em> &amp; co`)
	footerHTMLIndex := strings.Index(footer, `<span class="raw-footer">raw footer</span>`)
	linkIndex := strings.Index(footer, `owo builded`)
	if dividerIndex < 0 || footerMDIndex < 0 || footerHTMLIndex < 0 || linkIndex < 0 ||
		!(dividerIndex < footerMDIndex && footerMDIndex < footerHTMLIndex && footerHTMLIndex < linkIndex) {
		t.Errorf("footer extension order/content wrong:\n%s", footer)
	}

	if strings.Contains(page, "&lt;span class=&quot;raw") {
		t.Errorf("raw html was escaped\n%s", page)
	}
}

func TestRenderResourcePageDefaultHeaderFooterUnchanged(t *testing.T) {
	renderer, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	out, err := renderPage(renderer, domain.PageData{})
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	page := string(out)
	for _, unwanted := range []string{
		`raw-header`,
		`raw-footer`,
		`<strong>`,
		`<em>`,
	} {
		if strings.Contains(page, unwanted) {
			t.Errorf("default page unexpectedly contains %q\n%s", unwanted, page)
		}
	}
	if !strings.Contains(page, `<header class="grid header">`) || !strings.Contains(page, `<footer class="grid footer">`) {
		t.Errorf("default page missing header/footer\n%s", page)
	}
}

func TestRenderResourcePageNamingMarkers(t *testing.T) {
	renderer, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	props := domain.PageData{
		Resources: []domain.ChildResource{
			{ID: "card-boost", Path: "%21boost.txt", Title: "boost.txt", Expanded: true},
			{ID: "card-dir", Path: "dir", Title: "dir", IsDir: true},
			{ID: "card-file", Path: "file.txt", Title: "file.txt", DividerBefore: true},
		},
		DemotedResources: []domain.ChildResource{
			{ID: "card-demoted", Path: "%23old.txt", Title: "old.txt"},
		},
		HiddenResources: []domain.ChildResource{
			{ID: "card-hidden", Path: ".hidden", Title: ".hidden"},
		},
		Sections: []domain.Section{
			{
				Label: "Section",
				Slug:  "section",
				Resources: []domain.ChildResource{
					{ID: "card-sdir", Path: "sdir", Title: "sdir", IsDir: true},
					{ID: "card-sfile", Path: "sfile.txt", Title: "sfile.txt", DividerBefore: true},
				},
				Demoted: []domain.ChildResource{
					{ID: "card-sdemoted", Path: "%23sold.txt", Title: "sold.txt"},
				},
			},
		},
	}

	out, err := renderPage(renderer, props)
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

	out, err := renderPage(renderer, domain.PageData{
		DemotedResources: []domain.ChildResource{{ID: "card-demoted", Path: "%23old.txt", Title: "old.txt"}},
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

	out, err := renderPage(renderer, domain.PageData{Config: domain.PageConfig{HideItems: true}})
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

	out, err := renderer.RenderErrorPage(ErrorPageData{
		Header:     domain.Header{Title: "example.test"},
		Page:       domain.Page{Title: "404 Not Found"},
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

	out, err := renderer.RenderErrorPage(ErrorPageData{})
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

	out, err := renderPage(renderer, domain.PageData{})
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

	out, err := renderPage(renderer, domain.PageData{
		Resources: []domain.ChildResource{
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

func TestRenderResourcePageGitCards(t *testing.T) {
	renderer, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	out, err := renderPage(renderer, domain.PageData{
		Resources: []domain.ChildResource{
			{ID: "card-git-ok", Path: "repo", Title: "repo", IsDir: true, IsGit: true},
			{ID: "card-git-fail", Path: "broken", Title: "broken", IsDir: true, IsGit: true, GitFailed: true},
			{ID: "card-dir", Path: "dir", Title: "dir", IsDir: true},
		},
	})
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	page := string(out)
	for _, want := range []string{
		`<a id="card-git-ok" class="card__wrapper border_light card--git" href="/repo">`,
		`<a id="card-git-fail" class="card__wrapper border_light card--git" href="/broken">`,
		`<a id="card-dir" class="card__wrapper border_light" href="/dir">`,
		`<h6 class="card__dir-badge card__git-badge">git</h6>`,
		`<p class="card__git-error">git pull failed</p>`,
		`<h6 class="card__dir-badge border_dashed">directory</h6>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("rendered page missing %q\n%s", want, page)
		}
	}

	cardSection := func(id string) string {
		start := strings.Index(page, `id="`+id+`"`)
		if start < 0 {
			t.Fatalf("missing card %s\n%s", id, page)
		}
		end := strings.Index(page[start:], `</a>`)
		if end < 0 {
			t.Fatalf("missing closing tag for %s\n%s", id, page)
		}
		return page[start : start+end]
	}

	gitOK := cardSection("card-git-ok")
	if !strings.Contains(gitOK, "card--git") || !strings.Contains(gitOK, "card__git-badge") ||
		!strings.Contains(gitOK, ">git<") {
		t.Errorf("git card missing git markers:\n%s", gitOK)
	}
	if strings.Contains(gitOK, "directory") || strings.Contains(gitOK, "card__git-error") {
		t.Errorf("git ok card unexpectedly has directory/error marker:\n%s", gitOK)
	}

	gitFail := cardSection("card-git-fail")
	if !strings.Contains(gitFail, "card__git-error") || !strings.Contains(gitFail, "git pull failed") {
		t.Errorf("failed git card missing error:\n%s", gitFail)
	}

	plainDir := cardSection("card-dir")
	if strings.Contains(plainDir, "card--git") || strings.Contains(plainDir, "card__git-badge") ||
		strings.Contains(plainDir, "card__git-error") {
		t.Errorf("plain directory card unexpectedly has git markers:\n%s", plainDir)
	}
	if !strings.Contains(plainDir, "directory") {
		t.Errorf("plain directory card missing directory badge:\n%s", plainDir)
	}
}

func TestRenderResourcePageGitMarker(t *testing.T) {
	renderer, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	out, err := renderPage(renderer, domain.PageData{
		Resource: domain.PageResource{Type: "html", IsGit: true, GitFailed: true},
	})
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	page := string(out)
	for _, want := range []string{
		`<body class="git-repository">`,
		`<div class="git-banner">`,
		`<h6 class="card__dir-badge card__git-badge">git</h6>`,
		`<p class="card__git-error">git pull failed</p>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("rendered page missing %q\n%s", want, page)
		}
	}

	out, err = renderPage(renderer, domain.PageData{
		Resource: domain.PageResource{Type: "html", IsGit: true},
	})
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	page = string(out)
	if !strings.Contains(page, `<body class="git-repository">`) ||
		!strings.Contains(page, `<div class="git-banner">`) ||
		!strings.Contains(page, `<h6 class="card__dir-badge card__git-badge">git</h6>`) {
		t.Errorf("git page missing markers\n%s", page)
	}
	if strings.Contains(page, "card__git-error") {
		t.Errorf("healthy git page unexpectedly has error\n%s", page)
	}

	out, err = renderPage(renderer, domain.PageData{
		Resource: domain.PageResource{Type: "html"},
	})
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	page = string(out)
	for _, unwanted := range []string{
		`git-repository`,
		`git-banner`,
		`card__git-badge`,
		`card__git-error`,
		`card--git`,
	} {
		if strings.Contains(page, unwanted) {
			t.Errorf("non-git page unexpectedly contains %q\n%s", unwanted, page)
		}
	}
	if !strings.Contains(page, `<body>`) {
		t.Errorf("non-git page missing plain body tag\n%s", page)
	}
}

func TestRenderResourcePageVideo(t *testing.T) {
	renderer, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}

	out, err := renderPage(renderer, domain.PageData{
		Resource: domain.PageResource{Type: "video", ContentPath: "clip.mp4"},
		Resources: []domain.ChildResource{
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

func TestVideoSecureURL(t *testing.T) {
	if got := videoSecureURL("https://example.test/v.mp4?static"); got != "https://example.test/v.mp4?static" {
		t.Errorf("https VideoSecureURL = %q", got)
	}
	if got := videoSecureURL("http://example.test/v.mp4?static"); got != "" {
		t.Errorf("http VideoSecureURL = %q, want empty", got)
	}
}

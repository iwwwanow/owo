package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/site"
)

var compatTemplateFiles = []string{
	"index.html.tmpl",
	"pages/resource.page.html.tmpl",
	"pages/error.page.html.tmpl",
	"fragments/head.fragment.html.tmpl",
	"fragments/header.fragment.html.tmpl",
	"fragments/content.fragment.html.tmpl",
	"fragments/footer.fragment.html.tmpl",
	"components/card.component.html.tmpl",
	"components/iframe.component.html.tmpl",
	"components/html.component.html.tmpl",
	"components/image.component.html.tmpl",
	"components/code.component.html.tmpl",
	"components/hr.component.html.tmpl",
	"components/video.component.html.tmpl",
}

func writeCompatTemplates(t *testing.T, overrides map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range compatTemplateFiles {
		body, ok := overrides[name]
		if !ok {
			body = ""
		}
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestCompatibilityWrapper(t *testing.T) {
	templates, err := filepath.Abs(filepath.Join("..", "..", "web", "templates"))
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := New(templates)
	if err != nil {
		t.Fatalf("New error: %v", err)
	}
	if _, err := New(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("New expected error for missing templates")
	}

	page := site.PageData{
		Header: site.Header{Title: "example.test"},
		Page:   site.Page{Title: "Page", Description: "Desc"},
		Config: site.Config{HideItems: true, HeaderExtendContent: true, FooterExtendContent: true},
		SEO:    site.SEO{Title: "SEO title", Description: "SEO desc"},
	}
	out, err := renderer.RenderResourcePage(page)
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	for _, want := range []string{"<title>SEO title</title>", `content="SEO desc"`} {
		if !strings.Contains(string(out), want) {
			t.Errorf("rendered page missing %q\n%s", want, out)
		}
	}

	errOut, err := renderer.RenderErrorPage(site.ErrorPageData{
		Header: site.Header{Title: "example.test"},
		Page:   site.Page{Title: "404 Not Found"},
		SEO:    site.SEO{Title: "404 Not Found", Noindex: true},
	})
	if err != nil {
		t.Fatalf("RenderErrorPage error: %v", err)
	}
	if !strings.Contains(string(errOut), "404 Not Found") {
		t.Errorf("rendered error page = %s", errOut)
	}

	badTemplates := writeCompatTemplates(t, map[string]string{
		"index.html.tmpl":            "{{ .MissingField }}",
		"pages/error.page.html.tmpl": `{{ define "error_page" }}{{ .MissingField }}{{ end }}`,
	})
	badRenderer, err := New(badTemplates)
	if err != nil {
		t.Fatalf("bad New error: %v", err)
	}
	if _, err := badRenderer.RenderResourcePage(site.PageData{}); err == nil {
		t.Fatal("RenderResourcePage expected error")
	}
	if _, err := badRenderer.RenderErrorPage(site.ErrorPageData{}); err == nil {
		t.Fatal("RenderErrorPage expected error")
	}
}

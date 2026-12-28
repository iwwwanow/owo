package renderer

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

func TestRenderSitemapAndRobots(t *testing.T) {
	r, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}
	mod := time.Date(2026, 12, 26, 10, 11, 12, 0, time.UTC)
	body := r.RenderSitemap([]domain.SitemapEntry{
		{Path: "", LastMod: mod},
		{Path: "with space/файл.txt", LastMod: mod},
		{Path: "no-mod"},
	}, "https://example.test/")
	if !strings.HasPrefix(body, xml.Header) {
		t.Fatalf("sitemap missing XML header: %q", body)
	}
	var doc struct {
		XMLName xml.Name `xml:"urlset"`
		XMLNS   string   `xml:"xmlns,attr"`
		URLs    []struct {
			Loc     string `xml:"loc"`
			LastMod string `xml:"lastmod"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("sitemap XML invalid: %v\n%s", err, body)
	}
	if doc.XMLNS != sitemapNamespace {
		t.Errorf("xmlns = %q", doc.XMLNS)
	}
	if len(doc.URLs) != 3 {
		t.Fatalf("urls = %+v", doc.URLs)
	}
	if doc.URLs[0].Loc != "https://example.test/" || doc.URLs[0].LastMod != "2026-12-26T10:11:12Z" {
		t.Errorf("root url = %+v", doc.URLs[0])
	}
	if doc.URLs[1].Loc != "https://example.test/with%20space/fail.txt" || doc.URLs[1].LastMod != "2026-12-26T10:11:12Z" {
		t.Errorf("nested url = %+v", doc.URLs[1])
	}
	if doc.URLs[2].Loc != "https://example.test/no-mod" || doc.URLs[2].LastMod != "" {
		t.Errorf("no-mod url = %+v", doc.URLs[2])
	}

	if got := r.RenderRobots("https://example.test/"); got != "User-agent: *\nAllow: /\nSitemap: https://example.test/sitemap.xml\n" {
		t.Errorf("robots = %q", got)
	}
	if got := r.RenderRobots("http://host"); got != "User-agent: *\nAllow: /\nSitemap: http://host/sitemap.xml\n" {
		t.Errorf("robots without slash = %q", got)
	}
}

func TestRenderResourcePageBuildsSEO(t *testing.T) {
	r, err := New(repoTemplatesDir(t))
	if err != nil {
		t.Fatalf("New error: %v", err)
	}
	page := domain.PageData{
		Header: domain.Header{Title: "example.test"},
		Page:   domain.Page{Title: "Page title"},
		Resource: domain.PageResource{
			Path:           "folder",
			Name:           "folder",
			Kind:           string(domain.KindDir),
			CoverPath:      "folder/cover.png",
			Markdown:       []byte("# Heading\n\nText"),
			MarkdownLoaded: true,
		},
	}
	out, err := r.RenderResourcePage(page, "example.test", "https://example.test")
	if err != nil {
		t.Fatalf("RenderResourcePage error: %v", err)
	}
	html := string(out)
	for _, want := range []string{
		"<title>Page title</title>",
		`<meta name="description" content="Heading Text" />`,
		`<link rel="canonical" href="https://example.test/folder" />`,
		`<meta property="og:image" content="https://example.test/folder/cover.png?static&amp;width=1200&amp;height=630" />`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("html missing %q\n%s", want, html)
		}
	}
}

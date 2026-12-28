package renderer

import (
	"encoding/xml"
	"strings"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/text"
)

const sitemapNamespace = "http://www.sitemaps.org/schemas/sitemap/0.9"

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	XMLNS   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

// RenderSitemap renders sitemap XML from core-provided entries.
func (r *Renderer) RenderSitemap(entries []domain.SitemapEntry, baseURL string) string {
	base := strings.TrimRight(baseURL, "/")
	urls := make([]sitemapURL, 0, len(entries))
	for _, entry := range entries {
		loc := base + "/"
		if entry.Path != "" {
			loc = base + "/" + text.TransliteratePathSegments(entry.Path)
		}
		item := sitemapURL{Loc: loc}
		if !entry.LastMod.IsZero() {
			item.LastMod = entry.LastMod.UTC().Format(time.RFC3339)
		}
		urls = append(urls, item)
	}
	out, _ := xml.MarshalIndent(sitemapURLSet{
		XMLNS: sitemapNamespace,
		URLs:  urls,
	}, "", "  ")
	return xml.Header + string(out)
}

// RenderRobots renders robots.txt text.
func (r *Renderer) RenderRobots(baseURL string) string {
	return "User-agent: *\nAllow: /\nSitemap: " + strings.TrimRight(baseURL, "/") + "/sitemap.xml\n"
}

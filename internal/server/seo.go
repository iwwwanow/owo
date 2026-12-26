package server

import (
	"encoding/xml"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/iwwwanow/owo/internal/content"
	"github.com/iwwwanow/owo/internal/domain"
	"github.com/iwwwanow/owo/internal/text"
)

const sitemapNamespace = "http://www.sitemaps.org/schemas/sitemap/0.9"

var sitemapMaxURLs = 50000

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	XMLNS   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

func (s *Server) baseURL(r *http.Request) string {
	if s.publicURL != "" {
		return strings.TrimRight(s.publicURL, "/")
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if proto := forwardedProto(r); proto != "" {
		scheme = proto
	}
	return scheme + "://" + r.Host
}

func forwardedProto(r *http.Request) string {
	raw := r.Header.Get("X-Forwarded-Proto")
	if raw == "" {
		return ""
	}
	proto := strings.ToLower(strings.TrimSpace(strings.Split(raw, ",")[0]))
	if proto == "http" || proto == "https" {
		return proto
	}
	return ""
}

func allowGETOnly(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	w.Header().Set("Allow", "GET, HEAD")
	http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
	return false
}

// handleRobots serves /robots.txt.
//
// @Summary  Serve robots.txt
// @Description  Allows crawling and points to /sitemap.xml. Only GET and HEAD are allowed; other methods return 405.
// @Tags     seo
// @Produce  text/plain
// @Success  200  {string}  string  "robots.txt contents"
// @Failure  405  {string}  string  "method not allowed"
// @Router   /robots.txt [get]
func (s *Server) handleRobots(w http.ResponseWriter, r *http.Request) {
	if !allowGETOnly(w, r) {
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("User-agent: *\nAllow: /\nSitemap: " + s.baseURL(r) + "/sitemap.xml\n"))
}

// handleSitemap serves /sitemap.xml.
//
// @Summary  Serve sitemap.xml
// @Description  Returns a sitemap of visible pages with transliterated URLs. Skips dot-hidden resources, does not recurse into directory symlinks, and caps output at 50000 URLs. Only GET and HEAD are allowed; other methods return 405.
// @Tags     seo
// @Produce  application/xml
// @Success  200  {string}  string  "sitemap XML"
// @Failure  405  {string}  string  "method not allowed"
// @Router   /sitemap.xml [get]
func (s *Server) handleSitemap(w http.ResponseWriter, r *http.Request) {
	if !allowGETOnly(w, r) {
		return
	}
	base := s.baseURL(r)
	urls := make([]sitemapURL, 0, 1)
	root := s.store.Root()
	rootInfo, _ := os.Stat(root)
	s.addSitemapURL(base, "", rootInfo, &urls)
	s.walkSitemapDir(base, root, root, "", &urls)

	out, _ := xml.MarshalIndent(sitemapURLSet{
		XMLNS: sitemapNamespace,
		URLs:  urls,
	}, "", "  ")
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(out)
}

func (s *Server) addSitemapURL(base, relPath string, info os.FileInfo, urls *[]sitemapURL) bool {
	if len(*urls) >= sitemapMaxURLs {
		return false
	}
	loc := base + "/"
	if relPath != "" {
		loc = base + "/" + text.TransliteratePathSegments(relPath)
	}
	item := sitemapURL{Loc: loc}
	if info != nil {
		item.LastMod = info.ModTime().UTC().Format(time.RFC3339)
	}
	*urls = append(*urls, item)
	return true
}

func (s *Server) walkSitemapDir(base, root, dirFull, relPath string, urls *[]sitemapURL) {
	entries, _ := os.ReadDir(dirFull)
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if relPath == "" && domain.IsConfigFile(name) {
			continue
		}
		childRel := name
		if relPath != "" {
			childRel = relPath + "/" + name
		}
		childFull := filepath.Join(dirFull, name)
		if _, _, err := content.ResolveWithinRoot(root, childFull); err != nil {
			continue
		}
		info, err := os.Stat(childFull)
		if err == nil {
			if !s.addSitemapURL(base, childRel, info, urls) {
				return
			}
			if info.IsDir() && entry.Type()&os.ModeSymlink == 0 {
				s.walkSitemapDir(base, root, childFull, childRel, urls)
			}
		}
	}
}

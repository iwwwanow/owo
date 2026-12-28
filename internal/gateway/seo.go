package gateway

import (
	"net/http"
	"strings"
)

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
	body, err := s.renderer.RenderRobots(r.Context(), s.baseURL(r))
	if err != nil {
		s.writeSEORouteError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(body))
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
	entries, err := s.core.ListSitemapEntries(r.Context())
	if err != nil {
		s.writeSEORouteError(w, r, err)
		return
	}
	body, err := s.renderer.RenderSitemap(r.Context(), entries, base)
	if err != nil {
		s.writeSEORouteError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = w.Write([]byte(body))
}

func (s *Server) writeSEORouteError(w http.ResponseWriter, r *http.Request, err error) {
	if isFailedPrecondition(err) {
		http.NotFound(w, r)
		return
	}
	s.logger.Error("seo route failed", "path", r.URL.Path, "error", err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

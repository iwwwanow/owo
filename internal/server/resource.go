package server

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/iwwwanow/owo/internal/content"
	"github.com/iwwwanow/owo/internal/site"
)

func (s *Server) redirectLink(w http.ResponseWriter, r *http.Request, resolvedPath string) bool {
	if linkTarget := s.store.ResourceLink(resolvedPath); linkTarget != "" {
		decoded, _ := url.PathUnescape(linkTarget)
		http.Redirect(w, r, "/"+content.TransliteratePathSegments(decoded), http.StatusFound)
		return true
	}

	if strings.HasSuffix(resolvedPath, ".link") {
		if linkTarget := s.store.FileLinkTarget(resolvedPath); linkTarget != "" {
			decoded, _ := url.PathUnescape(linkTarget)
			if strings.HasPrefix(decoded, "http://") || strings.HasPrefix(decoded, "https://") {
				http.Redirect(w, r, decoded, http.StatusFound)
			} else {
				http.Redirect(w, r, "/"+content.TransliteratePathSegments(decoded), http.StatusFound)
			}
			return true
		}
	}

	return false
}

func (s *Server) handleResource(w http.ResponseWriter, r *http.Request, resourcePath, hostName string) {
	cfg, err := s.store.Config()
	if err != nil {
		s.logger.Warn("invalid uploads config, using defaults", "error", err)
	}
	page := s.site.ResourcePage(resourcePath, hostName, site.Config{HideItems: cfg.HideItems})
	html, err := s.renderer.RenderResourcePage(page)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeHTML(w, html)
}

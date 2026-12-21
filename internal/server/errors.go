package server

import (
	"fmt"
	"net/http"

	"github.com/iwwwanow/owo/internal/site"
)

func (s *Server) renderErrorPage(w http.ResponseWriter, r *http.Request, status int, path string) {
	statusText := fmt.Sprintf("%d %s", status, http.StatusText(status))
	message := "Internal server error."
	if status == http.StatusNotFound {
		message = "Page not found."
	}
	page := site.ErrorPageData{
		Header: site.Header{Title: r.Host},
		Page:   site.Page{Title: statusText},
		SEO: site.SEO{
			Title:       statusText,
			Description: message,
			SiteName:    r.Host,
			Locale:      "ru_RU",
			Noindex:     true,
		},
		StatusCode: status,
		StatusText: statusText,
		Message:    message,
		Path:       path,
	}

	html, err := s.renderer.RenderErrorPage(page)
	if err != nil {
		s.logger.Error("render error page failed", "status", status, "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	writeHTMLStatus(w, status, html)
}

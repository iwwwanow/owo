package server

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/iwwwanow/owo/internal/content"
)

func (s *Server) handleImageResize(w http.ResponseWriter, r *http.Request, resourcePath, width, height string) {
	if content.IsVideoExt(resourcePath) {
		s.handleStatic(w, r, s.store.Root(), resourcePath)
		return
	}

	resizedPath, err := s.cache.ResizedPath(resourcePath, width, height)
	if err != nil {
		resizedPath = filepath.Join(s.store.Root(), resourcePath)
	}

	if _, err := os.Stat(resizedPath); os.IsNotExist(err) {
		http.NotFound(w, r)
		return
	}

	setResizeContentType(w, filepath.Ext(resizedPath))
	http.ServeFile(w, r, resizedPath)
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request, staticDir, requestPath string) {
	fullPath, err := content.SafeJoin(staticDir, requestPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		http.NotFound(w, r)
		return
	}

	setStaticContentType(w, filepath.Ext(fullPath))
	http.ServeFile(w, r, fullPath)
}

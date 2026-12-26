package server

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/iwwwanow/owo/internal/content"
	"github.com/iwwwanow/owo/internal/domain"
)

func (s *Server) handleImageResize(w http.ResponseWriter, r *http.Request, resourcePath, width, height string) {
	realPath, ok := s.safeStaticPath(s.store.Root(), resourcePath)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if domain.IsVideoExt(realPath) {
		s.handleStatic(w, r, s.store.Root(), resourcePath)
		return
	}

	resizedPath, err := s.cache.ResizedPath(resourcePath, width, height)
	if err != nil {
		resizedPath = filepath.Join(s.store.Root(), resourcePath)
	}

	setResizeContentType(w, filepath.Ext(realPath))
	http.ServeFile(w, r, resizedPath)
}

func (s *Server) safeStaticPath(staticDir, requestPath string) (string, bool) {
	fullPath, err := content.SafeJoin(staticDir, requestPath)
	if err != nil {
		return "", false
	}
	if _, err := os.Lstat(fullPath); err != nil {
		return "", false
	}
	_, realPath, err := content.ResolveWithinRoot(staticDir, fullPath)
	if err != nil {
		s.logger.Warn("static path rejected", "path", requestPath, "error", err)
		return "", false
	}
	return realPath, true
}

// handleStatic serves static application files and raw uploads.
//
// @Summary  Serve a static file
// @Description  Serves application static files from STATIC_DIR under /assets/ without a page render. Symlinks resolving outside the static root are rejected with 404. Only GET is documented; the handler does not reject other methods.
// @Tags     static
// @Produce  text/css
// @Produce  application/javascript
// @Produce  image/png
// @Produce  image/jpeg
// @Produce  image/svg+xml
// @Produce  video/mp4
// @Produce  video/webm
// @Produce  video/quicktime
// @Param    path  path  string  true  "Static file path under /assets/"
// @Success  200   {file}  file     "Static file"
// @Failure  404   {string}  string  "not found"
// @Router   /assets/{path} [get]
func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request, staticDir, requestPath string) {
	realPath, ok := s.safeStaticPath(staticDir, requestPath)
	if !ok {
		http.NotFound(w, r)
		return
	}

	setStaticContentType(w, filepath.Ext(realPath))
	http.ServeFile(w, r, realPath)
}

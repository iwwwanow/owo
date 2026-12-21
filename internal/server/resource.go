package server

import (
	"net/http"

	"github.com/iwwwanow/owo/internal/site"
)

// handleResource serves GET /{path} (including / for the uploads root).
//
// @Summary  Render a page, page items JSON or a raw file
// @Description  Renders the owo HTML page for the resource at path. When the api query parameter is present, returns the page metadata and resource groups as JSON. When the static query parameter is present, serves the raw file from uploads instead (static takes precedence over api). With static plus width and/or height, images are resized (images only; video requests return the original file). The empty path is the uploads root (/). The path may contain nested segments (shown without slashes in this path template); only GET is documented, and the handler does not reject other methods.
// @Tags     pages
// @Produce  html
// @Produce  json
// @Param    path    path   string  true   "Resource path relative to uploads (transliterated; nested segments allowed)"
// @Param    api     query  bool    false  "Return page items JSON (presence flag)"
// @Param    static  query  bool    false  "Serve the raw file instead of the rendered page (presence flag)"
// @Param    width   query  int     false  "Target image width for resize (requires static)"
// @Param    height  query  int     false  "Target image height for resize (requires static)"
// @Success  200     {object}  apiPageItems  "Page items JSON when api is present; HTML page or raw/resized file otherwise"
// @Failure  404     {object}  apiError      "JSON error when api is present; HTML 404 page otherwise"
// @Failure  500     {string}  string        "Internal server error (HTML page for page render errors)"
// @Router   /{path} [get]
func (s *Server) handleResource(w http.ResponseWriter, r *http.Request, resourcePath, hostName string) {
	cfg, err := s.store.Config()
	if err != nil {
		s.logger.Warn("invalid uploads config, using defaults", "error", err)
	}
	page := s.site.ResourcePage(resourcePath, hostName, site.Config{
		HideItems:           cfg.HideItems,
		HeaderExtendContent: cfg.Header.ExtendContent,
		FooterExtendContent: cfg.Footer.ExtendContent,
		BaseURL:             s.baseURL(r),
	})
	if page.Resource.Type == "" {
		if r.URL.Query().Has("api") {
			writeAPINotFound(w)
		} else {
			s.renderErrorPage(w, r, http.StatusNotFound, r.URL.Path)
		}
		return
	}
	if r.URL.Query().Has("api") {
		writeJSON(w, http.StatusOK, newPageItemsResponse(page))
		return
	}
	html, err := s.renderer.RenderResourcePage(page)
	if err != nil {
		s.logger.Error("render resource page failed", "error", err, "path", resourcePath)
		s.renderErrorPage(w, r, http.StatusInternalServerError, "")
		return
	}

	writeHTML(w, html)
}

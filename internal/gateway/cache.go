package gateway

import (
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// handleCacheClear clears the image resize cache.
//
// @Summary  Clear the image cache
// @Description  Clears and recreates the image resize cache directory. Requires Authorization: Bearer <ADMIN_TOKEN>; returns 404 when ADMIN_TOKEN is unset.
// @Tags     admin
// @Security BearerAuth
// @Success  204  {string}  string  "cache cleared"
// @Failure  401  {string}  string  "unauthorized"
// @Failure  404  {string}  string  "not found (ADMIN_TOKEN is unset)"
// @Failure  405  {string}  string  "method not allowed"
// @Failure  500  {string}  string  "cache clear failed"
// @Router   /cache/clear [post]
func (s *Server) handleCacheClear(w http.ResponseWriter, r *http.Request) {
	if err := s.core.ClearCache(r.Context()); err != nil {
		if status.Code(err) == codes.FailedPrecondition {
			http.NotFound(w, r)
			return
		}
		http.Error(w, statusMessage(err), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

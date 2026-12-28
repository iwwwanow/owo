package gateway

import (
	"fmt"
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (s *Server) renderErrorPage(w http.ResponseWriter, r *http.Request, code int, path string) {
	statusText := fmt.Sprintf("%d %s", code, http.StatusText(code))
	message := "Internal server error."
	if code == http.StatusNotFound {
		message = "Page not found."
	}
	html, err := s.renderer.RenderErrorPage(r.Context(), code, statusText, message, path, r.Host, s.baseURL(r))
	if err != nil {
		if isFailedPrecondition(err) {
			http.NotFound(w, r)
			return
		}
		s.logger.Error("render error page failed", "status", code, "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	writeHTMLStatus(w, code, html)
}

func writeHTML(w http.ResponseWriter, html string) {
	writeHTMLStatus(w, http.StatusOK, html)
}

func writeHTMLStatus(w http.ResponseWriter, code int, html string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write([]byte(html))
}

func isFailedPrecondition(err error) bool {
	return status.Code(err) == codes.FailedPrecondition
}

func statusMessage(err error) string {
	if st, ok := status.FromError(err); ok && st.Message() != "" {
		return st.Message()
	}
	return err.Error()
}

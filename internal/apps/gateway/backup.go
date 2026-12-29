package gateway

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const backupWriteTimeout = 10 * time.Minute

type apiBackupGroup struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	Available    bool   `json:"available"`
	FileCount    uint64 `json:"file_count"`
	SizeBytes    uint64 `json:"size_bytes"`
	LastModified string `json:"last_modified,omitempty"`
}

type apiBackupIndex struct {
	Groups []apiBackupGroup `json:"groups"`
}

// handleBackup serves the backup index at /backup and group archives at
// /backup/{group}.
func (s *Server) handleBackup(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "backup" || path == "backup/" {
		s.handleBackupIndex(w, r)
		return
	}
	group := strings.TrimPrefix(path, "backup/")
	if group == "" || strings.Contains(group, "/") || group == "." || group == ".." {
		http.NotFound(w, r)
		return
	}
	s.handleBackupGroup(w, r, group)
}

func (s *Server) handleBackupIndex(w http.ResponseWriter, r *http.Request) {
	infos, err := s.core.GetBackupIndex(r.Context())
	if err != nil {
		s.writeBackupError(w, r, err)
		return
	}
	out := apiBackupIndex{Groups: make([]apiBackupGroup, 0, len(infos))}
	for _, info := range infos {
		item := apiBackupGroup{
			Name:        info.Name,
			Description: info.Description,
			Available:   info.Available,
			FileCount:   info.FileCount,
			SizeBytes:   info.SizeBytes,
		}
		if !info.LastModified.IsZero() {
			item.LastModified = info.LastModified.UTC().Format(time.RFC3339)
		}
		out.Groups = append(out.Groups, item)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleBackupGroup(w http.ResponseWriter, r *http.Request, group string) {
	controller := http.NewResponseController(w)
	if err := controller.SetWriteDeadline(time.Now().Add(backupWriteTimeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		s.logger.Error("backup write deadline error", "error", err)
	}
	reader, err := s.core.BackupGroup(r.Context(), group)
	if err != nil {
		s.writeBackupError(w, r, err)
		return
	}
	defer reader.Close()

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, reader.Metadata().Filename))
	if _, err := io.Copy(w, reader); err != nil {
		s.logger.Error("backup error", "error", err)
	}
}

func (s *Server) writeBackupError(w http.ResponseWriter, r *http.Request, err error) {
	switch status.Code(err) {
	case codes.FailedPrecondition, codes.NotFound:
		http.NotFound(w, r)
	case codes.AlreadyExists:
		http.Error(w, http.StatusText(http.StatusTooManyRequests), http.StatusTooManyRequests)
	case codes.OutOfRange:
		http.Error(w, statusMessage(err), http.StatusRequestEntityTooLarge)
	default:
		s.logger.Error("backup error", "error", err)
		http.Error(w, "backup failed", http.StatusInternalServerError)
	}
}

package gateway

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const backupWriteTimeout = 10 * time.Minute

// handleBackup streams a zip archive of uploads.
//
// @Summary  Download a backup archive
// @Description  Downloads a zip archive of all files in uploads. Only one backup runs at a time; a concurrent request returns 429. Invalid or external symlinks are skipped and directory symlinks are not recursed into. Requires Authorization: Bearer <ADMIN_TOKEN>; returns 404 when ADMIN_TOKEN is unset.
// @Tags     admin
// @Produce  application/zip
// @Security BearerAuth
// @Success  200  {file}    file    "Zip archive (owo-backup-YYYYMMDD-HHMMSS.zip)"
// @Failure  401  {string}  string  "unauthorized"
// @Failure  404  {string}  string  "not found (ADMIN_TOKEN is unset)"
// @Failure  405  {string}  string  "method not allowed"
// @Failure  413  {string}  string  "backup exceeds BACKUP_MAX_BYTES or BACKUP_MAX_FILES"
// @Failure  429  {string}  string  "another backup is already running"
// @Failure  500  {string}  string  "backup failed"
// @Router   /backup [get]
func (s *Server) handleBackup(w http.ResponseWriter, r *http.Request) {
	controller := http.NewResponseController(w)
	if err := controller.SetWriteDeadline(time.Now().Add(backupWriteTimeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		s.logger.Error("backup write deadline error", "error", err)
	}

	reader, err := s.core.Backup(r.Context())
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
	case codes.FailedPrecondition:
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

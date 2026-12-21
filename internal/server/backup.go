package server

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/iwwwanow/owo/internal/content"
)

const backupWriteTimeout = 10 * time.Minute

var (
	filepathRel           = filepath.Rel
	errBackupTooLarge     = errors.New("backup exceeds maximum size")
	errBackupTooManyFiles = errors.New("backup exceeds maximum file count")
)

type backupEntry struct {
	absPath string
	relPath string
}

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

	if !s.backupActive.CompareAndSwap(false, true) {
		http.Error(w, http.StatusText(http.StatusTooManyRequests), http.StatusTooManyRequests)
		return
	}
	defer s.backupActive.Store(false)

	entries, err := s.collectBackupEntries(s.store.Root())
	if err != nil {
		switch {
		case errors.Is(err, errBackupTooLarge), errors.Is(err, errBackupTooManyFiles):
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		default:
			s.logger.Error("backup error", "error", err)
			http.Error(w, "backup failed", http.StatusInternalServerError)
		}
		return
	}

	filename := fmt.Sprintf("owo-backup-%s.zip", time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))

	zw := zip.NewWriter(w)
	defer func() {
		if err := zw.Close(); err != nil {
			s.logger.Error("backup error", "error", err)
		}
	}()

	if err := writeBackupZip(zw, entries); err != nil {
		s.logger.Error("backup error", "error", err)
	}
}

func (s *Server) collectBackupEntries(publicDir string) ([]backupEntry, error) {
	var entries []backupEntry
	var totalBytes int64
	err := filepath.Walk(publicDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		absPath := path
		if info.Mode()&os.ModeSymlink != 0 {
			targetInfo, statErr := os.Stat(path)
			if statErr != nil {
				s.logger.Warn("skipping invalid symlink in backup", "path", path, "error", statErr)
				return nil
			}
			_, realPath, resolveErr := content.ResolveWithinRoot(publicDir, path)
			if resolveErr != nil {
				s.logger.Warn("skipping symlink outside uploads in backup", "path", path, "error", resolveErr)
				return nil
			}
			if targetInfo.IsDir() {
				return nil
			}
			info = targetInfo
			absPath = realPath
		}
		rel, err := filepathRel(publicDir, path)
		if err != nil {
			return err
		}
		totalBytes += info.Size()
		if totalBytes > s.backupMaxBytes {
			return errBackupTooLarge
		}
		entries = append(entries, backupEntry{absPath: absPath, relPath: rel})
		if int64(len(entries)) > s.backupMaxFiles {
			return errBackupTooManyFiles
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return entries, nil
}

func writeBackupZip(zw *zip.Writer, entries []backupEntry) error {
	for _, entry := range entries {
		if err := writeBackupEntry(zw, entry); err != nil {
			return err
		}
	}
	return nil
}

func writeBackupEntry(zw *zip.Writer, entry backupEntry) error {
	f, err := os.Open(entry.absPath)
	if err != nil {
		return err
	}
	defer f.Close()
	wZip, err := zw.Create(entry.relPath)
	if err != nil {
		return err
	}
	_, err = io.Copy(wZip, f)
	return err
}

package core

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/iwwwanow/owo/internal/apps/core/content"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	filepathRel           = filepath.Rel
	openBackupFile        = os.Open
	errBackupTooLarge     = errors.New("backup exceeds maximum size")
	errBackupTooManyFiles = errors.New("backup exceeds maximum file count")
)

type backupEntry struct {
	absPath string
	relPath string
}

type backupStreamWriter struct {
	stream grpc.ServerStreamingServer[contracts.BackupResponse]
}

func (w backupStreamWriter) Write(p []byte) (int, error) {
	chunk := append([]byte(nil), p...)
	if err := w.stream.Send(&contracts.BackupResponse{
		Kind: &contracts.BackupResponse_Data{Data: chunk},
	}); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (s *Server) Backup(_ *contracts.BackupRequest, stream grpc.ServerStreamingServer[contracts.BackupResponse]) error {
	if err := s.requireFeature(domain.FeatureCoreBackup); err != nil {
		return err
	}
	if !s.backupActive.CompareAndSwap(false, true) {
		st := status.New(codes.AlreadyExists, "another backup is already running")
		st, _ = st.WithDetails(&contracts.BackupInProgress{Message: "another backup is already running"})
		return st.Err()
	}
	defer s.backupActive.Store(false)

	entries, err := s.collectBackupEntries(s.store.Root())
	if err != nil {
		switch {
		case errors.Is(err, errBackupTooLarge):
			return backupLimitError(contracts.BackupLimitExceeded_REASON_MAX_BYTES, err.Error())
		case errors.Is(err, errBackupTooManyFiles):
			return backupLimitError(contracts.BackupLimitExceeded_REASON_MAX_FILES, err.Error())
		default:
			s.logger.Error("backup error", "error", err)
			return status.Error(codes.Internal, "backup failed")
		}
	}

	filename := fmt.Sprintf("owo-backup-%s.zip", time.Now().Format("20060102-150405"))
	if err := stream.Send(&contracts.BackupResponse{
		Kind: &contracts.BackupResponse_Metadata{
			Metadata: &contracts.BackupMetadata{Filename: filename},
		},
	}); err != nil {
		return err
	}

	zw := zip.NewWriter(backupStreamWriter{stream: stream})
	defer func() {
		if err := zw.Close(); err != nil {
			s.logger.Error("backup error", "error", err)
		}
	}()
	if err := writeBackupZip(zw, entries); err != nil {
		s.logger.Error("backup error", "error", err)
	}
	return nil
}

func backupLimitError(reason contracts.BackupLimitExceeded_Reason, message string) error {
	st := status.New(codes.OutOfRange, message)
	st, _ = st.WithDetails(&contracts.BackupLimitExceeded{Reason: reason, Message: message})
	return st.Err()
}

func (s *Server) collectBackupEntries(publicDir string) ([]backupEntry, error) {
	var entries []backupEntry
	var totalBytes int64
	err := filepath.Walk(publicDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if path == filepath.Join(publicDir, domain.ServiceTmpDir) {
				return filepath.SkipDir
			}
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
	f, err := openBackupFile(entry.absPath)
	if err != nil {
		return err
	}
	defer f.Close()
	wZip, err := zw.Create(entry.relPath)
	if err == nil {
		_, err = io.Copy(wZip, f)
	}
	return err
}

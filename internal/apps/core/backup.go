package core

import (
	"archive/zip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/iwwwanow/owo/internal/apps/core/content"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/layout"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
	_ "modernc.org/sqlite"
)

var (
	filepathRel           = filepath.Rel
	filepathWalk          = filepath.Walk
	openBackupFile        = os.Open
	backupTempDirFn       = os.MkdirTemp
	backupSQLOpen         = sql.Open
	errBackupTooLarge     = errors.New("backup exceeds maximum size")
	errBackupTooManyFiles = errors.New("backup exceeds maximum file count")
	errUnknownBackupGroup = errors.New("unknown backup group")
)

var backupGroupOrder = []string{"uploads", "keys", "data", "private", "extensions", "logs"}

var backupGroupDescriptions = map[string]string{
	"uploads":    "uploaded content",
	"keys":       "instance and extension keys",
	"data":       "module and service databases",
	"private":    "private overlay files",
	"extensions": "installed extension revisions",
	"logs":       "diagnostics logs",
}

type backupEntry struct {
	absPath string
	relPath string
	size    int64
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

func (s *Server) backupPaths() layout.Paths {
	if s.paths.Uploads != "" || s.store == nil {
		return s.paths
	}
	root := s.store.Root()
	parent := filepath.Dir(root)
	return layout.Paths{
		Root:       parent,
		Uploads:    root,
		Data:       filepath.Join(parent, layout.DirData),
		Keys:       filepath.Join(parent, layout.DirKeys),
		Extensions: filepath.Join(parent, layout.DirExtensions),
		Logs:       filepath.Join(parent, layout.DirLogs),
		Cache:      filepath.Join(parent, layout.DirCache),
		Private:    filepath.Join(parent, layout.DirPrivate),
	}
}

func backupGroupDir(paths layout.Paths, group string) string {
	switch group {
	case "uploads":
		return paths.Uploads
	case "keys":
		return paths.Keys
	case "data":
		return paths.Data
	case "private":
		return paths.Private
	case "extensions":
		return paths.Extensions
	case "logs":
		return paths.Logs
	default:
		return ""
	}
}

func skipBackupPath(group, rel string) bool {
	if domain.IsServiceTmpPath(rel) || strings.HasPrefix(rel, ".owo.tmp/") {
		return true
	}
	base := filepath.Base(rel)
	if strings.HasSuffix(base, ".db-wal") || strings.HasSuffix(base, ".db-shm") {
		return true
	}
	for _, segment := range strings.Split(filepath.ToSlash(rel), "/") {
		if domain.IsSensitiveUploadName(segment) {
			if group == "private" && segment == ".env.encrypted" {
				continue
			}
			return true
		}
	}
	return false
}

func isSQLiteFile(path string) bool {
	f, err := openBackupFile(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 16)
	n, _ := io.ReadFull(f, buf)
	return n == 16 && string(buf) == "SQLite format 3\x00"
}

func quoteSQLitePath(path string) string {
	return "'" + strings.ReplaceAll(path, "'", "''") + "'"
}

func snapshotSQLite(dbPath, tempDir string, seq int) (string, error) {
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		return "", err
	}
	dst := filepath.Join(tempDir, fmt.Sprintf("snapshot-%d.db", seq))
	db, err := backupSQLOpen("sqlite", dbPath)
	if err != nil {
		return "", err
	}
	if _, err := db.Exec("VACUUM INTO " + quoteSQLitePath(dst)); err != nil {
		_ = db.Close()
		return "", err
	}
	_ = db.Close()
	_ = os.Chmod(dst, 0o600)
	return dst, nil
}

func (s *Server) backupGroupInfo(name string) *contracts.BackupGroup {
	info := &contracts.BackupGroup{Name: name, Description: backupGroupDescriptions[name]}
	dir := backupGroupDir(s.backupPaths(), name)
	if dir == "" {
		return info
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return info
	}
	info.Available = true
	var count uint64
	var size uint64
	var last time.Time
	walkErr := filepathWalk(dir, func(path string, fi os.FileInfo, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if fi.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		rel = filepath.ToSlash(rel)
		if skipBackupPath(name, rel) {
			return nil
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			target, statErr := os.Stat(path)
			if statErr != nil {
				return nil
			}
			if target.IsDir() {
				return nil
			}
			relTarget, _, resolveErr := content.ResolveWithinRoot(dir, path)
			if resolveErr != nil {
				return nil
			}
			if skipBackupPath(name, filepath.ToSlash(relTarget)) {
				return nil
			}
			fi = target
		}
		if !fi.Mode().IsRegular() {
			return nil
		}
		count++
		if fi.Size() > 0 {
			size += uint64(fi.Size())
		}
		if fi.ModTime().After(last) {
			last = fi.ModTime()
		}
		return nil
	})
	if walkErr != nil {
		info.Available = false
		return info
	}
	info.FileCount = count
	info.SizeBytes = size
	if !last.IsZero() {
		info.LastModified = timestamppb.New(last)
	}
	return info
}

func (s *Server) GetBackupIndex(_ context.Context, _ *contracts.GetBackupIndexRequest) (*contracts.GetBackupIndexResponse, error) {
	if err := s.requireFeature(domain.FeatureCoreBackup); err != nil {
		return nil, err
	}
	groups := make([]*contracts.BackupGroup, 0, len(backupGroupOrder))
	for _, name := range backupGroupOrder {
		groups = append(groups, s.backupGroupInfo(name))
	}
	return &contracts.GetBackupIndexResponse{Groups: groups}, nil
}

func (s *Server) collectBackupGroup(group, tempRoot string) ([]backupEntry, error) {
	paths := s.backupPaths()
	dir := backupGroupDir(paths, group)
	if dir == "" {
		return nil, errUnknownBackupGroup
	}
	st, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if group == "uploads" {
				return nil, err
			}
			return nil, status.Error(codes.NotFound, "backup group unavailable")
		}
		return nil, err
	}
	if !st.IsDir() {
		return nil, status.Error(codes.NotFound, "backup group unavailable")
	}
	var entries []backupEntry
	var totalBytes int64
	seq := 0
	err = filepathWalk(dir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			if errors.Is(walkErr, os.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if info.IsDir() {
			if path == filepath.Join(dir, domain.ServiceTmpDir) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, relErr := filepathRel(dir, path)
		if relErr != nil {
			return relErr
		}
		relSlash := filepath.ToSlash(rel)
		if skipBackupPath(group, relSlash) {
			return nil
		}
		absPath := path
		if info.Mode()&os.ModeSymlink != 0 {
			targetInfo, statErr := os.Stat(path)
			if statErr != nil {
				s.logger.Warn("skipping invalid symlink in backup", "path", path, "error", statErr)
				return nil
			}
			relTarget, realPath, resolveErr := content.ResolveWithinRoot(dir, path)
			if resolveErr != nil {
				s.logger.Warn("skipping symlink outside uploads in backup", "path", path, "error", resolveErr)
				return nil
			}
			if skipBackupPath(group, filepath.ToSlash(relTarget)) {
				return nil
			}
			if targetInfo.IsDir() {
				return nil
			}
			info = targetInfo
			absPath = realPath
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if isSQLiteFile(absPath) {
			seq++
			snap, snapErr := snapshotSQLite(absPath, tempRoot, seq)
			if snapErr != nil {
				return fmt.Errorf("snapshot sqlite %s: %w", relSlash, snapErr)
			}
			absPath = snap
			if snapInfo, statErr := os.Stat(snap); statErr == nil {
				info = snapInfo
			}
		}
		totalBytes += info.Size()
		if totalBytes > s.backupMaxBytes {
			return errBackupTooLarge
		}
		entries = append(entries, backupEntry{absPath: absPath, relPath: group + "/" + relSlash, size: info.Size()})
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

func (s *Server) Backup(req *contracts.BackupRequest, stream grpc.ServerStreamingServer[contracts.BackupResponse]) error {
	if err := s.requireFeature(domain.FeatureCoreBackup); err != nil {
		return err
	}
	if !s.backupActive.CompareAndSwap(false, true) {
		st := status.New(codes.AlreadyExists, "another backup is already running")
		st, _ = st.WithDetails(&contracts.BackupInProgress{Message: "another backup is already running"})
		return st.Err()
	}
	defer s.backupActive.Store(false)

	group := req.GetGroup()
	if group == "" {
		group = "uploads"
	}
	groups := []string{group}
	if group == "all" {
		groups = append([]string(nil), backupGroupOrder...)
	} else if backupGroupDir(s.backupPaths(), group) == "" {
		return status.Error(codes.NotFound, "unknown backup group")
	}
	tempRoot, err := backupTempDirFn("", "owo-backup-*")
	if err != nil {
		s.logger.Error("backup temp dir error", "error", err)
		return status.Error(codes.Internal, "backup failed")
	}
	defer os.RemoveAll(tempRoot)
	_ = os.Chmod(tempRoot, 0o700)

	var entries []backupEntry
	var totalBytes int64
	var totalFiles int
	for _, name := range groups {
		groupEntries, err := s.collectBackupGroup(name, tempRoot)
		if err != nil {
			if group == "all" && status.Code(err) == codes.NotFound {
				continue
			}
			return s.backupCollectionError(err)
		}
		for _, entry := range groupEntries {
			totalBytes += entry.size
			totalFiles++
		}
		if totalBytes > s.backupMaxBytes {
			return backupLimitError(contracts.BackupLimitExceeded_REASON_MAX_BYTES, errBackupTooLarge.Error())
		}
		if int64(totalFiles) > s.backupMaxFiles {
			return backupLimitError(contracts.BackupLimitExceeded_REASON_MAX_FILES, errBackupTooManyFiles.Error())
		}
		entries = append(entries, groupEntries...)
	}

	filename := fmt.Sprintf("owo-backup-%s-%s.zip", group, time.Now().Format("20060102-150405"))
	if err := stream.Send(&contracts.BackupResponse{
		Kind: &contracts.BackupResponse_Metadata{
			Metadata: &contracts.BackupMetadata{Filename: filename, Group: group},
		},
	}); err != nil {
		return err
	}
	zw := zip.NewWriter(backupStreamWriter{stream: stream})
	if err := writeBackupZip(zw, entries); err != nil {
		s.logger.Error("backup error", "error", err)
		_ = zw.Close()
		return err
	}
	if err := zw.Close(); err != nil {
		s.logger.Error("backup error", "error", err)
		return err
	}
	return nil
}

func (s *Server) backupCollectionError(err error) error {
	switch {
	case errors.Is(err, errBackupTooLarge):
		return backupLimitError(contracts.BackupLimitExceeded_REASON_MAX_BYTES, err.Error())
	case errors.Is(err, errBackupTooManyFiles):
		return backupLimitError(contracts.BackupLimitExceeded_REASON_MAX_FILES, err.Error())
	case status.Code(err) == codes.NotFound:
		return err
	case errors.Is(err, errUnknownBackupGroup):
		return status.Error(codes.NotFound, "unknown backup group")
	default:
		s.logger.Error("backup error", "error", err)
		return status.Error(codes.Internal, "backup failed")
	}
}

func backupLimitError(reason contracts.BackupLimitExceeded_Reason, message string) error {
	st := status.New(codes.OutOfRange, message)
	st, _ = st.WithDetails(&contracts.BackupLimitExceeded{Reason: reason, Message: message})
	return st.Err()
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

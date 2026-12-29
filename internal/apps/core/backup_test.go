package core

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/apps/core/registry"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeBackupStream struct {
	grpc.ServerStream
	msgs   []*contracts.BackupResponse
	calls  int
	failAt int
}

func (f *fakeBackupStream) Send(msg *contracts.BackupResponse) error {
	f.calls++
	if f.failAt > 0 && f.calls == f.failAt {
		return errors.New("send failed")
	}
	f.msgs = append(f.msgs, msg)
	return nil
}

func backupResult(t *testing.T, stream *fakeBackupStream) (string, []byte) {
	t.Helper()
	if len(stream.msgs) == 0 {
		t.Fatal("no Backup messages sent")
	}
	meta := stream.msgs[0].GetMetadata()
	if meta == nil {
		t.Fatalf("first Backup message is not metadata: %+v", stream.msgs[0])
	}
	var data []byte
	for _, msg := range stream.msgs[1:] {
		if msg.GetData() == nil {
			t.Fatalf("non-data message after metadata: %+v", msg)
		}
		data = append(data, msg.GetData()...)
	}
	return meta.GetFilename(), data
}

func TestBackup(t *testing.T) {
	srv, uploads, _ := setupCore(t)
	outside := filepath.Join(t.TempDir(), "outside.txt")
	writeTestFile(t, outside, "outside secret")
	if err := os.Symlink(outside, filepath.Join(uploads, "external-backup.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing-target", filepath.Join(uploads, "broken-backup.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("page", filepath.Join(uploads, "loop-backup")); err != nil {
		t.Fatal(err)
	}

	stream := &fakeBackupStream{}
	if err := srv.Backup(&contracts.BackupRequest{}, stream); err != nil {
		t.Fatalf("Backup error: %v", err)
	}
	filename, data := backupResult(t, stream)
	if !strings.HasPrefix(filename, "owo-backup-") || !strings.HasSuffix(filename, ".zip") {
		t.Errorf("filename = %q", filename)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	files := make(map[string]string)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(content)
	}
	if files["uploads/plain.txt"] != "plain" || files["uploads/page/child.txt"] != "child" || files["uploads/alias.txt"] != "target" {
		t.Errorf("backup files = %+v", files)
	}
	for _, name := range []string{"uploads/external-backup.txt", "uploads/broken-backup.txt", "uploads/loop-backup"} {
		if _, ok := files[name]; ok {
			t.Errorf("backup should skip %s", name)
		}
	}
	for name := range files {
		if strings.HasPrefix(name, "uploads/loop-backup/") {
			t.Errorf("backup recursed into directory symlink: %s", name)
		}
	}
	if srv.backupActive.Load() {
		t.Error("backup flag not released")
	}
}

func TestBackupErrors(t *testing.T) {
	srv, uploads, _ := setupCore(t)

	t.Run("feature disabled", func(t *testing.T) {
		disabled := newCoreServer(t, uploads, "", func(o *Options) {
			o.Registry = registry.New(registry.Options{DisabledFeatures: map[string]bool{domain.FeatureCoreBackup: true}})
		})
		err := disabled.Backup(&contracts.BackupRequest{}, &fakeBackupStream{})
		detail := featureDetail(t, err)
		if detail.GetFeatureId() != domain.FeatureCoreBackup {
			t.Errorf("detail = %+v", detail)
		}
	})

	t.Run("already running", func(t *testing.T) {
		srv.backupActive.Store(true)
		defer srv.backupActive.Store(false)
		err := srv.Backup(&contracts.BackupRequest{}, &fakeBackupStream{})
		st := status.Convert(err)
		if st.Code() != codes.AlreadyExists {
			t.Fatalf("code = %v, want AlreadyExists (%v)", st.Code(), err)
		}
		found := false
		for _, detail := range st.Details() {
			if progress, ok := detail.(*contracts.BackupInProgress); ok && progress.GetMessage() != "" {
				found = true
			}
		}
		if !found {
			t.Errorf("missing BackupInProgress detail in %v", err)
		}
	})

	t.Run("size limit", func(t *testing.T) {
		limited := newCoreServer(t, uploads, "", func(o *Options) { o.BackupMaxBytes = 1 })
		stream := &fakeBackupStream{}
		err := limited.Backup(&contracts.BackupRequest{}, stream)
		detail := backupLimitDetail(t, err, contracts.BackupLimitExceeded_REASON_MAX_BYTES)
		if detail.GetMessage() == "" {
			t.Error("limit message empty")
		}
		if limited.backupActive.Load() {
			t.Error("backup flag not released after size limit")
		}
	})

	t.Run("file count limit", func(t *testing.T) {
		limited := newCoreServer(t, uploads, "", func(o *Options) { o.BackupMaxFiles = 1 })
		err := limited.Backup(&contracts.BackupRequest{}, &fakeBackupStream{})
		backupLimitDetail(t, err, contracts.BackupLimitExceeded_REASON_MAX_FILES)
	})

	t.Run("walk error", func(t *testing.T) {
		missing := newCoreServer(t, filepath.Join(t.TempDir(), "missing"), "", nil)
		err := missing.Backup(&contracts.BackupRequest{}, &fakeBackupStream{})
		if status.Code(err) != codes.Internal {
			t.Errorf("code = %v, want Internal (%v)", status.Code(err), err)
		}
		if missing.backupActive.Load() {
			t.Error("backup flag not released after walk error")
		}
	})

	t.Run("rel error", func(t *testing.T) {
		oldRel := filepathRel
		filepathRel = func(string, string) (string, error) { return "", errors.New("rel failed") }
		defer func() { filepathRel = oldRel }()
		err := srv.Backup(&contracts.BackupRequest{}, &fakeBackupStream{})
		if status.Code(err) != codes.Internal {
			t.Errorf("code = %v, want Internal (%v)", status.Code(err), err)
		}
	})

	t.Run("metadata send error", func(t *testing.T) {
		stream := &fakeBackupStream{failAt: 1}
		if err := srv.Backup(&contracts.BackupRequest{}, stream); err == nil {
			t.Fatal("expected metadata send error")
		}
		if srv.backupActive.Load() {
			t.Error("backup flag not released after metadata error")
		}
	})

	t.Run("data send error", func(t *testing.T) {
		stream := &fakeBackupStream{failAt: 2}
		if err := srv.Backup(&contracts.BackupRequest{}, stream); err == nil {
			t.Fatal("Backup after metadata with send error = nil, want error")
		}
		if srv.backupActive.Load() {
			t.Error("backup flag not released after data error")
		}
	})

	t.Run("open entry error", func(t *testing.T) {
		oldOpen := openBackupFile
		openBackupFile = func(string) (*os.File, error) { return nil, errors.New("open failed") }
		defer func() { openBackupFile = oldOpen }()
		stream := &fakeBackupStream{}
		if err := srv.Backup(&contracts.BackupRequest{}, stream); err == nil {
			t.Fatal("Backup with open error = nil, want error")
		}
		if _, data := backupResult(t, stream); len(data) == 0 {
			t.Error("backup archive should contain metadata bytes")
		}
		if srv.backupActive.Load() {
			t.Error("backup flag not released after open error")
		}
	})
}

func backupLimitDetail(t *testing.T, err error, reason contracts.BackupLimitExceeded_Reason) *contracts.BackupLimitExceeded {
	t.Helper()
	st := status.Convert(err)
	if st.Code() != codes.OutOfRange {
		t.Fatalf("code = %v, want OutOfRange (%v)", st.Code(), err)
	}
	for _, detail := range st.Details() {
		if limit, ok := detail.(*contracts.BackupLimitExceeded); ok {
			if limit.GetReason() != reason {
				t.Errorf("limit reason = %v, want %v", limit.GetReason(), reason)
			}
			return limit
		}
	}
	t.Fatalf("missing BackupLimitExceeded detail in %v", err)
	return nil
}

func TestWriteBackupEntryErrors(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file.txt")
	writeTestFile(t, file, "data")

	t.Run("copy error", func(t *testing.T) {
		zw := zip.NewWriter(&bytes.Buffer{})
		if err := writeBackupEntry(zw, backupEntry{absPath: t.TempDir(), relPath: "dir"}); err == nil {
			t.Fatal("expected copy error")
		}
	})

	t.Run("open error", func(t *testing.T) {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		err := writeBackupEntry(zw, backupEntry{
			absPath: filepath.Join(t.TempDir(), "missing.txt"),
			relPath: "missing.txt",
		})
		if err == nil {
			t.Fatal("expected open error")
		}
		_ = zw.Close()
	})
}

func TestBackupSkipsServiceTmp(t *testing.T) {
	srv, uploads, _ := setupCore(t)
	writeTestFile(t, filepath.Join(uploads, ".owo.tmp", "secret.txt"), "secret")
	writeTestFile(t, filepath.Join(uploads, "visible.txt"), "visible")
	entries, err := srv.collectBackupGroup("uploads", t.TempDir())
	if err != nil {
		t.Fatalf("collectBackupGroup: %v", err)
	}
	visible := false
	for _, entry := range entries {
		if strings.HasPrefix(filepath.ToSlash(entry.relPath), "uploads/.owo.tmp") {
			t.Errorf("backup included service tmp entry: %+v", entry)
		}
		if entry.relPath == "uploads/visible.txt" {
			visible = true
		}
	}
	if !visible {
		t.Error("backup entries missing uploads/visible.txt")
	}
}

package server

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type failWriter struct {
	header http.Header
}

func (f failWriter) Header() http.Header {
	if f.header == nil {
		return http.Header{}
	}
	return f.header
}

func (f failWriter) WriteHeader(int) {}

func (f failWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadline time.Time
	err      error
}

func (d *deadlineRecorder) SetWriteDeadline(deadline time.Time) error {
	d.deadline = deadline
	return d.err
}

type blockingWriter struct {
	header  http.Header
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func newBlockingWriter() *blockingWriter {
	return &blockingWriter{
		header:  http.Header{},
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
}

func (b *blockingWriter) Header() http.Header { return b.header }

func (b *blockingWriter) WriteHeader(int) {}

func (b *blockingWriter) Write(p []byte) (int, error) {
	b.once.Do(func() { close(b.started) })
	<-b.release
	return len(p), nil
}

func TestWriteBackupEntryOpenError(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	err := writeBackupEntry(zw, backupEntry{
		absPath: filepath.Join(t.TempDir(), "missing.txt"),
		relPath: "missing.txt",
	})
	if err == nil {
		t.Fatal("writeBackupEntry missing file expected error")
	}
	if closeErr := zw.Close(); closeErr != nil {
		t.Fatalf("zip close error: %v", closeErr)
	}
}

func TestBackup(t *testing.T) {
	s, uploads, static, cache := setupServerTest(t)
	process := s.Handler()

	rec := httptest.NewRecorder()
	process.ServeHTTP(rec, authorizedRequest(http.MethodGet, "/backup"))
	if rec.Code != http.StatusOK {
		t.Fatalf("backup status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/zip" {
		t.Errorf("backup Content-Type = %q", ct)
	}
	disposition := rec.Header().Get("Content-Disposition")
	if !strings.HasPrefix(disposition, `attachment; filename="owo-backup-`) || !strings.HasSuffix(disposition, `.zip"`) {
		t.Errorf("backup Content-Disposition = %q", disposition)
	}

	data := rec.Body.Bytes()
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
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(content)
	}
	if files["plain.txt"] != "plain" {
		t.Errorf("backup plain.txt = %q, want plain", files["plain.txt"])
	}
	if files["page/child.txt"] != "child" {
		t.Errorf("backup page/child.txt = %q, want child", files["page/child.txt"])
	}

	t.Run("dangling symlink skipped", func(t *testing.T) {
		link := filepath.Join(uploads, "dangling")
		if err := os.Symlink(filepath.Join(uploads, "missing-target"), link); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(link)

		rec := httptest.NewRecorder()
		process.ServeHTTP(rec, authorizedRequest(http.MethodGet, "/backup"))
		if rec.Code != http.StatusOK {
			t.Errorf("backup with dangling symlink status = %d", rec.Code)
		}
	})

	t.Run("walk error", func(t *testing.T) {
		missing := newTestServer(t, filepath.Join(t.TempDir(), "missing"), static, cache, "")
		rec := httptest.NewRecorder()
		missing.Handler().ServeHTTP(rec, authorizedRequest(http.MethodGet, "/backup"))
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("backup with missing uploads status = %d, want 500", rec.Code)
		}
		if missing.backupActive.Load() {
			t.Error("backup flag not released after walk error")
		}
	})

	t.Run("rel error", func(t *testing.T) {
		oldRel := filepathRel
		filepathRel = func(base, target string) (string, error) {
			return "", errors.New("rel failed")
		}
		defer func() { filepathRel = oldRel }()

		rec := httptest.NewRecorder()
		s.handleBackup(rec, httptest.NewRequest(http.MethodGet, "/backup", nil))
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("backup with rel error status = %d, want 500", rec.Code)
		}
	})

	t.Run("zip create error", func(t *testing.T) {
		many := filepath.Join(uploads, "many")
		for i := 0; i < 300; i++ {
			writeTestFile(t, filepath.Join(many, fmt.Sprintf("%03d.txt", i)), "x")
		}
		req := httptest.NewRequest(http.MethodGet, "/backup", nil)
		s.handleBackup(failWriter{header: http.Header{}}, req)
		if s.backupActive.Load() {
			t.Error("backup flag not released after write error")
		}
	})

	t.Run("size limit", func(t *testing.T) {
		limited, _, _, _ := setupServerTest(t)
		limited.backupMaxBytes = 1
		rec := httptest.NewRecorder()
		limited.Handler().ServeHTTP(rec, authorizedRequest(http.MethodGet, "/backup"))
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("backup over size limit status = %d, want 413", rec.Code)
		}
		if limited.backupActive.Load() {
			t.Error("backup flag not released after size limit")
		}
	})

	t.Run("file count limit", func(t *testing.T) {
		limited, _, _, _ := setupServerTest(t)
		limited.backupMaxFiles = 1
		rec := httptest.NewRecorder()
		limited.Handler().ServeHTTP(rec, authorizedRequest(http.MethodGet, "/backup"))
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("backup over file limit status = %d, want 413", rec.Code)
		}
	})

	t.Run("parallel request", func(t *testing.T) {
		parallel, _, _, _ := setupServerTest(t)
		bw := newBlockingWriter()
		done := make(chan struct{})
		go func() {
			defer close(done)
			parallel.handleBackup(bw, httptest.NewRequest(http.MethodGet, "/backup", nil))
		}()
		<-bw.started

		rec := httptest.NewRecorder()
		parallel.Handler().ServeHTTP(rec, authorizedRequest(http.MethodGet, "/backup"))
		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("parallel backup status = %d, want 429", rec.Code)
		}

		close(bw.release)
		<-done
		if parallel.backupActive.Load() {
			t.Error("backup flag not released after first request finished")
		}

		rec = httptest.NewRecorder()
		parallel.Handler().ServeHTTP(rec, authorizedRequest(http.MethodGet, "/backup"))
		if rec.Code != http.StatusOK {
			t.Errorf("backup after parallel request status = %d, want 200", rec.Code)
		}
	})

	t.Run("panic releases flag", func(t *testing.T) {
		panicking, _, _, _ := setupServerTest(t)
		oldRel := filepathRel
		filepathRel = func(string, string) (string, error) {
			panic("boom")
		}
		defer func() { filepathRel = oldRel }()

		func() {
			defer func() {
				if recovered := recover(); recovered == nil {
					t.Error("expected panic from filepathRel")
				}
			}()
			panicking.handleBackup(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/backup", nil))
		}()
		if panicking.backupActive.Load() {
			t.Error("backup flag not released after panic")
		}
	})

	t.Run("write deadline extended", func(t *testing.T) {
		rec := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
		before := time.Now()
		s.handleBackup(rec, httptest.NewRequest(http.MethodGet, "/backup", nil))
		after := time.Now()
		if rec.Code != http.StatusOK {
			t.Fatalf("backup status = %d, want 200", rec.Code)
		}
		wantMin := before.Add(backupWriteTimeout - time.Second)
		wantMax := after.Add(backupWriteTimeout + time.Second)
		if rec.deadline.Before(wantMin) || rec.deadline.After(wantMax) {
			t.Errorf("write deadline = %v, want around %v", rec.deadline, before.Add(backupWriteTimeout))
		}
	})

	t.Run("write deadline error ignored", func(t *testing.T) {
		rec := &deadlineRecorder{
			ResponseRecorder: httptest.NewRecorder(),
			err:              errors.New("deadline failed"),
		}
		s.handleBackup(rec, httptest.NewRequest(http.MethodGet, "/backup", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("backup status with deadline error = %d, want 200", rec.Code)
		}
	})
}

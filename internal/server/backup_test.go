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
	"testing"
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

func TestBackup(t *testing.T) {
	s, uploads, static, cache := setupServerTest(t)
	process := s.Handler()

	rec := httptest.NewRecorder()
	process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/backup", nil))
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

	t.Run("open error", func(t *testing.T) {
		link := filepath.Join(uploads, "dangling")
		if err := os.Symlink(filepath.Join(uploads, "missing-target"), link); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(link)

		rec := httptest.NewRecorder()
		process.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/backup", nil))
		if rec.Code != http.StatusOK {
			t.Errorf("backup with dangling symlink status = %d", rec.Code)
		}
	})

	t.Run("walk error", func(t *testing.T) {
		missing := newTestServer(t, filepath.Join(t.TempDir(), "missing"), static, cache, "")
		rec := httptest.NewRecorder()
		missing.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/backup", nil))
		if rec.Code != http.StatusOK {
			t.Errorf("backup with missing uploads status = %d", rec.Code)
		}
	})

	t.Run("rel error", func(t *testing.T) {
		oldRel := filepathRel
		filepathRel = func(base, target string) (string, error) {
			return "", errors.New("rel failed")
		}
		defer func() { filepathRel = oldRel }()

		req := httptest.NewRequest(http.MethodGet, "/backup", nil)
		s.handleBackup(httptest.NewRecorder(), req)
	})

	t.Run("zip create error", func(t *testing.T) {
		many := filepath.Join(uploads, "many")
		for i := 0; i < 300; i++ {
			writeTestFile(t, filepath.Join(many, fmt.Sprintf("%03d.txt", i)), "x")
		}
		req := httptest.NewRequest(http.MethodGet, "/backup", nil)
		s.handleBackup(failWriter{header: http.Header{}}, req)
	})
}

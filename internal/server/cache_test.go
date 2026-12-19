package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCacheClear(t *testing.T) {
	s, uploads, static, cacheDir := setupServerTest(t)
	process := s.Handler()
	writeTestFile(t, filepath.Join(cacheDir, "10x10", "photo.png"), "cached")

	rec := httptest.NewRecorder()
	process.ServeHTTP(rec, authorizedRequest(http.MethodPost, "/cache/clear"))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("cache clear status = %d, want 204", rec.Code)
	}
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		t.Fatalf("cache dir missing after clear: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("cache dir is not empty after clear: %v", entries)
	}

	t.Run("error", func(t *testing.T) {
		blocker := filepath.Join(t.TempDir(), "blocker")
		writeTestFile(t, blocker, "x")
		blocked := newTestServer(t, uploads, static, filepath.Join(blocker, "cache"), "")

		rec := httptest.NewRecorder()
		blocked.Handler().ServeHTTP(rec, authorizedRequest(http.MethodPost, "/cache/clear"))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("cache clear error status = %d, want 500, body = %s", rec.Code, rec.Body.String())
		}
	})
}

package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/content"
)

func TestUploadsConfigPageBehavior(t *testing.T) {
	s, uploads, _, _ := setupServerTest(t)
	writeTestFile(t, filepath.Join(uploads, ".hidden.txt"), "hidden")

	var logs bytes.Buffer
	s.logger = slog.New(slog.NewTextHandler(&logs, nil))
	handler := s.Handler()

	get := func() *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET / status = %d, body = %s", rec.Code, rec.Body.String())
		}
		return rec
	}

	// Without config hidden resources are rendered as before.
	body := get().Body.String()
	if !strings.Contains(body, "card-.hidden.txt") || !strings.Contains(body, `id="grid-hidden"`) {
		t.Fatalf("root page without config missing hidden resources:\n%s", body)
	}
	if logs.Len() != 0 {
		t.Fatalf("logs without config = %q, want empty", logs.String())
	}

	// hide-items: true hides hidden resources and the config file itself is not listed.
	writeTestFile(t, filepath.Join(uploads, content.ConfigFileJSON), `{"hide-items": true}`)
	body = get().Body.String()
	if strings.Contains(body, "card-.hidden.txt") || strings.Contains(body, `id="grid-hidden"`) {
		t.Fatalf("root page with hide-items true still shows hidden resources:\n%s", body)
	}
	if strings.Contains(body, "card-config.json") {
		t.Fatalf("root page lists config.json as a card:\n%s", body)
	}
	if !strings.Contains(body, "card-plain.txt") {
		t.Fatalf("root page with hide-items true missing regular card:\n%s", body)
	}
	if logs.Len() != 0 {
		t.Fatalf("logs with valid config = %q, want empty", logs.String())
	}

	// Invalid config falls back to defaults and logs a warning.
	writeTestFile(t, filepath.Join(uploads, content.ConfigFileJSON), `{"hide-items": "yes"}`)
	body = get().Body.String()
	if !strings.Contains(body, "card-.hidden.txt") {
		t.Fatalf("root page with invalid config missing hidden resources:\n%s", body)
	}
	logged := logs.String()
	if !strings.Contains(logged, "invalid uploads config") || !strings.Contains(logged, "parse config.json") {
		t.Fatalf("logs with invalid config = %q, want warning", logged)
	}

	// Changes apply on the next request without restarting.
	logs.Reset()
	writeTestFile(t, filepath.Join(uploads, content.ConfigFileJSON), `{"hide-items": false}`)
	body = get().Body.String()
	if !strings.Contains(body, "card-.hidden.txt") {
		t.Fatalf("root page after config false missing hidden resources:\n%s", body)
	}

	// YAML config is read from the same root.
	if err := os.Remove(filepath.Join(uploads, content.ConfigFileJSON)); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(uploads, content.ConfigFileYAML), "hide-items: true\n")
	body = get().Body.String()
	if strings.Contains(body, "card-.hidden.txt") {
		t.Fatalf("root page with yaml config still shows hidden resources:\n%s", body)
	}
}

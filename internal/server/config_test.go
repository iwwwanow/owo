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

func TestHeaderFooterExtensionsPageBehavior(t *testing.T) {
	s, uploads, _, _ := setupServerTest(t)

	pageDir := filepath.Join(uploads, "extended")
	writeTestFile(t, filepath.Join(pageDir, "photo.txt"), "photo")
	writeTestFile(t, filepath.Join(pageDir, content.MetaDirName, content.StaticHeaderMdName), "Header **markdown**\n")
	writeTestFile(t, filepath.Join(pageDir, content.MetaDirName, content.StaticHeaderHtmlName), `<span id="header-html">header html</span>`)
	writeTestFile(t, filepath.Join(pageDir, content.MetaDirName, content.StaticFooterMdName), "Footer _markdown_\n")
	writeTestFile(t, filepath.Join(pageDir, content.MetaDirName, content.StaticFooterHtmlName), `<span id="footer-html">footer html</span>`)

	var logs bytes.Buffer
	s.logger = slog.New(slog.NewTextHandler(&logs, nil))
	handler := s.Handler()

	get := func(target string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, body = %s", target, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	// Files are ignored without flags.
	body := get("/extended")
	for _, unwanted := range []string{"Header <strong>markdown</strong>", "header-html", "Footer <em>markdown</em>", "footer-html"} {
		if strings.Contains(body, unwanted) {
			t.Fatalf("page without flags contains %q:\n%s", unwanted, body)
		}
	}

	// Flags enable extensions inside header/footer, markdown before raw HTML.
	writeTestFile(t, filepath.Join(uploads, content.ConfigFileJSON), `{"header": {"extend-content": true}, "footer": {"extend-content": true}}`)
	body = get("/extended")
	headerStart := strings.Index(body, `<header class="grid header">`)
	headerEnd := strings.Index(body, `</header>`)
	if headerStart < 0 || headerEnd < 0 {
		t.Fatalf("extended page missing header:\n%s", body)
	}
	header := body[headerStart:headerEnd]
	titleIndex := strings.Index(header, `<h5>example.com</h5>`)
	mdIndex := strings.Index(header, "Header <strong>markdown</strong>")
	htmlIndex := strings.Index(header, `<span id="header-html">header html</span>`)
	if titleIndex < 0 || mdIndex < 0 || htmlIndex < 0 || !(titleIndex < mdIndex && mdIndex < htmlIndex) {
		t.Fatalf("header extension order/content wrong:\n%s", header)
	}
	footerStart := strings.Index(body, `<footer class="grid footer">`)
	footerEnd := strings.Index(body, `</footer>`)
	if footerStart < 0 || footerEnd < 0 {
		t.Fatalf("extended page missing footer:\n%s", body)
	}
	footer := body[footerStart:footerEnd]
	dividerIndex := strings.Index(footer, `<legend>`)
	footerMdIndex := strings.Index(footer, "Footer <em>markdown</em>")
	footerHTMLIndex := strings.Index(footer, `<span id="footer-html">footer html</span>`)
	buildIndex := strings.Index(footer, "owo builded")
	if dividerIndex < 0 || footerMdIndex < 0 || footerHTMLIndex < 0 || buildIndex < 0 ||
		!(dividerIndex < footerMdIndex && footerMdIndex < footerHTMLIndex && footerHTMLIndex < buildIndex) {
		t.Fatalf("footer extension order/content wrong:\n%s", footer)
	}
	if logs.Len() != 0 {
		t.Fatalf("logs with valid config = %q, want empty", logs.String())
	}

	// Only header flag enabled keeps footer without extension.
	writeTestFile(t, filepath.Join(uploads, content.ConfigFileJSON), `{"header": {"extend-content": true}}`)
	body = get("/extended")
	if !strings.Contains(body, "Header <strong>markdown</strong>") {
		t.Fatalf("header extension missing when header flag set:\n%s", body)
	}
	if strings.Contains(body, "Footer <em>markdown</em>") || strings.Contains(body, "footer-html") {
		t.Fatalf("footer extension shown without footer flag:\n%s", body)
	}

	// YAML flags also work and changes apply without restart.
	if err := os.Remove(filepath.Join(uploads, content.ConfigFileJSON)); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(uploads, content.ConfigFileYAML), "footer:\n  extend-content: true\n")
	body = get("/extended")
	if strings.Contains(body, "Header <strong>markdown</strong>") {
		t.Fatalf("header extension shown without header flag:\n%s", body)
	}
	if !strings.Contains(body, "Footer <em>markdown</em>") || !strings.Contains(body, `<span id="footer-html">footer html</span>`) {
		t.Fatalf("footer extension missing with yaml flag:\n%s", body)
	}

	// Error pages keep the default layout without page extensions.
	if err := os.Remove(filepath.Join(uploads, content.ConfigFileYAML)); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(uploads, content.ConfigFileJSON), `{"header": {"extend-content": true}, "footer": {"extend-content": true}}`)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing-page", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /missing-page status = %d, want 404", rec.Code)
	}
	errorBody := rec.Body.String()
	for _, unwanted := range []string{"Header <strong>markdown</strong>", "header-html", "Footer <em>markdown</em>", "footer-html"} {
		if strings.Contains(errorBody, unwanted) {
			t.Fatalf("error page contains extension %q:\n%s", unwanted, errorBody)
		}
	}

	// Unreadable extension paths do not break the page.
	brokenDir := filepath.Join(uploads, "broken-ext")
	writeTestFile(t, filepath.Join(brokenDir, "note.txt"), "note")
	if err := os.MkdirAll(filepath.Join(brokenDir, content.MetaDirName, content.StaticHeaderMdName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(brokenDir, content.MetaDirName, content.StaticFooterHtmlName), 0o755); err != nil {
		t.Fatal(err)
	}
	body = get("/broken-ext")
	if !strings.Contains(body, `<header class="grid header">`) || !strings.Contains(body, `owo builded`) {
		t.Fatalf("page with unreadable extension files broken:\n%s", body)
	}
	if strings.Contains(body, "Header <strong>markdown</strong>") {
		t.Fatalf("page with unreadable extension rendered unexpected content:\n%s", body)
	}
}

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

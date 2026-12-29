package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ext "github.com/iwwwanow/owo/internal/packages/extensions"
)

func copyExampleModule(t *testing.T, uploads, name string) {
	t.Helper()
	src := filepath.Join("..", "..", "..", "examples", "server-modules", name)
	for _, file := range []string{"config.yaml", "index.lua"} {
		data, err := os.ReadFile(filepath.Join(src, file))
		if err != nil {
			t.Fatalf("read example %s/%s: %v", name, file, err)
		}
		writeTestFile(t, filepath.Join(uploads, ".sources", name, file), string(data))
	}
}

func TestServerModulesWithoutAdminIntegration(t *testing.T) {
	stack := newTestStack(t, stackOptions{skipPopulate: true})
	handler := stack.server.Handler()

	// Existing target content must survive installation into .meta.
	writeTestFile(t, filepath.Join(stack.uploads, "graffiti-wall", "gallery.txt"), "keep me")
	for _, name := range []string{"graffiti-wall", "flowers-comments"} {
		copyExampleModule(t, stack.uploads, name)
		status, err := stack.client.InstallExtension(t.Context(), ext.InstallRequest{
			Path: name, SourceKind: "local", Location: ".sources/" + name, Pin: "v1",
		})
		if err != nil {
			t.Fatalf("install %s: %v", name, err)
		}
		if status.Path != name || status.Type != ext.TypeServer || status.Error != "" {
			t.Fatalf("install %s status = %+v", name, status)
		}
	}
	if data, err := os.ReadFile(filepath.Join(stack.uploads, "graffiti-wall", "gallery.txt")); err != nil || string(data) != "keep me" {
		t.Fatalf("existing target content changed: %q %v", data, err)
	}
	if err := stack.modules.Reload(); err != nil {
		t.Fatalf("reload modules: %v", err)
	}
	for _, name := range []string{"graffiti-wall", "flowers-comments"} {
		if msg := stack.modules.ModuleError(name); msg != "" {
			t.Fatalf("module %s error: %s", name, msg)
		}
	}

	do := func(method, target, body string) *httptest.ResponseRecorder {
		var req *http.Request
		if body == "" {
			req = httptest.NewRequest(method, target, nil)
		} else {
			req = httptest.NewRequest(method, target, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// No admin token is required for public module routes.
	rec := do(http.MethodPost, "/graffiti-wall/notes", `{"text":"hello"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("create note: %d %s", rec.Code, rec.Body.String())
	}
	var note map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &note); err != nil || note["id"] == "" || note["created_at"] == "" {
		t.Fatalf("note = %s err=%v", rec.Body.String(), err)
	}
	id, _ := note["id"].(string)
	if rec := do(http.MethodGet, "/graffiti-wall/notes", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), id) {
		t.Fatalf("list notes: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodGet, "/graffiti-wall/notes/"+id, ""); rec.Code != http.StatusOK {
		t.Fatalf("get note: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodPut, "/graffiti-wall/notes/"+id, `{"text":"changed"}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "changed") {
		t.Fatalf("update note: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodPost, "/graffiti-wall/notes", `{"text":""}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid note: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodPost, "/flowers-comments/comments", `{"text":"beautiful"}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "beautiful") {
		t.Fatalf("create comment: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodGet, "/flowers-comments/comments", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "beautiful") {
		t.Fatalf("list comments: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodDelete, "/graffiti-wall/notes/"+id, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"deleted":true`) {
		t.Fatalf("delete note: %d %s", rec.Code, rec.Body.String())
	}

	// .meta assets are served, .env is hidden everywhere.
	if rec := do(http.MethodGet, "/graffiti-wall/.meta/config.yaml?static", ""); rec.Code != http.StatusOK {
		t.Fatalf("config.yaml static: %d %s", rec.Code, rec.Body.String())
	}
	writeTestFile(t, filepath.Join(stack.uploads, "graffiti-wall", ".env"), "SECRET=1")
	if rec := do(http.MethodGet, "/graffiti-wall/.env?static", ""); rec.Code != http.StatusNotFound {
		t.Fatalf(".env static: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodGet, "/graffiti-wall?api", ""); strings.Contains(rec.Body.String(), ".env") {
		t.Fatalf("api lists .env: %s", rec.Body.String())
	}
	if rec := do(http.MethodGet, "/graffiti-wall/.env", ""); rec.Code != http.StatusNotFound {
		t.Fatalf(".env page: %d", rec.Code)
	}

	// OpenAPI merges active module operations.
	rec = do(http.MethodGet, "/openapi.json", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"/graffiti-wall/notes"`) || !strings.Contains(rec.Body.String(), `"/flowers-comments/comments"`) {
		t.Fatalf("openapi: %d %.300s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(stack.layouts.Logs, "graffiti-wall", "module.jsonl")); err != nil {
		t.Fatalf("module log missing: %v", err)
	}

	// Disabling the module removes its actions after reload.
	enabled := false
	if _, err := stack.client.SetExtensionConfig(t.Context(), "graffiti-wall", ext.ConfigPatch{Enabled: &enabled}); err != nil {
		t.Fatalf("disable module: %v", err)
	}
	if err := stack.modules.Reload(); err != nil {
		t.Fatalf("reload after disable: %v", err)
	}
	if rec := do(http.MethodGet, "/graffiti-wall/notes", ""); rec.Code == http.StatusOK && strings.Contains(rec.Body.String(), `"id"`) {
		t.Fatalf("disabled module still served: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(http.MethodGet, "/openapi.json", "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"/graffiti-wall/notes"`) || !strings.Contains(rec.Body.String(), `"/flowers-comments/comments"`) {
		t.Fatalf("openapi after disable: %d", rec.Code)
	}
}

package modules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExampleServerModules(t *testing.T) {
	p := testPaths(t)
	for _, name := range []string{"graffiti-wall", "flowers-comments"} {
		dir := filepath.Join("..", "..", "..", "..", "examples", "server-modules", name)
		cfg, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
		if err != nil {
			t.Fatalf("read %s config: %v", name, err)
		}
		luaSrc, err := os.ReadFile(filepath.Join(dir, "index.lua"))
		if err != nil {
			t.Fatalf("read %s index.lua: %v", name, err)
		}
		writeModule(t, p, name, string(cfg), string(luaSrc))
	}
	r := newTestRuntime(t, p, nil)
	if err := r.Reload(); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	defer r.Close()
	for _, name := range []string{"graffiti-wall", "flowers-comments"} {
		if err := r.ModuleError(name); err != "" {
			t.Fatalf("%s load error: %s", name, err)
		}
	}

	// Graffiti wall CRUD.
	created := invoke(t, r, "POST", "/graffiti-wall/notes", nil, `{"text":"hello wall"}`)
	if created.Status != 200 {
		t.Fatalf("create note: %d %s", created.Status, created.Body)
	}
	note := decodeBody(t, created)
	id, _ := note["id"].(string)
	if id == "" || note["text"] != "hello wall" || note["created_at"] == "" {
		t.Fatalf("note = %#v", note)
	}
	if resp := invoke(t, r, "GET", "/graffiti-wall/notes", nil, ""); resp.Status != 200 || !strings.Contains(string(resp.Body), id) {
		t.Fatalf("list notes: %d %s", resp.Status, resp.Body)
	}
	if resp := invoke(t, r, "GET", "/graffiti-wall/notes/"+id, nil, ""); resp.Status != 200 || decodeBody(t, resp)["text"] != "hello wall" {
		t.Fatalf("get note: %d %s", resp.Status, resp.Body)
	}
	updated := invoke(t, r, "PUT", "/graffiti-wall/notes/"+id, nil, `{"text":"updated wall"}`)
	if updated.Status != 200 || decodeBody(t, updated)["text"] != "updated wall" {
		t.Fatalf("update note: %d %s", updated.Status, updated.Body)
	}
	if resp := invoke(t, r, "PUT", "/graffiti-wall/notes/"+id, nil, `{"text":"`+strings.Repeat("a", 250)+`"}`); resp.Status != 400 {
		t.Fatalf("note max length: %d %s", resp.Status, resp.Body)
	}
	if resp := invoke(t, r, "DELETE", "/graffiti-wall/notes/"+id, nil, ""); resp.Status != 200 || decodeBody(t, resp)["deleted"] != true {
		t.Fatalf("delete note: %d %s", resp.Status, resp.Body)
	}
	if resp := invoke(t, r, "GET", "/graffiti-wall/notes/"+id, nil, ""); resp.Status != 404 {
		t.Fatalf("missing note: %d %s", resp.Status, resp.Body)
	}

	// Flowers comments.
	createdComment := invoke(t, r, "POST", "/flowers-comments/comments", nil, `{"text":"beautiful"}`)
	if createdComment.Status != 200 {
		t.Fatalf("create comment: %d %s", createdComment.Status, createdComment.Body)
	}
	comment := decodeBody(t, createdComment)
	if comment["id"] == "" || comment["text"] != "beautiful" || comment["created_at"] == "" {
		t.Fatalf("comment = %#v", comment)
	}
	listResp := invoke(t, r, "GET", "/flowers-comments/comments", nil, "")
	if listResp.Status != 200 {
		t.Fatalf("list comments: %d %s", listResp.Status, listResp.Body)
	}
	var comments []map[string]any
	if err := json.Unmarshal(listResp.Body, &comments); err != nil || len(comments) != 1 {
		t.Fatalf("comments = %s err=%v", listResp.Body, err)
	}
	if resp := invoke(t, r, "POST", "/flowers-comments/comments", nil, `{"text":"`+strings.Repeat("b", 501)+`"}`); resp.Status != 400 {
		t.Fatalf("comment max length: %d %s", resp.Status, resp.Body)
	}
	// Module log files are written per scope.
	for _, name := range []string{"graffiti-wall", "flowers-comments"} {
		if _, err := os.Stat(filepath.Join(p.Logs, name, "module.jsonl")); err != nil {
			t.Fatalf("%s log missing: %v", name, err)
		}
	}
}

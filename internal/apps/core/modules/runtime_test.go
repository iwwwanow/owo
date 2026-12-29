package modules

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	lua "github.com/yuin/gopher-lua"

	"github.com/iwwwanow/owo/internal/packages/keystore"
	"github.com/iwwwanow/owo/internal/packages/layout"
	"github.com/iwwwanow/owo/internal/packages/secretbox"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func testPaths(t *testing.T) layout.Paths {
	t.Helper()
	root := t.TempDir()
	p := layout.Paths{
		Root:       root,
		Uploads:    filepath.Join(root, "uploads"),
		Data:       filepath.Join(root, "data"),
		Keys:       filepath.Join(root, "keys"),
		Extensions: filepath.Join(root, "extensions"),
		Logs:       filepath.Join(root, "logs"),
		Cache:      filepath.Join(root, "cache"),
		Private:    filepath.Join(root, "private"),
	}
	for _, dir := range []string{p.Uploads, p.Data, p.Keys, p.Logs, p.Private} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func writeModule(t *testing.T, p layout.Paths, scope, cfg, luaSrc string) {
	t.Helper()
	dir := filepath.Join(p.Uploads, filepath.FromSlash(scope), ".meta")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if luaSrc != "" {
		if err := os.WriteFile(filepath.Join(dir, "index.lua"), []byte(luaSrc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func baseConfig(extra string) string {
	return "name: demo\ntype: server\nversion: \"1.0.0\"\napiVersion: 1\n" + extra
}

func newTestRuntime(t *testing.T, p layout.Paths, mutate func(*Options)) *Runtime {
	t.Helper()
	opts := Options{Paths: p, Logger: discardLogger()}
	if mutate != nil {
		mutate(&opts)
	}
	return New(opts)
}

func invoke(t *testing.T, r *Runtime, method, path string, query url.Values, body string) RouteResponse {
	t.Helper()
	var bytes []byte
	if body != "" {
		bytes = []byte(body)
	}
	resp, err := r.Invoke(context.Background(), method, path, query, bytes)
	if err != nil {
		t.Fatalf("Invoke(%s %s): %v", method, path, err)
	}
	return resp
}

func decodeBody(t *testing.T, resp RouteResponse) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(resp.Body, &out); err != nil {
		t.Fatalf("decode body %q: %v", string(resp.Body), err)
	}
	return out
}

const notesLua = `-- OWO
local notes = owo.db.table("notes")
owo.route{
  method = "GET", path = "/", summary = "Root",
  responses = { default = { description = "", schema = { type = "object", required = { "root" } } } },
  handler = function(req) return { root = true } end,
}
owo.route{
  method = "POST", path = "/notes", summary = "Create note", description = "Creates one", tags = { "notes" },
  body = {
    type = "object",
    properties = { text = { type = "string", minLength = 1 } },
    required = { "text" }, additionalProperties = false,
  },
  responses = {
    [200] = { description = "Created", schema = {
      type = "object",
      properties = { id = { type = "string" }, text = { type = "string" } },
      required = { "id", "text" },
    }},
  },
  handler = function(req) return notes.insert({ text = req.body.text }) end,
}
owo.route{
  method = "GET", path = "/notes", summary = "List notes",
  responses = { [200] = { description = "List", schema = { type = "array" } } },
  handler = function(req) return notes.list() end,
}
owo.route{
  method = "GET", path = "/notes/{id}", summary = "Get note",
  params = { id = { type = "string", required = true } },
  responses = { [200] = { description = "Note" }, [404] = { description = "Not found" } },
  handler = function(req)
    local row = notes.get(req.params.id)
    if not row then return owo.error(404, "not found") end
    return row
  end,
}
owo.route{
  method = "PATCH", path = "/notes/{id}", summary = "Update note",
  params = { id = { type = "string", required = true } },
  body = { type = "object", properties = { text = { type = "string" } } },
  handler = function(req)
    local row = notes.update(req.params.id, req.body)
    if not row then return owo.error(404, "not found") end
    return row
  end,
}
owo.route{
  method = "DELETE", path = "/notes/{id}",
  params = { id = { type = "string", required = true } },
  handler = function(req) return { deleted = notes.delete(req.params.id) } end,
}
owo.route{
  method = "GET", path = "/config", summary = "Config",
  handler = function(req)
    return { greeting = owo.config.get("greeting"), limit = owo.config.get("limit"), missing = owo.config.get("nope") }
  end,
}
owo.route{
  method = "GET", path = "/search", summary = "Search",
  params = {
    q = { type = "string", required = true, minLength = 2 },
    n = { type = "integer" },
    flag = { type = "boolean" },
    ratio = { type = "number" },
  },
  handler = function(req)
    return { q = req.params.q, n = req.params.n, flag = req.params.flag, ratio = req.params.ratio, raw = req.query.q }
  end,
}
owo.route{
  method = "GET", path = "/default-bad", responses = { default = { schema = { type = "object", required = { "ok" } } } },
  handler = function(req) return {} end,
}
`

func TestRuntimeCRUDRoutesConfigAndOpenAPI(t *testing.T) {
	p := testPaths(t)
	cfg := baseConfig(`permissions:
  - db.read
  - db.write
params:
  greeting:
    type: string
    default: "hello"
  limit:
    type: integer
    default: 5
`)
	writeModule(t, p, "notes", cfg, notesLua)
	r := newTestRuntime(t, p, nil)
	if err := r.Reload(); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if err := r.ModuleError("notes"); err != "" {
		t.Fatalf("unexpected module error: %s", err)
	}
	root := invoke(t, r, "GET", "/notes", nil, "")
	if root.Status != 200 || !root.Matched {
		t.Fatalf("root status=%d matched=%v body=%s", root.Status, root.Matched, root.Body)
	}
	if decodeBody(t, root)["root"] != true {
		t.Fatalf("root body: %s", root.Body)
	}
	badDefault := invoke(t, r, "GET", "/notes/default-bad", nil, "")
	if badDefault.Status != 500 {
		t.Fatalf("default response validation status = %d", badDefault.Status)
	}
	cfgResp := decodeBody(t, invoke(t, r, "GET", "/notes/config", nil, ""))
	if cfgResp["greeting"] != "hello" || cfgResp["limit"] != float64(5) || cfgResp["missing"] != nil {
		t.Fatalf("config response: %#v", cfgResp)
	}

	created := invoke(t, r, "POST", "/notes/notes", nil, `{"text":"first"}`)
	if created.Status != 200 {
		t.Fatalf("create status=%d body=%s", created.Status, created.Body)
	}
	rec := decodeBody(t, created)
	id, _ := rec["id"].(string)
	if id == "" || rec["text"] != "first" {
		t.Fatalf("created record: %#v", rec)
	}
	list := invoke(t, r, "GET", "/notes/notes", nil, "")
	var arr []any
	if err := json.Unmarshal(list.Body, &arr); err != nil || len(arr) != 1 {
		t.Fatalf("list body=%s err=%v", list.Body, err)
	}
	got := invoke(t, r, "GET", "/notes/notes/"+id, nil, "")
	if got.Status != 200 || decodeBody(t, got)["text"] != "first" {
		t.Fatalf("get status=%d body=%s", got.Status, got.Body)
	}
	patched := invoke(t, r, "PATCH", "/notes/notes/"+id, nil, `{"text":"second"}`)
	if patched.Status != 200 || decodeBody(t, patched)["text"] != "second" {
		t.Fatalf("patch status=%d body=%s", patched.Status, patched.Body)
	}
	missing := invoke(t, r, "GET", "/notes/notes/nope", nil, "")
	if missing.Status != 404 || decodeBody(t, missing)["error"] != "not found" {
		t.Fatalf("missing status=%d body=%s", missing.Status, missing.Body)
	}
	missingPatch := invoke(t, r, "PATCH", "/notes/notes/nope", nil, `{"text":"x"}`)
	if missingPatch.Status != 404 {
		t.Fatalf("missing patch status=%d", missingPatch.Status)
	}
	deleted := invoke(t, r, "DELETE", "/notes/notes/"+id, nil, "")
	if deleted.Status != 200 || decodeBody(t, deleted)["deleted"] != true {
		t.Fatalf("delete status=%d body=%s", deleted.Status, deleted.Body)
	}
	deletedAgain := invoke(t, r, "DELETE", "/notes/notes/"+id, nil, "")
	if deletedAgain.Status != 200 || decodeBody(t, deletedAgain)["deleted"] != false {
		t.Fatalf("delete again body=%s", deletedAgain.Body)
	}
	if _, err := os.Stat(filepath.Join(p.Data, "notes", "module.db")); err != nil {
		t.Fatalf("module db missing: %v", err)
	}

	badJSON := invoke(t, r, "POST", "/notes/notes", nil, `{`)
	if badJSON.Status != 400 {
		t.Fatalf("bad json status=%d", badJSON.Status)
	}
	badSchema := invoke(t, r, "POST", "/notes/notes", nil, `{"text":"x","extra":1}`)
	if badSchema.Status != 400 {
		t.Fatalf("bad schema status=%d", badSchema.Status)
	}
	methodNotAllowed := invoke(t, r, "PUT", "/notes/notes", nil, "")
	if methodNotAllowed.Status != 405 || methodNotAllowed.Headers.Get("Allow") != "GET, POST" {
		t.Fatalf("405 status=%d allow=%q", methodNotAllowed.Status, methodNotAllowed.Headers.Get("Allow"))
	}
	unmatched := invoke(t, r, "GET", "/unknown/path", nil, "")
	if unmatched.Matched {
		t.Fatalf("unexpected match: %#v", unmatched)
	}
	for _, badPath := range []string{"", "noslash", "/a/../b", "/a//b", "/a/", "/a?x", "/a\\b", "/a\x00b", "/a\x01b"} {
		if _, err := r.Invoke(context.Background(), "GET", badPath, nil, nil); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("path %q err=%v", badPath, err)
		}
	}

	search := invoke(t, r, "GET", "/notes/search", url.Values{
		"q": {"ab"}, "n": {"3"}, "flag": {"true"}, "ratio": {"1.5"},
	}, "")
	if search.Status != 200 {
		t.Fatalf("search status=%d body=%s", search.Status, search.Body)
	}
	smap := decodeBody(t, search)
	if smap["q"] != "ab" || smap["n"] != float64(3) || smap["flag"] != true || smap["ratio"] != 1.5 || smap["raw"] != "ab" {
		t.Fatalf("search map: %#v", smap)
	}
	if resp := invoke(t, r, "GET", "/notes/search", nil, ""); resp.Status != 400 {
		t.Fatalf("missing required param status=%d", resp.Status)
	}
	if resp := invoke(t, r, "GET", "/notes/search", url.Values{"q": {"a"}}, ""); resp.Status != 400 {
		t.Fatalf("minLength status=%d", resp.Status)
	}
	for _, q := range []url.Values{
		{"q": {"ab"}, "n": {"x"}},
		{"q": {"ab"}, "flag": {"maybe"}},
		{"q": {"ab"}, "ratio": {"nope"}},
	} {
		if resp := invoke(t, r, "GET", "/notes/search", q, ""); resp.Status != 400 {
			t.Fatalf("invalid param %v status=%d", q, resp.Status)
		}
	}

	part := r.OpenAPIPart()
	buf, err := json.Marshal(part)
	if err != nil {
		t.Fatalf("marshal openapi: %v", err)
	}
	text := string(buf)
	for _, want := range []string{`"/notes/notes"`, `"/notes/notes/{id}"`, `"get"`, `"post"`, `"requestBody"`, `"parameters"`, `"responses"`, `"title"`} {
		if want == `"title"` {
			continue
		}
		if !strings.Contains(text, want) {
			t.Fatalf("openapi missing %s: %s", want, text)
		}
	}
	paths := part["paths"].(map[string]any)
	noteItem := paths["/notes/notes"].(map[string]any)
	if _, ok := noteItem["post"]; !ok {
		t.Fatalf("missing post operation: %#v", noteItem)
	}
	getItem := paths["/notes/notes/{id}"].(map[string]any)["get"].(map[string]any)
	if getItem["summary"] != "Get note" {
		t.Fatalf("summary: %#v", getItem)
	}
	params := getItem["parameters"].([]any)
	if len(params) != 1 {
		t.Fatalf("params: %#v", params)
	}

	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close second: %v", err)
	}
	if resp := invoke(t, r, "GET", "/notes", nil, ""); resp.Matched {
		t.Fatalf("closed runtime matched route")
	}
}

func TestDurableDatabaseQuotaCorruptionAndIds(t *testing.T) {
	p := testPaths(t)
	luaSrc := `-- OWO
local t = owo.db.table("items")
owo.route{method = "POST", path = "/items", handler = function(req) return t.insert(req.body) end}
owo.route{method = "GET", path = "/items/{id}", handler = function(req) return t.get(req.params.id) or {} end}
owo.route{method = "GET", path = "/list", handler = function(req) return t.list() end}
owo.route{method = "PATCH", path = "/items/{id}", handler = function(req) return t.update(req.params.id, req.body) or {} end}
owo.route{method = "DELETE", path = "/items/{id}", handler = function(req) return { ok = t.delete(req.params.id) } end}
owo.route{method = "POST", path = "/badid", handler = function(req) return t.insert({ id = 5 }) end}
owo.route{method = "GET", path = "/badtable", handler = function(req) return owo.db.table("Bad-Name").list() end}
owo.route{method = "POST", path = "/badrecord", handler = function(req) return t.insert("x") end}
owo.route{method = "PATCH", path = "/badpatch/{id}", handler = function(req) return t.update(req.params.id, "x") end}
`
	cfg := baseConfig("permissions:\n  - db.read\n  - db.write\n")
	writeModule(t, p, "store", cfg, luaSrc)
	r := newTestRuntime(t, p, nil)
	if err := r.Reload(); err != nil {
		t.Fatal(err)
	}
	created := invoke(t, r, "POST", "/store/items", nil, `{"id":"a","text":"one","list":[1,2],"nested":{"k":true},"empty":{}}`)
	if created.Status != 200 {
		t.Fatalf("create status=%d body=%s", created.Status, created.Body)
	}
	rec := decodeBody(t, created)
	if rec["id"] != "a" || rec["text"] != "one" {
		t.Fatalf("record: %#v", rec)
	}
	dup := invoke(t, r, "POST", "/store/items", nil, `{"id":"a","text":"two"}`)
	if dup.Status != 500 {
		t.Fatalf("duplicate id status=%d", dup.Status)
	}
	auto := invoke(t, r, "POST", "/store/items", nil, `{"text":"auto"}`)
	if auto.Status != 200 || decodeBody(t, auto)["id"] == "" {
		t.Fatalf("auto id body=%s", auto.Body)
	}
	patchID := invoke(t, r, "PATCH", "/store/items/a", nil, `{"id":"other","text":"upd"}`)
	if patchID.Status != 200 || decodeBody(t, patchID)["id"] != "a" {
		t.Fatalf("patch id body=%s", patchID.Body)
	}
	missingGet := invoke(t, r, "GET", "/store/items/nope", nil, "")
	if missingGet.Status != 200 || strings.TrimSpace(string(missingGet.Body)) != "{}" {
		t.Fatalf("missing get body=%s", missingGet.Body)
	}
	missingPatch := invoke(t, r, "PATCH", "/store/items/nope", nil, `{"x":1}`)
	if missingPatch.Status != 200 || strings.TrimSpace(string(missingPatch.Body)) != "{}" {
		t.Fatalf("missing patch body=%s", missingPatch.Body)
	}
	badID := invoke(t, r, "POST", "/store/badid", nil, "")
	if badID.Status != 500 {
		t.Fatalf("bad id status=%d", badID.Status)
	}
	for _, path := range []string{"/store/badtable", "/store/badrecord", "/store/badpatch/a"} {
		method := "GET"
		if strings.Contains(path, "badrecord") || strings.Contains(path, "badpatch") {
			method = "POST"
		}
		if path == "/store/badpatch/a" {
			method = "PATCH"
		}
		if resp := invoke(t, r, method, path, nil, ""); resp.Status != 500 {
			t.Fatalf("%s status=%d", path, resp.Status)
		}
	}
	origRand := randRead
	randRead = func([]byte) (int, error) { return 0, errors.New("no entropy") }
	if resp := invoke(t, r, "POST", "/store/items", nil, `{"text":"rand"}`); resp.Status != 500 {
		t.Fatalf("rand failure status=%d", resp.Status)
	}
	randRead = origRand

	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	opts := Options{Paths: p, Logger: discardLogger()}
	r2 := New(opts)
	if err := r2.Reload(); err != nil {
		t.Fatal(err)
	}
	list := invoke(t, r2, "GET", "/store/list", nil, "")
	var arr []any
	if err := json.Unmarshal(list.Body, &arr); err != nil || len(arr) != 2 {
		t.Fatalf("durable list=%s err=%v", list.Body, err)
	}
	_ = r2.Close()

	// Quota exceeded on write.
	pq := testPaths(t)
	writeModule(t, pq, "q", cfg, luaSrc)
	rq := newTestRuntime(t, pq, func(o *Options) {
		o.Limits = &Limits{MaxDataBytes: 1}
	})
	if err := rq.Reload(); err != nil {
		t.Fatal(err)
	}
	if resp := invoke(t, rq, "POST", "/q/items", nil, `{"text":"x"}`); resp.Status != 500 {
		t.Fatalf("quota status=%d", resp.Status)
	}
	if _, err := os.Stat(filepath.Join(pq.Logs, "q", "module.jsonl")); err != nil {
		t.Fatalf("quota log missing: %v", err)
	}
	_ = rq.Close()

	// Corrupt database file.
	pc := testPaths(t)
	writeModule(t, pc, "bad", cfg, luaSrc)
	if err := os.MkdirAll(filepath.Join(pc.Data, "bad"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pc.Data, "bad", "module.db"), []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	rc := newTestRuntime(t, pc, nil)
	if err := rc.Reload(); err != nil {
		t.Fatal(err)
	}
	if resp := invoke(t, rc, "GET", "/bad/list", nil, ""); resp.Status != 500 {
		t.Fatalf("corrupt db status=%d", resp.Status)
	}
	_ = rc.Close()

	// Unsupported and negative schema versions.
	for _, scope := range []string{"future", "negative"} {
		pv := testPaths(t)
		writeModule(t, pv, scope, cfg, luaSrc)
		dir := filepath.Join(pv.Data, scope)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		db, err := sql.Open("sqlite", filepath.Join(dir, "module.db"))
		if err != nil {
			t.Fatal(err)
		}
		version := 2
		if scope == "negative" {
			version = -1
		}
		if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
			t.Fatal(err)
		}
		_ = db.Close()
		rv := newTestRuntime(t, pv, nil)
		if err := rv.Reload(); err != nil {
			t.Fatal(err)
		}
		if resp := invoke(t, rv, "GET", "/"+scope+"/list", nil, ""); resp.Status != 500 {
			t.Fatalf("%s version status=%d", scope, resp.Status)
		}
		_ = rv.Close()
	}
}

func TestPermissionsSandboxAndLog(t *testing.T) {
	p := testPaths(t)
	// Untrusted module declaring trusted-only permissions.
	wrapCfg := baseConfig(`permissions:
  - http.request
  - secrets.read
  - events.emit
events:
  - evt.x
`)
	writeModule(t, p, "perm", wrapCfg, `-- OWO
owo.route{method = "GET", path = "/sandbox", handler = function(req)
  return {
    os = type(os), io = type(io), package = type(package), debug = type(debug),
    require = type(require), load = type(load), loadfile = type(loadfile),
    dofile = type(dofile), loadstring = type(loadstring), collectgarbage = type(collectgarbage),
    stringdump = type(string.dump), owo = type(owo),
  }
end}
owo.route{method = "GET", path = "/db", handler = function(req) return owo.db.table("t").list() end}
owo.route{method = "GET", path = "/dbwrite", handler = function(req) return owo.db.table("t").insert({}) end}
owo.route{method = "GET", path = "/log", handler = function(req) owo.log("info", "x"); return {} end}
owo.route{method = "GET", path = "/http", handler = function(req) return owo.http.request({ url = "http://example.com" }) end}
owo.route{method = "GET", path = "/env", handler = function(req) return { v = owo.env("X") } end}
owo.route{method = "GET", path = "/emit", handler = function(req) return { v = owo.events.emit("evt.x", {}) } end}
owo.route{method = "GET", path = "/on", handler = function(req) return { v = owo.events.on("evt.x", function() end) } end}
`)
	// Read-only and general module permissions with declared events.
	roCfg := baseConfig(`permissions:
  - db.read
  - db.write
  - log.write
  - events.subscribe
events:
  - evt.x
`)
	writeModule(t, p, "tools", roCfg, `-- OWO
local t = owo.db.table("t")
owo.route{method = "GET", path = "/log", handler = function(req) owo.log("info", "hello"); return { ok = true } end}
owo.route{method = "GET", path = "/onok", handler = function(req) return { ok = owo.events.on("evt.x", function() end) } end}
owo.route{method = "GET", path = "/onbad", handler = function(req) return { ok = owo.events.on("evt.bad", function() end) } end}
owo.route{method = "GET", path = "/onbadfn", handler = function(req) return { ok = owo.events.on("evt.x", 5) } end}
owo.route{method = "GET", path = "/badtable", handler = function(req) return owo.db.table("Bad-Name").list() end}
owo.route{method = "POST", path = "/insert", handler = function(req) return t.insert(req.body) end}
`)
	readerCfg := baseConfig("permissions:\n  - db.read\n")
	writeModule(t, p, "reader", readerCfg, `-- OWO
local t = owo.db.table("t")
owo.route{method = "GET", path = "/list", handler = function(req) return t.list() end}
owo.route{method = "POST", path = "/insert", handler = function(req) return t.insert({}) end}
`)
	// Unknown permission is an isolated load error.
	writeModule(t, p, "badperm", baseConfig("permissions:\n  - db.read\n  - nope\n"), `-- OWO\n`)
	// Disabled module is ignored.
	writeModule(t, p, "disabled", baseConfig("enabled: false\n"), `-- OWO
owo.route{method = "GET", path = "/x", handler = function(req) return {} end}
`)
	r := newTestRuntime(t, p, nil)
	if err := r.Reload(); err != nil {
		t.Fatal(err)
	}
	if r.ModuleError("badperm") == "" {
		t.Fatal("expected unknown permission module error")
	}
	if r.ModuleError("disabled") != "" {
		t.Fatal("disabled module should not report error")
	}
	sandbox := decodeBody(t, invoke(t, r, "GET", "/perm/sandbox", nil, ""))
	for key, val := range sandbox {
		if key == "owo" {
			if val != "table" {
				t.Fatalf("owo = %v", val)
			}
			continue
		}
		if val != "nil" {
			t.Fatalf("%s visible: %v", key, val)
		}
	}
	for _, path := range []string{"/perm/db", "/perm/dbwrite", "/perm/log", "/perm/http", "/perm/env", "/perm/emit", "/perm/on"} {
		if resp := invoke(t, r, "GET", path, nil, ""); resp.Status != 500 {
			t.Fatalf("%s status=%d body=%s", path, resp.Status, resp.Body)
		}
	}
	logResp := invoke(t, r, "GET", "/tools/log", nil, "")
	if logResp.Status != 200 {
		t.Fatalf("log status=%d", logResp.Status)
	}
	logData, err := os.ReadFile(filepath.Join(p.Logs, "tools", "module.jsonl"))
	if err != nil || !strings.Contains(string(logData), "hello") || !strings.Contains(string(logData), `"level":"info"`) {
		t.Fatalf("diaglog content=%q err=%v", string(logData), err)
	}
	if resp := invoke(t, r, "GET", "/tools/onok", nil, ""); resp.Status != 200 || decodeBody(t, resp)["ok"] != true {
		t.Fatalf("onok body=%s", resp.Body)
	}
	for _, path := range []string{"/tools/onbad", "/tools/onbadfn", "/tools/badtable"} {
		if resp := invoke(t, r, "GET", path, nil, ""); resp.Status != 500 {
			t.Fatalf("%s status=%d", path, resp.Status)
		}
	}
	if resp := invoke(t, r, "POST", "/tools/insert", nil, `{"id":"x","text":"y"}`); resp.Status != 200 {
		t.Fatalf("insert status=%d body=%s", resp.Status, resp.Body)
	}
	if resp := invoke(t, r, "GET", "/reader/list", nil, ""); resp.Status != 200 || string(resp.Body) != "{}" {
		t.Fatalf("reader list body=%s", resp.Body)
	}
	if resp := invoke(t, r, "POST", "/reader/insert", nil, `{}`); resp.Status != 500 {
		t.Fatalf("reader insert status=%d", resp.Status)
	}
	if resp := invoke(t, r, "GET", "/disabled/x", nil, ""); resp.Matched {
		t.Fatal("disabled route matched")
	}
	_ = r.Close()
}

func TestLimitsErrorsAndIsolation(t *testing.T) {
	p := testPaths(t)
	limitsCfg := baseConfig("")
	writeModule(t, p, "limits", limitsCfg, `-- OWO
owo.route{method = "GET", path = "/loop", handler = function(req) while true do end return {} end}
owo.route{method = "GET", path = "/err", handler = function(req) error("secret detail") end}
owo.route{method = "GET", path = "/badresp", responses = { [200] = { description = "x", schema = { type = "object", required = { "id" }, properties = { id = { type = "string" } } } } }, handler = function(req) return { nope = "x" } end}
owo.route{method = "GET", path = "/badvalue", handler = function(req) return function() end end}
owo.route{method = "GET", path = "/bigresp", handler = function(req) return { text = string.rep("x", 100) } end}
owo.route{method = "GET", path = "/err-oob", handler = function(req) return owo.error(999, "bad") end}
owo.route{method = "GET", path = "/err-default", handler = function(req) return owo.error(404) end}
owo.route{method = "POST", path = "/echo", body = { type = "object", properties = { a = { type = "string" } }, required = { "a" } }, handler = function(req) return req.body end}
`)
	writeModule(t, p, "broken-mark", baseConfig(""), "not a marker\n")
	writeModule(t, p, "broken-yaml", ":::bad", "")
	writeModule(t, p, "broken-client", "name: demo\ntype: client\nversion: \"1.0.0\"\napiVersion: 1\n", "-- OWO\n")
	writeModule(t, p, "broken-route", baseConfig(""), "-- OWO\nowo.route{method=\"GET\", path=\"nope\", handler=function() end}\n")
	writeModule(t, p, "broken-dup", baseConfig(""), `-- OWO
owo.route{method="GET", path="/x", handler=function() return {} end}
owo.route{method="GET", path="/x", handler=function() return {} end}
`)
	writeModule(t, p, "a", baseConfig(""), "-- OWO\nowo.route{method=\"GET\", path=\"/b/x\", handler=function() return {} end}\n")
	writeModule(t, p, "a/b", baseConfig(""), "-- OWO\nowo.route{method=\"GET\", path=\"/x\", handler=function() return {} end}\n")
	writeModule(t, p, "init-loop", baseConfig(""), "-- OWO\nwhile true do end\n")
	if err := os.MkdirAll(filepath.Join(p.Uploads, ".meta"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Uploads, ".meta", "config.yaml"), []byte(baseConfig("")), 0o644); err != nil {
		t.Fatal(err)
	}
	r := newTestRuntime(t, p, func(o *Options) {
		o.Limits = &Limits{
			RequestTimeout:   200 * time.Millisecond,
			MaxInstructions:  100000,
			MaxRequestBytes:  32,
			MaxResponseBytes: 32,
		}
	})
	if err := r.Reload(); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"broken-mark", "broken-yaml", "broken-client", "broken-route", "broken-dup", "init-loop", "a/b"} {
		if r.ModuleError(scope) == "" {
			t.Fatalf("expected error for %s", scope)
		}
	}
	if r.ModuleError("") == "" {
		t.Fatal("expected root .meta error")
	}
	if resp := invoke(t, r, "GET", "/a/b/x", nil, ""); resp.Status != 200 {
		t.Fatalf("valid module a route status=%d", resp.Status)
	}
	if resp := invoke(t, r, "GET", "/limits/loop", nil, ""); resp.Status != 500 || decodeBody(t, resp)["error"] != "instruction limit exceeded" {
		t.Fatalf("loop status=%d body=%s", resp.Status, resp.Body)
	}
	errResp := invoke(t, r, "GET", "/limits/err", nil, "")
	if errResp.Status != 500 || strings.Contains(string(errResp.Body), "secret") {
		t.Fatalf("lua error status=%d body=%s", errResp.Status, errResp.Body)
	}
	for _, path := range []string{"/limits/badresp", "/limits/badvalue", "/limits/bigresp", "/limits/err-oob"} {
		if resp := invoke(t, r, "GET", path, nil, ""); resp.Status != 500 {
			t.Fatalf("%s status=%d body=%s", path, resp.Status, resp.Body)
		}
	}
	defaultErr := invoke(t, r, "GET", "/limits/err-default", nil, "")
	if defaultErr.Status != 404 || decodeBody(t, defaultErr)["error"] != "error" {
		t.Fatalf("default error body=%s", defaultErr.Body)
	}
	if resp := invoke(t, r, "POST", "/limits/echo", nil, strings.Repeat("x", 100)); resp.Status != 413 {
		t.Fatalf("request too large status=%d", resp.Status)
	}
	if resp := invoke(t, r, "POST", "/limits/echo", nil, `{`); resp.Status != 400 {
		t.Fatalf("invalid json status=%d", resp.Status)
	}
	if resp := invoke(t, r, "POST", "/limits/echo", nil, `{}`); resp.Status != 400 {
		t.Fatalf("missing body field status=%d", resp.Status)
	}
	if resp := invoke(t, r, "POST", "/limits/echo", nil, `{"a":"b"}`); resp.Status != 200 || decodeBody(t, resp)["a"] != "b" {
		t.Fatalf("echo status=%d body=%s", resp.Status, resp.Body)
	}
	if resp := invoke(t, r, "GET", "/limits/echo", nil, ""); resp.Status != 405 {
		t.Fatalf("wrong method status=%d", resp.Status)
	}
	if logData, err := os.ReadFile(filepath.Join(p.Logs, "limits", "module.jsonl")); err != nil || !strings.Contains(string(logData), "runtime_error") {
		t.Fatalf("runtime diaglog=%q err=%v", string(logData), err)
	}
	_ = r.Close()

	// Scanning a missing root fails.
	bad := New(Options{Paths: layout.Paths{Uploads: filepath.Join(t.TempDir(), "missing")}, Logger: discardLogger()})
	if err := bad.Reload(); err == nil {
		t.Fatal("expected scan error")
	}
}

type fakeSink struct {
	emits []struct {
		name    string
		payload map[string]any
	}
	err error
}

func (s *fakeSink) Emit(name string, payload map[string]any) error {
	if s.err != nil {
		return s.err
	}
	s.emits = append(s.emits, struct {
		name    string
		payload map[string]any
	}{name: name, payload: payload})
	return nil
}

func TestEvents(t *testing.T) {
	p := testPaths(t)
	cfg := baseConfig(`trusted: true
permissions:
  - events.subscribe
  - events.emit
events:
  - demo.event
  - demo.other
  - demo.slow
  - demo.unsub
`)
	writeModule(t, p, "ev", cfg, `-- OWO
owo.events.on("demo.event", function(ev)
  owo.events.emit("demo.other", { got = ev.payload.value, id = ev.id })
end)
owo.events.on("demo.other", function(ev)
  if ev.payload.fail then error("handler boom") end
end)
owo.events.on("demo.slow", function(ev) while true do end end)
owo.route{method="GET", path="/emit", handler=function(req)
  local ok = owo.events.emit("demo.other", { x = "y" })
  return { ok = ok }
end}
owo.route{method="GET", path="/emit-bad", handler=function(req)
  return { ok = owo.events.emit("demo.bad", {}) }
end}
owo.route{method="GET", path="/emit-payload", handler=function(req)
  return { ok = owo.events.emit("demo.other", 5) }
end}
`)
	writeModule(t, p, "evnil", baseConfig("trusted: true\npermissions:\n  - events.emit\nevents:\n  - demo.other\n"), `-- OWO
owo.route{method="GET", path="/emit", handler=function(req) return { ok = owo.events.emit("demo.other", {}) } end}
`)
	sink := &fakeSink{}
	r := newTestRuntime(t, p, func(o *Options) {
		o.Events = sink
		o.Limits = &Limits{RequestTimeout: 200 * time.Millisecond}
	})
	if err := r.Reload(); err != nil {
		t.Fatal(err)
	}
	resp := invoke(t, r, "GET", "/ev/emit", nil, "")
	if resp.Status != 200 || decodeBody(t, resp)["ok"] != true {
		t.Fatalf("emit body=%s", resp.Body)
	}
	if len(sink.emits) != 1 || sink.emits[0].name != "demo.other" || sink.emits[0].payload["x"] != "y" {
		t.Fatalf("emits: %#v", sink.emits)
	}
	for _, path := range []string{"/ev/emit-bad", "/ev/emit-payload"} {
		if resp := invoke(t, r, "GET", path, nil, ""); resp.Status != 500 {
			t.Fatalf("%s status=%d", path, resp.Status)
		}
	}
	rNoSink := newTestRuntime(t, p, nil)
	if err := rNoSink.Reload(); err != nil {
		t.Fatal(err)
	}
	if resp := invoke(t, rNoSink, "GET", "/evnil/emit", nil, ""); resp.Status != 500 {
		t.Fatalf("evnil emit status=%d", resp.Status)
	}
	_ = rNoSink.Close()
	if err := r.DispatchEvent(context.Background(), "ev", "demo.event", "event-1", map[string]any{"value": "v"}); err != nil {
		t.Fatalf("DispatchEvent: %v", err)
	}
	if len(sink.emits) < 2 {
		t.Fatalf("expected emit from event handler: %#v", sink.emits)
	}
	last := sink.emits[len(sink.emits)-1]
	if last.name != "demo.other" || last.payload["got"] != "v" || last.payload["id"] != "event-1" {
		t.Fatalf("handler emit: %#v", last)
	}
	if err := r.DispatchEvent(context.Background(), "ev", "demo.other", "e2", map[string]any{"fail": true}); err == nil {
		t.Fatal("expected handler error")
	}
	if err := r.DispatchEvent(context.Background(), "ev", "demo.unsub", "e3", nil); err == nil {
		t.Fatal("expected not subscribed error")
	}
	if err := r.DispatchEvent(context.Background(), "ev", "demo.slow", "e4", nil); err == nil {
		t.Fatal("expected timeout error")
	}
	if err := r.DispatchEvent(context.Background(), "missing", "demo.other", "e5", nil); err == nil {
		t.Fatal("expected missing module error")
	}
	if err := r.DispatchEvent(context.Background(), "", "demo.other", "e5", nil); err == nil {
		t.Fatal("expected invalid scope error")
	}
	if err := r.DispatchEvent(context.Background(), "ev", "", "e5", nil); err == nil {
		t.Fatal("expected empty event error")
	}
	sink.err = errors.New("sink down")
	if resp := invoke(t, r, "GET", "/ev/emit", nil, ""); resp.Status != 500 {
		t.Fatalf("sink failure status=%d", resp.Status)
	}
	_ = r.Close()

	// Nil sink.
	r2 := newTestRuntime(t, p, nil)
	if err := r2.Reload(); err != nil {
		t.Fatal(err)
	}
	if resp := invoke(t, r2, "GET", "/evnil/emit", nil, ""); resp.Status != 500 {
		t.Fatalf("nil sink status=%d", resp.Status)
	}
	_ = r2.Close()
}

func TestHTTPAllowlistAndLimits(t *testing.T) {
	p := testPaths(t)
	var gotMethod, gotHeader, gotBody string
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, srv.URL+"/ok", http.StatusFound)
			return
		case "/big":
			_, _ = w.Write([]byte(strings.Repeat("x", 64)))
			return
		case "/sleep":
			time.Sleep(200 * time.Millisecond)
			_, _ = w.Write([]byte("late"))
			return
		case "/ok":
			w.Header().Set("X-Resp", "yes")
			w.WriteHeader(201)
			_, _ = w.Write([]byte("ok-body"))
			return
		}
		gotMethod = r.Method
		gotHeader = r.Header.Get("X-Test")
		data, _ := io.ReadAll(r.Body)
		gotBody = string(data)
		w.WriteHeader(201)
		_, _ = w.Write([]byte("ok-body"))
	}))
	defer srv.Close()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("other"))
	}))
	defer other.Close()
	allowed := strings.TrimPrefix(srv.URL, "http://")

	var b strings.Builder
	b.WriteString("-- OWO\n")
	add := func(path, stmt string) {
		fmt.Fprintf(&b, "owo.route{method=\"GET\", path=\"/%s\", handler=function(req) %s end}\n", path, stmt)
	}
	add("req", fmt.Sprintf(`local r = owo.http.request{method="POST", url=%q, headers={["X-Test"]="v"}, body="payload", timeout=2}; return {status=r.status, body=r.body}`, srv.URL+"/echo"))
	add("redirect", fmt.Sprintf(`local r = owo.http.request{url=%q}; return {status=r.status}`, srv.URL+"/redirect"))
	add("denied", fmt.Sprintf(`local r = owo.http.request{url=%q}; return {status=r.status}`, other.URL))
	add("big", fmt.Sprintf(`local r = owo.http.request{url=%q}; return {status=r.status}`, srv.URL+"/big"))
	add("sleep", fmt.Sprintf(`local r = owo.http.request{url=%q, timeout=0.05}; return {status=r.status}`, srv.URL+"/sleep"))
	add("bad-scheme", `local r = owo.http.request{url="ftp://127.0.0.1/x"}; return {status=r.status}`)
	add("bad-userinfo", fmt.Sprintf(`local r = owo.http.request{url="http://user@%s/"}; return {status=r.status}`, allowed))
	add("bad-method", fmt.Sprintf(`local r = owo.http.request{method="TRACE", url=%q}; return {status=r.status}`, srv.URL))
	add("bad-key", fmt.Sprintf(`local r = owo.http.request{url=%q, extra=true}; return {status=r.status}`, srv.URL))
	add("bad-headers", fmt.Sprintf(`local r = owo.http.request{url=%q, headers={X=1}}; return {status=r.status}`, srv.URL))
	add("bad-body", fmt.Sprintf(`local r = owo.http.request{url=%q, body=1}; return {status=r.status}`, srv.URL))
	add("bad-timeout", fmt.Sprintf(`local r = owo.http.request{url=%q, timeout="x"}; return {status=r.status}`, srv.URL))
	add("bad-url", `local r = owo.http.request{url=1}; return {status=r.status}`)
	add("bad-parse", `local r = owo.http.request{url="http://[::1"}; return {status=r.status}`)
	add("bad-spec", `local r = owo.http.request("x"); return {status=r.status}`)
	add("too-large-req", fmt.Sprintf(`local r = owo.http.request{url=%q, body=string.rep("x", 100)}; return {status=r.status}`, srv.URL))
	cfg := baseConfig(fmt.Sprintf(`trusted: true
permissions:
  - http.request
http:
  allowlist:
    - %q
`, allowed))
	writeModule(t, p, "http", cfg, b.String())

	// Empty allowlist module.
	writeModule(t, p, "httpempty", baseConfig("trusted: true\npermissions:\n  - http.request\n"), fmt.Sprintf(`-- OWO
owo.route{method="GET", path="/x", handler=function(req) local r = owo.http.request{url=%q}; return {status=r.status} end}
`, srv.URL))

	r := newTestRuntime(t, p, func(o *Options) {
		o.HTTPClient = &http.Client{}
		o.Limits = &Limits{
			RequestTimeout:  2 * time.Second,
			MaxRequestBytes: 32,
			HTTPTimeout:     50 * time.Millisecond,
			MaxHTTPBytes:    16,
		}
	})
	if err := r.Reload(); err != nil {
		t.Fatal(err)
	}
	resp := invoke(t, r, "GET", "/http/req", nil, "")
	if resp.Status != 200 {
		t.Fatalf("http req status=%d body=%s", resp.Status, resp.Body)
	}
	bodyMap := decodeBody(t, resp)
	if bodyMap["status"] != float64(201) || bodyMap["body"] != "ok-body" {
		t.Fatalf("http response: %#v", bodyMap)
	}
	if gotMethod != "POST" || gotHeader != "v" || gotBody != "payload" {
		t.Fatalf("server got method=%q header=%q body=%q", gotMethod, gotHeader, gotBody)
	}
	if r2 := invoke(t, r, "GET", "/http/redirect", nil, ""); r2.Status != 200 {
		t.Fatalf("redirect status=%d body=%s", r2.Status, r2.Body)
	}
	for _, path := range []string{
		"/http/denied", "/http/big", "/http/sleep", "/http/bad-scheme", "/http/bad-userinfo",
		"/http/bad-method", "/http/bad-key", "/http/bad-headers", "/http/bad-body",
		"/http/bad-timeout", "/http/bad-url", "/http/bad-parse", "/http/bad-spec",
		"/http/too-large-req", "/httpempty/x",
	} {
		if resp := invoke(t, r, "GET", path, nil, ""); resp.Status != 500 {
			t.Fatalf("%s status=%d body=%s", path, resp.Status, resp.Body)
		}
	}
	_ = r.Close()
}

func TestEnvEncrypted(t *testing.T) {
	p := testPaths(t)
	key, err := keystore.New(p.Keys).EnsureKey("secrets")
	if err != nil {
		t.Fatal(err)
	}
	envCfg := baseConfig("trusted: true\npermissions:\n  - secrets.read\n")
	luaSrc := `-- OWO
owo.route{method="GET", path="/env", handler=function(req)
  return { foo = owo.env("FOO"), quoted = owo.env("QUOTED"), dquoted = owo.env("DQUOTED"), missing = owo.env("MISSING"), number = owo.env("NUMBER") }
end}
`
	writeModule(t, p, "envmod", envCfg, luaSrc)
	envDir := filepath.Join(p.Private, "envmod")
	if err := os.MkdirAll(envDir, 0o700); err != nil {
		t.Fatal(err)
	}
	plain := []byte("FOO=bar\n# comment\n\nQUOTED='hello world'\nDQUOTED=\"dq\"\nexport NUMBER=42\nEQUALS=a=b\nBADLINE\n=oops\n")
	sealed, err := secretbox.Seal(key, plain, []byte("envmod"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(envDir, ".env.encrypted"), sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	writeModule(t, p, "env2", envCfg, luaSrc)
	env2Dir := filepath.Join(p.Private, "env2")
	if err := os.MkdirAll(env2Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	sealed2, err := secretbox.Seal(key, []byte("FOO=fallback\n"), []byte("env2/.env"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env2Dir, ".env.encrypted"), sealed2, 0o600); err != nil {
		t.Fatal(err)
	}
	writeModule(t, p, "env3", envCfg, luaSrc)
	env3Dir := filepath.Join(p.Private, "env3")
	if err := os.MkdirAll(env3Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env3Dir, ".env.encrypted"), []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeModule(t, p, "env4", envCfg, luaSrc)

	r := newTestRuntime(t, p, nil)
	if err := r.Reload(); err != nil {
		t.Fatal(err)
	}
	resp := invoke(t, r, "GET", "/envmod/env", nil, "")
	if resp.Status != 200 {
		t.Fatalf("env status=%d body=%s", resp.Status, resp.Body)
	}
	m := decodeBody(t, resp)
	if m["foo"] != "bar" || m["quoted"] != "hello world" || m["dquoted"] != "dq" || m["missing"] != nil || m["number"] != "42" {
		t.Fatalf("env values: %#v", m)
	}
	fallback := decodeBody(t, invoke(t, r, "GET", "/env2/env", nil, ""))
	if fallback["foo"] != "fallback" {
		t.Fatalf("fallback env: %#v", fallback)
	}
	if resp := invoke(t, r, "GET", "/env3/env", nil, ""); resp.Status != 500 {
		t.Fatalf("corrupt env status=%d", resp.Status)
	}
	missing := decodeBody(t, invoke(t, r, "GET", "/env4/env", nil, ""))
	if missing["foo"] != nil {
		t.Fatalf("missing env: %#v", missing)
	}
	_ = r.Close()
}

func TestReservedScopesAndReloadIsolation(t *testing.T) {
	p := testPaths(t)
	cfg := baseConfig("")
	emptyLua := "-- OWO\n"
	writeModule(t, p, "a/module.db", cfg, emptyLua)
	writeModule(t, p, "worker.db", cfg, emptyLua)
	writeModule(t, p, "events.db", cfg, emptyLua)
	writeModule(t, p, "backup", cfg, emptyLua)
	writeModule(t, p, "cache/nested", cfg, emptyLua)
	r := newTestRuntime(t, p, nil)
	if err := r.Reload(); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"a/module.db", "worker.db", "events.db", "backup", "cache/nested"} {
		if r.ModuleError(scope) == "" {
			t.Fatalf("expected scope error for %s", scope)
		}
	}
	_ = r.Close()

	// Reload replaces active set.
	p2 := testPaths(t)
	writeModule(t, p2, "mod", cfg, `-- OWO
owo.route{method="GET", path="/x", handler=function(req) return {ok=true} end}
`)
	r2 := newTestRuntime(t, p2, nil)
	if err := r2.Reload(); err != nil {
		t.Fatal(err)
	}
	if resp := invoke(t, r2, "GET", "/mod/x", nil, ""); resp.Status != 200 {
		t.Fatalf("before reload status=%d", resp.Status)
	}
	// Unchanged reload reuses the loaded module and Lua state.
	if err := r2.Reload(); err != nil {
		t.Fatal(err)
	}
	if r2.ModuleError("mod") != "" {
		t.Fatal("unexpected error on unchanged reload")
	}
	// A broken reload keeps the previous working version active.
	writeModule(t, p2, "mod", cfg, "bad marker\n")
	if err := r2.Reload(); err != nil {
		t.Fatal(err)
	}
	if r2.ModuleError("mod") == "" {
		t.Fatal("expected reload error")
	}
	if resp := invoke(t, r2, "GET", "/mod/x", nil, ""); !resp.Matched || resp.Status != 200 {
		t.Fatalf("previous module version not kept: %+v", resp)
	}
	// A fixed module replaces the previous version.
	writeModule(t, p2, "mod", cfg, `-- OWO
owo.route{method="GET", path="/y", handler=function(req) return {ok=true} end}
`)
	if err := r2.Reload(); err != nil {
		t.Fatal(err)
	}
	if r2.ModuleError("mod") != "" {
		t.Fatalf("fixed reload error: %s", r2.ModuleError("mod"))
	}
	if resp := invoke(t, r2, "GET", "/mod/x", nil, ""); resp.Matched {
		t.Fatal("old route still active after update")
	}
	if resp := invoke(t, r2, "GET", "/mod/y", nil, ""); !resp.Matched || resp.Status != 200 {
		t.Fatalf("new route inactive: %+v", resp)
	}
	// A temporary read error also keeps the previous working version.
	oldRead := readModuleFile
	readModuleFile = func(path string) ([]byte, error) {
		if strings.HasSuffix(path, "index.lua") {
			return nil, errors.New("read failed")
		}
		return oldRead(path)
	}
	if err := r2.Reload(); err != nil {
		t.Fatal(err)
	}
	readModuleFile = oldRead
	if r2.ModuleError("mod") == "" {
		t.Fatal("expected read error")
	}
	if resp := invoke(t, r2, "GET", "/mod/y", nil, ""); !resp.Matched || resp.Status != 200 {
		t.Fatalf("module lost after read error: %+v", resp)
	}
	// Disabling removes the module and its routes.
	writeModule(t, p2, "mod", baseConfig("enabled: false\n"), `-- OWO
`)
	if err := r2.Reload(); err != nil {
		t.Fatal(err)
	}
	if resp := invoke(t, r2, "GET", "/mod/y", nil, ""); resp.Matched {
		t.Fatal("disabled module still active")
	}
	_ = r2.Close()

	// Route conflict across nested scopes rejects the conflicting module; a
	// reused old module that loses to a new scope is dropped safely.
	p3 := testPaths(t)
	writeModule(t, p3, "a/b", cfg, `-- OWO
owo.route{method="GET", path="/x", handler=function(req) return {old=true} end}
`)
	r3 := newTestRuntime(t, p3, nil)
	if err := r3.Reload(); err != nil {
		t.Fatal(err)
	}
	if resp := invoke(t, r3, "GET", "/a/b/x", nil, ""); resp.Status != 200 {
		t.Fatalf("initial nested module status=%d", resp.Status)
	}
	writeModule(t, p3, "a", cfg, `-- OWO
owo.route{method="GET", path="/b/x", handler=function(req) return {new=true} end}
`)
	if err := r3.Reload(); err != nil {
		t.Fatal(err)
	}
	if r3.ModuleError("a/b") == "" || r3.ModuleError("a") != "" {
		t.Fatalf("conflict errors: a=%q a/b=%q", r3.ModuleError("a"), r3.ModuleError("a/b"))
	}
	if resp := invoke(t, r3, "GET", "/a/b/x", nil, ""); resp.Status != 200 || decodeBody(t, resp)["new"] != true {
		t.Fatalf("conflict winner: %d %s", resp.Status, resp.Body)
	}
	_ = r3.Close()
}

func luaTable(t *testing.T, L *lua.LState, code string) *lua.LTable {
	t.Helper()
	fn, err := L.LoadString("return " + code)
	if err != nil {
		t.Fatalf("load %s: %v", code, err)
	}
	top := L.GetTop()
	L.Push(fn)
	if err := L.PCall(0, 1, nil); err != nil {
		t.Fatalf("run %s: %v", code, err)
	}
	tbl, ok := L.Get(-1).(*lua.LTable)
	L.SetTop(top)
	if !ok {
		t.Fatalf("not a table: %s", code)
	}
	return tbl
}

func TestSchemaAndDeclarationCoverage(t *testing.T) {
	if err := (*schema)(nil).validate("x"); err != nil {
		t.Fatal(err)
	}
	sc, err := parseSchemaMap(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"s":   map[string]any{"type": "string", "minLength": float64(1), "maxLength": float64(3), "pattern": "^[a-z]+$"},
			"n":   map[string]any{"type": "integer", "minimum": float64(1), "maximum": float64(10)},
			"x":   map[string]any{"type": "number"},
			"b":   map[string]any{"type": "boolean"},
			"e":   map[string]any{"type": "string", "enum": []any{"a", "b"}},
			"c":   map[string]any{"type": "string", "const": "z"},
			"arr": map[string]any{"type": "array", "minItems": float64(1), "maxItems": float64(2), "items": map[string]any{"type": "string"}},
			"ca":  map[string]any{"const": []any{"x", float64(1)}},
			"cb":  map[string]any{"const": true},
			"cn":  map[string]any{"const": nil},
		},
		"required":             []any{"s"},
		"additionalProperties": false,
	})
	if err != nil {
		t.Fatalf("parseSchemaMap: %v", err)
	}
	good := map[string]any{"s": "abc", "n": float64(3), "x": float64(1.5), "b": true, "e": "a", "c": "z", "arr": []any{"a"}, "ca": []any{"x", float64(1)}, "cb": true, "cn": nil}
	if err := sc.validate(good); err != nil {
		t.Fatalf("validate good: %v", err)
	}
	badCases := []any{
		"str",
		map[string]any{},
		map[string]any{"s": "abc", "extra": 1},
		map[string]any{"s": float64(1)},
		map[string]any{"s": ""},
		map[string]any{"s": "abcd"},
		map[string]any{"s": "AB"},
		map[string]any{"s": "abc", "n": 1.5},
		map[string]any{"s": "abc", "n": float64(0)},
		map[string]any{"s": "abc", "n": float64(11)},
		map[string]any{"s": "abc", "x": "no"},
		map[string]any{"s": "abc", "b": "no"},
		map[string]any{"s": "abc", "e": "c"},
		map[string]any{"s": "abc", "c": "y"},
		map[string]any{"s": "abc", "arr": "no"},
		map[string]any{"s": "abc", "arr": []any{}},
		map[string]any{"s": "abc", "arr": []any{"a", "b", "c"}},
		map[string]any{"s": "abc", "arr": []any{float64(1)}},
		map[string]any{"s": "abc", "ca": []any{"x"}},
		map[string]any{"s": "abc", "cb": false},
		map[string]any{"s": "abc", "cn": "x"},
	}
	for _, v := range badCases {
		if err := sc.validate(v); err == nil {
			t.Fatalf("expected validation error for %#v", v)
		}
	}
	enumMapSc, err := parseSchemaMap(map[string]any{"enum": []any{map[string]any{"a": "b"}, []any{"z"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := enumMapSc.validate(map[string]any{"a": "b"}); err != nil {
		t.Fatal(err)
	}
	if err := enumMapSc.validate([]any{"z"}); err != nil {
		t.Fatal(err)
	}
	if err := enumMapSc.validate(map[string]any{"a": "c"}); err == nil {
		t.Fatal("expected enum map mismatch")
	}
	if err := enumMapSc.validate([]any{"q"}); err == nil {
		t.Fatal("expected enum array mismatch")
	}
	if _, ok := numberOf(json.Number("12")); !ok {
		t.Fatal("json.Number should parse")
	}
	if _, ok := numberOf(json.Number("bad")); ok {
		t.Fatal("bad json.Number should fail")
	}
	if _, ok := numberOf(map[string]any{}); ok {
		t.Fatal("map should not be number")
	}
	if _, ok := numberOf(float64(1)); !ok {
		t.Fatal("float should parse")
	}
	if _, ok := numberOf(float32(1)); !ok {
		t.Fatal("float32 should parse")
	}
	if _, ok := numberOf(int64(1)); !ok {
		t.Fatal("int64 should parse")
	}
	if _, ok := numberOf(int(1)); !ok {
		t.Fatal("int should parse")
	}
	if _, ok := numberOf(int32(1)); !ok {
		t.Fatal("int32 should parse")
	}

	parseErrCases := []map[string]any{
		{"bogus": true},
		{"type": float64(1)},
		{"type": "bad"},
		{"properties": "x"},
		{"properties": map[string]any{"a": "x"}},
		{"properties": map[string]any{"a": map[string]any{"bogus": true}}},
		{"required": "x"},
		{"required": []any{float64(1)}},
		{"additionalProperties": "x"},
		{"items": "x"},
		{"items": map[string]any{"bogus": true}},
		{"enum": "x"},
		{"enum": []any{}},
		{"minimum": "x"},
		{"maximum": "x"},
		{"minLength": float64(-1)},
		{"minLength": "x"},
		{"maxLength": float64(1.5)},
		{"minItems": "x"},
		{"maxItems": "x"},
		{"pattern": float64(1)},
		{"pattern": "["},
	}
	for _, m := range parseErrCases {
		if _, err := parseSchemaMap(m); err == nil {
			t.Fatalf("expected schema error for %#v", m)
		}
	}

	L := lua.NewState()
	defer L.Close()
	m := &module{scope: "t", routeKeys: map[string]bool{}}
	okTbl := luaTable(t, L, `{
		method="GET", path="/x/{id}", summary="S", description="D", tags={"a"},
		params={
			id={type="string", description="id"},
			q={type="integer"},
			u={},
			n={type="number"}, b={type="boolean"},
		},
		body={type="object"},
		responses={
			[200]={description="ok", schema={type="object"}},
			["default"]={schema={type="string"}},
			["201"]={description="created"},
		},
		handler=function() return {} end,
	}`)
	if err := declareRoute(m, okTbl); err != nil {
		t.Fatalf("declareRoute ok: %v", err)
	}
	if len(m.routes) != 1 || m.routes[0].fullPath != "/t/x/{id}" {
		t.Fatalf("declared route: %#v", m.routes)
	}
	if err := declareRoute(m, okTbl); err == nil {
		t.Fatal("expected duplicate route error")
	}
	pathErrCases := []string{
		"", "x", "/x/", "//x", "/a//b", "/admin/x", "/backup", "/assets/x", "/cache/x",
		"/robots.txt", "/sitemap.xml", "/openapi.json", "/{", "/{a", "/{1a}", "/{}",
		"/{a}/{a}", "/./x", "/../x", "/a b",
	}
	for _, path := range pathErrCases {
		if _, _, err := parseRoutePath(path); err == nil {
			t.Fatalf("expected path error for %q", path)
		}
	}
	if segs, _, err := parseRoutePath("/"); err != nil || len(segs) != 0 {
		t.Fatalf("root path: %v %v", segs, err)
	}
	declErrCases := []string{
		`{[1]="x"}`,
		`{method="GET", path="/x", handler=function() end, extra=1}`,
		`{path="/x", handler=function() end}`,
		`{method=1, path="/x", handler=function() end}`,
		`{method="POSTX", path="/x", handler=function() end}`,
		`{method="GET", handler=function() end}`,
		`{method="GET", path=1, handler=function() end}`,
		`{method="GET", path="nope", handler=function() end}`,
		`{method="GET", path="/x"}`,
		`{method="GET", path="/x", handler=1}`,
		`{method="GET", path="/x", summary=1, handler=function() end}`,
		`{method="GET", path="/x", description=1, handler=function() end}`,
		`{method="GET", path="/x", tags="x", handler=function() end}`,
		`{method="GET", path="/x", tags={1}, handler=function() end}`,
		`{method="GET", path="/x", tags={function() end}, handler=function() end}`,
		`{method="GET", path="/x", params=1, handler=function() end}`,
		`{method="GET", path="/x", params={[1]={type="string"}}, handler=function() end}`,
		`{method="GET", path="/x", params={id=1}, handler=function() end}`,
		`{method="GET", path="/x", params={id={required=1}}, handler=function() end}`,
		`{method="GET", path="/x", params={id={description=1}}, handler=function() end}`,
		`{method="GET", path="/x", params={id={bogus=1}}, handler=function() end}`,
		`{method="GET", path="/x", params={id={type="bad"}}, handler=function() end}`,
		`{method="GET", path="/x", params={id={type="object"}}, handler=function() end}`,
		`{method="GET", path="/x", params={[1]={type="string"}}, handler=function() end}`,
		`{method="GET", path="/x", body="x", handler=function() end}`,
		`{method="GET", path="/x", body={bogus=true}, handler=function() end}`,
		`{method="GET", path="/x", body=function() end, handler=function() end}`,
		`{method="GET", path="/x", responses=1, handler=function() end}`,
		`{method="GET", path="/x", responses={bogus=true}, handler=function() end}`,
		`{method="GET", path="/x", responses={[99]={}}, handler=function() end}`,
		`{method="GET", path="/x", responses={[200.5]={}}, handler=function() end}`,
		`{method="GET", path="/x", responses={["abc"]={}}, handler=function() end}`,
		`{method="GET", path="/x", responses={[true]={}}, handler=function() end}`,
		`{method="GET", path="/x", responses={[200]=1}, handler=function() end}`,
		`{method="GET", path="/x", responses={[200]={description=1}}, handler=function() end}`,
		`{method="GET", path="/x", responses={[200]={schema="x"}}, handler=function() end}`,
		`{method="GET", path="/x", responses={[200]={schema={bogus=true}}}, handler=function() end}`,
		`{method="GET", path="/x", responses={[200]={schema=function() end}}, handler=function() end}`,
		`{method="GET", path="/x", responses={[200]={other=1}}, handler=function() end}`,
		`{method="GET", path="/x", responses={[200]={[1]="x"}}, handler=function() end}`,
	}
	for _, code := range declErrCases {
		mm := &module{scope: "t", routeKeys: map[string]bool{}}
		if err := declareRoute(mm, luaTable(t, L, code)); err == nil {
			t.Fatalf("expected declaration error for %s", code)
		}
	}
	// A valid string status code must parse.
	mm := &module{scope: "t", routeKeys: map[string]bool{}}
	if err := declareRoute(mm, luaTable(t, L, `{method="GET", path="/x", responses={["201"]={description="c"}}, handler=function() end}`)); err != nil {
		t.Fatalf("string status route: %v", err)
	}
	if _, _, err := parseRoutePath("/a/{id}"); err != nil {
		t.Fatal(err)
	}
}

func TestLuaConversionAndHelpers(t *testing.T) {
	L := lua.NewState()
	defer L.Close()
	tbl := luaTable(t, L, `{a=1, b="x", c=true, d={1,2}, e={}}`)
	v, err := luaToGo(tbl)
	if err != nil {
		t.Fatalf("luaToGo: %v", err)
	}
	obj := v.(map[string]any)
	if obj["a"] != float64(1) || obj["b"] != "x" || obj["c"] != true || len(obj["d"].([]any)) != 2 {
		t.Fatalf("converted: %#v", obj)
	}
	for _, code := range []string{`{[1]="a", foo="b"}`, `{[1.5]="a"}`, `{[{"x"}]=1}`, `{function() end}`, `{a=function() end}`} {
		if _, err := luaToGo(luaTable(t, L, code)); err == nil {
			t.Fatalf("expected conversion error for %s", code)
		}
	}
	nested := luaTable(t, L, `{}`)
	cur := nested
	for i := 0; i < 35; i++ {
		next := L.NewTable()
		cur.RawSetString("x", next)
		cur = next
	}
	if _, err := luaToGo(nested); err == nil {
		t.Fatal("expected deep nesting error")
	}
	if got := goToLua(L, nil); got != lua.LNil {
		t.Fatal("nil conversion")
	}
	if got := goToLua(L, false); got != lua.LFalse {
		t.Fatal("bool conversion")
	}
	if got := goToLua(L, json.Number("12")); got != lua.LNumber(12) {
		t.Fatal("json int conversion")
	}
	_ = goToLua(L, json.Number("1.5"))
	_ = goToLua(L, float32(1))
	_ = goToLua(L, int32(1))
	_ = goToLua(L, struct{}{})
	_ = goToLua(L, map[string]any{"a": []any{"b"}})

	if _, err := decodeRecord("id", "not json"); err == nil {
		t.Fatal("expected decode error")
	}
	rec, err := decodeRecord("id", `{"x":1}`)
	if err != nil || rec["id"] != "id" {
		t.Fatalf("decodeRecord: %#v %v", rec, err)
	}
	cp := cloneMap(map[string]any{"a": 1})
	if cp["a"] != 1 {
		t.Fatal("cloneMap")
	}
	val, found := parseEnv([]byte("A=1\nB='2'\nC=\"3\"\nexport D=4\nBAD\n=5\n"), "C")
	if !found || val != "3" {
		t.Fatalf("parseEnv: %q %v", val, found)
	}
	if _, found := parseEnv([]byte("A=1\n"), "Z"); found {
		t.Fatal("unexpected env found")
	}
	if h, p := splitAllowlist("[::1]:8080"); h != "::1" || p != "8080" {
		t.Fatalf("split ipv6: %q %q", h, p)
	}
	if h, p := splitAllowlist("[::1]"); h != "::1" || p != "" {
		t.Fatalf("split ipv6 no port: %q %q", h, p)
	}
	if h, p := splitAllowlist("::1"); h != "::1" || p != "" {
		t.Fatalf("split bare ipv6: %q %q", h, p)
	}
	if h, p := splitAllowlist("example.com:81"); h != "example.com" || p != "81" {
		t.Fatalf("split host port: %q %q", h, p)
	}
	u, _ := url.Parse("https://example.com/x")
	if err := validateHTTPURL(u, []string{"example.com:443"}); err != nil {
		t.Fatal(err)
	}
	if err := validateHTTPURL(u, []string{"example.com:80"}); err == nil {
		t.Fatal("expected port mismatch")
	}
	if err := validateHTTPURL(nil, nil); err == nil {
		t.Fatal("expected nil url error")
	}
	u2, _ := url.Parse("http://:80/x")
	if err := validateHTTPURL(u2, []string{"example.com"}); err == nil {
		t.Fatal("expected empty host error")
	}

	// moduleDB open directory error and close of unopened db.
	filePath := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := newModuleDB(filepath.Join(filePath, "module.db"), "s", 0, time.Now)
	if err := d.open(); err == nil {
		t.Fatal("expected open error")
	}
	if err := d.close(); err != nil {
		t.Fatalf("close unopened: %v", err)
	}
	if err := d.checkQuota(); err != nil {
		t.Fatalf("zero quota check: %v", err)
	}
}

func TestSubscriptions(t *testing.T) {
	p := testPaths(t)
	writeModule(t, p, "sub", baseConfig("permissions:\n  - events.subscribe\nevents:\n  - demo.event\n"), `-- OWO`)
	writeModule(t, p, "nosub", baseConfig(""), `-- OWO`)
	r := newTestRuntime(t, p, nil)
	if err := r.Reload(); err != nil {
		t.Fatal(err)
	}
	subs := r.Subscriptions()
	if len(subs) != 1 || len(subs["sub"]) != 1 || subs["sub"][0] != "demo.event" {
		t.Fatalf("subs = %+v", subs)
	}
	subs["sub"][0] = "mutated"
	if r.Subscriptions()["sub"][0] != "demo.event" {
		t.Fatal("Subscriptions must return a copy")
	}
	_ = r.Close()
}

func TestEventScopeChildren(t *testing.T) {
	p := testPaths(t)
	cfg := baseConfig(`permissions:
  - events.subscribe
  - log.write
events:
  - resource.changed
`)
	luaSrc := `-- OWO
owo.events.on("resource.changed", function(ev)
  owo.log("info", ev.id .. ":" .. tostring(ev.payload.path))
end)
`
	writeModule(t, p, "scope-a", cfg, luaSrc)
	writeModule(t, p, "scope-b", baseConfig(`trusted: true
permissions:
  - events.subscribe
  - log.write
events:
  - resource.changed
scope:
  children: true
`), luaSrc)
	r := newTestRuntime(t, p, nil)
	if err := r.Reload(); err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, tc := range []struct {
		scope string
		path  string
		want  bool
	}{
		{"scope-a", "scope-a", true},
		{"scope-a", "scope-a/child.txt", false},
		{"scope-a", "other/child.txt", false},
		{"scope-b", "scope-b", true},
		{"scope-b", "scope-b/child.txt", true},
		{"scope-b", "other/child.txt", false},
	} {
		payload := map[string]any{"source": "git", "path": tc.path}
		if err := r.DispatchEvent(context.Background(), tc.scope, "resource.changed", "evt-"+tc.path, payload); err != nil {
			t.Fatalf("%s %s: %v", tc.scope, tc.path, err)
		}
		data, _ := os.ReadFile(filepath.Join(p.Logs, tc.scope, "module.jsonl"))
		got := strings.Contains(string(data), "evt-"+tc.path+":")
		if got != tc.want {
			t.Errorf("%s path %s delivered=%v want %v log=%s", tc.scope, tc.path, got, tc.want, data)
		}
	}
	// Events without a path payload are delivered to every subscriber.
	if err := r.DispatchEvent(context.Background(), "scope-a", "resource.changed", "evt-nopath", nil); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(p.Logs, "scope-a", "module.jsonl"))
	if !strings.Contains(string(data), "evt-nopath:") {
		t.Errorf("pathless event not delivered: %s", data)
	}
}

func TestRequestTimeoutReturns504(t *testing.T) {
	p := testPaths(t)
	writeModule(t, p, "slow", baseConfig(""), `-- OWO
owo.route{method="GET", path="/loop", handler=function(req) while true do end end}
`)
	r := newTestRuntime(t, p, func(o *Options) {
		o.Limits = &Limits{RequestTimeout: 20 * time.Millisecond, MaxInstructions: 1 << 30}
	})
	if err := r.Reload(); err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if resp := invoke(t, r, "GET", "/slow/loop", nil, ""); resp.Status != 504 || decodeBody(t, resp)["error"] != "request timeout" {
		t.Fatalf("timeout status=%d body=%s", resp.Status, resp.Body)
	}
}

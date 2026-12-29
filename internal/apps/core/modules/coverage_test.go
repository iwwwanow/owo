package modules

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/layout"
	lua "github.com/yuin/gopher-lua"
)

func TestAPICoverageBranches(t *testing.T) {
	p := testPaths(t)
	cfg := baseConfig(`trusted: true
permissions:
  - db.read
  - db.write
  - http.request
  - events.emit
  - events.subscribe
  - log.write
  - secrets.read
events:
  - demo.event
`)
	writeModule(t, p, "cov", cfg, `-- OWO
owo.route{method="GET", path="/err", handler=function() return owo.error("bad") end}
owo.route{method="GET", path="/http-bad1", handler=function() return owo.http.request({url=function() end}) end}
owo.route{method="GET", path="/http-bad2", handler=function() return owo.http.request({1, 2}) end}
owo.route{method="GET", path="/http-bad3", handler=function() return owo.http.request({url="http://example.com", extra=true}) end}
owo.route{method="GET", path="/emit-bad1", handler=function() return owo.events.emit("demo.event", {f=function() end}) end}
owo.route{method="GET", path="/emit-bad2", handler=function() return owo.events.emit("demo.event", {1, 2}) end}
owo.route{method="GET", path="/ins-bad1", handler=function() return owo.db.table("t").insert({f=function() end}) end}
owo.route{method="GET", path="/ins-bad2", handler=function() return owo.db.table("t").insert({1, 2}) end}
owo.route{method="GET", path="/upd-bad1", handler=function() return owo.db.table("t").update("id", {f=function() end}) end}
owo.route{method="GET", path="/upd-bad2", handler=function() return owo.db.table("t").update("id", {1, 2}) end}
owo.route{method="GET", path="/get", handler=function() return owo.db.table("t").get("id") end}
owo.route{method="GET", path="/list", handler=function() return owo.db.table("t").list() end}
owo.route{method="GET", path="/insert", handler=function() return owo.db.table("t").insert({id="id1", text="x"}) end}
owo.route{method="GET", path="/update", handler=function() return owo.db.table("t").update("id1", {text="y"}) end}
owo.route{method="GET", path="/delete", handler=function() return owo.db.table("t").delete("id1") end}
`)
	// Module without permissions for denied calls.
	writeModule(t, p, "noperm", baseConfig(""), `-- OWO
owo.route{method="GET", path="/get", handler=function() return owo.db.table("t").get("x") end}
owo.route{method="GET", path="/update", handler=function() return owo.db.table("t").update("x", {}) end}
owo.route{method="GET", path="/delete", handler=function() return owo.db.table("t").delete("x") end}
`)
	r := newTestRuntime(t, p, func(o *Options) { o.Events = &fakeSink{} })
	if err := r.Reload(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"/cov/err", "/cov/http-bad1", "/cov/http-bad2", "/cov/http-bad3",
		"/cov/emit-bad1", "/cov/emit-bad2", "/cov/ins-bad1", "/cov/ins-bad2",
		"/cov/upd-bad1", "/cov/upd-bad2",
		"/noperm/get", "/noperm/update", "/noperm/delete",
	} {
		if resp := invoke(t, r, "GET", path, nil, ""); resp.Status != 500 {
			t.Errorf("%s status = %d body=%s", path, resp.Status, resp.Body)
		}
	}
	if resp := invoke(t, r, "GET", "/cov/insert", nil, ""); resp.Status != 200 {
		t.Fatalf("insert = %d %s", resp.Status, resp.Body)
	}
	// Close the module DB to exercise dbFail error branches for get/update/delete.
	m := r.mods["cov"]
	m.db.mu.Lock()
	_ = m.db.db.Close()
	m.db.mu.Unlock()
	for _, path := range []string{"/cov/get", "/cov/list", "/cov/update", "/cov/delete"} {
		if resp := invoke(t, r, "GET", path, nil, ""); resp.Status != 500 {
			t.Errorf("%s closed db status = %d body=%s", path, resp.Status, resp.Body)
		}
	}
	// Direct API helpers with nil execution context.
	L := lua.NewState()
	defer L.Close()
	m.execCtx = nil
	panicked := false
	func() {
		defer func() { panicked = recover() != nil }()
		m.dbOp(L, "t", "unknown")
	}()
	if !panicked {
		t.Fatal("expected unknown db op panic")
	}
	if v, err := luaToGo(lua.LNil); err != nil || v != nil {
		t.Fatalf("luaToGo nil = %v %v", v, err)
	}
	if got := goToLua(L, 42); got != lua.LNumber(42) {
		t.Fatalf("goToLua int = %v", got)
	}
	// apiHTTPRequest with nil execCtx.
	L2 := lua.NewState()
	defer L2.Close()
	L2.Push(luaTable(t, L2, `{url="http://example.com"}`))
	m.rt.opts.HTTPClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok")), Header: http.Header{}}, nil
	})}
	m.rt.httpClient = m.rt.opts.HTTPClient
	m.owner.HTTP.Allowlist = []string{"example.com"}
	m.apiHTTPRequest(L2)
	_ = r.Close()
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type errReadCloser struct{}

func (errReadCloser) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (errReadCloser) Close() error             { return nil }

func TestHTTPRequestCoverage(t *testing.T) {
	rt := New(Options{Paths: layout.Paths{Root: t.TempDir()}, Logger: discardLogger()})
	ctx := context.Background()
	if _, _, _, err := rt.httpRequest(ctx, []string{"example.com"}, map[string]any{"method": 1, "url": "http://example.com"}); !errors.Is(err, errHTTPInvalid) {
		t.Errorf("bad method = %v", err)
	}
	if _, _, _, err := rt.httpRequest(ctx, []string{"example.com"}, map[string]any{"headers": "bad", "url": "http://example.com"}); !errors.Is(err, errHTTPInvalid) {
		t.Errorf("bad headers = %v", err)
	}
	rt.httpClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok")), Header: http.Header{}}, nil
	})}
	if _, _, _, err := rt.httpRequest(ctx, []string{"example.com"}, map[string]any{"url": "http://example.com", "timeout": 0.01}); err != nil {
		t.Errorf("timeout spec = %v", err)
	}
	if _, _, _, err := rt.httpRequest(nil, []string{"example.com"}, map[string]any{"url": "http://example.com"}); err != nil {
		t.Errorf("nil parent = %v", err)
	}
	// Redirect limit.
	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	}))
	defer redirectSrv.Close()
	host := strings.TrimPrefix(redirectSrv.URL, "http://")
	rt.httpClient = &http.Client{}
	if _, _, _, err := rt.httpRequest(ctx, []string{host}, map[string]any{"url": redirectSrv.URL + "/loop"}); !errors.Is(err, errHTTPTransport) {
		t.Errorf("redirect limit = %v", err)
	}
	// Body read error.
	rt.httpClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: errReadCloser{}, Header: http.Header{}}, nil
	})}
	if _, _, _, err := rt.httpRequest(ctx, []string{"example.com"}, map[string]any{"url": "http://example.com"}); !errors.Is(err, errHTTPTransport) {
		t.Errorf("read error = %v", err)
	}
	// Default port and continue in allowlist.
	u, _ := url.Parse("http://example.com/")
	if err := validateHTTPURL(u, []string{"other.com", "example.com"}); err != nil {
		t.Errorf("default port allowlist = %v", err)
	}
	u2, _ := url.Parse("http://example.com/")
	if err := validateHTTPURL(u2, []string{"other.com"}); !errors.Is(err, errHTTPDenied) {
		t.Errorf("denied allowlist = %v", err)
	}
}

func TestEnvLogErrors(t *testing.T) {
	p := testPaths(t)
	cfg := baseConfig("trusted: true\npermissions:\n  - secrets.read\n  - log.write\n")
	writeModule(t, p, "secrets", cfg, `-- OWO
owo.route{method="GET", path="/env", handler=function() return {v=owo.env("X")} end}
owo.route{method="GET", path="/log", handler=function() owo.log("info", "x"); return {} end}
`)
	// Private .env.encrypted as directory -> read error.
	if err := os.MkdirAll(filepath.Join(p.Private, "secrets", ".env.encrypted"), 0o700); err != nil {
		t.Fatal(err)
	}
	r := newTestRuntime(t, p, nil)
	if err := r.Reload(); err != nil {
		t.Fatal(err)
	}
	if resp := invoke(t, r, "GET", "/secrets/env", nil, ""); resp.Status != 500 {
		t.Errorf("env read error status = %d", resp.Status)
	}
	_ = r.Close()
	// Bad secrets key.
	p2 := testPaths(t)
	writeModule(t, p2, "secrets", cfg, `-- OWO
owo.route{method="GET", path="/env", handler=function() return {v=owo.env("X")} end}
`)
	if err := os.MkdirAll(filepath.Join(p2.Private, "secrets"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p2.Private, "secrets", ".env.encrypted"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(p2.Keys)
	if err := os.WriteFile(p2.Keys, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	r2 := newTestRuntime(t, p2, nil)
	if err := r2.Reload(); err != nil {
		t.Fatal(err)
	}
	if resp := invoke(t, r2, "GET", "/secrets/env", nil, ""); resp.Status != 500 {
		t.Errorf("env key error status = %d", resp.Status)
	}
	_ = r2.Close()
	// Log directory is a file -> diaglog write error branch.
	p3 := testPaths(t)
	writeModule(t, p3, "secrets", cfg, `-- OWO
owo.route{method="GET", path="/log", handler=function() owo.log("info", "x"); return {ok=true} end}
`)
	_ = os.RemoveAll(p3.Logs)
	if err := os.WriteFile(p3.Logs, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	r3 := newTestRuntime(t, p3, nil)
	if err := r3.Reload(); err != nil {
		t.Fatal(err)
	}
	if resp := invoke(t, r3, "GET", "/secrets/log", nil, ""); resp.Status != 200 {
		t.Errorf("log error status = %d", resp.Status)
	}
	_ = r3.Close()
}

func TestModuleDBDirectEdges(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "module.db")
	d := newModuleDB(dbPath, "mod", 1<<20, nil)
	if err := d.open(); err != nil {
		t.Fatal(err)
	}
	// Nil contexts cover default context branches.
	if _, err := d.get(nil, "t", "missing"); err != nil {
		t.Error(err)
	}
	if _, err := d.list(nil, "t"); err != nil {
		t.Error(err)
	}
	if _, err := d.insert(nil, "t", map[string]any{"id": "a", "v": "x"}); err != nil {
		t.Error(err)
	}
	if _, err := d.update(nil, "t", "a", map[string]any{"v": "y"}); err != nil {
		t.Error(err)
	}
	if _, err := d.delete(nil, "t", "a"); err != nil {
		t.Error(err)
	}
	// Encode record errors with NaN value.
	if _, err := d.insert(context.Background(), "t", map[string]any{"id": "nan", "v": math.NaN()}); err == nil {
		t.Fatal("expected encode insert error")
	}
	if _, err := d.insert(context.Background(), "t", map[string]any{"id": "a", "v": "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.update(context.Background(), "t", "a", map[string]any{"v": math.NaN()}); err == nil {
		t.Fatal("expected encode update error")
	}
	// List scan error, decode error.
	if _, err := d.db.Exec(`DROP TABLE _owo_records; CREATE TABLE _owo_records (table_name TEXT, id TEXT, payload TEXT, created_at TEXT, updated_at TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec(`INSERT INTO _owo_records VALUES ('t', NULL, '{}', '', '')`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.list(context.Background(), "t"); err == nil {
		t.Fatal("expected list scan error")
	}
	if _, err := d.db.Exec(`DELETE FROM _owo_records; INSERT INTO _owo_records VALUES ('t', 'id', 'bad-json', '', '')`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.list(context.Background(), "t"); err == nil {
		t.Fatal("expected decode error")
	}
	// Closed underlying DB error branches.
	_ = d.db.Close()
	if _, err := d.get(context.Background(), "t", "a"); err == nil {
		t.Fatal("expected get error")
	}
	if _, err := d.list(context.Background(), "t"); err == nil {
		t.Fatal("expected list error")
	}
	if _, err := d.insert(context.Background(), "t", map[string]any{"id": "a"}); err == nil {
		t.Fatal("expected insert error")
	}
	if _, err := d.update(context.Background(), "t", "a", map[string]any{}); err == nil {
		t.Fatal("expected update select error")
	}
	if _, err := d.delete(context.Background(), "t", "a"); err == nil {
		t.Fatal("expected delete error")
	}
	_ = d.close()
	// Open error branches: DB path is an invalid directory-ish path / conflicting schema.
	bad := newModuleDB(filepath.Join(dir, "bad.db"), "bad", 1<<20, nil)
	bad.db = nil
	if err := os.WriteFile(filepath.Join(dir, "bad.db"), []byte("not sqlite"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := bad.open(); err == nil {
		t.Fatal("expected open error on corrupt db")
	}
	if _, err := bad.get(context.Background(), "t", "a"); err == nil {
		t.Fatal("expected get open error")
	}
	if _, err := bad.list(context.Background(), "t"); err == nil {
		t.Fatal("expected list open error")
	}
	if _, err := bad.insert(context.Background(), "t", map[string]any{"id": "a"}); err == nil {
		t.Fatal("expected insert open error")
	}
	if _, err := bad.update(context.Background(), "t", "a", map[string]any{}); err == nil {
		t.Fatal("expected update open error")
	}
	if _, err := bad.delete(context.Background(), "t", "a"); err == nil {
		t.Fatal("expected delete open error")
	}
	// Quota stat non-notexist error.
	q := newModuleDB(filepath.Join(dir, "missing", "\x00"), "q", 1, nil)
	if err := q.checkQuota(); err == nil {
		t.Fatal("expected quota stat error")
	}
	// migrateV1 direct error.
	closed, _ := sql.Open("sqlite", filepath.Join(dir, "closed.db"))
	_ = closed.Close()
	if err := migrateV1(closed); err == nil {
		t.Fatal("expected migrate error")
	}
	// rand failure.
	oldRand := randRead
	randRead = func([]byte) (int, error) { return 0, errors.New("rand") }
	d2 := newModuleDB(filepath.Join(dir, "r.db"), "r", 1<<20, nil)
	if _, err := d2.insert(context.Background(), "t", map[string]any{}); err == nil {
		t.Fatal("expected rand error")
	}
	randRead = oldRand
	_ = d2.close()
	// nil now default.
	d3 := newModuleDB(filepath.Join(dir, "now.db"), "n", 0, nil)
	if d3.now().IsZero() {
		t.Fatal("nil now not defaulted")
	}
}

func TestInvokeHelpersCoverage(t *testing.T) {
	L := lua.NewState()
	defer L.Close()
	if _, ok := numberOf(math.NaN()); ok {
		t.Fatal("NaN should fail numberOf")
	}
	if _, ok := numberOf(math.Inf(1)); ok {
		t.Fatal("Inf should fail numberOf")
	}
	if jsonEqual(1, "1") {
		t.Fatal("jsonEqual mismatched")
	}
	if reflectEqual(struct{}{}, 1) {
		t.Fatal("reflectEqual default")
	}
	// parseParam errors.
	tbl := L.NewTable()
	tbl.RawSet(lua.LNumber(1), lua.LString("x"))
	if _, err := parseParam("p", tbl); err == nil {
		t.Fatal("expected non-string key error")
	}
	tbl2 := L.NewTable()
	tbl2.RawSetString("type", L.NewFunction(func(*lua.LState) int { return 0 }))
	if _, err := parseParam("p", tbl2); err == nil {
		t.Fatal("expected luaToGo error in param")
	}
	// Early-return branch in parseParam ForEach: invalid key first then another entry.
	tbl3 := L.NewTable()
	tbl3.RawSet(lua.LNumber(2), lua.LString("y"))
	tbl3.RawSet(lua.LNumber(1), lua.LString("x"))
	if _, err := parseParam("p", tbl3); err == nil {
		t.Fatal("expected parseParam error")
	}
	// declareRoute errors and early returns.
	m := &module{scope: "s", routeKeys: map[string]bool{}}
	badRoute := L.NewTable()
	badRoute.RawSet(lua.LNumber(1), lua.LString("x"))
	badRoute.RawSet(lua.LNumber(2), lua.LString("y"))
	if err := declareRoute(m, badRoute); err == nil {
		t.Fatal("expected route key error")
	}
	// params multi-entry early return and parseParam error.
	routeTbl := luaTable(t, L, `{method="GET", path="/x", params={[1]=1,[2]=2}, handler=function() end}`)
	if err := declareRoute(m, routeTbl); err == nil {
		t.Fatal("expected params early error")
	}
	// responses multi-entry early return; empty response requires description/schema.
	routeTbl2 := luaTable(t, L, `{method="GET", path="/x", responses={[1]=1,[2]=2}, handler=function() end}`)
	if err := declareRoute(m, routeTbl2); err == nil {
		t.Fatal("expected responses error")
	}
	routeTbl3 := luaTable(t, L, `{method="GET", path="/x", responses={["201"]={}}, handler=function() end}`)
	if err := declareRoute(m, routeTbl3); err == nil {
		t.Fatal("expected empty response error")
	}
	// response fields early return with two invalid fields.
	routeTbl4 := luaTable(t, L, `{method="GET", path="/x", responses={[200]={[1]=1,[2]=2}}, handler=function() end}`)
	if err := declareRoute(m, routeTbl4); err == nil {
		t.Fatal("expected response field error")
	}
	if err := domain.ValidateRequestPath("/"); err != nil {
		t.Fatalf("root path: %v", err)
	}
	if got := splitPath("/"); got != nil {
		t.Fatalf("splitPath root = %v", got)
	}
	rt := &route{segments: []pathSeg{{literal: "s"}, {param: "id"}}}
	if _, ok := matchRoutePath(rt, "/s/"); ok {
		t.Fatal("empty param should not match")
	}
	if v, err := coerceParam("boolean", "false"); err != nil || v != false {
		t.Fatalf("coerce false = %v %v", v, err)
	}
	if _, err := coerceParam("object", "x"); err == nil {
		t.Fatal("expected unsupported param type")
	}
	tc := newExecContext(nil, Limits{RequestTimeout: time.Second, MaxInstructions: 100000})
	_ = tc.Context
	tc.Close()
	// New with nil logger and close twice.
	r := New(Options{Paths: layout.Paths{Root: t.TempDir(), Uploads: t.TempDir(), Data: t.TempDir(), Logs: t.TempDir(), Private: t.TempDir(), Keys: t.TempDir()}})
	m2 := &module{scope: "x", rt: r, routeKeys: map[string]bool{}}
	if err := m2.close(); err != nil {
		t.Fatal(err)
	}
	if err := m2.close(); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestModuleRuntimeBranches(t *testing.T) {
	p := testPaths(t)
	// .git dir and plain file in uploads.
	if err := os.MkdirAll(filepath.Join(p.Uploads, ".git", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Uploads, "root.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Module with missing config.yaml and one with missing index.lua.
	if err := os.MkdirAll(filepath.Join(p.Uploads, "missingcfg", ".meta"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeModule(t, p, "missinglua", baseConfig(""), "")
	// Unknown permission.
	writeModule(t, p, "badperm2", baseConfig("permissions:\n  - unknown.perm\n"), "-- OWO")
	// Invalid manifest and syntax error in lua.
	writeModule(t, p, "badcfg", "type: server\n", "-- OWO")
	writeModule(t, p, "badlua", baseConfig(""), "-- OWO\nthis is not valid lua !!!")
	// Owner params value and route metadata.
	writeModule(t, p, "params", baseConfig(`permissions:
  - db.read
params:
  greeting:
    type: string
    default: "hi"
    value: "owner"
  limit:
    type: integer
    default: 5
`), `-- OWO
local t = owo.db.table("notes")
owo.route{method="GET", path="/p/{id}", summary="S", description="D", tags={"t"},
  params={id={type="string", required=true, description="ident"}},
  responses={ default={schema={type="object"}}, [201]={schema={type="object"}}, [599]={schema={type="object"}} },
  handler=function(req) return {id=req.params.id} end}
owo.route{method="GET", path="/nan", handler=function() return {x=0/0} end}
owo.route{method="GET", path="/marker", handler=function() return {__owo_error=true, status=99, message="bad"} end}
`)
	r := newTestRuntime(t, p, nil)
	if err := r.Reload(); err != nil {
		t.Fatal(err)
	}
	if r.ModuleError("missingcfg") == "" || r.ModuleError("missinglua") == "" || r.ModuleError("badcfg") == "" || r.ModuleError("badperm2") == "" || r.ModuleError("badlua") == "" {
		t.Fatalf("errors: %q %q %q %q %q", r.ModuleError("missingcfg"), r.ModuleError("missinglua"), r.ModuleError("badcfg"), r.ModuleError("badperm2"), r.ModuleError("badlua"))
	}
	if resp := invoke(t, r, "GET", "/params/p/abc", nil, ""); resp.Status != 200 {
		t.Fatalf("params route = %d %s", resp.Status, resp.Body)
	}
	if resp := invoke(t, r, "GET", "/params/nan", nil, ""); resp.Status != 500 {
		t.Fatalf("nan route = %d %s", resp.Status, resp.Body)
	}
	if resp := invoke(t, r, "GET", "/params/marker", nil, ""); resp.Status != 500 {
		t.Fatalf("marker route = %d %s", resp.Status, resp.Body)
	}
	part := r.OpenAPIPart()
	buf, _ := json.Marshal(part)
	text := string(buf)
	for _, want := range []string{`"description":"D"`, `"description":"ident"`, `"201"`, `"599"`, `"Response"`} {
		if !strings.Contains(text, want) {
			t.Errorf("openapi missing %s: %s", want, text)
		}
	}
	// Closed module paths.
	m := r.mods["params"]
	m.mu.Lock()
	m.closed = true
	m.mu.Unlock()
	if resp := invoke(t, r, "GET", "/params/p/abc", nil, ""); resp.Status != 0 && resp.Status != 500 {
		t.Fatalf("closed invoke status = %d", resp.Status)
	}
	if err := r.DispatchEvent(context.Background(), "params", "x", "id", nil); err == nil {
		t.Fatal("expected closed dispatch error")
	}
	_ = r.Close()
	// Root .meta reserved branch and logger nil path already covered above.
	rootMeta := testPaths(t)
	if err := os.MkdirAll(filepath.Join(rootMeta.Uploads, ".meta"), 0o755); err != nil {
		t.Fatal(err)
	}
	rr := newTestRuntime(t, rootMeta, nil)
	if err := rr.Reload(); err != nil {
		t.Fatal(err)
	}
	if rr.ModuleError("") == "" {
		t.Fatal("expected root meta error")
	}
	_ = rr.Close()
}

func TestDBOpenMigrationAndUpdateErrors(t *testing.T) {
	dir := t.TempDir()
	// Corrupt schema with user_version 0 makes migrateV1 fail inside open.
	dbPath := filepath.Join(dir, "mig.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE _owo_meta (key TEXT PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	d := newModuleDB(dbPath, "m", 1<<20, nil)
	if err := d.open(); err == nil {
		t.Fatal("expected migrate error in open")
	}
	// Update checkQuota error, decode error, and Exec error via trigger.
	d2 := newModuleDB(filepath.Join(dir, "u.db"), "u", 1<<20, nil)
	if _, err := d2.insert(context.Background(), "t", map[string]any{"id": "a", "v": "long-value"}); err != nil {
		t.Fatal(err)
	}
	d2.maxBytes = 1
	if _, err := d2.update(context.Background(), "t", "a", map[string]any{"v": "x"}); err == nil {
		t.Fatal("expected update quota error")
	}
	d2.maxBytes = 1 << 20
	if _, err := d2.db.Exec(`UPDATE _owo_records SET payload = 'bad-json' WHERE id = 'a'`); err != nil {
		t.Fatal(err)
	}
	if _, err := d2.update(context.Background(), "t", "a", map[string]any{"v": "x"}); err == nil {
		t.Fatal("expected update decode error")
	}
	if _, err := d2.db.Exec(`UPDATE _owo_records SET payload = '{"id":"a"}' WHERE id = 'a'`); err != nil {
		t.Fatal(err)
	}
	if _, err := d2.db.Exec(`CREATE TRIGGER block_update BEFORE UPDATE ON _owo_records BEGIN SELECT RAISE(ABORT, 'no'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := d2.update(context.Background(), "t", "a", map[string]any{"v": "x"}); err == nil {
		t.Fatal("expected update exec error")
	}
	_ = d2.close()
	// New with nil logger and no uploads root.
	_ = New(Options{Paths: layout.Paths{Root: t.TempDir(), Uploads: filepath.Join(t.TempDir(), "nope")}})
}

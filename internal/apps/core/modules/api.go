package modules

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	lua "github.com/yuin/gopher-lua"
	_ "modernc.org/sqlite"

	"github.com/iwwwanow/owo/internal/packages/diaglog"
	"github.com/iwwwanow/owo/internal/packages/keystore"
	"github.com/iwwwanow/owo/internal/packages/secretbox"
	_ "modernc.org/sqlite"
)

func buildAPI(L *lua.LState, m *module) *lua.LTable {
	api := L.NewTable()
	api.RawSetString("route", L.NewFunction(m.apiRoute))
	api.RawSetString("error", L.NewFunction(apiError))
	api.RawSetString("db", tableWith(L, map[string]lua.LGFunction{"table": m.apiDBTable}))
	api.RawSetString("config", tableWith(L, map[string]lua.LGFunction{"get": m.apiConfigGet}))
	api.RawSetString("env", L.NewFunction(m.apiEnv))
	api.RawSetString("log", L.NewFunction(m.apiLog))
	api.RawSetString("http", tableWith(L, map[string]lua.LGFunction{"request": m.apiHTTPRequest}))
	api.RawSetString("events", tableWith(L, map[string]lua.LGFunction{
		"on":   m.apiEventsOn,
		"emit": m.apiEventsEmit,
	}))
	return api
}

func tableWith(L *lua.LState, fields map[string]lua.LGFunction) *lua.LTable {
	tbl := L.NewTable()
	for name, fn := range fields {
		tbl.RawSetString(name, L.NewFunction(fn))
	}
	return tbl
}

func (m *module) requirePerm(_ *lua.LState, perm string) bool {
	return m.granted[perm]
}

func luaFail(L *lua.LState, format string, args ...any) int {
	L.RaiseError(format, args...)
	select {}
}

func (m *module) eventAllowed(name string) bool {
	for _, event := range m.manifest.Events {
		if event == name {
			return true
		}
	}
	return false
}

func (m *module) apiRoute(L *lua.LState) int {
	tbl := L.CheckTable(1)
	if err := declareRoute(m, tbl); err != nil {
		return luaFail(L, "%s", err.Error())
	}
	return 0
}

func apiError(L *lua.LState) int {
	statusVal, ok := L.Get(1).(lua.LNumber)
	if !ok {
		return luaFail(L, "invalid error status")
	}
	status := int(float64(statusVal))
	if status < 100 || status > 599 {
		return luaFail(L, "invalid error status")
	}
	message := "error"
	if msg, ok := L.Get(2).(lua.LString); ok && string(msg) != "" {
		message = string(msg)
	}
	tbl := L.NewTable()
	tbl.RawSetString("__owo_error", lua.LTrue)
	tbl.RawSetString("status", lua.LNumber(status))
	tbl.RawSetString("message", lua.LString(message))
	L.Push(tbl)
	return 1
}

func (m *module) apiConfigGet(L *lua.LState) int {
	name := L.CheckString(1)
	value, ok := m.params[name]
	if !ok {
		L.Push(lua.LNil)
		return 1
	}
	L.Push(goToLua(L, value))
	return 1
}

func (m *module) apiEnv(L *lua.LState) int {
	if !m.requirePerm(L, "secrets.read") {
		return luaFail(L, "permission denied: %s", "secrets.read")
	}
	name := L.CheckString(1)
	value, found, err := m.readEnv(name)
	if err != nil {
		m.rt.reportError(m.scope, "env_error", "secrets unavailable: "+err.Error())
		return luaFail(L, "secrets unavailable")
	}
	if !found {
		L.Push(lua.LNil)
		return 1
	}
	L.Push(lua.LString(value))
	return 1
}

func (m *module) readEnv(name string) (string, bool, error) {
	path := filepath.Join(m.rt.opts.Paths.Private, filepath.FromSlash(m.scope), ".env.encrypted")
	sealed, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read encrypted env: %w", err)
	}
	key, err := keystore.New(m.rt.opts.Paths.Keys).EnsureKey("secrets")
	if err != nil {
		return "", false, fmt.Errorf("secrets key: %w", err)
	}
	plain, err := secretbox.Open(key, sealed, []byte(m.scope))
	if err != nil {
		plain, err = secretbox.Open(key, sealed, []byte(m.scope+"/.env"))
		if err != nil {
			return "", false, errors.New("decrypt failed")
		}
	}
	value, found := parseEnv(plain, name)
	return value, found, nil
}

func parseEnv(data []byte, name string) (string, bool) {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		value := strings.TrimSpace(line[idx+1:])
		if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
			value = value[1 : len(value)-1]
		}
		if key == name {
			return value, true
		}
	}
	return "", false
}

func (m *module) apiLog(L *lua.LState) int {
	if !m.requirePerm(L, "log.write") {
		return luaFail(L, "permission denied: %s", "log.write")
	}
	level := L.CheckString(1)
	message := L.CheckString(2)
	if err := diaglog.Write(m.rt.opts.Paths.Logs, m.scope, "module", map[string]any{
		"level":   level,
		"message": message,
	}); err != nil {
		m.rt.logger.Error("module log write failed", "scope", m.scope, "error", err)
	}
	return 0
}

var allowedHTTPMethods = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "HEAD": true,
}

var (
	errHTTPDenied    = errors.New("http request denied")
	errHTTPInvalid   = errors.New("invalid http request")
	errHTTPTransport = errors.New("http transport failure")
	errHTTPTooLarge  = errors.New("http response too large")
)

func (m *module) apiHTTPRequest(L *lua.LState) int {
	if !m.requirePerm(L, "http.request") {
		return luaFail(L, "permission denied: %s", "http.request")
	}
	tbl := L.CheckTable(1)
	specVal, err := luaToGo(tbl)
	if err != nil {
		return luaFail(L, "invalid http request")
	}
	spec, ok := specVal.(map[string]any)
	if !ok {
		return luaFail(L, "invalid http request")
	}
	for key := range spec {
		switch key {
		case "method", "url", "headers", "body", "timeout":
		default:
			return luaFail(L, "invalid http request")
		}
	}
	ctx := m.execCtx
	if ctx == nil {
		ctx = context.Background()
	}
	status, body, _, err := m.rt.httpRequest(ctx, m.owner.HTTP.Allowlist, spec)
	if err != nil {
		return luaFail(L, "%s", err.Error())
	}
	resp := L.NewTable()
	resp.RawSetString("status", lua.LNumber(status))
	resp.RawSetString("body", lua.LString(body))
	L.Push(resp)
	return 1
}

func (r *Runtime) httpRequest(parent context.Context, allowlist []string, spec map[string]any) (int, string, map[string]string, error) {
	method := "GET"
	if v, ok := spec["method"]; ok && v != nil {
		s, ok := v.(string)
		if !ok {
			return 0, "", nil, errHTTPInvalid
		}
		method = strings.ToUpper(s)
	}
	if !allowedHTTPMethods[method] {
		return 0, "", nil, errHTTPInvalid
	}
	rawURL, ok := spec["url"].(string)
	if !ok || rawURL == "" {
		return 0, "", nil, errHTTPInvalid
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return 0, "", nil, errHTTPInvalid
	}
	if err := validateHTTPURL(u, allowlist); err != nil {
		return 0, "", nil, err
	}
	var bodyReader io.Reader
	if v, ok := spec["body"]; ok && v != nil {
		s, ok := v.(string)
		if !ok || len(s) > r.limits.MaxRequestBytes {
			return 0, "", nil, errHTTPInvalid
		}
		bodyReader = strings.NewReader(s)
	}
	var headers map[string]string
	if v, ok := spec["headers"]; ok && v != nil {
		mp, ok := v.(map[string]any)
		if !ok {
			return 0, "", nil, errHTTPInvalid
		}
		headers = make(map[string]string, len(mp))
		for k, hv := range mp {
			s, ok := hv.(string)
			if !ok {
				return 0, "", nil, errHTTPInvalid
			}
			headers[k] = s
		}
	}
	timeout := r.limits.HTTPTimeout
	if v, ok := spec["timeout"]; ok && v != nil {
		seconds, ok := numberOf(v)
		if !ok || seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
			return 0, "", nil, errHTTPInvalid
		}
		d := time.Duration(seconds * float64(time.Second))
		if d > 0 && d < timeout {
			timeout = d
		}
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, method, u.String(), bodyReader)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := *r.httpClient
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errHTTPDenied
		}
		return validateHTTPURL(next.URL, allowlist)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", nil, errHTTPTransport
	}
	defer resp.Body.Close()
	limit := r.limits.MaxHTTPBytes
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return 0, "", nil, errHTTPTransport
	}
	if int64(len(data)) > limit {
		return 0, "", nil, errHTTPTooLarge
	}
	respHeaders := make(map[string]string, len(resp.Header))
	for k, vals := range resp.Header {
		respHeaders[k] = strings.Join(vals, ", ")
	}
	return resp.StatusCode, string(data), respHeaders, nil
}

func validateHTTPURL(u *url.URL, allowlist []string) error {
	if u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return errHTTPInvalid
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return errHTTPInvalid
	}
	if len(allowlist) == 0 {
		return errHTTPDenied
	}
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	for _, entry := range allowlist {
		entryHost, entryPort := splitAllowlist(entry)
		if strings.ToLower(entryHost) != host {
			continue
		}
		if entryPort == "" || entryPort == port {
			return nil
		}
	}
	return errHTTPDenied
}

func splitAllowlist(entry string) (string, string) {
	if strings.HasPrefix(entry, "[") {
		if end := strings.Index(entry, "]"); end > 0 {
			host := entry[1:end]
			rest := entry[end+1:]
			if strings.HasPrefix(rest, ":") {
				return host, rest[1:]
			}
			return host, ""
		}
	}
	if strings.Count(entry, ":") == 1 {
		idx := strings.IndexByte(entry, ':')
		return entry[:idx], entry[idx+1:]
	}
	return entry, ""
}

func (m *module) apiEventsOn(L *lua.LState) int {
	if !m.requirePerm(L, "events.subscribe") {
		return luaFail(L, "permission denied: %s", "events.subscribe")
	}
	name := L.CheckString(1)
	fn, ok := L.Get(2).(*lua.LFunction)
	if !ok {
		return luaFail(L, "event handler must be a function")
	}
	if !m.eventAllowed(name) {
		return luaFail(L, "event is not declared: %s", name)
	}
	m.eventHandlers[name] = append(m.eventHandlers[name], fn)
	L.Push(lua.LTrue)
	return 1
}

func (m *module) apiEventsEmit(L *lua.LState) int {
	if !m.requirePerm(L, "events.emit") {
		return luaFail(L, "permission denied: %s", "events.emit")
	}
	name := L.CheckString(1)
	if !m.eventAllowed(name) {
		return luaFail(L, "event is not declared: %s", name)
	}
	payload := map[string]any{}
	if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
		tbl := L.CheckTable(2)
		val, err := luaToGo(tbl)
		if err != nil {
			return luaFail(L, "invalid event payload")
		}
		mp, ok := val.(map[string]any)
		if !ok {
			return luaFail(L, "event payload must be an object")
		}
		payload = mp
	}
	if m.rt.opts.Events == nil {
		return luaFail(L, "events sink is not configured")
	}
	if err := m.rt.opts.Events.Emit(name, payload); err != nil {
		m.rt.logger.Error("event emit failed", "scope", m.scope, "event", name, "error", err)
		return luaFail(L, "event emit failed")
	}
	L.Push(lua.LTrue)
	return 1
}

var tableNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func (m *module) apiDBTable(L *lua.LState) int {
	name := L.CheckString(1)
	if !tableNamePattern.MatchString(name) {
		return luaFail(L, "invalid table name")
	}
	tbl := L.NewTable()
	for _, op := range []string{"get", "list", "insert", "update", "delete"} {
		opName := op
		tbl.RawSetString(opName, L.NewFunction(func(L *lua.LState) int {
			return m.dbOp(L, name, opName)
		}))
	}
	L.Push(tbl)
	return 1
}

func (m *module) dbOp(L *lua.LState, table, op string) int {
	ctx := m.execCtx
	if ctx == nil {
		ctx = context.Background()
	}
	switch op {
	case "get":
		if !m.requirePerm(L, "db.read") {
			return luaFail(L, "permission denied: %s", "db.read")
		}
		id := L.CheckString(1)
		rec, err := m.db.get(ctx, table, id)
		if err != nil {
			return m.dbFail(L, err)
		}
		if rec == nil {
			L.Push(lua.LNil)
			return 1
		}
		L.Push(goToLua(L, rec))
		return 1
	case "list":
		if !m.requirePerm(L, "db.read") {
			return luaFail(L, "permission denied: %s", "db.read")
		}
		recs, err := m.db.list(ctx, table)
		if err != nil {
			return m.dbFail(L, err)
		}
		arr := make([]any, len(recs))
		for i, rec := range recs {
			arr[i] = rec
		}
		L.Push(goToLua(L, arr))
		return 1
	case "insert":
		if !m.requirePerm(L, "db.write") {
			return luaFail(L, "permission denied: %s", "db.write")
		}
		tbl := L.CheckTable(1)
		val, err := luaToGo(tbl)
		if err != nil {
			return luaFail(L, "invalid record")
		}
		rec, ok := val.(map[string]any)
		if !ok {
			return luaFail(L, "record must be an object")
		}
		out, err := m.db.insert(ctx, table, rec)
		if err != nil {
			return m.dbFail(L, err)
		}
		L.Push(goToLua(L, out))
		return 1
	case "update":
		if !m.requirePerm(L, "db.write") {
			return luaFail(L, "permission denied: %s", "db.write")
		}
		id := L.CheckString(1)
		tbl := L.CheckTable(2)
		val, err := luaToGo(tbl)
		if err != nil {
			return luaFail(L, "invalid patch")
		}
		patch, ok := val.(map[string]any)
		if !ok {
			return luaFail(L, "patch must be an object")
		}
		out, err := m.db.update(ctx, table, id, patch)
		if err != nil {
			return m.dbFail(L, err)
		}
		if out == nil {
			L.Push(lua.LNil)
			return 1
		}
		L.Push(goToLua(L, out))
		return 1
	case "delete":
		if !m.requirePerm(L, "db.write") {
			return luaFail(L, "permission denied: %s", "db.write")
		}
		id := L.CheckString(1)
		deleted, err := m.db.delete(ctx, table, id)
		if err != nil {
			return m.dbFail(L, err)
		}
		L.Push(lua.LBool(deleted))
		return 1
	}
	return luaFail(L, "unknown database operation")
}

func (m *module) dbFail(L *lua.LState, err error) int {
	m.rt.reportError(m.scope, "db_error", err.Error())
	if errors.Is(err, errDataQuota) {
		return luaFail(L, "data quota exceeded")
	}
	return luaFail(L, "database error")
}

func luaToGo(lv lua.LValue) (any, error) {
	return luaToGoDepth(lv, 0)
}

func luaToGoDepth(lv lua.LValue, depth int) (any, error) {
	if depth > 32 {
		return nil, errors.New("table nesting too deep")
	}
	if lv == lua.LNil {
		return nil, nil
	}
	switch v := lv.(type) {
	case lua.LBool:
		return bool(v), nil
	case lua.LString:
		return string(v), nil
	case lua.LNumber:
		return float64(v), nil
	case *lua.LTable:
		var keys []lua.LValue
		var vals []lua.LValue
		v.ForEach(func(k, val lua.LValue) {
			keys = append(keys, k)
			vals = append(vals, val)
		})
		if len(keys) == 0 {
			return map[string]any{}, nil
		}
		allString := true
		allInt := true
		maxIdx := 0
		for _, k := range keys {
			switch kv := k.(type) {
			case lua.LString:
				allInt = false
			case lua.LNumber:
				allString = false
				f := float64(kv)
				if f != math.Trunc(f) || f < 1 {
					allInt = false
				} else if int(f) > maxIdx {
					maxIdx = int(f)
				}
			default:
				return nil, errors.New("unsupported table key")
			}
		}
		if allString {
			obj := make(map[string]any, len(keys))
			for i, k := range keys {
				val, err := luaToGoDepth(vals[i], depth+1)
				if err != nil {
					return nil, err
				}
				obj[string(k.(lua.LString))] = val
			}
			return obj, nil
		}
		if allInt && maxIdx == len(keys) {
			arr := make([]any, len(keys))
			for i, k := range keys {
				idx := int(float64(k.(lua.LNumber))) - 1
				val, err := luaToGoDepth(vals[i], depth+1)
				if err != nil {
					return nil, err
				}
				arr[idx] = val
			}
			return arr, nil
		}
		return nil, errors.New("mixed table keys are not allowed")
	default:
		return nil, errors.New("unsupported Lua value")
	}
}

func goToLua(L *lua.LState, v any) lua.LValue {
	switch x := v.(type) {
	case nil:
		return lua.LNil
	case bool:
		if x {
			return lua.LTrue
		}
		return lua.LFalse
	case string:
		return lua.LString(x)
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return lua.LNumber(float64(i))
		}
		f, _ := x.Float64()
		return lua.LNumber(f)
	case float64:
		return lua.LNumber(x)
	case float32:
		return lua.LNumber(float64(x))
	case int:
		return lua.LNumber(float64(x))
	case int64:
		return lua.LNumber(float64(x))
	case int32:
		return lua.LNumber(float64(x))
	case []any:
		tbl := L.NewTable()
		for i, item := range x {
			tbl.RawSet(lua.LNumber(i+1), goToLua(L, item))
		}
		return tbl
	case map[string]any:
		tbl := L.NewTable()
		for k, val := range x {
			tbl.RawSetString(k, goToLua(L, val))
		}
		return tbl
	default:
		return lua.LNil
	}
}

var (
	errDataQuota = errors.New("data quota exceeded")
	randRead     = rand.Read
)

type moduleDB struct {
	path     string
	scope    string
	maxBytes int64
	now      func() time.Time
	mu       sync.Mutex
	db       *sql.DB
}

func newModuleDB(path, scope string, maxBytes int64, now func() time.Time) *moduleDB {
	if now == nil {
		now = time.Now
	}
	return &moduleDB{path: path, scope: scope, maxBytes: maxBytes, now: now}
}

const schemaVersion = 1

func (d *moduleDB) open() error {
	if d.db != nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(d.path), 0o700); err != nil {
		return fmt.Errorf("create module data dir: %w", err)
	}
	db, _ := sql.Open("sqlite", d.path)
	cleanup := true
	defer func() {
		if cleanup {
			_ = db.Close()
		}
	}()
	db.SetMaxOpenConns(1)
	for _, pragma := range []string{"PRAGMA busy_timeout = 5000", "PRAGMA journal_mode = WAL"} {
		if _, err := db.Exec(pragma); err != nil {
			return fmt.Errorf("sqlite init: %w", err)
		}
	}
	var version int64
	_ = db.QueryRow("PRAGMA user_version").Scan(&version)
	switch {
	case version == 0:
		if err := migrateV1(db); err != nil {
			return err
		}
	case version == schemaVersion:
	case version > schemaVersion:
		return fmt.Errorf("unsupported module database schema version %d", version)
	default:
		return fmt.Errorf("unsupported module database schema version %d", version)
	}
	d.db = db
	cleanup = false
	return nil
}

func migrateV1(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS _owo_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS _owo_records (table_name TEXT NOT NULL, id TEXT NOT NULL, payload TEXT NOT NULL, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, PRIMARY KEY (table_name, id))`,
		`INSERT OR REPLACE INTO _owo_meta (key, value) VALUES ('schema_version', '1')`,
		fmt.Sprintf("PRAGMA user_version = %d", schemaVersion),
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate module db: %w", err)
		}
	}
	return nil
}

func (d *moduleDB) close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.db == nil {
		return nil
	}
	err := d.db.Close()
	d.db = nil
	return err
}

func (d *moduleDB) checkQuota() error {
	if d.maxBytes <= 0 {
		return nil
	}
	var total int64
	for _, path := range []string{d.path, d.path + "-wal"} {
		info, err := os.Stat(path)
		if err == nil {
			total += info.Size()
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("stat module db: %w", err)
		}
	}
	if total > d.maxBytes {
		return errDataQuota
	}
	return nil
}

func decodeRecord(id, payload string) (map[string]any, error) {
	rec := map[string]any{}
	if err := json.Unmarshal([]byte(payload), &rec); err != nil {
		return nil, fmt.Errorf("decode record: %w", err)
	}
	if _, ok := rec["id"]; !ok {
		rec["id"] = id
	}
	return rec, nil
}

func cloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (d *moduleDB) get(ctx context.Context, table, id string) (map[string]any, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.open(); err != nil {
		return nil, err
	}
	var payload string
	err := d.db.QueryRowContext(ctx, `SELECT payload FROM _owo_records WHERE table_name = ? AND id = ?`, table, id).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("db get: %w", err)
	}
	return decodeRecord(id, payload)
}

func (d *moduleDB) list(ctx context.Context, table string) ([]map[string]any, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.open(); err != nil {
		return nil, err
	}
	rows, err := d.db.QueryContext(ctx, `SELECT id, payload FROM _owo_records WHERE table_name = ? ORDER BY id ASC`, table)
	if err != nil {
		return nil, fmt.Errorf("db list: %w", err)
	}
	defer rows.Close()
	recs := []map[string]any{}
	for rows.Next() {
		var id, payload string
		if err := rows.Scan(&id, &payload); err != nil {
			return nil, fmt.Errorf("db list scan: %w", err)
		}
		rec, err := decodeRecord(id, payload)
		if err != nil {
			return nil, err
		}
		recs = append(recs, rec)
	}
	return recs, nil
}

func (d *moduleDB) insert(ctx context.Context, table string, record map[string]any) (map[string]any, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.open(); err != nil {
		return nil, err
	}
	if err := d.checkQuota(); err != nil {
		return nil, err
	}
	id, _ := record["id"].(string)
	if id == "" {
		if rawID, exists := record["id"]; exists && rawID != nil {
			if _, isString := rawID.(string); !isString {
				return nil, errors.New("record id must be a string")
			}
		}
		buf := make([]byte, 16)
		if _, err := randRead(buf); err != nil {
			return nil, fmt.Errorf("generate id: %w", err)
		}
		id = hex.EncodeToString(buf)
	}
	rec := cloneMap(record)
	rec["id"] = id
	now := d.now().UTC().Format(time.RFC3339Nano)
	rec["created_at"] = now
	payload, err := json.Marshal(rec)
	if err != nil {
		return nil, fmt.Errorf("encode record: %w", err)
	}
	_, err = d.db.ExecContext(ctx, `INSERT INTO _owo_records (table_name, id, payload, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		table, id, string(payload), now, now)
	if err != nil {
		return nil, fmt.Errorf("db insert: %w", err)
	}
	return rec, nil
}

func (d *moduleDB) update(ctx context.Context, table, id string, patch map[string]any) (map[string]any, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.open(); err != nil {
		return nil, err
	}
	if err := d.checkQuota(); err != nil {
		return nil, err
	}
	var payload string
	err := d.db.QueryRowContext(ctx, `SELECT payload FROM _owo_records WHERE table_name = ? AND id = ?`, table, id).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("db update select: %w", err)
	}
	rec, err := decodeRecord(id, payload)
	if err != nil {
		return nil, err
	}
	for k, v := range patch {
		if k == "id" || k == "created_at" {
			continue
		}
		rec[k] = v
	}
	rec["id"] = id
	data, err := json.Marshal(rec)
	if err != nil {
		return nil, fmt.Errorf("encode record: %w", err)
	}
	now := d.now().UTC().Format(time.RFC3339Nano)
	if _, err := d.db.ExecContext(ctx, `UPDATE _owo_records SET payload = ?, updated_at = ? WHERE table_name = ? AND id = ?`,
		string(data), now, table, id); err != nil {
		return nil, fmt.Errorf("db update: %w", err)
	}
	return rec, nil
}

func (d *moduleDB) delete(ctx context.Context, table, id string) (bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.open(); err != nil {
		return false, err
	}
	res, err := d.db.ExecContext(ctx, `DELETE FROM _owo_records WHERE table_name = ? AND id = ?`, table, id)
	if err != nil {
		return false, fmt.Errorf("db delete: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

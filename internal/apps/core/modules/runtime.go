// Package modules implements the in-process Lua server module runtime.
package modules

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	lua "github.com/yuin/gopher-lua"

	"github.com/iwwwanow/owo/internal/packages/diaglog"
	"github.com/iwwwanow/owo/internal/packages/extensions"
	"github.com/iwwwanow/owo/internal/packages/layout"
)

// EventSink receives events emitted by modules.
type EventSink interface {
	Emit(name string, payload map[string]any) error
}

// Limits bounds module execution and resources.
type Limits struct {
	RequestTimeout   time.Duration
	MaxInstructions  int
	MaxRequestBytes  int
	MaxResponseBytes int
	MaxDataBytes     int64
	HTTPTimeout      time.Duration
	MaxHTTPBytes     int64
}

// DefaultLimits returns conservative default module limits.
func DefaultLimits() Limits {
	return Limits{
		RequestTimeout:   5 * time.Second,
		MaxInstructions:  1000000,
		MaxRequestBytes:  1 << 20,
		MaxResponseBytes: 1 << 20,
		MaxDataBytes:     10 << 20,
		HTTPTimeout:      5 * time.Second,
		MaxHTTPBytes:     1 << 20,
	}
}

// Options configures a Runtime.
type Options struct {
	Paths      layout.Paths
	Logger     *slog.Logger
	Events     EventSink
	Now        func() time.Time
	Limits     *Limits
	HTTPClient *http.Client
}

// Runtime manages loaded server modules.
type Runtime struct {
	opts       Options
	limits     Limits
	logger     *slog.Logger
	httpClient *http.Client
	reloadMu   sync.Mutex
	mu         sync.RWMutex
	mods       map[string]*module
	errs       map[string]string
	routes     []*route
}

// New creates a runtime with conservative defaults.
func New(opts Options) *Runtime {
	defaults := DefaultLimits()
	limits := defaults
	if opts.Limits != nil {
		limits = *opts.Limits
		if limits.RequestTimeout <= 0 {
			limits.RequestTimeout = defaults.RequestTimeout
		}
		if limits.MaxInstructions <= 0 {
			limits.MaxInstructions = defaults.MaxInstructions
		}
		if limits.MaxRequestBytes <= 0 {
			limits.MaxRequestBytes = defaults.MaxRequestBytes
		}
		if limits.MaxResponseBytes <= 0 {
			limits.MaxResponseBytes = defaults.MaxResponseBytes
		}
		if limits.MaxDataBytes <= 0 {
			limits.MaxDataBytes = defaults.MaxDataBytes
		}
		if limits.HTTPTimeout <= 0 {
			limits.HTTPTimeout = defaults.HTTPTimeout
		}
		if limits.MaxHTTPBytes <= 0 {
			limits.MaxHTTPBytes = defaults.MaxHTTPBytes
		}
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{}
	}
	return &Runtime{
		opts:       opts,
		limits:     limits,
		logger:     logger,
		httpClient: client,
		mods:       map[string]*module{},
		errs:       map[string]string{},
	}
}

var readModuleFile = os.ReadFile

var permissionCatalog = map[string]bool{
	"db.read":          false,
	"db.write":         false,
	"events.subscribe": false,
	"log.write":        false,
	"http.request":     true,
	"events.emit":      true,
	"secrets.read":     true,
}

type module struct {
	scope         string
	manifest      extensions.Manifest
	owner         extensions.OwnerConfig
	params        map[string]any
	granted       map[string]bool
	state         *lua.LState
	mu            sync.Mutex
	closed        bool
	routes        []*route
	fingerprint   string
	routeKeys     map[string]bool
	eventHandlers map[string][]*lua.LFunction
	db            *moduleDB
	execCtx       context.Context
	rt            *Runtime
}

func (m *module) close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	m.closed = true
	if m.db != nil {
		_ = m.db.close()
	}
	if m.state != nil {
		m.state.Close()
		m.state = nil
	}
	return nil
}

func (m *module) runInit(fn *lua.LFunction) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	tc := newExecContext(context.Background(), m.rt.limits)
	defer tc.Close()
	m.execCtx = tc
	defer func() { m.execCtx = nil }()
	m.state.SetContext(tc)
	defer m.state.SetContext(context.Background())
	if _, err := callLua(m.state, fn); err != nil {
		if ctxErr := tc.err(); ctxErr != nil {
			return fmt.Errorf("module init failed: %w", ctxErr)
		}
		return fmt.Errorf("module init failed: %w", err)
	}
	return nil
}

func validateScope(scope string) error {
	if err := layout.ValidateUploadsPath(scope); err != nil {
		return err
	}
	if scope == "worker.db" || scope == "events.db" {
		return fmt.Errorf("reserved module scope %q", scope)
	}
	if reservedFirstSegments[strings.ToLower(strings.Split(scope, "/")[0])] {
		return fmt.Errorf("reserved module scope %q", scope)
	}
	for _, segment := range strings.Split(scope, "/") {
		if segment == "module.db" {
			return fmt.Errorf("reserved module scope %q", scope)
		}
	}
	return nil
}

func (r *Runtime) reportError(scope, kind, message string) {
	r.logger.Error("module error", "scope", scope, "kind", kind, "message", message)
	if scope == "" {
		return
	}
	_ = diaglog.Write(r.opts.Paths.Logs, scope, "module", map[string]any{
		"level":   "error",
		"kind":    kind,
		"message": message,
	})
}

// Reload scans uploads for server modules and atomically replaces the active set.
func (r *Runtime) Reload() error {
	r.reloadMu.Lock()
	defer r.reloadMu.Unlock()

	root := r.opts.Paths.Uploads
	var scopes []string
	rootMetaReserved := false
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() {
			return nil
		}
		name := d.Name()
		if name == ".owo.tmp" || name == ".git" {
			return fs.SkipDir
		}
		if name == ".meta" {
			rel, _ := filepath.Rel(root, filepath.Dir(p))
			if rel == "." {
				rootMetaReserved = true
				return fs.SkipDir
			}
			scopes = append(scopes, filepath.ToSlash(rel))
			return fs.SkipDir
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("modules: scan uploads: %w", err)
	}
	sort.Strings(scopes)

	newMods := map[string]*module{}
	newErrs := map[string]string{}
	if rootMetaReserved {
		msg := "root .meta directory is reserved"
		newErrs[""] = msg
		r.reportError("", "load_error", msg)
	}
	r.mu.RLock()
	oldMods := make(map[string]*module, len(r.mods))
	for scope, m := range r.mods {
		oldMods[scope] = m
	}
	r.mu.RUnlock()
	kept := map[*module]bool{}
	globalKeys := map[string]string{}
	var routes []*route
	for _, scope := range scopes {
		if err := validateScope(scope); err != nil {
			newErrs[scope] = err.Error()
			r.reportError(scope, "load_error", err.Error())
			continue
		}
		old := oldMods[scope]
		metaDir := filepath.Join(root, filepath.FromSlash(scope), ".meta")
		cfgData, srcData, fingerprint, readErr := readModuleFiles(metaDir)
		var m *module
		var loadErr error
		if readErr == nil && old != nil && old.fingerprint == fingerprint {
			m = old
			kept[old] = true
		} else {
			if readErr != nil {
				loadErr = readErr
			} else {
				m, loadErr = r.loadModule(scope, cfgData, srcData, fingerprint)
			}
			if loadErr != nil {
				newErrs[scope] = loadErr.Error()
				r.reportError(scope, "load_error", loadErr.Error())
				if old != nil {
					m = old
					kept[old] = true
				} else {
					continue
				}
			}
		}
		if m == nil {
			continue
		}
		conflict := ""
		for _, rt := range m.routes {
			key := rt.method + " " + rt.fullPath
			if owner, exists := globalKeys[key]; exists {
				conflict = fmt.Sprintf("route %s %s conflicts with module %q", rt.method, rt.fullPath, owner)
				break
			}
		}
		if conflict != "" {
			if kept[m] {
				delete(kept, m)
			} else {
				_ = m.close()
			}
			newErrs[scope] = conflict
			r.reportError(scope, "load_error", conflict)
			continue
		}
		for _, rt := range m.routes {
			globalKeys[rt.method+" "+rt.fullPath] = scope
			routes = append(routes, rt)
		}
		newMods[scope] = m
	}
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].fullPath != routes[j].fullPath {
			return routes[i].fullPath < routes[j].fullPath
		}
		return routes[i].method < routes[j].method
	})

	r.mu.Lock()
	old := r.mods
	r.mods = newMods
	r.errs = newErrs
	r.routes = routes
	for _, m := range old {
		if !kept[m] {
			_ = m.close()
		}
	}
	r.mu.Unlock()
	return nil
}

func readModuleFiles(metaDir string) ([]byte, []byte, string, error) {
	cfgData, err := readModuleFile(filepath.Join(metaDir, "config.yaml"))
	if err != nil {
		return nil, nil, "", fmt.Errorf("read config.yaml: %w", err)
	}
	srcData, err := readModuleFile(filepath.Join(metaDir, "index.lua"))
	if err != nil {
		return nil, nil, "", fmt.Errorf("read index.lua: %w", err)
	}
	h := sha256.New()
	_, _ = h.Write(cfgData)
	_, _ = h.Write([]byte{0})
	_, _ = h.Write(srcData)
	return cfgData, srcData, fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (r *Runtime) loadModule(scope string, cfgData, srcData []byte, fingerprint string) (*module, error) {
	uploads := r.opts.Paths.Uploads
	parsed, err := extensions.ParseConfig(cfgData)
	if err != nil {
		return nil, err
	}
	if parsed.Manifest.Type != extensions.TypeServer {
		return nil, fmt.Errorf("module %q is not a server extension", parsed.Manifest.Name)
	}
	if !parsed.Owner.Enabled {
		return nil, nil
	}
	if err := extensions.CheckExtensionMarker(uploads, scope, extensions.TypeServer); err != nil {
		return nil, err
	}
	granted := map[string]bool{}
	for _, perm := range parsed.Manifest.Permissions {
		needsTrust, known := permissionCatalog[perm]
		if !known {
			return nil, fmt.Errorf("unknown permission %q", perm)
		}
		if needsTrust && !parsed.Owner.Trusted {
			continue
		}
		granted[perm] = true
	}
	params := map[string]any{}
	for name, spec := range parsed.Manifest.Params {
		if value, ok := parsed.Owner.Params[name]; ok {
			params[name] = value
		} else if spec.HasDefault {
			params[name] = spec.Default
		}
	}
	dataDir, _ := r.opts.Paths.ModuleData(scope)
	m := &module{
		scope:         scope,
		manifest:      parsed.Manifest,
		owner:         parsed.Owner,
		params:        params,
		granted:       granted,
		fingerprint:   fingerprint,
		routeKeys:     map[string]bool{},
		eventHandlers: map[string][]*lua.LFunction{},
		rt:            r,
	}
	m.db = newModuleDB(filepath.Join(dataDir, "module.db"), scope, r.limits.MaxDataBytes, r.opts.Now)
	state := r.newSandbox(m)
	m.state = state
	fn, err := state.LoadString(string(srcData))
	if err != nil {
		_ = m.close()
		return nil, fmt.Errorf("load index.lua: %w", err)
	}
	if err := m.runInit(fn); err != nil {
		_ = m.close()
		return nil, err
	}
	return m, nil
}

func (r *Runtime) newSandbox(m *module) *lua.LState {
	L := lua.NewState()
	for _, name := range []string{"os", "io", "package", "debug", "channel", "coroutine"} {
		L.SetGlobal(name, lua.LNil)
	}
	for _, name := range []string{
		"loadfile", "dofile", "load", "loadstring", "require", "collectgarbage",
		"print", "getfenv", "setfenv", "module", "newproxy",
	} {
		L.SetGlobal(name, lua.LNil)
	}
	if s := L.GetGlobal("string"); s != lua.LNil {
		if tbl, ok := s.(*lua.LTable); ok {
			tbl.RawSetString("dump", lua.LNil)
		}
	}
	L.SetGlobal("owo", buildAPI(L, m))
	return L
}

// Close closes all active modules and their Lua states and databases.
func (r *Runtime) Close() error {
	r.reloadMu.Lock()
	defer r.reloadMu.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	for scope, m := range r.mods {
		_ = m.close()
		delete(r.mods, scope)
	}
	r.routes = nil
	r.errs = map[string]string{}
	return nil
}

// ModuleError returns the load error for a scope, if any.
func (r *Runtime) ModuleError(scope string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.errs[scope]
}

// DispatchEvent invokes subscribed handlers for an event on a module.
func (r *Runtime) DispatchEvent(ctx context.Context, scope, name, eventID string, payload map[string]any) error {
	if err := validateScope(scope); err != nil {
		return err
	}
	if name == "" {
		return errors.New("empty event name")
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.mods[scope]
	if !ok {
		return fmt.Errorf("module %q is not loaded", scope)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.state == nil {
		return fmt.Errorf("module %q is closed", scope)
	}
	handlers := m.eventHandlers[name]
	if len(handlers) == 0 {
		return fmt.Errorf("event %q is not subscribed", name)
	}
	if payload == nil {
		payload = map[string]any{}
	}
	if !eventInScope(m.scope, m.manifest.Scope.Children, name, payload) {
		return nil
	}
	eventTbl := m.state.NewTable()
	eventTbl.RawSetString("id", lua.LString(eventID))
	eventTbl.RawSetString("name", lua.LString(name))
	eventTbl.RawSetString("payload", goToLua(m.state, payload))
	for _, handler := range handlers {
		tc := newExecContext(ctx, r.limits)
		m.execCtx = tc
		m.state.SetContext(tc)
		_, err := callLua(m.state, handler, eventTbl)
		execErr := tc.err()
		m.state.SetContext(context.Background())
		m.execCtx = nil
		tc.Close()
		if err != nil {
			r.reportError(scope, "event_error", "event handler failed: "+err.Error())
			if execErr != nil {
				return fmt.Errorf("event %q: %w", name, execErr)
			}
			return fmt.Errorf("event %q: handler failed", name)
		}
	}
	return nil
}

func eventInScope(scope string, children bool, name string, payload map[string]any) bool {
	if name != "resource.changed" && name != "resource.deleted" {
		return true
	}
	raw, ok := payload["path"].(string)
	if !ok || raw == "" {
		return true
	}
	if raw == scope {
		return true
	}
	return children && strings.HasPrefix(raw, scope+"/")
}

// OpenAPIPart returns the OpenAPI 3.1 path fragment for active modules.
func (r *Runtime) OpenAPIPart() map[string]any {
	r.mu.RLock()
	defer r.mu.RUnlock()
	paths := map[string]any{}
	for _, rt := range r.routes {
		item, ok := paths[rt.fullPath].(map[string]any)
		if !ok {
			item = map[string]any{}
			paths[rt.fullPath] = item
		}
		op := map[string]any{
			"summary": rt.summary,
		}
		if rt.description != "" {
			op["description"] = rt.description
		}
		tags := rt.tags
		if tags == nil {
			tags = []string{}
		}
		op["tags"] = tags
		params := make([]any, 0, len(rt.params))
		for _, p := range rt.params {
			pm := map[string]any{
				"name":     p.name,
				"in":       p.in,
				"required": p.required,
				"schema":   p.schema.raw,
			}
			if p.description != "" {
				pm["description"] = p.description
			}
			params = append(params, pm)
		}
		op["parameters"] = params
		if rt.body != nil {
			op["requestBody"] = map[string]any{
				"required": true,
				"content": map[string]any{
					"application/json": map[string]any{"schema": rt.body.raw},
				},
			}
		}
		responses := map[string]any{}
		codes := make([]string, 0, len(rt.responses))
		for code := range rt.responses {
			codes = append(codes, code)
		}
		sort.Strings(codes)
		for _, code := range codes {
			decl := rt.responses[code]
			resp := map[string]any{}
			if decl.description != "" {
				resp["description"] = decl.description
			} else if code == "default" {
				resp["description"] = "Default response"
			} else if n, err := strconv.Atoi(code); err == nil && http.StatusText(n) != "" {
				resp["description"] = http.StatusText(n)
			} else {
				resp["description"] = "Response"
			}
			if decl.schema != nil {
				resp["content"] = map[string]any{
					"application/json": map[string]any{"schema": decl.schema.raw},
				}
			}
			responses[code] = resp
		}
		op["responses"] = responses
		item[strings.ToLower(rt.method)] = op
	}
	return map[string]any{"paths": paths}
}

var errInstructionLimit = errors.New("instruction limit exceeded")

type tickContext struct {
	context.Context
	cancel   context.CancelFunc
	limit    int64
	count    atomic.Int64
	done     chan struct{}
	stop     chan struct{}
	once     sync.Once
	exceeded atomic.Bool
}

func newExecContext(parent context.Context, limits Limits) *tickContext {
	if parent == nil {
		parent = context.Background()
	}
	tctx, cancel := context.WithTimeout(parent, limits.RequestTimeout)
	tc := &tickContext{
		Context: tctx,
		cancel:  cancel,
		limit:   int64(limits.MaxInstructions),
		done:    make(chan struct{}),
		stop:    make(chan struct{}),
	}
	go func() {
		select {
		case <-tctx.Done():
			tc.trigger()
		case <-tc.stop:
		}
	}()
	return tc
}

func (tc *tickContext) trigger() { tc.once.Do(func() { close(tc.done) }) }

func (tc *tickContext) Done() <-chan struct{} {
	if tc.limit > 0 && tc.count.Add(1) > tc.limit {
		tc.exceeded.Store(true)
		tc.trigger()
	}
	return tc.done
}

func (tc *tickContext) Err() error {
	select {
	case <-tc.done:
		if tc.exceeded.Load() {
			return errInstructionLimit
		}
		return tc.Context.Err()
	default:
		return nil
	}
}

func (tc *tickContext) err() error {
	if err := tc.Err(); err != nil {
		return err
	}
	return tc.Context.Err()
}

func (tc *tickContext) Close() {
	close(tc.stop)
	tc.cancel()
}

func callLua(L *lua.LState, fn *lua.LFunction, args ...lua.LValue) (lua.LValue, error) {
	top := L.GetTop()
	L.Push(fn)
	for _, arg := range args {
		L.Push(arg)
	}
	if err := L.PCall(len(args), 1, nil); err != nil {
		L.SetTop(top)
		return lua.LNil, err
	}
	ret := L.Get(-1)
	L.SetTop(top)
	return ret, nil
}

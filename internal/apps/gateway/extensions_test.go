package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
	ext "github.com/iwwwanow/owo/internal/packages/extensions"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const gatewayExtensionConfig = `name: demo
type: server
version: "1.0.0"
apiVersion: 1
params:
  p:
    type: integer
    default: 10
`

func writeGatewayExtensionSource(t *testing.T, uploads, location, config, body string) {
	t.Helper()
	dir := filepath.Join(uploads, filepath.FromSlash(location))
	writeTestFile(t, filepath.Join(dir, domain.ConfigFileYAML), config)
	writeTestFile(t, filepath.Join(dir, "index.lua"), body)
}

func jsonRequest(method, target, body string) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func authedJSONRequest(method, target, body string) *http.Request {
	req := jsonRequest(method, target, body)
	req.Header.Set("Authorization", "Bearer "+testAdminToken)
	return req
}

func TestGatewayExtensionsFlow(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	source := ".sources/demo"
	writeGatewayExtensionSource(t, stack.uploads, source, gatewayExtensionConfig, "-- OWO\n")
	handler := stack.server.Handler()

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, authorizedRequest(http.MethodGet, "/admin/extensions"))
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d: %s", rec.Code, rec.Body.String())
	}
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("initial list = %q, want []", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authedJSONRequest(http.MethodPost, "/admin/extensions/install",
		`{"path":"apps/demo","sourceKind":"local","location":".sources/demo","pin":"v1"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("install status = %d: %s", rec.Code, rec.Body.String())
	}
	var installed extensionStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &installed); err != nil {
		t.Fatalf("install JSON: %v", err)
	}
	if installed.Path != "apps/demo" || installed.Name != "demo" || installed.Revision == nil || installed.Revision.Pin != "v1" {
		t.Errorf("installed = %+v", installed)
	}
	if installed.Revision.InstalledAt == "" || installed.Revision.CommittedAt == "" {
		t.Errorf("revision times = %+v", installed.Revision)
	}
	if len(installed.Params) != 1 || installed.Params[0].Name != "p" || installed.Params[0].Effective != float64(10) {
		t.Errorf("params = %+v", installed.Params)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authorizedRequest(http.MethodGet, "/admin/extensions"))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"path":"apps/demo"`) {
		t.Fatalf("list after install = %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authorizedRequest(http.MethodGet, "/admin/extensions/item/apps/demo"))
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d: %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authedJSONRequest(http.MethodPatch, "/admin/extensions/item/apps/demo",
		`{"enabled":false,"trusted":true,"allowlist":["example.com:443"],"params":{"p":7}}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("patch status = %d: %s", rec.Code, rec.Body.String())
	}
	var patched extensionStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	if patched.Enabled || !patched.Trusted || len(patched.HTTPAllowlist) != 1 || patched.Params[0].Value != float64(7) {
		t.Errorf("patched = %+v", patched)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authedJSONRequest(http.MethodPatch, "/admin/extensions/item/apps/demo",
		`{"allowlist":[],"params":{"p":null}}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("patch reset status = %d: %s", rec.Code, rec.Body.String())
	}
	var reset extensionStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &reset); err != nil {
		t.Fatal(err)
	}
	if len(reset.HTTPAllowlist) != 0 || reset.Params[0].HasValue || reset.Params[0].Effective != float64(10) {
		t.Errorf("reset = %+v", reset)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authedJSONRequest(http.MethodPost, "/admin/extensions/update",
		`{"path":"apps/demo","sourceKind":"local","location":".sources/demo"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d: %s", rec.Code, rec.Body.String())
	}

	// Update to a new version and verify escaped path handling and DTO updates.
	v2 := strings.Replace(gatewayExtensionConfig, `version: "1.0.0"`, `version: "1.1.0"`, 1)
	writeGatewayExtensionSource(t, stack.uploads, source, v2, "-- OWO\n")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authedJSONRequest(http.MethodPost, "/admin/extensions/update",
		`{"path":"apps/demo","sourceKind":"local","location":".sources/demo"}`))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"version":"1.1.0"`) {
		t.Fatalf("update v2 = %d: %s", rec.Code, rec.Body.String())
	}

	// An escaped path with a space round-trips through the path parameter.
	spaceSource := ".sources/space"
	writeGatewayExtensionSource(t, stack.uploads, spaceSource, strings.Replace(gatewayExtensionConfig, "name: demo", "name: space", 1), "-- OWO\n")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authedJSONRequest(http.MethodPost, "/admin/extensions/install",
		`{"path":"apps/de mo","sourceKind":"local","location":".sources/space"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("install space path = %d: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authorizedRequest(http.MethodGet, "/admin/extensions/item/apps/de%20mo"))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"space"`) {
		t.Fatalf("get escaped path = %d: %s", rec.Code, rec.Body.String())
	}

	// Error responses from manager and request decoding.
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authedJSONRequest(http.MethodPost, "/admin/extensions/install",
		`{"path":"apps/demo","sourceKind":"local","location":".sources/demo"}`))
	if rec.Code != http.StatusConflict {
		t.Errorf("duplicate install = %d, want 409: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authedJSONRequest(http.MethodPost, "/admin/extensions/update",
		`{"path":"apps/missing","sourceKind":"local","location":".sources/demo"}`))
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing update = %d, want 404", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authedJSONRequest(http.MethodPost, "/admin/extensions/install",
		`{"path":"apps/bad","sourceKind":"local","location":".sources/missing"}`))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("invalid install = %d, want 400", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authedJSONRequest(http.MethodPatch, "/admin/extensions/item/apps/demo",
		`{"params":{"p":"bad"}}`))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("invalid patch param = %d, want 400", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authedJSONRequest(http.MethodPost, "/admin/extensions/install", `{`))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("install decode error = %d, want 400", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authedJSONRequest(http.MethodPost, "/admin/extensions/update", `{`))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("update decode error = %d, want 400", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authedJSONRequest(http.MethodPatch, "/admin/extensions/item/apps/demo", `{`))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("patch decode error = %d, want 400", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authorizedRequest(http.MethodGet, "/admin/extensions/item/apps/missing"))
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing get = %d, want 404", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authorizedRequest(http.MethodGet, "/admin/extensions/item/apps/%2e%2e"))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("escaped traversal get = %d, want 400", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authorizedRequest(http.MethodGet, "/admin/extensions/item/"))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty item path = %d, want 400", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authorizedRequest(http.MethodGet, "/admin/extensions/item"))
	if rec.Code != http.StatusNotFound {
		t.Errorf("item without slash = %d, want 404", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authorizedRequest(http.MethodGet, "/admin/extensions/unknown"))
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown admin path = %d, want 404", rec.Code)
	}

	// Boundary: admin/extensionsfoo is ordinary content, not a reserved route.
	writeTestFile(t, filepath.Join(stack.uploads, "admin", "extensionsfoo", ".meta", domain.StaticMdName), "# Foo\n")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/extensionsfoo", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Foo") {
		t.Errorf("boundary path = %d: %s", rec.Code, rec.Body.String())
	}

	// A marker-invalid extension is still returned by List/Get with error field.
	writeTestFile(t, filepath.Join(stack.uploads, "broken", domain.ConfigFileYAML), gatewayExtensionConfig)
	writeTestFile(t, filepath.Join(stack.uploads, "broken", "index.lua"), "no marker")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, authorizedRequest(http.MethodGet, "/admin/extensions/item/broken"))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"error":"`) {
		t.Errorf("broken status = %d: %s", rec.Code, rec.Body.String())
	}
}

type errorDeadlineRecorder struct {
	*httptest.ResponseRecorder
	called bool
	err    error
}

func (d *errorDeadlineRecorder) SetWriteDeadline(time.Time) error {
	d.called = true
	return d.err
}

func TestGatewayExtensionDeadlines(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	writeGatewayExtensionSource(t, stack.uploads, ".sources/demo", gatewayExtensionConfig, "-- OWO\n")
	handler := stack.server.Handler()

	recorder := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	handler.ServeHTTP(recorder, authedJSONRequest(http.MethodPost, "/admin/extensions/install",
		`{"path":"apps/demo","sourceKind":"local","location":".sources/demo"}`))
	if recorder.Code != http.StatusOK || !recorder.called || recorder.deadline.IsZero() {
		t.Fatalf("install deadline: code=%d called=%v deadline=%v", recorder.Code, recorder.called, recorder.deadline)
	}

	recorder = &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	handler.ServeHTTP(recorder, authorizedRequest(http.MethodGet, "/admin/extensions/item/apps/demo"))
	if recorder.Code != http.StatusOK || !recorder.called {
		t.Fatalf("get deadline: code=%d called=%v", recorder.Code, recorder.called)
	}

	recorder = &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	handler.ServeHTTP(recorder, authedJSONRequest(http.MethodPatch, "/admin/extensions/item/apps/demo", `{}`))
	if recorder.Code != http.StatusOK || !recorder.called {
		t.Fatalf("patch deadline: code=%d called=%v", recorder.Code, recorder.called)
	}

	// SetWriteDeadline errors are logged but do not fail the request.
	bad := &errorDeadlineRecorder{ResponseRecorder: httptest.NewRecorder(), err: errors.New("deadline failed")}
	handler.ServeHTTP(bad, authorizedRequest(http.MethodGet, "/admin/extensions/item/apps/demo"))
	if bad.Code != http.StatusOK || !bad.called {
		t.Fatalf("deadline error status = %d called=%v", bad.Code, bad.called)
	}
}

func TestGatewayExtensionAdminOrder(t *testing.T) {
	t.Run("feature disabled first", func(t *testing.T) {
		stack := newTestStack(t, stackOptions{disabled: map[string]bool{domain.FeatureGatewayExtensions: true}})
		rec := httptest.NewRecorder()
		stack.server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/admin/extensions", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("disabled status = %d, want 404", rec.Code)
		}
	})
	t.Run("token unset before method", func(t *testing.T) {
		stack := newTestStack(t, stackOptions{})
		stack.server.adminToken = ""
		for _, tc := range []struct{ method, path string }{
			{http.MethodGet, "/admin/extensions"},
			{http.MethodPost, "/admin/extensions/install"},
			{http.MethodGet, "/admin/extensions/unknown"},
			{http.MethodPost, "/admin/extensions/item/apps/demo"},
		} {
			rec := httptest.NewRecorder()
			stack.server.Handler().ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s unset token = %d, want 404", tc.method, tc.path, rec.Code)
			}
		}
	})
	t.Run("method before auth", func(t *testing.T) {
		stack := newTestStack(t, stackOptions{})
		cases := []struct {
			method, path, allow string
		}{
			{http.MethodPost, "/admin/extensions", http.MethodGet},
			{http.MethodGet, "/admin/extensions/install", http.MethodPost},
			{http.MethodGet, "/admin/extensions/update", http.MethodPost},
			{http.MethodPost, "/admin/extensions/item/apps/demo", "GET, PATCH"},
			{http.MethodHead, "/admin/extensions/item/apps/demo", "GET, PATCH"},
		}
		for _, tc := range cases {
			rec := httptest.NewRecorder()
			stack.server.Handler().ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s no token = %d, want 405", tc.method, tc.path, rec.Code)
			}
			if got := rec.Header().Get("Allow"); got != tc.allow {
				t.Errorf("%s %s Allow = %q, want %q", tc.method, tc.path, got, tc.allow)
			}
		}
	})
	t.Run("auth failures", func(t *testing.T) {
		stack := newTestStack(t, stackOptions{})
		for _, header := range []string{"", "Basic abc", "Bearer wrong"} {
			for _, tc := range []struct{ method, path string }{
				{http.MethodGet, "/admin/extensions"},
				{http.MethodPost, "/admin/extensions/install"},
				{http.MethodGet, "/admin/extensions/item/apps/demo"},
				{http.MethodPatch, "/admin/extensions/item/apps/demo"},
			} {
				req := httptest.NewRequest(tc.method, tc.path, nil)
				if header != "" {
					req.Header.Set("Authorization", header)
				}
				rec := httptest.NewRecorder()
				stack.server.Handler().ServeHTTP(rec, req)
				if rec.Code != http.StatusUnauthorized {
					t.Errorf("%s %s header %q = %d, want 401", tc.method, tc.path, header, rec.Code)
				}
				if rec.Header().Get("WWW-Authenticate") != "Bearer" {
					t.Errorf("WWW-Authenticate = %q", rec.Header().Get("WWW-Authenticate"))
				}
			}
		}
	})
}

func TestGatewayExtensionRequestDecoding(t *testing.T) {
	t.Run("decodeJSONStrict", func(t *testing.T) {
		var dst extensionInstallRequest
		if err := decodeJSONStrict(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"path":"a"}`)), &dst); err != nil || dst.Path != "a" {
			t.Fatalf("valid = %+v, %v", dst, err)
		}
		for _, body := range []string{"", "{bad", `{"path":"a"} {}`, `{"path":"a"} x`, `{"unknown":1}`} {
			var v extensionInstallRequest
			if err := decodeJSONStrict(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), &v); err == nil {
				t.Errorf("body %q expected error", body)
			}
		}
	})

	patchBody := func(body string) (ext.ConfigPatch, error) {
		req := jsonRequest(http.MethodPatch, "/", body)
		return decodeConfigPatch(req)
	}
	validPatch, err := patchBody(`{"enabled":true,"trusted":false,"allowlist":[],"params":{"i":1,"n":1.5,"s":"x","b":true,"r":null}}`)
	if err != nil {
		t.Fatalf("valid patch: %v", err)
	}
	if validPatch.Enabled == nil || !*validPatch.Enabled || validPatch.Trusted == nil || *validPatch.Trusted ||
		validPatch.Allowlist == nil || len(*validPatch.Allowlist) != 0 {
		t.Errorf("valid patch = %+v", validPatch)
	}
	if validPatch.Params["i"].Value != int64(1) || validPatch.Params["n"].Value != float64(1.5) ||
		validPatch.Params["s"].Value != "x" || validPatch.Params["b"].Value != true || !validPatch.Params["r"].Reset {
		t.Errorf("valid params = %+v", validPatch.Params)
	}
	if empty, err := patchBody(`{}`); err != nil || empty.Enabled != nil || empty.Params != nil {
		t.Errorf("empty patch = %+v, %v", empty, err)
	}
	if emptyParams, err := patchBody(`{"params":{}}`); err != nil || emptyParams.Params != nil {
		t.Errorf("empty params = %+v, %v", emptyParams, err)
	}
	for _, body := range []string{
		"", "{bad", `{} {}`, `{} x`, `null`, `[]`, `{"unknown":1}`,
		`{"enabled":null}`, `{"enabled":"yes"}`, `{"trusted":null}`, `{"trusted":1}`,
		`{"allowlist":null}`, `{"allowlist":"x"}`, `{"allowlist":[1]}`,
		`{"params":null}`, `{"params":[]}`, `{"params":"x"}`,
		`{"params":{"p":{}}}`, `{"params":{"p":[]}}`, `{"params":{"p":1e999}}`, `{"params":{"p":999999999999999999999999999}}`,
	} {
		if _, err := patchBody(body); err == nil {
			t.Errorf("patch body %q expected error", body)
		}
	}
	if boolVal, err := decodeJSONBool(json.RawMessage(`true`), "x"); err != nil || !boolVal {
		t.Errorf("decodeJSONBool = %v, %v", boolVal, err)
	}
	if _, err := decodeJSONBool(json.RawMessage(`{`), "x"); err == nil {
		t.Error("decodeJSONBool invalid JSON expected error")
	}
	if scalar, err := decodeJSONScalar(json.RawMessage(`1 2`)); err == nil || scalar != nil {
		t.Errorf("decodeJSONScalar trailing = %v, %v", scalar, err)
	}
	if _, err := decodeJSONScalar(json.RawMessage(`[1]`)); err == nil {
		t.Error("decodeJSONScalar array expected error")
	}
	if _, err := decodeJSONScalar(json.RawMessage(`{`)); err == nil {
		t.Error("decodeJSONScalar invalid JSON expected error")
	}

	validPaths := map[string]string{
		"apps/demo":          "apps/demo",
		"apps/de%20mo":       "apps/de mo",
		"ext/%D1%84%D0%B0":   "ext/фа",
		"nested/deep/file":   "nested/deep/file",
		"extensions/listing": "extensions/listing",
	}
	for raw, want := range validPaths {
		got, err := parseExtensionPath(raw)
		if err != nil || got != want {
			t.Errorf("parseExtensionPath(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{
		"", "a//b", "/a", "a/", ".", "..", "a/./b", "a/%2e%2e", "a%2fb", "a%5cb", "a%00b", "%zz", ".owo.tmp/x",
	} {
		if got, err := parseExtensionPath(raw); err == nil {
			t.Errorf("parseExtensionPath(%q) = %q, want error", raw, got)
		}
	}
}

type fakeExtensionClient struct {
	list    func(context.Context) ([]ext.Status, error)
	get     func(context.Context, string) (ext.Status, error)
	install func(context.Context, ext.InstallRequest) (ext.Status, error)
	update  func(context.Context, ext.InstallRequest) (ext.Status, error)
	set     func(context.Context, string, ext.ConfigPatch) (ext.Status, error)
	catalog func(context.Context, string, string) ([]ext.CatalogEntry, error)
}

func (f *fakeExtensionClient) ListExtensions(ctx context.Context) ([]ext.Status, error) {
	if f.list != nil {
		return f.list(ctx)
	}
	return nil, status.Error(codes.Unimplemented, "list")
}
func (f *fakeExtensionClient) GetExtension(ctx context.Context, path string) (ext.Status, error) {
	if f.get != nil {
		return f.get(ctx, path)
	}
	return ext.Status{}, status.Error(codes.Unimplemented, "get")
}
func (f *fakeExtensionClient) InstallExtension(ctx context.Context, req ext.InstallRequest) (ext.Status, error) {
	if f.install != nil {
		return f.install(ctx, req)
	}
	return ext.Status{}, status.Error(codes.Unimplemented, "install")
}
func (f *fakeExtensionClient) UpdateExtension(ctx context.Context, req ext.InstallRequest) (ext.Status, error) {
	if f.update != nil {
		return f.update(ctx, req)
	}
	return ext.Status{}, status.Error(codes.Unimplemented, "update")
}
func (f *fakeExtensionClient) SetExtensionConfig(ctx context.Context, path string, patch ext.ConfigPatch) (ext.Status, error) {
	if f.set != nil {
		return f.set(ctx, path, patch)
	}
	return ext.Status{}, status.Error(codes.Unimplemented, "set")
}
func (f *fakeExtensionClient) ListCatalogExtensions(ctx context.Context, sourceKind, pin string) ([]ext.CatalogEntry, error) {
	if f.catalog != nil {
		return f.catalog(ctx, sourceKind, pin)
	}
	return nil, status.Error(codes.Unimplemented, "catalog")
}

func TestGatewayCatalogRoute(t *testing.T) {
	client := &fakeExtensionClient{catalog: func(_ context.Context, source, pin string) ([]ext.CatalogEntry, error) {
		if source != "native" || pin != "v1" {
			t.Errorf("catalog args = %q %q", source, pin)
		}
		return []ext.CatalogEntry{{
			Path: "demo", Name: "demo", Description: "desc", Type: ext.TypeClient,
			Version: "1.0.0", APIVersion: 1,
		}, {Path: "broken", Error: "bad manifest"}}, nil
	}}
	s := newFakeGateway(nil, nil, nil)
	s.extensions = client
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, authorizedRequest(http.MethodGet, "/admin/extensions/catalog?source=native&pin=v1"))
	if rec.Code != http.StatusOK {
		t.Fatalf("catalog status = %d: %s", rec.Code, rec.Body.String())
	}
	var entries []extensionCatalogEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &entries); err != nil {
		t.Fatalf("catalog JSON: %v", err)
	}
	if len(entries) != 2 || entries[0].Path != "demo" || entries[0].Type != "client" ||
		entries[0].APIVersion != 1 || entries[1].Error != "bad manifest" {
		t.Errorf("catalog entries = %+v", entries)
	}
	// Method, auth and feature checks.
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, authorizedRequest(http.MethodPost, "/admin/extensions/catalog?source=native&pin=v1"))
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != http.MethodGet {
		t.Errorf("method status = %d allow=%q", rec.Code, rec.Header().Get("Allow"))
	}
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/extensions/catalog?source=native&pin=v1", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("unauthorized status = %d", rec.Code)
	}
	disabled := newFakeGateway(featureSourceFunc(func(id string) (domain.FeatureStatus, bool, error) {
		if id == domain.FeatureGatewayScriptLibrary {
			return domain.FeatureStatus{ID: id, State: domain.FeatureStateInactive, Reason: "disabled"}, true, nil
		}
		return domain.FeatureStatus{ID: id, State: domain.FeatureStateActive}, true, nil
	}), nil, nil)
	disabled.extensions = client
	rec = httptest.NewRecorder()
	disabled.Handler().ServeHTTP(rec, authorizedRequest(http.MethodGet, "/admin/extensions/catalog?source=native&pin=v1"))
	if rec.Code != http.StatusNotFound {
		t.Errorf("disabled feature status = %d", rec.Code)
	}
	// Catalog errors map through the shared mapper.
	s.extensions = &fakeExtensionClient{catalog: func(context.Context, string, string) ([]ext.CatalogEntry, error) {
		return nil, status.Error(codes.InvalidArgument, "bad source")
	}}
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, authorizedRequest(http.MethodGet, "/admin/extensions/catalog?source=local&pin=v1"))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("catalog error status = %d", rec.Code)
	}
}

func TestGatewayExtensionErrorMapping(t *testing.T) {
	cases := []struct {
		code codes.Code
		want int
	}{
		{codes.InvalidArgument, http.StatusBadRequest},
		{codes.NotFound, http.StatusNotFound},
		{codes.AlreadyExists, http.StatusConflict},
		{codes.ResourceExhausted, http.StatusRequestEntityTooLarge},
		{codes.OutOfRange, http.StatusRequestEntityTooLarge},
		{codes.FailedPrecondition, http.StatusNotFound},
		{codes.Internal, http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.code.String(), func(t *testing.T) {
			s := newFakeGateway(nil, nil, nil)
			s.extensions = &fakeExtensionClient{
				list: func(context.Context) ([]ext.Status, error) {
					return nil, status.Error(tc.code, "mapped error")
				},
			}
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, authorizedRequest(http.MethodGet, "/admin/extensions"))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}
			if tc.want == http.StatusInternalServerError && strings.Contains(rec.Body.String(), "mapped error") {
				t.Errorf("internal error leaked message: %s", rec.Body.String())
			}
		})
	}
	// Each handler returns client errors through the same mapper.
	s := newFakeGateway(nil, nil, nil)
	errClient := errors.New("boom")
	_ = errClient
	for _, tc := range []struct {
		method, path, body string
		setup              func(*fakeExtensionClient)
		want               int
	}{
		{http.MethodGet, "/admin/extensions", "", func(f *fakeExtensionClient) {
			f.list = func(context.Context) ([]ext.Status, error) { return nil, status.Error(codes.Internal, "x") }
		}, http.StatusInternalServerError},
		{http.MethodGet, "/admin/extensions/item/x", "", func(f *fakeExtensionClient) {
			f.get = func(context.Context, string) (ext.Status, error) {
				return ext.Status{}, status.Error(codes.NotFound, "x")
			}
		}, http.StatusNotFound},
		{http.MethodPost, "/admin/extensions/install", `{}`, func(f *fakeExtensionClient) {
			f.install = func(context.Context, ext.InstallRequest) (ext.Status, error) {
				return ext.Status{}, status.Error(codes.InvalidArgument, "x")
			}
		}, http.StatusBadRequest},
		{http.MethodPost, "/admin/extensions/update", `{}`, func(f *fakeExtensionClient) {
			f.update = func(context.Context, ext.InstallRequest) (ext.Status, error) {
				return ext.Status{}, status.Error(codes.AlreadyExists, "x")
			}
		}, http.StatusConflict},
		{http.MethodPatch, "/admin/extensions/item/x", `{}`, func(f *fakeExtensionClient) {
			f.set = func(context.Context, string, ext.ConfigPatch) (ext.Status, error) {
				return ext.Status{}, status.Error(codes.OutOfRange, "x")
			}
		}, http.StatusRequestEntityTooLarge},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			client := &fakeExtensionClient{}
			tc.setup(client)
			s.extensions = client
			req := authedJSONRequest(tc.method, tc.path, tc.body)
			if tc.body == "" {
				req = authorizedRequest(tc.method, tc.path)
			}
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestExtensionDTOFormatting(t *testing.T) {
	if formatExtensionTime(time.Time{}) != "" {
		t.Error("zero time should format empty")
	}
	dto := extensionStatusToDTO(ext.Status{
		Path:   "x",
		Params: []ext.ParamStatus{{Name: "p", Type: ext.ParamString, Default: "d"}},
		Revision: &ext.RevisionInfo{
			SourceKind: "local", InstalledAt: time.Unix(10, 0), CommittedAt: time.Time{},
		},
	})
	if dto.Revision == nil || dto.Revision.InstalledAt == "" || dto.Revision.CommittedAt != "" {
		t.Errorf("dto revision = %+v", dto.Revision)
	}
	if len(dto.Params) != 1 || dto.Params[0].Default != "d" {
		t.Errorf("dto params = %+v", dto.Params)
	}
	minimal := extensionStatusToDTO(ext.Status{})
	if minimal.Revision != nil || len(minimal.Permissions) != 0 || len(minimal.Params) != 0 {
		t.Errorf("minimal dto = %+v", minimal)
	}
}

func TestGatewayExtensionsEncodedPrefixNotContent(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	handler := stack.server.Handler()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/a%64min/extensions", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("encoded reserved prefix status = %d, want 404", rec.Code)
	}
}

package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/openapi31"
	"github.com/iwwwanow/owo/internal/packages/serviceclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type contractRoute struct {
	path      string
	methods   []string
	secured   bool
	responses []string
}

var contractRoutes = []contractRoute{
	{path: "/", methods: []string{"get"}},
	{path: "/{path}", methods: []string{"get"}},
	{path: "/assets/{path}", methods: []string{"get"}, responses: []string{"200", "404"}},
	{path: "/backup", methods: []string{"get"}, secured: true, responses: []string{"200", "401", "404", "405", "500"}},
	{path: "/backup/{group}", methods: []string{"get"}, secured: true, responses: []string{"200", "401", "404", "405", "413", "429", "500"}},
	{path: "/openapi.json", methods: []string{"get"}, responses: []string{"200", "404"}},
	{path: "/cache/clear", methods: []string{"post"}, secured: true, responses: []string{"204", "401", "404", "405", "500"}},
	{path: "/robots.txt", methods: []string{"get"}, responses: []string{"200", "405"}},
	{path: "/sitemap.xml", methods: []string{"get"}, responses: []string{"200", "405"}},
	{path: "/admin/extensions", methods: []string{"get"}, secured: true, responses: []string{"200", "401", "404", "405", "500"}},
	{path: "/admin/extensions/catalog", methods: []string{"get"}, secured: true, responses: []string{"200", "400", "401", "404", "405", "413", "500"}},
	{path: "/admin/extensions/install", methods: []string{"post"}, secured: true, responses: []string{"200", "400", "401", "404", "405", "409", "413", "500"}},
	{path: "/admin/extensions/update", methods: []string{"post"}, secured: true, responses: []string{"200", "400", "401", "404", "405", "413", "500"}},
	{path: "/admin/extensions/item/{path}", methods: []string{"get", "patch"}, secured: true, responses: []string{"200", "400", "401", "404", "405", "500"}},
}

func loadOpenAPI31(t *testing.T) map[string]any {
	t.Helper()
	raw, err := openapi31.Generate()
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal spec: %v", err)
	}
	return doc
}

func TestOpenAPI31ContractRoutesAndSchemas(t *testing.T) {
	doc := loadOpenAPI31(t)
	if doc["openapi"] != "3.1.0" {
		t.Fatalf("openapi = %v, want 3.1.0", doc["openapi"])
	}
	info, _ := doc["info"].(map[string]any)
	if info == nil || info["title"] == "" || info["version"] == "" {
		t.Fatalf("info = %+v", info)
	}
	paths, ok := doc["paths"].(map[string]any)
	if !ok {
		t.Fatal("spec has no paths")
	}
	expected := map[string]map[string]bool{}
	for _, route := range contractRoutes {
		set := map[string]bool{}
		for _, method := range route.methods {
			set[method] = true
		}
		expected[route.path] = set
		pathItem, ok := paths[route.path].(map[string]any)
		if !ok {
			t.Errorf("path %q missing", route.path)
			continue
		}
		for _, method := range route.methods {
			op, ok := pathItem[method].(map[string]any)
			if !ok {
				t.Errorf("operation %s %s missing", method, route.path)
				continue
			}
			if op["summary"] == "" || op["description"] == "" || len(op["responses"].(map[string]any)) == 0 {
				t.Errorf("operation %s %s incomplete: %+v", method, route.path, op)
			}
			if route.secured {
				sec, _ := op["security"].([]any)
				if len(sec) == 0 {
					t.Errorf("%s %s missing security", method, route.path)
				}
			}
			resp := op["responses"].(map[string]any)
			for _, code := range route.responses {
				r, ok := resp[code].(map[string]any)
				if !ok {
					t.Errorf("%s %s missing response %s", method, route.path, code)
					continue
				}
				if _, ok := r["description"].(string); !ok {
					t.Errorf("%s %s response %s missing description", method, route.path, code)
				}
			}
		}
	}
	for path, item := range paths {
		if expected[path] == nil {
			t.Errorf("unexpected path %q in spec", path)
		}
		for method, raw := range item.(map[string]any) {
			if !expected[path][method] {
				t.Errorf("unexpected operation %s %s", method, path)
			}
			op := raw.(map[string]any)
			if body, ok := op["requestBody"].(map[string]any); ok {
				content, _ := body["content"].(map[string]any)
				if _, ok := content["application/json"]; !ok {
					t.Errorf("%s %s requestBody missing json content", method, path)
				}
			}
			if params, ok := op["parameters"].([]any); ok {
				for _, p := range params {
					param := p.(map[string]any)
					if param["name"] == "" || param["in"] == "" {
						t.Errorf("%s %s invalid parameter %+v", method, path, param)
					}
					if _, ok := param["schema"].(map[string]any); !ok && param["in"] != "header" {
						t.Errorf("%s %s parameter missing schema: %+v", method, path, param)
					}
				}
			}
		}
	}
	components := doc["components"].(map[string]any)
	schemas := components["schemas"].(map[string]any)
	for _, name := range []string{"gateway.apiError", "gateway.apiPageItems", "gateway.extensionStatus", "gateway.backupIndex"} {
		if _, ok := schemas[name]; !ok {
			t.Errorf("missing schema %q", name)
		}
	}
	security := components["securitySchemes"].(map[string]any)["BearerAuth"].(map[string]any)
	if security["type"] != "apiKey" || security["in"] != "header" || security["name"] != "Authorization" {
		t.Errorf("BearerAuth = %+v", security)
	}
	raw, _ := json.Marshal(doc)
	if strings.Contains(string(raw), "#/definitions/") || strings.Contains(string(raw), `"swagger"`) {
		t.Error("spec still contains Swagger 2.0 references")
	}
}

func TestOpenAPI31MergeModulePaths(t *testing.T) {
	merged, err := openapi31.MergeModulePaths([]byte(`{"paths":{"/notes":{"get":{"summary":"notes","responses":{"200":{"description":"ok"}}}}}}`))
	if err != nil {
		t.Fatalf("MergeModulePaths: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(merged, &doc); err != nil {
		t.Fatal(err)
	}
	paths := doc["paths"].(map[string]any)
	if _, ok := paths["/notes"]; !ok {
		t.Error("merged spec missing module path")
	}
	if _, err := openapi31.MergeModulePaths([]byte(`{"paths":{"/backup":{}}}`)); err == nil {
		t.Error("duplicate module path expected error")
	}
	if _, err := openapi31.MergeModulePaths([]byte(`{bad`)); err == nil {
		t.Error("invalid fragment expected error")
	}
	if _, err := openapi31.MergeModulePaths(nil); err != nil {
		t.Fatalf("empty fragment: %v", err)
	}
}

type fakeModules struct {
	invoke     func(ctx context.Context, method, path, query string, body []byte) (serviceclient.ModuleRouteResponse, error)
	openapi    func(ctx context.Context) ([]byte, error)
	invoked    int
	openapiCnt int
}

func (f *fakeModules) InvokeModuleRoute(ctx context.Context, method, path, query string, body []byte) (serviceclient.ModuleRouteResponse, error) {
	f.invoked++
	if f.invoke != nil {
		return f.invoke(ctx, method, path, query, body)
	}
	return serviceclient.ModuleRouteResponse{}, nil
}

func (f *fakeModules) GetModuleOpenAPI(ctx context.Context) ([]byte, error) {
	f.openapiCnt++
	if f.openapi != nil {
		return f.openapi(ctx)
	}
	return nil, nil
}

func performContractRequest(s *Server, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func TestGatewayOpenAPIEndpoint(t *testing.T) {
	features := activeFeatures()
	modules := &fakeModules{openapi: func(context.Context) ([]byte, error) {
		return []byte(`{"paths":{"/notes":{"get":{"summary":"notes","responses":{"200":{"description":"ok"}}}}}}`), nil
	}}
	s := New(Options{Features: features, Core: &fakeCore{}, Renderer: &fakeRenderer{}, Modules: modules, StaticDir: t0StaticDir, AdminToken: testAdminToken, Logger: discardLogger()})
	rec := performContractRequest(s, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("status=%d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), `"/notes"`) {
		t.Errorf("merged body missing module path: %s", rec.Body.String())
	}
	modules.openapi = func(context.Context) ([]byte, error) { return nil, status.Error(codes.Unavailable, "down") }
	rec = performContractRequest(s, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"/notes"`) {
		t.Errorf("unavailable core response = %d %s", rec.Code, rec.Body.String())
	}
	modules.openapi = func(context.Context) ([]byte, error) { return []byte("{bad"), nil }
	rec = performContractRequest(s, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"/notes"`) {
		t.Errorf("invalid fragment response = %d", rec.Code)
	}
}

func TestGatewayModuleDispatchEndpoint(t *testing.T) {
	features := activeFeatures()
	modules := &fakeModules{}
	coreClient := &fakeCore{getPageData: func(context.Context, string, string) (domain.PageData, error) {
		return domain.PageData{Resource: domain.PageResource{Type: "page"}}, nil
	}}
	s := New(Options{Features: features, Core: coreClient, Renderer: &fakeRenderer{}, Modules: modules, StaticDir: t0StaticDir, AdminToken: testAdminToken, Logger: discardLogger()})
	modules.invoke = func(_ context.Context, method, path, query string, body []byte) (serviceclient.ModuleRouteResponse, error) {
		if path != "/notes/hello" || method != http.MethodPost || query != "x=1" || string(body) != `{"text":"hi"}` {
			t.Errorf("invoke args = %s %s %s %s", method, path, query, body)
		}
		return serviceclient.ModuleRouteResponse{Matched: true, Status: 201, Headers: map[string]string{"X-Test": "1"}, Body: []byte(`{"id":"1"}`)}, nil
	}
	rec := performContractRequest(s, httptest.NewRequest(http.MethodPost, "/notes/hello?x=1", strings.NewReader(`{"text":"hi"}`)))
	if rec.Code != http.StatusCreated || rec.Header().Get("X-Test") != "1" || rec.Body.String() != `{"id":"1"}` {
		t.Fatalf("response = %d %s %q", rec.Code, rec.Header(), rec.Body.String())
	}
	// Not matched falls through to page rendering.
	modules.invoke = func(context.Context, string, string, string, []byte) (serviceclient.ModuleRouteResponse, error) {
		return serviceclient.ModuleRouteResponse{Matched: false}, nil
	}
	rec = performContractRequest(s, httptest.NewRequest(http.MethodGet, "/no-module", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("fallthrough status = %d", rec.Code)
	}
	// ?static and ?api never dispatch to modules.
	modules.invoked = 0
	rec = performContractRequest(s, httptest.NewRequest(http.MethodGet, "/notes?api", nil))
	if rec.Code == http.StatusInternalServerError || modules.invoked != 0 {
		t.Errorf("api request dispatched to module: status=%d invoked=%d", rec.Code, modules.invoked)
	}
}

func TestGatewayBackupContractRoutes(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	s := stack.server
	t.Run("unauthorized", func(t *testing.T) {
		rec := performContractRequest(s, httptest.NewRequest(http.MethodGet, "/backup", nil))
		if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Fatalf("status = %d header = %q", rec.Code, rec.Header().Get("WWW-Authenticate"))
		}
	})
	t.Run("method not allowed", func(t *testing.T) {
		rec := performContractRequest(s, authorizedRequest(http.MethodPost, "/backup"))
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != http.MethodGet {
			t.Fatalf("status = %d allow = %q", rec.Code, rec.Header().Get("Allow"))
		}
	})
	t.Run("index and group", func(t *testing.T) {
		rec := performContractRequest(s, authorizedRequest(http.MethodGet, "/backup"))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("index status = %d ct = %q", rec.Code, rec.Header().Get("Content-Type"))
		}
		var idx apiBackupIndex
		if err := json.Unmarshal(rec.Body.Bytes(), &idx); err != nil || len(idx.Groups) == 0 {
			t.Fatalf("index = %+v err=%v", idx, err)
		}
		rec = performContractRequest(s, authorizedRequest(http.MethodGet, "/backup/uploads"))
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/zip" {
			t.Fatalf("group status = %d ct = %q", rec.Code, rec.Header().Get("Content-Type"))
		}
		rec = performContractRequest(s, authorizedRequest(http.MethodGet, "/backup/unknown"))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("unknown group status = %d", rec.Code)
		}
	})
	t.Run("errors", func(t *testing.T) {
		cases := []struct {
			err  error
			code int
		}{
			{status.Error(codes.FailedPrecondition, "inactive"), http.StatusNotFound},
			{status.Error(codes.NotFound, "missing"), http.StatusNotFound},
			{status.Error(codes.AlreadyExists, "busy"), http.StatusTooManyRequests},
			{status.Error(codes.OutOfRange, "limit"), http.StatusRequestEntityTooLarge},
			{status.Error(codes.Internal, "failed"), http.StatusInternalServerError},
		}
		for _, tc := range cases {
			coreClient := &fakeCore{backup: func(context.Context) (*serviceclient.BackupReader, error) { return nil, tc.err }}
			s := newFakeGateway(nil, coreClient, nil)
			rec := performContractRequest(s, authorizedRequest(http.MethodGet, "/backup/uploads"))
			if rec.Code != tc.code {
				t.Errorf("error %v code = %d, want %d", tc.err, rec.Code, tc.code)
			}
		}
	})
	t.Run("token unset", func(t *testing.T) {
		unset := newTestStack(t, stackOptions{})
		unset.server.adminToken = ""
		if rec := performContractRequest(unset.server, httptest.NewRequest(http.MethodGet, "/backup", nil)); rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d", rec.Code)
		}
	})
}

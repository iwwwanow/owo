package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/go-openapi/loads"
	"github.com/go-openapi/spec"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/validate"
	"github.com/iwwwanow/owo/internal/packages/serviceclient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type contractParam struct {
	name string
	in   string
	typ  string
}

type contractRoute struct {
	path      string
	method    string
	params    []contractParam
	responses []string
	secured   bool
}

var contractRoutes = []contractRoute{
	{
		path:   "/",
		method: http.MethodGet,
		params: []contractParam{
			{name: "api", in: "query", typ: "boolean"},
			{name: "height", in: "query", typ: "integer"},
			{name: "static", in: "query", typ: "boolean"},
			{name: "width", in: "query", typ: "integer"},
		},
		responses: []string{"200", "404", "500"},
	},
	{
		path:   "/{path}",
		method: http.MethodGet,
		params: []contractParam{
			{name: "api", in: "query", typ: "boolean"},
			{name: "height", in: "query", typ: "integer"},
			{name: "path", in: "path", typ: "string"},
			{name: "static", in: "query", typ: "boolean"},
			{name: "width", in: "query", typ: "integer"},
		},
		responses: []string{"200", "404", "500"},
	},
	{
		path:   "/assets/{path}",
		method: http.MethodGet,
		params: []contractParam{
			{name: "path", in: "path", typ: "string"},
		},
		responses: []string{"200", "404"},
	},
	{
		path:      "/backup",
		method:    http.MethodGet,
		responses: []string{"200", "401", "404", "405", "413", "429", "500"},
		secured:   true,
	},
	{
		path:      "/cache/clear",
		method:    http.MethodPost,
		responses: []string{"204", "401", "404", "405", "500"},
		secured:   true,
	},
	{
		path:      "/robots.txt",
		method:    http.MethodGet,
		responses: []string{"200", "405"},
	},
	{
		path:      "/sitemap.xml",
		method:    http.MethodGet,
		responses: []string{"200", "405"},
	},
	{
		path:      "/admin/extensions",
		method:    http.MethodGet,
		responses: []string{"200", "401", "404", "405", "500"},
		secured:   true,
	},
	{
		path:   "/admin/extensions/catalog",
		method: http.MethodGet,
		params: []contractParam{
			{name: "pin", in: "query", typ: "string"},
			{name: "source", in: "query", typ: "string"},
		},
		responses: []string{"200", "400", "401", "404", "405", "413", "500"},
		secured:   true,
	},
	{
		path:   "/admin/extensions/install",
		method: http.MethodPost,
		params: []contractParam{
			{name: "request", in: "body", typ: ""},
		},
		responses: []string{"200", "400", "401", "404", "405", "409", "413", "500"},
		secured:   true,
	},
	{
		path:   "/admin/extensions/update",
		method: http.MethodPost,
		params: []contractParam{
			{name: "request", in: "body", typ: ""},
		},
		responses: []string{"200", "400", "401", "404", "405", "413", "500"},
		secured:   true,
	},
	{
		path:   "/admin/extensions/item/{path}",
		method: http.MethodGet,
		params: []contractParam{
			{name: "path", in: "path", typ: "string"},
		},
		responses: []string{"200", "400", "401", "404", "405", "500"},
		secured:   true,
	},
	{
		path:   "/admin/extensions/item/{path}",
		method: http.MethodPatch,
		params: []contractParam{
			{name: "path", in: "path", typ: "string"},
			{name: "request", in: "body", typ: ""},
		},
		responses: []string{"200", "400", "401", "404", "405", "500"},
		secured:   true,
	},
}

func loadContractSpec(t *testing.T) (*loads.Document, *loads.Document) {
	t.Helper()

	specPath := filepath.Join("..", "..", "..", "docs", "public", "openapi.json")
	doc, err := loads.Spec(specPath)
	if err != nil {
		t.Fatalf("load OpenAPI spec %s: %v", specPath, err)
	}
	if err := validate.Spec(doc, strfmt.Default); err != nil {
		t.Fatalf("OpenAPI spec validation failed: %v", err)
	}
	expanded, err := doc.Expanded()
	if err != nil {
		t.Fatalf("expand OpenAPI spec: %v", err)
	}
	return doc, expanded
}

func contractOperation(t *testing.T, item spec.PathItem, method string) *spec.Operation {
	t.Helper()

	switch method {
	case http.MethodGet:
		return item.Get
	case http.MethodHead:
		return item.Head
	case http.MethodPost:
		return item.Post
	case http.MethodPut:
		return item.Put
	case http.MethodPatch:
		return item.Patch
	case http.MethodDelete:
		return item.Delete
	case http.MethodOptions:
		return item.Options
	default:
		t.Fatalf("unsupported method %q", method)
		return nil
	}
}

func contractOperations(item spec.PathItem) map[string]*spec.Operation {
	ops := map[string]*spec.Operation{}
	for method, op := range map[string]*spec.Operation{
		http.MethodGet:     item.Get,
		http.MethodHead:    item.Head,
		http.MethodPost:    item.Post,
		http.MethodPut:     item.Put,
		http.MethodPatch:   item.Patch,
		http.MethodDelete:  item.Delete,
		http.MethodOptions: item.Options,
	} {
		if op != nil {
			ops[method] = op
		}
	}
	return ops
}

func sortedContractParams(params []spec.Parameter) []contractParam {
	out := make([]contractParam, 0, len(params))
	for _, p := range params {
		out = append(out, contractParam{name: p.Name, in: p.In, typ: p.Type})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].name != out[j].name {
			return out[i].name < out[j].name
		}
		return out[i].in < out[j].in
	})
	return out
}

func responseStatusCodes(responses *spec.Responses) []string {
	if responses == nil {
		return nil
	}
	codes := make([]string, 0, len(responses.StatusCodeResponses)+1)
	for code := range responses.StatusCodeResponses {
		codes = append(codes, strconv.Itoa(code))
	}
	if responses.Default != nil {
		codes = append(codes, "default")
	}
	sort.Strings(codes)
	return codes
}

func TestOpenAPIContractRoutesAndParameters(t *testing.T) {
	doc, _ := loadContractSpec(t)

	swagger := doc.Spec()
	if swagger.Swagger != "2.0" {
		t.Fatalf("swagger version = %q, want 2.0", swagger.Swagger)
	}
	if swagger.Info == nil || swagger.Info.Title == "" || swagger.Info.Version == "" {
		t.Fatal("spec info title and version must be set")
	}
	if swagger.Paths == nil {
		t.Fatal("spec has no paths")
	}
	for name := range swagger.Definitions {
		if !strings.HasPrefix(name, "gateway.") {
			t.Errorf("definition %q is not in the gateway package namespace", name)
		}
	}

	expectedPaths := make(map[string]bool, len(contractRoutes))
	for _, route := range contractRoutes {
		expectedPaths[route.path] = true
	}
	for path := range swagger.Paths.Paths {
		if !expectedPaths[path] {
			t.Errorf("spec documents unexpected path %q not in contract table", path)
		}
	}

	expectedMethods := make(map[string]map[string]bool, len(contractRoutes))
	for _, route := range contractRoutes {
		if expectedMethods[route.path] == nil {
			expectedMethods[route.path] = make(map[string]bool)
		}
		expectedMethods[route.path][route.method] = true
	}
	for path, methods := range expectedMethods {
		item, ok := swagger.Paths.Paths[path]
		if !ok {
			t.Errorf("spec is missing path %q", path)
			continue
		}
		ops := contractOperations(item)
		if len(ops) != len(methods) {
			t.Errorf("path %q has %d operations, contract expects %d", path, len(ops), len(methods))
		}
		for method := range ops {
			if !methods[method] {
				t.Errorf("spec has unexpected %s %s", method, path)
			}
		}
	}
	for _, route := range contractRoutes {
		item, ok := swagger.Paths.Paths[route.path]
		if !ok {
			continue
		}
		ops := contractOperations(item)
		op := ops[route.method]
		if op == nil {
			t.Errorf("spec is missing %s %s", route.method, route.path)
			continue
		}

		wantParams := append([]contractParam{}, route.params...)
		sort.Slice(wantParams, func(i, j int) bool {
			if wantParams[i].name != wantParams[j].name {
				return wantParams[i].name < wantParams[j].name
			}
			return wantParams[i].in < wantParams[j].in
		})
		gotParams := sortedContractParams(op.Parameters)
		if !reflect.DeepEqual(gotParams, wantParams) {
			t.Errorf("%s %s parameters = %#v, want %#v", route.method, route.path, gotParams, wantParams)
		}

		gotResponses := responseStatusCodes(op.Responses)
		wantResponses := append([]string(nil), route.responses...)
		sort.Strings(wantResponses)
		if !reflect.DeepEqual(gotResponses, wantResponses) {
			t.Errorf("%s %s responses = %v, want %v", route.method, route.path, gotResponses, wantResponses)
		}

		if route.secured {
			if len(op.Security) == 0 {
				t.Errorf("%s %s must declare BearerAuth security", route.method, route.path)
			}
			for _, requirement := range op.Security {
				if _, ok := requirement["BearerAuth"]; !ok {
					t.Errorf("%s %s security requirement does not reference BearerAuth: %v", route.method, route.path, requirement)
				}
			}
		} else if len(op.Security) != 0 {
			t.Errorf("%s %s must not require security: %v", route.method, route.path, op.Security)
		}
	}

	security, ok := swagger.SecurityDefinitions["BearerAuth"]
	if !ok {
		t.Fatal("spec is missing BearerAuth security definition")
	}
	if security.Type != "apiKey" || security.In != "header" || security.Name != "Authorization" {
		t.Errorf("BearerAuth = %#v, want apiKey header Authorization", security)
	}
}

func responseSchema(t *testing.T, expanded *loads.Document, path, method, status string) *spec.Schema {
	t.Helper()

	item, ok := expanded.Spec().Paths.Paths[path]
	if !ok {
		t.Fatalf("expanded spec is missing path %q", path)
	}
	op := contractOperation(t, item, method)
	if op == nil {
		t.Fatalf("expanded spec is missing %s %s", method, path)
	}
	resp, ok := op.Responses.StatusCodeResponses[parseStatusCode(t, status)]
	if !ok {
		t.Fatalf("expanded spec %s %s is missing response %s", method, path, status)
	}
	if resp.Schema == nil {
		t.Fatalf("expanded spec %s %s response %s has no schema", method, path, status)
	}
	return resp.Schema
}

func parseStatusCode(t *testing.T, status string) int {
	t.Helper()

	switch status {
	case "200":
		return http.StatusOK
	case "204":
		return http.StatusNoContent
	case "400":
		return http.StatusBadRequest
	case "401":
		return http.StatusUnauthorized
	case "404":
		return http.StatusNotFound
	case "405":
		return http.StatusMethodNotAllowed
	case "409":
		return http.StatusConflict
	case "413":
		return http.StatusRequestEntityTooLarge
	case "429":
		return http.StatusTooManyRequests
	case "500":
		return http.StatusInternalServerError
	default:
		t.Fatalf("unexpected status code %q", status)
		return 0
	}
}

func validateJSONAgainstSchema(t *testing.T, label string, schema *spec.Schema, body []byte) {
	t.Helper()

	var value any
	if err := json.Unmarshal(body, &value); err != nil {
		t.Fatalf("%s response is not valid JSON: %v", label, err)
	}
	if err := validate.AgainstSchema(schema, value, strfmt.Default); err != nil {
		t.Fatalf("%s response does not match spec schema: %v", label, err)
	}
	assertSchemaShape(t, label, schema, value)
}

func assertSchemaShape(t *testing.T, label string, schema *spec.Schema, value any) {
	t.Helper()

	if schema.Ref.String() != "" {
		t.Fatalf("%s schema still contains unresolved ref %q", label, schema.Ref.String())
	}
	switch {
	case schema.Type.Contains("object"):
		obj, ok := value.(map[string]any)
		if !ok {
			return
		}
		if len(schema.Properties) == 0 {
			return
		}
		wantKeys := make([]string, 0, len(schema.Properties))
		for key := range schema.Properties {
			wantKeys = append(wantKeys, key)
		}
		gotKeys := make([]string, 0, len(obj))
		for key := range obj {
			gotKeys = append(gotKeys, key)
		}
		sort.Strings(wantKeys)
		sort.Strings(gotKeys)
		if !reflect.DeepEqual(gotKeys, wantKeys) {
			t.Errorf("%s keys = %v, spec schema properties = %v", label, gotKeys, wantKeys)
		}
		for key, prop := range schema.Properties {
			if fieldValue, ok := obj[key]; ok {
				assertSchemaShape(t, label+"."+key, &prop, fieldValue)
			}
		}
	case schema.Type.Contains("array"):
		arr, ok := value.([]any)
		if !ok || schema.Items == nil || schema.Items.Schema == nil {
			return
		}
		for _, item := range arr {
			assertSchemaShape(t, label+"[]", schema.Items.Schema, item)
		}
	}
}

func performContractRequest(s *Server, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func TestOpenAPIContractPageAPISchema(t *testing.T) {
	_, expanded := loadContractSpec(t)
	stack := newTestStack(t, stackOptions{})
	s := stack.server

	for _, tc := range []struct {
		name string
		path string
		url  string
	}{
		{name: "root", path: "/", url: "/?api"},
		{name: "resource", path: "/{path}", url: "/page?api"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := performContractRequest(s, httptest.NewRequest(http.MethodGet, tc.url, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				t.Fatalf("Content-Type = %q, want application/json", ct)
			}
			schema := responseSchema(t, expanded, tc.path, http.MethodGet, "200")
			validateJSONAgainstSchema(t, tc.name, schema, rec.Body.Bytes())
		})
	}

	t.Run("not found", func(t *testing.T) {
		rec := performContractRequest(s, httptest.NewRequest(http.MethodGet, "/missing?api", nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Fatalf("Content-Type = %q, want application/json", ct)
		}
		schema := responseSchema(t, expanded, "/{path}", http.MethodGet, "404")
		validateJSONAgainstSchema(t, "not found", schema, rec.Body.Bytes())
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal error response: %v", err)
		}
		if body["error"] != "not found" {
			t.Fatalf("error = %q, want not found", body["error"])
		}
	})
}

func TestOpenAPIContractHTMLErrorsAndSEORoutes(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	s := stack.server

	rec := performContractRequest(s, httptest.NewRequest(http.MethodGet, "/missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing page status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("missing page Content-Type = %q, want text/html", ct)
	}

	rec = performContractRequest(s, httptest.NewRequest(http.MethodGet, "/assets/style.css", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("static file status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/css" {
		t.Fatalf("static file Content-Type = %q, want text/css", ct)
	}
	rec = performContractRequest(s, httptest.NewRequest(http.MethodGet, "/assets/missing.css", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing static file status = %d, want 404", rec.Code)
	}

	for _, route := range []string{"/robots.txt", "/sitemap.xml"} {
		rec := performContractRequest(s, httptest.NewRequest(http.MethodGet, route, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s status = %d, want 200", route, rec.Code)
		}
		rec = performContractRequest(s, httptest.NewRequest(http.MethodHead, route, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("HEAD %s status = %d, want 200", route, rec.Code)
		}
		rec = performContractRequest(s, httptest.NewRequest(http.MethodPost, route, nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s status = %d, want 405", route, rec.Code)
		}
		if allow := rec.Header().Get("Allow"); allow != "GET, HEAD" {
			t.Errorf("POST %s Allow = %q, want GET, HEAD", route, allow)
		}
	}
}

func TestOpenAPIContractAdminRoutes(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	s := stack.server

	t.Run("unauthorized", func(t *testing.T) {
		rec := performContractRequest(s, httptest.NewRequest(http.MethodGet, "/backup", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("GET /backup without token status = %d, want 401", rec.Code)
		}
		if got := rec.Header().Get("WWW-Authenticate"); got != "Bearer" {
			t.Fatalf("WWW-Authenticate = %q, want Bearer", got)
		}

		rec = performContractRequest(s, httptest.NewRequest(http.MethodPost, "/cache/clear", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("POST /cache/clear without token status = %d, want 401", rec.Code)
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		rec := performContractRequest(s, authorizedRequest(http.MethodPost, "/backup"))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("POST /backup status = %d, want 405", rec.Code)
		}
		if got := rec.Header().Get("Allow"); got != http.MethodGet {
			t.Fatalf("POST /backup Allow = %q, want GET", got)
		}

		rec = performContractRequest(s, authorizedRequest(http.MethodGet, "/cache/clear"))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("GET /cache/clear status = %d, want 405", rec.Code)
		}
		if got := rec.Header().Get("Allow"); got != http.MethodPost {
			t.Fatalf("GET /cache/clear Allow = %q, want POST", got)
		}
	})

	t.Run("cache clear", func(t *testing.T) {
		rec := performContractRequest(s, authorizedRequest(http.MethodPost, "/cache/clear"))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("POST /cache/clear status = %d, want 204", rec.Code)
		}
	})

	t.Run("concurrent backup", func(t *testing.T) {
		coreClient := &fakeCore{backup: func(context.Context) (*serviceclient.BackupReader, error) {
			return nil, status.Error(codes.AlreadyExists, "another backup is already running")
		}}
		busy := New(Options{Features: activeFeatures(), Core: coreClient, Renderer: &fakeRenderer{}, AdminToken: testAdminToken, Logger: discardLogger()})
		rec := performContractRequest(busy, authorizedRequest(http.MethodGet, "/backup"))
		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("GET /backup while active status = %d, want 429", rec.Code)
		}
	})

	t.Run("backup", func(t *testing.T) {
		rec := performContractRequest(s, authorizedRequest(http.MethodGet, "/backup"))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /backup status = %d, want 200", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/zip" {
			t.Fatalf("GET /backup Content-Type = %q, want application/zip", ct)
		}
	})

	t.Run("backup too large", func(t *testing.T) {
		limited := newTestStack(t, stackOptions{backupMaxFiles: 1})
		rec := performContractRequest(limited.server, authorizedRequest(http.MethodGet, "/backup"))
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("GET /backup over file limit status = %d, want 413", rec.Code)
		}
	})

	t.Run("token unset", func(t *testing.T) {
		unset := newTestStack(t, stackOptions{})
		unset.server.adminToken = ""

		if rec := performContractRequest(unset.server, httptest.NewRequest(http.MethodGet, "/backup", nil)); rec.Code != http.StatusNotFound {
			t.Fatalf("GET /backup with unset token status = %d, want 404", rec.Code)
		}
		if rec := performContractRequest(unset.server, httptest.NewRequest(http.MethodPost, "/cache/clear", nil)); rec.Code != http.StatusNotFound {
			t.Fatalf("POST /cache/clear with unset token status = %d, want 404", rec.Code)
		}
	})
}

func TestOpenAPIContractExtensionSchemas(t *testing.T) {
	_, expanded := loadContractSpec(t)
	for _, name := range []string{
		"gateway.extensionStatus", "gateway.extensionParamStatus", "gateway.extensionRevision",
		"gateway.extensionScope", "gateway.extensionInstallRequest", "gateway.extensionConfigPatch",
	} {
		if _, ok := expanded.Spec().Definitions[name]; !ok {
			t.Errorf("expanded spec is missing definition %q", name)
		}
	}
	installSchema, ok := expanded.Spec().Definitions["gateway.extensionInstallRequest"]
	if !ok {
		t.Fatal("missing install schema")
	}
	validateJSONAgainstSchema(t, "install request", &installSchema, []byte(`{"path":"apps/demo","sourceKind":"local","location":".sources/demo","pin":"v1"}`))
	patchSchema, ok := expanded.Spec().Definitions["gateway.extensionConfigPatch"]
	if !ok {
		t.Fatal("missing patch schema")
	}
	validateJSONAgainstSchema(t, "config patch", &patchSchema, []byte(`{"enabled":true,"trusted":false,"allowlist":["a.com"],"params":{"p":1}}`))

	stack := newTestStack(t, stackOptions{})
	writeGatewayExtensionSource(t, stack.uploads, ".sources/demo", gatewayExtensionConfig, "-- OWO\n")
	handler := stack.server.Handler()
	installRec := httptest.NewRecorder()
	handler.ServeHTTP(installRec, authedJSONRequest(http.MethodPost, "/admin/extensions/install",
		`{"path":"apps/demo","sourceKind":"local","location":".sources/demo"}`))
	if installRec.Code != http.StatusOK {
		t.Fatalf("install status = %d: %s", installRec.Code, installRec.Body.String())
	}
	validateJSONAgainstSchema(t, "install response", responseSchema(t, expanded, "/admin/extensions/install", http.MethodPost, "200"), installRec.Body.Bytes())

	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, authorizedRequest(http.MethodGet, "/admin/extensions"))
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d", listRec.Code)
	}
	validateJSONAgainstSchema(t, "list response", responseSchema(t, expanded, "/admin/extensions", http.MethodGet, "200"), listRec.Body.Bytes())

	getRec := httptest.NewRecorder()
	handler.ServeHTTP(getRec, authorizedRequest(http.MethodGet, "/admin/extensions/item/apps/demo"))
	if getRec.Code != http.StatusOK {
		t.Fatalf("get status = %d", getRec.Code)
	}
	validateJSONAgainstSchema(t, "get response", responseSchema(t, expanded, "/admin/extensions/item/{path}", http.MethodGet, "200"), getRec.Body.Bytes())

	patchRec := httptest.NewRecorder()
	handler.ServeHTTP(patchRec, authedJSONRequest(http.MethodPatch, "/admin/extensions/item/apps/demo", `{"trusted":true}`))
	if patchRec.Code != http.StatusOK {
		t.Fatalf("patch status = %d", patchRec.Code)
	}
	validateJSONAgainstSchema(t, "patch response", responseSchema(t, expanded, "/admin/extensions/item/{path}", http.MethodPatch, "200"), patchRec.Body.Bytes())

	updateRec := httptest.NewRecorder()
	handler.ServeHTTP(updateRec, authedJSONRequest(http.MethodPost, "/admin/extensions/update",
		`{"path":"apps/demo","sourceKind":"local","location":".sources/demo"}`))
	if updateRec.Code != http.StatusOK {
		t.Fatalf("update status = %d", updateRec.Code)
	}
	validateJSONAgainstSchema(t, "update response", responseSchema(t, expanded, "/admin/extensions/update", http.MethodPost, "200"), updateRec.Body.Bytes())
}

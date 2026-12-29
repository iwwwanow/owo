package serviceclient

import (
	"context"
	"net"
	"reflect"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	ext "github.com/iwwwanow/owo/internal/packages/extensions"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type extensionTestServer struct {
	contracts.UnimplementedExtensionManagerServer
	list    func(context.Context, *contracts.ListExtensionsRequest) (*contracts.ListExtensionsResponse, error)
	get     func(context.Context, *contracts.GetExtensionRequest) (*contracts.GetExtensionResponse, error)
	install func(context.Context, *contracts.InstallExtensionRequest) (*contracts.ExtensionStatusResponse, error)
	update  func(context.Context, *contracts.UpdateExtensionRequest) (*contracts.ExtensionStatusResponse, error)
	set     func(context.Context, *contracts.SetExtensionConfigRequest) (*contracts.ExtensionStatusResponse, error)
	catalog func(context.Context, *contracts.ListCatalogExtensionsRequest) (*contracts.ListCatalogExtensionsResponse, error)
}

func (s *extensionTestServer) ListExtensions(ctx context.Context, req *contracts.ListExtensionsRequest) (*contracts.ListExtensionsResponse, error) {
	if s.list != nil {
		return s.list(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}
func (s *extensionTestServer) GetExtension(ctx context.Context, req *contracts.GetExtensionRequest) (*contracts.GetExtensionResponse, error) {
	if s.get != nil {
		return s.get(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}
func (s *extensionTestServer) InstallExtension(ctx context.Context, req *contracts.InstallExtensionRequest) (*contracts.ExtensionStatusResponse, error) {
	if s.install != nil {
		return s.install(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}
func (s *extensionTestServer) UpdateExtension(ctx context.Context, req *contracts.UpdateExtensionRequest) (*contracts.ExtensionStatusResponse, error) {
	if s.update != nil {
		return s.update(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}
func (s *extensionTestServer) SetExtensionConfig(ctx context.Context, req *contracts.SetExtensionConfigRequest) (*contracts.ExtensionStatusResponse, error) {
	if s.set != nil {
		return s.set(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}
func (s *extensionTestServer) ListCatalogExtensions(ctx context.Context, req *contracts.ListCatalogExtensionsRequest) (*contracts.ListCatalogExtensionsResponse, error) {
	if s.catalog != nil {
		return s.catalog(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

func startExtensionClient(t *testing.T, srv *extensionTestServer) *Client {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	contracts.RegisterExtensionManagerServer(server, srv)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
	})
	conn, err := Dial("passthrough:///" + listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	client := New(conn)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestExtensionStatusConversion(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	status := ext.Status{
		Path: "apps/demo", Name: "demo", Description: "desc", Type: ext.TypeServer,
		Version: "1", APIVersion: 1, Permissions: []string{"p"}, Events: []string{"e.f"},
		Scope: ext.Scope{Children: true}, Enabled: true, Trusted: true,
		HTTPAllowlist: []string{"a.com"},
		Params: []ext.ParamStatus{{
			Name: "n", Type: ext.ParamInteger, Required: true,
			HasDefault: true, Default: int64(1), Description: "d",
			HasValue: true, Value: int64(2), HasEffective: true, Effective: int64(2),
		}},
		Revision: &ext.RevisionInfo{
			SourceKind: "local", Source: "local:x", Location: "x", Pin: "p",
			ContentHash: "h", InstalledAt: now, CommittedAt: now,
		},
		Error: "err",
	}
	proto := &contracts.ExtensionStatus{
		Path: status.Path, Name: status.Name, Description: status.Description, Type: string(status.Type),
		Version: status.Version, ApiVersion: 1, Permissions: []string{"p"}, Events: []string{"e.f"},
		ScopeChildren: true, Enabled: true, Trusted: true, HttpAllowlist: []string{"a.com"},
		Params: []*contracts.ParamStatus{{
			Name: "n", Type: "integer", Required: true, HasDefault: true,
			DefaultValue: &contracts.Value{Kind: &contracts.Value_IntegerValue{IntegerValue: 1}},
			Description:  "d", HasValue: true, Value: &contracts.Value{Kind: &contracts.Value_IntegerValue{IntegerValue: 2}},
			HasEffective: true, Effective: &contracts.Value{Kind: &contracts.Value_IntegerValue{IntegerValue: 2}},
		}},
		Revision: &contracts.RevisionInfo{
			SourceKind: "local", Source: "local:x", Location: "x", Pin: "p", ContentHash: "h",
			InstalledAt: timestamppb.New(now), CommittedAt: timestamppb.New(now),
		},
		Error: "err",
	}
	got := extensionStatusFromProto(proto)
	if !reflect.DeepEqual(got, status) {
		t.Errorf("conversion = %+v\nwant %+v", got, status)
	}
	if zero := extensionStatusFromProto(nil); !reflect.DeepEqual(zero, ext.Status{}) {
		t.Errorf("nil status = %+v", zero)
	}
	minimal := extensionStatusFromProto(&contracts.ExtensionStatus{
		Revision: &contracts.RevisionInfo{},
		Params:   []*contracts.ParamStatus{{Name: "p", DefaultValue: &contracts.Value{Kind: &contracts.Value_StringValue{StringValue: "x"}}}},
	})
	if minimal.Revision.InstalledAt.IsZero() == false || minimal.Revision.CommittedAt.IsZero() == false {
		t.Errorf("zero timestamps = %+v", minimal.Revision)
	}
	if minimal.Params[0].Default != "x" {
		t.Errorf("param default = %+v", minimal.Params)
	}
	// Value conversions.
	values := []any{nil, "s", int64(1), float64(1.5), true, 99}
	for _, v := range values {
		got := valueFromProto(valueToProto(v))
		if v == 99 {
			if got != nil {
				t.Errorf("unsupported value = %v", got)
			}
			continue
		}
		if got != v {
			t.Errorf("value roundtrip %v -> %v", v, got)
		}
	}
	if valueFromProto(nil) != nil || valueFromProto(&contracts.Value{}) != nil {
		t.Error("empty value should be nil")
	}
	// Patch conversion.
	enabled := true
	trusted := true
	allow := []string{"a.com"}
	patch := configPatchToProto(ext.ConfigPatch{
		Enabled: &enabled, Trusted: &trusted, Allowlist: &allow,
		Params: map[string]ext.ParamPatch{
			"set":   {Value: int64(5)},
			"reset": {Reset: true},
		},
	})
	if patch.Enabled == nil || !*patch.Enabled || patch.Trusted == nil || !*patch.Trusted || patch.Allowlist == nil || len(patch.Allowlist.Entries) != 1 {
		t.Errorf("patch proto = %+v", patch)
	}
	if patch.Params["set"].GetValue().GetIntegerValue() != 5 || patch.Params["reset"].GetValue() != nil {
		t.Errorf("patch params = %+v", patch.Params)
	}
	if empty := configPatchToProto(ext.ConfigPatch{}); empty.Enabled != nil || empty.Trusted != nil || empty.Allowlist != nil || empty.Params != nil {
		t.Errorf("empty patch proto = %+v", empty)
	}
}

func TestClientExtensionMethods(t *testing.T) {
	ctx := context.Background()
	statusProto := &contracts.ExtensionStatus{Path: "apps/demo", Name: "demo"}
	server := &extensionTestServer{
		list: func(context.Context, *contracts.ListExtensionsRequest) (*contracts.ListExtensionsResponse, error) {
			return &contracts.ListExtensionsResponse{Extensions: []*contracts.ExtensionStatus{statusProto}}, nil
		},
		get: func(_ context.Context, req *contracts.GetExtensionRequest) (*contracts.GetExtensionResponse, error) {
			if req.GetPath() != "apps/demo" {
				return nil, status.Error(codes.NotFound, "missing")
			}
			return &contracts.GetExtensionResponse{Extension: statusProto}, nil
		},
		install: func(_ context.Context, req *contracts.InstallExtensionRequest) (*contracts.ExtensionStatusResponse, error) {
			if req.GetPath() != "apps/demo" || req.GetSourceKind() != "local" || req.GetLocation() != ".src" || req.GetPin() != "p" {
				t.Errorf("install request = %+v", req)
			}
			return &contracts.ExtensionStatusResponse{Extension: statusProto}, nil
		},
		update: func(_ context.Context, req *contracts.UpdateExtensionRequest) (*contracts.ExtensionStatusResponse, error) {
			if req.GetPath() != "apps/demo" || req.GetSourceKind() != "local" || req.GetLocation() != ".src" || req.GetPin() != "p" {
				t.Errorf("update request = %+v", req)
			}
			return &contracts.ExtensionStatusResponse{Extension: statusProto}, nil
		},
		set: func(_ context.Context, req *contracts.SetExtensionConfigRequest) (*contracts.ExtensionStatusResponse, error) {
			if req.GetPath() != "apps/demo" || req.GetPatch().Enabled == nil || *req.GetPatch().Enabled != false {
				t.Errorf("set request = %+v", req)
			}
			return &contracts.ExtensionStatusResponse{Extension: statusProto}, nil
		},
		catalog: func(_ context.Context, req *contracts.ListCatalogExtensionsRequest) (*contracts.ListCatalogExtensionsResponse, error) {
			if req.GetSourceKind() != "native" || req.GetPin() != "v1" {
				t.Errorf("catalog request = %+v", req)
			}
			return &contracts.ListCatalogExtensionsResponse{Entries: []*contracts.CatalogEntry{{
				Path: "demo", Name: "demo", Description: "desc", Type: "client", Version: "1.0.0", ApiVersion: 1, Error: "",
			}}}, nil
		},
	}
	client := startExtensionClient(t, server)
	list, err := client.ListExtensions(ctx)
	if err != nil || len(list) != 1 || list[0].Path != "apps/demo" {
		t.Fatalf("ListExtensions = %+v, %v", list, err)
	}
	if _, err := client.GetExtension(ctx, "apps/demo"); err != nil {
		t.Fatalf("GetExtension: %v", err)
	}
	req := ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".src", Pin: "p"}
	if _, err := client.InstallExtension(ctx, req); err != nil {
		t.Fatalf("InstallExtension: %v", err)
	}
	if _, err := client.UpdateExtension(ctx, req); err != nil {
		t.Fatalf("UpdateExtension: %v", err)
	}
	disabled := false
	if _, err := client.SetExtensionConfig(ctx, "apps/demo", ext.ConfigPatch{Enabled: &disabled}); err != nil {
		t.Fatalf("SetExtensionConfig: %v", err)
	}
	catalogEntries, err := client.ListCatalogExtensions(ctx, "native", "v1")
	if err != nil || len(catalogEntries) != 1 || catalogEntries[0].Path != "demo" ||
		catalogEntries[0].Type != ext.TypeClient || catalogEntries[0].APIVersion != 1 {
		t.Fatalf("ListCatalogExtensions = %+v, %v", catalogEntries, err)
	}

	// Error paths from each method.
	if _, err := client.GetExtension(ctx, "missing"); err == nil {
		t.Error("GetExtension error expected")
	}
	fail := &extensionTestServer{
		list: func(context.Context, *contracts.ListExtensionsRequest) (*contracts.ListExtensionsResponse, error) {
			return nil, status.Error(codes.Internal, "fail")
		},
		get: func(context.Context, *contracts.GetExtensionRequest) (*contracts.GetExtensionResponse, error) {
			return nil, status.Error(codes.Internal, "fail")
		},
		install: func(context.Context, *contracts.InstallExtensionRequest) (*contracts.ExtensionStatusResponse, error) {
			return nil, status.Error(codes.Internal, "fail")
		},
		update: func(context.Context, *contracts.UpdateExtensionRequest) (*contracts.ExtensionStatusResponse, error) {
			return nil, status.Error(codes.Internal, "fail")
		},
		set: func(context.Context, *contracts.SetExtensionConfigRequest) (*contracts.ExtensionStatusResponse, error) {
			return nil, status.Error(codes.Internal, "fail")
		},
		catalog: func(context.Context, *contracts.ListCatalogExtensionsRequest) (*contracts.ListCatalogExtensionsResponse, error) {
			return nil, status.Error(codes.Internal, "fail")
		},
	}
	failing := startExtensionClient(t, fail)
	if _, err := failing.ListExtensions(ctx); err == nil {
		t.Error("ListExtensions error expected")
	}
	if _, err := failing.GetExtension(ctx, "x"); err == nil {
		t.Error("GetExtension error expected")
	}
	if _, err := failing.InstallExtension(ctx, req); err == nil {
		t.Error("InstallExtension error expected")
	}
	if _, err := failing.UpdateExtension(ctx, req); err == nil {
		t.Error("UpdateExtension error expected")
	}
	if _, err := failing.SetExtensionConfig(ctx, "x", ext.ConfigPatch{}); err == nil {
		t.Error("SetExtensionConfig error expected")
	}
	if _, err := failing.ListCatalogExtensions(ctx, "native", "v1"); err == nil {
		t.Error("ListCatalogExtensions error expected")
	}
}

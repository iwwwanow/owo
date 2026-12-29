package extensions

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	ext "github.com/iwwwanow/owo/internal/packages/extensions"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeFeatureRegistry struct {
	status domain.FeatureStatus
	ok     bool
}

func (f fakeFeatureRegistry) Status(string) (domain.FeatureStatus, bool) { return f.status, f.ok }

type fakeManager struct {
	list        func() ([]ext.Status, error)
	get         func(string) (ext.Status, error)
	install     func(ext.InstallRequest) (ext.Status, error)
	update      func(ext.InstallRequest) (ext.Status, error)
	setConfig   func(string, ext.ConfigPatch) (ext.Status, error)
	lastRequest ext.InstallRequest
	lastPatch   ext.ConfigPatch
	lastPath    string
}

func (f *fakeManager) List() ([]ext.Status, error) {
	if f.list != nil {
		return f.list()
	}
	return nil, nil
}
func (f *fakeManager) Get(rel string) (ext.Status, error) {
	f.lastPath = rel
	if f.get != nil {
		return f.get(rel)
	}
	return ext.Status{}, nil
}
func (f *fakeManager) Install(req ext.InstallRequest) (ext.Status, error) {
	f.lastRequest = req
	if f.install != nil {
		return f.install(req)
	}
	return ext.Status{}, nil
}
func (f *fakeManager) Update(req ext.InstallRequest) (ext.Status, error) {
	f.lastRequest = req
	if f.update != nil {
		return f.update(req)
	}
	return ext.Status{}, nil
}
func (f *fakeManager) SetConfig(rel string, patch ext.ConfigPatch) (ext.Status, error) {
	f.lastPath = rel
	f.lastPatch = patch
	if f.setConfig != nil {
		return f.setConfig(rel, patch)
	}
	return ext.Status{}, nil
}

func activeRegistry() fakeFeatureRegistry {
	return fakeFeatureRegistry{status: domain.FeatureStatus{ID: domain.FeatureCoreExtensions, State: domain.FeatureStateActive}, ok: true}
}

func TestGRPCExtensionManagerSuccess(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	statusWithValues := ext.Status{
		Path: "apps/demo", Name: "demo", Description: "desc", Type: ext.TypeServer,
		Version: "1", APIVersion: 1, Permissions: []string{"a.b"}, Events: []string{"x.y"},
		Scope: ext.Scope{Children: true}, Enabled: true, Trusted: true,
		HTTPAllowlist: []string{"example.com"},
		Params: []ext.ParamStatus{{
			Name: "p", Type: ext.ParamInteger, Required: true,
			HasDefault: true, Default: int64(1), Description: "d",
			HasValue: true, Value: int64(2), HasEffective: true, Effective: int64(2),
		}},
		Revision: &ext.RevisionInfo{
			SourceKind: "local", Source: "local:x", Location: "x", Pin: "v1",
			ContentHash: "hash", InstalledAt: now, CommittedAt: now,
		},
	}
	fake := &fakeManager{
		list: func() ([]ext.Status, error) { return []ext.Status{statusWithValues}, nil },
		get:  func(string) (ext.Status, error) { return statusWithValues, nil },
		install: func(req ext.InstallRequest) (ext.Status, error) {
			if req.Path != "apps/demo" || req.SourceKind != "local" || req.Location != ".src" || req.Pin != "p" {
				t.Errorf("install request = %+v", req)
			}
			return statusWithValues, nil
		},
		update: func(req ext.InstallRequest) (ext.Status, error) {
			if req.Path != "apps/demo" {
				t.Errorf("update request = %+v", req)
			}
			return statusWithValues, nil
		},
	}
	server := NewGRPCServer(GRPCServerOptions{Manager: fake, Registry: activeRegistry()})

	list, err := server.ListExtensions(context.Background(), &contracts.ListExtensionsRequest{})
	if err != nil || len(list.GetExtensions()) != 1 {
		t.Fatalf("ListExtensions = %+v, %v", list, err)
	}
	got := list.GetExtensions()[0]
	if got.GetPath() != "apps/demo" || !got.GetScopeChildren() || got.GetRevision().GetContentHash() != "hash" || got.GetParams()[0].GetValue().GetIntegerValue() != 2 {
		t.Errorf("proto status = %+v", got)
	}
	if _, err := server.GetExtension(context.Background(), &contracts.GetExtensionRequest{Path: "apps/demo"}); err != nil {
		t.Fatalf("GetExtension: %v", err)
	}
	if _, err := server.InstallExtension(context.Background(), &contracts.InstallExtensionRequest{Path: "apps/demo", SourceKind: "local", Location: ".src", Pin: "p"}); err != nil {
		t.Fatalf("InstallExtension: %v", err)
	}
	if _, err := server.UpdateExtension(context.Background(), &contracts.UpdateExtensionRequest{Path: "apps/demo", SourceKind: "local", Location: ".src", Pin: "p"}); err != nil {
		t.Fatalf("UpdateExtension: %v", err)
	}
	enabled := false
	trusted := true
	entry := "example.com"
	patchReq := &contracts.SetExtensionConfigRequest{
		Path: "apps/demo",
		Patch: &contracts.ExtensionConfigPatch{
			Enabled:   &enabled,
			Trusted:   &trusted,
			Allowlist: &contracts.AllowlistPatch{Entries: []string{entry}},
			Params: map[string]*contracts.ParamPatch{
				"p":       {Value: &contracts.Value{Kind: &contracts.Value_IntegerValue{IntegerValue: 7}}},
				"reset":   {},
				"niltype": nil,
			},
		},
	}
	if _, err := server.SetExtensionConfig(context.Background(), patchReq); err != nil {
		t.Fatalf("SetExtensionConfig: %v", err)
	}
	if fake.lastPatch.Enabled == nil || *fake.lastPatch.Enabled != false || fake.lastPatch.Trusted == nil || !*fake.lastPatch.Trusted {
		t.Errorf("patch enabled/trusted = %+v", fake.lastPatch)
	}
	if fake.lastPatch.Allowlist == nil || len(*fake.lastPatch.Allowlist) != 1 || (*fake.lastPatch.Allowlist)[0] != entry {
		t.Errorf("patch allowlist = %+v", fake.lastPatch.Allowlist)
	}
	if fake.lastPatch.Params["p"].Reset || fake.lastPatch.Params["p"].Value != int64(7) {
		t.Errorf("patch param p = %+v", fake.lastPatch.Params["p"])
	}
	if !fake.lastPatch.Params["reset"].Reset || !fake.lastPatch.Params["niltype"].Reset {
		t.Errorf("patch reset params = %+v", fake.lastPatch.Params)
	}
}

func TestGRPCExtensionManagerGatingAndErrors(t *testing.T) {
	// Disabled/inactive feature.
	for _, tc := range []struct {
		name string
		reg  fakeFeatureRegistry
		sub  string
	}{
		{"disabled", fakeFeatureRegistry{status: domain.FeatureStatus{ID: domain.FeatureCoreExtensions, State: domain.FeatureStateInactive, Reason: "disabled by config"}, ok: true}, "disabled by config"},
		{"inactive empty reason", fakeFeatureRegistry{status: domain.FeatureStatus{ID: domain.FeatureCoreExtensions, State: domain.FeatureStateInactive}, ok: true}, "feature inactive"},
		{"missing", fakeFeatureRegistry{}, "feature inactive"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := NewGRPCServer(GRPCServerOptions{Manager: &fakeManager{}, Registry: tc.reg})
			_, err := server.ListExtensions(context.Background(), &contracts.ListExtensionsRequest{})
			if status.Code(err) != codes.FailedPrecondition || !strings.Contains(err.Error(), tc.sub) {
				t.Fatalf("error = %v", err)
			}
			st := status.Convert(err)
			if len(st.Details()) != 1 {
				t.Errorf("details = %+v", st.Details())
			}
			checks := []error{
				func() error {
					_, e := server.GetExtension(context.Background(), &contracts.GetExtensionRequest{})
					return e
				}(),
				func() error {
					_, e := server.InstallExtension(context.Background(), &contracts.InstallExtensionRequest{})
					return e
				}(),
				func() error {
					_, e := server.UpdateExtension(context.Background(), &contracts.UpdateExtensionRequest{})
					return e
				}(),
				func() error {
					_, e := server.SetExtensionConfig(context.Background(), &contracts.SetExtensionConfigRequest{})
					return e
				}(),
			}
			for i, check := range checks {
				if status.Code(check) != codes.FailedPrecondition {
					t.Errorf("method %d gating error = %v", i, check)
				}
			}
		})
	}

	// Error mapping on each method.
	errCases := []struct {
		err  error
		code codes.Code
	}{
		{ext.ErrInvalidArgument, codes.InvalidArgument},
		{ext.ErrInvalidManifest, codes.InvalidArgument},
		{ext.ErrInvalidOwnerConfig, codes.InvalidArgument},
		{ext.ErrInvalidMarker, codes.InvalidArgument},
		{ext.ErrNotFound, codes.NotFound},
		{ext.ErrAlreadyExists, codes.AlreadyExists},
		{ext.ErrLimitExceeded, codes.ResourceExhausted},
		{errors.New("boom"), codes.Internal},
	}
	for _, tc := range errCases {
		server := NewGRPCServer(GRPCServerOptions{Manager: &fakeManager{
			list: func() ([]ext.Status, error) { return nil, tc.err },
		}, Registry: activeRegistry()})
		_, err := server.ListExtensions(context.Background(), &contracts.ListExtensionsRequest{})
		if status.Code(err) != tc.code {
			t.Errorf("map %v = %v, want %v", tc.err, status.Code(err), tc.code)
		}
	}
	failed := errors.New("failed")
	fake := &fakeManager{
		get:       func(string) (ext.Status, error) { return ext.Status{}, failed },
		install:   func(ext.InstallRequest) (ext.Status, error) { return ext.Status{}, failed },
		update:    func(ext.InstallRequest) (ext.Status, error) { return ext.Status{}, failed },
		setConfig: func(string, ext.ConfigPatch) (ext.Status, error) { return ext.Status{}, failed },
	}
	server := NewGRPCServer(GRPCServerOptions{Manager: fake, Registry: activeRegistry()})
	if _, err := server.GetExtension(context.Background(), &contracts.GetExtensionRequest{}); status.Code(err) != codes.Internal {
		t.Error("Get error mapping")
	}
	if _, err := server.InstallExtension(context.Background(), &contracts.InstallExtensionRequest{}); status.Code(err) != codes.Internal {
		t.Error("Install error mapping")
	}
	if _, err := server.UpdateExtension(context.Background(), &contracts.UpdateExtensionRequest{}); status.Code(err) != codes.Internal {
		t.Error("Update error mapping")
	}
	if _, err := server.SetExtensionConfig(context.Background(), &contracts.SetExtensionConfigRequest{}); status.Code(err) != codes.Internal {
		t.Error("SetConfig error mapping")
	}
	// Nil patch path.
	fake.setConfig = func(string, ext.ConfigPatch) (ext.Status, error) { return ext.Status{}, nil }
	if _, err := server.SetExtensionConfig(context.Background(), &contracts.SetExtensionConfigRequest{Path: "x"}); err != nil {
		t.Errorf("nil patch: %v", err)
	}
}

func TestValueAndPatchConversions(t *testing.T) {
	values := []any{nil, "s", int64(3), float64(1.5), true, 42}
	for _, v := range values {
		got := valueFromProto(valueToProto(v))
		if v == 42 {
			if got != nil {
				t.Errorf("unsupported value conversion = %v", got)
			}
			continue
		}
		if got != v {
			t.Errorf("value roundtrip %v -> %v", v, got)
		}
	}
	if valueFromProto(&contracts.Value{}) != nil || valueFromProto(nil) != nil {
		t.Error("empty value should convert to nil")
	}
	disabled := true
	patch := configPatchFromProto(&contracts.ExtensionConfigPatch{
		Enabled: &disabled,
		Params: map[string]*contracts.ParamPatch{
			"a": {Value: &contracts.Value{Kind: &contracts.Value_StringValue{StringValue: "x"}}},
		},
	})
	if patch.Enabled == nil || !*patch.Enabled || patch.Params["a"].Value != "x" {
		t.Errorf("patch = %+v", patch)
	}
	if empty := configPatchFromProto(nil); empty.Enabled != nil || empty.Trusted != nil || empty.Allowlist != nil {
		t.Errorf("nil patch = %+v", empty)
	}
	// statusToProto with nil revision and zero timestamps.
	proto := statusToProto(ext.Status{Path: "x"})
	if proto.GetRevision() != nil || proto.GetParams() != nil {
		t.Errorf("minimal proto = %+v", proto)
	}
	proto = statusToProto(ext.Status{
		Revision: &ext.RevisionInfo{},
		Params:   []ext.ParamStatus{{Name: "p", Type: ext.ParamBoolean, Default: true, Value: false, Effective: true}},
	})
	if proto.GetRevision().GetInstalledAt() != nil || proto.GetRevision().GetCommittedAt() != nil {
		t.Errorf("zero timestamps = %+v", proto.GetRevision())
	}
	if !proto.GetParams()[0].GetDefaultValue().GetBooleanValue() {
		t.Errorf("boolean value conversion = %+v", proto.GetParams()[0])
	}
}

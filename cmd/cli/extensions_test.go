package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	ext "github.com/iwwwanow/owo/internal/packages/extensions"
	"google.golang.org/grpc"
)

type fakeCLIClient struct {
	list       func(context.Context) ([]ext.Status, error)
	get        func(context.Context, string) (ext.Status, error)
	install    func(context.Context, ext.InstallRequest) (ext.Status, error)
	update     func(context.Context, ext.InstallRequest) (ext.Status, error)
	set        func(context.Context, string, ext.ConfigPatch) (ext.Status, error)
	catalog    func(context.Context, string, string) ([]ext.CatalogEntry, error)
	installReq ext.InstallRequest
	updateReq  ext.InstallRequest
	setPath    string
	setPatch   ext.ConfigPatch
	catalogSrc string
	catalogPin string
}

func (f *fakeCLIClient) ListExtensions(ctx context.Context) ([]ext.Status, error) {
	if f.list != nil {
		return f.list(ctx)
	}
	return nil, errors.New("list failed")
}
func (f *fakeCLIClient) GetExtension(ctx context.Context, path string) (ext.Status, error) {
	if f.get != nil {
		return f.get(ctx, path)
	}
	return ext.Status{}, errors.New("get failed")
}
func (f *fakeCLIClient) InstallExtension(ctx context.Context, req ext.InstallRequest) (ext.Status, error) {
	f.installReq = req
	if f.install != nil {
		return f.install(ctx, req)
	}
	return ext.Status{}, errors.New("install failed")
}
func (f *fakeCLIClient) UpdateExtension(ctx context.Context, req ext.InstallRequest) (ext.Status, error) {
	f.updateReq = req
	if f.update != nil {
		return f.update(ctx, req)
	}
	return ext.Status{}, errors.New("update failed")
}
func (f *fakeCLIClient) SetExtensionConfig(ctx context.Context, path string, patch ext.ConfigPatch) (ext.Status, error) {
	f.setPath = path
	f.setPatch = patch
	if f.set != nil {
		return f.set(ctx, path, patch)
	}
	return ext.Status{}, errors.New("set failed")
}
func (f *fakeCLIClient) ListCatalogExtensions(ctx context.Context, sourceKind, pin string) ([]ext.CatalogEntry, error) {
	f.catalogSrc = sourceKind
	f.catalogPin = pin
	if f.catalog != nil {
		return f.catalog(ctx, sourceKind, pin)
	}
	return nil, errors.New("catalog failed")
}

type fakeCloser struct{ err error }

func (c fakeCloser) Close() error { return c.err }

func withCLIClient(t *testing.T, client extensionClient, closerErr error) {
	t.Helper()
	oldGetenv, oldDial := cliGetenv, cliDial
	cliGetenv = func(string) string { return "" }
	cliDial = func(string) (extensionClient, io.Closer, error) {
		return client, fakeCloser{err: closerErr}, nil
	}
	t.Cleanup(func() {
		cliGetenv = oldGetenv
		cliDial = oldDial
	})
}

func fullStatus() ext.Status {
	return ext.Status{
		Path: "apps/demo", Name: "demo", Description: "desc", Type: ext.TypeServer,
		Version: "1", APIVersion: 1, Permissions: []string{"a.b"}, Events: []string{"x.y"},
		Scope: ext.Scope{Children: true}, Enabled: true, Trusted: false,
		HTTPAllowlist: []string{"a.com"},
		Params: []ext.ParamStatus{
			{Name: "a", Type: ext.ParamInteger, Required: true, HasDefault: true, Default: int64(1), Description: "d",
				HasValue: true, Value: int64(2), HasEffective: true, Effective: int64(2)},
			{Name: "b", Type: ext.ParamString},
		},
		Revision: &ext.RevisionInfo{SourceKind: "local", Source: "local:x", Location: "x", Pin: "p", ContentHash: "h"},
		Error:    "warning",
	}
}

func TestRunExtensionsUsage(t *testing.T) {
	cases := []struct {
		args []string
		code int
		sub  string
	}{
		{nil, 2, "Usage: owo extensions"},
		{[]string{"help"}, 0, "list"},
		{[]string{"-h"}, 0, "list"},
		{[]string{"--help"}, 0, "list"},
		{[]string{"unknown"}, 2, "unknown extensions command"},
		{[]string{"list", "extra"}, 2, "list takes no arguments"},
		{[]string{"status"}, 2, "status requires"},
		{[]string{"status", "a", "b"}, 2, "status requires"},
		{[]string{"enable"}, 2, "enable/disable requires"},
		{[]string{"disable", "a", "b"}, 2, "enable/disable requires"},
		{[]string{"install", "a"}, 2, "expected <path> <location>"},
		{[]string{"install", "a", "b", "--pin"}, 2, "missing value for --pin"},
		{[]string{"install", "a", "b", "--bad"}, 2, "unknown option"},
		{[]string{"update", "a", "b", "c"}, 2, "expected <path> <location>"},
		{[]string{"set"}, 2, "set requires"},
		{[]string{"set", "a", "b"}, 2, "unexpected argument"},
		{[]string{"set", "a", "--enabled"}, 2, "missing value"},
		{[]string{"set", "a", "--enabled", "bad"}, 2, "invalid boolean"},
		{[]string{"set", "a", "--trusted"}, 2, "missing value"},
		{[]string{"set", "a", "--trusted", "bad"}, 2, "invalid boolean"},
		{[]string{"set", "a", "--allowlist"}, 2, "missing value"},
		{[]string{"set", "a", "--param"}, 2, "missing value"},
		{[]string{"set", "a", "--reset-param"}, 2, "missing value"},
		{[]string{"set", "a", "--reset-param", ""}, 2, "empty parameter name"},
		{[]string{"set", "a", "--param", "bad"}, 2, "expected NAME=VALUE"},
		{[]string{"set", "a", "--param", "=x"}, 2, "expected NAME=VALUE"},
		{[]string{"set", "a", "--bad"}, 2, "unknown option"},
	}
	for _, tc := range cases {
		var buf bytes.Buffer
		code := runExtensions(tc.args, &buf)
		if code != tc.code || !strings.Contains(buf.String(), tc.sub) {
			t.Errorf("runExtensions(%v) = %d %q, want %d containing %q", tc.args, code, buf.String(), tc.code, tc.sub)
		}
	}
	// JSON help via top-level command.
	var buf bytes.Buffer
	if code := run([]string{"extensions", "--help"}, &buf); code != 0 || !strings.Contains(buf.String(), "Usage: owo extensions") {
		t.Errorf("run extensions help = %d %q", code, buf.String())
	}
}

func TestSplitJSONFlag(t *testing.T) {
	clean, jsonOut := splitJSONFlag([]string{"--json", "list"})
	if !jsonOut || len(clean) != 1 || clean[0] != "list" {
		t.Errorf("split = %v %v", clean, jsonOut)
	}
	clean, jsonOut = splitJSONFlag([]string{"--pin", "--json", "install"})
	if !jsonOut || len(clean) != 2 || clean[0] != "--pin" || clean[1] != "install" {
		t.Errorf("flag json = %v %v", clean, jsonOut)
	}
	clean, jsonOut = splitJSONFlag([]string{"--pin", "v1", "install"})
	if jsonOut || len(clean) != 3 || clean[1] != "v1" {
		t.Errorf("value flag = %v %v", clean, jsonOut)
	}
}

func TestRunExtensionsListAndStatus(t *testing.T) {
	t.Run("list human", func(t *testing.T) {
		client := &fakeCLIClient{list: func(context.Context) ([]ext.Status, error) {
			return []ext.Status{fullStatus()}, nil
		}}
		withCLIClient(t, client, errors.New("close ignored"))
		var buf bytes.Buffer
		if code := runExtensions([]string{"list"}, &buf); code != 0 || !strings.Contains(buf.String(), "apps/demo\tdemo\t1\tenabled=true\ttrusted=false") {
			t.Fatalf("list human = %d %q", code, buf.String())
		}
	})
	t.Run("list json and nil", func(t *testing.T) {
		client := &fakeCLIClient{list: func(context.Context) ([]ext.Status, error) { return nil, nil }}
		withCLIClient(t, client, nil)
		var buf bytes.Buffer
		if code := runExtensions([]string{"list", "--json"}, &buf); code != 0 || strings.TrimSpace(buf.String()) != "[]" {
			t.Fatalf("list nil json = %d %q", code, buf.String())
		}
	})
	t.Run("list error", func(t *testing.T) {
		client := &fakeCLIClient{list: func(context.Context) ([]ext.Status, error) { return nil, errors.New("list down") }}
		withCLIClient(t, client, nil)
		var buf bytes.Buffer
		if code := runExtensions([]string{"list"}, &buf); code != 1 || !strings.Contains(buf.String(), "list down") {
			t.Fatalf("list error = %d %q", code, buf.String())
		}
	})
	t.Run("dial error default env", func(t *testing.T) {
		oldGetenv, oldDial := cliGetenv, cliDial
		t.Cleanup(func() { cliGetenv = oldGetenv; cliDial = oldDial })
		var gotAddr string
		cliGetenv = func(key string) string {
			if key == "CORE_ADDR" {
				return "core:1234"
			}
			return ""
		}
		cliDial = func(addr string) (extensionClient, io.Closer, error) {
			gotAddr = addr
			return nil, nil, errors.New("dial failed")
		}
		var buf bytes.Buffer
		if code := runExtensions([]string{"list"}, &buf); code != 1 || !strings.Contains(buf.String(), "dial failed") || gotAddr != "core:1234" {
			t.Fatalf("dial error = %d %q addr=%q", code, buf.String(), gotAddr)
		}
	})
	t.Run("status human full and minimal", func(t *testing.T) {
		client := &fakeCLIClient{get: func(context.Context, string) (ext.Status, error) { return fullStatus(), nil }}
		withCLIClient(t, client, nil)
		var buf bytes.Buffer
		if code := runExtensions([]string{"status", "apps/demo"}, &buf); code != 0 {
			t.Fatalf("status code = %d", code)
		}
		out := buf.String()
		for _, want := range []string{"param a", "param b", "revision", "error: warning", "permissions: a.b"} {
			if !strings.Contains(out, want) {
				t.Errorf("status output missing %q:\n%s", want, out)
			}
		}
		client.get = func(context.Context, string) (ext.Status, error) {
			return ext.Status{Path: "x", Name: "x", Version: "1"}, nil
		}
		buf.Reset()
		if code := runExtensions([]string{"status", "x"}, &buf); code != 0 || !strings.Contains(buf.String(), "x\tx\t1") {
			t.Fatalf("minimal status = %d %q", code, buf.String())
		}
		client.get = func(context.Context, string) (ext.Status, error) { return ext.Status{}, errors.New("missing") }
		buf.Reset()
		if code := runExtensions([]string{"status", "x"}, &buf); code != 1 || !strings.Contains(buf.String(), "missing") {
			t.Fatalf("status error = %d %q", code, buf.String())
		}
	})
	t.Run("json output errors", func(t *testing.T) {
		client := &fakeCLIClient{
			list: func(context.Context) ([]ext.Status, error) { return []ext.Status{fullStatus()}, nil },
			get:  func(context.Context, string) (ext.Status, error) { return fullStatus(), nil },
		}
		withCLIClient(t, client, nil)
		var buf bytes.Buffer
		if code := runExtensions([]string{"status", "--json", "apps/demo"}, &buf); code != 0 || !strings.Contains(buf.String(), `"path": "apps/demo"`) {
			t.Fatalf("status json = %d %q", code, buf.String())
		}
		fail := failWriter{}
		if code := runExtensions([]string{"list", "--json"}, fail); code != 1 {
			t.Errorf("list json write error code = %d", code)
		}
		if code := runExtensions([]string{"status", "--json", "apps/demo"}, fail); code != 1 {
			t.Errorf("status json write error code = %d", code)
		}
	})
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestRunExtensionsInstallUpdateToggle(t *testing.T) {
	for _, update := range []bool{false, true} {
		name := "install"
		if update {
			name = "update"
		}
		t.Run(name+" success", func(t *testing.T) {
			client := &fakeCLIClient{
				install: func(_ context.Context, req ext.InstallRequest) (ext.Status, error) {
					return ext.Status{Path: req.Path, Name: "demo", Version: "1"}, nil
				},
				update: func(_ context.Context, req ext.InstallRequest) (ext.Status, error) {
					return ext.Status{Path: req.Path, Name: "demo", Version: "2"}, nil
				},
			}
			withCLIClient(t, client, nil)
			args := []string{name, "apps/demo", ".sources/demo", "--pin", "v1"}
			var buf bytes.Buffer
			if code := runExtensions(args, &buf); code != 0 {
				t.Fatalf("code = %d output=%q", code, buf.String())
			}
			var got ext.InstallRequest
			if update {
				got = client.updateReq
			} else {
				got = client.installReq
			}
			if got.Path != "apps/demo" || got.SourceKind != "local" || got.Location != ".sources/demo" || got.Pin != "v1" {
				t.Errorf("request = %+v", got)
			}
			// JSON variant.
			buf.Reset()
			if code := runExtensions(append([]string{"--json"}, args...), &buf); code != 0 || !strings.Contains(buf.String(), `"path": "apps/demo"`) {
				t.Errorf("json code=%d output=%q", code, buf.String())
			}
		})
	}
	t.Run("install/update error", func(t *testing.T) {
		client := &fakeCLIClient{
			install: func(context.Context, ext.InstallRequest) (ext.Status, error) {
				return ext.Status{}, errors.New("install fail")
			},
			update: func(context.Context, ext.InstallRequest) (ext.Status, error) {
				return ext.Status{}, errors.New("update fail")
			},
		}
		withCLIClient(t, client, nil)
		for _, sub := range []string{"install", "update"} {
			var buf bytes.Buffer
			if code := runExtensions([]string{sub, "a", "b"}, &buf); code != 1 || !strings.Contains(buf.String(), sub+" fail") {
				t.Errorf("%s error = %d %q", sub, code, buf.String())
			}
		}
	})
	for _, enabled := range []bool{true, false} {
		name := "enable"
		if !enabled {
			name = "disable"
		}
		t.Run(name, func(t *testing.T) {
			client := &fakeCLIClient{set: func(_ context.Context, path string, patch ext.ConfigPatch) (ext.Status, error) {
				return ext.Status{Path: path, Name: "demo", Version: "1", Enabled: patch.Enabled != nil && *patch.Enabled}, nil
			}}
			withCLIClient(t, client, nil)
			var buf bytes.Buffer
			if code := runExtensions([]string{name, "apps/demo"}, &buf); code != 0 {
				t.Fatalf("code = %d output=%q", code, buf.String())
			}
			if client.setPath != "apps/demo" || client.setPatch.Enabled == nil || *client.setPatch.Enabled != enabled {
				t.Errorf("patch = %+v path=%s", client.setPatch, client.setPath)
			}
		})
	}
	t.Run("toggle error and json error", func(t *testing.T) {
		client := &fakeCLIClient{set: func(context.Context, string, ext.ConfigPatch) (ext.Status, error) {
			return ext.Status{}, errors.New("toggle fail")
		}}
		withCLIClient(t, client, nil)
		var buf bytes.Buffer
		if code := runExtensions([]string{"enable", "a"}, &buf); code != 1 || !strings.Contains(buf.String(), "toggle fail") {
			t.Fatalf("toggle error = %d %q", code, buf.String())
		}
		client.set = func(context.Context, string, ext.ConfigPatch) (ext.Status, error) {
			return ext.Status{Path: "a", Name: "a", Version: "1"}, nil
		}
		if code := runExtensions([]string{"enable", "--json", "a"}, failWriter{}); code != 1 {
			t.Errorf("toggle json write error code = %d", code)
		}
	})
}

func TestRunExtensionsCatalogAndSourceFlags(t *testing.T) {
	t.Run("catalog human and json", func(t *testing.T) {
		client := &fakeCLIClient{catalog: func(context.Context, string, string) ([]ext.CatalogEntry, error) {
			return []ext.CatalogEntry{
				{Path: "demo", Name: "demo", Type: ext.TypeClient, Version: "1.0.0", APIVersion: 1},
				{Path: "broken", Error: "bad config"},
			}, nil
		}}
		withCLIClient(t, client, nil)
		var buf bytes.Buffer
		if code := runExtensions([]string{"catalog", "--source", "native", "--pin", "v1"}, &buf); code != 0 {
			t.Fatalf("catalog code = %d output=%q", code, buf.String())
		}
		if !strings.Contains(buf.String(), "demo\tdemo\t1.0.0\ttype=client\tapiVersion=1") || !strings.Contains(buf.String(), "broken") || !strings.Contains(buf.String(), "error=bad config") {
			t.Errorf("catalog output = %q", buf.String())
		}
		if client.catalogSrc != "native" || client.catalogPin != "v1" {
			t.Errorf("catalog args = %q %q", client.catalogSrc, client.catalogPin)
		}
		buf.Reset()
		if code := runExtensions([]string{"--json", "catalog", "--source", "community", "--pin", "v2"}, &buf); code != 0 {
			t.Fatalf("catalog json code = %d", code)
		}
		if !strings.Contains(buf.String(), `"path": "demo"`) {
			t.Errorf("catalog json output = %q", buf.String())
		}
		if client.catalogSrc != "community" || client.catalogPin != "v2" {
			t.Errorf("catalog json args = %q %q", client.catalogSrc, client.catalogPin)
		}
	})
	t.Run("catalog nil entries json", func(t *testing.T) {
		client := &fakeCLIClient{catalog: func(context.Context, string, string) ([]ext.CatalogEntry, error) {
			return nil, nil
		}}
		withCLIClient(t, client, nil)
		var buf bytes.Buffer
		if code := runExtensions([]string{"catalog", "--json", "--source", "native", "--pin", "v1"}, &buf); code != 0 || !strings.Contains(buf.String(), "[]") {
			t.Errorf("nil catalog code=%d output=%q", code, buf.String())
		}
	})
	t.Run("catalog errors", func(t *testing.T) {
		client := &fakeCLIClient{catalog: func(context.Context, string, string) ([]ext.CatalogEntry, error) {
			return nil, errors.New("catalog failed")
		}}
		withCLIClient(t, client, nil)
		var buf bytes.Buffer
		if code := runExtensions([]string{"catalog", "--source", "native", "--pin", "v1"}, &buf); code != 1 || !strings.Contains(buf.String(), "catalog failed") {
			t.Errorf("catalog error code=%d output=%q", code, buf.String())
		}
		client.catalog = func(context.Context, string, string) ([]ext.CatalogEntry, error) {
			return []ext.CatalogEntry{{Path: "demo"}}, nil
		}
		if code := runExtensions([]string{"catalog", "--json", "--source", "native", "--pin", "v1"}, failWriter{}); code != 1 {
			t.Errorf("catalog json write code = %d", code)
		}
	})
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"missing source flag", []string{"catalog", "--pin", "v1"}},
		{"missing pin flag", []string{"catalog", "--source", "native"}},
		{"missing source value", []string{"catalog", "--source"}},
		{"missing pin value", []string{"catalog", "--pin"}},
		{"unknown option", []string{"catalog", "--bad"}},
		{"local source", []string{"catalog", "--source", "local", "--pin", "v1"}},
		{"empty pin", []string{"catalog", "--source", "native", "--pin", ""}},
	} {
		t.Run("catalog usage "+tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if code := runExtensions(tc.args, &buf); code != 2 {
				t.Errorf("code = %d output=%q", code, buf.String())
			}
		})
	}
	t.Run("install source flags", func(t *testing.T) {
		client := &fakeCLIClient{
			install: func(_ context.Context, req ext.InstallRequest) (ext.Status, error) {
				return ext.Status{Path: req.Path, Name: "demo", Version: "1"}, nil
			},
		}
		withCLIClient(t, client, nil)
		var buf bytes.Buffer
		if code := runExtensions([]string{"install", "apps/demo", "demo", "--source", "native", "--pin", "v1"}, &buf); code != 0 {
			t.Fatalf("install code=%d output=%q", code, buf.String())
		}
		if client.installReq.SourceKind != "native" || client.installReq.Pin != "v1" {
			t.Errorf("install req = %+v", client.installReq)
		}
		for _, args := range [][]string{
			{"install", "a", "b", "--source"},
			{"install", "a", "b", "--source", "other"},
			{"install", "a", "b", "--unknown"},
		} {
			buf.Reset()
			if code := runExtensions(args, &buf); code != 2 {
				t.Errorf("args %v code = %d output=%q", args, code, buf.String())
			}
		}
	})
}

func TestRunExtensionsSet(t *testing.T) {
	status := ext.Status{
		Path: "apps/demo", Name: "demo", Version: "1",
		Params: []ext.ParamStatus{
			{Name: "s", Type: ext.ParamString},
			{Name: "i", Type: ext.ParamInteger},
			{Name: "n", Type: ext.ParamNumber},
			{Name: "b", Type: ext.ParamBoolean},
		},
	}
	t.Run("all flags success", func(t *testing.T) {
		client := &fakeCLIClient{
			get: func(context.Context, string) (ext.Status, error) { return status, nil },
			set: func(_ context.Context, path string, patch ext.ConfigPatch) (ext.Status, error) {
				return ext.Status{Path: path, Name: "demo", Version: "1"}, nil
			},
		}
		withCLIClient(t, client, nil)
		var buf bytes.Buffer
		args := []string{
			"set", "apps/demo", "--enabled", "false", "--trusted", "true", "--allowlist", "a.com, b.com",
			"--param", "s=hello", "--param", "i=10", "--param", "n=1.5", "--param", "b=true",
			"--reset-param", "s",
		}
		if code := runExtensions(args, &buf); code != 0 {
			t.Fatalf("set code=%d output=%q", code, buf.String())
		}
		patch := client.setPatch
		if patch.Enabled == nil || *patch.Enabled || patch.Trusted == nil || !*patch.Trusted {
			t.Errorf("boolean patch = %+v", patch)
		}
		if patch.Allowlist == nil || len(*patch.Allowlist) != 2 || (*patch.Allowlist)[1] != "b.com" {
			t.Errorf("allowlist patch = %+v", patch.Allowlist)
		}
		if !patch.Params["s"].Reset || patch.Params["i"].Value != int64(10) || patch.Params["n"].Value != 1.5 || patch.Params["b"].Value != true {
			t.Errorf("params patch = %+v", patch.Params)
		}
	})
	t.Run("clear allowlist", func(t *testing.T) {
		var gotPatch ext.ConfigPatch
		client := &fakeCLIClient{
			set: func(_ context.Context, _ string, patch ext.ConfigPatch) (ext.Status, error) {
				gotPatch = patch
				return ext.Status{Path: "a", Name: "a", Version: "1"}, nil
			},
		}
		withCLIClient(t, client, nil)
		if code := runExtensions([]string{"set", "a", "--allowlist", ""}, new(bytes.Buffer)); code != 0 {
			t.Fatalf("code = %d", code)
		}
		if gotPatch.Allowlist == nil || len(*gotPatch.Allowlist) != 0 {
			t.Errorf("allowlist = %+v", gotPatch.Allowlist)
		}
		// No params means Get is not called.
		client.get = func(context.Context, string) (ext.Status, error) {
			t.Fatal("Get should not be called without params")
			return ext.Status{}, nil
		}
		if code := runExtensions([]string{"set", "a", "--enabled", "true"}, new(bytes.Buffer)); code != 0 {
			t.Fatalf("toggle set code = %d", code)
		}
	})
	t.Run("param errors and json", func(t *testing.T) {
		client := &fakeCLIClient{get: func(context.Context, string) (ext.Status, error) { return status, nil }}
		withCLIClient(t, client, nil)
		for _, args := range [][]string{
			{"set", "apps/demo", "--param", "missing=1"},
			{"set", "apps/demo", "--reset-param", "missing"},
			{"set", "apps/demo", "--param", "i=bad"},
			{"set", "apps/demo", "--param", "n=bad"},
			{"set", "apps/demo", "--param", "b=bad"},
		} {
			var buf bytes.Buffer
			if code := runExtensions(args, &buf); code != 1 {
				t.Errorf("%v code = %d output=%q", args, code, buf.String())
			}
		}
		client.get = func(context.Context, string) (ext.Status, error) { return ext.Status{}, errors.New("get fail") }
		var buf bytes.Buffer
		if code := runExtensions([]string{"set", "apps/demo", "--param", "i=1"}, &buf); code != 1 || !strings.Contains(buf.String(), "get fail") {
			t.Errorf("get fail = %d %q", code, buf.String())
		}
		client.get = func(context.Context, string) (ext.Status, error) { return status, nil }
		client.set = func(context.Context, string, ext.ConfigPatch) (ext.Status, error) {
			return ext.Status{}, errors.New("set fail")
		}
		buf.Reset()
		if code := runExtensions([]string{"set", "apps/demo", "--enabled", "true"}, &buf); code != 1 || !strings.Contains(buf.String(), "set fail") {
			t.Errorf("set fail = %d %q", code, buf.String())
		}
		client.set = func(context.Context, string, ext.ConfigPatch) (ext.Status, error) {
			return ext.Status{Path: "a", Name: "a", Version: "1"}, nil
		}
		buf.Reset()
		if code := runExtensions([]string{"set", "--json", "a"}, &buf); code != 0 || !strings.Contains(buf.String(), `"path": "a"`) {
			t.Errorf("set json = %d %q", code, buf.String())
		}
	})
	t.Run("parseParamValue unsupported", func(t *testing.T) {
		if _, err := parseParamValue(ext.ParamType("bad"), "x"); err == nil {
			t.Fatal("unsupported type expected error")
		}
	})
}

func TestDefaultExtensionClient(t *testing.T) {
	oldDial := serviceclientDial
	t.Cleanup(func() { serviceclientDial = oldDial })
	serviceclientDial = func(string) (*grpc.ClientConn, error) { return nil, errors.New("dial fail") }
	if _, _, err := defaultExtensionClient("addr"); err == nil {
		t.Fatal("expected dial error")
	}
	serviceclientDial = oldDial
	client, closer, err := defaultExtensionClient("passthrough:///127.0.0.1:1")
	if err != nil || client == nil || closer == nil {
		t.Fatalf("defaultExtensionClient = %v %v %v", client, closer, err)
	}
	_ = closer.Close()
}

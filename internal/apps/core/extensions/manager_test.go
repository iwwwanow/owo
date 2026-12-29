package extensions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/domain"
	ext "github.com/iwwwanow/owo/internal/packages/extensions"
	"github.com/iwwwanow/owo/internal/packages/layout"
)

const sourceServerConfig = `name: demo
description: Demo extension
type: server
version: "1.0.0"
apiVersion: 1
permissions: [content.read]
events: [resource.changed]
params:
  threshold:
    type: integer
    default: 10
  label:
    type: string
    required: true
    default: hello
enabled: false
trusted: true
http:
  allowlist: [evil.example]
`

func setupManager(t *testing.T) (*Manager, layout.Paths) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "owo")
	paths := layout.Paths{
		Root:       root,
		Uploads:    filepath.Join(root, "uploads"),
		Data:       filepath.Join(root, "data"),
		Keys:       filepath.Join(root, "keys"),
		Extensions: filepath.Join(root, "extensions"),
		Logs:       filepath.Join(root, "logs"),
		Cache:      filepath.Join(root, "cache"),
		Private:    filepath.Join(root, "private"),
	}
	if err := paths.Ensure(); err != nil {
		t.Fatalf("paths.Ensure: %v", err)
	}
	return New(Options{Paths: paths}), paths
}

func writeFile(t *testing.T, full, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeSource(t *testing.T, paths layout.Paths, location, config, entryName, entryBody string) {
	t.Helper()
	dir := filepath.Join(paths.Uploads, filepath.FromSlash(location))
	writeFile(t, filepath.Join(dir, domain.ConfigFileYAML), config)
	writeFile(t, filepath.Join(dir, entryName), entryBody)
}

func writeServerSource(t *testing.T, paths layout.Paths, location, config string) {
	t.Helper()
	if !strings.HasPrefix(location, ".sources/") {
		location = location + "/.meta"
	}
	writeSource(t, paths, location, config, "index.lua", "-- OWO\ndemo\n")
}

func TestInstallListGetUpdateAndSetConfig(t *testing.T) {
	m, paths := setupManager(t)
	sourceLocation := ".sources/demo"
	writeServerSource(t, paths, sourceLocation, sourceServerConfig)
	writeFile(t, filepath.Join(paths.Uploads, filepath.FromSlash(sourceLocation), "sub", "data.txt"), "payload")

	installed, err := m.Install(ext.InstallRequest{
		Path: "apps/demo", SourceKind: "local", Location: sourceLocation, Pin: "v1",
	})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if installed.Path != "apps/demo" || installed.Name != "demo" || installed.Version != "1.0.0" || installed.Type != ext.TypeServer {
		t.Errorf("installed status = %+v", installed)
	}
	if !installed.Enabled || installed.Trusted || len(installed.HTTPAllowlist) != 0 {
		t.Errorf("owner fields must be defaults, got enabled=%v trusted=%v allowlist=%v", installed.Enabled, installed.Trusted, installed.HTTPAllowlist)
	}
	if installed.Revision == nil || installed.Revision.SourceKind != "local" || installed.Revision.Location != sourceLocation || installed.Revision.Pin != "v1" || installed.Revision.ContentHash == "" {
		t.Errorf("revision = %+v", installed.Revision)
	}
	if installed.Error != "" {
		t.Errorf("installed error = %q", installed.Error)
	}
	if len(installed.Params) != 2 || installed.Params[0].Name != "label" || installed.Params[1].Name != "threshold" {
		t.Fatalf("params = %+v", installed.Params)
	}
	if !installed.Params[1].HasEffective || installed.Params[1].Effective != int64(10) {
		t.Errorf("threshold effective = %+v", installed.Params[1])
	}
	if installed.Scope.Children {
		t.Error("scope children default should be false")
	}

	active := filepath.Join(paths.Uploads, "apps", "demo", ".meta")
	info, err := os.Lstat(active)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("active copy is not a real directory: %v %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(active, "sub", "data.txt")); err != nil {
		t.Errorf("active copy missing sub file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Extensions, sha256Hex("local:"+sourceLocation), sha256Hex("apps/demo"), installed.Revision.ContentHash)); err != nil {
		t.Errorf("revision directory missing: %v", err)
	}

	list, err := m.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].Path != "apps/demo" {
		t.Fatalf("list = %+v", list)
	}
	got, err := m.Get("apps/demo")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "demo" || got.Revision == nil {
		t.Errorf("Get = %+v", got)
	}

	disabled := false
	trusted := true
	allow := []string{"example.com:443", "10.0.0.1"}
	value := int64(25)
	updated, err := m.SetConfig("apps/demo", ext.ConfigPatch{
		Enabled: &disabled, Trusted: &trusted, Allowlist: &allow,
		Params: map[string]ext.ParamPatch{"threshold": {Value: value}, "label": {Reset: true}},
	})
	if err != nil {
		t.Fatalf("SetConfig: %v", err)
	}
	if updated.Enabled || !updated.Trusted || len(updated.HTTPAllowlist) != 2 || updated.Params[1].Value != int64(25) {
		t.Errorf("updated = %+v", updated)
	}
	if updated.Params[0].HasValue {
		t.Errorf("label value should be reset: %+v", updated.Params[0])
	}

	// Idempotent update keeps the revision and owner config.
	revBefore := updated.Revision
	same, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: sourceLocation})
	if err != nil {
		t.Fatalf("Update idempotent: %v", err)
	}
	if same.Revision == nil || same.Revision.InstalledAt != revBefore.InstalledAt || same.Enabled || !same.Trusted {
		t.Errorf("idempotent update status = %+v", same)
	}
	metaFiles := countMetaFiles(t, paths.Extensions)
	if metaFiles != 1 {
		t.Errorf("revision meta count after idempotent update = %d, want 1", metaFiles)
	}

	// New source version creates a new revision and preserves owner config.
	v2 := strings.Replace(sourceServerConfig, `version: "1.0.0"`, `version: "1.1.0"`, 1)
	writeServerSource(t, paths, sourceLocation, v2)
	writeFile(t, filepath.Join(paths.Uploads, filepath.FromSlash(sourceLocation), "v2.txt"), "v2")
	upgraded, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: sourceLocation, Pin: "v2"})
	if err != nil {
		t.Fatalf("Update v2: %v", err)
	}
	if upgraded.Version != "1.1.0" || upgraded.Enabled || !upgraded.Trusted || upgraded.Params[1].Value != int64(25) {
		t.Errorf("upgraded = %+v", upgraded)
	}
	if upgraded.Revision.ContentHash == revBefore.ContentHash {
		t.Error("new version should have a new content hash")
	}
	if got := countMetaFiles(t, paths.Extensions); got != 2 {
		t.Errorf("revision meta count after upgrade = %d, want 2", got)
	}
	if _, err := os.Stat(filepath.Join(active, "v2.txt")); err != nil {
		t.Errorf("new active file missing: %v", err)
	}

	// Reusing v1 source: old committed revision exists, active repaired/idempotent.
	if err := os.Remove(filepath.Join(paths.Uploads, filepath.FromSlash(sourceLocation), "v2.txt")); err != nil {
		t.Fatal(err)
	}
	writeServerSource(t, paths, sourceLocation, sourceServerConfig)
	reused, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: sourceLocation})
	if err != nil {
		t.Fatalf("Update reuse v1: %v", err)
	}
	if reused.Version != "1.0.0" || reused.Revision.ContentHash != revBefore.ContentHash {
		t.Errorf("reused status = %+v", reused)
	}
}

func countMetaFiles(t *testing.T, root string) int {
	t.Helper()
	count := 0
	err := filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && strings.HasSuffix(info.Name(), metaSuffix) {
			count++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return count
}

func TestInstallUpdateErrors(t *testing.T) {
	m, paths := setupManager(t)
	writeServerSource(t, paths, ".sources/good", sourceServerConfig)

	cases := []struct {
		name string
		req  ext.InstallRequest
		want error
		sub  string
	}{
		{"source kind", ext.InstallRequest{Path: "x", SourceKind: "github", Location: ".sources/good"}, ext.ErrInvalidArgument, "source kind"},
		{"bad target", ext.InstallRequest{Path: "../x", SourceKind: "local", Location: ".sources/good"}, ext.ErrInvalidArgument, "relative path"},
		{"bad location", ext.InstallRequest{Path: "x", SourceKind: "local", Location: "../good"}, ext.ErrInvalidArgument, "relative path"},
		{"reserved target", ext.InstallRequest{Path: ".owo.tmp/x", SourceKind: "local", Location: ".sources/good"}, ext.ErrInvalidArgument, "reserved"},
		{"same path", ext.InstallRequest{Path: ".sources/good", SourceKind: "local", Location: ".sources/good"}, ext.ErrInvalidArgument, "nested"},
		{"nested source", ext.InstallRequest{Path: ".sources", SourceKind: "local", Location: ".sources/good"}, ext.ErrInvalidArgument, "nested"},
		{"missing source", ext.InstallRequest{Path: "x", SourceKind: "local", Location: ".sources/missing"}, ext.ErrInvalidArgument, "not found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := m.Install(tc.req)
			if err == nil {
				t.Fatal("Install expected error")
			}
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), tc.sub) {
				t.Errorf("error = %v, want %v containing %q", err, tc.want, tc.sub)
			}
		})
	}

	if _, err := m.Install(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Install(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); !errors.Is(err, ext.ErrAlreadyExists) {
		t.Errorf("duplicate install error = %v", err)
	}

	// Source not a directory.
	writeFile(t, filepath.Join(paths.Uploads, ".sources", "file"), "x")
	if _, err := m.Install(ext.InstallRequest{Path: "a", SourceKind: "local", Location: ".sources/file"}); !errors.Is(err, ext.ErrInvalidArgument) || !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("file source error = %v", err)
	}

	// Missing config, invalid manifest and invalid marker.
	writeFile(t, filepath.Join(paths.Uploads, ".sources", "noconfig", "index.lua"), "-- OWO\n")
	if _, err := m.Install(ext.InstallRequest{Path: "a", SourceKind: "local", Location: ".sources/noconfig"}); !errors.Is(err, ext.ErrInvalidArgument) || !strings.Contains(err.Error(), "config.yaml") {
		t.Errorf("noconfig error = %v", err)
	}
	writeFile(t, filepath.Join(paths.Uploads, ".sources", "badmanifest", "config.yaml"), "bad: true\n")
	writeFile(t, filepath.Join(paths.Uploads, ".sources", "badmanifest", "index.lua"), "-- OWO\n")
	if _, err := m.Install(ext.InstallRequest{Path: "a", SourceKind: "local", Location: ".sources/badmanifest"}); !errors.Is(err, ext.ErrInvalidManifest) {
		t.Errorf("badmanifest error = %v", err)
	}
	writeServerSource(t, paths, ".sources/badmarker", sourceServerConfig)
	writeFile(t, filepath.Join(paths.Uploads, ".sources", "badmarker", "index.lua"), "not marker")
	if _, err := m.Install(ext.InstallRequest{Path: "a", SourceKind: "local", Location: ".sources/badmarker"}); !errors.Is(err, ext.ErrInvalidMarker) {
		t.Errorf("badmarker error = %v", err)
	}
	// Package owner fields cannot satisfy a required param without default.
	requiredNoDefault := strings.Replace(sourceServerConfig, "    required: true\n    default: hello\n", "    required: true\n    value: package\n", 1)
	writeServerSource(t, paths, ".sources/reqpkg", requiredNoDefault)
	if _, err := m.Install(ext.InstallRequest{Path: "a", SourceKind: "local", Location: ".sources/reqpkg"}); !errors.Is(err, ext.ErrInvalidOwnerConfig) {
		t.Errorf("reqpkg error = %v", err)
	}

	// Source with symlink / irregular file.
	symSource := ".sources/symlink"
	writeServerSource(t, paths, symSource, sourceServerConfig)
	if err := os.Symlink("index.lua", filepath.Join(paths.Uploads, filepath.FromSlash(symSource), "link.lua")); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Install(ext.InstallRequest{Path: "a", SourceKind: "local", Location: symSource}); !errors.Is(err, ext.ErrInvalidArgument) || !strings.Contains(err.Error(), "symlink in source") {
		t.Errorf("symlink source error = %v", err)
	}
	// Source location with symlink component.
	if err := os.Symlink(filepath.Join(paths.Uploads, ".sources", "good"), filepath.Join(paths.Uploads, ".sources", "linkdir")); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Install(ext.InstallRequest{Path: "a", SourceKind: "local", Location: ".sources/linkdir"}); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("linkdir source error = %v", err)
	}

	// Target parent is a file, target itself is symlink/file.
	writeFile(t, filepath.Join(paths.Uploads, "parentfile"), "x")
	if _, err := m.Install(ext.InstallRequest{Path: "parentfile/child", SourceKind: "local", Location: ".sources/good"}); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("parent file error = %v", err)
	}
	if err := os.Symlink(filepath.Join(paths.Uploads, "apps"), filepath.Join(paths.Uploads, "symtarget")); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Install(ext.InstallRequest{Path: "symtarget/x", SourceKind: "local", Location: ".sources/good"}); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("symlink parent error = %v", err)
	}
	if _, err := m.Install(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); !errors.Is(err, ext.ErrAlreadyExists) {
		t.Errorf("existing target error = %v", err)
	}

	// Update errors.
	if _, err := m.Update(ext.InstallRequest{Path: "missing/ext", SourceKind: "local", Location: ".sources/good"}); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("update missing error = %v", err)
	}
	if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/missing"}); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("update missing source error = %v", err)
	}
	writeFile(t, filepath.Join(paths.Uploads, "plainfile"), "x")
	if _, err := m.Update(ext.InstallRequest{Path: "plainfile", SourceKind: "local", Location: ".sources/good"}); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("update file target error = %v", err)
	}
	// Existing target with no config.yaml.
	if err := os.MkdirAll(filepath.Join(paths.Uploads, "emptyext"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Update(ext.InstallRequest{Path: "emptyext", SourceKind: "local", Location: ".sources/good"}); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("update no config error = %v", err)
	}
	// Incompatible owner config on update: remove a param that has owner value.
	writeFile(t, filepath.Join(paths.Uploads, "apps", "demo", ".meta", "config.yaml"), strings.Replace(mustRead(t, filepath.Join(paths.Uploads, "apps", "demo", ".meta", "config.yaml")), "  threshold:\n    type: integer\n    required: false\n    default: 10\n    value: 25\n", "", 1))
	writeServerSource(t, paths, ".sources/good", strings.Replace(sourceServerConfig, "enabled: false\ntrusted: true\nhttp:\n  allowlist: [evil.example]\n", "", 1))
	// Also corrupt one existing config case.
	writeFile(t, filepath.Join(paths.Uploads, "apps", "demo", ".meta", "config.yaml"), "bad: true\n")
	if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("update corrupt active config error = %v", err)
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSetConfigErrors(t *testing.T) {
	m, paths := setupManager(t)
	writeServerSource(t, paths, ".sources/demo", sourceServerConfig)
	if _, err := m.Install(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/demo"}); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(paths.Uploads, "file.txt"), "x")
	allowBad := []string{"bad host"}
	allowGood := []string{"ok.example"}
	badInt := "bad"
	badReset := true
	_ = badReset

	cases := []struct {
		name  string
		path  string
		patch ext.ConfigPatch
		want  error
		sub   string
	}{
		{"missing", "missing/ext", ext.ConfigPatch{}, ext.ErrNotFound, ""},
		{"file target", "file.txt", ext.ConfigPatch{}, ext.ErrInvalidArgument, "not a directory"},
		{"bad allowlist", "apps/demo", ext.ConfigPatch{Allowlist: &allowBad}, ext.ErrInvalidArgument, "allowlist"},
		{"unknown param", "apps/demo", ext.ConfigPatch{Params: map[string]ext.ParamPatch{"missing": {Value: int64(1)}}}, ext.ErrInvalidArgument, "unknown parameter"},
		{"bad param type", "apps/demo", ext.ConfigPatch{Params: map[string]ext.ParamPatch{"threshold": {Value: badInt}}}, ext.ErrInvalidArgument, "parameter"},
		{"bad path", "../x", ext.ConfigPatch{}, ext.ErrInvalidArgument, ""},
		{"valid allow", "apps/demo", ext.ConfigPatch{Allowlist: &allowGood}, nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := m.SetConfig(tc.path, tc.patch)
			if tc.want == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if !errors.Is(err, tc.want) || (tc.sub != "" && !strings.Contains(err.Error(), tc.sub)) {
				t.Errorf("error = %v, want %v containing %q", err, tc.want, tc.sub)
			}
		})
	}

	// Missing config and invalid config.
	if err := os.MkdirAll(filepath.Join(paths.Uploads, "noconf"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetConfig("noconf", ext.ConfigPatch{}); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("noconf error = %v", err)
	}
	writeFile(t, filepath.Join(paths.Uploads, "apps", "demo", ".meta", "config.yaml"), "bad: true\n")
	if _, err := m.SetConfig("apps/demo", ext.ConfigPatch{}); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("invalid config error = %v", err)
	}
}

func TestListAndGetInspection(t *testing.T) {
	m, paths := setupManager(t)
	// Uploads missing returns error from List.
	mMissing := New(Options{Paths: paths})
	if err := os.RemoveAll(paths.Uploads); err != nil {
		t.Fatal(err)
	}
	if _, err := mMissing.List(); err == nil {
		t.Fatal("List without uploads expected error")
	}
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}

	// Valid extension, invalid manifest extension, marker error extension, hidden dirs/files.
	writeServerSource(t, paths, "apps/valid", sourceServerConfig)
	if err := os.Remove(filepath.Join(paths.Uploads, ".sources", "valid", "config.yaml")); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(paths.Uploads, "apps", "badmanifest", ".meta", "config.yaml"), "bad: true\n")
	writeFile(t, filepath.Join(paths.Uploads, "apps", "badmarker", ".meta", "config.yaml"), sourceServerConfig)
	writeFile(t, filepath.Join(paths.Uploads, "apps", "badmarker", ".meta", "index.lua"), "no marker")
	writeFile(t, filepath.Join(paths.Uploads, ".hidden", "config.yaml"), "bad: true\n")
	writeFile(t, filepath.Join(paths.Uploads, "top.txt"), "x")
	if err := os.Symlink(filepath.Join(paths.Uploads, "apps"), filepath.Join(paths.Uploads, "alias")); err != nil {
		t.Fatal(err)
	}
	list, err := m.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("list len = %d: %+v", len(list), list)
	}
	if list[0].Path != "apps/badmanifest" || list[0].Error == "" {
		t.Errorf("badmanifest status = %+v", list[0])
	}
	if list[1].Path != "apps/badmarker" || !strings.Contains(list[1].Error, "marker") {
		t.Errorf("badmarker status = %+v", list[1])
	}
	if list[2].Path != "apps/valid" || list[2].Name != "demo" || list[2].Error != "" {
		t.Errorf("valid status = %+v", list[2])
	}

	if _, err := m.Get("apps/missing"); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("Get missing error = %v", err)
	}
	if _, err := m.Get("alias/valid"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("Get symlink component error = %v", err)
	}
	if _, err := m.Get("top.txt"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("Get file error = %v", err)
	}
	if _, err := m.Get("apps/no-config"); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("Get no dir error = %v", err)
	}
	if err := os.MkdirAll(filepath.Join(paths.Uploads, "apps", "no-config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Get("apps/no-config"); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("Get no config error = %v", err)
	}
	bad, err := m.Get("apps/badmanifest")
	if err != nil || bad.Error == "" {
		t.Errorf("Get badmanifest = %+v, %v", bad, err)
	}
	marker, err := m.Get("apps/badmarker")
	if err != nil || !strings.Contains(marker.Error, "marker") {
		t.Errorf("Get badmarker = %+v, %v", marker, err)
	}

	// Config path is a directory rather than regular file.
	if err := os.MkdirAll(filepath.Join(paths.Uploads, "apps", "dirconfig", ".meta", "config.yaml"), 0o755); err != nil {
		t.Fatal(err)
	}
	dirStatus, err := m.Get("apps/dirconfig")
	if err != nil || !strings.Contains(dirStatus.Error, "regular file") {
		t.Errorf("Get dirconfig = %+v, %v", dirStatus, err)
	}
}

func TestRecoverRevisionsAndTemp(t *testing.T) {
	m, paths := setupManager(t)
	writeServerSource(t, paths, ".sources/demo", sourceServerConfig)
	if _, err := m.Install(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/demo"}); err != nil {
		t.Fatal(err)
	}
	// Recover with no orphan data is a no-op (also covers missing tmp/ext dirs).
	if err := m.Recover(); err != nil {
		t.Fatalf("Recover: %v", err)
	}

	// Orphan uncommitted revision directory and meta file get removed.
	orphanDir := filepath.Join(paths.Extensions, "src", "mod", "payload")
	writeFile(t, filepath.Join(orphanDir, "file"), "x")
	writeFile(t, orphanDir+metaSuffix, `{"status":"staging"}`)
	// Meta file without payload dir gets removed.
	writeFile(t, filepath.Join(paths.Extensions, "src2", "mod2", "gone"+metaSuffix), `{"status":"committed"}`)
	// Stray file in revisions root and symlink dir are cleaned/ignored.
	writeFile(t, filepath.Join(paths.Extensions, "stray.txt"), "x")
	if err := os.Symlink(t.TempDir(), filepath.Join(paths.Extensions, "sym")); err != nil {
		t.Fatal(err)
	}
	// Temp root is absent after install cleanup, create orphan entries.
	tmpRoot := filepath.Join(paths.Uploads, layout.ServiceTmpDir)
	if err := os.MkdirAll(filepath.Join(tmpRoot, "orphan"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmpRoot, "afile"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(); err != nil {
		t.Fatalf("Recover orphans: %v", err)
	}
	if _, err := os.Lstat(orphanDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("orphan revision still exists: %v", err)
	}
	if _, err := os.Lstat(orphanDir + metaSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("orphan meta still exists: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(paths.Extensions, "src2", "mod2", "gone"+metaSuffix)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("orphan meta without payload still exists: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(tmpRoot, "orphan")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("orphan tmp still exists: %v", err)
	}
}

func TestRecoverTransactionStates(t *testing.T) {
	// Crash after update swapped active but before committing revision: restore old.
	m, paths := setupManager(t)
	writeServerSource(t, paths, ".sources/demo", sourceServerConfig)
	if _, err := m.Install(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/demo"}); err != nil {
		t.Fatal(err)
	}
	tmpRoot := filepath.Join(paths.Uploads, layout.ServiceTmpDir)
	tx := filepath.Join(tmpRoot, "tx-update")
	if err := os.MkdirAll(filepath.Join(tx, backupDirName), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(tx, backupDirName, "old.txt"), "old")
	writeFile(t, filepath.Join(paths.Uploads, "apps", "demo", "new.txt"), "new")
	revDir := filepath.Join(paths.Extensions, "s", "m", "payload")
	writeFile(t, filepath.Join(revDir, "x"), "x")
	metaPath := revDir + metaSuffix
	writeFile(t, metaPath, `{"status":"staging","contentHash":"payload"}`)
	state := txState{Target: "apps/demo", RevisionDir: revDir, RevisionMeta: metaPath, RevisionCreated: true, TargetExisted: true}
	if err := writeState(tx, state); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(); err != nil {
		t.Fatalf("Recover update tx: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Uploads, "apps", "demo", "old.txt")); err != nil {
		t.Errorf("old active not restored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Uploads, "apps", "demo", "new.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("new active still present: %v", err)
	}
	if _, err := os.Lstat(metaPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("uncommitted revision meta still present: %v", err)
	}

	// Crash after update swapped and committed: keep new active.
	tx2 := filepath.Join(tmpRoot, "tx-head")
	if err := os.MkdirAll(filepath.Join(tx2, backupDirName), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(tx2, backupDirName, "old.txt"), "old")
	writeFile(t, filepath.Join(paths.Uploads, "apps", "demo", "new.txt"), "new")
	revDir2 := filepath.Join(paths.Extensions, "s2", "m2", "payload2")
	writeFile(t, filepath.Join(revDir2, "x"), "x")
	metaPath2 := revDir2 + metaSuffix
	writeFile(t, metaPath2, `{"status":"committed","contentHash":"payload2"}`)
	state2 := txState{Target: "apps/demo", RevisionDir: revDir2, RevisionMeta: metaPath2, RevisionCreated: true, TargetExisted: true}
	if err := writeState(tx2, state2); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paths.Uploads, "apps", "demo", "new.txt")); err != nil {
		t.Errorf("new active removed despite committed revision: %v", err)
	}

	// Crash after install active rename before commit: complete commit.
	tx3 := filepath.Join(tmpRoot, "tx-install")
	revDir3 := filepath.Join(paths.Extensions, "s3", "m3", "payload3")
	writeFile(t, filepath.Join(revDir3, "x"), "x")
	metaPath3 := revDir3 + metaSuffix
	writeFile(t, metaPath3, `{"status":"staging","contentHash":"payload3"}`)
	if err := os.MkdirAll(filepath.Join(paths.Uploads, "newinst"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(tx3, 0o700); err != nil {
		t.Fatal(err)
	}
	state3 := txState{Target: "newinst", RevisionDir: revDir3, RevisionMeta: metaPath3, RevisionCreated: true, TargetExisted: false}
	if err := writeState(tx3, state3); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(); err != nil {
		t.Fatal(err)
	}
	metaAfter, err := readMeta(metaPath3)
	if err != nil || metaAfter.Status != "committed" {
		t.Errorf("install revision not committed: %+v %v", metaAfter, err)
	}

	// Crash after install before rename: remove staging revision.
	tx4 := filepath.Join(tmpRoot, "tx-install-pre")
	revDir4 := filepath.Join(paths.Extensions, "s4", "m4", "payload4")
	writeFile(t, filepath.Join(revDir4, "x"), "x")
	metaPath4 := revDir4 + metaSuffix
	writeFile(t, metaPath4, `{"status":"staging","contentHash":"payload4"}`)
	state4 := txState{Target: "newinst2", RevisionDir: revDir4, RevisionMeta: metaPath4, RevisionCreated: true, TargetExisted: false}
	if err := os.MkdirAll(tx4, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeState(tx4, state4); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(metaPath4); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("staging revision not removed: %v", err)
	}

	// Invalid tx state, missing state, invalid target, missing active with backup.
	tx5 := filepath.Join(tmpRoot, "tx-bad")
	if err := os.MkdirAll(tx5, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(tx5, stateFileName), "{bad")
	if err := m.Recover(); err != nil {
		t.Fatal(err)
	}
	tx6 := filepath.Join(tmpRoot, "tx-invalid-target")
	if err := os.MkdirAll(tx6, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeState(tx6, txState{Target: "../bad"}); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(); err != nil {
		t.Fatal(err)
	}
	tx7 := filepath.Join(tmpRoot, "tx-missing-active")
	if err := os.MkdirAll(filepath.Join(tx7, backupDirName), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(tx7, backupDirName, "old.txt"), "old")
	if err := writeState(tx7, txState{Target: "restored/path"}); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paths.Uploads, "restored", "path", "old.txt")); err != nil {
		t.Errorf("backup not restored: %v", err)
	}

	// Install crashed after active rename but meta is missing: remove active.
	tx8 := filepath.Join(tmpRoot, "tx-install-missing-meta")
	if err := os.MkdirAll(tx8, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(paths.Uploads, "brokeninstall"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeState(tx8, txState{Target: "brokeninstall", RevisionMeta: filepath.Join(paths.Extensions, "missing", "x"+metaSuffix), RevisionCreated: true}); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(paths.Uploads, "brokeninstall")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("broken install active still exists: %v", err)
	}

	// Update crash before swap (no backup, target existed): remove staging revision.
	tx9 := filepath.Join(tmpRoot, "tx-update-pre")
	revDir9 := filepath.Join(paths.Extensions, "s9", "m9", "payload9")
	writeFile(t, filepath.Join(revDir9, "x"), "x")
	metaPath9 := revDir9 + metaSuffix
	writeFile(t, metaPath9, `{"status":"staging","contentHash":"payload9"}`)
	if err := os.MkdirAll(tx9, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeState(tx9, txState{Target: "apps/demo", RevisionDir: revDir9, RevisionMeta: metaPath9, RevisionCreated: true, TargetExisted: true}); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(metaPath9); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("update pre-swap staging revision not removed: %v", err)
	}
}

func TestGetReportsMissingRequiredOwnerValue(t *testing.T) {
	m, paths := setupManager(t)
	dir := filepath.Join(paths.Uploads, "apps", "required", ".meta")
	writeFile(t, filepath.Join(dir, domain.ConfigFileYAML), `name: required
type: server
version: "1"
apiVersion: 1
params:
  need:
    type: string
    required: true
`)
	writeFile(t, filepath.Join(dir, "index.lua"), "-- OWO\n")
	status, err := m.Get("apps/required")
	if err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if !strings.Contains(status.Error, "required parameter") {
		t.Errorf("status.Error = %q, want required parameter", status.Error)
	}
}

func TestUpdatePinMetadata(t *testing.T) {
	m, paths := setupManager(t)
	writeServerSource(t, paths, ".sources/demo", sourceServerConfig)
	if _, err := m.Install(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/demo", Pin: "v1"}); err != nil {
		t.Fatal(err)
	}
	before := countMetaFiles(t, paths.Extensions)
	updated, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/demo", Pin: "v2"})
	if err != nil {
		t.Fatalf("Update pin: %v", err)
	}
	if updated.Revision == nil || updated.Revision.Pin != "v2" {
		t.Errorf("revision pin = %+v", updated.Revision)
	}
	if got := countMetaFiles(t, paths.Extensions); got != before {
		t.Errorf("pin metadata update created revision: %d -> %d", before, got)
	}
}

func TestRecoverIgnoresInvalidBackup(t *testing.T) {
	m, paths := setupManager(t)
	tx := filepath.Join(paths.Uploads, layout.ServiceTmpDir, "tx-bad-backup")
	if err := os.MkdirAll(tx, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(tx, backupDirName)); err != nil {
		t.Fatal(err)
	}
	if err := writeState(tx, txState{Target: "apps/x"}); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(); err != nil {
		t.Fatalf("Recover invalid backup: %v", err)
	}
	if _, err := os.Lstat(tx); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("invalid backup tx still exists: %v", err)
	}
}

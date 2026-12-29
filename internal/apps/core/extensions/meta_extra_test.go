package extensions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ext "github.com/iwwwanow/owo/internal/packages/extensions"
	"github.com/iwwwanow/owo/internal/packages/layout"
)

func TestRecoverTargetDirState(t *testing.T) {
	m, paths := setupManager(t)
	tx := filepath.Join(paths.Uploads, layout.ServiceTmpDir, "tx")
	if err := os.MkdirAll(tx, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(paths.Uploads, "apps", "demo", ".meta"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeState(tx, txState{Target: "apps/demo", TargetDir: "apps/demo/.meta"}); err != nil {
		t.Fatal(err)
	}
	if err := m.recoverTxLocked(tx); err != nil {
		t.Fatalf("recoverTxLocked: %v", err)
	}
}

func TestListClientExtensionAndLstatError(t *testing.T) {
	m, paths := setupManager(t)
	clientCfg := `name: client
type: client
version: "1"
apiVersion: 1
`
	writeFile(t, filepath.Join(paths.Uploads, "client", "config.yaml"), clientCfg)
	writeFile(t, filepath.Join(paths.Uploads, "client", "index.js"), "// OWO\n")
	list, err := m.List()
	if err != nil || len(list) != 1 || list[0].Type != ext.TypeClient {
		t.Fatalf("List client = %+v, %v", list, err)
	}
	// Server config permission error branch.
	writeServerSource(t, paths, "srv", sourceServerConfig)
	target := filepath.Join(paths.Uploads, "srv", ".meta", "config.yaml")
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if path == target {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if _, err := m.List(); err == nil {
		t.Fatal("expected server config lstat error")
	}
	// Client config permission error branch.
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if path == filepath.Join(paths.Uploads, "client", "config.yaml") {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if _, err := m.List(); err == nil {
		t.Fatal("expected client config lstat error")
	}
	stub(t, &lstatFn, os.Lstat)
}

func TestEnsureDirPathAndMarkerErrors(t *testing.T) {
	root := t.TempDir()
	if _, err := ensureDirPath(root, "../bad"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Fatalf("invalid rel = %v", err)
	}
	writeFile(t, filepath.Join(root, "file"), "x")
	if _, err := ensureDirPath(root, "file"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Fatalf("file target = %v", err)
	}
	stub(t, &lstatFn, func(string) (os.FileInfo, error) { return nil, os.ErrPermission })
	if _, err := ensureDirPath(root, "x"); err == nil {
		t.Fatal("expected lstat error")
	}
	stub(t, &lstatFn, os.Lstat)
	stub(t, &mkdirFn, func(string, os.FileMode) error { return os.ErrPermission })
	if _, err := ensureDirPath(root, "newdir"); err == nil {
		t.Fatal("expected mkdir error")
	}
	stub(t, &mkdirFn, os.Mkdir)

	uploads := t.TempDir()
	if err := checkSourceMarker(root, uploads, "x", ext.TypeClient); err == nil {
		t.Fatal("expected client marker error")
	}
	src := t.TempDir()
	if err := checkSourceMarker(src, uploads, "x", ext.TypeServer); !errors.Is(err, ext.ErrInvalidMarker) {
		t.Fatalf("missing marker = %v", err)
	}
	writeFile(t, filepath.Join(src, "index.lua"), "-- OWO\n")
	if err := checkSourceMarker(src, uploads, "x", ext.TypeServer); err != nil {
		t.Fatalf("valid marker = %v", err)
	}
	if err := os.Remove(filepath.Join(src, "index.lua")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("nowhere", filepath.Join(src, "index.lua")); err != nil {
		t.Fatal(err)
	}
	if err := checkSourceMarker(src, uploads, "x", ext.TypeServer); !errors.Is(err, ext.ErrInvalidMarker) || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("symlink marker = %v", err)
	}
	_ = os.Remove(filepath.Join(src, "index.lua"))
	writeFile(t, filepath.Join(src, "index.lua"), "-- OWO\n")
	stub(t, &readFileFn, func(string) ([]byte, error) { return nil, os.ErrPermission })
	if err := checkSourceMarker(src, uploads, "x", ext.TypeServer); !errors.Is(err, ext.ErrInvalidMarker) {
		t.Fatalf("read marker = %v", err)
	}
	stub(t, &readFileFn, os.ReadFile)
}

func TestPrepareSnapshotSourceConfigError(t *testing.T) {
	m, _ := setupManager(t)
	tx := t.TempDir()
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := m.prepareSnapshotLocked(ext.InstallRequest{Path: "x", SourceKind: "local", Location: ".sources/x"}, nil, tx, resolvedSource{sourceDir: missing, sourceURL: "local:.sources/x", location: ".sources/x"}); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Fatalf("missing source config = %v", err)
	}
}

func TestInstallClientAndErrorBranches(t *testing.T) {
	m, paths := setupManager(t)
	clientCfg := `name: client
type: client
version: "1"
apiVersion: 1
`
	writeSource(t, paths, ".sources/client", clientCfg, "index.js", "// OWO\n")
	st, err := m.Install(ext.InstallRequest{Path: "client", SourceKind: "local", Location: ".sources/client"})
	if err != nil || st.Type != ext.TypeClient {
		t.Fatalf("client install = %+v, %v", st, err)
	}
	if _, err := m.Install(ext.InstallRequest{Path: "client", SourceKind: "local", Location: ".sources/client"}); !errors.Is(err, ext.ErrAlreadyExists) {
		t.Fatalf("client existing = %v", err)
	}
	// Server target root is a file.
	writeServerSource(t, paths, ".sources/server", sourceServerConfig)
	writeFile(t, filepath.Join(paths.Uploads, "targetfile"), "x")
	if _, err := m.Install(ext.InstallRequest{Path: "targetfile", SourceKind: "local", Location: ".sources/server"}); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Fatalf("server root file = %v", err)
	}
	// Server existing .meta returns AlreadyExists.
	writeServerSource(t, paths, ".sources/server2", sourceServerConfig)
	if _, err := m.Install(ext.InstallRequest{Path: "existing", SourceKind: "local", Location: ".sources/server2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Install(ext.InstallRequest{Path: "existing", SourceKind: "local", Location: ".sources/server"}); !errors.Is(err, ext.ErrAlreadyExists) {
		t.Fatalf("existing meta = %v", err)
	}
	// lstat target error seam for server.
	writeServerSource(t, paths, ".sources/server3", sourceServerConfig)
	target := filepath.Join(paths.Uploads, "existing", ".meta")
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if path == target {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if _, err := m.Install(ext.InstallRequest{Path: "existing", SourceKind: "local", Location: ".sources/server3"}); err == nil || !strings.Contains(err.Error(), "stat extension target") {
		t.Fatalf("meta lstat error = %v", err)
	}
	stub(t, &lstatFn, os.Lstat)
	// Client target lstat error seam.
	writeSource(t, paths, ".sources/client2", clientCfg, "index.js", "// OWO\n")
	clientTarget := filepath.Join(paths.Uploads, "newclient")
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if path == clientTarget {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if _, err := m.Install(ext.InstallRequest{Path: "newclient", SourceKind: "local", Location: ".sources/client2"}); err == nil || !strings.Contains(err.Error(), "stat extension target") {
		t.Fatalf("client lstat error = %v", err)
	}
	stub(t, &lstatFn, os.Lstat)
	// Update type change rejected.
	if _, err := m.Update(ext.InstallRequest{Path: "existing", SourceKind: "local", Location: ".sources/client"}); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Fatalf("type change = %v", err)
	}
	// Install ensureDirPath error seam.
	writeServerSource(t, paths, ".sources/server4", sourceServerConfig)
	stub(t, &mkdirFn, func(string, os.FileMode) error { return os.ErrPermission })
	if _, err := m.Install(ext.InstallRequest{Path: "newroot", SourceKind: "local", Location: ".sources/server4"}); err == nil {
		t.Fatal("expected ensure dir error")
	}
	stub(t, &mkdirFn, os.Mkdir)
	// Install root lstat error seam.
	writeServerSource(t, paths, ".sources/server5", sourceServerConfig)
	rootPath := filepath.Join(paths.Uploads, "newroot2")
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if path == rootPath {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if _, err := m.Install(ext.InstallRequest{Path: "newroot2", SourceKind: "local", Location: ".sources/server5"}); err == nil || !strings.Contains(err.Error(), "stat extension target") {
		t.Fatalf("root lstat error = %v", err)
	}
	stub(t, &lstatFn, os.Lstat)
}

func TestInstallMoreErrorBranches(t *testing.T) {
	m, paths := setupManager(t)
	writeServerSource(t, paths, ".sources/s1", sourceServerConfig)
	writeFile(t, filepath.Join(paths.Uploads, ".owo.tmp"), "keep?") // no-op cleanup
	_ = os.Remove(filepath.Join(paths.Uploads, ".owo.tmp"))
	// Root lstat stat error after resolveNoSymlink.
	rootPath := filepath.Join(paths.Uploads, "rootstat")
	if err := os.MkdirAll(rootPath, 0o755); err != nil {
		t.Fatal(err)
	}
	calls := 0
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if path == rootPath {
			calls++
			if calls == 2 {
				return nil, os.ErrPermission
			}
		}
		return os.Lstat(path)
	})
	if _, err := m.Install(ext.InstallRequest{Path: "rootstat", SourceKind: "local", Location: ".sources/s1"}); err == nil {
		t.Fatal("expected stat error")
	}
	stub(t, &lstatFn, os.Lstat)

	// Client ensureParentDirs error (parent component is a file).
	clientCfg := "name: c\ntype: client\nversion: \"1\"\napiVersion: 1\n"
	writeSource(t, paths, ".sources/c1", clientCfg, "index.js", "// OWO\n")
	writeFile(t, filepath.Join(paths.Uploads, "blockfile"), "x")
	if _, err := m.Install(ext.InstallRequest{Path: "blockfile/child", SourceKind: "local", Location: ".sources/c1"}); err == nil {
		t.Fatal("expected parent error")
	}

	// ensureDirPath failure after staging (server root creation).
	writeServerSource(t, paths, ".sources/s2", sourceServerConfig)
	stub(t, &mkdirFn, func(path string, perm os.FileMode) error {
		if strings.HasSuffix(path, "newrootx") {
			return os.ErrPermission
		}
		return os.Mkdir(path, perm)
	})
	if _, err := m.Install(ext.InstallRequest{Path: "newrootx", SourceKind: "local", Location: ".sources/s2"}); err == nil {
		t.Fatal("expected ensureDirPath error")
	}
	stub(t, &mkdirFn, os.Mkdir)

	// Commit error with rollback remove failure keeps tx.
	writeServerSource(t, paths, ".sources/s3", sourceServerConfig)
	target := filepath.Join(paths.Uploads, "newcommittarget")
	stub(t, &renameFn, func(oldpath, newpath string) error {
		if strings.HasSuffix(newpath, metaSuffix) {
			if _, err := os.Lstat(newpath); err == nil {
				return os.ErrPermission
			}
		}
		return os.Rename(oldpath, newpath)
	})
	stub(t, &removeAllFn, func(path string) error {
		if strings.HasSuffix(path, filepath.Join("newcommittarget", ".meta")) {
			return os.ErrPermission
		}
		return os.RemoveAll(path)
	})
	if _, err := m.Install(ext.InstallRequest{Path: "newcommittarget", SourceKind: "local", Location: ".sources/s3"}); err == nil {
		t.Fatal("expected commit error")
	}
	_ = target
	stub(t, &renameFn, os.Rename)
	stub(t, &removeAllFn, os.RemoveAll)
}

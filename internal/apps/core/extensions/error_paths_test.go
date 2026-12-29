package extensions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/domain"
	ext "github.com/iwwwanow/owo/internal/packages/extensions"
	"github.com/iwwwanow/owo/internal/packages/layout"
)

func stub[T any](t *testing.T, target *T, value T) {
	t.Helper()
	old := *target
	*target = value
	t.Cleanup(func() { *target = old })
}

func makeFIFO(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestHelperErrorPaths(t *testing.T) {
	m, paths := setupManager(t)
	if m.Paths().Uploads != paths.Uploads {
		t.Errorf("Paths() = %+v", m.Paths())
	}

	writeServerSource(t, paths, ".sources/good", sourceServerConfig)
	writeFile(t, filepath.Join(paths.Uploads, "file"), "x")
	// pathExists error.
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if strings.HasSuffix(path, "boom") {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if _, err := pathExists("boom"); err == nil {
		t.Fatal("pathExists error expected")
	}
	// resolveNoSymlink non-ENOTDIR error and ENOTDIR.
	if _, err := resolveNoSymlink(paths.Uploads, "boom"); err == nil {
		t.Fatal("resolveNoSymlink error expected")
	}
	if _, err := resolveNoSymlink(paths.Uploads, "file/child"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Fatalf("resolveNoSymlink ENOTDIR = %v", err)
	}
	// ensureParentDirs invalid path and mkdir/stat errors.
	if _, err := ensureParentDirs(paths.Uploads, "../x"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("ensureParentDirs invalid = %v", err)
	}
	if _, err := ensureParentDirs(paths.Uploads, "file/child"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("ensureParentDirs parent file = %v", err)
	}
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if strings.Contains(path, "parentstat") {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if _, err := ensureParentDirs(paths.Uploads, "parentstat/child"); err == nil || !strings.Contains(err.Error(), "stat target parent") {
		t.Errorf("ensureParentDirs stat error = %v", err)
	}
	stub(t, &lstatFn, os.Lstat)
	stub(t, &mkdirFn, func(string, os.FileMode) error { return os.ErrPermission })
	if _, err := ensureParentDirs(paths.Uploads, "newparent/child"); err == nil || !strings.Contains(err.Error(), "create target parent") {
		t.Errorf("ensureParentDirs mkdir error = %v", err)
	}
	stub(t, &mkdirFn, os.Mkdir)

	// recoverLocked staging and revisions errors.
	tmpRootForError := filepath.Join(paths.Uploads, layout.ServiceTmpDir)
	if err := os.MkdirAll(tmpRootForError, 0o700); err != nil {
		t.Fatal(err)
	}
	stub(t, &readDirFn, func(path string) ([]os.DirEntry, error) {
		if strings.HasSuffix(path, layout.ServiceTmpDir) {
			return nil, os.ErrPermission
		}
		return os.ReadDir(path)
	})
	if err := m.Recover(); err == nil || !strings.Contains(err.Error(), "recover staging") {
		t.Errorf("recover staging error = %v", err)
	}
	stub(t, &readDirFn, func(path string) ([]os.DirEntry, error) {
		if path == paths.Extensions {
			return nil, os.ErrPermission
		}
		if strings.HasSuffix(path, layout.ServiceTmpDir) {
			return nil, os.ErrNotExist
		}
		return os.ReadDir(path)
	})
	if err := m.Recover(); err == nil || !strings.Contains(err.Error(), "recover revisions") {
		t.Errorf("recover revisions error = %v", err)
	}
	stub(t, &readDirFn, os.ReadDir)

	// cleanRevisionDir missing dir and recursive error.
	mNoExt := New(Options{Paths: layout.Paths{Uploads: paths.Uploads, Extensions: filepath.Join(paths.Root, "missing-ext")}})
	if err := mNoExt.Recover(); err != nil {
		t.Fatalf("missing ext recover: %v", err)
	}
	// Recursive error at depth1.
	stub(t, &readDirFn, func(path string) ([]os.DirEntry, error) {
		if path == filepath.Join(paths.Extensions, "badsource") {
			return nil, os.ErrPermission
		}
		if strings.HasSuffix(path, layout.ServiceTmpDir) {
			return nil, os.ErrNotExist
		}
		return os.ReadDir(path)
	})
	if err := os.MkdirAll(filepath.Join(paths.Extensions, "badsource", "module"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(); err == nil {
		t.Fatal("recursive cleanRevisionDir error expected")
	}
	stub(t, &readDirFn, os.ReadDir)

	// Depth2 stray file and meta without payload with lstat error.
	writeFile(t, filepath.Join(paths.Extensions, "s", "m", "stray.txt"), "x")
	writeFile(t, filepath.Join(paths.Extensions, "s", "m", "orphan"+metaSuffix), `{"status":"committed"}`)
	if err := m.Recover(); err != nil {
		t.Fatalf("depth2 recover: %v", err)
	}

	// recoverTemp lstat errors on tmpRoot and on a transaction entry are skipped.
	tmpRoot := filepath.Join(paths.Uploads, layout.ServiceTmpDir)
	if err := os.MkdirAll(filepath.Join(tmpRoot, "tx"), 0o700); err != nil {
		t.Fatal(err)
	}
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if path == tmpRoot {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if err := m.Recover(); err != nil {
		t.Errorf("recoverTemp root lstat error = %v", err)
	}
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if strings.HasSuffix(path, string(filepath.Separator)+"tx") {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if err := m.Recover(); err != nil {
		t.Errorf("recoverTemp tx lstat error = %v", err)
	}
	stub(t, &lstatFn, os.Lstat)
	// Non-directory staging path is ignored instead of failing startup.
	_ = os.RemoveAll(tmpRoot)
	if err := os.WriteFile(tmpRoot, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(); err != nil {
		t.Errorf("recoverTemp file staging error = %v", err)
	}
	if err := os.Remove(tmpRoot); err != nil {
		t.Fatal(err)
	}
	// readDir ErrNotExist race after lstat.
	if err := os.MkdirAll(tmpRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	stub(t, &readDirFn, func(path string) ([]os.DirEntry, error) {
		if path == tmpRoot {
			return nil, os.ErrNotExist
		}
		return os.ReadDir(path)
	})
	if err := m.Recover(); err != nil {
		t.Errorf("recoverTemp readDir missing error = %v", err)
	}
	stub(t, &readDirFn, os.ReadDir)
	_ = os.RemoveAll(tmpRoot)

	// recoverTx ensureParentDirs error propagates.
	tx := filepath.Join(tmpRoot, "tx-blocked")
	if err := os.MkdirAll(tx, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(paths.Uploads, "blockfile"), "x")
	if err := writeState(tx, txState{Target: "blockfile/child"}); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(); err == nil {
		t.Fatal("recoverTx ensureParentDirs error expected")
	}
	_ = os.RemoveAll(tx)

	// recoverTx pathExists backup and active errors.
	tx2 := filepath.Join(tmpRoot, "tx-path-exists")
	if err := os.MkdirAll(tx2, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeState(tx2, txState{Target: "x"}); err != nil {
		t.Fatal(err)
	}
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if strings.HasSuffix(path, backupDirName) {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if err := m.Recover(); err == nil {
		t.Fatal("recoverTx backup pathExists error expected")
	}
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if strings.HasSuffix(path, filepath.Join("uploads", "x")) {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if err := m.Recover(); err == nil {
		t.Fatal("recoverTx active pathExists error expected")
	}
	stub(t, &lstatFn, os.Lstat)
	_ = os.RemoveAll(tx2)

	// RecoverTx backup restore: removeAll error and rename error.
	tx3 := filepath.Join(tmpRoot, "tx-restore-errors")
	if err := os.MkdirAll(filepath.Join(tx3, backupDirName), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(tx3, backupDirName, "old"), "old")
	if err := os.MkdirAll(filepath.Join(paths.Uploads, "target3"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeState(tx3, txState{Target: "target3"}); err != nil {
		t.Fatal(err)
	}
	stub(t, &removeAllFn, func(path string) error {
		if strings.HasSuffix(path, "target3") {
			return os.ErrPermission
		}
		return os.RemoveAll(path)
	})
	if err := m.Recover(); err == nil {
		t.Fatal("recoverTx removeAll error expected")
	}
	stub(t, &removeAllFn, os.RemoveAll)
	stub(t, &renameFn, func(oldpath, newpath string) error {
		if strings.HasSuffix(oldpath, backupDirName) {
			return os.ErrPermission
		}
		return os.Rename(oldpath, newpath)
	})
	if err := m.Recover(); err == nil {
		t.Fatal("recoverTx restore rename error expected")
	}
	stub(t, &renameFn, os.Rename)
	_ = os.RemoveAll(tx3)
	_ = os.RemoveAll(filepath.Join(paths.Uploads, "target3"))

	// RecoverTx install completion writeMeta error.
	tx4 := filepath.Join(tmpRoot, "tx-commit-error")
	if err := os.MkdirAll(tx4, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(paths.Uploads, "target4"), 0o755); err != nil {
		t.Fatal(err)
	}
	revDir := filepath.Join(paths.Extensions, "r4", "m4", "payload")
	writeFile(t, filepath.Join(revDir, "x"), "x")
	metaPath := revDir + metaSuffix
	writeFile(t, metaPath, `{"status":"staging"}`)
	if err := writeState(tx4, txState{Target: "target4", RevisionDir: revDir, RevisionMeta: metaPath, RevisionCreated: true}); err != nil {
		t.Fatal(err)
	}
	stub(t, &createTempFn, func(string, string) (*os.File, error) { return nil, os.ErrPermission })
	if err := m.Recover(); err == nil {
		t.Fatal("recoverTx writeMeta error expected")
	}
	stub(t, &createTempFn, os.CreateTemp)
	_ = os.RemoveAll(tx4)
	_ = os.RemoveAll(filepath.Join(paths.Uploads, "target4"))

	// readMeta invalid JSON.
	badMeta := filepath.Join(t.TempDir(), "bad"+metaSuffix)
	writeFile(t, badMeta, "{bad")
	if _, err := readMeta(badMeta); err == nil {
		t.Fatal("readMeta invalid json expected error")
	}

	// writeMetaAtomic errors.
	metaBase := filepath.Join(t.TempDir(), "meta")
	writeFile(t, filepath.Join(t.TempDir(), "placeholder"), "x")
	t.Run("writeMeta createTemp error", func(t *testing.T) {
		stub(t, &createTempFn, func(string, string) (*os.File, error) { return nil, os.ErrPermission })
		if err := writeMetaAtomic(metaBase, revisionMeta{}); err == nil {
			t.Fatal("expected createTemp error")
		}
		stub(t, &createTempFn, os.CreateTemp)
	})
	t.Run("writeMeta write error", func(t *testing.T) {
		stub(t, &createTempFn, func(dir, _ string) (*os.File, error) {
			path := filepath.Join(dir, "ro")
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				return nil, err
			}
			return os.Open(path)
		})
		if err := writeMetaAtomic(metaBase, revisionMeta{}); err == nil {
			t.Fatal("expected write error")
		}
		stub(t, &createTempFn, os.CreateTemp)
	})
	t.Run("writeMeta close error", func(t *testing.T) {
		stub(t, &closeFileFn, func(f *os.File) error { _ = f.Close(); return errors.New("close") })
		if err := writeMetaAtomic(metaBase, revisionMeta{}); err == nil {
			t.Fatal("expected close error")
		}
		stub(t, &closeFileFn, func(f *os.File) error { return f.Close() })
	})
	t.Run("writeMeta rename error", func(t *testing.T) {
		stub(t, &renameFn, func(string, string) error { return os.ErrPermission })
		if err := writeMetaAtomic(metaBase, revisionMeta{}); err == nil {
			t.Fatal("expected rename error")
		}
		stub(t, &renameFn, os.Rename)
	})

	// copyDirLevel error paths.
	src := filepath.Join(t.TempDir(), "src")
	writeFile(t, filepath.Join(src, "file"), "x")
	writeFile(t, filepath.Join(src, "dir", "nested"), "y")
	freshDst := func(t *testing.T) string {
		t.Helper()
		dst := filepath.Join(t.TempDir(), "dst")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		return dst
	}
	t.Run("readDir error", func(t *testing.T) {
		stub(t, &readDirFn, func(string) ([]os.DirEntry, error) { return nil, os.ErrPermission })
		if err := copyTreeContents(src, freshDst(t), true); err == nil {
			t.Fatal("expected readDir error")
		}
		stub(t, &readDirFn, os.ReadDir)
	})
	t.Run("lstat error", func(t *testing.T) {
		stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
			if strings.HasSuffix(path, "file") {
				return nil, os.ErrPermission
			}
			return os.Lstat(path)
		})
		if err := copyTreeContents(src, freshDst(t), true); err == nil {
			t.Fatal("expected lstat error")
		}
		stub(t, &lstatFn, os.Lstat)
	})
	t.Run("mkdir error", func(t *testing.T) {
		stub(t, &mkdirFn, func(string, os.FileMode) error { return os.ErrPermission })
		if err := copyTreeContents(src, freshDst(t), true); err == nil {
			t.Fatal("expected mkdir error")
		}
		stub(t, &mkdirFn, os.Mkdir)
	})
	t.Run("nested readDir error", func(t *testing.T) {
		stub(t, &readDirFn, func(path string) ([]os.DirEntry, error) {
			if strings.HasSuffix(path, "dir") {
				return nil, os.ErrPermission
			}
			return os.ReadDir(path)
		})
		if err := copyTreeContents(src, freshDst(t), true); err == nil {
			t.Fatal("expected nested readDir error")
		}
		stub(t, &readDirFn, os.ReadDir)
	})
	t.Run("irregular file", func(t *testing.T) {
		irregularSrc := filepath.Join(t.TempDir(), "isrc")
		irregularDst := freshDst(t)
		makeFIFO(t, filepath.Join(irregularSrc, "fifo"))
		if err := copyTreeContents(irregularSrc, irregularDst, false); !errors.Is(err, ext.ErrInvalidArgument) {
			t.Fatalf("irregular error = %v", err)
		}
	})
	t.Run("readFile error", func(t *testing.T) {
		stub(t, &readFileFn, func(path string) ([]byte, error) {
			if strings.HasSuffix(path, "file") {
				return nil, os.ErrPermission
			}
			return os.ReadFile(path)
		})
		if err := copyTreeContents(src, freshDst(t), true); err == nil {
			t.Fatal("expected readFile error")
		}
		stub(t, &readFileFn, os.ReadFile)
	})
	t.Run("writeFile error", func(t *testing.T) {
		stub(t, &writeFileFn, func(string, []byte, os.FileMode) error { return os.ErrPermission })
		if err := copyTreeContents(src, freshDst(t), true); err == nil {
			t.Fatal("expected writeFile error")
		}
		stub(t, &writeFileFn, os.WriteFile)
	})

	// hashTree error paths.
	hroot := filepath.Join(t.TempDir(), "hroot")
	writeFile(t, filepath.Join(hroot, "file"), "x")
	writeFile(t, filepath.Join(hroot, "sub", "nested"), "y")
	t.Run("readDir", func(t *testing.T) {
		stub(t, &readDirFn, func(string) ([]os.DirEntry, error) { return nil, os.ErrPermission })
		if _, err := hashTree(hroot, nil); err == nil {
			t.Fatal("expected readDir error")
		}
		stub(t, &readDirFn, os.ReadDir)
	})
	t.Run("lstat", func(t *testing.T) {
		stub(t, &lstatFn, func(string) (os.FileInfo, error) { return nil, os.ErrPermission })
		if _, err := hashTree(hroot, nil); err == nil {
			t.Fatal("expected lstat error")
		}
		stub(t, &lstatFn, os.Lstat)
	})
	t.Run("symlink", func(t *testing.T) {
		linkRoot := filepath.Join(t.TempDir(), "linkroot")
		if err := os.MkdirAll(linkRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("target", filepath.Join(linkRoot, "link")); err != nil {
			t.Fatal(err)
		}
		if _, err := hashTree(linkRoot, nil); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("symlink error = %v", err)
		}
	})
	t.Run("nested readDir", func(t *testing.T) {
		stub(t, &readDirFn, func(path string) ([]os.DirEntry, error) {
			if strings.HasSuffix(path, "sub") {
				return nil, os.ErrPermission
			}
			return os.ReadDir(path)
		})
		if _, err := hashTree(hroot, nil); err == nil {
			t.Fatal("expected nested readDir error")
		}
		stub(t, &readDirFn, os.ReadDir)
	})
	t.Run("irregular", func(t *testing.T) {
		irregular := filepath.Join(t.TempDir(), "fifo")
		makeFIFO(t, irregular)
		if _, err := hashTree(filepath.Dir(irregular), nil); err == nil || !strings.Contains(err.Error(), "irregular") {
			t.Fatalf("irregular error = %v", err)
		}
	})
	t.Run("readFile", func(t *testing.T) {
		stub(t, &readFileFn, func(string) ([]byte, error) { return nil, os.ErrPermission })
		if _, err := hashTree(hroot, nil); err == nil {
			t.Fatal("expected readFile error")
		}
		stub(t, &readFileFn, os.ReadFile)
	})
	t.Run("transform", func(t *testing.T) {
		if _, err := hashTree(hroot, func(string, []byte) ([]byte, error) { return nil, os.ErrPermission }); err == nil {
			t.Fatal("expected transform error")
		}
	})

	// ensureServiceTmp errors and newTx error.
	t.Run("tmp is file", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "uploads")
		if err := os.MkdirAll(filepath.Join(root, layout.ServiceTmpDir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, layout.ServiceTmpDir, "f"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(filepath.Join(root, layout.ServiceTmpDir)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, layout.ServiceTmpDir), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(root, layout.ServiceTmpDir)); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(t.TempDir(), filepath.Join(root, layout.ServiceTmpDir)); err != nil {
			t.Fatal(err)
		}
		if _, err := ensureServiceTmp(root); err == nil || !strings.Contains(err.Error(), "not a directory") {
			t.Fatalf("symlink tmp error = %v", err)
		}
	})
	t.Run("tmp mkdir error", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "uploads")
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		stub(t, &mkdirFn, func(string, os.FileMode) error { return os.ErrPermission })
		if _, err := ensureServiceTmp(root); err == nil || !strings.Contains(err.Error(), "create staging") {
			t.Fatalf("mkdir error = %v", err)
		}
		stub(t, &mkdirFn, os.Mkdir)
	})
	t.Run("tmp lstat error", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "uploads")
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		stub(t, &lstatFn, func(string) (os.FileInfo, error) { return nil, os.ErrPermission })
		if _, err := ensureServiceTmp(root); err == nil || !strings.Contains(err.Error(), "stat staging") {
			t.Fatalf("lstat error = %v", err)
		}
		stub(t, &lstatFn, os.Lstat)
	})
	t.Run("newTx mkdirTemp error", func(t *testing.T) {
		stub(t, &mkdirTempFn, func(string, string) (string, error) { return "", os.ErrPermission })
		if _, err := m.newTx(); err == nil {
			t.Fatal("expected mkdirTemp error")
		}
		stub(t, &mkdirTempFn, os.MkdirTemp)
	})
	t.Run("newTx ensureServiceTmp error", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "uploads")
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, layout.ServiceTmpDir), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		bad := New(Options{Paths: layout.Paths{Uploads: root}})
		if _, err := bad.newTx(); err == nil {
			t.Fatal("expected ensureServiceTmp error")
		}
	})

	// writeTempAtomic errors.
	tdir := t.TempDir()
	t.Run("writeTemp createTemp error", func(t *testing.T) {
		stub(t, &createTempFn, func(string, string) (*os.File, error) { return nil, os.ErrPermission })
		if err := writeTempAtomic(filepath.Join(tdir, "a"), tdir, []byte("x"), 0o644); err == nil {
			t.Fatal("expected createTemp error")
		}
		stub(t, &createTempFn, os.CreateTemp)
	})
	t.Run("writeTemp write error", func(t *testing.T) {
		stub(t, &createTempFn, func(dir, _ string) (*os.File, error) {
			path := filepath.Join(dir, "ro2")
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				return nil, err
			}
			return os.Open(path)
		})
		if err := writeTempAtomic(filepath.Join(tdir, "b"), tdir, []byte("x"), 0o644); err == nil {
			t.Fatal("expected write error")
		}
		stub(t, &createTempFn, os.CreateTemp)
	})
	t.Run("writeTemp close error", func(t *testing.T) {
		stub(t, &closeFileFn, func(f *os.File) error { _ = f.Close(); return errors.New("close") })
		if err := writeTempAtomic(filepath.Join(tdir, "c"), tdir, []byte("x"), 0o644); err == nil {
			t.Fatal("expected close error")
		}
		stub(t, &closeFileFn, func(f *os.File) error { return f.Close() })
	})
	t.Run("writeTemp rename error", func(t *testing.T) {
		stub(t, &renameFn, func(string, string) error { return os.ErrPermission })
		if err := writeTempAtomic(filepath.Join(tdir, "d"), tdir, []byte("x"), 0o644); err == nil {
			t.Fatal("expected rename error")
		}
		stub(t, &renameFn, os.Rename)
	})

	// writeState error.
	if err := writeState(filepath.Join(tdir, "missing-tx"), txState{}); err == nil {
		t.Fatal("writeState error expected")
	}
}

func TestInspectionErrorPaths(t *testing.T) {
	// buildStatus active hash error with a FIFO inside extension.
	m, paths := setupManager(t)
	writeServerSource(t, paths, "apps/valid", sourceServerConfig)
	makeFIFO(t, filepath.Join(paths.Uploads, "apps", "valid", ".meta", "fifo"))
	status, err := m.Get("apps/valid")
	if err != nil || status.Name != "demo" {
		t.Fatalf("Get with hash error = %+v, %v", status, err)
	}

	// latestRevision error paths: missing extensions dir, stray source file,
	// module dir read error, corrupt/foreign meta, missing payload.
	writeServerSource(t, paths, ".sources/demo", sourceServerConfig)
	if _, err := m.Install(ext.InstallRequest{Path: "apps/rev", SourceKind: "local", Location: ".sources/demo"}); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(paths.Extensions, "stray.txt"), "x")
	_ = os.MkdirAll(filepath.Join(paths.Extensions, "emptysource"), 0o755)
	revModuleKey := sha256Hex("apps/rev")
	writeFile(t, filepath.Join(paths.Extensions, "badsource", revModuleKey, "corrupt"+metaSuffix), "{bad")
	writeFile(t, filepath.Join(paths.Extensions, "staging", revModuleKey, "staged"+metaSuffix), `{"status":"staging","modulePath":"apps/rev","contentHash":"staged"}`)
	writeFile(t, filepath.Join(paths.Extensions, "commit", revModuleKey, "missingpayload"+metaSuffix), `{"status":"committed","modulePath":"apps/rev","contentHash":"missingpayload"}`)
	if _, err := m.Get("apps/rev"); err != nil {
		t.Fatalf("Get with scan errors = %v", err)
	}
	mNoExt := New(Options{Paths: layout.Paths{Uploads: paths.Uploads, Extensions: filepath.Join(paths.Root, "noext")}})
	if _, err := mNoExt.Get("apps/rev"); err != nil {
		t.Fatalf("Get no ext = %v", err)
	}

	// scanExtensions recursive readDir error returns nil for nested directories.
	if err := os.MkdirAll(filepath.Join(paths.Uploads, "locked"), 0o700); err != nil {
		t.Fatal(err)
	}
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if path == filepath.Join(paths.Uploads, "locked", domain.ConfigFileYAML) {
			return nil, os.ErrNotExist
		}
		return os.Lstat(path)
	})
	stub(t, &readDirFn, func(path string) ([]os.DirEntry, error) {
		if path == filepath.Join(paths.Uploads, "locked") {
			return nil, os.ErrPermission
		}
		return os.ReadDir(path)
	})
	if _, err := m.List(); err != nil {
		t.Fatalf("List locked = %v", err)
	}
	stub(t, &lstatFn, os.Lstat)
	stub(t, &readDirFn, os.ReadDir)

	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if strings.HasSuffix(path, filepath.Join("uploads", "apps", "rev")) {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if _, err := m.List(); err == nil {
		t.Fatal("List lstat error expected")
	}
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if strings.HasSuffix(path, filepath.Join("apps", "rev", ".meta", domain.ConfigFileYAML)) {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if _, err := m.List(); err == nil {
		t.Fatal("List config lstat error expected")
	}
	stub(t, &lstatFn, os.Lstat)
	stub(t, &readDirFn, func(path string) ([]os.DirEntry, error) {
		if strings.HasSuffix(path, filepath.Join("uploads", "apps")) {
			return nil, os.ErrPermission
		}
		return os.ReadDir(path)
	})
	if _, err := m.List(); err != nil {
		t.Fatalf("List nested readDir error should be ignored: %v", err)
	}
	stub(t, &readDirFn, os.ReadDir)

	// Get invalid path, lstat errors, config lstat error.
	if _, err := m.Get("../x"); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("Get invalid path = %v", err)
	}
	targetRev := filepath.Join(paths.Uploads, "apps", "rev")
	calls := 0
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if path == targetRev {
			calls++
			if calls == 2 {
				return nil, os.ErrPermission
			}
		}
		return os.Lstat(path)
	})
	if _, err := m.Get("apps/rev"); err == nil {
		t.Fatal("Get lstat permission error expected")
	}
	stub(t, &lstatFn, os.Lstat)
	calls = 0
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if path == targetRev {
			calls++
			if calls == 2 {
				return nil, os.ErrNotExist
			}
		}
		return os.Lstat(path)
	})
	if _, err := m.Get("apps/rev"); !errors.Is(err, ext.ErrNotFound) {
		t.Errorf("Get second lstat missing = %v", err)
	}
	stub(t, &lstatFn, os.Lstat)
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if strings.HasSuffix(path, filepath.Join("apps", "rev", ".meta", domain.ConfigFileYAML)) {
			return nil, os.ErrPermission
		}
		return os.Lstat(path)
	})
	if _, err := m.Get("apps/rev"); err == nil || !strings.Contains(err.Error(), "stat config") {
		t.Fatalf("Get config lstat error = %v", err)
	}
	stub(t, &lstatFn, os.Lstat)
}

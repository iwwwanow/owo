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

func installedManager(t *testing.T) (*Manager, layout.Paths) {
	t.Helper()
	m, paths := setupManager(t)
	writeServerSource(t, paths, ".sources/good", sourceServerConfig)
	if _, err := m.Install(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); err != nil {
		t.Fatalf("install: %v", err)
	}
	return m, paths
}

func v2Config() string {
	return strings.Replace(sourceServerConfig, `version: "1.0.0"`, `version: "1.1.0"`, 1)
}

func TestResolveSourceAndBuildSnapshotErrors(t *testing.T) {
	m, paths := setupManager(t)
	writeServerSource(t, paths, ".sources/good", sourceServerConfig)
	sourcePath := filepath.Join(paths.Uploads, ".sources", "good")
	calls := 0
	stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
		if path == sourcePath {
			calls++
			if calls == 2 {
				return nil, os.ErrPermission
			}
		}
		return os.Lstat(path)
	})
	if _, err := m.Install(ext.InstallRequest{Path: "x", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "stat source") {
		t.Fatalf("resolveSource stat error = %v", err)
	}
	stub(t, &lstatFn, os.Lstat)

	// buildSnapshotLocked seams.
	parsed, err := ext.ParseConfig([]byte(sourceServerConfig))
	if err != nil {
		t.Fatal(err)
	}
	baseSetup := func(t *testing.T) (string, string, ext.Manifest, ext.OwnerConfig) {
		t.Helper()
		tx := filepath.Join(t.TempDir(), "tx")
		if err := os.MkdirAll(tx, 0o755); err != nil {
			t.Fatal(err)
		}
		source := filepath.Join(t.TempDir(), "source")
		writeFile(t, filepath.Join(source, domain.ConfigFileYAML), sourceServerConfig)
		writeFile(t, filepath.Join(source, "index.lua"), "-- OWO\n")
		return tx, source, parsed.Manifest, parsed.Owner
	}
	run := func(t *testing.T, tmpl string, inject func(t *testing.T, tx, source string)) {
		t.Helper()
		tx, source, manifest, owner := baseSetup(t)
		inject(t, tx, source)
		var prepared preparedExtension
		err := m.buildSnapshotLocked(tx, source, manifest, owner, &prepared)
		if err == nil {
			t.Fatalf("%s: expected error", tmpl)
		}
	}
	snapshotDirOf := func(tx string) string { return filepath.Join(tx, snapshotDir) }
	activeDirOf := func(tx string) string { return filepath.Join(tx, activeDirName) }

	t.Run("mkdir snapshot", func(t *testing.T) {
		run(t, "mkdir snapshot", func(t *testing.T, tx, _ string) {
			stub(t, &mkdirFn, func(path string, perm os.FileMode) error {
				if path == snapshotDirOf(tx) {
					return os.ErrPermission
				}
				return os.Mkdir(path, perm)
			})
		})
	})
	t.Run("write snapshot config", func(t *testing.T) {
		run(t, "write snapshot config", func(t *testing.T, tx, _ string) {
			stub(t, &writeFileFn, func(path string, data []byte, perm os.FileMode) error {
				if path == filepath.Join(snapshotDirOf(tx), domain.ConfigFileYAML) {
					return os.ErrPermission
				}
				return os.WriteFile(path, data, perm)
			})
		})
	})
	t.Run("hash snapshot", func(t *testing.T) {
		run(t, "hash snapshot", func(t *testing.T, tx, _ string) {
			stub(t, &readDirFn, func(path string) ([]os.DirEntry, error) {
				if path == snapshotDirOf(tx) {
					return nil, os.ErrPermission
				}
				return os.ReadDir(path)
			})
		})
	})
	t.Run("mkdir active", func(t *testing.T) {
		run(t, "mkdir active", func(t *testing.T, tx, _ string) {
			stub(t, &mkdirFn, func(path string, perm os.FileMode) error {
				if path == activeDirOf(tx) {
					return os.ErrPermission
				}
				return os.Mkdir(path, perm)
			})
		})
	})
	t.Run("copy snapshot active", func(t *testing.T) {
		run(t, "copy snapshot active", func(t *testing.T, tx, _ string) {
			calls := 0
			stub(t, &readDirFn, func(path string) ([]os.DirEntry, error) {
				if path == snapshotDirOf(tx) {
					calls++
					if calls == 2 {
						return nil, os.ErrPermission
					}
				}
				return os.ReadDir(path)
			})
		})
	})
	t.Run("write active config", func(t *testing.T) {
		run(t, "write active config", func(t *testing.T, tx, _ string) {
			calls := 0
			stub(t, &writeFileFn, func(path string, data []byte, perm os.FileMode) error {
				if path == filepath.Join(activeDirOf(tx), domain.ConfigFileYAML) {
					calls++
					if calls == 2 {
						return os.ErrPermission
					}
				}
				return os.WriteFile(path, data, perm)
			})
		})
	})
}

func TestStageRevisionAndCommitErrors(t *testing.T) {
	m, paths := setupManager(t)
	snapshot := filepath.Join(t.TempDir(), "snapshot")
	writeFile(t, filepath.Join(snapshot, "file"), "x")
	prepared := preparedExtension{snapshotDir: snapshot, sourceURL: "local:.sources/x", payloadHash: "hash123"}
	req := ext.InstallRequest{Path: "apps/x", SourceKind: "local", Location: ".sources/x"}

	t.Run("mkdirAll error", func(t *testing.T) {
		stub(t, &mkdirAllFn, func(string, os.FileMode) error { return os.ErrPermission })
		if _, _, _, err := m.stageRevisionLocked(req, prepared); err == nil || !strings.Contains(err.Error(), "create revision parent") {
			t.Fatalf("error = %v", err)
		}
		stub(t, &mkdirAllFn, os.MkdirAll)
	})
	t.Run("mkdir revision error", func(t *testing.T) {
		revDir, _ := revisionPaths(paths.Extensions, prepared.sourceURL, req.Path, prepared.payloadHash)
		stub(t, &mkdirFn, func(path string, perm os.FileMode) error {
			if path == revDir {
				return os.ErrPermission
			}
			return os.Mkdir(path, perm)
		})
		if _, _, _, err := m.stageRevisionLocked(req, prepared); err == nil || !strings.Contains(err.Error(), "create revision directory") {
			t.Fatalf("error = %v", err)
		}
		stub(t, &mkdirFn, os.Mkdir)
	})
	t.Run("write meta error", func(t *testing.T) {
		stub(t, &createTempFn, func(string, string) (*os.File, error) { return nil, os.ErrPermission })
		if _, _, _, err := m.stageRevisionLocked(req, prepared); err == nil || !strings.Contains(err.Error(), "write revision metadata") {
			t.Fatalf("error = %v", err)
		}
		stub(t, &createTempFn, os.CreateTemp)
	})
	t.Run("copy snapshot error", func(t *testing.T) {
		stub(t, &readDirFn, func(path string) ([]os.DirEntry, error) {
			if path == snapshot {
				return nil, os.ErrPermission
			}
			return os.ReadDir(path)
		})
		if _, _, _, err := m.stageRevisionLocked(req, prepared); err == nil {
			t.Fatal("expected copy error")
		}
		stub(t, &readDirFn, os.ReadDir)
	})

	t.Run("commitRevision read error", func(t *testing.T) {
		if err := commitRevision(filepath.Join(t.TempDir(), "missing"+metaSuffix)); err == nil {
			t.Fatal("expected commitRevision error")
		}
	})
}

func TestInstallErrorSeams(t *testing.T) {
	t.Run("recover error", func(t *testing.T) {
		m, paths := setupManager(t)
		writeServerSource(t, paths, ".sources/good", sourceServerConfig)
		tmpRoot := filepath.Join(paths.Uploads, layout.ServiceTmpDir)
		if err := os.MkdirAll(tmpRoot, 0o700); err != nil {
			t.Fatal(err)
		}
		stub(t, &readDirFn, func(path string) ([]os.DirEntry, error) {
			if path == tmpRoot {
				return nil, os.ErrPermission
			}
			return os.ReadDir(path)
		})
		if _, err := m.Install(ext.InstallRequest{Path: "x", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "recover staging") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("target lstat error", func(t *testing.T) {
		m, paths := setupManager(t)
		writeServerSource(t, paths, ".sources/good", sourceServerConfig)
		target := filepath.Join(paths.Uploads, "x")
		stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
			if path == target {
				return nil, os.ErrPermission
			}
			return os.Lstat(path)
		})
		if _, err := m.Install(ext.InstallRequest{Path: "x", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "stat extension target") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("newTx error", func(t *testing.T) {
		m, paths := setupManager(t)
		writeServerSource(t, paths, ".sources/good", sourceServerConfig)
		stub(t, &mkdirTempFn, func(string, string) (string, error) { return "", os.ErrPermission })
		if _, err := m.Install(ext.InstallRequest{Path: "x", SourceKind: "local", Location: ".sources/good"}); err == nil {
			t.Fatal("expected newTx error")
		}
	})
	t.Run("stage error", func(t *testing.T) {
		m, paths := setupManager(t)
		writeServerSource(t, paths, ".sources/good", sourceServerConfig)
		stub(t, &mkdirAllFn, func(string, os.FileMode) error { return os.ErrPermission })
		if _, err := m.Install(ext.InstallRequest{Path: "x", SourceKind: "local", Location: ".sources/good"}); err == nil {
			t.Fatal("expected stage error")
		}
	})
	t.Run("writeState error", func(t *testing.T) {
		m, paths := setupManager(t)
		writeServerSource(t, paths, ".sources/good", sourceServerConfig)
		stub(t, &writeFileFn, func(path string, data []byte, perm os.FileMode) error {
			if strings.HasSuffix(path, stateFileName) {
				return os.ErrPermission
			}
			return os.WriteFile(path, data, perm)
		})
		if _, err := m.Install(ext.InstallRequest{Path: "x", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "write transaction state") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("rename active error", func(t *testing.T) {
		m, paths := setupManager(t)
		writeServerSource(t, paths, ".sources/good", sourceServerConfig)
		stub(t, &renameFn, func(oldpath, newpath string) error {
			if strings.HasSuffix(oldpath, activeDirName) {
				return os.ErrPermission
			}
			return os.Rename(oldpath, newpath)
		})
		if _, err := m.Install(ext.InstallRequest{Path: "x", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "activate extension") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("commit meta error", func(t *testing.T) {
		m, paths := setupManager(t)
		writeServerSource(t, paths, ".sources/good", sourceServerConfig)
		stub(t, &renameFn, func(oldpath, newpath string) error {
			if strings.HasSuffix(newpath, metaSuffix) {
				if _, err := os.Lstat(newpath); err == nil {
					return os.ErrPermission
				}
			}
			return os.Rename(oldpath, newpath)
		})
		if _, err := m.Install(ext.InstallRequest{Path: "x", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "commit extension") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("commit meta error remove fails", func(t *testing.T) {
		m, paths := setupManager(t)
		writeServerSource(t, paths, ".sources/good", sourceServerConfig)
		target := filepath.Join(paths.Uploads, "x")
		stub(t, &renameFn, func(oldpath, newpath string) error {
			if strings.HasSuffix(newpath, metaSuffix) {
				if _, err := os.Lstat(newpath); err == nil {
					return os.ErrPermission
				}
			}
			return os.Rename(oldpath, newpath)
		})
		stub(t, &removeAllFn, func(path string) error {
			if path == target {
				return os.ErrPermission
			}
			return os.RemoveAll(path)
		})
		if _, err := m.Install(ext.InstallRequest{Path: "x", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "commit extension") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestUpdateErrorSeams(t *testing.T) {
	t.Run("validate error", func(t *testing.T) {
		m, _ := installedManager(t)
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "bad", Location: ".sources/good"}); !errors.Is(err, ext.ErrInvalidArgument) {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("recover error", func(t *testing.T) {
		m, paths := installedManager(t)
		tmpRoot := filepath.Join(paths.Uploads, layout.ServiceTmpDir)
		if err := os.MkdirAll(tmpRoot, 0o700); err != nil {
			t.Fatal(err)
		}
		stub(t, &readDirFn, func(path string) ([]os.DirEntry, error) {
			if path == tmpRoot {
				return nil, os.ErrPermission
			}
			return os.ReadDir(path)
		})
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "recover staging") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("resolveNoSymlink error", func(t *testing.T) {
		m, paths := installedManager(t)
		if err := os.Symlink(filepath.Join(paths.Uploads, "apps"), filepath.Join(paths.Uploads, "symtarget")); err != nil {
			t.Fatal(err)
		}
		if _, err := m.Update(ext.InstallRequest{Path: "symtarget/demo", SourceKind: "local", Location: ".sources/good"}); !errors.Is(err, ext.ErrInvalidArgument) {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("target lstat errors", func(t *testing.T) {
		m, paths := installedManager(t)
		target := filepath.Join(paths.Uploads, "apps", "demo")
		calls := 0
		stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
			if path == target {
				calls++
				if calls == 2 {
					return nil, os.ErrPermission
				}
			}
			return os.Lstat(path)
		})
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "stat extension") {
			t.Fatalf("permission error = %v", err)
		}
		stub(t, &lstatFn, os.Lstat)
		calls = 0
		stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
			if path == target {
				calls++
				if calls == 2 {
					return nil, os.ErrNotExist
				}
			}
			return os.Lstat(path)
		})
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); !errors.Is(err, ext.ErrNotFound) {
			t.Fatalf("notfound error = %v", err)
		}
		stub(t, &lstatFn, os.Lstat)
	})
	t.Run("config read error", func(t *testing.T) {
		m, paths := installedManager(t)
		cfg := filepath.Join(paths.Uploads, "apps", "demo", ".meta", domain.ConfigFileYAML)
		if err := os.Remove(cfg); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(cfg, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); !errors.Is(err, ext.ErrInvalidArgument) || !strings.Contains(err.Error(), "regular file") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("parse existing config error", func(t *testing.T) {
		m, paths := installedManager(t)
		writeFile(t, filepath.Join(paths.Uploads, "apps", "demo", ".meta", domain.ConfigFileYAML), "bad: true\n")
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); !errors.Is(err, ext.ErrInvalidArgument) {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("newTx error", func(t *testing.T) {
		m, _ := installedManager(t)
		stub(t, &mkdirTempFn, func(string, string) (string, error) { return "", os.ErrPermission })
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); err == nil {
			t.Fatal("expected newTx error")
		}
	})
	t.Run("prepare owner incompatible", func(t *testing.T) {
		m, paths := installedManager(t)
		value := int64(5)
		if _, err := m.SetConfig("apps/demo", ext.ConfigPatch{Params: map[string]ext.ParamPatch{"threshold": {Value: value}}}); err != nil {
			t.Fatal(err)
		}
		writeServerSource(t, paths, ".sources/good", strings.Replace(sourceServerConfig, "  threshold:\n    type: integer\n    default: 10\n", "", 1))
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); !errors.Is(err, ext.ErrInvalidOwnerConfig) {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("stage error", func(t *testing.T) {
		m, paths := installedManager(t)
		writeServerSource(t, paths, ".sources/good", v2Config())
		stub(t, &mkdirAllFn, func(string, os.FileMode) error { return os.ErrPermission })
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); err == nil {
			t.Fatal("expected stage error")
		}
	})
	t.Run("matched commit error", func(t *testing.T) {
		m, paths := installedManager(t)
		if err := os.RemoveAll(paths.Extensions); err != nil {
			t.Fatal(err)
		}
		metaSuffixPath := metaSuffix
		stub(t, &renameFn, func(oldpath, newpath string) error {
			if strings.HasSuffix(newpath, metaSuffixPath) {
				if _, err := os.Lstat(newpath); err == nil {
					return os.ErrPermission
				}
			}
			return os.Rename(oldpath, newpath)
		})
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "commit extension") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("writeState error", func(t *testing.T) {
		m, paths := installedManager(t)
		writeServerSource(t, paths, ".sources/good", v2Config())
		stub(t, &writeFileFn, func(path string, data []byte, perm os.FileMode) error {
			if strings.HasSuffix(path, stateFileName) {
				return os.ErrPermission
			}
			return os.WriteFile(path, data, perm)
		})
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "write transaction state") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("rename to backup error", func(t *testing.T) {
		m, paths := installedManager(t)
		writeServerSource(t, paths, ".sources/good", v2Config())
		stub(t, &renameFn, func(oldpath, newpath string) error {
			if strings.HasSuffix(newpath, backupDirName) {
				return os.ErrPermission
			}
			return os.Rename(oldpath, newpath)
		})
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "prepare extension update") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("activate error restore succeeds", func(t *testing.T) {
		m, paths := installedManager(t)
		writeServerSource(t, paths, ".sources/good", v2Config())
		stub(t, &renameFn, func(oldpath, newpath string) error {
			if strings.HasSuffix(oldpath, activeDirName) {
				return os.ErrPermission
			}
			return os.Rename(oldpath, newpath)
		})
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "activate extension") {
			t.Fatalf("error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(paths.Uploads, "apps", "demo", ".meta", domain.ConfigFileYAML)); err != nil {
			t.Fatalf("active not restored: %v", err)
		}
	})
	t.Run("activate error restore fails", func(t *testing.T) {
		m, paths := installedManager(t)
		writeServerSource(t, paths, ".sources/good", v2Config())
		stub(t, &renameFn, func(oldpath, newpath string) error {
			if strings.HasSuffix(oldpath, activeDirName) || strings.HasSuffix(oldpath, backupDirName) {
				return os.ErrPermission
			}
			return os.Rename(oldpath, newpath)
		})
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "restore failed") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("commit error rollback succeeds", func(t *testing.T) {
		m, paths := installedManager(t)
		writeServerSource(t, paths, ".sources/good", v2Config())
		stub(t, &renameFn, func(oldpath, newpath string) error {
			if strings.HasSuffix(newpath, metaSuffix) {
				if _, err := os.Lstat(newpath); err == nil {
					return os.ErrPermission
				}
			}
			return os.Rename(oldpath, newpath)
		})
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "commit extension") {
			t.Fatalf("error = %v", err)
		}
		stub(t, &renameFn, os.Rename)
		if _, err := os.Stat(filepath.Join(paths.Uploads, "apps", "demo", ".meta", domain.ConfigFileYAML)); err != nil {
			t.Fatalf("old active not restored: %v", err)
		}
	})
	t.Run("commit error rollback remove fails", func(t *testing.T) {
		m, paths := installedManager(t)
		writeServerSource(t, paths, ".sources/good", v2Config())
		target := filepath.Join(paths.Uploads, "apps", "demo")
		stub(t, &renameFn, func(oldpath, newpath string) error {
			if strings.HasSuffix(newpath, metaSuffix) {
				if _, err := os.Lstat(newpath); err == nil {
					return os.ErrPermission
				}
			}
			return os.Rename(oldpath, newpath)
		})
		stub(t, &removeAllFn, func(path string) error {
			if path == target {
				return os.ErrPermission
			}
			return os.RemoveAll(path)
		})
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "commit extension") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("commit error rollback restore fails", func(t *testing.T) {
		m, paths := installedManager(t)
		writeServerSource(t, paths, ".sources/good", v2Config())
		stub(t, &renameFn, func(oldpath, newpath string) error {
			if strings.HasSuffix(newpath, metaSuffix) {
				if _, err := os.Lstat(newpath); err == nil {
					return os.ErrPermission
				}
			}
			if strings.HasSuffix(oldpath, backupDirName) {
				return errors.New("restore failed")
			}
			return os.Rename(oldpath, newpath)
		})
		if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/good"}); err == nil || !strings.Contains(err.Error(), "commit extension") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestSetConfigErrorSeams(t *testing.T) {
	t.Run("target lstat errors", func(t *testing.T) {
		m, paths := installedManager(t)
		target := filepath.Join(paths.Uploads, "apps", "demo")
		calls := 0
		stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
			if path == target {
				calls++
				if calls == 2 {
					return nil, os.ErrPermission
				}
			}
			return os.Lstat(path)
		})
		if _, err := m.SetConfig("apps/demo", ext.ConfigPatch{}); err == nil || !strings.Contains(err.Error(), "stat extension") {
			t.Fatalf("permission error = %v", err)
		}
		stub(t, &lstatFn, os.Lstat)
		calls = 0
		stub(t, &lstatFn, func(path string) (os.FileInfo, error) {
			if path == target {
				calls++
				if calls == 2 {
					return nil, os.ErrNotExist
				}
			}
			return os.Lstat(path)
		})
		if _, err := m.SetConfig("apps/demo", ext.ConfigPatch{}); !errors.Is(err, ext.ErrNotFound) {
			t.Fatalf("notfound error = %v", err)
		}
		stub(t, &lstatFn, os.Lstat)
	})
	t.Run("config read error", func(t *testing.T) {
		m, paths := installedManager(t)
		cfg := filepath.Join(paths.Uploads, "apps", "demo", ".meta", domain.ConfigFileYAML)
		if err := os.Remove(cfg); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(cfg, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := m.SetConfig("apps/demo", ext.ConfigPatch{}); !errors.Is(err, ext.ErrInvalidArgument) || !strings.Contains(err.Error(), "regular file") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("validate owner error", func(t *testing.T) {
		m, paths := setupManager(t)
		dir := filepath.Join(paths.Uploads, "apps", "need", ".meta")
		writeFile(t, filepath.Join(dir, domain.ConfigFileYAML), `name: need
type: server
version: "1"
apiVersion: 1
params:
  need:
    type: string
    required: true
    value: ok
enabled: true
trusted: false
`)
		writeFile(t, filepath.Join(dir, "index.lua"), "-- OWO\n")
		if _, err := m.SetConfig("apps/need", ext.ConfigPatch{Params: map[string]ext.ParamPatch{"need": {Reset: true}}}); !errors.Is(err, ext.ErrInvalidArgument) || !strings.Contains(err.Error(), "required parameter") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("tmp dir error", func(t *testing.T) {
		m, paths := installedManager(t)
		tmp := filepath.Join(paths.Uploads, layout.ServiceTmpDir)
		_ = os.RemoveAll(tmp)
		if err := os.WriteFile(tmp, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := m.SetConfig("apps/demo", ext.ConfigPatch{}); err == nil || !strings.Contains(err.Error(), "not a directory") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("write temp error", func(t *testing.T) {
		m, _ := installedManager(t)
		stub(t, &renameFn, func(oldpath, newpath string) error {
			if strings.HasSuffix(newpath, domain.ConfigFileYAML) {
				return os.ErrPermission
			}
			return os.Rename(oldpath, newpath)
		})
		if _, err := m.SetConfig("apps/demo", ext.ConfigPatch{}); err == nil || !strings.Contains(err.Error(), "write extension config") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestStageRevisionPinMetadataError(t *testing.T) {
	m, paths := setupManager(t)
	writeServerSource(t, paths, ".sources/demo", sourceServerConfig)
	if _, err := m.Install(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/demo", Pin: "v1"}); err != nil {
		t.Fatal(err)
	}
	stub(t, &createTempFn, func(string, string) (*os.File, error) { return nil, os.ErrPermission })
	if _, err := m.Update(ext.InstallRequest{Path: "apps/demo", SourceKind: "local", Location: ".sources/demo", Pin: "v2"}); err == nil || !strings.Contains(err.Error(), "update revision metadata") {
		t.Fatalf("error = %v", err)
	}
}

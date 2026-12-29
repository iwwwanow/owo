package extensions

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ext "github.com/iwwwanow/owo/internal/packages/extensions"
	"github.com/iwwwanow/owo/internal/packages/layout"
)

func TestCheckSourceMarkerAndUpdateIdentityErrors(t *testing.T) {
	dir := t.TempDir()
	if err := checkSourceMarkerDir(dir, ext.TypeClient); !errors.Is(err, ext.ErrInvalidMarker) {
		t.Errorf("missing marker err = %v", err)
	}
	symlinkDir := t.TempDir()
	if err := os.Symlink("target", filepath.Join(symlinkDir, "index.js")); err != nil {
		t.Fatal(err)
	}
	if err := checkSourceMarkerDir(symlinkDir, ext.TypeClient); !errors.Is(err, ext.ErrInvalidMarker) {
		t.Errorf("symlink marker err = %v", err)
	}
	dirEntry := t.TempDir()
	if err := os.Mkdir(filepath.Join(dirEntry, "index.js"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := checkSourceMarkerDir(dirEntry, ext.TypeClient); !errors.Is(err, ext.ErrInvalidMarker) {
		t.Errorf("dir marker err = %v", err)
	}
	readErrDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(readErrDir, "index.js"), []byte("// OWO\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stub(t, &readFileFn, func(path string) ([]byte, error) {
		if strings.HasSuffix(path, "index.js") {
			return nil, os.ErrPermission
		}
		return os.ReadFile(path)
	})
	if err := checkSourceMarkerDir(readErrDir, ext.TypeClient); !errors.Is(err, ext.ErrInvalidMarker) {
		t.Errorf("read marker err = %v", err)
	}
	stub(t, &readFileFn, os.ReadFile)
	badDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(badDir, "index.js"), []byte("bad\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkSourceMarkerDir(badDir, ext.TypeClient); !errors.Is(err, ext.ErrInvalidMarker) {
		t.Errorf("bad marker err = %v", err)
	}
	goodDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(goodDir, "index.js"), []byte("// OWO\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkSourceMarkerDir(goodDir, ext.TypeClient); err != nil {
		t.Errorf("good marker err = %v", err)
	}
	if err := updateRevisionIdentity(filepath.Join(t.TempDir(), "missing.meta.json"), "v1", "x"); err == nil {
		t.Error("missing meta expected error")
	}
}

func TestActiveRevisionStateWriteErrors(t *testing.T) {
	state := activeRevisionState{
		ModulePath: "apps/x", SourceKind: ext.SourceNative,
		Source: "https://github.com/iwwwanow/owo", Location: "extensions/x",
		Pin: "v1", ContentHash: "hash",
	}
	t.Run("write error", func(t *testing.T) {
		root := t.TempDir()
		stub(t, &createTempFn, func(dir, pattern string) (*os.File, error) {
			f, err := os.CreateTemp(dir, pattern)
			if err != nil {
				return nil, err
			}
			_ = f.Close()
			return f, nil
		})
		if err := writeActiveRevisionState(root, state); err == nil {
			t.Error("write error expected")
		}
	})
	t.Run("close error", func(t *testing.T) {
		root := t.TempDir()
		stub(t, &closeFileFn, func(*os.File) error { return os.ErrPermission })
		if err := writeActiveRevisionState(root, state); err == nil {
			t.Error("close error expected")
		}
		stub(t, &closeFileFn, func(f *os.File) error { return f.Close() })
	})
	t.Run("rename error", func(t *testing.T) {
		root := t.TempDir()
		stub(t, &renameFn, func(string, string) error { return os.ErrPermission })
		if err := writeActiveRevisionState(root, state); err == nil {
			t.Error("rename error expected")
		}
	})
	t.Run("read meta error", func(t *testing.T) {
		root := t.TempDir()
		if err := writeActiveRevisionFromMeta(root, "apps/x", filepath.Join(root, "missing")); err == nil {
			t.Error("read meta error expected")
		}
	})
}

func TestInstallReusedRevisionIdentityRollback(t *testing.T) {
	fetcher := &archiveFetcher{}
	m, paths := newRemoteManager(t, fetcher)
	fetcher.archive = clientArchive(t, "demo", "// OWO\nconst x = 1\n", remoteClientConfig)
	if _, err := m.Install(ext.InstallRequest{Path: "apps/reuse", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1"}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(paths.Uploads, "apps", "reuse")); err != nil {
		t.Fatal(err)
	}
	fetcher.archive = clientArchive(t, "other", "// OWO\nconst x = 1\n", remoteClientConfig)
	stub(t, &createTempFn, func(dir, pattern string) (*os.File, error) {
		if pattern == ".meta-*" {
			return nil, os.ErrPermission
		}
		return os.CreateTemp(dir, pattern)
	})
	if _, err := m.Install(ext.InstallRequest{Path: "apps/reuse", SourceKind: ext.SourceNative, Location: "other", Pin: "v1"}); err == nil || !strings.Contains(err.Error(), "update revision metadata") {
		t.Errorf("identity error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Uploads, "apps", "reuse")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("target should be rolled back: %v", err)
	}
	// Rollback remove failure keeps the transaction directory.
	targetPath := filepath.Join(paths.Uploads, "apps", "reuse")
	stub(t, &removeAllFn, func(path string) error {
		if path == targetPath {
			return os.ErrPermission
		}
		return os.RemoveAll(path)
	})
	if _, err := m.Install(ext.InstallRequest{Path: "apps/reuse", SourceKind: ext.SourceNative, Location: "other", Pin: "v1"}); err == nil || !strings.Contains(err.Error(), "update revision metadata") {
		t.Errorf("identity rollback failure = %v", err)
	}
	stub(t, &removeAllFn, os.RemoveAll)
	stub(t, &createTempFn, os.CreateTemp)
	// State write rollback with remove failure.
	fetcher.archive = clientArchive(t, "statefail", "// OWO\n", remoteClientConfig)
	stub(t, &createTempFn, func(dir, pattern string) (*os.File, error) {
		if pattern == ".active-*" {
			return nil, os.ErrPermission
		}
		return os.CreateTemp(dir, pattern)
	})
	stateTarget := filepath.Join(paths.Uploads, "apps", "statefail")
	stub(t, &removeAllFn, func(path string) error {
		if path == stateTarget {
			return os.ErrPermission
		}
		return os.RemoveAll(path)
	})
	if _, err := m.Install(ext.InstallRequest{Path: "apps/statefail", SourceKind: ext.SourceNative, Location: "statefail", Pin: "v1"}); err == nil || !strings.Contains(err.Error(), "record active revision") {
		t.Errorf("state rollback failure = %v", err)
	}
}

func TestUpdateRollbackBranches(t *testing.T) {
	t.Run("identity error rollback", func(t *testing.T) {
		fetcher := &archiveFetcher{}
		m, paths := newRemoteManager(t, fetcher)
		configA := strings.Replace(remoteClientConfig, "name: demo", "name: upd", 1)
		indexA := "// OWO\nconst v = 1\n"
		indexB := "// OWO\nconst v = 2\n"
		fetcher.archive = clientArchive(t, "updA", indexA, configA)
		if _, err := m.Install(ext.InstallRequest{Path: "apps/upd", SourceKind: ext.SourceNative, Location: "updA", Pin: "v1"}); err != nil {
			t.Fatal(err)
		}
		active := filepath.Join(paths.Uploads, "apps", "upd")
		configAFile, _ := os.ReadFile(filepath.Join(active, "config.yaml"))
		fetcher.archive = clientArchive(t, "updB", indexB, configA)
		if _, err := m.Update(ext.InstallRequest{Path: "apps/upd", SourceKind: ext.SourceNative, Location: "updB", Pin: "v2"}); err != nil {
			t.Fatal(err)
		}
		// Restore content A while revision B stays committed.
		if err := os.WriteFile(filepath.Join(active, "index.js"), []byte(indexA), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(active, "config.yaml"), configAFile, 0o644); err != nil {
			t.Fatal(err)
		}
		fetcher.archive = clientArchive(t, "updB", indexB, configA)
		stub(t, &createTempFn, func(dir, pattern string) (*os.File, error) {
			if pattern == ".meta-*" {
				return nil, os.ErrPermission
			}
			return os.CreateTemp(dir, pattern)
		})
		if _, err := m.Update(ext.InstallRequest{Path: "apps/upd", SourceKind: ext.SourceNative, Location: "updB", Pin: "v3"}); err == nil || !strings.Contains(err.Error(), "update revision metadata") {
			t.Errorf("identity error = %v", err)
		}
		got, _ := os.ReadFile(filepath.Join(active, "index.js"))
		if string(got) != indexA {
			t.Errorf("active should be restored to A, got %q", got)
		}
		stub(t, &removeAllFn, func(path string) error {
			if path == active {
				return os.ErrPermission
			}
			return os.RemoveAll(path)
		})
		if _, err := m.Update(ext.InstallRequest{Path: "apps/upd", SourceKind: ext.SourceNative, Location: "updB", Pin: "v4"}); err == nil || !strings.Contains(err.Error(), "update revision metadata") {
			t.Errorf("identity rollback failure = %v", err)
		}
	})
	t.Run("state error rollback", func(t *testing.T) {
		fetcher := &archiveFetcher{}
		m, paths := newRemoteManager(t, fetcher)
		configA := strings.Replace(remoteClientConfig, "name: demo", "name: updstate", 1)
		fetcher.archive = clientArchive(t, "updstate", "// OWO\nconst v = 1\n", configA)
		if _, err := m.Install(ext.InstallRequest{Path: "apps/updstate", SourceKind: ext.SourceNative, Location: "updstate", Pin: "v1"}); err != nil {
			t.Fatal(err)
		}
		active := filepath.Join(paths.Uploads, "apps", "updstate")
		stub(t, &createTempFn, func(dir, pattern string) (*os.File, error) {
			if pattern == ".active-*" {
				return nil, os.ErrPermission
			}
			return os.CreateTemp(dir, pattern)
		})
		fetcher.archive = clientArchive(t, "updstate", "// OWO\nconst v = 2\n", configA)
		if _, err := m.Update(ext.InstallRequest{Path: "apps/updstate", SourceKind: ext.SourceNative, Location: "updstate", Pin: "v2"}); err == nil || !strings.Contains(err.Error(), "record active revision") {
			t.Errorf("state error = %v", err)
		}
		stub(t, &removeAllFn, func(path string) error {
			if path == active {
				return os.ErrPermission
			}
			return os.RemoveAll(path)
		})
		if _, err := m.Update(ext.InstallRequest{Path: "apps/updstate", SourceKind: ext.SourceNative, Location: "updstate", Pin: "v2"}); err == nil || !strings.Contains(err.Error(), "record active revision") {
			t.Errorf("state rollback failure = %v", err)
		}
	})
}

func TestRecoverActiveStateErrors(t *testing.T) {
	t.Run("backup committed state write error", func(t *testing.T) {
		m, paths := setupManager(t)
		target := filepath.Join(paths.Uploads, "apps", "rec1")
		writeFile(t, filepath.Join(target, "x.txt"), "x")
		txDir := filepath.Join(paths.Uploads, layout.ServiceTmpDir, "tx-rec1")
		if err := os.MkdirAll(filepath.Join(txDir, "backup"), 0o755); err != nil {
			t.Fatal(err)
		}
		metaPath := filepath.Join(paths.Extensions, "src", "mod", "hash.meta.json")
		if err := os.MkdirAll(filepath.Dir(metaPath), 0o755); err != nil {
			t.Fatal(err)
		}
		meta := revisionMeta{Schema: revisionSchema, SourceKind: ext.SourceNative, Source: "https://github.com/iwwwanow/owo", Location: "extensions/rec1", Pin: "v1", ModulePath: "apps/rec1", ContentHash: "hash", Status: "committed"}
		if err := writeMetaAtomic(metaPath, meta); err != nil {
			t.Fatal(err)
		}
		stateData, _ := json.Marshal(txState{Target: "apps/rec1", RevisionDir: filepath.Dir(metaPath), RevisionMeta: metaPath, RevisionCreated: false, TargetExisted: true})
		if err := os.WriteFile(filepath.Join(txDir, stateFileName), stateData, 0o600); err != nil {
			t.Fatal(err)
		}
		stub(t, &createTempFn, func(dir, pattern string) (*os.File, error) {
			if pattern == ".active-*" {
				return nil, os.ErrPermission
			}
			return os.CreateTemp(dir, pattern)
		})
		if err := m.recoverTxLocked(txDir); err == nil {
			t.Error("recover state write error expected")
		}
	})
	t.Run("commit recovered state write error", func(t *testing.T) {
		m, paths := setupManager(t)
		target := filepath.Join(paths.Uploads, "apps", "rec2")
		writeFile(t, filepath.Join(target, "x.txt"), "x")
		txDir := filepath.Join(paths.Uploads, layout.ServiceTmpDir, "tx-rec2")
		if err := os.MkdirAll(txDir, 0o755); err != nil {
			t.Fatal(err)
		}
		metaPath := filepath.Join(paths.Extensions, "src2", "mod", "hash.meta.json")
		if err := os.MkdirAll(filepath.Dir(metaPath), 0o755); err != nil {
			t.Fatal(err)
		}
		meta := revisionMeta{Schema: revisionSchema, SourceKind: ext.SourceNative, Source: "https://github.com/iwwwanow/owo", Location: "extensions/rec2", Pin: "v1", ModulePath: "apps/rec2", ContentHash: "hash", Status: "staging"}
		if err := writeMetaAtomic(metaPath, meta); err != nil {
			t.Fatal(err)
		}
		stateData, _ := json.Marshal(txState{Target: "apps/rec2", RevisionDir: filepath.Dir(metaPath), RevisionMeta: metaPath, RevisionCreated: true, TargetExisted: false})
		if err := os.WriteFile(filepath.Join(txDir, stateFileName), stateData, 0o600); err != nil {
			t.Fatal(err)
		}
		stub(t, &createTempFn, func(dir, pattern string) (*os.File, error) {
			if pattern == ".active-*" {
				return nil, os.ErrPermission
			}
			return os.CreateTemp(dir, pattern)
		})
		if err := m.recoverTxLocked(txDir); err == nil {
			t.Error("recover commit state write error expected")
		}
	})
}

func TestLatestRevisionFallbackBranches(t *testing.T) {
	m, paths := setupManager(t)
	writeSource(t, paths, ".sources/fallback", strings.Replace(remoteClientConfig, "type: client", "type: server", 1), "index.lua", "-- OWO\ndemo\n")
	if _, err := m.Install(ext.InstallRequest{Path: "apps/fallback", SourceKind: ext.SourceLocal, Location: ".sources/fallback"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(activeRevisionStatePath(paths.Extensions, "apps/fallback")); err != nil {
		t.Fatal(err)
	}
	// Add invalid, uncommitted and missing-payload metadata entries to be skipped.
	moduleKey := sha256Hex("apps/fallback")
	for _, src := range []string{"badsrc-json", "badsrc-status", "badsrc-missing"} {
		dir := filepath.Join(paths.Extensions, src, moduleKey)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		switch src {
		case "badsrc-json":
			_ = os.WriteFile(filepath.Join(dir, "x.meta.json"), []byte("{bad"), 0o644)
		case "badsrc-status":
			_ = os.WriteFile(filepath.Join(dir, "x.meta.json"), []byte(`{"schema":1,"status":"staging","modulePath":"apps/fallback","contentHash":"h"}`), 0o644)
		case "badsrc-missing":
			_ = os.WriteFile(filepath.Join(dir, "h.meta.json"), []byte(`{"schema":1,"status":"committed","modulePath":"apps/fallback","contentHash":"h"}`), 0o644)
		}
	}
	st, err := m.Get("apps/fallback")
	if err != nil || st.Revision == nil || st.Revision.SourceKind != ext.SourceLocal {
		t.Errorf("fallback status = %+v, err = %v", st.Revision, err)
	}
}

func TestRecoverCommittedReusedRevisionWithMissingActiveRestoresBackup(t *testing.T) {
	m, paths := setupManager(t)
	target := filepath.Join(paths.Uploads, "apps", "downgrade")
	txDir := filepath.Join(paths.Uploads, layout.ServiceTmpDir, "tx-downgrade")
	backupDir := filepath.Join(txDir, backupDirName)
	writeFile(t, filepath.Join(backupDir, "old.txt"), "old")
	if err := os.MkdirAll(txDir, 0o755); err != nil {
		t.Fatal(err)
	}
	metaPath := filepath.Join(paths.Extensions, "src", "mod", "hash.meta.json")
	if err := os.MkdirAll(filepath.Dir(metaPath), 0o755); err != nil {
		t.Fatal(err)
	}
	meta := revisionMeta{Schema: revisionSchema, SourceKind: ext.SourceNative, Source: "https://github.com/iwwwanow/owo", Location: "extensions/downgrade", Pin: "v1", ModulePath: "apps/downgrade", ContentHash: "hash", Status: "committed"}
	if err := writeMetaAtomic(metaPath, meta); err != nil {
		t.Fatal(err)
	}
	stateData, _ := json.Marshal(txState{Target: "apps/downgrade", RevisionDir: filepath.Dir(metaPath), RevisionMeta: metaPath, RevisionCreated: false, TargetExisted: true})
	if err := os.WriteFile(filepath.Join(txDir, stateFileName), stateData, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.recoverTxLocked(txDir); err != nil {
		t.Fatalf("recoverTxLocked: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "old.txt")); err != nil {
		t.Fatalf("active copy was not restored from backup: %v", err)
	}
	if _, err := os.Stat(backupDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("backup should be moved back to active: %v", err)
	}
}

func TestRecoverCommittedRestoreBranches(t *testing.T) {
	t.Run("rename error", func(t *testing.T) {
		m, paths := setupManager(t)
		txDir := filepath.Join(paths.Uploads, layout.ServiceTmpDir, "tx-restore-err")
		writeFile(t, filepath.Join(txDir, backupDirName, "old.txt"), "old")
		metaPath := filepath.Join(paths.Extensions, "src", "mod", "hash.meta.json")
		writeFile(t, metaPath, `{"schema":1,"sourceKind":"native","source":"https://github.com/iwwwanow/owo","location":"extensions/downgrade","pin":"v1","modulePath":"apps/downgrade","contentHash":"hash","status":"committed"}`)
		stateData, _ := json.Marshal(txState{Target: "apps/downgrade", RevisionDir: filepath.Dir(metaPath), RevisionMeta: metaPath, RevisionCreated: false, TargetExisted: true})
		if err := os.WriteFile(filepath.Join(txDir, stateFileName), stateData, 0o600); err != nil {
			t.Fatal(err)
		}
		stub(t, &renameFn, func(oldpath, newpath string) error { return os.ErrPermission })
		if err := m.recoverTxLocked(txDir); err == nil {
			t.Fatal("rename restore error expected")
		}
	})
	t.Run("created revision removed on restore", func(t *testing.T) {
		m, paths := setupManager(t)
		txDir := filepath.Join(paths.Uploads, layout.ServiceTmpDir, "tx-restore-created")
		writeFile(t, filepath.Join(txDir, backupDirName, "old.txt"), "old")
		metaPath := filepath.Join(paths.Extensions, "src", "mod", "hash.meta.json")
		writeFile(t, metaPath, `{"schema":1,"sourceKind":"native","source":"https://github.com/iwwwanow/owo","location":"extensions/downgrade","pin":"v1","modulePath":"apps/downgrade","contentHash":"hash","status":"committed"}`)
		writeFile(t, filepath.Join(metaPayloadDir(metaPath), "x.txt"), "x")
		stateData, _ := json.Marshal(txState{Target: "apps/downgrade", RevisionDir: metaPayloadDir(metaPath), RevisionMeta: metaPath, RevisionCreated: true, TargetExisted: true})
		if err := os.WriteFile(filepath.Join(txDir, stateFileName), stateData, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := m.recoverTxLocked(txDir); err != nil {
			t.Fatalf("recoverTxLocked: %v", err)
		}
		if _, err := os.Stat(filepath.Join(paths.Uploads, "apps", "downgrade", "old.txt")); err != nil {
			t.Fatalf("backup not restored: %v", err)
		}
		if _, err := os.Stat(metaPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("created revision should be removed: %v", err)
		}
	})
}

func TestInstallServerFailureRemovesCreatedRoot(t *testing.T) {
	m, paths := setupManager(t)
	writeServerSource(t, paths, ".sources/serverfail", sourceServerConfig)
	stub(t, &createTempFn, func(dir, pattern string) (*os.File, error) {
		if pattern == ".active-*" {
			return nil, os.ErrPermission
		}
		return os.CreateTemp(dir, pattern)
	})
	if _, err := m.Install(ext.InstallRequest{Path: "newserver", SourceKind: ext.SourceLocal, Location: ".sources/serverfail"}); err == nil || !strings.Contains(err.Error(), "record active revision") {
		t.Fatalf("install error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Uploads, "newserver")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("created root should be removed: %v", err)
	}
}

func TestPrepareSnapshotRejectsRemoteServerType(t *testing.T) {
	m, _ := setupManager(t)
	sourceDir := t.TempDir()
	writeFile(t, filepath.Join(sourceDir, "config.yaml"), strings.Replace(remoteClientConfig, "type: client", "type: server", 1))
	writeFile(t, filepath.Join(sourceDir, "index.lua"), "-- OWO\ndemo\n")
	if _, err := m.prepareSnapshotLocked(ext.InstallRequest{
		Path: "apps/demo", SourceKind: ext.SourceNative, Location: "demo", Pin: "v1",
	}, nil, t.TempDir(), resolvedSource{sourceDir: sourceDir, sourceURL: "https://github.com/iwwwanow/owo", location: "extensions/demo", pin: "v1"}); !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("remote server type err = %v", err)
	}
}

func TestListCatalogDownloadErrorBranch(t *testing.T) {
	fetcher := &archiveFetcher{archive: []byte("not gzip")}
	m, _ := newRemoteManager(t, fetcher)
	if _, err := m.ListCatalog(ext.SourceNative, "v1"); err == nil || !errors.Is(err, ext.ErrInvalidArgument) {
		t.Errorf("download error = %v", err)
	}
}

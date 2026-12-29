package core

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/iwwwanow/owo/internal/apps/core/content"
	"github.com/iwwwanow/owo/internal/apps/core/registry"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/layout"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	_ "modernc.org/sqlite"
)

func backupFixture(t *testing.T) (*Server, layout.Paths) {
	t.Helper()
	root := t.TempDir()
	paths := layout.FromEnv(func(key string) string {
		if key == "OWO_ROOT" {
			return root
		}
		return ""
	})
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(paths.Uploads, "ok.txt"), "ok")
	writeTestFile(t, filepath.Join(paths.Uploads, ".env"), "SECRET=1")
	writeTestFile(t, filepath.Join(paths.Uploads, ".env.local"), "SECRET=2")
	writeTestFile(t, filepath.Join(paths.Uploads, "sub", "ok.txt"), "sub")
	writeTestFile(t, filepath.Join(paths.Keys, "secrets.key"), "key")
	writeTestFile(t, filepath.Join(paths.Private, "mod", ".env.encrypted"), "enc")
	writeTestFile(t, filepath.Join(paths.Private, ".env.local"), "plain")
	writeTestFile(t, filepath.Join(paths.Extensions, "rev", "meta.json"), "{}")
	writeTestFile(t, filepath.Join(paths.Logs, "mod", "errors.jsonl"), "{}\n")
	if err := os.Symlink(".env", filepath.Join(paths.Uploads, "alias-env")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.Data, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"worker.db", "events.db"} {
		db, err := sql.Open("sqlite", filepath.Join(paths.Data, name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`CREATE TABLE t (v TEXT); INSERT INTO t VALUES ('x')`); err != nil {
			t.Fatal(err)
		}
		_ = db.Close()
	}
	if err := os.MkdirAll(filepath.Join(paths.Data, "mod"), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(paths.Data, "mod", "module.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE r (v TEXT); INSERT INTO r VALUES ('y')`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	// WAL sidecar-like file is skipped.
	writeTestFile(t, filepath.Join(paths.Data, "worker.db-wal"), "wal")
	srv := newCoreServer(t, paths.Uploads, paths.Cache, func(o *Options) { o.Paths = paths })
	return srv, paths
}

func TestBackupIndexAndGroups(t *testing.T) {
	srv, paths := backupFixture(t)
	ctx := context.Background()
	idx, err := srv.GetBackupIndex(ctx, &contracts.GetBackupIndexRequest{})
	if err != nil {
		t.Fatalf("GetBackupIndex: %v", err)
	}
	if len(idx.Groups) != len(backupGroupOrder) {
		t.Fatalf("groups = %d", len(idx.Groups))
	}
	byName := map[string]*contracts.BackupGroup{}
	for _, g := range idx.Groups {
		byName[g.GetName()] = g
	}
	uploads := byName["uploads"]
	if uploads == nil || !uploads.GetAvailable() || uploads.GetFileCount() != 2 || uploads.GetSizeBytes() != 5 {
		t.Fatalf("uploads group = %+v", uploads)
	}
	if uploads.GetLastModified() == nil {
		t.Error("uploads last_modified missing")
	}
	if !byName["private"].GetAvailable() || byName["private"].GetFileCount() != 1 {
		t.Errorf("private group = %+v", byName["private"])
	}

	// Missing optional group is available=false.
	missingRoot := t.TempDir()
	missingPaths := layout.Paths{Root: missingRoot, Uploads: filepath.Join(missingRoot, "uploads"), Data: filepath.Join(missingRoot, "data"), Keys: filepath.Join(missingRoot, "keys"), Extensions: filepath.Join(missingRoot, "extensions"), Logs: filepath.Join(missingRoot, "logs"), Cache: filepath.Join(missingRoot, "cache"), Private: filepath.Join(missingRoot, "private")}
	_ = os.MkdirAll(missingPaths.Uploads, 0o755)
	missingSrv := newCoreServer(t, missingPaths.Uploads, missingPaths.Cache, func(o *Options) { o.Paths = missingPaths })
	missingIdx, err := missingSrv.GetBackupIndex(ctx, &contracts.GetBackupIndexRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if missingIdx.Groups[1].GetAvailable() {
		t.Errorf("missing keys should be unavailable: %+v", missingIdx.Groups[1])
	}

	// Empty existing group streams an empty zip.
	emptyRoot := t.TempDir()
	emptyPaths := missingPaths
	emptyPaths.Uploads = filepath.Join(emptyRoot, "uploads")
	_ = os.MkdirAll(emptyPaths.Uploads, 0o755)
	emptySrv := newCoreServer(t, emptyPaths.Uploads, filepath.Join(emptyRoot, "cache"), func(o *Options) { o.Paths = emptyPaths })
	stream := &fakeBackupStream{}
	if err := emptySrv.Backup(&contracts.BackupRequest{Group: "uploads"}, stream); err != nil {
		t.Fatalf("empty zip: %v", err)
	}
	_, data := backupResult(t, stream)
	if _, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatalf("empty zip invalid: %v", err)
	}

	// Each group and all stream zips with expected paths/exclusions and snapshots.
	for _, group := range append(append([]string{}, backupGroupOrder...), "all") {
		stream := &fakeBackupStream{}
		if err := srv.Backup(&contracts.BackupRequest{Group: group}, stream); err != nil {
			t.Fatalf("Backup(%s): %v", group, err)
		}
		filename, data := backupResult(t, stream)
		if !strings.Contains(filename, group) {
			t.Errorf("filename %q missing group %q", filename, group)
		}
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatalf("zip %s: %v", group, err)
		}
		files := map[string]string{}
		for _, f := range zr.File {
			rc, _ := f.Open()
			var buf bytes.Buffer
			_, _ = buf.ReadFrom(rc)
			_ = rc.Close()
			files[f.Name] = buf.String()
		}
		switch group {
		case "uploads":
			if _, ok := files["uploads/ok.txt"]; !ok {
				t.Errorf("uploads missing ok.txt: %v", files)
			}
			for name := range files {
				if strings.Contains(name, ".env") || name == "uploads/alias-env" {
					t.Errorf("uploads leaked sensitive %s", name)
				}
			}
		case "private":
			if _, ok := files["private/mod/.env.encrypted"]; !ok {
				t.Errorf("private missing encrypted env: %v", files)
			}
			if _, ok := files["private/.env.local"]; ok {
				t.Errorf("private leaked plaintext env: %v", files)
			}
		case "data":
			names := []string{}
			for name := range files {
				names = append(names, name)
			}
			for _, want := range []string{"data/worker.db", "data/events.db", "data/mod/module.db"} {
				if _, ok := files[want]; !ok {
					t.Errorf("data missing snapshot %s in %v", want, names)
				}
			}
			for name := range files {
				if strings.HasSuffix(name, "-wal") || strings.HasSuffix(name, "-shm") {
					t.Errorf("data included sidecar %s", name)
				}
			}
			for _, f := range zr.File {
				if f.Name == "data/worker.db" {
					rc, _ := f.Open()
					var buf bytes.Buffer
					_, _ = buf.ReadFrom(rc)
					_ = rc.Close()
					snapshotPath := filepath.Join(t.TempDir(), "snap.db")
					if err := os.WriteFile(snapshotPath, buf.Bytes(), 0o600); err != nil {
						t.Fatal(err)
					}
					db, err := sql.Open("sqlite", snapshotPath)
					if err != nil {
						t.Fatal(err)
					}
					var v string
					if err := db.QueryRow(`SELECT v FROM t`).Scan(&v); err != nil || v != "x" {
						t.Errorf("snapshot query = %q, %v", v, err)
					}
					_ = db.Close()
				}
			}
		case "all":
			for _, want := range []string{"uploads/ok.txt", "keys/secrets.key", "private/mod/.env.encrypted", "logs/mod/errors.jsonl", "extensions/rev/meta.json", "data/worker.db"} {
				if _, ok := files[want]; !ok {
					t.Errorf("all missing %s", want)
				}
			}
		}
	}

	// Unknown group and unavailable optional group.
	if err := srv.Backup(&contracts.BackupRequest{Group: "unknown"}, &fakeBackupStream{}); status.Code(err) != codes.NotFound {
		t.Errorf("unknown group code = %v", status.Code(err))
	}
	missingGroupSrv := newCoreServer(t, paths.Uploads, paths.Cache, func(o *Options) {
		p := paths
		p.Keys = filepath.Join(t.TempDir(), "missing")
		o.Paths = p
	})
	if err := missingGroupSrv.Backup(&contracts.BackupRequest{Group: "keys"}, &fakeBackupStream{}); status.Code(err) != codes.NotFound {
		t.Errorf("missing group code = %v", status.Code(err))
	}
	// all skips missing groups.
	stream = &fakeBackupStream{}
	if err := missingGroupSrv.Backup(&contracts.BackupRequest{Group: "all"}, stream); err != nil {
		t.Fatalf("all with missing group: %v", err)
	}
	// Corrupt sqlite file fails closed before metadata.
	corruptSrv, corruptPaths := backupFixture(t)
	writeTestFile(t, filepath.Join(corruptPaths.Data, "bad.db"), "SQLite format 3\x00not-a-database")
	stream = &fakeBackupStream{}
	if err := corruptSrv.Backup(&contracts.BackupRequest{Group: "data"}, stream); status.Code(err) != codes.Internal {
		t.Fatalf("corrupt snapshot code = %v", status.Code(err))
	}
	if len(stream.msgs) != 0 {
		t.Errorf("fail-closed sent messages: %d", len(stream.msgs))
	}
	// Feature disabled.
	disabled := newCoreServer(t, paths.Uploads, paths.Cache, func(o *Options) {
		o.Registry = registry.New(registry.Options{DisabledFeatures: map[string]bool{domain.FeatureCoreBackup: true}})
	})
	if _, err := disabled.GetBackupIndex(ctx, &contracts.GetBackupIndexRequest{}); status.Code(err) != codes.FailedPrecondition {
		t.Errorf("disabled index code = %v", status.Code(err))
	}
	// Direct helper error/edges.
	if got := quoteSQLitePath("a'b"); got != "'a''b'" {
		t.Errorf("quoteSQLitePath = %q", got)
	}
	if got := backupGroupDir(paths, "nope"); got != "" {
		t.Errorf("unknown dir = %q", got)
	}
	if _, err := corruptSrv.collectBackupGroup("nope", t.TempDir()); !errors.Is(err, errUnknownBackupGroup) {
		t.Errorf("unknown collect = %v", err)
	}
	if !skipBackupPath("uploads", ".owo.tmp/x") || !skipBackupPath("uploads", "a/.env") || skipBackupPath("private", ".env.encrypted") {
		t.Error("skipBackupPath mismatch")
	}
	if backupPathsForNilStore := (&Server{}).backupPaths(); backupPathsForNilStore.Uploads != "" {
		t.Errorf("empty backupPaths = %+v", backupPathsForNilStore)
	}
	_ = content.Store{}
}

func TestBackupCoverageEdges(t *testing.T) {
	srv, paths := backupFixture(t)
	// Symlinks, directory symlink, FIFO, symlink-to-env in uploads.
	if err := os.Symlink("ok.txt", filepath.Join(paths.Uploads, "link-ok")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", filepath.Join(paths.Uploads, "broken")); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "out")
	writeTestFile(t, outside, "out")
	if err := os.Symlink(outside, filepath.Join(paths.Uploads, "outside")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("sub", filepath.Join(paths.Uploads, "dirlink")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(paths.Uploads, "fifo"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(paths.Uploads, ".owo.tmp"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(paths.Uploads, ".owo.tmp", "secret"), "x")
	info := srv.backupGroupInfo("uploads")
	if !info.GetAvailable() || info.GetFileCount() == 0 {
		t.Fatalf("uploads info = %+v", info)
	}
	if got := srv.backupGroupInfo("unknown"); got.GetAvailable() || got.GetName() != "unknown" {
		t.Fatalf("unknown info = %+v", got)
	}
	// Walk callback error branches.
	oldWalk := filepathWalk
	defer func() { filepathWalk = oldWalk }()
	filepathWalk = func(root string, fn filepath.WalkFunc) error {
		return fn(root, nil, os.ErrNotExist)
	}
	if got := srv.backupGroupInfo("uploads"); !got.GetAvailable() {
		t.Fatalf("walk notexist info = %+v", got)
	}
	filepathWalk = func(root string, fn filepath.WalkFunc) error {
		return fn(root, nil, os.ErrPermission)
	}
	if got := srv.backupGroupInfo("uploads"); got.GetAvailable() {
		t.Fatalf("walk err info = %+v", got)
	}
	if _, err := srv.collectBackupGroup("uploads", t.TempDir()); err == nil {
		t.Fatal("expected collect walk error")
	}
	// Stat error on non-dir group and permission error.
	filePaths := paths
	filePaths.Keys = filepath.Join(t.TempDir(), "keysfile")
	writeTestFile(t, filePaths.Keys, "x")
	srvFile := newCoreServer(t, paths.Uploads, paths.Cache, func(o *Options) { o.Paths = filePaths })
	if _, err := srvFile.collectBackupGroup("keys", t.TempDir()); status.Code(err) != codes.NotFound {
		t.Fatalf("non-dir group = %v", err)
	}
	permDir := t.TempDir()
	permKeys := filepath.Join(permDir, "keys")
	writeTestFile(t, permKeys, "x")
	if err := os.Chmod(permDir, 0o000); err != nil {
		t.Fatal(err)
	}
	permPaths := paths
	permPaths.Keys = permKeys
	srvPerm := newCoreServer(t, paths.Uploads, paths.Cache, func(o *Options) { o.Paths = permPaths })
	if _, err := srvPerm.collectBackupGroup("keys", t.TempDir()); err == nil {
		t.Fatal("expected stat permission error")
	}
	_ = os.Chmod(permDir, 0o700)

	// snapshotSQLite MkdirAll error.
	blocker := filepath.Join(t.TempDir(), "block")
	writeTestFile(t, blocker, "x")
	if _, err := snapshotSQLite(filepath.Join(paths.Data, "worker.db"), blocker, 1); err == nil {
		t.Fatal("expected snapshot mkdir error")
	}
	// Backup temp dir error.
	oldTemp := backupTempDirFn
	backupTempDirFn = func(string, string) (string, error) { return "", errors.New("temp") }
	defer func() { backupTempDirFn = oldTemp }()
	if err := srv.Backup(&contracts.BackupRequest{Group: "uploads"}, &fakeBackupStream{}); status.Code(err) != codes.Internal {
		t.Fatalf("temp error code = %v", status.Code(err))
	}
	backupTempDirFn = oldTemp
	// Unknown error mapping.
	if err := srv.backupCollectionError(errUnknownBackupGroup); status.Code(err) != codes.NotFound {
		t.Fatalf("unknown mapping = %v", err)
	}
	filepathWalk = oldWalk
	// collectBackupGroup with .owo.tmp directory skipped and files included.
	entries, err := srv.collectBackupGroup("uploads", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range entries {
		if strings.Contains(e.relPath, ".owo.tmp") {
			t.Fatalf("included tmp: %+v", e)
		}
		if e.relPath == "uploads/fifo" {
			t.Fatalf("included fifo: %+v", e)
		}
		if e.relPath == "uploads/link-ok" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected link-ok entry in %+v", entries)
	}
}

func TestBackupAllCumulativeLimitsAndSQLOpenError(t *testing.T) {
	_, paths := backupFixture(t)
	for _, tc := range []struct {
		name   string
		opts   func(*Options)
		reason contracts.BackupLimitExceeded_Reason
	}{
		{"bytes", func(o *Options) { o.BackupMaxBytes = 6 }, contracts.BackupLimitExceeded_REASON_MAX_BYTES},
		{"files", func(o *Options) { o.BackupMaxFiles = 2 }, contracts.BackupLimitExceeded_REASON_MAX_FILES},
	} {
		t.Run(tc.name, func(t *testing.T) {
			limited := newCoreServer(t, paths.Uploads, paths.Cache, func(o *Options) {
				o.Paths = paths
				tc.opts(o)
			})
			err := limited.Backup(&contracts.BackupRequest{Group: "all"}, &fakeBackupStream{})
			backupLimitDetail(t, err, tc.reason)
		})
	}
	oldOpen := backupSQLOpen
	backupSQLOpen = func(string, string) (*sql.DB, error) { return nil, errors.New("open sqlite") }
	defer func() { backupSQLOpen = oldOpen }()
	if _, err := snapshotSQLite(filepath.Join(paths.Data, "worker.db"), t.TempDir(), 1); err == nil {
		t.Fatal("expected snapshot sql open error")
	}
}

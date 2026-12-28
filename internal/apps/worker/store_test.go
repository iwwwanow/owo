package worker

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenSnapshotStoreErrors(t *testing.T) {
	if _, err := OpenSnapshotStore(""); err == nil {
		t.Fatal("empty path expected error")
	}
	root := t.TempDir()
	if _, err := OpenSnapshotStore(filepath.Join(root, "worker.db")); err != nil {
		t.Fatalf("OpenSnapshotStore valid: %v", err)
	}
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenSnapshotStore(filepath.Join(file, "worker.db")); err == nil {
		t.Fatal("file parent expected error")
	}
	if _, err := OpenSnapshotStore(root); err == nil {
		t.Fatal("directory db path expected error")
	}
}

func TestSnapshotStoreOperationsAndErrors(t *testing.T) {
	ctx := context.Background()
	store, err := OpenSnapshotStore(filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	if initialized, err := store.IsInitialized(ctx, "repo"); err != nil || initialized {
		t.Fatalf("IsInitialized empty = %v, %v", initialized, err)
	}
	entries := map[string]SnapshotEntry{
		"a":     {RepoPath: "repo", Path: "a", MtimeNS: 1, CtimeNS: 2, Size: 3, Inode: 4, Mode: 5, MaxMtimeNS: 6, SHA256: "hash"},
		"sub/b": {RepoPath: "repo", Path: "sub/b", IsDir: true, MtimeNS: 7, CtimeNS: 8, Size: 9, Inode: 10, Mode: 11, MaxMtimeNS: 12},
	}
	if err := store.ApplySnapshot(ctx, "repo", entries, nil, true); err != nil {
		t.Fatalf("ApplySnapshot: %v", err)
	}
	if initialized, err := store.IsInitialized(ctx, "repo"); err != nil || !initialized {
		t.Fatalf("IsInitialized = %v, %v", initialized, err)
	}
	loaded, initialized, err := store.LoadSnapshot(ctx, "repo")
	if err != nil || !initialized || len(loaded) != 2 {
		t.Fatalf("LoadSnapshot = %+v, %v, %v", loaded, initialized, err)
	}
	if loaded["a"].Size != 3 || loaded["a"].SHA256 != "hash" || !loaded["sub/b"].IsDir {
		t.Fatalf("loaded = %+v", loaded)
	}
	delete(entries, "a")
	entries["sub/b"] = SnapshotEntry{RepoPath: "repo", Path: "sub/b", IsDir: false, MtimeNS: 70}
	if err := store.ApplySnapshot(ctx, "repo", entries, []string{"a"}, false); err != nil {
		t.Fatalf("ApplySnapshot update: %v", err)
	}
	loaded, _, err = store.LoadSnapshot(ctx, "repo")
	if err != nil || len(loaded) != 1 || loaded["sub/b"].IsDir || loaded["sub/b"].MtimeNS != 70 {
		t.Fatalf("loaded after update = %+v, %v", loaded, err)
	}

	// Trigger query/scan/apply error branches with a broken database.
	raw, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "raw.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`CREATE TABLE snapshot (repo_path TEXT, path TEXT, is_dir TEXT, mtime_ns INT, ctime_ns INT, size INT, inode INT, mode INT, max_mtime_ns INT, sha256 TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO snapshot VALUES ('repo', 'bad', 'not-int', 1, 2, 3, 4, 5, 6, '')`); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	broken := &SnapshotStore{db: raw}
	if _, _, err := broken.LoadSnapshot(ctx, "repo"); err == nil {
		t.Fatal("scan error expected")
	}
	if _, err := broken.IsInitialized(ctx, "repo"); err != nil {
		t.Fatalf("IsInitialized no row: %v", err)
	}
	if _, err := raw.Exec(`INSERT INTO meta VALUES ('repo_baseline:repo', '1')`); err != nil {
		t.Fatal(err)
	}
	if initialized, err := broken.IsInitialized(ctx, "repo"); err != nil || !initialized {
		t.Fatalf("IsInitialized broken = %v, %v", initialized, err)
	}
	if err := broken.ApplySnapshot(ctx, "repo", nil, nil, true); err != nil {
		t.Fatalf("baseline update ok: %v", err)
	}
	if _, err := raw.Exec(`DROP TABLE snapshot`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := broken.LoadSnapshot(ctx, "repo"); err == nil {
		t.Fatal("query error expected")
	}
	if err := broken.ApplySnapshot(ctx, "repo", map[string]SnapshotEntry{"x": {Path: "x"}}, nil, false); err == nil {
		t.Fatal("upsert error expected")
	}
	if err := broken.ApplySnapshot(ctx, "repo", nil, []string{"bad"}, false); err == nil {
		t.Fatal("delete error expected")
	}
	if _, err := raw.Exec(`DROP TABLE meta`); err != nil {
		t.Fatal(err)
	}
	if _, err := broken.IsInitialized(ctx, "repo"); err == nil {
		t.Fatal("meta query error expected")
	}
	if err := broken.ApplySnapshot(ctx, "repo", nil, nil, true); err == nil {
		t.Fatal("baseline exec error expected")
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := broken.ApplySnapshot(ctx, "repo", nil, nil, false); err == nil {
		t.Fatal("begin tx error expected")
	}
	if (*SnapshotStore)(nil).Close() != nil {
		t.Fatal("nil close")
	}
}

func TestSnapshotStoreCommitError(t *testing.T) {
	ctx := context.Background()
	store, err := OpenSnapshotStore(filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	// Closing the underlying handle after BeginTx is hard to time; instead a
	// read-only directory database exercises open/init errors above and a
	// canceled context exercises ExecContext paths.
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := store.ApplySnapshot(canceled, "repo", nil, nil, true); err == nil {
		t.Fatal("canceled apply expected error")
	}
	_ = store.Close()
	if err := store.Close(); err != nil && !errors.Is(err, sql.ErrConnDone) {
		// second close is allowed to return nil or a driver error
	}
}

func TestSnapshotStoreSeams(t *testing.T) {
	ctx := context.Background()
	oldOpen := sqlOpen
	sqlOpen = func(string, string) (*sql.DB, error) { return nil, errors.New("open seam") }
	if _, err := OpenSnapshotStore(filepath.Join(t.TempDir(), "x.db")); err == nil {
		t.Fatal("sqlOpen error expected")
	}
	sqlOpen = oldOpen

	store, err := OpenSnapshotStore(filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	if err := store.ApplySnapshot(ctx, "repo", map[string]SnapshotEntry{"a": {Path: "a"}}, nil, false); err != nil {
		t.Fatal(err)
	}
	oldRowsErr := rowsErr
	rowsErr = func(*sql.Rows) error { return errors.New("rows seam") }
	if _, _, err := store.LoadSnapshot(ctx, "repo"); err == nil {
		t.Fatal("rowsErr seam expected error")
	}
	rowsErr = oldRowsErr

	oldCommit := txCommit
	txCommit = func(*sql.Tx) error { return errors.New("commit seam") }
	if err := store.ApplySnapshot(ctx, "repo", map[string]SnapshotEntry{"b": {Path: "b"}}, nil, false); err == nil {
		t.Fatal("commit seam expected error")
	}
	txCommit = oldCommit
}

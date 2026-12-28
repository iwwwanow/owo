package worker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

type unsupportedFileInfo struct{}

func (unsupportedFileInfo) Name() string       { return "x" }
func (unsupportedFileInfo) Size() int64        { return 0 }
func (unsupportedFileInfo) Mode() os.FileMode  { return 0 }
func (unsupportedFileInfo) ModTime() time.Time { return time.Time{} }
func (unsupportedFileInfo) IsDir() bool        { return false }
func (unsupportedFileInfo) Sys() any           { return struct{}{} }

func setupScanner(t *testing.T) (string, *Scanner, *SnapshotStore) {
	t.Helper()
	root := t.TempDir()
	store, err := OpenSnapshotStore(filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return root, NewScanner(root, store), store
}

func writeRepoFile(t *testing.T, root, rel, body string) string {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return full
}

func scanEvents(t *testing.T, scanner *Scanner, repo string, suppress map[string]bool) []string {
	t.Helper()
	events, err := scanner.ScanRepo(context.Background(), repo, suppress)
	if err != nil {
		t.Fatalf("ScanRepo(%s): %v", repo, err)
	}
	return events
}

func TestScannerInvalidCases(t *testing.T) {
	root, scanner, store := setupScanner(t)
	if _, err := scanner.ScanRepo(context.Background(), "../bad", nil); err == nil {
		t.Fatal("invalid repo path expected error")
	}
	if _, err := NewScanner(root, nil).ScanRepo(context.Background(), "repo", nil); err == nil {
		t.Fatal("nil store expected error")
	}
	if _, err := scanner.ScanRepo(context.Background(), "missing", nil); err == nil {
		t.Fatal("missing repo expected error")
	}
	writeRepoFile(t, root, "file", "x")
	if _, err := scanner.ScanRepo(context.Background(), "file", nil); err == nil {
		t.Fatal("file repo root expected error")
	}
	if err := os.Symlink(filepath.Join(root, "file"), filepath.Join(root, "linkroot")); err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.ScanRepo(context.Background(), "linkroot", nil); err == nil {
		t.Fatal("symlink repo root expected error")
	}
	if err := os.MkdirAll(filepath.Join(root, "cancel"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := scanner.ScanRepo(ctx, "cancel", nil); err == nil {
		t.Fatal("canceled scan expected error")
	}
	if _, err := signatureFromInfo(nil); err == nil {
		t.Fatal("nil info expected error")
	}
	if _, err := signatureFromInfo(unsupportedFileInfo{}); err == nil {
		t.Fatal("unsupported stat expected error")
	}
	if _, err := hashFile(filepath.Join(root, "missing")); err == nil {
		t.Fatal("hash missing expected error")
	}
	if _, err := hashFile(t.TempDir()); err == nil {
		t.Fatal("hash directory read error expected")
	}
	if _, err := (*Scanner)(nil).Initialized(context.Background(), "repo"); err == nil {
		t.Fatal("nil scanner Initialized expected error")
	}
	if _, err := NewScanner(root, nil).Initialized(context.Background(), "repo"); err == nil {
		t.Fatal("nil store Initialized expected error")
	}
	if initialized, err := scanner.Initialized(context.Background(), "repo"); err != nil || initialized {
		t.Fatalf("Initialized uninitialized = %v, %v", initialized, err)
	}
	_ = store
}

func TestScannerBaselineDiffAndSuppression(t *testing.T) {
	root, scanner, store := setupScanner(t)
	writeRepoFile(t, root, "repo/.git/config", "gitconfig")
	a := writeRepoFile(t, root, "repo/a.txt", "one")
	b := writeRepoFile(t, root, "repo/sub/b.txt", "two")
	base := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(b, base, base); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.txt", filepath.Join(root, "repo", "link")); err != nil {
		t.Fatal(err)
	}
	if events := scanEvents(t, scanner, "repo", nil); len(events) != 0 {
		t.Fatalf("baseline events = %v, want none", events)
	}
	loaded, initialized, err := store.LoadSnapshot(context.Background(), "repo")
	if err != nil || !initialized {
		t.Fatalf("LoadSnapshot = %v, %v", initialized, err)
	}
	if _, ok := loaded[".git"]; ok {
		t.Fatal(".git leaked into snapshot")
	}
	if _, ok := loaded[".git/config"]; ok {
		t.Fatal(".git/config leaked into snapshot")
	}
	if !loaded["link"].IsDir == false || os.FileMode(loaded["link"].Mode)&os.ModeSymlink == 0 {
		t.Fatalf("symlink entry = %+v", loaded["link"])
	}
	if loaded["sub"].MaxMtimeNS < base.UnixNano() {
		t.Fatalf("sub max mtime = %d, want >= %d", loaded["sub"].MaxMtimeNS, base.UnixNano())
	}

	// Content modification of an existing file; old hash is empty in baseline.
	if err := os.WriteFile(a, []byte("one changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if events := scanEvents(t, scanner, "repo", nil); !reflect.DeepEqual(events, []string{"repo/a.txt"}) {
		t.Fatalf("modify events = %v", events)
	}
	loaded, _, _ = store.LoadSnapshot(context.Background(), "repo")
	if loaded["a.txt"].SHA256 == "" {
		t.Fatal("changed file hash not stored")
	}
	// Metadata-only change after a hash is known must not emit an event.
	if err := os.Chmod(a, 0o600); err != nil {
		t.Fatal(err)
	}
	if events := scanEvents(t, scanner, "repo", nil); len(events) != 0 {
		t.Fatalf("chmod hash-equivalent events = %v, want none", events)
	}
	// Child file change bumps parent max_mtime silently when directory mtime
	// itself did not change.
	later := base.Add(time.Hour)
	if err := os.WriteFile(b, []byte("two changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(b, later, later); err != nil {
		t.Fatal(err)
	}
	if events := scanEvents(t, scanner, "repo", nil); !reflect.DeepEqual(events, []string{"repo/sub/b.txt"}) {
		t.Fatalf("child modification events = %v", events)
	}
	loaded, _, _ = store.LoadSnapshot(context.Background(), "repo")
	if loaded["sub"].MaxMtimeNS < later.UnixNano() {
		t.Fatalf("sub max mtime not propagated: %+v", loaded["sub"])
	}

	// New file changes both the file and its directory mtime.
	c := writeRepoFile(t, root, "repo/sub/c.txt", "new")
	events := scanEvents(t, scanner, "repo", nil)
	if !contains(events, "repo/sub/c.txt") || !contains(events, "repo/sub") {
		t.Fatalf("add events = %v", events)
	}
	if err := os.Remove(c); err != nil {
		t.Fatal(err)
	}
	events = scanEvents(t, scanner, "repo", nil)
	if !contains(events, "repo/sub/c.txt") || !contains(events, "repo/sub") {
		t.Fatalf("delete events = %v", events)
	}
	// Rename produces delete + add.
	if err := os.Rename(filepath.Join(root, "repo", "a.txt"), filepath.Join(root, "repo", "renamed.txt")); err != nil {
		t.Fatal(err)
	}
	events = scanEvents(t, scanner, "repo", nil)
	if !contains(events, "repo/a.txt") || !contains(events, "repo/renamed.txt") {
		t.Fatalf("rename events = %v", events)
	}
	// Suppressed path updates snapshot silently.
	if err := os.WriteFile(filepath.Join(root, "repo", "renamed.txt"), []byte("again"), 0o644); err != nil {
		t.Fatal(err)
	}
	if events := scanEvents(t, scanner, "repo", map[string]bool{"repo/renamed.txt": true}); len(events) != 0 {
		t.Fatalf("suppressed events = %v", events)
	}
	if events := scanEvents(t, scanner, "repo", nil); len(events) != 0 {
		t.Fatalf("events after suppressed scan = %v", events)
	}
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestScannerWalkAndHashErrors(t *testing.T) {
	root, scanner, store := setupScanner(t)
	writeRepoFile(t, root, "repo/sub/file.txt", "data")
	if events := scanEvents(t, scanner, "repo", nil); len(events) != 0 {
		t.Fatal(events)
	}
	// Unreadable directory aborts without changing snapshot rows.
	before, _, _ := store.LoadSnapshot(context.Background(), "repo")
	subDir := filepath.Join(root, "repo", "sub")
	if err := os.Chmod(subDir, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(subDir, 0o755) })
	if _, err := scanner.ScanRepo(context.Background(), "repo", nil); err == nil {
		t.Fatal("unreadable directory expected error")
	}
	after, _, _ := store.LoadSnapshot(context.Background(), "repo")
	if !reflect.DeepEqual(before, after) {
		t.Fatal("snapshot changed after failed walk")
	}
	if err := os.Chmod(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Hash failure on a changed unreadable regular file.
	file := filepath.Join(root, "repo", "sub", "file.txt")
	if err := os.Chmod(file, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(file, 0o644) })
	modified := time.Now().Add(2 * time.Hour)
	if err := os.Chtimes(file, modified, modified); err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.ScanRepo(context.Background(), "repo", nil); err == nil {
		t.Fatal("unreadable changed file expected hash error")
	}
	if err := os.Chmod(file, 0o644); err != nil {
		t.Fatal(err)
	}

	// Store errors on load and baseline apply.
	otherStore, err := OpenSnapshotStore(filepath.Join(t.TempDir(), "other.db"))
	if err != nil {
		t.Fatal(err)
	}
	otherScanner := NewScanner(root, otherStore)
	if _, err := otherStore.db.Exec(`DROP TABLE snapshot`); err != nil {
		t.Fatal(err)
	}
	if _, err := otherScanner.ScanRepo(context.Background(), "repo", nil); err == nil {
		t.Fatal("load error expected")
	}
	_ = otherStore.Close()
	if _, err := otherScanner.ScanRepo(context.Background(), "repo", nil); err == nil {
		t.Fatal("closed store load error expected")
	}
	// Apply error in an initialized repo.
	writeRepoFile(t, root, "repo2/file.txt", "x")
	if events := scanEvents(t, scanner, "repo2", nil); len(events) != 0 {
		t.Fatal(events)
	}
	if _, err := store.db.Exec(`DROP TABLE snapshot`); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "repo2", "file.txt"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.ScanRepo(context.Background(), "repo2", nil); err == nil {
		t.Fatal("apply error expected")
	}
}

func TestScannerBaselineApplyError(t *testing.T) {
	root, scanner, store := setupScanner(t)
	writeRepoFile(t, root, "repo/file.txt", "x")
	if _, err := store.db.Exec(`CREATE TRIGGER fail_snapshot BEFORE INSERT ON snapshot BEGIN SELECT RAISE(FAIL, 'fail'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.ScanRepo(context.Background(), "repo", nil); err == nil {
		t.Fatal("baseline apply error expected")
	}
	if _, err := store.db.Exec(`DROP TRIGGER fail_snapshot`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`DROP TABLE meta`); err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.ScanRepo(context.Background(), "repo", map[string]bool{"repo/x": true}); err == nil {
		t.Fatal("baseline load meta error expected")
	}
}

func TestUpdateParentMaxMtimeEdgeCases(t *testing.T) {
	entries := map[string]SnapshotEntry{
		"a":       {IsDir: true, MaxMtimeNS: 10, MtimeNS: 10},
		"a/b":     {IsDir: false, MaxMtimeNS: 20, MtimeNS: 20},
		"a/fake":  {IsDir: false, MaxMtimeNS: 30, MtimeNS: 30},
		"missing": {IsDir: false, MaxMtimeNS: 40, MtimeNS: 40},
	}
	updateParentMaxMtime(entries)
	if entries["a"].MaxMtimeNS != 30 {
		t.Fatalf("parent max = %d, want 30", entries["a"].MaxMtimeNS)
	}
}

func TestScannerDotGitFileAndLstatSeams(t *testing.T) {
	root, scanner, store := setupScanner(t)
	writeRepoFile(t, root, "repo/.git", "gitdir: ../x")
	writeRepoFile(t, root, "repo/bad", "x")
	if events := scanEvents(t, scanner, "repo", nil); len(events) != 0 {
		t.Fatal(events)
	}
	loaded, _, _ := store.LoadSnapshot(context.Background(), "repo")
	if _, ok := loaded[".git"]; ok {
		t.Fatal(".git file must be skipped")
	}
	oldLstat := lstatFile
	lstatFile = func(path string) (os.FileInfo, error) {
		if filepath.Base(path) == "bad" {
			return nil, errors.New("lstat seam")
		}
		return oldLstat(path)
	}
	if _, err := scanner.ScanRepo(context.Background(), "repo", nil); err == nil {
		t.Fatal("lstat error expected")
	}
	lstatFile = func(path string) (os.FileInfo, error) {
		if filepath.Base(path) == "bad" {
			return unsupportedFileInfo{}, nil
		}
		return oldLstat(path)
	}
	if _, err := scanner.ScanRepo(context.Background(), "repo", nil); err == nil {
		t.Fatal("signature error expected")
	}
	lstatFile = oldLstat
}

func TestScannerHashWithOldHashAndApplyErrors(t *testing.T) {
	root, scanner, store := setupScanner(t)
	file := writeRepoFile(t, root, "repo/f.txt", "one")
	if events := scanEvents(t, scanner, "repo", nil); len(events) != 0 {
		t.Fatal(events)
	}
	if err := os.WriteFile(file, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if events := scanEvents(t, scanner, "repo", nil); !contains(events, "repo/f.txt") {
		t.Fatalf("first change = %v", events)
	}
	// Now old hash is known: unreadable changed file hits hash error in that branch.
	if err := os.Chmod(file, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(file, 0o644) })
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(file, later, later); err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.ScanRepo(context.Background(), "repo", nil); err == nil {
		t.Fatal("hash error with old hash expected")
	}
	if err := os.Chmod(file, 0o644); err != nil {
		t.Fatal(err)
	}
	// Apply error on initialized repo via failing insert trigger.
	if _, err := store.db.Exec(`CREATE TRIGGER fail_snapshot BEFORE INSERT ON snapshot BEGIN SELECT RAISE(FAIL, 'fail'); END`); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("three"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.ScanRepo(context.Background(), "repo", nil); err == nil {
		t.Fatal("initialized apply error expected")
	}
	if _, err := store.db.Exec(`DROP TRIGGER fail_snapshot`); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateParentMaxMtimeMissingParents(t *testing.T) {
	entries := map[string]SnapshotEntry{
		"x/y":   {MaxMtimeNS: 5},
		"not/a": {MaxMtimeNS: 7},
		"not":   {IsDir: false, MaxMtimeNS: 1},
	}
	updateParentMaxMtime(entries)
	if entries["not"].MaxMtimeNS != 1 {
		t.Fatalf("non-dir parent must not change: %+v", entries["not"])
	}
}

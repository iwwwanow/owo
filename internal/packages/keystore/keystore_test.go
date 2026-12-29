package keystore

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("rand failed") }

func TestValidateKeyIDAndPath(t *testing.T) {
	if err := ValidateKeyID("instance"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateKeyID("extensions/abc/key-1"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", "../x", "/abs", "a//b", "a/./b", "a/.hidden", "a\\b", "a\x00b", ".x", "-x", "a/.."} {
		if err := ValidateKeyID(id); err == nil {
			t.Errorf("ValidateKeyID(%q) expected error", id)
		}
	}
	dir := t.TempDir()
	s := New(dir)
	path, err := s.KeyPath("extensions/a/key")
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, "extensions", "a", "key") {
		t.Errorf("path = %q", path)
	}
	if s.Dir() != dir {
		t.Errorf("Dir = %q", s.Dir())
	}

	cases := []*Store{
		NewWithOptions(Options{Dir: dir, PathStrategy: func(string, string) (string, error) { return "", errors.New("strategy failed") }}),
		NewWithOptions(Options{Dir: dir, PathStrategy: func(string, string) (string, error) { return "relative", nil }}),
		NewWithOptions(Options{Dir: dir, PathStrategy: func(string, string) (string, error) { return filepath.Join(dir, "..", "escape"), nil }}),
		NewWithOptions(Options{Dir: dir, PathStrategy: func(string, string) (string, error) { return dir, nil }}),
		NewWithOptions(Options{Dir: "", PathStrategy: func(string, string) (string, error) { return dir, nil }}),
	}
	for i, tc := range cases {
		if _, err := tc.KeyPath("key"); err == nil {
			t.Errorf("case %d expected error", i)
		}
	}
}

func TestEnsureKeyGeneratesAndReads(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "keys")
	s := New(dir)
	key, err := s.EnsureKey("instance")
	if err != nil {
		t.Fatalf("EnsureKey: %v", err)
	}
	if len(key) != KeySize {
		t.Fatalf("key length = %d", len(key))
	}
	info, err := os.Lstat(filepath.Join(dir, "instance"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("key mode = %o", info.Mode().Perm())
	}
	again, err := s.EnsureKey("instance")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(key, again) {
		t.Error("second EnsureKey returned different key")
	}
	key[0] ^= 0xff
	third, err := s.EnsureKey("instance")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(key, third) {
		t.Error("EnsureKey returned internal slice")
	}

	nested, err := s.EnsureKey("extensions/abc/key")
	if err != nil {
		t.Fatalf("nested key: %v", err)
	}
	if len(nested) != KeySize {
		t.Errorf("nested key length = %d", len(nested))
	}
	if _, err := s.EnsureKey("extensions/abc/key"); err != nil {
		t.Fatalf("nested key second call: %v", err)
	}
	subInfo, err := os.Lstat(filepath.Join(dir, "extensions"))
	if err != nil {
		t.Fatal(err)
	}
	if subInfo.Mode().Perm() != 0o700 {
		t.Errorf("subdir mode = %o", subInfo.Mode().Perm())
	}
}

func TestEnsureKeyConcurrent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "keys")
	s := New(dir)
	var wg sync.WaitGroup
	results := make([][]byte, 8)
	errs := make([]error, 8)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = s.EnsureKey("same")
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent %d: %v", i, err)
		}
		if !bytes.Equal(results[i], results[0]) {
			t.Errorf("concurrent %d different key", i)
		}
	}
}

func TestEnsureKeyErrors(t *testing.T) {
	root := t.TempDir()

	t.Run("invalid id", func(t *testing.T) {
		if _, err := New(filepath.Join(root, "bad-id")).EnsureKey("../x"); err == nil {
			t.Fatal("expected invalid id error")
		}
	})

	t.Run("root dir symlink", func(t *testing.T) {
		target := t.TempDir()
		dir := filepath.Join(root, "keys-link")
		if err := os.Symlink(target, dir); err != nil {
			t.Fatal(err)
		}
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "must not be a symlink") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("root dir file", func(t *testing.T) {
		dir := filepath.Join(root, "keys-file")
		if err := os.WriteFile(dir, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "is not a directory") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("root stat error", func(t *testing.T) {
		dir := filepath.Join(root, "keys-stat-error")
		old := lstatFn
		t.Cleanup(func() { lstatFn = old })
		lstatFn = func(string) (os.FileInfo, error) { return nil, os.ErrPermission }
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "stat keys directory") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("root mkdir error", func(t *testing.T) {
		dir := filepath.Join(root, "keys-mkdir-error")
		old := mkdirFn
		t.Cleanup(func() { mkdirFn = old })
		mkdirFn = func(string, os.FileMode) error { return os.ErrPermission }
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "create keys directory") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("root mkdir race success", func(t *testing.T) {
		dir := filepath.Join(root, "keys-mkdir-race")
		old := mkdirFn
		t.Cleanup(func() { mkdirFn = old })
		mkdirFn = func(path string, perm os.FileMode) error {
			if err := os.Mkdir(path, perm); err != nil {
				return err
			}
			return os.ErrExist
		}
		key, err := New(dir).EnsureKey("k")
		if err != nil || len(key) != KeySize {
			t.Fatalf("EnsureKey race = %d %v", len(key), err)
		}
	})

	t.Run("root mkdir race stat error", func(t *testing.T) {
		dir := filepath.Join(root, "keys-mkdir-race-stat")
		oldMkdir, oldLstat := mkdirFn, lstatFn
		t.Cleanup(func() { mkdirFn, lstatFn = oldMkdir, oldLstat })
		calls := 0
		lstatFn = func(path string) (os.FileInfo, error) {
			if path == dir {
				calls++
				if calls > 1 {
					return nil, os.ErrPermission
				}
			}
			return oldLstat(path)
		}
		mkdirFn = func(string, os.FileMode) error { return os.ErrExist }
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "stat keys directory") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("root mkdir race not directory", func(t *testing.T) {
		dir := filepath.Join(root, "keys-mkdir-race-file")
		old := mkdirFn
		t.Cleanup(func() { mkdirFn = old })
		mkdirFn = func(path string, _ os.FileMode) error {
			if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
				return err
			}
			return os.ErrExist
		}
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "is not a directory") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("subdir mkdir race success", func(t *testing.T) {
		dir := filepath.Join(root, "keys-sub-mkdir-race")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		old := mkdirFn
		t.Cleanup(func() { mkdirFn = old })
		mkdirFn = func(path string, perm os.FileMode) error {
			if err := os.Mkdir(path, perm); err != nil {
				return err
			}
			return os.ErrExist
		}
		if _, err := New(dir).EnsureKey("sub/k"); err != nil {
			t.Fatalf("EnsureKey sub race: %v", err)
		}
	})

	t.Run("subdir symlink", func(t *testing.T) {
		dir := filepath.Join(root, "keys-subdir-sym")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(t.TempDir(), filepath.Join(dir, "sub")); err != nil {
			t.Fatal(err)
		}
		if _, err := New(dir).EnsureKey("sub/k"); err == nil || !strings.Contains(err.Error(), "must not be a symlink") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("subdir file", func(t *testing.T) {
		dir := filepath.Join(root, "keys-subdir-file")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "sub"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := New(dir).EnsureKey("sub/k"); err == nil || !strings.Contains(err.Error(), "is not a directory") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("subdir stat error", func(t *testing.T) {
		dir := filepath.Join(root, "keys-subdir-stat")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		old := lstatFn
		t.Cleanup(func() { lstatFn = old })
		calls := 0
		lstatFn = func(path string) (os.FileInfo, error) {
			if path == dir {
				return os.Lstat(path)
			}
			calls++
			return nil, os.ErrPermission
		}
		if _, err := New(dir).EnsureKey("sub/k"); err == nil || !strings.Contains(err.Error(), "stat key directory") {
			t.Fatalf("error = %v (%d)", err, calls)
		}
	})

	t.Run("subdir mkdir error", func(t *testing.T) {
		dir := filepath.Join(root, "keys-subdir-mkdir")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		old := mkdirFn
		t.Cleanup(func() { mkdirFn = old })
		mkdirFn = func(string, os.FileMode) error { return os.ErrPermission }
		if _, err := New(dir).EnsureKey("sub/k"); err == nil || !strings.Contains(err.Error(), "create key directory") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("existing key symlink", func(t *testing.T) {
		dir := filepath.Join(root, "keys-key-sym")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(root, "target-key")
		if err := os.WriteFile(target, make([]byte, KeySize), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, "k")); err != nil {
			t.Fatal(err)
		}
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "must not be a symlink") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("existing key directory", func(t *testing.T) {
		dir := filepath.Join(root, "keys-key-dir")
		if err := os.MkdirAll(filepath.Join(dir, "k"), 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("existing key wrong mode", func(t *testing.T) {
		dir := filepath.Join(root, "keys-key-mode")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "k"), make([]byte, KeySize), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(dir, "k"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "permissions") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("existing key read error", func(t *testing.T) {
		dir := filepath.Join(root, "keys-read-error")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "k"), make([]byte, KeySize), 0o600); err != nil {
			t.Fatal(err)
		}
		old := readFileFn
		t.Cleanup(func() { readFileFn = old })
		readFileFn = func(string) ([]byte, error) { return nil, os.ErrPermission }
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "read key") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("existing key bad length and zero", func(t *testing.T) {
		for _, body := range [][]byte{{1, 2, 3}, make([]byte, KeySize)} {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "k"), body, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(filepath.Join(dir, "k"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "invalid") {
				t.Fatalf("body %v error = %v", body, err)
			}
		}
	})

	t.Run("stat key error", func(t *testing.T) {
		dir := filepath.Join(root, "keys-stat-error2")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		old := lstatFn
		t.Cleanup(func() { lstatFn = old })
		calls := 0
		lstatFn = func(path string) (os.FileInfo, error) {
			calls++
			if path == dir {
				return os.Lstat(path)
			}
			return nil, os.ErrPermission
		}
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "stat key") {
			t.Fatalf("error = %v (%d)", err, calls)
		}
	})

	t.Run("rand error", func(t *testing.T) {
		dir := filepath.Join(root, "keys-rand-error")
		s := NewWithOptions(Options{Dir: dir, Rand: errReader{}})
		if _, err := s.EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "generate key") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("rand zero key", func(t *testing.T) {
		dir := filepath.Join(root, "keys-rand-zero")
		s := NewWithOptions(Options{Dir: dir, Rand: bytes.NewReader(make([]byte, KeySize))})
		if _, err := s.EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "all-zero") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("create temp error", func(t *testing.T) {
		dir := filepath.Join(root, "keys-temp-error")
		if err := os.MkdirAll(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "create temp key") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("write error", func(t *testing.T) {
		dir := filepath.Join(root, "keys-write-error")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		old := createTempFn
		t.Cleanup(func() { createTempFn = old })
		createTempFn = func(dir, pattern string) (*os.File, error) {
			path := filepath.Join(dir, "temp-ro")
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				return nil, err
			}
			return os.Open(path)
		}
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "write key") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("close error", func(t *testing.T) {
		dir := filepath.Join(root, "keys-close-error")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		old := closeFn
		t.Cleanup(func() { closeFn = old })
		closeFn = func(f *os.File) error { _ = f.Close(); return errors.New("close failed") }
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "close key") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("link error leaves no temp", func(t *testing.T) {
		dir := filepath.Join(root, "keys-link-error")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		old := linkFn
		t.Cleanup(func() { linkFn = old })
		linkFn = func(string, string) error { return errors.New("link failed") }
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "link key") {
			t.Fatalf("error = %v", err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Errorf("link error left entries: %v", entries)
		}
	})

	t.Run("link race returns existing key", func(t *testing.T) {
		dir := filepath.Join(root, "keys-link-race")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		existing := bytes.Repeat([]byte{7}, KeySize)
		old := linkFn
		t.Cleanup(func() { linkFn = old })
		linkFn = func(tempName, path string) error {
			if err := os.WriteFile(path, existing, 0o600); err != nil {
				return err
			}
			return os.Link(tempName, path)
		}
		key, err := New(dir).EnsureKey("k")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(key, existing) {
			t.Fatalf("key = %x, want existing key", key)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "k" {
			t.Errorf("unexpected entries after race: %v", entries)
		}
	})

	t.Run("link race invalid existing key", func(t *testing.T) {
		dir := filepath.Join(root, "keys-link-race-bad")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		old := linkFn
		t.Cleanup(func() { linkFn = old })
		linkFn = func(tempName, path string) error {
			if err := os.WriteFile(path, []byte{1, 2, 3}, 0o600); err != nil {
				return err
			}
			return os.Link(tempName, path)
		}
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "invalid key length") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("link race stat error", func(t *testing.T) {
		dir := filepath.Join(root, "keys-link-race-stat")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		keyPath := filepath.Join(dir, "k")
		oldLink := linkFn
		oldLstat := lstatFn
		t.Cleanup(func() { linkFn = oldLink; lstatFn = oldLstat })
		linked := false
		linkFn = func(string, string) error {
			linked = true
			return os.ErrExist
		}
		lstatFn = func(path string) (os.FileInfo, error) {
			if path == keyPath {
				if !linked {
					return nil, os.ErrNotExist
				}
				return nil, os.ErrPermission
			}
			return os.Lstat(path)
		}
		if _, err := New(dir).EnsureKey("k"); err == nil || !strings.Contains(err.Error(), "stat key") {
			t.Fatalf("error = %v", err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Errorf("race failure left entries: %v", entries)
		}
	})

	t.Run("empty dir inside ensure root", func(t *testing.T) {
		old := lstatFn
		t.Cleanup(func() { lstatFn = old })
		lstatFn = func(path string) (os.FileInfo, error) { return os.Lstat(path) }
		s := NewWithOptions(Options{Dir: "", PathStrategy: func(string, string) (string, error) {
			return filepath.Join(root, "x"), nil
		}})
		if _, err := s.EnsureKey("k"); err == nil {
			t.Fatal("empty dir expected error")
		}
	})
}

func TestInternalPathErrors(t *testing.T) {
	if err := validateContainedPath("relative-dir", filepath.Join("/", "abs", "key")); err == nil || !strings.Contains(err.Error(), "resolve key path") {
		t.Fatalf("validateContainedPath rel error = %v", err)
	}
	if err := ensureRootDir(""); err == nil {
		t.Fatal("ensureRootDir empty expected error")
	}
	if err := ensureSubdirNoSymlink("relative-dir", filepath.Join("/", "abs")); err == nil || !strings.Contains(err.Error(), "resolve key directory") {
		t.Fatalf("ensureSubdirNoSymlink rel error = %v", err)
	}
	if err := ensureSubdirNoSymlink("/a/b", "/a"); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("ensureSubdirNoSymlink escape error = %v", err)
	}
}

func TestEnsureKeyRemovesTempOnRemoveError(t *testing.T) {
	// remove failure is intentionally ignored; this exercises the cleanup call.
	dir := filepath.Join(t.TempDir(), "keys")
	old := linkFn
	oldRemove := removeFn
	t.Cleanup(func() { linkFn = old; removeFn = oldRemove })
	linkFn = func(string, string) error { return errors.New("link failed") }
	removeFn = func(string) error { return errors.New("remove failed") }
	if _, err := New(dir).EnsureKey("k"); err == nil {
		t.Fatal("expected link error")
	}
}

var _ io.Reader = errReader{}

func TestNewWithRelativeDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "keys")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(wd, dir)
	if err != nil {
		t.Fatal(err)
	}
	s := New(rel)
	if !filepath.IsAbs(s.Dir()) {
		t.Fatalf("Dir() = %q, want absolute", s.Dir())
	}
	if _, err := s.EnsureKey("k"); err != nil {
		t.Fatalf("EnsureKey with relative dir: %v", err)
	}
}

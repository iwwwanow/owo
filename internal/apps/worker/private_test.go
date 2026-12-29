package worker

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/keystore"
	"github.com/iwwwanow/owo/internal/packages/secretbox"
)

type privateFixture struct {
	root    string
	uploads string
	private string
	keys    string
}

func newPrivateFixture(t *testing.T) privateFixture {
	t.Helper()
	root := t.TempDir()
	fx := privateFixture{
		root:    root,
		uploads: filepath.Join(root, "uploads"),
		private: filepath.Join(root, "private"),
		keys:    filepath.Join(root, "keys"),
	}
	for _, dir := range []string{fx.uploads, fx.private} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return fx
}

func (fx privateFixture) worker() *PrivateWorker {
	return NewPrivateWorker(PrivateOptions{
		UploadsDir: fx.uploads,
		PrivateDir: fx.private,
		KeysDir:    fx.keys,
		Logger:     discardLogger(),
	})
}

func writePrivateTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertPrivateDir(t *testing.T, path string, perm os.FileMode) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat %s: %v", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		t.Fatalf("%s is not a real directory: %v", path, info.Mode())
	}
	if info.Mode().Perm() != perm {
		t.Fatalf("%s permissions = %o, want %o", path, info.Mode().Perm(), perm)
	}
}

func assertPrivateFileExists(t *testing.T, path string) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat %s: %v", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		t.Fatalf("%s is not a regular file: %v", path, info.Mode())
	}
}

func assertPrivateMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected %s to be absent, got err=%v", path, err)
	}
}

func openPrivateEnv(t *testing.T, keysDir, rel string, sealed []byte) string {
	t.Helper()
	key, err := keystore.New(keysDir).EnsureKey(PrivateSecretsKeyID)
	if err != nil {
		t.Fatalf("load key: %v", err)
	}
	data, err := secretbox.Open(key, sealed, PrivateEnvAAD(rel))
	if err != nil {
		t.Fatalf("open %s: %v", rel, err)
	}
	return string(data)
}

func preparePrivateEnv(t *testing.T) (privateFixture, string, string) {
	t.Helper()
	fx := newPrivateFixture(t)
	envPath := filepath.Join(fx.uploads, "scope", ".env")
	writePrivateTestFile(t, envPath, "SECRET=topsecret123")
	target := filepath.Join(fx.private, "scope", PrivateEnvEncryptedName)
	return fx, envPath, target
}

func TestNewPrivateWorkerDefaults(t *testing.T) {
	w := NewPrivateWorker(PrivateOptions{})
	if w.logger == nil {
		t.Fatal("NewPrivateWorker with nil logger should use default logger")
	}
	if w.scanInterval != 30*time.Second {
		t.Fatalf("default scan interval = %v, want 30s", w.scanInterval)
	}
	if w.mirrored == nil {
		t.Fatal("mirrored map not initialized")
	}
	logger := discardLogger()
	w = NewPrivateWorker(PrivateOptions{
		UploadsDir:   "uploads",
		PrivateDir:   "private",
		KeysDir:      "keys",
		ScanInterval: time.Minute,
		Logger:       logger,
	})
	if w.uploadsDir != "uploads" || w.privateDir != "private" || w.keysDir != "keys" ||
		w.scanInterval != time.Minute || w.logger != logger {
		t.Fatalf("custom options not preserved: %+v", w)
	}
}

func TestPrivateEnvAAD(t *testing.T) {
	if got := string(PrivateEnvAAD("scope/.env")); got != "scope/.env" {
		t.Fatalf("AAD = %q, want %q", got, "scope/.env")
	}
	if got := string(PrivateEnvAAD(".env")); got != ".env" {
		t.Fatalf("root AAD = %q, want %q", got, ".env")
	}
}

func TestPrivateWorkerRun(t *testing.T) {
	t.Run("canceled context returns", func(t *testing.T) {
		fx := newPrivateFixture(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		done := make(chan struct{})
		go func() {
			defer close(done)
			fx.worker().Run(ctx)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("Run did not stop after cancel")
		}
	})

	t.Run("scans on ticker until canceled", func(t *testing.T) {
		fx := newPrivateFixture(t)
		scans := make(chan struct{}, 8)
		oldWalk := privateWalkDirFn
		t.Cleanup(func() { privateWalkDirFn = oldWalk })
		privateWalkDirFn = func(root string, fn fs.WalkDirFunc) error {
			select {
			case scans <- struct{}{}:
			default:
			}
			return oldWalk(root, fn)
		}
		w := NewPrivateWorker(PrivateOptions{
			UploadsDir:   fx.uploads,
			PrivateDir:   fx.private,
			KeysDir:      fx.keys,
			ScanInterval: 5 * time.Millisecond,
			Logger:       discardLogger(),
		})
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			w.Run(ctx)
		}()
		for i := 0; i < 2; i++ {
			select {
			case <-scans:
			case <-time.After(2 * time.Second):
				t.Fatal("scan tick not observed")
			}
		}
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("Run did not stop after cancel")
		}
	})
}

func TestPrivateWorkerRunCycleGuards(t *testing.T) {
	t.Run("incomplete config", func(t *testing.T) {
		for _, opts := range []PrivateOptions{
			{PrivateDir: "p", KeysDir: "k"},
			{UploadsDir: "u", KeysDir: "k"},
			{UploadsDir: "u", PrivateDir: "p"},
		} {
			NewPrivateWorker(PrivateOptions{
				UploadsDir: opts.UploadsDir,
				PrivateDir: opts.PrivateDir,
				KeysDir:    opts.KeysDir,
				Logger:     discardLogger(),
			}).RunCycle(context.Background())
		}
	})

	t.Run("canceled context", func(t *testing.T) {
		fx := newPrivateFixture(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		fx.worker().RunCycle(ctx)
	})
}

func TestPrivateWorkerRunCycleUploadsErrors(t *testing.T) {
	t.Run("uploads missing", func(t *testing.T) {
		fx := newPrivateFixture(t)
		w := NewPrivateWorker(PrivateOptions{
			UploadsDir: filepath.Join(fx.root, "missing"),
			PrivateDir: fx.private,
			KeysDir:    fx.keys,
			Logger:     discardLogger(),
		})
		w.RunCycle(context.Background())
	})

	t.Run("uploads stat error", func(t *testing.T) {
		fx := newPrivateFixture(t)
		old := privateLstatFn
		t.Cleanup(func() { privateLstatFn = old })
		privateLstatFn = func(name string) (os.FileInfo, error) {
			if name == fx.uploads {
				return nil, errors.New("stat failed")
			}
			return old(name)
		}
		fx.worker().RunCycle(context.Background())
	})

	t.Run("uploads is file", func(t *testing.T) {
		fx := newPrivateFixture(t)
		if err := os.Remove(fx.uploads); err != nil {
			t.Fatal(err)
		}
		writePrivateTestFile(t, fx.uploads, "not a dir")
		fx.worker().RunCycle(context.Background())
	})

	t.Run("uploads is symlink", func(t *testing.T) {
		fx := newPrivateFixture(t)
		if err := os.Remove(fx.uploads); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(fx.root, "real-uploads")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, fx.uploads); err != nil {
			t.Fatal(err)
		}
		fx.worker().RunCycle(context.Background())
	})
}

func TestPrivateWorkerRunCyclePrivateRoot(t *testing.T) {
	t.Run("creates missing directory", func(t *testing.T) {
		fx := newPrivateFixture(t)
		if err := os.Remove(fx.private); err != nil {
			t.Fatal(err)
		}
		writePrivateTestFile(t, filepath.Join(fx.uploads, "scope", "file.txt"), "x")
		fx.worker().RunCycle(context.Background())
		assertPrivateDir(t, fx.private, 0o755)
		assertPrivateDir(t, filepath.Join(fx.private, "scope"), 0o755)
	})

	t.Run("symlink rejected", func(t *testing.T) {
		fx := newPrivateFixture(t)
		if err := os.Remove(fx.private); err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(fx.root, "real-private")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, fx.private); err != nil {
			t.Fatal(err)
		}
		fx.worker().RunCycle(context.Background())
	})

	t.Run("file rejected", func(t *testing.T) {
		fx := newPrivateFixture(t)
		if err := os.Remove(fx.private); err != nil {
			t.Fatal(err)
		}
		writePrivateTestFile(t, fx.private, "not a dir")
		fx.worker().RunCycle(context.Background())
	})

	t.Run("stat error", func(t *testing.T) {
		fx := newPrivateFixture(t)
		old := privateLstatFn
		t.Cleanup(func() { privateLstatFn = old })
		privateLstatFn = func(name string) (os.FileInfo, error) {
			if name == fx.private {
				return nil, errors.New("stat failed")
			}
			return old(name)
		}
		fx.worker().RunCycle(context.Background())
	})

	t.Run("mkdir error", func(t *testing.T) {
		fx := newPrivateFixture(t)
		if err := os.Remove(fx.private); err != nil {
			t.Fatal(err)
		}
		old := privateMkdirAllFn
		t.Cleanup(func() { privateMkdirAllFn = old })
		privateMkdirAllFn = func(string, os.FileMode) error {
			return errors.New("mkdir failed")
		}
		fx.worker().RunCycle(context.Background())
	})
}

func TestPrivateWorkerMirrorsDirectoriesAndEncryptsEnv(t *testing.T) {
	fx := newPrivateFixture(t)
	writePrivateTestFile(t, filepath.Join(fx.uploads, "scope", "sub", "note.txt"), "upload")
	writePrivateTestFile(t, filepath.Join(fx.uploads, "scope", "sub", ".env"), "S=1")
	writePrivateTestFile(t, filepath.Join(fx.uploads, "scope", ".env"), "A=2")
	writePrivateTestFile(t, filepath.Join(fx.uploads, "scope", "other.txt"), "plain")
	writePrivateTestFile(t, filepath.Join(fx.uploads, ".env"), "ROOT=3")
	writePrivateTestFile(t, filepath.Join(fx.uploads, ".owo.tmp", ".env"), "TMP=4")
	writePrivateTestFile(t, filepath.Join(fx.uploads, ".owo.tmp", "nested", "x"), "x")
	writePrivateTestFile(t, filepath.Join(fx.uploads, ".git", ".env"), "GIT=5")
	if err := os.MkdirAll(filepath.Join(fx.uploads, "link"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(fx.uploads, "scope", "other.txt"), filepath.Join(fx.uploads, "link", ".env")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(fx.uploads, "scope"), filepath.Join(fx.uploads, "linkdir")); err != nil {
		t.Fatal(err)
	}

	w := fx.worker()
	w.RunCycle(context.Background())

	assertPrivateDir(t, filepath.Join(fx.private, "scope"), 0o755)
	assertPrivateDir(t, filepath.Join(fx.private, "scope", "sub"), 0o755)
	assertPrivateDir(t, filepath.Join(fx.private, "link"), 0o755)
	assertPrivateMissing(t, filepath.Join(fx.private, "scope", "sub", "note.txt"))
	assertPrivateMissing(t, filepath.Join(fx.private, "scope", "other.txt"))
	assertPrivateMissing(t, filepath.Join(fx.private, ".owo.tmp"))
	assertPrivateMissing(t, filepath.Join(fx.private, ".git"))
	assertPrivateMissing(t, filepath.Join(fx.private, "linkdir"))
	assertPrivateMissing(t, filepath.Join(fx.private, "link", PrivateEnvEncryptedName))

	for _, rel := range []string{".env", "scope/.env", "scope/sub/.env"} {
		assertPrivateMissing(t, filepath.Join(fx.uploads, filepath.FromSlash(rel)))
	}
	for _, tc := range []struct {
		rel  string
		want string
	}{
		{".env", "ROOT=3"},
		{"scope/.env", "A=2"},
		{"scope/sub/.env", "S=1"},
	} {
		target := filepath.Join(fx.private, filepath.FromSlash(filepath.Dir(tc.rel)), PrivateEnvEncryptedName)
		if tc.rel == ".env" {
			target = filepath.Join(fx.private, PrivateEnvEncryptedName)
		}
		assertPrivateFileExists(t, target)
		info, err := os.Lstat(target)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("%s permissions = %o, want 600", target, info.Mode().Perm())
		}
		sealed, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if got := openPrivateEnv(t, fx.keys, tc.rel, sealed); got != tc.want {
			t.Fatalf("%s decrypt = %q, want %q", tc.rel, got, tc.want)
		}
	}
	if _, err := os.Lstat(filepath.Join(fx.uploads, "link", ".env")); err != nil {
		t.Fatalf("symlink .env should remain in uploads: %v", err)
	}
	assertPrivateFileExists(t, filepath.Join(fx.uploads, ".owo.tmp", ".env"))
	assertPrivateFileExists(t, filepath.Join(fx.uploads, ".git", ".env"))
	if _, err := os.Lstat(filepath.Join(fx.keys, "secrets")); err != nil {
		t.Fatalf("secrets key missing: %v", err)
	}

	w.RunCycle(context.Background())
	assertPrivateDir(t, filepath.Join(fx.private, "scope"), 0o755)
}

func TestPrivateWorkerEncryptIdempotentAndReplace(t *testing.T) {
	fx := newPrivateFixture(t)
	w := fx.worker()
	w.RunCycle(context.Background())
	envPath := filepath.Join(fx.uploads, "scope", ".env")
	target := filepath.Join(fx.private, "scope", PrivateEnvEncryptedName)

	writePrivateTestFile(t, envPath, "A=1")
	w.RunCycle(context.Background())
	first, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	assertPrivateMissing(t, envPath)
	if got := openPrivateEnv(t, fx.keys, "scope/.env", first); got != "A=1" {
		t.Fatalf("first decrypt = %q", got)
	}

	w.RunCycle(context.Background())
	again, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again, first) {
		t.Fatal("encrypted file changed when plaintext absent")
	}

	writePrivateTestFile(t, envPath, "A=2")
	w.RunCycle(context.Background())
	second, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	assertPrivateMissing(t, envPath)
	if got := openPrivateEnv(t, fx.keys, "scope/.env", second); got != "A=2" {
		t.Fatalf("replacement decrypt = %q, want A=2", got)
	}
}

func TestPrivateWorkerMirrorTargetFailures(t *testing.T) {
	t.Run("symlink target skipped", func(t *testing.T) {
		fx := newPrivateFixture(t)
		outside := filepath.Join(fx.root, "outside")
		if err := os.Mkdir(outside, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(fx.private, "scope")); err != nil {
			t.Fatal(err)
		}
		writePrivateTestFile(t, filepath.Join(fx.uploads, "scope", "sub", "x"), "x")
		writePrivateTestFile(t, filepath.Join(fx.uploads, "scope", ".env"), "A=1")
		fx.worker().RunCycle(context.Background())
		assertPrivateFileExists(t, filepath.Join(fx.uploads, "scope", ".env"))
		assertPrivateMissing(t, filepath.Join(fx.private, "scope", "sub"))
		entries, err := os.ReadDir(outside)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("outside dir modified: %v", entries)
		}
	})

	t.Run("file target skipped", func(t *testing.T) {
		fx := newPrivateFixture(t)
		writePrivateTestFile(t, filepath.Join(fx.private, "scope"), "notdir")
		writePrivateTestFile(t, filepath.Join(fx.uploads, "scope", ".env"), "A=1")
		fx.worker().RunCycle(context.Background())
		assertPrivateFileExists(t, filepath.Join(fx.uploads, "scope", ".env"))
	})

	t.Run("mirror stat error", func(t *testing.T) {
		fx := newPrivateFixture(t)
		writePrivateTestFile(t, filepath.Join(fx.uploads, "scope", "x"), "x")
		old := privateLstatFn
		t.Cleanup(func() { privateLstatFn = old })
		privateLstatFn = func(name string) (os.FileInfo, error) {
			if name == filepath.Join(fx.private, "scope") {
				return nil, errors.New("stat failed")
			}
			return old(name)
		}
		fx.worker().RunCycle(context.Background())
	})

	t.Run("mirror mkdir error", func(t *testing.T) {
		fx := newPrivateFixture(t)
		writePrivateTestFile(t, filepath.Join(fx.uploads, "scope", "x"), "x")
		old := privateMkdirFn
		t.Cleanup(func() { privateMkdirFn = old })
		privateMkdirFn = func(path string, perm os.FileMode) error {
			if path == filepath.Join(fx.private, "scope") {
				return errors.New("mkdir failed")
			}
			return old(path, perm)
		}
		fx.worker().RunCycle(context.Background())
	})
}

func TestPrivateWorkerPruneMirrored(t *testing.T) {
	fx := newPrivateFixture(t)
	w := fx.worker()
	rels := []string{"a/b", "a/c", "keep", "retry", "gone", "iofail"}
	for _, rel := range rels {
		if err := os.MkdirAll(filepath.Join(fx.uploads, filepath.FromSlash(rel)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	w.RunCycle(context.Background())
	for _, rel := range rels {
		assertPrivateDir(t, filepath.Join(fx.private, filepath.FromSlash(rel)), 0o755)
	}
	writePrivateTestFile(t, filepath.Join(fx.private, "keep", "attachment"), "keep")
	if err := os.Remove(filepath.Join(fx.private, "gone")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"a", "keep", "retry", "gone", "iofail"} {
		if err := os.RemoveAll(filepath.Join(fx.uploads, filepath.FromSlash(rel))); err != nil {
			t.Fatal(err)
		}
	}

	oldRemove := privateRemoveFn
	t.Cleanup(func() { privateRemoveFn = oldRemove })
	privateRemoveFn = func(name string) error {
		switch name {
		case filepath.Join(fx.private, "retry"):
			return syscall.EEXIST
		case filepath.Join(fx.private, "iofail"):
			return syscall.EIO
		}
		return oldRemove(name)
	}
	w.RunCycle(context.Background())

	assertPrivateMissing(t, filepath.Join(fx.private, "a"))
	assertPrivateMissing(t, filepath.Join(fx.private, "a", "b"))
	assertPrivateMissing(t, filepath.Join(fx.private, "a", "c"))
	assertPrivateMissing(t, filepath.Join(fx.private, "gone"))
	assertPrivateDir(t, filepath.Join(fx.private, "keep"), 0o755)
	assertPrivateFileExists(t, filepath.Join(fx.private, "keep", "attachment"))
	assertPrivateDir(t, filepath.Join(fx.private, "retry"), 0o755)
	assertPrivateDir(t, filepath.Join(fx.private, "iofail"), 0o755)
	for _, rel := range []string{"keep", "retry", "iofail"} {
		if _, ok := w.mirrored[rel]; !ok {
			t.Fatalf("mirrored entry %q dropped after failed remove", rel)
		}
	}
	for _, rel := range []string{"a", "a/b", "a/c", "gone"} {
		if _, ok := w.mirrored[rel]; ok {
			t.Fatalf("mirrored entry %q kept after prune", rel)
		}
	}

	if err := os.Remove(filepath.Join(fx.private, "keep", "attachment")); err != nil {
		t.Fatal(err)
	}
	w.RunCycle(context.Background())
	assertPrivateMissing(t, filepath.Join(fx.private, "keep"))
}

func TestPrivateWorkerEncryptErrors(t *testing.T) {
	t.Run("read error", func(t *testing.T) {
		fx, envPath, target := preparePrivateEnv(t)
		old := privateReadFileFn
		t.Cleanup(func() { privateReadFileFn = old })
		privateReadFileFn = func(string) ([]byte, error) { return nil, errors.New("read failed") }
		fx.worker().RunCycle(context.Background())
		assertPrivateFileExists(t, envPath)
		assertPrivateMissing(t, target)
	})

	t.Run("ensure key error", func(t *testing.T) {
		fx, envPath, target := preparePrivateEnv(t)
		old := privateEnsureKeyFn
		t.Cleanup(func() { privateEnsureKeyFn = old })
		privateEnsureKeyFn = func(string) ([]byte, error) { return nil, errors.New("key failed") }
		fx.worker().RunCycle(context.Background())
		assertPrivateFileExists(t, envPath)
		assertPrivateMissing(t, target)
	})

	t.Run("seal error", func(t *testing.T) {
		fx, envPath, target := preparePrivateEnv(t)
		old := privateSealFn
		t.Cleanup(func() { privateSealFn = old })
		privateSealFn = func([]byte, []byte, []byte) ([]byte, error) {
			return nil, errors.New("seal failed")
		}
		var logs bytes.Buffer
		w := NewPrivateWorker(PrivateOptions{
			UploadsDir: fx.uploads,
			PrivateDir: fx.private,
			KeysDir:    fx.keys,
			Logger:     slog.New(slog.NewTextHandler(&logs, nil)),
		})
		w.RunCycle(context.Background())
		assertPrivateFileExists(t, envPath)
		assertPrivateMissing(t, target)
		if strings.Contains(logs.String(), "topsecret123") {
			t.Fatalf("logs leaked secret content: %s", logs.String())
		}
	})

	t.Run("create temp error", func(t *testing.T) {
		fx, envPath, target := preparePrivateEnv(t)
		old := privateCreateTempFn
		t.Cleanup(func() { privateCreateTempFn = old })
		privateCreateTempFn = func(string, string) (*os.File, error) {
			return nil, errors.New("temp failed")
		}
		fx.worker().RunCycle(context.Background())
		assertPrivateFileExists(t, envPath)
		assertPrivateMissing(t, target)
	})

	t.Run("write error", func(t *testing.T) {
		fx, envPath, target := preparePrivateEnv(t)
		old := privateWriteFn
		t.Cleanup(func() { privateWriteFn = old })
		privateWriteFn = func(*os.File, []byte) (int, error) { return 0, errors.New("write failed") }
		fx.worker().RunCycle(context.Background())
		assertPrivateFileExists(t, envPath)
		assertPrivateMissing(t, target)
		entries, err := os.ReadDir(filepath.Dir(target))
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("temp files remain: %v", entries)
		}
	})

	t.Run("chmod error", func(t *testing.T) {
		fx, envPath, target := preparePrivateEnv(t)
		old := privateChmodFn
		t.Cleanup(func() { privateChmodFn = old })
		privateChmodFn = func(*os.File, os.FileMode) error { return errors.New("chmod failed") }
		fx.worker().RunCycle(context.Background())
		assertPrivateFileExists(t, envPath)
		assertPrivateMissing(t, target)
		entries, err := os.ReadDir(filepath.Dir(target))
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("temp files remain: %v", entries)
		}
	})

	t.Run("close error", func(t *testing.T) {
		fx, envPath, target := preparePrivateEnv(t)
		old := privateCloseFn
		t.Cleanup(func() { privateCloseFn = old })
		privateCloseFn = func(f *os.File) error {
			_ = f.Close()
			return errors.New("close failed")
		}
		fx.worker().RunCycle(context.Background())
		assertPrivateFileExists(t, envPath)
		assertPrivateMissing(t, target)
	})

	t.Run("rename error keeps old target", func(t *testing.T) {
		fx, envPath, target := preparePrivateEnv(t)
		writePrivateTestFile(t, target, "old-target")
		old := privateRenameFn
		t.Cleanup(func() { privateRenameFn = old })
		privateRenameFn = func(string, string) error { return errors.New("rename failed") }
		fx.worker().RunCycle(context.Background())
		assertPrivateFileExists(t, envPath)
		if got := string(mustReadPrivateTestFile(t, target)); got != "old-target" {
			t.Fatalf("target = %q, want old-target", got)
		}
		entries, err := os.ReadDir(filepath.Dir(target))
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 {
			t.Fatalf("unexpected files after failed rename: %v", entries)
		}
	})

	t.Run("remove plaintext error keeps encrypted", func(t *testing.T) {
		fx, envPath, target := preparePrivateEnv(t)
		old := privateRemoveFn
		t.Cleanup(func() { privateRemoveFn = old })
		privateRemoveFn = func(name string) error {
			if name == envPath {
				return errors.New("remove failed")
			}
			return old(name)
		}
		fx.worker().RunCycle(context.Background())
		assertPrivateFileExists(t, envPath)
		sealed, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if got := openPrivateEnv(t, fx.keys, "scope/.env", sealed); got != "SECRET=topsecret123" {
			t.Fatalf("decrypt = %q", got)
		}
	})
}

func mustReadPrivateTestFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestPrivateWorkerWalkErrors(t *testing.T) {
	t.Run("callback error skips prune", func(t *testing.T) {
		fx := newPrivateFixture(t)
		if err := os.MkdirAll(filepath.Join(fx.uploads, "old"), 0o755); err != nil {
			t.Fatal(err)
		}
		w := fx.worker()
		w.RunCycle(context.Background())
		assertPrivateDir(t, filepath.Join(fx.private, "old"), 0o755)
		if err := os.RemoveAll(filepath.Join(fx.uploads, "old")); err != nil {
			t.Fatal(err)
		}
		old := privateWalkDirFn
		t.Cleanup(func() { privateWalkDirFn = old })
		privateWalkDirFn = func(root string, fn fs.WalkDirFunc) error {
			if err := fn(filepath.Join(root, "broken"), nil, errors.New("entry failed")); err != nil {
				return err
			}
			return nil
		}
		w.RunCycle(context.Background())
		assertPrivateDir(t, filepath.Join(fx.private, "old"), 0o755)
	})

	t.Run("walk error", func(t *testing.T) {
		fx := newPrivateFixture(t)
		old := privateWalkDirFn
		t.Cleanup(func() { privateWalkDirFn = old })
		privateWalkDirFn = func(string, fs.WalkDirFunc) error { return errors.New("walk failed") }
		fx.worker().RunCycle(context.Background())
	})

	t.Run("relative path error", func(t *testing.T) {
		fx := newPrivateFixture(t)
		old := privateWalkDirFn
		t.Cleanup(func() { privateWalkDirFn = old })
		privateWalkDirFn = func(root string, fn fs.WalkDirFunc) error {
			return fn("relative-not-under-root", nil, nil)
		}
		fx.worker().RunCycle(context.Background())
	})
}

func TestPrivateWorkerEnvStabilityChecks(t *testing.T) {
	t.Run("changed during read keeps plaintext", func(t *testing.T) {
		fx, envPath, target := preparePrivateEnv(t)
		oldRead := privateReadFileFn
		t.Cleanup(func() { privateReadFileFn = oldRead })
		privateReadFileFn = func(name string) ([]byte, error) {
			data, err := oldRead(name)
			if err != nil {
				return nil, err
			}
			if name == envPath {
				if err := os.WriteFile(name, []byte("SECRET=topsecret123-partial"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			return data, nil
		}
		fx.worker().RunCycle(context.Background())
		assertPrivateFileExists(t, envPath)
		assertPrivateMissing(t, target)
	})
	t.Run("stat errors keep plaintext", func(t *testing.T) {
		for _, failOn := range []int{1, 2} {
			fx, envPath, target := preparePrivateEnv(t)
			calls := 0
			oldStat := privateStatFn
			t.Cleanup(func() { privateStatFn = oldStat })
			privateStatFn = func(name string) (os.FileInfo, error) {
				if name == envPath {
					calls++
					if calls == failOn {
						return nil, errors.New("stat failed")
					}
				}
				return oldStat(name)
			}
			fx.worker().RunCycle(context.Background())
			privateStatFn = oldStat
			assertPrivateFileExists(t, envPath)
			assertPrivateMissing(t, target)
		}
	})
}

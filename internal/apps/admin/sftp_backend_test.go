package admin

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh/knownhosts"
)

func validSFTPValidationFiles(t *testing.T) (string, string) {
	t.Helper()
	privateKey, signer := generateTestKey(t)
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "key")
	knownPath := filepath.Join(dir, "known_hosts")
	writePrivateKeyFile(t, keyPath, privateKey)
	line := knownhosts.Line([]string{knownhosts.Normalize("127.0.0.1:2222")}, signer.PublicKey())
	if err := os.WriteFile(knownPath, []byte(line+"\n"), 0o600); err != nil {
		t.Fatalf("write known hosts: %v", err)
	}
	return keyPath, knownPath
}

func TestNewSFTPBackendValidation(t *testing.T) {
	keyPath, knownPath := validSFTPValidationFiles(t)
	base := SFTPOptions{
		Addr: "127.0.0.1:2222", User: "root", KeyPath: keyPath, KnownHostsPath: knownPath,
		Root: "/var/www/owo/uploads",
	}

	cases := []struct {
		name   string
		mutate func(*SFTPOptions)
		want   string
	}{
		{"empty addr", func(o *SFTPOptions) { o.Addr = "" }, "SFTP_ADDR"},
		{"bad addr format", func(o *SFTPOptions) { o.Addr = "bad" }, "SFTP_ADDR"},
		{"empty host", func(o *SFTPOptions) { o.Addr = ":2222" }, "SFTP_ADDR"},
		{"bad port", func(o *SFTPOptions) { o.Addr = "host:abc" }, "SFTP_ADDR"},
		{"port zero", func(o *SFTPOptions) { o.Addr = "host:0" }, "SFTP_ADDR"},
		{"port high", func(o *SFTPOptions) { o.Addr = "host:70000" }, "SFTP_ADDR"},
		{"empty user", func(o *SFTPOptions) { o.User = "" }, "SFTP_USER"},
		{"empty key", func(o *SFTPOptions) { o.KeyPath = "" }, "SFTP_KEY_PATH"},
		{"empty known hosts", func(o *SFTPOptions) { o.KnownHostsPath = "" }, "SFTP_KNOWN_HOSTS"},
		{"empty root", func(o *SFTPOptions) { o.Root = "" }, "SFTP_ROOT"},
		{"relative root", func(o *SFTPOptions) { o.Root = "uploads" }, "SFTP_ROOT"},
		{"root backslash", func(o *SFTPOptions) { o.Root = `/a\b` }, "SFTP_ROOT"},
		{"root nul", func(o *SFTPOptions) { o.Root = "/a\x00b" }, "SFTP_ROOT"},
		{"root slash", func(o *SFTPOptions) { o.Root = "/" }, "SFTP_ROOT"},
		{"missing key file", func(o *SFTPOptions) { o.KeyPath = filepath.Join(t.TempDir(), "missing") }, "SFTP_KEY_PATH"},
		{"garbage key", func(o *SFTPOptions) {
			p := filepath.Join(t.TempDir(), "bad")
			_ = os.WriteFile(p, []byte("not a key"), 0o600)
			o.KeyPath = p
		}, "SFTP_KEY_PATH"},
		{"missing known hosts file", func(o *SFTPOptions) { o.KnownHostsPath = filepath.Join(t.TempDir(), "missing") }, "SFTP_KNOWN_HOSTS"},
		{"empty known hosts file", func(o *SFTPOptions) {
			p := filepath.Join(t.TempDir(), "empty")
			_ = os.WriteFile(p, []byte("  \n"), 0o600)
			o.KnownHostsPath = p
		}, "SFTP_KNOWN_HOSTS"},
		{"malformed known hosts", func(o *SFTPOptions) {
			p := filepath.Join(t.TempDir(), "bad")
			_ = os.WriteFile(p, []byte("not a known_hosts line\n"), 0o600)
			o.KnownHostsPath = p
		}, "SFTP_KNOWN_HOSTS"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := base
			tc.mutate(&opts)
			_, err := NewSFTPBackend(opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want contains %q", err, tc.want)
			}
		})
	}

	backend, err := NewSFTPBackend(base)
	if err != nil {
		t.Fatalf("NewSFTPBackend error: %v", err)
	}
	if backend.timeout != defaultSFTPTimeout || backend.root != base.Root || backend.now == nil {
		t.Fatalf("unexpected backend: %+v", backend)
	}
	opts := base
	opts.Root = "/srv/uploads/"
	opts.Timeout = time.Second
	fixed := time.Unix(100, 0)
	opts.Now = func() time.Time { return fixed }
	backend, err = NewSFTPBackend(opts)
	if err != nil {
		t.Fatalf("NewSFTPBackend custom error: %v", err)
	}
	if backend.root != "/srv/uploads" || backend.timeout != time.Second || !backend.now().Equal(fixed) {
		t.Fatalf("unexpected custom backend: %+v", backend)
	}
}

func TestSFTPBackendOperations(t *testing.T) {
	server := startTestSFTPServer(t)
	backend := server.newBackend(t)
	ctx := context.Background()
	uploads := server.uploads

	writeLocalFile(t, filepath.Join(uploads, "file.txt"), "hello")
	writeLocalFile(t, filepath.Join(uploads, "empty.txt"), "")
	writeLocalFile(t, filepath.Join(uploads, "dir", "child.txt"), "child")
	writeLocalFile(t, filepath.Join(uploads, "dir", "sub", "deep.txt"), "deep")
	writeLocalFile(t, filepath.Join(uploads, "binary.bin"), "a\x00b")
	writeLocalFile(t, filepath.Join(uploads, "invalid.txt"), "\xff\xfe")
	writeLocalFile(t, filepath.Join(uploads, "large.txt"), strings.Repeat("a", 100))
	writeLocalFile(t, filepath.Join(uploads, ".git", "config"), "git")
	writeLocalFile(t, filepath.Join(uploads, ".owo.tmp", "staged"), "tmp")
	writeLocalFile(t, filepath.Join(uploads, "dir", ".owo.tmp", "nested.txt"), "nested")
	old := time.Now().Add(-2 * time.Hour)
	writeLocalFile(t, filepath.Join(uploads, ".owo-admin-tmp-old"), "old")
	if err := os.Chtimes(filepath.Join(uploads, ".owo-admin-tmp-old"), old, old); err != nil {
		t.Fatalf("chtimes old: %v", err)
	}
	writeLocalFile(t, filepath.Join(uploads, ".owo-admin-tmp-fresh"), "fresh")
	writeLocalFile(t, filepath.Join(uploads, "dir", ".owo-admin-tmp-nested-old"), "old")
	if err := os.Chtimes(filepath.Join(uploads, "dir", ".owo-admin-tmp-nested-old"), old, old); err != nil {
		t.Fatalf("chtimes nested old: %v", err)
	}
	writeLocalFile(t, filepath.Join(uploads, "dir", ".owo-admin-tmp-nested-fresh"), "fresh")
	writeLocalFile(t, filepath.Join(uploads, ".owo-admin-tmp-inflight"), "inflight")
	if err := os.Chtimes(filepath.Join(uploads, ".owo-admin-tmp-inflight"), old, old); err != nil {
		t.Fatalf("chtimes inflight: %v", err)
	}
	backend.setInFlight(joinServerPath(uploads, ".owo-admin-tmp-inflight"), true)
	defer backend.setInFlight(joinServerPath(uploads, ".owo-admin-tmp-inflight"), false)

	outside := t.TempDir()
	writeLocalFile(t, filepath.Join(outside, "secret.txt"), "secret")
	for link, target := range map[string]string{
		"alias.txt":       "file.txt",
		"broken":          "missing",
		"external-file":   filepath.Join(outside, "secret.txt"),
		"external-dir":    outside,
		"symlink-dir":     "dir",
		"dir/link-inside": "../file.txt",
	} {
		if err := os.Symlink(target, filepath.Join(uploads, link)); err != nil {
			t.Fatalf("symlink %s: %v", link, err)
		}
	}

	t.Run("list root filters symlinks and temps", func(t *testing.T) {
		shortCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if _, err := backend.List(shortCtx, ""); err != nil {
			t.Fatalf("List with deadline: %v", err)
		}
		entries, err := backend.List(ctx, "")
		if err != nil {
			t.Fatalf("List root: %v", err)
		}
		byName := map[string]FileEntry{}
		for _, entry := range entries {
			byName[entry.Name] = entry
		}
		for _, hidden := range []string{".git", ".owo.tmp", ".owo-admin-tmp-old", ".owo-admin-tmp-fresh", ".owo-admin-tmp-inflight"} {
			if _, ok := byName[hidden]; ok {
				t.Errorf("hidden entry %q listed", hidden)
			}
		}
		for _, visible := range []string{"file.txt", "dir", "alias.txt", "broken", "external-file", "external-dir"} {
			if _, ok := byName[visible]; !ok {
				t.Errorf("visible entry %q missing", visible)
			}
		}
		if byName["alias.txt"].Type != "symlink" || byName["alias.txt"].SymlinkTarget != "file.txt" ||
			byName["alias.txt"].Broken || byName["alias.txt"].External {
			t.Errorf("alias entry = %+v", byName["alias.txt"])
		}
		if !byName["broken"].Broken || byName["broken"].External {
			t.Errorf("broken entry = %+v", byName["broken"])
		}
		if byName["external-file"].Broken || !byName["external-file"].External {
			t.Errorf("external entry = %+v", byName["external-file"])
		}
		if byName["dir"].Type != "directory" || byName["file.txt"].Type != "file" {
			t.Errorf("types = %+v %+v", byName["dir"], byName["file.txt"])
		}
		if _, err := os.Lstat(filepath.Join(uploads, ".owo-admin-tmp-old")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("stale root temp was not removed: %v", err)
		}
		if _, err := os.Lstat(filepath.Join(uploads, ".owo-admin-tmp-fresh")); err != nil {
			t.Errorf("fresh temp removed: %v", err)
		}
		if _, err := os.Lstat(filepath.Join(uploads, ".owo-admin-tmp-inflight")); err != nil {
			t.Errorf("inflight temp removed: %v", err)
		}
	})

	t.Run("list nested directory", func(t *testing.T) {
		entries, err := backend.List(ctx, "dir")
		if err != nil {
			t.Fatalf("List dir: %v", err)
		}
		byName := map[string]FileEntry{}
		for _, entry := range entries {
			byName[entry.Name] = entry
		}
		if _, ok := byName[".owo.tmp"]; !ok {
			t.Error("nested .owo.tmp should be listed")
		}
		if link, ok := byName["link-inside"]; !ok || link.SymlinkTarget != "../file.txt" || link.Broken || link.External {
			t.Errorf("link-inside = %+v", link)
		}
		if _, ok := byName[".owo-admin-tmp-nested-old"]; ok {
			t.Error("nested old temp listed")
		}
		if _, ok := byName[".owo-admin-tmp-nested-fresh"]; ok {
			t.Error("nested fresh temp listed")
		}
		if _, err := os.Lstat(filepath.Join(uploads, "dir", ".owo-admin-tmp-nested-old")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("nested old temp not removed: %v", err)
		}
	})

	t.Run("list errors", func(t *testing.T) {
		cases := []struct {
			path string
			want error
		}{
			{"../escape", ErrInvalidPath},
			{".git", ErrInvalidPath},
			{".owo.tmp", ErrInvalidPath},
			{"missing-dir", ErrNotFound},
			{"file.txt", ErrInvalidPath},
			{"external-dir", ErrInvalidPath},
			{"broken", ErrNotFound},
		}
		for _, tc := range cases {
			if _, err := backend.List(ctx, tc.path); !errors.Is(err, tc.want) {
				t.Errorf("List(%q) = %v, want %v", tc.path, err, tc.want)
			}
		}
	})

	t.Run("stat entries", func(t *testing.T) {
		stat, err := backend.Stat(ctx, "file.txt")
		if err != nil || stat.Type != "file" || stat.Size != 5 || stat.Path != "file.txt" {
			t.Fatalf("Stat file = %+v, %v", stat, err)
		}
		dirStat, err := backend.Stat(ctx, "dir")
		if err != nil || dirStat.Type != "directory" {
			t.Fatalf("Stat dir = %+v, %v", dirStat, err)
		}
		alias, err := backend.Stat(ctx, "alias.txt")
		if err != nil || alias.Type != "symlink" || alias.SymlinkTarget != "file.txt" || alias.Broken || alias.External {
			t.Fatalf("Stat alias = %+v, %v", alias, err)
		}
		broken, err := backend.Stat(ctx, "broken")
		if err != nil || !broken.Broken || broken.External {
			t.Fatalf("Stat broken = %+v, %v", broken, err)
		}
		external, err := backend.Stat(ctx, "external-file")
		if err != nil || !external.External || external.Broken {
			t.Fatalf("Stat external = %+v, %v", external, err)
		}
		for _, tc := range []struct {
			path string
			want error
		}{
			{".git", ErrInvalidPath},
			{"missing", ErrNotFound},
			{"dir/", ErrInvalidPath},
			{"file.txt/x", ErrInvalidPath},
			{"external-dir/secret.txt", ErrInvalidPath},
		} {
			if _, err := backend.Stat(ctx, tc.path); !errors.Is(err, tc.want) {
				t.Errorf("Stat(%q) = %v, want %v", tc.path, err, tc.want)
			}
		}
	})

	t.Run("read text and errors", func(t *testing.T) {
		data, stat, err := backend.Read(ctx, "file.txt", 100)
		if err != nil || string(data) != "hello" || stat.Type != "file" {
			t.Fatalf("Read file = %q %+v %v", data, stat, err)
		}
		data, _, err = backend.Read(ctx, "empty.txt", 100)
		if err != nil || string(data) != "" {
			t.Fatalf("Read empty = %q %v", data, err)
		}
		data, stat, err = backend.Read(ctx, "alias.txt", 100)
		if err != nil || string(data) != "hello" || stat.Path != "alias.txt" || stat.Type != "file" {
			t.Fatalf("Read alias = %q %+v %v", data, stat, err)
		}
		if _, _, err := backend.Read(ctx, "file.txt", 0); err != nil {
			t.Fatalf("Read unlimited = %v", err)
		}
		cases := []struct {
			path string
			max  int64
			want error
		}{
			{"file.txt", 2, ErrTooLarge},
			{"large.txt", 50, ErrTooLarge},
			{"binary.bin", 100, ErrBinaryFile},
			{"invalid.txt", 100, ErrBinaryFile},
			{"dir", 100, ErrNotRegular},
			{"missing", 100, ErrNotFound},
			{"external-file", 100, ErrInvalidPath},
			{"broken", 100, ErrNotFound},
			{".git/config", 100, ErrInvalidPath},
		}
		for _, tc := range cases {
			if _, _, err := backend.Read(ctx, tc.path, tc.max); !errors.Is(err, tc.want) {
				t.Errorf("Read(%q,%d) = %v, want %v", tc.path, tc.max, err, tc.want)
			}
		}
	})

	t.Run("write atomic preconditions and symlinks", func(t *testing.T) {
		stat, err := backend.Stat(ctx, "file.txt")
		if err != nil {
			t.Fatal(err)
		}
		size := stat.Size
		mtime := stat.Mtime
		updated, err := backend.WriteAtomic(ctx, "file.txt", []byte("hello world"), WritePrecondition{Size: &size, Mtime: &mtime})
		if err != nil || updated.Size != 11 {
			t.Fatalf("WriteAtomic = %+v, %v", updated, err)
		}
		data, err := os.ReadFile(filepath.Join(uploads, "file.txt"))
		if err != nil || string(data) != "hello world" {
			t.Fatalf("file content = %q %v", data, err)
		}
		wrongSize := int64(1)
		wrongTime := time.Now().Add(time.Hour)
		if _, err := backend.WriteAtomic(ctx, "file.txt", []byte("x"), WritePrecondition{Size: &wrongSize}); !errors.Is(err, ErrConflict) {
			t.Errorf("size conflict = %v", err)
		}
		if _, err := backend.WriteAtomic(ctx, "file.txt", []byte("x"), WritePrecondition{Mtime: &wrongTime}); !errors.Is(err, ErrConflict) {
			t.Errorf("mtime conflict = %v", err)
		}
		_, aliasStat, err := backend.Read(ctx, "alias.txt", 100)
		if err != nil {
			t.Fatal(err)
		}
		aliasSize := aliasStat.Size
		aliasMtime := aliasStat.Mtime
		if _, err := backend.WriteAtomic(ctx, "alias.txt", []byte("via alias"), WritePrecondition{Size: &aliasSize, Mtime: &aliasMtime}); err != nil {
			t.Fatalf("WriteAtomic alias: %v", err)
		}
		data, _ = os.ReadFile(filepath.Join(uploads, "file.txt"))
		if string(data) != "via alias" {
			t.Fatalf("alias write did not update target: %q", data)
		}
		linkTarget, err := os.Readlink(filepath.Join(uploads, "alias.txt"))
		if err != nil || linkTarget != "file.txt" {
			t.Fatalf("alias link changed: %q %v", linkTarget, err)
		}
		for _, tc := range []struct {
			path string
			want error
		}{
			{"missing", ErrNotFound},
			{"dir", ErrNotRegular},
			{"broken", ErrConflict},
			{"external-file", ErrInvalidPath},
			{"symlink-dir", ErrNotRegular},
			{".git/config", ErrInvalidPath},
		} {
			if _, err := backend.WriteAtomic(ctx, tc.path, []byte("x"), WritePrecondition{}); !errors.Is(err, tc.want) {
				t.Errorf("WriteAtomic(%q) = %v, want %v", tc.path, err, tc.want)
			}
		}
	})

	t.Run("create mkdir rename", func(t *testing.T) {
		created, err := backend.CreateFile(ctx, "new.txt", []byte("new"))
		if err != nil || created.Size != 3 {
			t.Fatalf("CreateFile = %+v, %v", created, err)
		}
		if _, err := backend.CreateFile(ctx, "new.txt", []byte("again")); !errors.Is(err, ErrConflict) {
			t.Errorf("CreateFile existing = %v", err)
		}
		if _, err := backend.CreateFile(ctx, "missing/new.txt", []byte("x")); !errors.Is(err, ErrNotFound) {
			t.Errorf("CreateFile missing parent = %v", err)
		}
		if _, err := backend.CreateFile(ctx, ".git/x", []byte("x")); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("CreateFile invalid = %v", err)
		}
		if err := backend.Mkdir(ctx, "newdir"); err != nil {
			t.Fatalf("Mkdir: %v", err)
		}
		if err := backend.Mkdir(ctx, "newdir"); !errors.Is(err, ErrConflict) {
			t.Errorf("Mkdir existing = %v", err)
		}
		if err := backend.Mkdir(ctx, "missing/sub"); !errors.Is(err, ErrNotFound) {
			t.Errorf("Mkdir missing parent = %v", err)
		}
		if err := backend.Mkdir(ctx, "../bad"); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Mkdir invalid = %v", err)
		}
		if err := backend.Rename(ctx, "new.txt", "moved.txt"); err != nil {
			t.Fatalf("Rename: %v", err)
		}
		if _, err := os.Stat(filepath.Join(uploads, "moved.txt")); err != nil {
			t.Fatalf("renamed file missing: %v", err)
		}
		if err := backend.Rename(ctx, "missing.txt", "other.txt"); !errors.Is(err, ErrNotFound) {
			t.Errorf("Rename missing = %v", err)
		}
		if err := backend.Rename(ctx, "moved.txt", "file.txt"); !errors.Is(err, ErrConflict) {
			t.Errorf("Rename destination exists = %v", err)
		}
		if err := backend.Mkdir(ctx, "newdir/sub"); err != nil {
			t.Fatalf("Mkdir newdir/sub: %v", err)
		}
		if err := backend.Rename(ctx, "newdir", "newdir/sub/moved"); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Rename dir into itself = %v", err)
		}
		if err := backend.Rename(ctx, "moved.txt", "missing-dir/moved.txt"); !errors.Is(err, ErrNotFound) {
			t.Errorf("Rename missing parent = %v", err)
		}
		if err := backend.Rename(ctx, "../bad", "ok"); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Rename invalid from = %v", err)
		}
		if err := backend.Rename(ctx, "moved.txt", "../bad"); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Rename invalid to = %v", err)
		}
	})

	t.Run("symlinks", func(t *testing.T) {
		relTarget, err := backend.Symlink(ctx, "new-alias", "file.txt")
		if err != nil || relTarget != "file.txt" {
			t.Fatalf("Symlink = %q, %v", relTarget, err)
		}
		linkTarget, err := os.Readlink(filepath.Join(uploads, "new-alias"))
		if err != nil || linkTarget != "file.txt" {
			t.Fatalf("created link = %q, %v", linkTarget, err)
		}
		relTarget, err = backend.Symlink(ctx, "dir/alias-up", "file.txt")
		if err != nil || relTarget != "../file.txt" {
			t.Fatalf("Symlink nested = %q, %v", relTarget, err)
		}
		if _, err := backend.Symlink(ctx, "new-alias", "file.txt"); !errors.Is(err, ErrConflict) {
			t.Errorf("Symlink existing = %v", err)
		}
		if _, err := backend.Symlink(ctx, "another", "missing"); !errors.Is(err, ErrNotFound) {
			t.Errorf("Symlink missing target = %v", err)
		}
		if _, err := backend.Symlink(ctx, "../bad", "file.txt"); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Symlink invalid alias = %v", err)
		}
		if _, err := backend.Symlink(ctx, "another", ".git/config"); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Symlink invalid target = %v", err)
		}
		if _, err := backend.Symlink(ctx, "another", "external-file"); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Symlink external target = %v", err)
		}
		if _, err := backend.Symlink(ctx, "dir/alias-parent", "dir"); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Symlink ancestor target = %v", err)
		}
		if _, err := backend.Symlink(ctx, "dir/sub/alias-grandparent", "dir"); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Symlink grandparent target = %v", err)
		}
		if err := backend.RemoveSymlink(ctx, "new-alias"); err != nil {
			t.Fatalf("RemoveSymlink: %v", err)
		}
		if _, err := os.Stat(filepath.Join(uploads, "file.txt")); err != nil {
			t.Errorf("RemoveSymlink removed target: %v", err)
		}
		if err := backend.RemoveSymlink(ctx, "file.txt"); !errors.Is(err, ErrNotSymlink) {
			t.Errorf("RemoveSymlink non-symlink = %v", err)
		}
		if err := backend.RemoveSymlink(ctx, "missing"); !errors.Is(err, ErrNotFound) {
			t.Errorf("RemoveSymlink missing = %v", err)
		}
		if err := backend.RemoveSymlink(ctx, "../bad"); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("RemoveSymlink invalid = %v", err)
		}
	})

	t.Run("open read handle", func(t *testing.T) {
		handle, err := backend.OpenRead(ctx, "file.txt")
		if err != nil {
			t.Fatalf("OpenRead: %v", err)
		}
		if handle.Stat().Type != "file" || handle.Stat().Size != 9 {
			t.Fatalf("OpenRead stat = %+v", handle.Stat())
		}
		data, err := io.ReadAll(handle)
		if err != nil || string(data) != "via alias" {
			t.Fatalf("OpenRead content = %q %v", data, err)
		}
		if err := handle.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if err := handle.Close(); err != nil {
			t.Fatalf("second Close: %v", err)
		}
		if _, err := backend.OpenRead(ctx, "dir"); !errors.Is(err, ErrNotRegular) {
			t.Errorf("OpenRead dir = %v", err)
		}
		if _, err := backend.OpenRead(ctx, "../bad"); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("OpenRead invalid = %v", err)
		}
		if _, err := backend.OpenRead(ctx, "missing"); !errors.Is(err, ErrNotFound) {
			t.Errorf("OpenRead missing = %v", err)
		}
	})

	t.Run("upload and overwrite", func(t *testing.T) {
		stat, err := backend.Upload(ctx, "uploaded.txt", strings.NewReader("upload"), false)
		if err != nil || stat.Size != 6 {
			t.Fatalf("Upload = %+v, %v", stat, err)
		}
		if _, err := backend.Upload(ctx, "uploaded.txt", strings.NewReader("again"), false); !errors.Is(err, ErrConflict) {
			t.Errorf("Upload conflict = %v", err)
		}
		if _, err := backend.Upload(ctx, "uploaded.txt", strings.NewReader("again"), true); err != nil {
			t.Fatalf("Upload overwrite: %v", err)
		}
		data, _ := os.ReadFile(filepath.Join(uploads, "uploaded.txt"))
		if string(data) != "again" {
			t.Fatalf("uploaded content = %q", data)
		}
		if _, err := backend.Upload(ctx, "alias.txt", strings.NewReader("alias upload"), true); err != nil {
			t.Fatalf("Upload alias overwrite: %v", err)
		}
		linkTarget, _ := os.Readlink(filepath.Join(uploads, "alias.txt"))
		if linkTarget != "file.txt" {
			t.Fatalf("alias changed: %q", linkTarget)
		}
		for _, tc := range []struct {
			path      string
			overwrite bool
			reader    io.Reader
			want      error
		}{
			{"broken", true, strings.NewReader("x"), ErrConflict},
			{"external-file", true, strings.NewReader("x"), ErrInvalidPath},
			{"dir", true, strings.NewReader("x"), ErrNotRegular},
			{"missing-dir/file", false, strings.NewReader("x"), ErrNotFound},
			{"../bad", false, strings.NewReader("x"), ErrInvalidPath},
			{"errored.txt", false, errorReader{}, ErrInternal},
		} {
			if _, err := backend.Upload(ctx, tc.path, tc.reader, tc.overwrite); !errors.Is(err, tc.want) {
				t.Errorf("Upload(%q) = %v, want %v", tc.path, err, tc.want)
			}
		}
		// Context cancellation during streaming removes the temp file.
		streamCtx, cancel := context.WithCancel(context.Background())
		cancelAfter := &cancelReader{cancel: cancel, data: []byte("first chunk")}
		if _, err := backend.Upload(streamCtx, "canceled.txt", cancelAfter, false); !errors.Is(err, ErrInternal) {
			t.Errorf("Upload canceled = %v, want ErrInternal", err)
		}
		cancel()
		if _, err := os.Stat(filepath.Join(uploads, "canceled.txt")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("canceled upload created target: %v", err)
		}
	})

	t.Run("delete files directories and symlinks", func(t *testing.T) {
		if err := backend.Delete(ctx, "moved.txt", false); err != nil {
			t.Fatalf("Delete file: %v", err)
		}
		if err := backend.Delete(ctx, "missing.txt", false); !errors.Is(err, ErrNotFound) {
			t.Errorf("Delete missing = %v", err)
		}
		if err := backend.Mkdir(ctx, "emptydir"); err != nil {
			t.Fatalf("Mkdir emptydir: %v", err)
		}
		if err := backend.Delete(ctx, "emptydir", false); err != nil {
			t.Fatalf("Delete empty dir: %v", err)
		}
		writeLocalFile(t, filepath.Join(uploads, "nonempty", "file.txt"), "x")
		if err := backend.Delete(ctx, "nonempty", false); !errors.Is(err, ErrConflict) {
			t.Errorf("Delete nonempty = %v", err)
		}
		if err := backend.Delete(ctx, "nonempty", true); err != nil {
			t.Fatalf("Delete recursive: %v", err)
		}
		if _, err := os.Stat(filepath.Join(uploads, "nonempty")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("recursive delete left directory: %v", err)
		}
		if err := backend.Delete(ctx, "alias.txt", false); err != nil {
			t.Fatalf("Delete symlink: %v", err)
		}
		if _, err := os.Stat(filepath.Join(uploads, "file.txt")); err != nil {
			t.Errorf("Delete symlink removed target: %v", err)
		}
		// Delete a directory tree containing a nested directory and a symlink.
		writeLocalFile(t, filepath.Join(uploads, "tree", "sub", "f.txt"), "f")
		if err := os.Symlink("sub/f.txt", filepath.Join(uploads, "tree", "link")); err != nil {
			t.Fatalf("symlink tree: %v", err)
		}
		if err := backend.Delete(ctx, "tree", true); err != nil {
			t.Fatalf("Delete tree: %v", err)
		}
		if err := backend.Delete(ctx, "../bad", false); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("Delete invalid = %v", err)
		}
	})

	t.Run("cleanup temps and resolve root", func(t *testing.T) {
		writeLocalFile(t, filepath.Join(uploads, ".owo-admin-tmp-clean-root"), "x")
		writeLocalFile(t, filepath.Join(uploads, "dir", ".owo-admin-tmp-clean-nested"), "x")
		writeLocalFile(t, filepath.Join(uploads, ".git", ".owo-admin-tmp-clean-git"), "x")
		writeLocalFile(t, filepath.Join(uploads, ".owo-admin-tmp-clean-inflight"), "x")
		backend.setInFlight(joinServerPath(uploads, ".owo-admin-tmp-clean-inflight"), true)
		defer backend.setInFlight(joinServerPath(uploads, ".owo-admin-tmp-clean-inflight"), false)
		if err := backend.CleanupTemps(ctx); err != nil {
			t.Fatalf("CleanupTemps: %v", err)
		}
		for _, removed := range []string{".owo-admin-tmp-clean-root", "dir/.owo-admin-tmp-clean-nested"} {
			if _, err := os.Lstat(filepath.Join(uploads, removed)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("%s was not removed: %v", removed, err)
			}
		}
		for _, kept := range []string{".git/.owo-admin-tmp-clean-git", ".owo-admin-tmp-clean-inflight"} {
			if _, err := os.Lstat(filepath.Join(uploads, kept)); err != nil {
				t.Errorf("%s was removed: %v", kept, err)
			}
		}
		root, err := backend.ResolveRoot(ctx)
		if err != nil {
			t.Fatalf("ResolveRoot: %v", err)
		}
		expectedRoot, _ := filepath.EvalSymlinks(uploads)
		if root != expectedRoot {
			t.Fatalf("ResolveRoot = %q, want %q", root, expectedRoot)
		}
	})
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

type cancelReader struct {
	cancel context.CancelFunc
	data   []byte
	sent   bool
}

func (r *cancelReader) Read(p []byte) (int, error) {
	if r.sent {
		return 0, io.EOF
	}
	r.sent = true
	n := copy(p, r.data)
	r.cancel()
	return n, nil
}

func TestSFTPBackendDialFailures(t *testing.T) {
	ctx := context.Background()

	t.Run("connection refused", func(t *testing.T) {
		keyPath, knownPath := validSFTPValidationFiles(t)
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := listener.Addr().String()
		_ = listener.Close()
		backend, err := NewSFTPBackend(SFTPOptions{
			Addr: addr, User: "root", KeyPath: keyPath, KnownHostsPath: knownPath,
			Root: "/var/www/owo/uploads", Timeout: 2 * time.Second,
		})
		if err != nil {
			t.Fatalf("NewSFTPBackend: %v", err)
		}
		if _, err := backend.List(ctx, ""); !errors.Is(err, ErrInternal) {
			t.Fatalf("List error = %v, want ErrInternal", err)
		}
	})

	t.Run("host key mismatch", func(t *testing.T) {
		server := startTestSFTPServer(t)
		_, wrongSigner := generateTestKey(t)
		wrongKnown := filepath.Join(t.TempDir(), "known_hosts")
		line := knownhosts.Line([]string{knownhosts.Normalize(server.addr)}, wrongSigner.PublicKey())
		if err := os.WriteFile(wrongKnown, []byte(line+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		backend, err := NewSFTPBackend(SFTPOptions{
			Addr: server.addr, User: "test", KeyPath: server.keyPath, KnownHostsPath: wrongKnown,
			Root: server.uploads, Timeout: 2 * time.Second,
		})
		if err != nil {
			t.Fatalf("NewSFTPBackend: %v", err)
		}
		if _, err := backend.List(ctx, ""); !errors.Is(err, ErrInternal) {
			t.Fatalf("List error = %v, want ErrInternal", err)
		}
	})

	t.Run("authentication failure", func(t *testing.T) {
		server := startTestSFTPServer(t)
		otherKey, _ := generateTestKey(t)
		keyPath := filepath.Join(t.TempDir(), "other_key")
		writePrivateKeyFile(t, keyPath, otherKey)
		backend, err := NewSFTPBackend(SFTPOptions{
			Addr: server.addr, User: "test", KeyPath: keyPath, KnownHostsPath: server.knownHostsPath,
			Root: server.uploads, Timeout: 2 * time.Second,
		})
		if err != nil {
			t.Fatalf("NewSFTPBackend: %v", err)
		}
		if _, err := backend.List(ctx, ""); !errors.Is(err, ErrInternal) {
			t.Fatalf("List error = %v, want ErrInternal", err)
		}
	})

	t.Run("sftp subsystem rejected", func(t *testing.T) {
		server := startTestSFTPServer(t)
		server.rejectSession = true
		backend := server.newBackend(t)
		if _, err := backend.List(ctx, ""); !errors.Is(err, ErrInternal) {
			t.Fatalf("List error = %v, want ErrInternal", err)
		}
	})

	t.Run("missing root and file root", func(t *testing.T) {
		server := startTestSFTPServer(t)
		missing, err := NewSFTPBackend(SFTPOptions{
			Addr: server.addr, User: "test", KeyPath: server.keyPath, KnownHostsPath: server.knownHostsPath,
			Root: filepath.Join(server.uploads, "missing"), Timeout: 2 * time.Second,
		})
		if err != nil {
			t.Fatalf("NewSFTPBackend missing: %v", err)
		}
		if _, err := missing.List(ctx, ""); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing root List = %v, want ErrNotFound", err)
		}
		if _, err := missing.ResolveRoot(ctx); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing root ResolveRoot = %v", err)
		}
		if err := missing.CleanupTemps(ctx); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing root CleanupTemps = %v", err)
		}

		writeLocalFile(t, filepath.Join(server.uploads, "rootfile"), "x")
		fileRoot, err := NewSFTPBackend(SFTPOptions{
			Addr: server.addr, User: "test", KeyPath: server.keyPath, KnownHostsPath: server.knownHostsPath,
			Root: filepath.Join(server.uploads, "rootfile"), Timeout: 2 * time.Second,
		})
		if err != nil {
			t.Fatalf("NewSFTPBackend file root: %v", err)
		}
		if _, err := fileRoot.ResolveRoot(ctx); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("file root ResolveRoot = %v, want ErrInvalidPath", err)
		}
	})
}

package layout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func envMap(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

func TestFromEnvDefaultsAndOverrides(t *testing.T) {
	p := FromEnv(envMap(nil))
	if p.Root != DefaultRoot {
		t.Fatalf("Root = %q, want %q", p.Root, DefaultRoot)
	}
	for group, got := range map[string]string{
		"uploads": p.Uploads, "data": p.Data, "keys": p.Keys, "extensions": p.Extensions,
		"logs": p.Logs, "cache": p.Cache, "private": p.Private,
	} {
		want := filepath.Join(DefaultRoot, group)
		if got != want {
			t.Errorf("%s = %q, want %q", group, got, want)
		}
	}

	p = FromEnv(envMap(map[string]string{
		EnvRoot:       "/srv/owo",
		EnvUploads:    "/custom/uploads",
		EnvData:       "/custom/data",
		EnvKeys:       "/custom/keys",
		EnvExtensions: "/custom/extensions",
		EnvLogs:       "/custom/logs",
		EnvCache:      "/custom/cache",
		EnvPrivate:    "/custom/private",
	}))
	if p.Root != "/srv/owo" || p.Uploads != "/custom/uploads" || p.Data != "/custom/data" ||
		p.Keys != "/custom/keys" || p.Extensions != "/custom/extensions" || p.Logs != "/custom/logs" ||
		p.Cache != "/custom/cache" || p.Private != "/custom/private" {
		t.Fatalf("override paths = %+v", p)
	}

	p = FromEnv(envMap(map[string]string{EnvRoot: "/srv/owo"}))
	if p.Uploads != "/srv/owo/uploads" || p.Cache != "/srv/owo/cache" {
		t.Fatalf("root-derived paths = %+v", p)
	}
}

func TestEnsure(t *testing.T) {
	root := filepath.Join(t.TempDir(), "owo")
	p := FromEnv(envMap(map[string]string{EnvRoot: root}))
	if err := p.Ensure(); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	for _, dir := range []string{p.Uploads, p.Data, p.Keys, p.Extensions, p.Logs, p.Cache, p.Private} {
		info, err := os.Lstat(dir)
		if err != nil {
			t.Fatalf("stat %s: %v", dir, err)
		}
		if !info.IsDir() {
			t.Fatalf("%s is not a directory", dir)
		}
	}
	keysInfo, err := os.Lstat(p.Keys)
	if err != nil {
		t.Fatal(err)
	}
	if keysInfo.Mode().Perm() != 0o700 {
		t.Errorf("keys permissions = %o, want 700", keysInfo.Mode().Perm())
	}
	privateInfo, err := os.Lstat(p.Private)
	if err != nil {
		t.Fatal(err)
	}
	if privateInfo.Mode().Perm() != 0o700 {
		t.Errorf("private permissions = %o, want 700", privateInfo.Mode().Perm())
	}
	if err := p.Ensure(); err != nil {
		t.Fatalf("Ensure second call: %v", err)
	}
}

func TestEnsureErrors(t *testing.T) {
	t.Run("empty path", func(t *testing.T) {
		if err := (Paths{Root: t.TempDir()}).Ensure(); err == nil || !strings.Contains(err.Error(), "empty directory path") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("root symlink", func(t *testing.T) {
		realRoot := t.TempDir()
		root := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(realRoot, root); err != nil {
			t.Fatal(err)
		}
		p := FromEnv(envMap(map[string]string{EnvRoot: root}))
		if err := p.Ensure(); err == nil || !strings.Contains(err.Error(), "must not be a symlink") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("root not dir", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(root, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		p := FromEnv(envMap(map[string]string{EnvRoot: root}))
		if err := p.Ensure(); err == nil || !strings.Contains(err.Error(), "is not a directory") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("stat error parent is file", func(t *testing.T) {
		parent := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(parent, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		root := filepath.Join(parent, "owo")
		p := FromEnv(envMap(map[string]string{EnvRoot: root}))
		if err := p.Ensure(); err == nil || !strings.Contains(err.Error(), "stat") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("mkdir error", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "owo")
		if err := os.Mkdir(root, 0o755); err != nil {
			t.Fatal(err)
		}
		// Make root read-only so creating a child fails (skip when root ignores perms).
		if err := os.Chmod(root, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(root, 0o755) })
		p := FromEnv(envMap(map[string]string{EnvRoot: root}))
		if err := p.Ensure(); err == nil {
			if os.Geteuid() != 0 {
				t.Fatalf("expected mkdir error")
			}
		}
	})

	t.Run("subdir is file", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "owo")
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		p := FromEnv(envMap(map[string]string{EnvRoot: root}))
		if err := os.WriteFile(p.Uploads, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := p.Ensure(); err == nil || !strings.Contains(err.Error(), "is not a directory") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("subdir symlink", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "owo")
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		p := FromEnv(envMap(map[string]string{EnvRoot: root}))
		if err := os.Symlink(t.TempDir(), p.Data); err != nil {
			t.Fatal(err)
		}
		if err := p.Ensure(); err == nil || !strings.Contains(err.Error(), "must not be a symlink") {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("subdir becomes non-dir on mkdir race", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "owo")
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		p := FromEnv(envMap(map[string]string{EnvRoot: root}))
		// Create the directory between Lstat and Mkdir by making root first.
		// Simulate the race branch through a path that already exists as a file
		// before the stat is reached; the normal flow catches it earlier.
		if err := os.WriteFile(p.Cache, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := p.Ensure(); err == nil || !strings.Contains(err.Error(), "is not a directory") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestEnsureMkdirErrorAndRace(t *testing.T) {
	root := filepath.Join(t.TempDir(), "owo")
	p := FromEnv(envMap(map[string]string{EnvRoot: root}))
	oldMkdir := mkdir
	t.Cleanup(func() { mkdir = oldMkdir })
	mkdir = func(path string, perm os.FileMode) error {
		return os.ErrExist
	}
	if err := p.Ensure(); err == nil || !strings.Contains(err.Error(), "create") {
		t.Fatalf("error = %v", err)
	}
}

func TestWithinRootErrorFallback(t *testing.T) {
	if withinRoot("", "/x") {
		t.Fatal("withinRoot with empty root should be false")
	}
}

func TestResolveWithinLstatPermissionError(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	dir := filepath.Join(root, "locked")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if _, err := ResolveWithin(root, "locked/file"); err == nil && os.Geteuid() != 0 {
		t.Fatal("expected lstat error")
	}
}

func TestValidateInstanceName(t *testing.T) {
	valid := []string{"a", "iwwwanow", "my-instance-2", "a-b"}
	for _, name := range valid {
		if err := ValidateInstanceName(name); err != nil {
			t.Errorf("ValidateInstanceName(%q) = %v", name, err)
		}
	}
	invalid := []string{"", "-a", "A", "a_", "a.b", "a/b", "abc-", strings.Repeat("a", 64), "1abc"}
	for _, name := range invalid {
		if err := ValidateInstanceName(name); err == nil {
			t.Errorf("ValidateInstanceName(%q) expected error", name)
		}
	}
}

func TestValidateRelativePath(t *testing.T) {
	valid := []string{"a", "a/b", "dir/file.txt", "имя/файл", ".hidden/file", "a..b"}
	for _, p := range valid {
		if err := ValidateRelativePath(p); err != nil {
			t.Errorf("ValidateRelativePath(%q) = %v", p, err)
		}
	}
	invalid := []string{"", "/abs", "a/", "a//b", "./a", "a/./b", "a/../b", "..", ".", "a\\b", "a\x00b"}
	for _, p := range invalid {
		if err := ValidateRelativePath(p); err == nil {
			t.Errorf("ValidateRelativePath(%q) expected error", p)
		}
	}
	if err := ValidateUploadsPath(ServiceTmpDir + "/x"); err == nil {
		t.Fatal("ValidateUploadsPath reserved tmp expected error")
	}
	if err := ValidateUploadsPath("uploads"); err != nil {
		t.Fatalf("ValidateUploadsPath normal: %v", err)
	}
}

func TestModuleData(t *testing.T) {
	p := Paths{Data: "/data"}
	got, err := p.ModuleData("mod/sub")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join("/data", "mod", "sub") {
		t.Errorf("ModuleData = %q", got)
	}
	if _, err := p.ModuleData(ServiceTmpDir + "/x"); err == nil {
		t.Fatal("ModuleData reserved path expected error")
	}
	if _, err := p.ModuleData("../x"); err == nil {
		t.Fatal("ModuleData traversal expected error")
	}
}

func TestResolveWithin(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	if err := os.MkdirAll(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "dir", "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "dir"), filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", filepath.Join(root, "broken")); err != nil {
		t.Fatal(err)
	}

	got, err := ResolveWithin(root, "dir/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(root, "dir", "file.txt") {
		t.Errorf("resolved = %q", got)
	}

	got, err = ResolveWithin(root, "dir/new/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(root, "dir", "new", "file.txt") {
		t.Errorf("missing target resolved = %q", got)
	}

	got, err = ResolveWithin(root, "alias/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(root, "dir", "file.txt") {
		t.Errorf("symlink target resolved = %q", got)
	}

	if _, err := ResolveWithin(root, "escape"); err == nil || !strings.Contains(err.Error(), "escapes root") {
		t.Fatalf("escape error = %v", err)
	}
	if _, err := ResolveWithin(root, "escape/new"); err == nil || !strings.Contains(err.Error(), "escapes root") {
		t.Fatalf("escape ancestor error = %v", err)
	}
	if _, err := ResolveWithin(root, "broken"); err == nil || !strings.Contains(err.Error(), "resolve symlink") {
		t.Fatalf("broken symlink error = %v", err)
	}
	if _, err := ResolveWithin(root, "../x"); err == nil {
		t.Fatal("relative escape expected error")
	}
	if _, err := ResolveWithin("", "a"); err == nil {
		t.Fatal("empty root expected error")
	}
	if _, err := ResolveWithin(filepath.Join(root, "missing"), "a"); err == nil {
		t.Fatal("missing root expected error")
	}
	fileRoot := filepath.Join(root, "dir", "file.txt")
	if _, err := ResolveWithin(fileRoot, "a"); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("file root error = %v", err)
	}
}

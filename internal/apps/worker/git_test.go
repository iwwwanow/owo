package worker

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

type fakeGitRunner struct {
	calls [][]string
	fn    func(args []string) (string, string, error)
}

func (f *fakeGitRunner) Run(_ context.Context, args ...string) (string, string, error) {
	cp := append([]string(nil), args...)
	f.calls = append(f.calls, cp)
	if f.fn == nil {
		return "", "", nil
	}
	return f.fn(cp)
}

func TestExecGitRunnerAndRedaction(t *testing.T) {
	ctx := context.Background()
	stdout, stderr, err := (ExecGitRunner{}).Run(ctx, "version")
	if err != nil || stderr != "" || !strings.Contains(stdout, "git version") {
		t.Fatalf("git version = %q, %q, %v", stdout, stderr, err)
	}
	t.Setenv("GIT_SSH_COMMAND", "custom-ssh")
	if _, _, err := (ExecGitRunner{}).Run(ctx, "version"); err != nil {
		t.Fatalf("git version with custom ssh: %v", err)
	}
	if _, _, err := (ExecGitRunner{}).Run(ctx, "not-a-git-command"); err == nil {
		t.Fatal("invalid git command expected error")
	}
	if got := redactCredentials("https://user:pass@example.test/repo.git"); got != "https://***@example.test/repo.git" {
		t.Fatalf("redact = %q", got)
	}
	if got := redactCredentials("plain error"); got != "plain error" {
		t.Fatalf("redact plain = %q", got)
	}
	if NewGitOps(nil).Runner == nil {
		t.Fatal("NewGitOps(nil) should default runner")
	}
}

func TestParseNameStatus(t *testing.T) {
	got, err := parseNameStatus("M\x00a\x00A\x00b\x00R100\x00old\x00new\x00C75\x00old2\x00new2\x00D\x00gone\x00")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a", "b", "old", "new", "old2", "new2", "gone"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parse = %v, want %v", got, want)
	}
	if got, err := parseNameStatus(""); err != nil || got != nil {
		t.Fatalf("empty = %v, %v", got, err)
	}
	if got, err := parseNameStatus("M\x00no-trailing-nul"); err != nil || !reflect.DeepEqual(got, []string{"no-trailing-nul"}) {
		t.Fatalf("no trailing = %v, %v", got, err)
	}
	for _, raw := range []string{"\x00a\x00", "R100\x00old\x00", "M\x00", "M\x00\x00", "R100\x00\x00new\x00"} {
		if _, err := parseNameStatus(raw); err == nil {
			t.Errorf("parseNameStatus(%q) expected error", raw)
		}
	}
}

func TestGitOpsEnsureRepoBranches(t *testing.T) {
	ctx := context.Background()
	if _, err := NewGitOps(&fakeGitRunner{}).EnsureRepo(ctx, t.TempDir(), domain.GitRepositoryConfig{}); err == nil {
		t.Fatal("invalid config expected error")
	}
	root := t.TempDir()
	// Missing directory: clone success and parent creation.
	runner := &fakeGitRunner{fn: func(args []string) (string, string, error) {
		if containsArg(args, "clone") {
			return "", "", nil
		}
		if containsArg(args, "rev-parse") {
			return "abc\n", "", nil
		}
		return "", "", nil
	}}
	ops := NewGitOps(runner)
	head, err := ops.EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "nested/repo", OriginURL: "https://example.test/r.git"})
	if err != nil || head != "abc" {
		t.Fatalf("clone missing = %q, %v", head, err)
	}
	if _, err := os.Stat(filepath.Join(root, "nested")); err != nil {
		t.Fatal("parent dir not created")
	}
	// Clone error sanitizes credentials.
	cloneErr := &fakeGitRunner{fn: func(args []string) (string, string, error) {
		if containsArg(args, "clone") {
			return "", "fatal https://user:pass@example.test/r.git", errors.New("clone failed")
		}
		return "", "", nil
	}}
	_, err = NewGitOps(cloneErr).EnsureRepo(ctx, t.TempDir(), domain.GitRepositoryConfig{Path: "repo", OriginURL: "https://example.test/r.git"})
	if err == nil || strings.Contains(err.Error(), "user:pass") || !strings.Contains(err.Error(), "https://***@") {
		t.Fatalf("clone error = %v", err)
	}

	// Existing file / symlink root errors.
	writeRepoFile(t, root, "file", "x")
	if _, err := ops.EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "file", OriginURL: "https://example.test/r.git"}); err == nil {
		t.Fatal("file root expected error")
	}
	if err := os.Symlink(filepath.Join(root, "nested", "repo"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "link", OriginURL: "https://example.test/r.git"}); err == nil {
		t.Fatal("symlink root expected error")
	}
	// Lstat non-ENOENT error: a file component in the repo path.
	if _, err := ops.EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "file/sub", OriginURL: "https://example.test/r.git"}); err == nil {
		t.Fatal("ENOTDIR path expected error")
	}
	// ReadDir error.
	unreadable := filepath.Join(root, "unreadable")
	if err := os.Mkdir(unreadable, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(unreadable, 0o755) })
	if _, err := ops.EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "unreadable", OriginURL: "https://example.test/r.git"}); err == nil {
		t.Fatal("unreadable dir expected error")
	}
	// Non-empty dir without .git.
	writeRepoFile(t, root, "nonempty/.hidden", "x")
	if _, err := ops.EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "nonempty", OriginURL: "https://example.test/r.git"}); err == nil {
		t.Fatal("non-empty dir expected error")
	}
	// Empty dir clone success.
	if err := os.MkdirAll(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "empty", OriginURL: "https://example.test/r.git"}); err != nil {
		t.Fatalf("empty dir clone: %v", err)
	}
	// .git as file or symlink rejected.
	writeRepoFile(t, root, "gitfile/.git", "gitdir: ../x")
	if _, err := ops.EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "gitfile", OriginURL: "https://example.test/r.git"}); err == nil {
		t.Fatal(".git file expected error")
	}
	writeRepoFile(t, root, "gitsymlink/.keep", "x")
	if err := os.Symlink(filepath.Join(root, "empty", ".git"), filepath.Join(root, "gitsymlink", ".git")); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "gitsymlink", OriginURL: "https://example.test/r.git"}); err == nil {
		t.Fatal(".git symlink expected error")
	}
	// Existing repo: matching origin, mismatching origin, missing origin add ok/err.
	writeRepoFile(t, root, "existing/.git/config", "x")
	same := &fakeGitRunner{fn: func(args []string) (string, string, error) {
		if containsArg(args, "get-url") {
			return "https://example.test/r.git\n", "", nil
		}
		if containsArg(args, "rev-parse") {
			return "head\n", "", nil
		}
		return "", "", nil
	}}
	if head, err := NewGitOps(same).EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "existing", OriginURL: "https://example.test/r.git"}); err != nil || head != "head" {
		t.Fatalf("existing same = %q, %v", head, err)
	}
	diff := &fakeGitRunner{fn: func(args []string) (string, string, error) {
		if containsArg(args, "get-url") {
			return "https://example.test/other.git\n", "", nil
		}
		return "", "", nil
	}}
	if _, err := NewGitOps(diff).EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "existing", OriginURL: "https://example.test/r.git"}); err == nil {
		t.Fatal("origin mismatch expected error")
	}
	addOK := &fakeGitRunner{fn: func(args []string) (string, string, error) {
		if containsArg(args, "get-url") {
			return "", "no origin", errors.New("no origin")
		}
		return "", "", nil
	}}
	if _, err := NewGitOps(addOK).EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "existing", OriginURL: "https://example.test/r.git"}); err != nil {
		t.Fatalf("add origin: %v", err)
	}
	addErr := &fakeGitRunner{fn: func(args []string) (string, string, error) {
		if containsArg(args, "get-url") {
			return "", "", errors.New("no origin")
		}
		if containsArg(args, "add") {
			return "", "https://user:pass@example.test/r.git failed", errors.New("add failed")
		}
		return "", "", nil
	}}
	if _, err := NewGitOps(addErr).EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "existing", OriginURL: "https://example.test/r.git"}); err == nil || strings.Contains(err.Error(), "user:pass") {
		t.Fatalf("add origin error = %v", err)
	}
}

func TestGitOpsPullBranches(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	if _, err := NewGitOps(&fakeGitRunner{}).Pull(ctx, root, "../bad"); err == nil {
		t.Fatal("invalid path expected error")
	}
	// old head empty, pull ok, new rev-parse error.
	revErr := &fakeGitRunner{fn: func(args []string) (string, string, error) {
		if containsArg(args, "rev-parse") {
			return "", "", errors.New("no head")
		}
		return "", "", nil
	}}
	if _, err := NewGitOps(revErr).Pull(ctx, root, "repo"); err == nil {
		t.Fatal("rev-parse error expected")
	}
	// pull error sanitized.
	pullErr := &fakeGitRunner{fn: func(args []string) (string, string, error) {
		if containsArg(args, "pull") {
			return "", "fatal https://user:pass@example.test/r.git", errors.New("pull failed")
		}
		if containsArg(args, "rev-parse") {
			return "old\n", "", nil
		}
		return "", "", nil
	}}
	if _, err := NewGitOps(pullErr).Pull(ctx, root, "repo"); err == nil || strings.Contains(err.Error(), "user:pass") {
		t.Fatalf("pull error = %v", err)
	}
	// old head empty -> no diff.
	emptyOld := &fakeGitRunner{fn: func(args []string) (string, string, error) {
		if containsArg(args, "rev-parse") {
			if containsArg(args, "--verify") {
				return "", "", errors.New("none")
			}
			return "new\n", "", nil
		}
		return "", "", nil
	}}
	out, err := NewGitOps(emptyOld).Pull(ctx, root, "repo")
	if err != nil || out.Head != "new" || !out.DiffOK || len(out.Changed) != 0 {
		t.Fatalf("empty old = %+v, %v", out, err)
	}
	// same head -> no diff.
	same := &fakeGitRunner{fn: func(args []string) (string, string, error) {
		return "same\n", "", nil
	}}
	out, err = NewGitOps(same).Pull(ctx, root, "repo")
	if err != nil || out.Head != "same" || !out.DiffOK || len(out.Changed) != 0 {
		t.Fatalf("same = %+v, %v", out, err)
	}
	// diff success filters invalid paths and prefixes repo.
	makeDiff := func(diffOut string, diffErr error) *fakeGitRunner {
		return &fakeGitRunner{fn: func(args []string) (string, string, error) {
			if containsArg(args, "rev-parse") {
				if containsArg(args, "--verify") {
					return "old\n", "", nil
				}
				return "new\n", "", nil
			}
			if containsArg(args, "diff") {
				return diffOut, "", diffErr
			}
			return "", "", nil
		}}
	}
	out, err = NewGitOps(makeDiff("M\x00file.txt\x00R100\x00old\x00new\x00", nil)).Pull(ctx, root, "repo")
	if err != nil || !out.DiffOK || !reflect.DeepEqual(out.Changed, []string{"repo/file.txt", "repo/new"}) || !reflect.DeepEqual(out.Deleted, []string{"repo/old"}) {
		t.Fatalf("diff success = %+v, %v", out, err)
	}
	out, err = NewGitOps(makeDiff("M\x00../bad\x00M\x00ok\x00", nil)).Pull(ctx, root, "repo")
	if err != nil || !reflect.DeepEqual(out.Changed, []string{"repo/ok"}) {
		t.Fatalf("diff filtered = %+v, %v", out, err)
	}
	out, err = NewGitOps(makeDiff("", errors.New("diff failed"))).Pull(ctx, root, "repo")
	if err != nil || out.DiffOK || out.Changed != nil {
		t.Fatalf("diff error = %+v, %v", out, err)
	}
	out, err = NewGitOps(makeDiff("bad", nil)).Pull(ctx, root, "repo")
	if err != nil || out.DiffOK || out.Changed != nil {
		t.Fatalf("diff parse error = %+v, %v", out, err)
	}
}

func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.test",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.test",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestGitOpsRealLocalRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	ctx := context.Background()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	workRoot := t.TempDir()
	bare := filepath.Join(workRoot, "remote.git")
	seed := filepath.Join(workRoot, "seed")
	if err := os.MkdirAll(seed, 0o755); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, seed, "init", "-q", "--bare", bare)
	runTestGit(t, seed, "init", "-q", "-b", "main")
	runTestGit(t, seed, "remote", "add", "origin", bare)
	writeRepoFile(t, seed, "a.txt", "one")
	writeRepoFile(t, seed, "dir/toremove.txt", "gone")
	writeRepoFile(t, seed, "dir/oldname.txt", "rename me")
	runTestGit(t, seed, "add", ".")
	runTestGit(t, seed, "commit", "-qm", "initial")
	runTestGit(t, seed, "push", "-q", "-u", "origin", "main")
	runTestGit(t, bare, "symbolic-ref", "HEAD", "refs/heads/main")

	uploads := t.TempDir()
	ops := NewGitOps(nil)
	repoCfg := domain.GitRepositoryConfig{Path: "repos/demo", OriginURL: bare}
	head, err := ops.EnsureRepo(ctx, uploads, repoCfg)
	if err != nil || head == "" {
		t.Fatalf("EnsureRepo clone = %q, %v", head, err)
	}
	if _, err := os.Stat(filepath.Join(uploads, "repos", "demo", "a.txt")); err != nil {
		t.Fatal(err)
	}
	// Second Ensure validates matching origin.
	if _, err := ops.EnsureRepo(ctx, uploads, repoCfg); err != nil {
		t.Fatalf("EnsureRepo existing: %v", err)
	}
	// Existing repo with different origin errors without rewriting.
	if _, err := ops.EnsureRepo(ctx, uploads, domain.GitRepositoryConfig{Path: "repos/demo", OriginURL: bare + "-other"}); err == nil {
		t.Fatal("origin mismatch expected error")
	}
	// Pull no-op.
	out, err := ops.Pull(ctx, uploads, "repos/demo")
	if err != nil || out.Head == "" || !out.DiffOK || len(out.Changed) != 0 {
		t.Fatalf("noop pull = %+v, %v", out, err)
	}
	// Push new commit with modify, add, delete, rename.
	if err := os.Remove(filepath.Join(seed, "dir", "toremove.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(seed, "dir", "oldname.txt"), filepath.Join(seed, "dir", "newname.txt")); err != nil {
		t.Fatal(err)
	}
	writeRepoFile(t, seed, "a.txt", "two")
	writeRepoFile(t, seed, "dir/new.txt", "added")
	runTestGit(t, seed, "add", "-A")
	runTestGit(t, seed, "commit", "-qm", "second")
	runTestGit(t, seed, "push", "-q")
	out, err = ops.Pull(ctx, uploads, "repos/demo")
	if err != nil {
		t.Fatalf("Pull: %v", err)
	}
	if !out.DiffOK || !contains(out.Changed, "repos/demo/a.txt") || !contains(out.Changed, "repos/demo/dir/new.txt") ||
		!contains(out.Changed, "repos/demo/dir/newname.txt") || !contains(out.Deleted, "repos/demo/dir/toremove.txt") ||
		!contains(out.Deleted, "repos/demo/dir/oldname.txt") {
		t.Fatalf("pull changed = %v deleted = %v", out.Changed, out.Deleted)
	}
	// Existing repo without origin gets origin added.
	noOrigin := filepath.Join(uploads, "no-origin")
	if err := os.MkdirAll(noOrigin, 0o755); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, noOrigin, "init", "-q", "-b", "main")
	if _, err := ops.EnsureRepo(ctx, uploads, domain.GitRepositoryConfig{Path: "no-origin", OriginURL: bare}); err != nil {
		t.Fatalf("EnsureRepo no-origin: %v", err)
	}
	if out := runTestGit(t, noOrigin, "remote", "get-url", "origin"); out != bare {
		t.Fatalf("origin = %q, want %q", out, bare)
	}
	// Non-empty / empty clone paths.
	if err := os.MkdirAll(filepath.Join(uploads, "nonempty"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeRepoFile(t, uploads, "nonempty/.keep", "x")
	if _, err := ops.EnsureRepo(ctx, uploads, domain.GitRepositoryConfig{Path: "nonempty", OriginURL: bare}); err == nil {
		t.Fatal("non-empty clone expected error")
	}
	if err := os.MkdirAll(filepath.Join(uploads, "emptydir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ops.EnsureRepo(ctx, uploads, domain.GitRepositoryConfig{Path: "emptydir", OriginURL: bare}); err != nil {
		t.Fatalf("empty clone: %v", err)
	}
}

func containsArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

func TestGitOpsEnsureRepoEdgeErrors(t *testing.T) {
	ctx := context.Background()
	// Parent mkdir error: read-only root and nested repo parent must be created.
	root := t.TempDir()
	if err := os.Chmod(root, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o755) })
	if _, err := NewGitOps(&fakeGitRunner{}).EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "newparent/repo", OriginURL: "https://example.test/r.git"}); err == nil {
		t.Fatal("parent mkdir error expected")
	}
	if err := os.Chmod(root, 0o755); err != nil {
		t.Fatal(err)
	}
	// Empty existing dir clone error branch.
	if err := os.MkdirAll(filepath.Join(root, "emptyfail"), 0o755); err != nil {
		t.Fatal(err)
	}
	cloneErr := &fakeGitRunner{fn: func(args []string) (string, string, error) {
		if containsArg(args, "clone") {
			return "", "clone failed", errors.New("clone")
		}
		return "", "", nil
	}}
	if _, err := NewGitOps(cloneErr).EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "emptyfail", OriginURL: "https://example.test/r.git"}); err == nil {
		t.Fatal("empty clone error expected")
	}
	// Lstat .git non-ENOENT: directory readable but not searchable.
	noExec := filepath.Join(root, "noexec")
	if err := os.MkdirAll(noExec, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(noExec, "keep"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(noExec, 0o400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(noExec, 0o755) })
	if _, err := NewGitOps(&fakeGitRunner{}).EnsureRepo(ctx, root, domain.GitRepositoryConfig{Path: "noexec", OriginURL: "https://example.test/r.git"}); err == nil {
		t.Fatal("stat .git error expected")
	}
}

func TestSanitizedGitEnv(t *testing.T) {
	env := sanitizedGitEnv([]string{"PATH=/bin", "GIT_DIR=/evil", "GIT_CONFIG_COUNT=1", "GIT_SSH_COMMAND=custom-ssh"})
	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "GIT_DIR=") || strings.Contains(joined, "GIT_CONFIG_COUNT=") {
		t.Fatalf("inherited GIT_* leaked: %v", env)
	}
	if !strings.Contains(joined, "GIT_SSH_COMMAND=custom-ssh") || !strings.Contains(joined, "GIT_TERMINAL_PROMPT=0") ||
		!strings.Contains(joined, "GIT_ALLOW_PROTOCOL=http:https:ssh:git:file") {
		t.Fatalf("env missing hardened entries: %v", env)
	}
	defaultEnv := sanitizedGitEnv([]string{"PATH=/bin"})
	if !strings.Contains(strings.Join(defaultEnv, "\n"), "GIT_SSH_COMMAND=ssh -o BatchMode=yes") {
		t.Fatalf("default ssh command missing: %v", defaultEnv)
	}
}

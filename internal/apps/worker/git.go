package worker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

// GitRunner executes git with explicit arguments.
type GitRunner interface {
	Run(ctx context.Context, args ...string) (stdout string, stderr string, err error)
}

// ExecGitRunner runs the system git binary with interactive prompts disabled.
type ExecGitRunner struct{}

// sanitizedGitEnv strips inherited GIT_* variables (which could redirect git
// to another repository/config) and keeps only the explicit hardened settings
// plus an owner-provided SSH command if present.
func sanitizedGitEnv(base []string) []string {
	env := make([]string, 0, len(base)+6)
	sshCommand := ""
	for _, entry := range base {
		if strings.HasPrefix(entry, "GIT_SSH_COMMAND=") {
			sshCommand = entry
			continue
		}
		if strings.HasPrefix(entry, "GIT_") {
			continue
		}
		env = append(env, entry)
	}
	env = append(env,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_ALLOW_PROTOCOL=http:https:ssh:git:file",
		"LC_ALL=C",
	)
	if sshCommand == "" {
		sshCommand = "GIT_SSH_COMMAND=ssh -o BatchMode=yes"
	}
	return append(env, sshCommand)
}

// Run executes git and returns separate stdout/stderr text.
func (ExecGitRunner) Run(ctx context.Context, args ...string) (string, string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = sanitizedGitEnv(os.Environ())
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

var credentialURLPattern = regexp.MustCompile(`://[^/\s@]+@`)

func redactCredentials(text string) string {
	return credentialURLPattern.ReplaceAllString(text, "://***@")
}

// GitOps owns repository initialization and pull operations.
type GitOps struct {
	Runner GitRunner
}

// NewGitOps creates git operations with the given runner (system git by
// default).
func NewGitOps(runner GitRunner) *GitOps {
	if runner == nil {
		runner = ExecGitRunner{}
	}
	return &GitOps{Runner: runner}
}

// PullOutcome is the result of one git pull.
type PullOutcome struct {
	Head    string
	Changed []string
	Deleted []string
	DiffOK  bool
}

func (g *GitOps) hardened(ctx context.Context, args ...string) (string, string, error) {
	full := make([]string, 0, 4+len(args))
	full = append(full,
		"-c", "core.hooksPath=/dev/null",
		"-c", "core.fsmonitor=false",
	)
	full = append(full, args...)
	return g.Runner.Run(ctx, full...)
}

func (g *GitOps) run(ctx context.Context, dir string, args ...string) (string, string, error) {
	full := make([]string, 0, 2+len(args))
	full = append(full, "-C", dir)
	full = append(full, args...)
	return g.hardened(ctx, full...)
}

// EnsureRepo initializes a missing/empty repository directory from originUrl
// or validates an existing working copy and its origin remote.
func (g *GitOps) EnsureRepo(ctx context.Context, root string, repo domain.GitRepositoryConfig) (string, error) {
	if !domain.ValidGitPath(repo.Path) || !domain.ValidGitOriginURL(repo.OriginURL) {
		return "", errors.New("invalid git repository config")
	}
	dir := filepath.Join(root, filepath.FromSlash(repo.Path))
	info, err := os.Lstat(dir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("stat repository dir: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			return "", fmt.Errorf("create repository parent: %w", err)
		}
		if _, stderr, err := g.hardened(ctx, "clone", "--origin", "origin", repo.OriginURL, dir); err != nil {
			return "", fmt.Errorf("git clone failed: %s", redactCredentials(strings.TrimSpace(stderr)))
		}
		return g.revParseHead(ctx, dir), nil
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", errors.New("repository path is not a directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("read repository dir: %w", err)
	}
	gitPath := filepath.Join(dir, ".git")
	gitInfo, gitErr := os.Lstat(gitPath)
	if gitErr != nil {
		if !errors.Is(gitErr, os.ErrNotExist) {
			return "", fmt.Errorf("stat repository .git: %w", gitErr)
		}
		if len(entries) != 0 {
			return "", errors.New("repository directory is not empty")
		}
		if _, stderr, err := g.hardened(ctx, "clone", "--origin", "origin", repo.OriginURL, dir); err != nil {
			return "", fmt.Errorf("git clone failed: %s", redactCredentials(strings.TrimSpace(stderr)))
		}
		return g.revParseHead(ctx, dir), nil
	}
	if gitInfo.Mode()&os.ModeSymlink != 0 || !gitInfo.IsDir() {
		return "", errors.New(".git must be a real directory")
	}
	out, _, err := g.run(ctx, dir, "remote", "get-url", "origin")
	if err != nil {
		if _, stderr, addErr := g.run(ctx, dir, "remote", "add", "origin", repo.OriginURL); addErr != nil {
			return "", fmt.Errorf("add git origin failed: %s", redactCredentials(strings.TrimSpace(stderr)))
		}
	} else if strings.TrimSpace(out) != repo.OriginURL {
		return "", errors.New("existing git origin does not match originUrl")
	}
	return g.revParseHead(ctx, dir), nil
}

func (g *GitOps) revParseHead(ctx context.Context, dir string) string {
	out, _, err := g.run(ctx, dir, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// Pull runs git pull --ff-only and returns changed uploads-relative paths from
// git diff --name-status when possible.
func (g *GitOps) Pull(ctx context.Context, root, repoPath string) (PullOutcome, error) {
	if !domain.ValidGitPath(repoPath) {
		return PullOutcome{}, errors.New("invalid repository path")
	}
	dir := filepath.Join(root, filepath.FromSlash(repoPath))
	oldOut, _, oldErr := g.run(ctx, dir, "rev-parse", "--verify", "HEAD")
	oldHead := ""
	if oldErr == nil {
		oldHead = strings.TrimSpace(oldOut)
	}
	if _, stderr, err := g.run(ctx, dir, "pull", "--ff-only", "--no-rebase"); err != nil {
		return PullOutcome{}, fmt.Errorf("git pull failed: %s", redactCredentials(strings.TrimSpace(stderr)))
	}
	head, _, err := g.run(ctx, dir, "rev-parse", "HEAD")
	if err != nil {
		return PullOutcome{}, fmt.Errorf("git rev-parse failed: %w", err)
	}
	head = strings.TrimSpace(head)
	outcome := PullOutcome{Head: head, DiffOK: true}
	if oldHead == "" || oldHead == head {
		return outcome, nil
	}
	diffOut, _, diffErr := g.run(ctx, dir, "diff", "--name-status", "-z", "-M", oldHead, head)
	if diffErr != nil {
		outcome.DiffOK = false
		return outcome, nil
	}
	paths, deleted, err := parseNameStatusDetailed(diffOut)
	if err != nil {
		outcome.DiffOK = false
		return outcome, nil
	}
	for _, rel := range paths {
		full := repoPath + "/" + rel
		if !domain.ValidGitPath(full) || domain.IsSensitiveUploadPath(full) {
			continue
		}
		outcome.Changed = append(outcome.Changed, full)
	}
	for _, rel := range deleted {
		full := repoPath + "/" + rel
		if !domain.ValidGitPath(full) || domain.IsSensitiveUploadPath(full) {
			continue
		}
		outcome.Deleted = append(outcome.Deleted, full)
	}
	return outcome, nil
}

func parseNameStatus(raw string) ([]string, error) {
	if raw == "" {
		return nil, nil
	}
	tokens := strings.Split(raw, "\x00")
	if len(tokens) > 0 && tokens[len(tokens)-1] == "" {
		tokens = tokens[:len(tokens)-1]
	}
	paths := make([]string, 0, len(tokens))
	for i := 0; i < len(tokens); {
		status := tokens[i]
		i++
		if status == "" {
			return nil, errors.New("empty git diff status")
		}
		letter := status[0]
		if letter == 'R' || letter == 'C' {
			if i+1 >= len(tokens) {
				return nil, errors.New("truncated git rename status")
			}
			oldPath, newPath := tokens[i], tokens[i+1]
			i += 2
			if oldPath == "" || newPath == "" {
				return nil, errors.New("empty git diff path")
			}
			paths = append(paths, oldPath, newPath)
			continue
		}
		if i >= len(tokens) || tokens[i] == "" {
			return nil, errors.New("truncated git diff status")
		}
		paths = append(paths, tokens[i])
		i++
	}
	return paths, nil
}

func parseNameStatusDetailed(raw string) (changed, deleted []string, err error) {
	if raw == "" {
		return nil, nil, nil
	}
	tokens := strings.Split(raw, "\x00")
	if len(tokens) > 0 && tokens[len(tokens)-1] == "" {
		tokens = tokens[:len(tokens)-1]
	}
	for i := 0; i < len(tokens); {
		status := tokens[i]
		i++
		if status == "" {
			return nil, nil, errors.New("empty git diff status")
		}
		letter := status[0]
		if letter == 'R' || letter == 'C' {
			if i+1 >= len(tokens) {
				return nil, nil, errors.New("truncated git rename status")
			}
			oldPath, newPath := tokens[i], tokens[i+1]
			i += 2
			if oldPath == "" || newPath == "" {
				return nil, nil, errors.New("empty git diff path")
			}
			deleted = append(deleted, oldPath)
			changed = append(changed, newPath)
			continue
		}
		if i >= len(tokens) || tokens[i] == "" {
			return nil, nil, errors.New("truncated git diff status")
		}
		if letter == 'D' {
			deleted = append(deleted, tokens[i])
		} else {
			changed = append(changed, tokens[i])
		}
		i++
	}
	return changed, deleted, nil
}

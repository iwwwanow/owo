package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

type fakeWatchHandle struct {
	closed bool
}

func (h *fakeWatchHandle) Close() error {
	h.closed = true
	return nil
}

type workerClock struct {
	now time.Time
}

func (c *workerClock) Now() time.Time          { return c.now }
func (c *workerClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

type fakeWorkerCore struct {
	mu       sync.Mutex
	repos    []domain.GitRepositoryConfig
	listErr  error
	syncErr  error
	syncSeen [][]domain.GitRepositoryState
	syncFn   func([]domain.GitRepositoryState) error
	commands []domain.GitPullCommand
	claimErr error
	complete []domain.GitPullResult
	compErr  error
	report   []string
	repErr   error
	claims   int
}

func (f *fakeWorkerCore) ListGitRepositories(context.Context) ([]domain.GitRepositoryConfig, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return append([]domain.GitRepositoryConfig(nil), f.repos...), nil
}

func (f *fakeWorkerCore) SyncGitRepositories(_ context.Context, states []domain.GitRepositoryState) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.syncFn != nil {
		if err := f.syncFn(states); err != nil {
			return err
		}
	}
	if f.syncErr != nil {
		return f.syncErr
	}
	f.syncSeen = append(f.syncSeen, append([]domain.GitRepositoryState(nil), states...))
	return nil
}

func (f *fakeWorkerCore) ClaimGitPulls(context.Context, uint32) ([]domain.GitPullCommand, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.claims++
	if f.claimErr != nil {
		return nil, f.claimErr
	}
	out := f.commands
	f.commands = nil
	return out, nil
}

func (f *fakeWorkerCore) CompleteGitPull(_ context.Context, result domain.GitPullResult) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.complete = append(f.complete, result)
	return f.compErr
}

func (f *fakeWorkerCore) ReportResourceChanges(_ context.Context, _ string, paths []string) (uint32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.repErr != nil {
		return 0, f.repErr
	}
	f.report = append(f.report, paths...)
	return uint32(len(paths)), nil
}

func (f *fakeWorkerCore) ReportResourceDeletes(_ context.Context, _ string, paths []string) (uint32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.repErr != nil {
		return 0, f.repErr
	}
	f.report = append(f.report, paths...)
	return uint32(len(paths)), nil
}

func gitWorkerFakeRunner(fn func(args []string) (string, string, error)) *fakeGitRunner {
	return &fakeGitRunner{fn: fn}
}

// ensureExistingRunner emulates an already cloned repo with matching origin.
func ensureExistingRunner(origin string) *fakeGitRunner {
	return gitWorkerFakeRunner(func(args []string) (string, string, error) {
		if containsArg(args, "get-url") {
			return origin + "\n", "", nil
		}
		if containsArg(args, "rev-parse") {
			return "head\n", "", nil
		}
		if containsArg(args, "pull") {
			return "", "", nil
		}
		if containsArg(args, "diff") {
			return "", "", nil
		}
		return "", "", nil
	})
}

func prepareRepoDir(t *testing.T, root, repo string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestNewGitWorkerDefaults(t *testing.T) {
	w := NewGitWorker(GitWorkerOptions{})
	if w.logger == nil || w.clock == nil || w.scanInterval != 15*time.Minute || w.pollInterval != 2*time.Second ||
		w.watchDebounce != time.Second || w.pullTimeout != 2*time.Minute || w.backoffMin != 5*time.Minute ||
		w.backoffMax != time.Hour || w.git == nil || w.newWatcher == nil || w.openStore == nil {
		t.Fatalf("defaults = %+v", w)
	}
	w2 := NewGitWorker(GitWorkerOptions{
		ScanInterval:  time.Millisecond,
		PollInterval:  time.Millisecond,
		WatchDebounce: time.Millisecond,
		PullTimeout:   time.Millisecond,
		BackoffMin:    10 * time.Millisecond,
		BackoffMax:    time.Millisecond,
		Logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		Clock:         time.Now,
	})
	if w2.backoffMax != 10*time.Millisecond {
		t.Fatalf("backoff max clamp = %v", w2.backoffMax)
	}
}

func TestGitWorkerFeatureActive(t *testing.T) {
	w := NewGitWorker(GitWorkerOptions{Logger: discardLogger()})
	if w.featureActive(context.Background()) {
		t.Fatal("nil features must be inactive")
	}
	w.features = featureSourceFunc(func(string) (domain.FeatureStatus, bool, error) {
		return domain.FeatureStatus{}, false, errors.New("down")
	})
	if w.featureActive(context.Background()) {
		t.Fatal("status error must be inactive")
	}
	w.features = featureSourceFunc(func(string) (domain.FeatureStatus, bool, error) {
		return domain.FeatureStatus{}, false, nil
	})
	if w.featureActive(context.Background()) {
		t.Fatal("missing feature must be inactive")
	}
	w.features = featureSourceFunc(func(string) (domain.FeatureStatus, bool, error) {
		return domain.FeatureStatus{State: domain.FeatureStateInactive}, true, nil
	})
	if w.featureActive(context.Background()) {
		t.Fatal("inactive feature must be false")
	}
	w.features = activeFeatures()
	if !w.featureActive(context.Background()) {
		t.Fatal("active feature must be true")
	}
}

func TestGitWorkerScanAllLifecycle(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	prepareRepoDir(t, root, "repo")
	writeRepoFile(t, root, "repo/a.txt", "one")
	clock := &workerClock{now: time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)}
	core := &fakeWorkerCore{repos: []domain.GitRepositoryConfig{{Path: "repo", OriginURL: "https://example.test/r.git"}}}
	watcherHandle := &fakeWatchHandle{}
	watcherCalls := 0
	w := NewGitWorker(GitWorkerOptions{
		Core:       core,
		Features:   activeFeatures(),
		Root:       root,
		DBPath:     filepath.Join(t.TempDir(), "worker.db"),
		Clock:      clock.Now,
		Logger:     discardLogger(),
		Git:        NewGitOps(ensureExistingRunner("https://example.test/r.git")),
		NewWatcher: nil,
	})
	// Default watcher would watch real dirs; override with fake.
	w.newWatcher = func(dirs []string, onDirty func(), onFull func()) (WatchHandle, error) {
		watcherCalls++
		if watcherCalls == 1 {
			return nil, errors.New("watch fail")
		}
		return watcherHandle, nil
	}
	w.scanAll(ctx)
	if !watcherHandle.closed && watcherCalls != 1 {
		t.Fatal("first watcher creation should fail without handle")
	}
	w.scanAll(ctx)
	if w.watcher == nil || len(core.syncSeen) != 2 {
		t.Fatalf("scanAll setup: watcher=%v sync=%d", w.watcher, len(core.syncSeen))
	}
	if core.syncSeen[0][0].Head != "head" {
		t.Fatalf("states = %+v", core.syncSeen[0])
	}
	// Second scan with same dirs keeps watcher; modify file emits event.
	writeRepoFile(t, root, "repo/a.txt", "two")
	w.scanAll(ctx)
	if !contains(core.report, "repo/a.txt") {
		t.Fatalf("report = %v", core.report)
	}
	if watcherHandle.closed {
		t.Fatal("unchanged dirs should keep watcher")
	}
	// Change dirs recreates watcher and closes old.
	prepareRepoDir(t, root, "repo2")
	core.repos = append(core.repos, domain.GitRepositoryConfig{Path: "repo2", OriginURL: "https://example.test/r2.git"})
	w.scanAll(ctx)
	if !watcherHandle.closed || watcherCalls != 3 {
		t.Fatalf("watcher refresh: closed=%v calls=%d", watcherHandle.closed, watcherCalls)
	}
	// Removing repo deletes local state and syncs remaining.
	core.repos = core.repos[:1]
	w.scanAll(ctx)
	if _, ok := w.states["repo2"]; ok {
		t.Fatal("removed repo state not cleaned")
	}
	// Report and sync errors are logged and do not abort.
	core.repErr = errors.New("report fail")
	writeRepoFile(t, root, "repo/a.txt", "three")
	core.syncErr = errors.New("sync fail")
	w.scanAll(ctx)
	core.repErr = nil
	core.syncErr = nil
	// Empty paths report branch.
	w.reportChanges(ctx, nil)
}

func TestGitWorkerScanAllErrorsAndRetry(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	clock := &workerClock{now: time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)}
	// Inactive feature skips everything.
	inactive := NewGitWorker(GitWorkerOptions{Features: featureSourceFunc(func(string) (domain.FeatureStatus, bool, error) {
		return domain.FeatureStatus{State: domain.FeatureStateInactive}, true, nil
	}), Logger: discardLogger()})
	inactive.scanAll(ctx)

	// OpenStore error.
	core := &fakeWorkerCore{repos: []domain.GitRepositoryConfig{{Path: "repo", OriginURL: "https://example.test/r.git"}}}
	openErr := NewGitWorker(GitWorkerOptions{
		Core:      core,
		Features:  activeFeatures(),
		Root:      root,
		DBPath:    "unused",
		Logger:    discardLogger(),
		OpenStore: func(string) (*SnapshotStore, error) { return nil, errors.New("open fail") },
	})
	openErr.scanAll(ctx)

	// Nil core.
	nilCore := NewGitWorker(GitWorkerOptions{
		Features:  activeFeatures(),
		Root:      root,
		DBPath:    filepath.Join(t.TempDir(), "w.db"),
		Logger:    discardLogger(),
		OpenStore: OpenSnapshotStore,
		NewWatcher: func([]string, func(), func()) (WatchHandle, error) {
			return &fakeWatchHandle{}, nil
		},
	})
	nilCore.scanAll(ctx)

	// List error.
	listErrWorker := NewGitWorker(GitWorkerOptions{
		Core:      &fakeWorkerCore{listErr: errors.New("list fail")},
		Features:  activeFeatures(),
		Root:      root,
		DBPath:    filepath.Join(t.TempDir(), "w.db"),
		Logger:    discardLogger(),
		OpenStore: OpenSnapshotStore,
	})
	listErrWorker.scanAll(ctx)

	// Init error sets backoff and retries; then success clears error.
	prepareRepoDir(t, root, "retry")
	failRunner := gitWorkerFakeRunner(func(args []string) (string, string, error) {
		if containsArg(args, "get-url") {
			return "https://example.test/r.git\n", "", nil
		}
		if containsArg(args, "rev-parse") {
			return "head\n", "", nil
		}
		return "", "", nil
	})
	_ = failRunner
	// Remove repo dir so Ensure fails with non-empty? Use nonexistent parent file to fail Ensure.
	writeRepoFile(t, root, "blocker", "x")
	coreRetry := &fakeWorkerCore{repos: []domain.GitRepositoryConfig{
		{Path: "blocker/repo", OriginURL: "https://example.test/r.git"},
	}}
	clock.Advance(10 * time.Minute)
	retryWorker := NewGitWorker(GitWorkerOptions{
		Core:       coreRetry,
		Features:   activeFeatures(),
		Root:       root,
		DBPath:     filepath.Join(t.TempDir(), "w.db"),
		Clock:      clock.Now,
		BackoffMin: time.Minute,
		BackoffMax: time.Hour,
		Logger:     discardLogger(),
		OpenStore:  OpenSnapshotStore,
		NewWatcher: func([]string, func(), func()) (WatchHandle, error) {
			return &fakeWatchHandle{}, nil
		},
	})
	retryWorker.scanAll(ctx)
	if state := retryWorker.states["blocker/repo"]; state.Error != "git pull failed" {
		t.Fatalf("init error state = %+v", state)
	}
	if len(coreRetry.syncSeen) != 1 || coreRetry.syncSeen[0][0].Error != "git pull failed" {
		t.Fatalf("sync after init error = %+v", coreRetry.syncSeen)
	}
	// Still in backoff: Ensure not attempted and state preserved.
	coreRetry.repos = []domain.GitRepositoryConfig{{Path: "repo", OriginURL: "https://example.test/r.git"}}
	// Switch to a valid repo that fails Ensure due to origin mismatch? Use instant fake success.
	prepareRepoDir(t, root, "good")
	retryWorker.git = NewGitOps(ensureExistingRunner("https://example.test/good.git"))
	coreRetry.repos = []domain.GitRepositoryConfig{{Path: "good", OriginURL: "https://example.test/good.git"}}
	retryWorker.states["good"] = domain.GitRepositoryState{Path: "good", OriginURL: "https://example.test/good.git", Error: "old error"}
	retryWorker.retries["good"] = retryState{failures: 1, retryAt: clock.Now().Add(time.Hour)}
	retryWorker.scanAll(ctx)
	if retryWorker.states["good"].Error != "old error" {
		t.Fatalf("backoff skip state = %+v", retryWorker.states["good"])
	}
	clock.Advance(2 * time.Hour)
	retryWorker.scanAll(ctx)
	if retryWorker.states["good"].Error != "" {
		t.Fatalf("recovered error state = %+v", retryWorker.states["good"])
	}

	// Scan error branch: Ensure fake success but no directory for scanner.
	missingScanRunner := gitWorkerFakeRunner(func(args []string) (string, string, error) {
		if containsArg(args, "clone") {
			return "", "", nil
		}
		if containsArg(args, "rev-parse") {
			return "head\n", "", nil
		}
		return "", "", nil
	})
	coreScanErr := &fakeWorkerCore{repos: []domain.GitRepositoryConfig{{Path: "notthere", OriginURL: "https://example.test/r.git"}}}
	scanErrWorker := NewGitWorker(GitWorkerOptions{
		Core:       coreScanErr,
		Features:   activeFeatures(),
		Root:       root,
		DBPath:     filepath.Join(t.TempDir(), "w.db"),
		Clock:      clock.Now,
		Logger:     discardLogger(),
		Git:        NewGitOps(missingScanRunner),
		OpenStore:  OpenSnapshotStore,
		NewWatcher: func([]string, func(), func()) (WatchHandle, error) { return &fakeWatchHandle{}, nil },
	})
	scanErrWorker.scanAll(ctx)
}

func TestGitWorkerPollPulls(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	prepareRepoDir(t, root, "repo")
	writeRepoFile(t, root, "repo/a.txt", "one")
	clock := &workerClock{now: time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)}
	core := &fakeWorkerCore{commands: []domain.GitPullCommand{{ID: "c1", Path: "repo", OriginURL: "https://example.test/r.git"}}}
	runner := &fakeGitRunner{fn: func(args []string) (string, string, error) {
		if containsArg(args, "rev-parse") {
			if containsArg(args, "--verify") {
				return "old\n", "", nil
			}
			return "new\n", "", nil
		}
		if containsArg(args, "pull") {
			return "", "", nil
		}
		if containsArg(args, "diff") {
			return "M\x00a.txt\x00", "", nil
		}
		return "", "", nil
	}}
	w := NewGitWorker(GitWorkerOptions{
		Core:       core,
		Features:   activeFeatures(),
		Root:       root,
		DBPath:     filepath.Join(t.TempDir(), "worker.db"),
		Clock:      clock.Now,
		Logger:     discardLogger(),
		Git:        NewGitOps(runner),
		OpenStore:  OpenSnapshotStore,
		NewWatcher: func([]string, func(), func()) (WatchHandle, error) { return &fakeWatchHandle{}, nil },
	})
	// Prepare initialized snapshot and state via scanAll.
	core.repos = []domain.GitRepositoryConfig{{Path: "repo", OriginURL: "https://example.test/r.git"}}
	w.git = NewGitOps(ensureExistingRunner("https://example.test/r.git"))
	w.scanAll(ctx)
	w.git = NewGitOps(runner)
	// Modify file so suppressed scan sees it, but diff path is reported.
	writeRepoFile(t, root, "repo/a.txt", "two")
	writeRepoFile(t, root, "repo/external.txt", "ext")
	w.pollPulls(ctx)
	if len(core.complete) != 1 || !core.complete[0].Success || core.complete[0].Head != "new" {
		t.Fatalf("complete = %+v", core.complete)
	}
	if !contains(core.report, "repo/a.txt") {
		t.Fatalf("diff path not reported: %v", core.report)
	}
	if !contains(core.report, "repo/external.txt") {
		t.Fatalf("external change not reported: %v", core.report)
	}

	// Pull failure path + Complete error + dirty notification.
	core.commands = []domain.GitPullCommand{{ID: "c2", Path: "repo", OriginURL: ""}}
	w.states["repo"] = domain.GitRepositoryState{Path: "repo"}
	w.git = NewGitOps(gitWorkerFakeRunner(func(args []string) (string, string, error) {
		if containsArg(args, "pull") {
			return "", "fatal https://user:pass@example.test/x", errors.New("pull failed")
		}
		if containsArg(args, "rev-parse") {
			return "old\n", "", nil
		}
		return "", "", nil
	}))
	core.compErr = errors.New("complete fail")
	// Fill dirty channel to exercise notifyDirty default branch.
	w.notifyDirty()
	w.pollPulls(ctx)
	if len(core.complete) != 2 || core.complete[1].Success || core.complete[1].Error != "git pull failed" {
		t.Fatalf("failure complete = %+v", core.complete)
	}
	if w.states["repo"].Error != "git pull failed" {
		t.Fatalf("failure state = %+v", w.states["repo"])
	}
	core.compErr = nil

	// Diff empty -> normal scan branch; no snapshot change yields no events.
	core.commands = []domain.GitPullCommand{{ID: "c3", Path: "repo"}}
	noopRunner := gitWorkerFakeRunner(func(args []string) (string, string, error) {
		if containsArg(args, "rev-parse") {
			if containsArg(args, "--verify") {
				return "same\n", "", nil
			}
			return "same\n", "", nil
		}
		if containsArg(args, "pull") {
			return "", "", nil
		}
		return "", "", nil
	})
	w.states["repo"] = domain.GitRepositoryState{Path: "repo", OriginURL: "https://example.test/r.git", Error: "old"}
	w.git = NewGitOps(noopRunner)
	w.pollPulls(ctx)
	if len(core.complete) != 3 || !core.complete[2].Success {
		t.Fatalf("noop complete = %+v", core.complete)
	}

	// Diff command error -> DiffOK false normal scan branch.
	core.commands = []domain.GitPullCommand{{ID: "c4", Path: "repo"}}
	diffErrRunner := gitWorkerFakeRunner(func(args []string) (string, string, error) {
		if containsArg(args, "rev-parse") {
			if containsArg(args, "--verify") {
				return "old\n", "", nil
			}
			return "new\n", "", nil
		}
		if containsArg(args, "pull") {
			return "", "", nil
		}
		if containsArg(args, "diff") {
			return "", "diff error", errors.New("diff failed")
		}
		return "", "", nil
	})
	w.git = NewGitOps(diffErrRunner)
	w.pollPulls(ctx)
	if len(core.complete) != 4 || !core.complete[3].Success {
		t.Fatalf("diff error complete = %+v", core.complete)
	}

	// Error branches: inactive feature, open store error, nil core, claim error.
	inactiveFeatures := featureSourceFunc(func(string) (domain.FeatureStatus, bool, error) {
		return domain.FeatureStatus{State: domain.FeatureStateInactive}, true, nil
	})
	inactive := NewGitWorker(GitWorkerOptions{Features: inactiveFeatures, Logger: discardLogger()})
	inactive.pollPulls(ctx)
	openErr := NewGitWorker(GitWorkerOptions{
		Features:  activeFeatures(),
		Logger:    discardLogger(),
		OpenStore: func(string) (*SnapshotStore, error) { return nil, errors.New("open fail") },
	})
	openErr.pollPulls(ctx)
	nilCore := NewGitWorker(GitWorkerOptions{
		Features:  activeFeatures(),
		Logger:    discardLogger(),
		DBPath:    filepath.Join(t.TempDir(), "w.db"),
		OpenStore: OpenSnapshotStore,
	})
	nilCore.pollPulls(ctx)
	claimErr := NewGitWorker(GitWorkerOptions{
		Core:      &fakeWorkerCore{claimErr: errors.New("claim fail")},
		Features:  activeFeatures(),
		Logger:    discardLogger(),
		DBPath:    filepath.Join(t.TempDir(), "w.db"),
		OpenStore: OpenSnapshotStore,
	})
	claimErr.pollPulls(ctx)
}

func TestGitWorkerPullChangeBranches(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	prepareRepoDir(t, root, "repo")
	writeRepoFile(t, root, "repo/a.txt", "one")
	core := &fakeWorkerCore{}
	w := NewGitWorker(GitWorkerOptions{
		Core:       core,
		Features:   activeFeatures(),
		Root:       root,
		DBPath:     filepath.Join(t.TempDir(), "worker.db"),
		Logger:     discardLogger(),
		OpenStore:  OpenSnapshotStore,
		NewWatcher: func([]string, func(), func()) (WatchHandle, error) { return &fakeWatchHandle{}, nil },
	})
	if err := w.ensureStore(); err != nil {
		t.Fatal(err)
	}
	// Pull changed path without baseline: baseline scan only, no diff events.
	w.states["repo"] = domain.GitRepositoryState{Path: "repo", OriginURL: "https://example.test/r.git"}
	w.git = NewGitOps(gitWorkerFakeRunner(func(args []string) (string, string, error) {
		if containsArg(args, "rev-parse") {
			if containsArg(args, "--verify") {
				return "old\n", "", nil
			}
			return "new\n", "", nil
		}
		if containsArg(args, "diff") {
			return "M\x00a.txt\x00", "", nil
		}
		return "", "", nil
	}))
	w.pullOne(ctx, domain.GitPullCommand{ID: "c1", Path: "repo"})
	if len(core.report) != 0 {
		t.Fatalf("unexpected baseline events: %v", core.report)
	}
	if len(core.complete) != 1 || !core.complete[0].Success {
		t.Fatalf("complete = %+v", core.complete)
	}
	// Initialized error branch: break meta table so scanner.Initialized errors.
	if _, err := w.store.db.Exec(`DROP TABLE meta`); err != nil {
		t.Fatal(err)
	}
	writeRepoFile(t, root, "repo/b.txt", "new")
	w.states["repo"] = domain.GitRepositoryState{Path: "repo", OriginURL: "https://example.test/r.git"}
	w.pullOne(ctx, domain.GitPullCommand{ID: "c2", Path: "repo"})
	// Scan error after pull branch: remove repo dir.
	_ = os.RemoveAll(filepath.Join(root, "repo"))
	w.states["repo"] = domain.GitRepositoryState{Path: "repo"}
	w.pullOne(ctx, domain.GitPullCommand{ID: "c3", Path: "repo"})
	// Missing state and normal-scan error branch.
	w.git = NewGitOps(gitWorkerFakeRunner(func(args []string) (string, string, error) {
		if containsArg(args, "rev-parse") {
			return "same\n", "", nil
		}
		if containsArg(args, "pull") {
			return "", "", nil
		}
		return "", "", nil
	}))
	w.pullOne(ctx, domain.GitPullCommand{ID: "c4", Path: "missing", OriginURL: "https://example.test/m.git"})
}

func TestGitWorkerRunDebounceResetAndPollTick(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	core := &fakeWorkerCore{}
	w := NewGitWorker(GitWorkerOptions{
		Core:          core,
		Features:      activeFeatures(),
		Root:          t.TempDir(),
		DBPath:        filepath.Join(t.TempDir(), "worker.db"),
		ScanInterval:  time.Hour,
		PollInterval:  time.Millisecond,
		WatchDebounce: time.Hour,
		Logger:        discardLogger(),
		OpenStore:     OpenSnapshotStore,
		NewWatcher:    func([]string, func(), func()) (WatchHandle, error) { return &fakeWatchHandle{}, nil },
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	// First dirty starts the debounce timer; second resets it.
	w.dirtyCh <- struct{}{}
	waitFor(t, func() bool { return len(w.dirtyCh) == 0 })
	w.dirtyCh <- struct{}{}
	waitFor(t, func() bool { return len(w.dirtyCh) == 0 })
	waitFor(t, func() bool {
		core.mu.Lock()
		defer core.mu.Unlock()
		return core.claims > 0
	})
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop")
	}
}

func TestGitWorkerRunLoopAndHelpers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	root := t.TempDir()
	prepareRepoDir(t, root, "repo")
	core := &fakeWorkerCore{repos: []domain.GitRepositoryConfig{{Path: "repo", OriginURL: "https://example.test/r.git"}}}
	var dirtyFn, fullFn func()
	var mu sync.Mutex
	handle := &fakeWatchHandle{}
	w := NewGitWorker(GitWorkerOptions{
		Core:          core,
		Features:      activeFeatures(),
		Root:          root,
		DBPath:        filepath.Join(t.TempDir(), "worker.db"),
		ScanInterval:  time.Millisecond,
		PollInterval:  time.Hour,
		WatchDebounce: time.Millisecond,
		Logger:        discardLogger(),
		Git:           NewGitOps(ensureExistingRunner("https://example.test/r.git")),
		OpenStore:     OpenSnapshotStore,
		NewWatcher: func(dirs []string, onDirty func(), onFull func()) (WatchHandle, error) {
			mu.Lock()
			dirtyFn, fullFn = onDirty, onFull
			mu.Unlock()
			return handle, nil
		},
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	waitFor(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return dirtyFn != nil
	})
	mu.Lock()
	onDirty, onFull := dirtyFn, fullFn
	mu.Unlock()
	// Trigger dirty twice to exercise debounce reset, then full rescan.
	onDirty()
	onDirty()
	onFull()
	onFull()
	w.notifyFull()
	w.notifyDirty()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop")
	}
	if !handle.closed {
		t.Fatal("watcher not closed on cleanup")
	}
	// Canceled context returns and nil cleanup fields.
	w2 := NewGitWorker(GitWorkerOptions{
		Features:  activeFeatures(),
		Logger:    discardLogger(),
		DBPath:    filepath.Join(t.TempDir(), "w2.db"),
		OpenStore: OpenSnapshotStore,
	})
	canceled, stop := context.WithCancel(context.Background())
	stop()
	w2.Run(canceled)
	// refreshWatcher nil factory branch.
	w2.newWatcher = nil
	w2.refreshWatcher(nil)
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("condition not reached")
}

func TestGitWorkerBackoffAndNotify(t *testing.T) {
	w := NewGitWorker(GitWorkerOptions{BackoffMin: time.Minute, BackoffMax: 10 * time.Minute, Logger: discardLogger()})
	cases := []struct {
		failures int
		want     time.Duration
	}{
		{0, 0}, {1, time.Minute}, {2, 2 * time.Minute}, {10, 10 * time.Minute},
	}
	for _, tc := range cases {
		if got := w.backoff(tc.failures); got != tc.want {
			t.Errorf("backoff(%d) = %v, want %v", tc.failures, got, tc.want)
		}
	}
	w.dirtyCh <- struct{}{}
	w.notifyDirty()
	<-w.dirtyCh
	w.fullCh <- struct{}{}
	w.notifyFull()
	<-w.fullCh
}

func TestSuppressionSet(t *testing.T) {
	got := suppressionSet([]string{"repo/dir/file.txt", "repo/top.txt"}, "repo")
	for _, want := range []string{"repo/dir/file.txt", "repo/dir", "repo/top.txt"} {
		if !got[want] {
			t.Errorf("suppressionSet missing %q: %v", want, got)
		}
	}
	if got["repo"] {
		t.Errorf("suppressionSet unexpectedly suppressed repo root: %v", got)
	}
}

func TestGitWorkerReportAndHelperBranches(t *testing.T) {
	ctx := context.Background()
	core := &fakeWorkerCore{repErr: errors.New("report fail")}
	w := NewGitWorker(GitWorkerOptions{Core: core, Logger: discardLogger()})
	w.reportChanges(ctx, []string{"repo/a"})
	if got := w.backoff(0); got != 0 {
		t.Fatalf("backoff(0) = %v", got)
	}
	if !reflect.DeepEqual(strings.Fields("a b"), []string{"a", "b"}) {
		t.Fatal("unreachable")
	}
	// cleanup with no resources.
	w.cleanup()
}

func TestGitWorkerRunRetriesInitialScanAfterInactive(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var calls int
	features := featureSourceFunc(func(string) (domain.FeatureStatus, bool, error) {
		calls++
		if calls == 1 {
			return domain.FeatureStatus{State: domain.FeatureStateInactive}, true, nil
		}
		return domain.FeatureStatus{State: domain.FeatureStateActive}, true, nil
	})
	core := &fakeWorkerCore{}
	w := NewGitWorker(GitWorkerOptions{
		Core:          core,
		Features:      features,
		Root:          t.TempDir(),
		DBPath:        filepath.Join(t.TempDir(), "worker.db"),
		ScanInterval:  time.Hour,
		PollInterval:  time.Millisecond,
		WatchDebounce: time.Hour,
		Logger:        discardLogger(),
		OpenStore:     OpenSnapshotStore,
		NewWatcher:    func([]string, func(), func()) (WatchHandle, error) { return &fakeWatchHandle{}, nil },
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	waitFor(t, func() bool {
		core.mu.Lock()
		defer core.mu.Unlock()
		return len(core.syncSeen) > 0
	})
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not stop")
	}
}

package worker

import (
	"context"
	"log/slog"
	"path"
	"strings"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

const gitEventSource = "git"

// GitCoreClient is the core surface used by the git worker.
type GitCoreClient interface {
	ListGitRepositories(ctx context.Context) ([]domain.GitRepositoryConfig, error)
	SyncGitRepositories(ctx context.Context, states []domain.GitRepositoryState) error
	ClaimGitPulls(ctx context.Context, limit uint32) ([]domain.GitPullCommand, error)
	CompleteGitPull(ctx context.Context, result domain.GitPullResult) error
	ReportResourceChanges(ctx context.Context, source string, paths []string) (uint32, error)
	ReportResourceDeletes(ctx context.Context, source string, paths []string) (uint32, error)
}

// GitWorkerOptions configures the git scanner and pull worker.
type GitWorkerOptions struct {
	Core          GitCoreClient
	Features      FeatureSource
	Root          string
	DBPath        string
	ScanInterval  time.Duration
	PollInterval  time.Duration
	WatchDebounce time.Duration
	PullTimeout   time.Duration
	BackoffMin    time.Duration
	BackoffMax    time.Duration
	Git           *GitOps
	NewWatcher    WatchFactory
	OpenStore     func(string) (*SnapshotStore, error)
	Clock         func() time.Time
	Logger        *slog.Logger
}

// GitWorker scans declared git repositories and processes queued pulls.
type GitWorker struct {
	core          GitCoreClient
	features      FeatureSource
	root          string
	dbPath        string
	scanInterval  time.Duration
	pollInterval  time.Duration
	watchDebounce time.Duration
	pullTimeout   time.Duration
	backoffMin    time.Duration
	backoffMax    time.Duration
	git           *GitOps
	newWatcher    WatchFactory
	openStore     func(string) (*SnapshotStore, error)
	clock         func() time.Time
	logger        *slog.Logger

	store      *SnapshotStore
	scanner    *Scanner
	states     map[string]domain.GitRepositoryState
	retries    map[string]retryState
	watcher    WatchHandle
	watchedKey string
	dirtyCh    chan struct{}
	fullCh     chan struct{}
}

type retryState struct {
	failures int
	retryAt  time.Time
}

// NewGitWorker creates a git worker with conservative defaults.
func NewGitWorker(opts GitWorkerOptions) *GitWorker {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	if opts.ScanInterval <= 0 {
		opts.ScanInterval = 15 * time.Minute
	}
	if opts.PollInterval <= 0 {
		opts.PollInterval = 2 * time.Second
	}
	if opts.WatchDebounce <= 0 {
		opts.WatchDebounce = time.Second
	}
	if opts.PullTimeout <= 0 {
		opts.PullTimeout = 2 * time.Minute
	}
	if opts.BackoffMin <= 0 {
		opts.BackoffMin = 5 * time.Minute
	}
	if opts.BackoffMax <= 0 {
		opts.BackoffMax = time.Hour
	}
	if opts.BackoffMax < opts.BackoffMin {
		opts.BackoffMax = opts.BackoffMin
	}
	if opts.Git == nil {
		opts.Git = NewGitOps(nil)
	}
	if opts.NewWatcher == nil {
		opts.NewWatcher = newFSWatcher
	}
	if opts.OpenStore == nil {
		opts.OpenStore = OpenSnapshotStore
	}
	return &GitWorker{
		core:          opts.Core,
		features:      opts.Features,
		root:          opts.Root,
		dbPath:        opts.DBPath,
		scanInterval:  opts.ScanInterval,
		pollInterval:  opts.PollInterval,
		watchDebounce: opts.WatchDebounce,
		pullTimeout:   opts.PullTimeout,
		backoffMin:    opts.BackoffMin,
		backoffMax:    opts.BackoffMax,
		git:           opts.Git,
		newWatcher:    opts.NewWatcher,
		openStore:     opts.OpenStore,
		clock:         opts.Clock,
		logger:        opts.Logger,
		states:        make(map[string]domain.GitRepositoryState),
		retries:       make(map[string]retryState),
		dirtyCh:       make(chan struct{}, 1),
		fullCh:        make(chan struct{}, 1),
	}
}

func (w *GitWorker) notifyDirty() {
	select {
	case w.dirtyCh <- struct{}{}:
	default:
	}
}

func (w *GitWorker) notifyFull() {
	select {
	case w.fullCh <- struct{}{}:
	default:
	}
}

// Run serves periodic scans, debounced watcher rescans and pull polling until
// ctx is canceled.
func (w *GitWorker) Run(ctx context.Context) {
	scanTicker := time.NewTicker(w.scanInterval)
	defer scanTicker.Stop()
	pollTicker := time.NewTicker(w.pollInterval)
	defer pollTicker.Stop()
	var debounce *time.Timer
	var debounceC <-chan time.Time
	defer func() {
		if debounce != nil {
			debounce.Stop()
		}
	}()
	if ctx.Err() != nil {
		return
	}
	scanReady := w.scanAll(ctx)
	for {
		select {
		case <-ctx.Done():
			w.cleanup()
			return
		case <-scanTicker.C:
			scanReady = w.scanAll(ctx)
		case <-w.fullCh:
			scanReady = w.scanAll(ctx)
		case <-w.dirtyCh:
			if debounce != nil {
				debounce.Stop()
			}
			debounce = time.NewTimer(w.watchDebounce)
			debounceC = debounce.C
		case <-debounceC:
			if debounce != nil {
				debounce.Stop()
				debounce = nil
			}
			debounceC = nil
			scanReady = w.scanAll(ctx)
		case <-pollTicker.C:
			if !scanReady {
				scanReady = w.scanAll(ctx)
			}
			w.pollPulls(ctx)
		}
	}
}

func (w *GitWorker) cleanup() {
	if w.watcher != nil {
		_ = w.watcher.Close()
		w.watcher = nil
		w.watchedKey = ""
	}
	if w.store != nil {
		_ = w.store.Close()
		w.store = nil
		w.scanner = nil
	}
}

func (w *GitWorker) featureActive(ctx context.Context) bool {
	if w.features == nil {
		return false
	}
	status, ok, err := w.features.FeatureStatus(ctx, domain.FeatureWorkerGit)
	if err != nil {
		w.logger.Warn("worker git feature status unavailable", "error", err)
		return false
	}
	if !ok || status.State != domain.FeatureStateActive {
		reason := status.Reason
		if !ok || reason == "" {
			reason = "feature inactive"
		}
		w.logger.Info("worker git skipped", "reason", reason)
		return false
	}
	return true
}

func (w *GitWorker) ensureStore() error {
	if w.store != nil {
		return nil
	}
	store, err := w.openStore(w.dbPath)
	if err != nil {
		return err
	}
	w.store = store
	w.scanner = NewScanner(w.root, store)
	return nil
}

func (w *GitWorker) refreshWatcher(repoPaths []string) {
	if w.newWatcher == nil {
		return
	}
	dirs := collectWatchDirs(w.root, repoPaths)
	key := strings.Join(dirs, "\x00")
	if w.watcher != nil && w.watchedKey == key {
		return
	}
	if w.watcher != nil {
		_ = w.watcher.Close()
		w.watcher = nil
	}
	handle, err := w.newWatcher(dirs, w.notifyDirty, w.notifyFull)
	if err != nil {
		w.logger.Warn("fs watcher unavailable", "error", err)
		w.watchedKey = ""
		return
	}
	w.watcher = handle
	w.watchedKey = key
}

func (w *GitWorker) scanAll(ctx context.Context) bool {
	if !w.featureActive(ctx) {
		return false
	}
	if err := w.ensureStore(); err != nil {
		w.logger.Warn("open worker snapshot db failed", "error", err)
		return false
	}
	if w.core == nil {
		return false
	}
	repos, err := w.core.ListGitRepositories(ctx)
	if err != nil {
		w.logger.Warn("list git repositories failed", "error", err)
		return false
	}
	paths := make([]string, 0, len(repos))
	configured := make(map[string]struct{}, len(repos))
	for _, repo := range repos {
		paths = append(paths, repo.Path)
		configured[repo.Path] = struct{}{}
	}
	w.refreshWatcher(paths)

	now := w.clock()
	states := make([]domain.GitRepositoryState, 0, len(repos))
	for _, repo := range repos {
		state := w.states[repo.Path]
		state.Path = repo.Path
		state.OriginURL = repo.OriginURL
		retry := w.retries[repo.Path]
		if !retry.retryAt.IsZero() && now.Before(retry.retryAt) {
			states = append(states, state)
			continue
		}
		attemptCtx, cancel := context.WithTimeout(ctx, w.pullTimeout)
		head, err := w.git.EnsureRepo(attemptCtx, w.root, repo)
		cancel()
		if err != nil {
			state.Error = "git pull failed"
			retry.failures++
			retry.retryAt = now.Add(w.backoff(retry.failures))
			w.logger.Warn("git repository init failed", "path", repo.Path, "error", redactCredentials(err.Error()))
			w.states[repo.Path] = state
			w.retries[repo.Path] = retry
			states = append(states, state)
			continue
		}
		if retry.failures > 0 {
			state.Error = ""
		}
		state.Head = head
		w.retries[repo.Path] = retryState{}
		w.states[repo.Path] = state
		changes, scanErr := w.scanner.ScanRepo(ctx, repo.Path, nil)
		if scanErr != nil {
			w.logger.Warn("scan repository failed", "path", repo.Path, "error", scanErr.Error())
		} else {
			w.reportChanges(ctx, changes)
		}
		states = append(states, w.states[repo.Path])
	}
	for path := range w.states {
		if _, ok := configured[path]; !ok {
			delete(w.states, path)
			delete(w.retries, path)
		}
	}
	if err := w.core.SyncGitRepositories(ctx, states); err != nil {
		w.logger.Warn("sync git repositories failed", "error", err)
	}
	return true
}
func (w *GitWorker) reportChanges(ctx context.Context, paths []string) {
	if len(paths) == 0 || w.core == nil {
		return
	}
	if _, err := w.core.ReportResourceChanges(ctx, gitEventSource, paths); err != nil {
		w.logger.Warn("report resource changes failed", "error", err)
	}
}

func (w *GitWorker) reportDeletes(ctx context.Context, paths []string) {
	if len(paths) == 0 || w.core == nil {
		return
	}
	if _, err := w.core.ReportResourceDeletes(ctx, gitEventSource, paths); err != nil {
		w.logger.Warn("report resource deletes failed", "error", err)
	}
}

func (w *GitWorker) pollPulls(ctx context.Context) {
	if !w.featureActive(ctx) {
		return
	}
	if err := w.ensureStore(); err != nil {
		w.logger.Warn("open worker snapshot db failed", "error", err)
		return
	}
	if w.core == nil {
		return
	}
	commands, err := w.core.ClaimGitPulls(ctx, 1)
	if err != nil {
		w.logger.Warn("claim git pulls failed", "error", err)
		return
	}
	for _, cmd := range commands {
		w.pullOne(ctx, cmd)
	}
}

func (w *GitWorker) pullOne(ctx context.Context, cmd domain.GitPullCommand) {
	state := w.states[cmd.Path]
	if state.Path == "" {
		state = domain.GitRepositoryState{Path: cmd.Path, OriginURL: cmd.OriginURL}
	} else if state.OriginURL == "" {
		state.OriginURL = cmd.OriginURL
	}
	attempted := w.clock()
	pullCtx, cancel := context.WithTimeout(ctx, w.pullTimeout)
	outcome, err := w.git.Pull(pullCtx, w.root, cmd.Path)
	cancel()
	now := w.clock()
	result := domain.GitPullResult{
		ID:          cmd.ID,
		Path:        cmd.Path,
		AttemptedAt: attempted,
		PulledAt:    now,
	}
	if err != nil {
		result.Error = "git pull failed"
		state.Error = "git pull failed"
		w.logger.Warn("git pull failed", "path", cmd.Path, "error", redactCredentials(err.Error()))
		w.notifyDirty()
	} else {
		result.Success = true
		result.Head = outcome.Head
		state.Error = ""
		state.Head = outcome.Head
		w.handlePullChanges(ctx, cmd.Path, outcome)
	}
	state.LastAttemptAt = attempted
	if result.Success {
		state.LastPullAt = now
	}
	w.states[cmd.Path] = state
	if w.core != nil {
		if err := w.core.CompleteGitPull(ctx, result); err != nil {
			w.logger.Warn("complete git pull failed", "error", err)
		}
	}
}

func (w *GitWorker) handlePullChanges(ctx context.Context, repoPath string, outcome PullOutcome) {
	if outcome.DiffOK && (len(outcome.Changed) > 0 || len(outcome.Deleted) > 0) {
		initialized, err := w.scanner.Initialized(ctx, repoPath)
		if err != nil {
			w.logger.Warn("read snapshot baseline failed", "path", repoPath, "error", err)
			initialized = false
		}
		if initialized {
			w.reportChanges(ctx, outcome.Changed)
			w.reportDeletes(ctx, outcome.Deleted)
		}
		all := append(append([]string{}, outcome.Changed...), outcome.Deleted...)
		suppress := suppressionSet(all, repoPath)
		changes, scanErr := w.scanner.ScanRepo(ctx, repoPath, suppress)
		if scanErr != nil {
			w.logger.Warn("scan repository after pull failed", "path", repoPath, "error", scanErr.Error())
			return
		}
		w.reportChanges(ctx, changes)
		return
	}
	changes, scanErr := w.scanner.ScanRepo(ctx, repoPath, nil)
	if scanErr != nil {
		w.logger.Warn("scan repository after pull failed", "path", repoPath, "error", scanErr.Error())
		return
	}
	w.reportChanges(ctx, changes)
}

func suppressionSet(paths []string, repoPath string) map[string]bool {
	suppress := make(map[string]bool, len(paths))
	for _, changed := range paths {
		suppress[changed] = true
		for dir := path.Dir(changed); dir != "." && dir != "/" && strings.HasPrefix(dir, repoPath+"/"); dir = path.Dir(dir) {
			suppress[dir] = true
		}
	}
	return suppress
}

func (w *GitWorker) backoff(failures int) time.Duration {
	if failures <= 0 {
		return 0
	}
	d := w.backoffMin
	for i := 1; i < failures; i++ {
		if d >= w.backoffMax/2 {
			return w.backoffMax
		}
		d *= 2
	}
	return d
}

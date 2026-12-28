// Package gitstate owns the in-memory git repository projections and pull
// command queue of the core service.
package gitstate

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrNotFound        = errors.New("not found")
)

// Options configures the git state store.
type Options struct {
	Clock      func() time.Time
	PullTTL    time.Duration
	BackoffMin time.Duration
	BackoffMax time.Duration
	ClaimLease time.Duration
}

// Repository is a projected repository state.
type Repository struct {
	Path          string
	OriginURL     string
	Head          string
	LastPullAt    time.Time
	LastAttemptAt time.Time
	Error         string
}

type repoState struct {
	Repository
	failures int
	retryAt  time.Time
}

type command struct {
	id           string
	path         string
	originURL    string
	claimedUntil time.Time
}

// Store is a concurrency-safe in-memory git state and command queue.
type Store struct {
	mu         sync.Mutex
	clock      func() time.Time
	pullTTL    time.Duration
	backoffMin time.Duration
	backoffMax time.Duration
	claimLease time.Duration
	repos      map[string]*repoState
	commands   map[string]*command
	pending    map[string]*command
	seq        uint64
}

// New creates a git state store with conservative defaults.
func New(opts Options) *Store {
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	if opts.PullTTL <= 0 {
		opts.PullTTL = 5 * time.Minute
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
	if opts.ClaimLease <= 0 {
		// Kept above the default worker pull timeout (2m) so a slow pull is not
		// reclaimed by another claim while still running.
		opts.ClaimLease = 5 * time.Minute
	}
	return &Store{
		clock:      opts.Clock,
		pullTTL:    opts.PullTTL,
		backoffMin: opts.BackoffMin,
		backoffMax: opts.BackoffMax,
		claimLease: opts.ClaimLease,
		repos:      make(map[string]*repoState),
		commands:   make(map[string]*command),
		pending:    make(map[string]*command),
	}
}

// SyncRepositories replaces the worker projection while preserving local
// retry/backoff state for surviving paths.
func (s *Store) SyncRepositories(states []domain.GitRepositoryState) error {
	validated := make(map[string]*repoState, len(states))
	for _, state := range states {
		if !domain.ValidGitPath(state.Path) || !domain.ValidGitOriginURL(state.OriginURL) {
			return fmt.Errorf("%w: invalid repository state", ErrInvalidArgument)
		}
		if _, exists := validated[state.Path]; exists {
			return fmt.Errorf("%w: duplicate repository %q", ErrInvalidArgument, state.Path)
		}
		validated[state.Path] = nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	next := make(map[string]*repoState, len(states))
	for _, state := range states {
		entry, ok := s.repos[state.Path]
		if !ok {
			entry = &repoState{}
		}
		entry.Repository = Repository{
			Path:          state.Path,
			OriginURL:     state.OriginURL,
			Head:          state.Head,
			LastPullAt:    state.LastPullAt,
			LastAttemptAt: state.LastAttemptAt,
			Error:         state.Error,
		}
		next[state.Path] = entry
	}
	for path, cmd := range s.pending {
		if _, ok := next[path]; !ok {
			delete(s.pending, path)
			delete(s.commands, cmd.id)
		}
	}
	s.repos = next
	return nil
}

// Repository returns a copy of one repository projection.
func (s *Store) Repository(path string) (Repository, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	repo, ok := s.repos[path]
	if !ok {
		return Repository{}, false
	}
	return repo.Repository, true
}

// Repositories returns a copy of all projections sorted by path.
func (s *Store) Repositories() []Repository {
	s.mu.Lock()
	defer s.mu.Unlock()
	paths := make([]string, 0, len(s.repos))
	for path := range s.repos {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	out := make([]Repository, 0, len(paths))
	for _, path := range paths {
		out = append(out, s.repos[path].Repository)
	}
	return out
}

// RequestPull enqueues one pull for path if TTL, backoff and singleflight
// rules allow it. The repository may be declared by config before the first
// worker projection arrives.
func (s *Store) RequestPull(path, originURL string) bool {
	if !domain.ValidGitPath(path) || !domain.ValidGitOriginURL(originURL) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	repo, ok := s.repos[path]
	if !ok {
		repo = &repoState{Repository: Repository{Path: path, OriginURL: originURL}}
		s.repos[path] = repo
	}
	if repo.OriginURL != originURL {
		repo.OriginURL = originURL
	}
	if _, queued := s.pending[path]; queued {
		return false
	}
	now := s.clock()
	if !repo.LastAttemptAt.IsZero() && now.Sub(repo.LastAttemptAt) < s.pullTTL {
		return false
	}
	if !repo.retryAt.IsZero() && now.Before(repo.retryAt) {
		return false
	}
	s.seq++
	cmd := &command{
		id:        fmt.Sprintf("git-pull-%d", s.seq),
		path:      path,
		originURL: originURL,
	}
	s.commands[cmd.id] = cmd
	s.pending[path] = cmd
	return true
}

// Commands returns copies of queued pull commands sorted by path.
func (s *Store) Commands() []domain.GitPullCommand {
	s.mu.Lock()
	defer s.mu.Unlock()
	paths := make([]string, 0, len(s.pending))
	for path := range s.pending {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	out := make([]domain.GitPullCommand, 0, len(paths))
	for _, path := range paths {
		cmd := s.pending[path]
		out = append(out, domain.GitPullCommand{ID: cmd.id, Path: cmd.path, OriginURL: cmd.originURL})
	}
	return out
}

// Claim leases up to limit queued commands to a worker. Expired leases become
// claimable again.
func (s *Store) Claim(limit int) []domain.GitPullCommand {
	if limit <= 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock()
	paths := make([]string, 0, len(s.pending))
	for path, cmd := range s.pending {
		if cmd.claimedUntil.IsZero() || !now.Before(cmd.claimedUntil) {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	if len(paths) > limit {
		paths = paths[:limit]
	}
	out := make([]domain.GitPullCommand, 0, len(paths))
	for _, path := range paths {
		cmd := s.pending[path]
		cmd.claimedUntil = now.Add(s.claimLease)
		out = append(out, domain.GitPullCommand{ID: cmd.id, Path: cmd.path, OriginURL: cmd.originURL})
	}
	return out
}

// Complete finishes a claimed command and updates TTL/backoff state.
func (s *Store) Complete(result domain.GitPullResult) error {
	if result.ID == "" || !domain.ValidGitPath(result.Path) {
		return fmt.Errorf("%w: invalid pull result", ErrInvalidArgument)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cmd, ok := s.commands[result.ID]
	if !ok {
		return fmt.Errorf("%w: command %q", ErrNotFound, result.ID)
	}
	if cmd.path != result.Path {
		return fmt.Errorf("%w: command path mismatch", ErrInvalidArgument)
	}
	delete(s.commands, result.ID)
	if current, ok := s.pending[cmd.path]; ok && current.id == result.ID {
		delete(s.pending, cmd.path)
	}
	repo, ok := s.repos[result.Path]
	if !ok {
		return fmt.Errorf("%w: repository %q", ErrNotFound, result.Path)
	}
	now := s.clock()
	repo.LastAttemptAt = now
	if result.Success {
		repo.Head = result.Head
		repo.LastPullAt = now
		repo.Error = ""
		repo.failures = 0
		repo.retryAt = time.Time{}
		return nil
	}
	repo.Error = "git pull failed"
	repo.failures++
	repo.retryAt = now.Add(s.backoff(repo.failures))
	return nil
}

func (s *Store) backoff(failures int) time.Duration {
	if failures <= 0 {
		return 0
	}
	d := s.backoffMin
	for i := 1; i < failures; i++ {
		if d >= s.backoffMax/2 {
			return s.backoffMax
		}
		d *= 2
	}
	return d
}

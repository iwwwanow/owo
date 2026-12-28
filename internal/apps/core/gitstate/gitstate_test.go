package gitstate

import (
	"errors"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

type testClock struct {
	now time.Time
}

func (c *testClock) Now() time.Time          { return c.now }
func (c *testClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func TestDefaultsAndValidation(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)}
	store := New(Options{Clock: clock.Now, PullTTL: 0, BackoffMin: 0, BackoffMax: 0, ClaimLease: 0})
	if store.pullTTL != 5*time.Minute || store.backoffMin != 5*time.Minute || store.backoffMax != time.Hour || store.claimLease != 5*time.Minute {
		t.Fatalf("unexpected defaults: %+v", store)
	}
	store2 := New(Options{BackoffMin: 10 * time.Minute, BackoffMax: time.Minute})
	if store2.backoffMax != 10*time.Minute {
		t.Fatalf("backoffMax = %v", store2.backoffMax)
	}
	if store.RequestPull("bad/../path", "https://example.test/repo.git") {
		t.Fatal("invalid path expected false")
	}
	if store.RequestPull("repo", "ext::helper") {
		t.Fatal("invalid origin expected false")
	}
	if _, ok := store.Repository("missing"); ok {
		t.Fatal("missing repository should not exist")
	}
	if got := store.Repositories(); len(got) != 0 {
		t.Fatalf("Repositories = %v", got)
	}
	if got := store.Claim(0); got != nil {
		t.Fatalf("Claim(0) = %v", got)
	}
}

func TestSyncProjections(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)}
	store := New(Options{Clock: clock.Now})
	now := clock.Now()
	states := []domain.GitRepositoryState{
		{Path: "b", OriginURL: "https://example.test/b.git", Head: "h2", LastPullAt: now, Error: "err"},
		{Path: "a", OriginURL: "git@example.test:a.git"},
	}
	if err := store.SyncRepositories(states); err != nil {
		t.Fatalf("SyncRepositories error: %v", err)
	}
	repos := store.Repositories()
	if len(repos) != 2 || repos[0].Path != "a" || repos[1].Path != "b" || repos[1].Error != "err" {
		t.Fatalf("Repositories = %+v", repos)
	}
	repo, ok := store.Repository("b")
	if !ok || repo.Head != "h2" || !repo.LastPullAt.Equal(now) {
		t.Fatalf("Repository(b) = %+v, %v", repo, ok)
	}
	if err := store.SyncRepositories([]domain.GitRepositoryState{{Path: "bad", OriginURL: "https://example.test/x.git"}, {Path: "bad", OriginURL: "https://example.test/y.git"}}); err == nil {
		t.Fatal("duplicate sync expected error")
	}
	if err := store.SyncRepositories([]domain.GitRepositoryState{{Path: "x", OriginURL: ""}}); err == nil {
		t.Fatal("invalid state expected error")
	}
	// Removing a repo drops its queued commands.
	if !store.RequestPull("a", "git@example.test:a.git") {
		t.Fatal("RequestPull(a) = false")
	}
	if got := store.Commands(); len(got) != 1 {
		t.Fatalf("Commands = %+v", got)
	}
	if err := store.SyncRepositories([]domain.GitRepositoryState{{Path: "b", OriginURL: "https://example.test/b.git"}}); err != nil {
		t.Fatal(err)
	}
	if got := store.Commands(); len(got) != 0 {
		t.Fatalf("Commands after removal = %+v", got)
	}
}

func TestRequestPullTTLBackoffAndClaim(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)}
	store := New(Options{
		Clock:      clock.Now,
		PullTTL:    5 * time.Minute,
		BackoffMin: 5 * time.Minute,
		BackoffMax: 20 * time.Minute,
		ClaimLease: 2 * time.Minute,
	})
	if err := store.SyncRepositories([]domain.GitRepositoryState{{Path: "repo", OriginURL: "https://example.test/repo.git"}}); err != nil {
		t.Fatal(err)
	}
	if !store.RequestPull("repo", "https://example.test/repo.git") {
		t.Fatal("first RequestPull = false")
	}
	if store.RequestPull("repo", "https://example.test/repo.git") {
		t.Fatal("duplicate RequestPull = true")
	}
	cmds := store.Commands()
	if len(cmds) != 1 || cmds[0].ID == "" || cmds[0].Path != "repo" {
		t.Fatalf("Commands = %+v", cmds)
	}
	if got := store.Claim(1); len(got) != 1 || got[0].ID != cmds[0].ID {
		t.Fatalf("Claim = %+v", got)
	}
	if got := store.Claim(1); len(got) != 0 {
		t.Fatalf("Claim while leased = %+v", got)
	}
	clock.Advance(2 * time.Minute)
	if got := store.Claim(1); len(got) != 1 {
		t.Fatalf("Claim after lease = %+v", got)
	}
	if err := store.Complete(domain.GitPullResult{ID: "missing", Path: "repo"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Complete missing = %v", err)
	}
	if err := store.Complete(domain.GitPullResult{ID: cmds[0].ID, Path: "other"}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("Complete wrong path = %v", err)
	}
	if err := store.Complete(domain.GitPullResult{ID: "", Path: "repo"}); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("Complete invalid = %v", err)
	}
	if err := store.Complete(domain.GitPullResult{ID: cmds[0].ID, Path: "repo", Success: false, Error: ""}); err != nil {
		t.Fatalf("Complete failure: %v", err)
	}
	repo, _ := store.Repository("repo")
	if repo.Error != "git pull failed" {
		t.Fatalf("Error = %q", repo.Error)
	}
	if store.RequestPull("repo", "https://example.test/repo.git") {
		t.Fatal("RequestPull during backoff = true")
	}
	clock.Advance(5 * time.Minute)
	if !store.RequestPull("repo", "https://example.test/repo.git") {
		t.Fatal("RequestPull after backoff = false")
	}
	cmds = store.Claim(1)
	if err := store.Complete(domain.GitPullResult{ID: cmds[0].ID, Path: "repo", Success: true, Head: "abc"}); err != nil {
		t.Fatalf("Complete success: %v", err)
	}
	repo, _ = store.Repository("repo")
	if repo.Head != "abc" || repo.Error != "" || !repo.LastPullAt.Equal(clock.Now()) || !repo.LastAttemptAt.Equal(clock.Now()) {
		t.Fatalf("repo after success = %+v", repo)
	}
	if store.RequestPull("repo", "https://example.test/repo.git") {
		t.Fatal("RequestPull within TTL = true")
	}
	clock.Advance(5 * time.Minute)
	if !store.RequestPull("repo", "https://example.test/repo.git") {
		t.Fatal("RequestPull after TTL = false")
	}
	// Config-only repo can be queued before any projection.
	if !store.RequestPull("new", "https://example.test/new.git") {
		t.Fatal("RequestPull(new) = false")
	}
	// Complete for a repo removed from projections.
	cmd := store.Claim(1)[0]
	if err := store.SyncRepositories(nil); err != nil {
		t.Fatal(err)
	}
	if err := store.Complete(domain.GitPullResult{ID: cmd.ID, Path: cmd.Path, Success: true}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Complete missing repo = %v", err)
	}
}

func TestBackoff(t *testing.T) {
	store := New(Options{BackoffMin: time.Minute, BackoffMax: 10 * time.Minute})
	cases := []struct {
		failures int
		want     time.Duration
	}{
		{0, 0},
		{1, time.Minute},
		{2, 2 * time.Minute},
		{5, 10 * time.Minute},
		{10, 10 * time.Minute},
	}
	for _, tc := range cases {
		if got := store.backoff(tc.failures); got != tc.want {
			t.Errorf("backoff(%d) = %v, want %v", tc.failures, got, tc.want)
		}
	}
	small := New(Options{BackoffMin: 2 * time.Minute, BackoffMax: 3 * time.Minute})
	if got := small.backoff(2); got != 3*time.Minute {
		t.Errorf("backoff cap = %v", got)
	}
}

func TestRequestPullOriginUpdateRetryAndMissingRepoComplete(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)}
	store := New(Options{Clock: clock.Now, PullTTL: time.Minute, BackoffMin: 10 * time.Minute, BackoffMax: time.Hour})
	if !store.RequestPull("repo", "https://example.test/one.git") {
		t.Fatal("RequestPull(one) = false")
	}
	cmd := store.Claim(1)[0]
	if err := store.Complete(domain.GitPullResult{ID: cmd.ID, Path: "repo", Success: false, Error: "failed"}); err != nil {
		t.Fatal(err)
	}
	clock.Advance(2 * time.Minute)
	// TTL elapsed but retry backoff (10m) still blocks.
	if store.RequestPull("repo", "https://example.test/two.git") {
		t.Fatal("RequestPull during retry = true")
	}
	repo, _ := store.Repository("repo")
	if repo.OriginURL != "https://example.test/two.git" {
		t.Fatalf("OriginURL updated = %q", repo.OriginURL)
	}
	clock.Advance(10 * time.Minute)
	if !store.RequestPull("repo", "https://example.test/two.git") {
		t.Fatal("RequestPull after retry = false")
	}
	cmd = store.Claim(1)[0]
	// Simulate a missing projection while the command still exists.
	delete(store.repos, "repo")
	if err := store.Complete(domain.GitPullResult{ID: cmd.ID, Path: "repo", Success: true}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Complete missing repo = %v", err)
	}
}

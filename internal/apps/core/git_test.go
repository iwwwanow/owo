package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/apps/core/content"
	"github.com/iwwwanow/owo/internal/apps/core/events"
	"github.com/iwwwanow/owo/internal/apps/core/gitstate"
	"github.com/iwwwanow/owo/internal/apps/core/registry"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type gitTestClock struct {
	now time.Time
}

func (c *gitTestClock) Now() time.Time          { return c.now }
func (c *gitTestClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func gitUploads(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "config.yaml"), `git:
  repo:
    originUrl: https://example.test/repo.git
  my repo:
    originUrl: git@example.test:me/repo.git
  _section/sec:
    originUrl: https://example.test/sec.git
  .hiddenrepo:
    originUrl: https://example.test/hidden.git
  "#low":
    originUrl: https://example.test/low.git
`)
	for _, dir := range []string{"repo/sub", "my repo", "_section/sec", ".hiddenrepo", "#low"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, filepath.Join(root, "repo", "file.txt"), "x")
	return root
}

func newGitServer(t *testing.T, uploads string, workerActive bool, clock *gitTestClock, git *gitstate.Store) *Server {
	t.Helper()
	reg := registry.New(registry.Options{LeaseTTL: time.Minute})
	if workerActive {
		_, _, err := reg.Register(registry.RegisterRequest{
			Service:    domain.ServiceWorker,
			InstanceID: "w1",
			Features:   domain.Catalog(domain.ServiceWorker),
		})
		if err != nil {
			t.Fatalf("register worker: %v", err)
		}
	}
	if git == nil {
		opts := gitstate.Options{}
		if clock != nil {
			opts.Clock = clock.Now
		}
		git = gitstate.New(opts)
	}
	eventOpts := events.Options{DBPath: ":memory:"}
	if clock != nil {
		eventOpts.Clock = clock.Now
	}
	eventsLog, err := events.Open(eventOpts)
	if err != nil {
		t.Fatalf("events.Open: %v", err)
	}
	t.Cleanup(func() { _ = eventsLog.Close() })
	return NewGRPCServer(Options{
		Store:          content.NewStore(uploads),
		Registry:       reg,
		Git:            git,
		Events:         eventsLog,
		BackupMaxBytes: 1 << 30,
		BackupMaxFiles: 10000,
		Logger:         discardLogger(),
	})
}

func childByTitle(t *testing.T, items []*contracts.ChildResource, title string) *contracts.ChildResource {
	t.Helper()
	for _, item := range items {
		if item.GetTitle() == title {
			return item
		}
	}
	t.Fatalf("child %q not found in %+v", title, items)
	return nil
}

func TestGitPageMarkingQueueAndFailure(t *testing.T) {
	uploads := gitUploads(t)
	clock := &gitTestClock{now: time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)}
	git := gitstate.New(gitstate.Options{Clock: clock.Now})
	srv := newGitServer(t, uploads, true, clock, git)
	ctx := context.Background()

	resp, err := srv.GetPageData(ctx, &contracts.GetPageDataRequest{Path: ""})
	if err != nil {
		t.Fatalf("GetPageData(root): %v", err)
	}
	repoCard := childByTitle(t, resp.GetPage().GetResources(), "repo")
	if !repoCard.GetIsGit() || repoCard.GetGitFailed() {
		t.Fatalf("repo card = %+v", repoCard)
	}
	spaceCard := childByTitle(t, resp.GetPage().GetResources(), "my repo")
	if !spaceCard.GetIsGit() || spaceCard.GetPath() != "my%20repo" {
		t.Fatalf("space card = %+v", spaceCard)
	}
	hidden := childByTitle(t, resp.GetPage().GetHiddenResources(), ".hiddenrepo")
	if !hidden.GetIsGit() {
		t.Fatalf("hidden card = %+v", hidden)
	}
	demoted := childByTitle(t, resp.GetPage().GetDemotedResources(), "low")
	if !demoted.GetIsGit() {
		t.Fatalf("demoted card = %+v", demoted)
	}
	if len(resp.GetPage().GetSections()) != 1 {
		t.Fatalf("sections = %+v", resp.GetPage().GetSections())
	}
	section := resp.GetPage().GetSections()[0]
	secCard := childByTitle(t, section.GetResources(), "sec")
	if !secCard.GetIsGit() {
		t.Fatalf("section card = %+v", secCard)
	}
	if len(git.Commands()) != 0 {
		t.Fatalf("root request must not enqueue pull: %+v", git.Commands())
	}

	resp, err = srv.GetPageData(ctx, &contracts.GetPageDataRequest{Path: "repo"})
	if err != nil {
		t.Fatalf("GetPageData(repo): %v", err)
	}
	if !resp.GetPage().GetResource().GetIsGit() || resp.GetPage().GetResource().GetGitFailed() {
		t.Fatalf("repo resource = %+v", resp.GetPage().GetResource())
	}
	sub := childByTitle(t, resp.GetPage().GetResources(), "sub")
	if sub.GetIsGit() || sub.GetGitFailed() {
		t.Fatalf("descendant sub unexpectedly git: %+v", sub)
	}
	if cmds := git.Commands(); len(cmds) != 1 || cmds[0].Path != "repo" {
		t.Fatalf("commands after repo page = %+v", cmds)
	}
	if _, err := srv.GetPageData(ctx, &contracts.GetPageDataRequest{Path: "repo"}); err != nil {
		t.Fatal(err)
	}
	if len(git.Commands()) != 1 {
		t.Fatalf("duplicate pull should be singleflight: %+v", git.Commands())
	}

	if err := git.SyncRepositories([]domain.GitRepositoryState{{
		Path:      "repo",
		OriginURL: "https://example.test/repo.git",
		Error:     "pull failed",
	}}); err != nil {
		t.Fatal(err)
	}
	resp, err = srv.GetPageData(ctx, &contracts.GetPageDataRequest{Path: "repo"})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.GetPage().GetResource().GetIsGit() || !resp.GetPage().GetResource().GetGitFailed() {
		t.Fatalf("failed repo resource = %+v", resp.GetPage().GetResource())
	}
	resp, err = srv.GetPageData(ctx, &contracts.GetPageDataRequest{Path: ""})
	if err != nil {
		t.Fatal(err)
	}
	failedCard := childByTitle(t, resp.GetPage().GetResources(), "repo")
	if !failedCard.GetIsGit() || !failedCard.GetGitFailed() {
		t.Fatalf("failed repo card = %+v", failedCard)
	}
	// A configured repo without a projection is still marked git from config.
	unprojected, err := srv.GetPageData(ctx, &contracts.GetPageDataRequest{Path: "my repo"})
	if err != nil {
		t.Fatal(err)
	}
	if !unprojected.GetPage().GetResource().GetIsGit() || unprojected.GetPage().GetResource().GetGitFailed() {
		t.Fatalf("unprojected repo = %+v", unprojected.GetPage().GetResource())
	}
	if _, err := srv.GetPageData(ctx, &contracts.GetPageDataRequest{Path: "missing"}); status.Code(err) != codes.NotFound {
		t.Fatalf("missing page err = %v", err)
	}
}

func TestGitFeaturesAbsent(t *testing.T) {
	uploads := gitUploads(t)
	srv := newGitServer(t, uploads, false, nil, nil)
	ctx := context.Background()
	resp, err := srv.GetPageData(ctx, &contracts.GetPageDataRequest{Path: ""})
	if err != nil {
		t.Fatal(err)
	}
	if card := childByTitle(t, resp.GetPage().GetResources(), "repo"); card.GetIsGit() || card.GetGitFailed() {
		t.Fatalf("inactive worker card = %+v", card)
	}
	resp, err = srv.GetPageData(ctx, &contracts.GetPageDataRequest{Path: "repo"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.GetPage().GetResource().GetIsGit() {
		t.Fatalf("inactive worker page = %+v", resp.GetPage().GetResource())
	}
	if _, err := srv.ListGitRepositories(ctx, &contracts.ListGitRepositoriesRequest{}); err != nil {
		t.Fatalf("ListGitRepositories requires core.git, not worker: %v", err)
	}
	if _, err := srv.SyncGitRepositories(ctx, &contracts.SyncGitRepositoriesRequest{}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("Sync inactive code = %v", status.Code(err))
	}
	if _, err := srv.ClaimGitPulls(ctx, &contracts.ClaimGitPullsRequest{}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("Claim inactive code = %v", status.Code(err))
	}
	if _, err := srv.CompleteGitPull(ctx, &contracts.CompleteGitPullRequest{}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("Complete inactive code = %v", status.Code(err))
	}
	if _, err := srv.ReportResourceChanges(ctx, &contracts.ReportResourceChangesRequest{}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("Report inactive code = %v", status.Code(err))
	}
}

func TestGitHandlers(t *testing.T) {
	uploads := gitUploads(t)
	clock := &gitTestClock{now: time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)}
	srv := newGitServer(t, uploads, true, clock, nil)
	ctx := context.Background()

	list, err := srv.ListGitRepositories(ctx, &contracts.ListGitRepositoriesRequest{})
	if err != nil {
		t.Fatalf("ListGitRepositories: %v", err)
	}
	if len(list.GetRepositories()) != 5 || list.GetRepositories()[0].GetPath() != "#low" {
		t.Fatalf("ListGitRepositories = %+v", list.GetRepositories())
	}

	now := clock.Now()
	if _, err := srv.SyncGitRepositories(ctx, &contracts.SyncGitRepositoriesRequest{Repositories: []*contracts.GitRepositoryState{{
		Path:       "repo",
		OriginUrl:  "https://example.test/repo.git",
		Head:       "abc",
		LastPullAt: timestamppbFrom(now),
	}}}); err != nil {
		t.Fatalf("SyncGitRepositories: %v", err)
	}
	repo, ok := srv.git.Repository("repo")
	if !ok || repo.Head != "abc" || !repo.LastPullAt.Equal(now) {
		t.Fatalf("projection = %+v, %v", repo, ok)
	}
	if _, err := srv.SyncGitRepositories(ctx, &contracts.SyncGitRepositoriesRequest{Repositories: []*contracts.GitRepositoryState{{
		Path:      "bad/../path",
		OriginUrl: "https://example.test/x.git",
	}}}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("sync invalid code = %v", status.Code(err))
	}

	if !srv.git.RequestPull("repo", "https://example.test/repo.git") {
		t.Fatal("RequestPull = false")
	}
	claimed, err := srv.ClaimGitPulls(ctx, &contracts.ClaimGitPullsRequest{Limit: 0})
	if err != nil {
		t.Fatalf("ClaimGitPulls: %v", err)
	}
	if len(claimed.GetCommands()) != 1 || claimed.GetCommands()[0].GetId() == "" {
		t.Fatalf("claimed = %+v", claimed.GetCommands())
	}
	claimedAgain, err := srv.ClaimGitPulls(ctx, &contracts.ClaimGitPullsRequest{Limit: 5})
	if err != nil || len(claimedAgain.GetCommands()) != 0 {
		t.Fatalf("claimed again = %+v, %v", claimedAgain, err)
	}
	cmd := claimed.GetCommands()[0]
	if _, err := srv.CompleteGitPull(ctx, &contracts.CompleteGitPullRequest{Id: "missing", Path: "repo"}); status.Code(err) != codes.NotFound {
		t.Fatalf("complete missing code = %v", status.Code(err))
	}
	if _, err := srv.CompleteGitPull(ctx, &contracts.CompleteGitPullRequest{Id: cmd.GetId(), Path: cmd.GetPath(), Success: true, Head: "def", AttemptedAt: timestamppbFrom(now), PulledAt: timestamppbFrom(now)}); err != nil {
		t.Fatalf("CompleteGitPull success: %v", err)
	}
	repo, _ = srv.git.Repository("repo")
	if repo.Head != "def" || repo.Error != "" {
		t.Fatalf("projection after success = %+v", repo)
	}
	if _, err := srv.CompleteGitPull(ctx, &contracts.CompleteGitPullRequest{Id: "", Path: "repo"}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("complete invalid code = %v", status.Code(err))
	}

	if _, err := srv.ReportResourceChanges(ctx, &contracts.ReportResourceChangesRequest{Source: "git", Paths: []string{"repo/a", "repo/b"}}); err != nil {
		t.Fatalf("ReportResourceChanges: %v", err)
	}
	resp, err := srv.ReportResourceChanges(ctx, &contracts.ReportResourceChangesRequest{Source: "git"})
	if err != nil || resp.GetRecorded() != 0 {
		t.Fatalf("empty report = %+v, %v", resp, err)
	}
	if _, err := srv.ReportResourceChanges(ctx, &contracts.ReportResourceChangesRequest{Source: "bad", Paths: []string{"repo/a"}}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("bad source code = %v", status.Code(err))
	}
	recorded := srv.events.Events()
	if len(recorded) != 2 || recorded[0].Payload["path"] != "repo/a" {
		t.Fatalf("events = %+v", recorded)
	}
	deleteResp, err := srv.ReportResourceDeletes(ctx, &contracts.ReportResourceChangesRequest{Source: "git", Paths: []string{"repo/c"}})
	if err != nil || deleteResp.GetRecorded() != 1 {
		t.Fatalf("ReportResourceDeletes = %+v, %v", deleteResp, err)
	}
	if _, err := srv.ReportResourceDeletes(ctx, &contracts.ReportResourceChangesRequest{Source: "bad", Paths: []string{"repo/a"}}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("delete bad source code = %v", status.Code(err))
	}
}

func TestGitHandlersDisabledAndInvalidConfig(t *testing.T) {
	uploads := t.TempDir()
	writeTestFile(t, filepath.Join(uploads, "config.yaml"), "git: [\n")
	reg := registry.New(registry.Options{LeaseTTL: time.Minute})
	srv := NewGRPCServer(Options{Store: content.NewStore(uploads), Registry: reg, Logger: discardLogger()})
	if _, err := srv.ListGitRepositories(context.Background(), &contracts.ListGitRepositoriesRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid config code = %v, err=%v", status.Code(err), err)
	}
	regDisabled := registry.New(registry.Options{DisabledFeatures: map[string]bool{domain.FeatureCoreGit: true}})
	srvDisabled := NewGRPCServer(Options{Store: content.NewStore(uploads), Registry: regDisabled, Logger: discardLogger()})
	if _, err := srvDisabled.ListGitRepositories(context.Background(), &contracts.ListGitRepositoriesRequest{}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("disabled core.git code = %v", status.Code(err))
	}
}

func TestGitTimeAndErrorHelpers(t *testing.T) {
	if !protoTime(nil).IsZero() {
		t.Fatal("nil proto time must be zero")
	}
	now := time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)
	if !protoTime(timestamppbFrom(now)).Equal(now) {
		t.Fatal("proto time mismatch")
	}
	if status.Code(gitError(gitstate.ErrInvalidArgument)) != codes.InvalidArgument {
		t.Fatal("gitError invalid")
	}
	if status.Code(gitError(gitstate.ErrNotFound)) != codes.NotFound {
		t.Fatal("gitError not found")
	}
	if status.Code(gitError(errors.New("boom"))) != codes.Internal {
		t.Fatal("gitError internal")
	}
	if (&Server{}).workerGitActive() {
		t.Fatal("nil registry must be inactive")
	}
}

func timestamppbFrom(t time.Time) *timestamppb.Timestamp {
	return timestamppb.New(t)
}

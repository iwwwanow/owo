package serviceclient

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type fakeGitCore struct {
	contracts.UnimplementedCoreServer
	listResp    *contracts.ListGitRepositoriesResponse
	listErr     error
	syncReq     *contracts.SyncGitRepositoriesRequest
	syncErr     error
	claimResp   *contracts.ClaimGitPullsResponse
	claimErr    error
	completeReq *contracts.CompleteGitPullRequest
	completeErr error
	reportResp  *contracts.ReportResourceChangesResponse
	reportErr   error
}

func (f *fakeGitCore) ListGitRepositories(context.Context, *contracts.ListGitRepositoriesRequest) (*contracts.ListGitRepositoriesResponse, error) {
	return f.listResp, f.listErr
}

func (f *fakeGitCore) SyncGitRepositories(_ context.Context, req *contracts.SyncGitRepositoriesRequest) (*contracts.SyncGitRepositoriesResponse, error) {
	f.syncReq = req
	return &contracts.SyncGitRepositoriesResponse{}, f.syncErr
}

func (f *fakeGitCore) ClaimGitPulls(context.Context, *contracts.ClaimGitPullsRequest) (*contracts.ClaimGitPullsResponse, error) {
	return f.claimResp, f.claimErr
}

func (f *fakeGitCore) CompleteGitPull(_ context.Context, req *contracts.CompleteGitPullRequest) (*contracts.CompleteGitPullResponse, error) {
	f.completeReq = req
	return &contracts.CompleteGitPullResponse{}, f.completeErr
}

func (f *fakeGitCore) ReportResourceChanges(context.Context, *contracts.ReportResourceChangesRequest) (*contracts.ReportResourceChangesResponse, error) {
	return f.reportResp, f.reportErr
}

func startFakeGitCore(t *testing.T, fake *fakeGitCore) *Client {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	contracts.RegisterCoreServer(server, fake)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
	})
	conn, err := grpc.NewClient("passthrough:///"+listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return New(conn)
}

func TestClientGitMethods(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 28, 20, 0, 0, 0, time.UTC)
	fake := &fakeGitCore{
		listResp:   &contracts.ListGitRepositoriesResponse{Repositories: []*contracts.GitRepositoryConfig{{Path: "repo", OriginUrl: "https://example.test/r.git"}}},
		claimResp:  &contracts.ClaimGitPullsResponse{Commands: []*contracts.GitPullCommand{{Id: "1", Path: "repo", OriginUrl: "https://example.test/r.git"}}},
		reportResp: &contracts.ReportResourceChangesResponse{Recorded: 2},
	}
	client := startFakeGitCore(t, fake)

	repos, err := client.ListGitRepositories(ctx)
	if err != nil || len(repos) != 1 || repos[0].Path != "repo" || repos[0].OriginURL != "https://example.test/r.git" {
		t.Fatalf("ListGitRepositories = %+v, %v", repos, err)
	}
	states := []domain.GitRepositoryState{{
		Path:          "repo",
		OriginURL:     "https://example.test/r.git",
		Head:          "abc",
		LastPullAt:    now,
		LastAttemptAt: now,
		Error:         "err",
	}}
	if err := client.SyncGitRepositories(ctx, states); err != nil {
		t.Fatalf("SyncGitRepositories: %v", err)
	}
	if fake.syncReq == nil || len(fake.syncReq.GetRepositories()) != 1 {
		t.Fatalf("sync request = %+v", fake.syncReq)
	}
	gotState := fake.syncReq.GetRepositories()[0]
	if gotState.GetPath() != "repo" || gotState.GetOriginUrl() != "https://example.test/r.git" || gotState.GetHead() != "abc" ||
		gotState.GetError() != "err" || gotState.GetLastPullAt() == nil || gotState.GetLastAttemptAt() == nil {
		t.Fatalf("sync state = %+v", gotState)
	}
	if err := client.SyncGitRepositories(ctx, []domain.GitRepositoryState{{Path: "repo", OriginURL: "https://example.test/r.git"}}); err != nil {
		t.Fatal(err)
	}
	if fake.syncReq.GetRepositories()[0].GetLastPullAt() != nil || fake.syncReq.GetRepositories()[0].GetLastAttemptAt() != nil {
		t.Fatal("zero timestamps must convert to nil")
	}

	commands, err := client.ClaimGitPulls(ctx, 2)
	if err != nil || len(commands) != 1 || commands[0].ID != "1" || commands[0].Path != "repo" || commands[0].OriginURL != "https://example.test/r.git" {
		t.Fatalf("ClaimGitPulls = %+v, %v", commands, err)
	}
	result := domain.GitPullResult{ID: "1", Path: "repo", Head: "def", Success: true, AttemptedAt: now, PulledAt: now}
	if err := client.CompleteGitPull(ctx, result); err != nil {
		t.Fatalf("CompleteGitPull: %v", err)
	}
	if fake.completeReq.GetId() != "1" || fake.completeReq.GetPath() != "repo" || fake.completeReq.GetHead() != "def" ||
		!fake.completeReq.GetSuccess() || fake.completeReq.GetAttemptedAt() == nil || fake.completeReq.GetPulledAt() == nil {
		t.Fatalf("complete request = %+v", fake.completeReq)
	}
	if err := client.CompleteGitPull(ctx, domain.GitPullResult{ID: "2", Path: "repo"}); err != nil {
		t.Fatal(err)
	}
	if fake.completeReq.GetAttemptedAt() != nil || fake.completeReq.GetPulledAt() != nil {
		t.Fatal("zero complete timestamps must convert to nil")
	}
	recorded, err := client.ReportResourceChanges(ctx, "git", []string{"repo/a"})
	if err != nil || recorded != 2 {
		t.Fatalf("ReportResourceChanges = %d, %v", recorded, err)
	}
}

func TestClientGitErrors(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")
	fake := &fakeGitCore{listErr: boom, syncErr: boom, claimErr: boom, completeErr: boom, reportErr: boom}
	client := startFakeGitCore(t, fake)
	if _, err := client.ListGitRepositories(ctx); err == nil {
		t.Fatal("List error = nil")
	}
	if err := client.SyncGitRepositories(ctx, nil); err == nil {
		t.Fatal("Sync error = nil")
	}
	if _, err := client.ClaimGitPulls(ctx, 1); err == nil {
		t.Fatal("Claim error = nil")
	}
	if err := client.CompleteGitPull(ctx, domain.GitPullResult{}); err == nil {
		t.Fatal("Complete error = nil")
	}
	if _, err := client.ReportResourceChanges(ctx, "git", nil); err == nil {
		t.Fatal("Report error = nil")
	}
}

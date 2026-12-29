package serviceclient

import (
	"context"
	"time"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ListGitRepositories returns repositories declared in the core uploads config.
func (c *Client) ListGitRepositories(ctx context.Context) ([]domain.GitRepositoryConfig, error) {
	resp, err := c.Core.ListGitRepositories(ctx, &contracts.ListGitRepositoriesRequest{})
	if err != nil {
		return nil, err
	}
	out := make([]domain.GitRepositoryConfig, len(resp.GetRepositories()))
	for i, repo := range resp.GetRepositories() {
		out[i] = domain.GitRepositoryConfig{Path: repo.GetPath(), OriginURL: repo.GetOriginUrl()}
	}
	return out, nil
}

// SyncGitRepositories replaces the worker repository projections in core.
func (c *Client) SyncGitRepositories(ctx context.Context, states []domain.GitRepositoryState) error {
	repos := make([]*contracts.GitRepositoryState, len(states))
	for i, state := range states {
		repos[i] = &contracts.GitRepositoryState{
			Path:          state.Path,
			OriginUrl:     state.OriginURL,
			Head:          state.Head,
			LastPullAt:    timeToProto(state.LastPullAt),
			LastAttemptAt: timeToProto(state.LastAttemptAt),
			Error:         state.Error,
		}
	}
	_, err := c.Core.SyncGitRepositories(ctx, &contracts.SyncGitRepositoriesRequest{Repositories: repos})
	return err
}

// ClaimGitPulls claims up to limit queued pull commands.
func (c *Client) ClaimGitPulls(ctx context.Context, limit uint32) ([]domain.GitPullCommand, error) {
	resp, err := c.Core.ClaimGitPulls(ctx, &contracts.ClaimGitPullsRequest{Limit: limit})
	if err != nil {
		return nil, err
	}
	out := make([]domain.GitPullCommand, len(resp.GetCommands()))
	for i, cmd := range resp.GetCommands() {
		out[i] = domain.GitPullCommand{ID: cmd.GetId(), Path: cmd.GetPath(), OriginURL: cmd.GetOriginUrl()}
	}
	return out, nil
}

// CompleteGitPull reports the outcome of one pull command to core.
func (c *Client) CompleteGitPull(ctx context.Context, result domain.GitPullResult) error {
	_, err := c.Core.CompleteGitPull(ctx, &contracts.CompleteGitPullRequest{
		Id:          result.ID,
		Path:        result.Path,
		Head:        result.Head,
		Success:     result.Success,
		Error:       result.Error,
		AttemptedAt: timeToProto(result.AttemptedAt),
		PulledAt:    timeToProto(result.PulledAt),
	})
	return err
}

// ReportResourceChanges records resource.changed events in core.
func (c *Client) ReportResourceChanges(ctx context.Context, source string, paths []string) (uint32, error) {
	resp, err := c.Core.ReportResourceChanges(ctx, &contracts.ReportResourceChangesRequest{
		Source: source,
		Paths:  paths,
	})
	if err != nil {
		return 0, err
	}
	return resp.GetRecorded(), nil
}

// ReportResourceDeletes records resource.deleted events in core.
func (c *Client) ReportResourceDeletes(ctx context.Context, source string, paths []string) (uint32, error) {
	resp, err := c.Core.ReportResourceDeletes(ctx, &contracts.ReportResourceChangesRequest{
		Source: source,
		Paths:  paths,
	})
	if err != nil {
		return 0, err
	}
	return resp.GetRecorded(), nil
}

func timeToProto(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

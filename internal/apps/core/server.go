// Package core implements the platform core gRPC services.
package core

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/iwwwanow/owo/internal/apps/core/content"
	"github.com/iwwwanow/owo/internal/apps/core/events"
	"github.com/iwwwanow/owo/internal/apps/core/gitstate"
	"github.com/iwwwanow/owo/internal/apps/core/imagecache"
	"github.com/iwwwanow/owo/internal/apps/core/site"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/keystore"
	"github.com/iwwwanow/owo/internal/packages/layout"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// FeatureRegistry is the local core feature registry port.
type FeatureRegistry interface {
	Status(featureID string) (domain.FeatureStatus, bool)
}

// Options configures the core gRPC server.
type Options struct {
	Store          *content.Store
	Cache          *imagecache.Cache
	Registry       FeatureRegistry
	Git            *gitstate.Store
	Events         *events.Store
	Keys           *keystore.Store
	Paths          layout.Paths
	BackupMaxBytes int64
	BackupMaxFiles int64
	Logger         *slog.Logger
}

// Server implements the owo.v1.Core gRPC service.
type Server struct {
	contracts.UnimplementedCoreServer
	store          *content.Store
	site           *site.Service
	cache          *imagecache.Cache
	registry       FeatureRegistry
	git            *gitstate.Store
	events         *events.Store
	keys           *keystore.Store
	paths          layout.Paths
	backupMaxBytes int64
	backupMaxFiles int64
	backupActive   atomic.Bool
	logger         *slog.Logger
}

// NewGRPCServer creates the core gRPC service.
func NewGRPCServer(opts Options) *Server {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Store != nil {
		opts.Store.SetLogger(opts.Logger)
	}
	gitStore := opts.Git
	if gitStore == nil {
		gitStore = gitstate.New(gitstate.Options{})
	}
	eventLog := opts.Events
	if eventLog == nil {
		eventLog, _ = events.Open(events.Options{DBPath: ":memory:"})
	}
	return &Server{
		store:          opts.Store,
		site:           site.NewService(opts.Store),
		cache:          opts.Cache,
		registry:       opts.Registry,
		git:            gitStore,
		events:         eventLog,
		keys:           opts.Keys,
		paths:          opts.Paths,
		backupMaxBytes: opts.BackupMaxBytes,
		backupMaxFiles: opts.BackupMaxFiles,
		logger:         opts.Logger,
	}
}

func (s *Server) requireFeature(featureID string) error {
	feature, ok := s.registry.Status(featureID)
	if ok && feature.State == domain.FeatureStateActive {
		return nil
	}
	reason := "feature inactive"
	if ok && feature.Reason != "" {
		reason = feature.Reason
	}
	st := status.New(codes.FailedPrecondition, fmt.Sprintf("feature %s unavailable: %s", featureID, reason))
	st, _ = st.WithDetails(&contracts.FeatureUnavailable{
		FeatureId: featureID,
		Reason:    reason,
	})
	return st.Err()
}

func (s *Server) GetPageData(_ context.Context, req *contracts.GetPageDataRequest) (*contracts.GetPageDataResponse, error) {
	if err := s.requireFeature(domain.FeatureCorePages); err != nil {
		return nil, err
	}
	resolved := content.ResolveTransliteratedPath(s.store.Root(), req.GetPath())
	if req.GetPath() != "" && resolved == "" {
		return nil, status.Error(codes.NotFound, "not found")
	}
	cfg, err := s.store.Config()
	if err != nil {
		s.logger.Warn("invalid uploads config, using defaults", "error", err)
	}
	lookup := s.gitLookup(cfg)
	page := s.site.ResourcePageWithGit(resolved, req.GetHost(), domain.PageConfig{
		HideItems:           cfg.HideItems,
		HeaderExtendContent: cfg.Header.ExtendContent,
		FooterExtendContent: cfg.Footer.ExtendContent,
	}, lookup)
	if page.Resource.Type == "" {
		return nil, status.Error(codes.NotFound, "not found")
	}
	if lookup != nil {
		if repo, ok := cfg.Git[resolved]; ok {
			s.git.RequestPull(resolved, repo.OriginURL)
		}
	}
	return &contracts.GetPageDataResponse{Page: pageDataToProto(page)}, nil
}

func (s *Server) workerGitActive() bool {
	if s.registry == nil {
		return false
	}
	status, ok := s.registry.Status(domain.FeatureWorkerGit)
	return ok && status.State == domain.FeatureStateActive
}

func (s *Server) gitLookup(cfg content.Config) site.GitLookup {
	if !s.workerGitActive() {
		return nil
	}
	return func(path string) (bool, bool) {
		if _, ok := cfg.Git[path]; !ok {
			return false, false
		}
		failed := false
		if repo, ok := s.git.Repository(path); ok && repo.Error != "" {
			failed = true
		}
		return true, failed
	}
}

func (s *Server) ClearCache(_ context.Context, _ *contracts.ClearCacheRequest) (*contracts.ClearCacheResponse, error) {
	if err := s.requireFeature(domain.FeatureCoreCache); err != nil {
		return nil, err
	}
	if err := s.cache.Clear(); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &contracts.ClearCacheResponse{}, nil
}

var sitemapMaxURLs = 50000

func (s *Server) ListSitemapEntries(_ context.Context, _ *contracts.ListSitemapEntriesRequest) (*contracts.ListSitemapEntriesResponse, error) {
	if err := s.requireFeature(domain.FeatureCoreSitemap); err != nil {
		return nil, err
	}
	entries := s.collectSitemapEntries()
	out := make([]*contracts.SitemapEntry, len(entries))
	for i, entry := range entries {
		item := &contracts.SitemapEntry{Path: entry.Path}
		if !entry.LastMod.IsZero() {
			item.LastMod = timestamppb.New(entry.LastMod)
		}
		out[i] = item
	}
	return &contracts.ListSitemapEntriesResponse{Entries: out}, nil
}

func (s *Server) collectSitemapEntries() []domain.SitemapEntry {
	entries := make([]domain.SitemapEntry, 0, 1)
	root := s.store.Root()
	rootInfo, _ := os.Stat(root)
	s.addSitemapEntry(&entries, "", rootInfo)
	s.walkSitemapDir(root, root, "", &entries)
	return entries
}

func (s *Server) addSitemapEntry(entries *[]domain.SitemapEntry, relPath string, info os.FileInfo) bool {
	if len(*entries) >= sitemapMaxURLs {
		return false
	}
	entry := domain.SitemapEntry{Path: relPath}
	if info != nil {
		entry.LastMod = info.ModTime()
	}
	*entries = append(*entries, entry)
	return true
}

func (s *Server) walkSitemapDir(root, dirFull, relPath string, entries *[]domain.SitemapEntry) {
	dirEntries, _ := os.ReadDir(dirFull)
	for _, entry := range dirEntries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if relPath == "" && domain.IsConfigFile(name) {
			continue
		}
		childRel := name
		if relPath != "" {
			childRel = relPath + "/" + name
		}
		childFull := filepath.Join(dirFull, name)
		if _, _, err := content.ResolveWithinRoot(root, childFull); err != nil {
			continue
		}
		info, err := os.Stat(childFull)
		if err == nil {
			if !s.addSitemapEntry(entries, childRel, info) {
				return
			}
			if info.IsDir() && entry.Type()&os.ModeSymlink == 0 {
				s.walkSitemapDir(root, childFull, childRel, entries)
			}
		}
	}
}

func pageDataToProto(page domain.PageData) *contracts.PageData {
	return &contracts.PageData{
		Header: &contracts.Header{
			Title:     page.Header.Title,
			Extension: extensionToProto(page.Header.Extension),
		},
		Page: &contracts.Page{
			Title:       page.Page.Title,
			Description: page.Page.Description,
			Html:        page.Page.Html,
			Css:         page.Page.Css,
			Js:          page.Page.Js,
			Cover:       page.Page.Cover,
		},
		Config: &contracts.PageConfig{
			HideItems:           page.Config.HideItems,
			HeaderExtendContent: page.Config.HeaderExtendContent,
			FooterExtendContent: page.Config.FooterExtendContent,
		},
		Footer: extensionToProto(page.Footer),
		Resource: &contracts.PageResource{
			Type:           page.Resource.Type,
			ContentPath:    page.Resource.ContentPath,
			Content:        page.Resource.Content,
			Markdown:       page.Resource.Markdown,
			Path:           page.Resource.Path,
			Name:           page.Resource.Name,
			Kind:           page.Resource.Kind,
			CoverPath:      page.Resource.CoverPath,
			MarkdownLoaded: page.Resource.MarkdownLoaded,
			IsGit:          page.Resource.IsGit,
			GitFailed:      page.Resource.GitFailed,
		},
		Resources:        childResourcesToProto(page.Resources),
		DemotedResources: childResourcesToProto(page.DemotedResources),
		HiddenResources:  childResourcesToProto(page.HiddenResources),
		Sections:         sectionsToProto(page.Sections),
	}
}

func extensionToProto(ext domain.PageExtension) *contracts.LoadedExtension {
	return &contracts.LoadedExtension{
		Markdown: ext.Markdown,
		Html:     ext.HTML,
	}
}

func childResourcesToProto(items []domain.ChildResource) []*contracts.ChildResource {
	out := make([]*contracts.ChildResource, len(items))
	for i, item := range items {
		out[i] = &contracts.ChildResource{
			Id:            item.ID,
			Path:          item.Path,
			Title:         item.Title,
			Description:   item.Description,
			Cover:         item.Cover,
			CoverIsVideo:  item.CoverIsVideo,
			IsDir:         item.IsDir,
			Badge:         item.Badge,
			Expanded:      item.Expanded,
			DividerBefore: item.DividerBefore,
			IsGit:         item.IsGit,
			GitFailed:     item.GitFailed,
		}
	}
	return out
}

func sectionsToProto(sections []domain.Section) []*contracts.Section {
	out := make([]*contracts.Section, len(sections))
	for i, section := range sections {
		out[i] = &contracts.Section{
			Label:     section.Label,
			Slug:      section.Slug,
			Resources: childResourcesToProto(section.Resources),
			Demoted:   childResourcesToProto(section.Demoted),
		}
	}
	return out
}

func (s *Server) ListGitRepositories(_ context.Context, _ *contracts.ListGitRepositoriesRequest) (*contracts.ListGitRepositoriesResponse, error) {
	if err := s.requireFeature(domain.FeatureCoreGit); err != nil {
		return nil, err
	}
	cfg, err := s.store.Config()
	if err != nil {
		s.logger.Warn("invalid uploads config", "error", err)
		return nil, status.Error(codes.InvalidArgument, "invalid uploads config")
	}
	paths := make([]string, 0, len(cfg.Git))
	for path := range cfg.Git {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	repos := make([]*contracts.GitRepositoryConfig, 0, len(paths))
	for _, path := range paths {
		repos = append(repos, &contracts.GitRepositoryConfig{Path: path, OriginUrl: cfg.Git[path].OriginURL})
	}
	return &contracts.ListGitRepositoriesResponse{Repositories: repos}, nil
}

func (s *Server) SyncGitRepositories(_ context.Context, req *contracts.SyncGitRepositoriesRequest) (*contracts.SyncGitRepositoriesResponse, error) {
	if err := s.requireFeature(domain.FeatureWorkerGit); err != nil {
		return nil, err
	}
	states := make([]domain.GitRepositoryState, len(req.GetRepositories()))
	for i, repo := range req.GetRepositories() {
		states[i] = domain.GitRepositoryState{
			Path:          repo.GetPath(),
			OriginURL:     repo.GetOriginUrl(),
			Head:          repo.GetHead(),
			LastPullAt:    protoTime(repo.GetLastPullAt()),
			LastAttemptAt: protoTime(repo.GetLastAttemptAt()),
			Error:         repo.GetError(),
		}
	}
	if err := s.git.SyncRepositories(states); err != nil {
		return nil, gitError(err)
	}
	return &contracts.SyncGitRepositoriesResponse{}, nil
}

func (s *Server) ClaimGitPulls(_ context.Context, req *contracts.ClaimGitPullsRequest) (*contracts.ClaimGitPullsResponse, error) {
	if err := s.requireFeature(domain.FeatureWorkerGit); err != nil {
		return nil, err
	}
	limit := int(req.GetLimit())
	if limit <= 0 {
		limit = 1
	}
	commands := s.git.Claim(limit)
	out := make([]*contracts.GitPullCommand, len(commands))
	for i, cmd := range commands {
		out[i] = &contracts.GitPullCommand{Id: cmd.ID, Path: cmd.Path, OriginUrl: cmd.OriginURL}
	}
	return &contracts.ClaimGitPullsResponse{Commands: out}, nil
}

func (s *Server) CompleteGitPull(_ context.Context, req *contracts.CompleteGitPullRequest) (*contracts.CompleteGitPullResponse, error) {
	if err := s.requireFeature(domain.FeatureWorkerGit); err != nil {
		return nil, err
	}
	err := s.git.Complete(domain.GitPullResult{
		ID:          req.GetId(),
		Path:        req.GetPath(),
		Head:        req.GetHead(),
		Success:     req.GetSuccess(),
		Error:       req.GetError(),
		AttemptedAt: protoTime(req.GetAttemptedAt()),
		PulledAt:    protoTime(req.GetPulledAt()),
	})
	if err != nil {
		return nil, gitError(err)
	}
	return &contracts.CompleteGitPullResponse{}, nil
}

func (s *Server) ReportResourceChanges(_ context.Context, req *contracts.ReportResourceChangesRequest) (*contracts.ReportResourceChangesResponse, error) {
	if err := s.requireFeature(domain.FeatureWorkerGit); err != nil {
		return nil, err
	}
	if err := s.requireFeature(domain.FeatureCoreEvents); err != nil {
		return nil, err
	}
	count, err := s.events.RecordResourceChanges(req.GetSource(), req.GetPaths())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	return &contracts.ReportResourceChangesResponse{Recorded: uint32(count)}, nil
}

func (s *Server) ReportResourceDeletes(_ context.Context, req *contracts.ReportResourceChangesRequest) (*contracts.ReportResourceChangesResponse, error) {
	if err := s.requireFeature(domain.FeatureWorkerGit); err != nil {
		return nil, err
	}
	if err := s.requireFeature(domain.FeatureCoreEvents); err != nil {
		return nil, err
	}
	count, err := s.events.RecordResourceDeletes(req.GetSource(), req.GetPaths())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	return &contracts.ReportResourceChangesResponse{Recorded: uint32(count)}, nil
}

func protoTime(t *timestamppb.Timestamp) time.Time {
	if t == nil {
		return time.Time{}
	}
	return t.AsTime()
}

func gitError(err error) error {
	switch {
	case errors.Is(err, gitstate.ErrInvalidArgument):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, gitstate.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}

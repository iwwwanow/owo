package worker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

var lstatFile = os.Lstat

// Scanner reconciles repository stat snapshots in SQLite.
type Scanner struct {
	root  string
	store *SnapshotStore
}

// NewScanner creates a snapshot scanner rooted at uploads.
func NewScanner(root string, store *SnapshotStore) *Scanner {
	return &Scanner{root: root, store: store}
}

// Initialized reports whether repoPath already has a recorded baseline.
func (s *Scanner) Initialized(ctx context.Context, repoPath string) (bool, error) {
	if s == nil || s.store == nil {
		return false, errors.New("snapshot store is nil")
	}
	return s.store.IsInitialized(ctx, repoPath)
}

// ScanRepo walks one repository, updates its snapshot and returns changed
// uploads-relative paths for resource.changed events. Suppressed paths are
// updated silently (used after a known git diff).
func (s *Scanner) ScanRepo(ctx context.Context, repoPath string, suppress map[string]bool) ([]string, error) {
	if !domain.ValidGitPath(repoPath) {
		return nil, fmt.Errorf("invalid repository path %q", repoPath)
	}
	if s.store == nil {
		return nil, errors.New("snapshot store is nil")
	}
	rootFull := filepath.Join(s.root, filepath.FromSlash(repoPath))
	rootInfo, err := os.Lstat(rootFull)
	if err != nil {
		return nil, fmt.Errorf("stat repository root: %w", err)
	}
	if rootInfo.Mode()&os.ModeSymlink != 0 || !rootInfo.IsDir() {
		return nil, fmt.Errorf("repository root %q is not a directory", repoPath)
	}
	existing, initialized, err := s.store.LoadSnapshot(ctx, repoPath)
	if err != nil {
		return nil, err
	}
	current := make(map[string]SnapshotEntry)
	err = filepath.WalkDir(rootFull, func(full string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Name() == ".git" || entry.Name() == domain.ServiceTmpDir || domain.IsSensitiveUploadName(entry.Name()) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(rootFull, full)
		if rel == "." {
			return nil
		}
		info, err := lstatFile(full)
		if err != nil {
			return err
		}
		sig, err := signatureFromInfo(info)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		sig.RepoPath = repoPath
		sig.Path = rel
		sig.MaxMtimeNS = sig.MtimeNS
		current[rel] = sig
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk repository %q: %w", repoPath, err)
	}
	updateParentMaxMtime(current)

	if !initialized {
		deletes := missingPaths(existing, current)
		if err := s.store.ApplySnapshot(ctx, repoPath, current, deletes, true); err != nil {
			return nil, err
		}
		return nil, nil
	}

	upserts := make(map[string]SnapshotEntry)
	events := make(map[string]struct{})
	for rel, next := range current {
		old, ok := existing[rel]
		if !ok {
			upserts[rel] = next
			addEvent(events, repoPath, rel, suppress)
			continue
		}
		if sameSignature(old, next) {
			if next.IsDir && old.MaxMtimeNS != next.MaxMtimeNS {
				next.SHA256 = old.SHA256
				upserts[rel] = next
			}
			continue
		}
		event := true
		mode := os.FileMode(next.Mode)
		if !next.IsDir && mode.IsRegular() && old.SHA256 != "" {
			hash, err := hashFile(filepath.Join(rootFull, filepath.FromSlash(rel)))
			if err != nil {
				return nil, err
			}
			next.SHA256 = hash
			if hash == old.SHA256 {
				event = false
			}
		} else if !next.IsDir && mode.IsRegular() {
			hash, err := hashFile(filepath.Join(rootFull, filepath.FromSlash(rel)))
			if err != nil {
				return nil, err
			}
			next.SHA256 = hash
		}
		upserts[rel] = next
		if event {
			addEvent(events, repoPath, rel, suppress)
		}
	}
	deletes := missingPaths(existing, current)
	for _, rel := range deletes {
		addEvent(events, repoPath, rel, suppress)
	}
	if err := s.store.ApplySnapshot(ctx, repoPath, upserts, deletes, false); err != nil {
		return nil, err
	}
	return sortedEvents(events), nil
}

func signatureFromInfo(info os.FileInfo) (SnapshotEntry, error) {
	if info == nil {
		return SnapshotEntry{}, errors.New("nil file info")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return SnapshotEntry{}, errors.New("unsupported file stat")
	}
	return SnapshotEntry{
		IsDir:   info.IsDir(),
		MtimeNS: stat.Mtim.Sec*1e9 + stat.Mtim.Nsec,
		CtimeNS: stat.Ctim.Sec*1e9 + stat.Ctim.Nsec,
		Size:    stat.Size,
		Inode:   int64(stat.Ino),
		Mode:    uint32(info.Mode()),
	}, nil
}

func sameSignature(a, b SnapshotEntry) bool {
	return a.IsDir == b.IsDir && a.MtimeNS == b.MtimeNS && a.CtimeNS == b.CtimeNS &&
		a.Size == b.Size && a.Inode == b.Inode && a.Mode == b.Mode
}

func updateParentMaxMtime(entries map[string]SnapshotEntry) {
	paths := make([]string, 0, len(entries))
	for rel := range entries {
		paths = append(paths, rel)
	}
	sort.Slice(paths, func(i, j int) bool {
		di, dj := strings.Count(paths[i], "/"), strings.Count(paths[j], "/")
		if di != dj {
			return di > dj
		}
		return paths[i] > paths[j]
	})
	for _, rel := range paths {
		parent := path.Dir(rel)
		if parent == "." || parent == "" {
			continue
		}
		entry := entries[rel]
		parentEntry, ok := entries[parent]
		if !ok || !parentEntry.IsDir {
			continue
		}
		if entry.MaxMtimeNS > parentEntry.MaxMtimeNS {
			parentEntry.MaxMtimeNS = entry.MaxMtimeNS
		}
		entries[parent] = parentEntry
	}
}

func missingPaths(existing, current map[string]SnapshotEntry) []string {
	deletes := make([]string, 0)
	for rel := range existing {
		if _, ok := current[rel]; !ok {
			deletes = append(deletes, rel)
		}
	}
	sort.Strings(deletes)
	return deletes
}

func addEvent(events map[string]struct{}, repoPath, rel string, suppress map[string]bool) {
	full := repoPath + "/" + rel
	if suppress[full] {
		return
	}
	events[full] = struct{}{}
}

func sortedEvents(events map[string]struct{}) []string {
	out := make([]string, 0, len(events))
	for item := range events {
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}

func hashFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("hash file %q: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", fmt.Errorf("hash file %q: %w", path, err)
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

package worker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// SnapshotEntry is one file or directory row in the worker snapshot.
type SnapshotEntry struct {
	RepoPath   string
	Path       string
	IsDir      bool
	MtimeNS    int64
	CtimeNS    int64
	Size       int64
	Inode      int64
	Mode       uint32
	MaxMtimeNS int64
	SHA256     string
}

var (
	sqlOpen  = sql.Open
	rowsErr  = func(rows *sql.Rows) error { return rows.Err() }
	txCommit = func(tx *sql.Tx) error { return tx.Commit() }
)

// SnapshotStore persists worker stat snapshots in SQLite.
type SnapshotStore struct {
	db *sql.DB
}

// OpenSnapshotStore opens or creates the worker SQLite database.
func OpenSnapshotStore(path string) (*SnapshotStore, error) {
	if path == "" {
		return nil, errors.New("empty snapshot db path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create snapshot db dir: %w", err)
	}
	db, err := sqlOpen("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open snapshot db: %w", err)
	}
	db.SetMaxOpenConns(1)
	store := &SnapshotStore{db: db}
	if err := store.init(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *SnapshotStore) init() error {
	for _, stmt := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA busy_timeout=5000",
		`CREATE TABLE IF NOT EXISTS snapshot (
			repo_path TEXT NOT NULL,
			path TEXT NOT NULL,
			is_dir INTEGER NOT NULL,
			mtime_ns INTEGER NOT NULL,
			ctime_ns INTEGER NOT NULL,
			size INTEGER NOT NULL,
			inode INTEGER NOT NULL,
			mode INTEGER NOT NULL,
			max_mtime_ns INTEGER NOT NULL DEFAULT 0,
			sha256 TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (repo_path, path)
		)`,
		`CREATE TABLE IF NOT EXISTS meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("init snapshot db: %w", err)
		}
	}
	return nil
}

// Close closes the underlying database.
func (s *SnapshotStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func baselineKey(repoPath string) string {
	return "repo_baseline:" + repoPath
}

// IsInitialized reports whether a repository baseline was recorded.
func (s *SnapshotStore) IsInitialized(ctx context.Context, repoPath string) (bool, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, baselineKey(repoPath)).Scan(&value)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("read snapshot baseline: %w", err)
	default:
		return value == "1", nil
	}
}

// LoadSnapshot loads rows and whether the repository baseline was recorded.
func (s *SnapshotStore) LoadSnapshot(ctx context.Context, repoPath string) (map[string]SnapshotEntry, bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path, is_dir, mtime_ns, ctime_ns, size, inode, mode, max_mtime_ns, sha256
		FROM snapshot WHERE repo_path = ?`, repoPath)
	if err != nil {
		return nil, false, fmt.Errorf("query snapshot: %w", err)
	}
	defer func() { _ = rows.Close() }()
	entries := make(map[string]SnapshotEntry)
	for rows.Next() {
		var entry SnapshotEntry
		entry.RepoPath = repoPath
		var isDir int
		if err := rows.Scan(&entry.Path, &isDir, &entry.MtimeNS, &entry.CtimeNS, &entry.Size, &entry.Inode, &entry.Mode, &entry.MaxMtimeNS, &entry.SHA256); err != nil {
			return nil, false, fmt.Errorf("scan snapshot: %w", err)
		}
		entry.IsDir = isDir != 0
		entries[entry.Path] = entry
	}
	if err := rowsErr(rows); err != nil {
		return nil, false, fmt.Errorf("iterate snapshot: %w", err)
	}
	var value string
	err = s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, baselineKey(repoPath)).Scan(&value)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return entries, false, nil
	case err != nil:
		return nil, false, fmt.Errorf("read snapshot baseline: %w", err)
	default:
		return entries, value == "1", nil
	}
}

// ApplySnapshot persists the changed rows in one transaction and optionally
// records the repository baseline marker.
func (s *SnapshotStore) ApplySnapshot(ctx context.Context, repoPath string, entries map[string]SnapshotEntry, deletes []string, markBaseline bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin snapshot tx: %w", err)
	}
	for _, path := range deletes {
		if _, err := tx.ExecContext(ctx, `DELETE FROM snapshot WHERE repo_path = ? AND path = ?`, repoPath, path); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("delete snapshot row: %w", err)
		}
	}
	for path, entry := range entries {
		isDir := 0
		if entry.IsDir {
			isDir = 1
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO snapshot
			(repo_path, path, is_dir, mtime_ns, ctime_ns, size, inode, mode, max_mtime_ns, sha256)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(repo_path, path) DO UPDATE SET
				is_dir=excluded.is_dir, mtime_ns=excluded.mtime_ns, ctime_ns=excluded.ctime_ns,
				size=excluded.size, inode=excluded.inode, mode=excluded.mode,
				max_mtime_ns=excluded.max_mtime_ns, sha256=excluded.sha256`,
			repoPath, path, isDir, entry.MtimeNS, entry.CtimeNS, entry.Size, entry.Inode, entry.Mode, entry.MaxMtimeNS, entry.SHA256); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("upsert snapshot row: %w", err)
		}
	}
	if markBaseline {
		if _, err := tx.ExecContext(ctx, `INSERT INTO meta (key, value) VALUES (?, '1')
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, baselineKey(repoPath)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("store snapshot baseline: %w", err)
		}
	}
	if err := txCommit(tx); err != nil {
		return fmt.Errorf("commit snapshot tx: %w", err)
	}
	return nil
}

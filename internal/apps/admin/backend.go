package admin

import (
	"context"
	"errors"
	"io"
	"time"
)

// Backend errors are mapped to HTTP status codes by the API layer.
var (
	ErrInvalidPath = errors.New("invalid path")
	ErrNotFound    = errors.New("not found")
	ErrConflict    = errors.New("conflict")
	ErrTooLarge    = errors.New("too large")
	ErrBinaryFile  = errors.New("binary file")
	ErrNotRegular  = errors.New("not a regular file")
	ErrNotSymlink  = errors.New("not a symlink")
	ErrInternal    = errors.New("internal error")
)

// FileEntry is one directory entry shown by the file listing API.
type FileEntry struct {
	Name          string    `json:"name"`
	Path          string    `json:"path"`
	Type          string    `json:"type"`
	Size          int64     `json:"size"`
	Mtime         time.Time `json:"mtime"`
	SymlinkTarget string    `json:"symlinkTarget,omitempty"`
	Broken        bool      `json:"broken,omitempty"`
	External      bool      `json:"external,omitempty"`
}

// FileStat describes a file, directory or symlink inside uploads.
type FileStat struct {
	Path          string    `json:"path"`
	Type          string    `json:"type"`
	Size          int64     `json:"size"`
	Mtime         time.Time `json:"mtime"`
	SymlinkTarget string    `json:"symlinkTarget,omitempty"`
	Broken        bool      `json:"broken,omitempty"`
	External      bool      `json:"external,omitempty"`
}

// WritePrecondition holds optional optimistic concurrency checks for edits.
type WritePrecondition struct {
	Size  *int64
	Mtime *time.Time
}

// ReadFile is an open streaming file handle.
type ReadFile interface {
	io.ReadCloser
	Stat() FileStat
}

// FileBackend is the uploads file API used by the admin HTTP server.
type FileBackend interface {
	List(ctx context.Context, path string) ([]FileEntry, error)
	Stat(ctx context.Context, path string) (FileStat, error)
	Read(ctx context.Context, path string, maxBytes int64) ([]byte, FileStat, error)
	WriteAtomic(ctx context.Context, path string, content []byte, expected WritePrecondition) (FileStat, error)
	CreateFile(ctx context.Context, path string, content []byte) (FileStat, error)
	Mkdir(ctx context.Context, path string) error
	Rename(ctx context.Context, from, to string) error
	Delete(ctx context.Context, path string, recursive bool) error
	OpenRead(ctx context.Context, path string) (ReadFile, error)
	Upload(ctx context.Context, path string, r io.Reader, overwrite bool) (FileStat, error)
	Symlink(ctx context.Context, aliasPath, targetPath string) (string, error)
	RemoveSymlink(ctx context.Context, path string) error
	CleanupTemps(ctx context.Context) error
}

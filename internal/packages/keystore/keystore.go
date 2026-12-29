// Package keystore implements the minimal generic key storage with automatic
// generation under the instance keys directory.
package keystore

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/iwwwanow/owo/internal/packages/layout"
)

const (
	// KeySize is the generated key length in bytes.
	KeySize = 32

	dirPerm  = 0o700
	filePerm = 0o600
)

var (
	segmentPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

	lstatFn      = os.Lstat
	readFileFn   = os.ReadFile
	createTempFn = os.CreateTemp
	linkFn       = os.Link
	removeFn     = os.Remove
	mkdirFn      = os.Mkdir
	closeFn      = func(f *os.File) error { return f.Close() }
)

// Options configures a Store.
type Options struct {
	Dir          string
	Rand         io.Reader
	PathStrategy func(dir, keyID string) (string, error)
}

// Store is a concurrency-safe key store rooted at one keys directory.
type Store struct {
	mu           sync.Mutex
	dir          string
	rand         io.Reader
	pathStrategy func(dir, keyID string) (string, error)
}

// New creates a Store with crypto/rand and the default path strategy.
func New(dir string) *Store {
	return NewWithOptions(Options{Dir: dir})
}

// NewWithOptions creates a Store with injectable randomness and path strategy.
func NewWithOptions(opts Options) *Store {
	if opts.Dir != "" {
		if abs, err := filepath.Abs(opts.Dir); err == nil {
			opts.Dir = abs
		}
	}
	if opts.Rand == nil {
		opts.Rand = rand.Reader
	}
	if opts.PathStrategy == nil {
		opts.PathStrategy = defaultPathStrategy
	}
	return &Store{dir: opts.Dir, rand: opts.Rand, pathStrategy: opts.PathStrategy}
}

// Dir returns the keys root directory.
func (s *Store) Dir() string { return s.dir }

func defaultPathStrategy(dir, keyID string) (string, error) {
	return filepath.Join(dir, filepath.FromSlash(keyID)), nil
}

// ValidateKeyID validates a relative slash-separated key identifier.
func ValidateKeyID(keyID string) error {
	if err := layout.ValidateRelativePath(keyID); err != nil {
		return fmt.Errorf("invalid key id: %w", err)
	}
	for _, segment := range strings.Split(keyID, "/") {
		if segment == "." || segment == ".." || !segmentPattern.MatchString(segment) {
			return fmt.Errorf("invalid key id %q", keyID)
		}
	}
	return nil
}

// KeyPath resolves and validates the path for keyID without touching disk.
func (s *Store) KeyPath(keyID string) (string, error) {
	if err := ValidateKeyID(keyID); err != nil {
		return "", err
	}
	path, err := s.pathStrategy(s.dir, keyID)
	if err != nil {
		return "", err
	}
	if err := validateContainedPath(s.dir, path); err != nil {
		return "", err
	}
	return path, nil
}

func validateContainedPath(dir, path string) error {
	if dir == "" || path == "" {
		return errors.New("empty key directory or path")
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("key path %q must be absolute", path)
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return fmt.Errorf("resolve key path: %w", err)
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("key path %q escapes keys directory", path)
	}
	return nil
}

// EnsureKey returns the existing valid key or generates and atomically stores
// a new one. The returned slice is a copy of the key material.
func (s *Store) EnsureKey(keyID string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	path, err := s.KeyPath(keyID)
	if err != nil {
		return nil, err
	}
	if err := ensureRootDir(s.dir); err != nil {
		return nil, err
	}
	parent := filepath.Dir(path)
	if err := ensureSubdirNoSymlink(s.dir, parent); err != nil {
		return nil, err
	}
	info, err := lstatFn(path)
	if err == nil {
		return loadExistingKey(keyID, path, info)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("stat key %q: %w", keyID, err)
	}

	raw := make([]byte, KeySize)
	if _, err := io.ReadFull(s.rand, raw); err != nil {
		return nil, fmt.Errorf("generate key %q: %w", keyID, err)
	}
	if err := validateKeyMaterial(raw); err != nil {
		return nil, fmt.Errorf("generate key %q: %w", keyID, err)
	}
	temp, err := createTempFn(parent, ".owo-key-*")
	if err != nil {
		return nil, fmt.Errorf("create temp key %q: %w", keyID, err)
	}
	tempName := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = removeFn(tempName)
		}
	}()
	if _, err := temp.Write(raw); err != nil {
		_ = closeFn(temp)
		return nil, fmt.Errorf("write key %q: %w", keyID, err)
	}
	if err := closeFn(temp); err != nil {
		return nil, fmt.Errorf("close key %q: %w", keyID, err)
	}
	if err := linkFn(tempName, path); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("link key %q: %w", keyID, err)
		}
		// Another process won the race and published the key first.
		_ = removeFn(tempName)
		cleanup = false
		info, statErr := lstatFn(path)
		if statErr != nil {
			return nil, fmt.Errorf("stat key %q: %w", keyID, statErr)
		}
		return loadExistingKey(keyID, path, info)
	}
	// Deferred cleanup removes the temporary hard link; the published path
	// keeps the key material.
	return append([]byte(nil), raw...), nil
}

func loadExistingKey(keyID, path string, info os.FileInfo) ([]byte, error) {
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("key %q must not be a symlink", keyID)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("key %q is not a regular file", keyID)
	}
	if info.Mode().Perm() != filePerm {
		return nil, fmt.Errorf("key %q has permissions %o, want %o", keyID, info.Mode().Perm(), filePerm)
	}
	data, err := readFileFn(path)
	if err != nil {
		return nil, fmt.Errorf("read key %q: %w", keyID, err)
	}
	if err := validateKeyMaterial(data); err != nil {
		return nil, fmt.Errorf("key %q: %w", keyID, err)
	}
	return append([]byte(nil), data...), nil
}

func validateKeyMaterial(data []byte) error {
	if len(data) != KeySize {
		return fmt.Errorf("invalid key length %d, want %d", len(data), KeySize)
	}
	if bytes.Equal(data, make([]byte, KeySize)) {
		return errors.New("invalid all-zero key material")
	}
	return nil
}

func ensureRootDir(dir string) error {
	if dir == "" {
		return errors.New("empty keys directory")
	}
	info, err := lstatFn(dir)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("keys directory %q must not be a symlink", dir)
		}
		if !info.IsDir() {
			return fmt.Errorf("keys directory %q is not a directory", dir)
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat keys directory %q: %w", dir, err)
	}
	return mkdirOrVerifyDir(dir, dirPerm, "keys directory")
}

func mkdirOrVerifyDir(dir string, perm os.FileMode, label string) error {
	if err := mkdirFn(dir, perm); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return fmt.Errorf("create %s %q: %w", label, dir, err)
		}
		info, statErr := lstatFn(dir)
		if statErr != nil {
			return fmt.Errorf("stat %s %q: %w", label, dir, statErr)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("%s %q is not a directory", label, dir)
		}
	}
	return nil
}

func ensureSubdirNoSymlink(root, target string) error {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return fmt.Errorf("resolve key directory: %w", err)
	}
	if rel == "." {
		return nil
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("key directory %q escapes keys directory", target)
	}
	current := root
	for _, segment := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, segment)
		info, err := lstatFn(current)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("key directory %q must not be a symlink", current)
			}
			if !info.IsDir() {
				return fmt.Errorf("key director %q is not a directory", current)
			}
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("stat key directory %q: %w", current, err)
		}
		if err := mkdirOrVerifyDir(current, dirPerm, "key directory"); err != nil {
			return err
		}
	}
	return nil
}

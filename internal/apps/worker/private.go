package worker

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
	"github.com/iwwwanow/owo/internal/packages/keystore"
	"github.com/iwwwanow/owo/internal/packages/layout"
	"github.com/iwwwanow/owo/internal/packages/secretbox"
)

const (
	// PrivateSecretsKeyID is the keystore key identifier used to encrypt
	// private overlay .env payloads.
	PrivateSecretsKeyID = "secrets"

	// PrivateEnvName is the plaintext environment file uploaded by the owner.
	PrivateEnvName = ".env"
	// PrivateEnvEncryptedName is the encrypted environment file stored in the
	// private overlay.
	PrivateEnvEncryptedName = ".env.encrypted"

	privateDirPerm    = 0o755
	privateFilePerm   = 0o600
	privateGitDir     = ".git"
	privateScanPeriod = 30 * time.Second
)

var errPrivateEnvChanged = errors.New("env file changed during scan")

var privateSealFn = secretbox.Seal
var privateEnsureKeyFn = func(keysDir string) ([]byte, error) {
	return keystore.New(keysDir).EnsureKey(PrivateSecretsKeyID)
}
var privateWalkDirFn = filepath.WalkDir
var privateLstatFn = os.Lstat
var privateMkdirFn = os.Mkdir
var privateMkdirAllFn = os.MkdirAll
var privateRemoveFn = os.Remove
var privateReadFileFn = os.ReadFile
var privateStatFn = os.Stat
var privateCreateTempFn = os.CreateTemp
var privateRenameFn = os.Rename
var privateWriteFn = (*os.File).Write
var privateChmodFn = (*os.File).Chmod
var privateCloseFn = (*os.File).Close

// PrivateEnvAAD returns the additional authenticated data bound to an encrypted
// private .env payload: the clean uploads-relative slash-separated path of the
// plaintext .env file, for example "scope/.env" (or ".env" for the uploads
// root). Core module environment loading must pass the same bytes to
// secretbox.Open.
func PrivateEnvAAD(relPath string) []byte {
	return []byte(relPath)
}

// PrivateOptions configures the private overlay worker.
type PrivateOptions struct {
	UploadsDir   string
	PrivateDir   string
	KeysDir      string
	ScanInterval time.Duration
	Logger       *slog.Logger
	Features     FeatureSource
}

// PrivateWorker mirrors uploads directory structure into the private overlay
// and encrypts uploaded .env files.
type PrivateWorker struct {
	features     FeatureSource
	uploadsDir   string
	privateDir   string
	keysDir      string
	scanInterval time.Duration
	logger       *slog.Logger
	mirrored     map[string]struct{}
}

// NewPrivateWorker creates a private overlay worker with conservative defaults.
func NewPrivateWorker(opts PrivateOptions) *PrivateWorker {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.ScanInterval <= 0 {
		opts.ScanInterval = privateScanPeriod
	}
	return &PrivateWorker{
		features:     opts.Features,
		uploadsDir:   opts.UploadsDir,
		privateDir:   opts.PrivateDir,
		keysDir:      opts.KeysDir,
		scanInterval: opts.ScanInterval,
		logger:       opts.Logger,
		mirrored:     make(map[string]struct{}),
	}
}

// Run scans periodically until ctx is canceled.
func (w *PrivateWorker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.scanInterval)
	defer ticker.Stop()
	if ctx.Err() != nil {
		return
	}
	w.RunCycle(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.RunCycle(ctx)
		}
	}
}

// RunCycle mirrors uploads directories and encrypts every .env file once.
func (w *PrivateWorker) RunCycle(ctx context.Context) {
	if w.features != nil {
		status, ok, err := w.features.FeatureStatus(ctx, domain.FeatureWorkerPrivate)
		if err != nil || !ok || status.State != domain.FeatureStateActive {
			reason := status.Reason
			if err != nil {
				reason = err.Error()
			} else if !ok || reason == "" {
				reason = "feature inactive"
			}
			w.logger.Info("private worker skipped", "feature", domain.FeatureWorkerPrivate, "reason", reason)
			return
		}
	}
	if w.uploadsDir == "" || w.privateDir == "" || w.keysDir == "" {
		w.logger.Warn("private worker skipped: incomplete directories",
			"uploads", w.uploadsDir, "private", w.privateDir, "keys", w.keysDir)
		return
	}
	if ctx.Err() != nil {
		return
	}
	info, err := privateLstatFn(w.uploadsDir)
	if err != nil {
		w.logger.Warn("private worker stat uploads failed", "path", w.uploadsDir, "error", err)
		return
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		w.logger.Warn("private worker skipped: uploads is not a real directory", "path", w.uploadsDir)
		return
	}
	if err := w.ensurePrivateRoot(); err != nil {
		w.logger.Warn("private worker private directory unavailable", "error", err)
		return
	}

	current := make(map[string]struct{})
	var key []byte
	var keyErr error
	scanFailed := false
	walkErr := privateWalkDirFn(w.uploadsDir, func(full string, entry fs.DirEntry, err error) error {
		if err != nil {
			w.logger.Warn("private worker walk uploads failed", "path", full, "error", err)
			scanFailed = true
			return nil
		}
		rel, relErr := filepath.Rel(w.uploadsDir, full)
		if relErr != nil {
			w.logger.Warn("private worker resolve path failed", "path", full, "error", relErr)
			return nil
		}
		if rel == "." {
			return nil
		}
		slashRel := filepath.ToSlash(rel)
		if entry.IsDir() {
			if entry.Name() == layout.ServiceTmpDir || entry.Name() == privateGitDir {
				return filepath.SkipDir
			}
			if !w.ensureMirroredDir(slashRel) {
				return filepath.SkipDir
			}
			current[slashRel] = struct{}{}
			w.mirrored[slashRel] = struct{}{}
			return nil
		}
		if entry.Name() != PrivateEnvName || !entry.Type().IsRegular() {
			return nil
		}
		if key == nil && keyErr == nil {
			key, keyErr = privateEnsureKeyFn(w.keysDir)
			if keyErr != nil {
				w.logger.Warn("private worker ensure secrets key failed", "error", keyErr)
			}
		}
		if keyErr != nil {
			return nil
		}
		if err := w.encryptEnv(key, slashRel); err != nil {
			w.logger.Warn("private worker encrypt env failed", "path", slashRel, "error", err)
		}
		return nil
	})
	if walkErr != nil {
		w.logger.Warn("private worker scan uploads failed", "error", walkErr)
		return
	}
	if !scanFailed {
		w.pruneMirrored(current)
	}
}

func (w *PrivateWorker) ensurePrivateRoot() error {
	info, err := privateLstatFn(w.privateDir)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("private dir %q must not be a symlink", w.privateDir)
		}
		if !info.IsDir() {
			return fmt.Errorf("private dir %q is not a directory", w.privateDir)
		}
		return nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("stat private dir %q: %w", w.privateDir, err)
	}
	if err := privateMkdirAllFn(w.privateDir, privateDirPerm); err != nil {
		return fmt.Errorf("create private dir %q: %w", w.privateDir, err)
	}
	return nil
}

func (w *PrivateWorker) ensureMirroredDir(rel string) bool {
	current := w.privateDir
	for _, segment := range strings.Split(rel, "/") {
		current = filepath.Join(current, segment)
		info, err := privateLstatFn(current)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				w.logger.Warn("private worker skipped non-directory mirror target", "path", current)
				return false
			}
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) {
			w.logger.Warn("private worker stat mirror directory failed", "path", current, "error", err)
			return false
		}
		if err := privateMkdirFn(current, privateDirPerm); err != nil {
			w.logger.Warn("private worker create mirror directory failed", "path", current, "error", err)
			return false
		}
	}
	return true
}

func (w *PrivateWorker) encryptEnv(key []byte, relPath string) error {
	source := filepath.Join(w.uploadsDir, filepath.FromSlash(relPath))
	before, err := privateStatFn(source)
	if err != nil {
		return fmt.Errorf("stat %s: %w", relPath, err)
	}
	data, err := privateReadFileFn(source)
	if err != nil {
		return fmt.Errorf("read %s: %w", relPath, err)
	}
	after, err := privateStatFn(source)
	if err != nil {
		return fmt.Errorf("stat %s: %w", relPath, err)
	}
	if !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return fmt.Errorf("%s: %w", relPath, errPrivateEnvChanged)
	}
	sealed, err := privateSealFn(key, data, PrivateEnvAAD(relPath))
	if err != nil {
		return fmt.Errorf("seal %s: %w", relPath, err)
	}
	targetDir := w.privateDir
	if relDir := path.Dir(relPath); relDir != "." {
		targetDir = filepath.Join(w.privateDir, filepath.FromSlash(relDir))
	}
	target := filepath.Join(targetDir, PrivateEnvEncryptedName)
	if err := writePrivateFileAtomic(target, sealed); err != nil {
		return fmt.Errorf("write %s: %w", relPath, err)
	}
	if err := privateRemoveFn(source); err != nil {
		return fmt.Errorf("remove %s: %w", relPath, err)
	}
	return nil
}

func writePrivateFileAtomic(target string, data []byte) error {
	temp, err := privateCreateTempFn(filepath.Dir(target), ".env.encrypted-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = privateRemoveFn(tempName)
		}
	}()
	if _, err := privateWriteFn(temp, data); err != nil {
		_ = privateCloseFn(temp)
		return err
	}
	if err := privateChmodFn(temp, privateFilePerm); err != nil {
		_ = privateCloseFn(temp)
		return err
	}
	if err := privateCloseFn(temp); err != nil {
		return err
	}
	if err := privateRenameFn(tempName, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (w *PrivateWorker) pruneMirrored(current map[string]struct{}) {
	stale := make([]string, 0)
	for rel := range w.mirrored {
		if _, ok := current[rel]; !ok {
			stale = append(stale, rel)
		}
	}
	sort.Slice(stale, func(i, j int) bool {
		di := strings.Count(stale[i], "/")
		dj := strings.Count(stale[j], "/")
		if di != dj {
			return di > dj
		}
		return stale[i] < stale[j]
	})
	for _, rel := range stale {
		target := filepath.Join(w.privateDir, filepath.FromSlash(rel))
		err := privateRemoveFn(target)
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			delete(w.mirrored, rel)
			continue
		}
		if !errors.Is(err, syscall.ENOTEMPTY) && !errors.Is(err, syscall.EEXIST) {
			w.logger.Warn("private worker remove stale mirror directory failed", "path", rel, "error", err)
		}
	}
}

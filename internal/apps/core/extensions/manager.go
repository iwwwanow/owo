// Package extensions implements the core extension manager: filesystem
// inspection, revision storage and headless management operations.
package extensions

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/domain"
	ext "github.com/iwwwanow/owo/internal/packages/extensions"
	"github.com/iwwwanow/owo/internal/packages/layout"
)

const (
	revisionSchema = 1
	metaSuffix     = ".meta.json"
	stateFileName  = "state.json"
	backupDirName  = "backup"
	snapshotDir    = "snapshot"
	activeDirName  = "active"
)

var (
	lstatFn             = os.Lstat
	readFileFn          = os.ReadFile
	writeFileFn         = os.WriteFile
	mkdirFn             = os.Mkdir
	mkdirAllFn          = os.MkdirAll
	mkdirTempFn         = os.MkdirTemp
	renameFn            = os.Rename
	removeFn            = os.Remove
	removeAllFn         = os.RemoveAll
	readDirFn           = os.ReadDir
	createTempFn        = os.CreateTemp
	closeFileFn         = func(f *os.File) error { return f.Close() }
	openFileExclusiveFn = func(name string, perm os.FileMode) (*os.File, error) {
		return os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	}
	openReadFn = func(name string) (io.ReadCloser, error) { return os.Open(name) }
	nowFn      = time.Now
)

var httpNewRequestFn = http.NewRequest

// Options configures the extension manager.
type Options struct {
	Paths                    layout.Paths
	Logger                   *slog.Logger
	NativeCatalogURL         string
	CommunityCatalogURL      string
	CatalogArchiveMaxBytes   int64
	CatalogExtractedMaxBytes int64
	CatalogMaxFiles          int64
	CatalogHTTPTimeout       time.Duration
	CatalogFetcher           CatalogFetcher
}

// Manager owns extension state under the uploads and extensions directories.
type Manager struct {
	mu                       sync.Mutex
	paths                    layout.Paths
	logger                   *slog.Logger
	nativeCatalogURL         string
	communityCatalogURL      string
	catalogArchiveMaxBytes   int64
	catalogExtractedMaxBytes int64
	catalogMaxFiles          int64
	catalogHTTPTimeout       time.Duration
	catalogFetcher           CatalogFetcher
}

// New creates a manager. Layout directories must be prepared separately with
// Paths.Ensure; Recover should be called at service startup.
func New(opts Options) *Manager {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	nativeURL := opts.NativeCatalogURL
	if nativeURL == "" {
		nativeURL = config.DefaultNativeCatalogURL
	}
	archiveMax := opts.CatalogArchiveMaxBytes
	if archiveMax <= 0 {
		archiveMax = config.DefaultCatalogArchiveMaxBytes
	}
	extractedMax := opts.CatalogExtractedMaxBytes
	if extractedMax <= 0 {
		extractedMax = config.DefaultCatalogExtractedMaxBytes
	}
	maxFiles := opts.CatalogMaxFiles
	if maxFiles <= 0 {
		maxFiles = config.DefaultCatalogMaxFiles
	}
	httpTimeout := opts.CatalogHTTPTimeout
	if httpTimeout <= 0 {
		httpTimeout = config.DefaultCatalogHTTPTimeout
	}
	fetcher := opts.CatalogFetcher
	if fetcher == nil {
		fetcher = NewHTTPCatalogFetcher(httpTimeout, nil)
	}
	return &Manager{
		paths:                    opts.Paths,
		logger:                   logger,
		nativeCatalogURL:         nativeURL,
		communityCatalogURL:      opts.CommunityCatalogURL,
		catalogArchiveMaxBytes:   archiveMax,
		catalogExtractedMaxBytes: extractedMax,
		catalogMaxFiles:          maxFiles,
		catalogHTTPTimeout:       httpTimeout,
		catalogFetcher:           fetcher,
	}
}

// Paths returns the paths used by the manager.
func (m *Manager) Paths() layout.Paths { return m.paths }

type revisionMeta struct {
	Schema      int        `json:"schema"`
	SourceKind  string     `json:"sourceKind"`
	Source      string     `json:"source"`
	Location    string     `json:"location,omitempty"`
	Pin         string     `json:"pin,omitempty"`
	ModulePath  string     `json:"modulePath"`
	ContentHash string     `json:"contentHash"`
	Status      string     `json:"status"`
	InstalledAt time.Time  `json:"installedAt"`
	CommittedAt *time.Time `json:"committedAt,omitempty"`
}

// txState records an active-copy replacement transaction for crash recovery.
type txState struct {
	Target          string `json:"target"`
	TargetDir       string `json:"targetDir,omitempty"`
	RevisionDir     string `json:"revisionDir"`
	RevisionMeta    string `json:"revisionMeta"`
	RevisionCreated bool   `json:"revisionCreated"`
	TargetExisted   bool   `json:"targetExisted"`
}

func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func revisionPaths(extRoot, sourceURL, modulePath, contentHash string) (string, string) {
	dir := filepath.Join(extRoot, sha256Hex(sourceURL), sha256Hex(modulePath), contentHash)
	return dir, dir + metaSuffix
}

func metaPayloadDir(metaPath string) string {
	return strings.TrimSuffix(metaPath, metaSuffix)
}

func pathExists(filePath string) (bool, error) {
	_, err := lstatFn(filePath)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func resolveNoSymlink(root, rel string) (string, error) {
	if err := layout.ValidateUploadsPath(rel); err != nil {
		return "", fmt.Errorf("%w: %v", ext.ErrInvalidArgument, err)
	}
	current := root
	for _, segment := range strings.Split(rel, "/") {
		current = filepath.Join(current, segment)
		info, err := lstatFn(current)
		if err != nil {
			if errors.Is(err, syscall.ENOTDIR) {
				return "", fmt.Errorf("%w: parent component is not a directory", ext.ErrInvalidArgument)
			}
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%w: symlink components are not allowed", ext.ErrInvalidArgument)
		}
	}
	return current, nil
}

func ensureParentDirs(root, rel string) (string, error) {
	if err := layout.ValidateUploadsPath(rel); err != nil {
		return "", fmt.Errorf("%w: %v", ext.ErrInvalidArgument, err)
	}
	parent := path.Dir(rel)
	current := root
	if parent != "." {
		for _, segment := range strings.Split(parent, "/") {
			current = filepath.Join(current, segment)
			info, err := lstatFn(current)
			if err == nil {
				if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
					return "", fmt.Errorf("%w: target parent %q is not a directory", ext.ErrInvalidArgument, current)
				}
				continue
			}
			if !errors.Is(err, os.ErrNotExist) {
				return "", fmt.Errorf("stat target parent %q: %w", current, err)
			}
			if err := mkdirFn(current, 0o755); err != nil {
				return "", fmt.Errorf("create target parent %q: %w", current, err)
			}
		}
	}
	return filepath.Join(root, filepath.FromSlash(rel)), nil
}

func validateTargetAndSource(req ext.InstallRequest) error {
	switch req.SourceKind {
	case ext.SourceLocal:
		if err := layout.ValidateUploadsPath(req.Path); err != nil {
			return fmt.Errorf("%w: %v", ext.ErrInvalidArgument, err)
		}
		if err := layout.ValidateUploadsPath(req.Location); err != nil {
			return fmt.Errorf("%w: %v", ext.ErrInvalidArgument, err)
		}
		if req.Location == req.Path || strings.HasPrefix(req.Location, req.Path+"/") || strings.HasPrefix(req.Path, req.Location+"/") {
			return fmt.Errorf("%w: source and target must not be equal or nested", ext.ErrInvalidArgument)
		}
	case ext.SourceNative, ext.SourceCommunity:
		if err := layout.ValidateUploadsPath(req.Path); err != nil {
			return fmt.Errorf("%w: %v", ext.ErrInvalidArgument, err)
		}
	default:
		return fmt.Errorf("%w: unsupported source kind %q", ext.ErrInvalidArgument, req.SourceKind)
	}
	return nil
}

func (m *Manager) recoverLocked() error {
	if err := m.recoverTempLocked(); err != nil {
		return fmt.Errorf("recover staging: %w", err)
	}
	if err := m.recoverRevisionsLocked(); err != nil {
		return fmt.Errorf("recover revisions: %w", err)
	}
	return nil
}

// Recover cleans orphan staging/backup directories and uncommitted revisions.
func (m *Manager) Recover() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.recoverLocked()
}

func (m *Manager) recoverRevisionsLocked() error {
	return m.cleanRevisionDir(m.paths.Extensions, 0)
}

func (m *Manager) cleanRevisionDir(dir string, depth int) error {
	entries, err := readDirFn(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if depth == 2 {
		for _, entry := range entries {
			name := entry.Name()
			full := filepath.Join(dir, name)
			if strings.HasSuffix(name, metaSuffix) {
				payload := strings.TrimSuffix(full, metaSuffix)
				if exists, err := pathExists(payload); err == nil && !exists {
					_ = removeFn(full)
				}
				continue
			}
			if !entry.IsDir() {
				continue
			}
			metaPath := full + metaSuffix
			meta, metaErr := readMeta(metaPath)
			if metaErr == nil && meta.Status == "committed" && meta.ContentHash == name {
				continue
			}
			_ = removeAllFn(full)
			_ = removeFn(metaPath)
		}
		return nil
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		full := filepath.Join(dir, entry.Name())
		if err := m.cleanRevisionDir(full, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func cleanupTmpRoot(uploadsRoot string) {
	_ = removeFn(filepath.Join(uploadsRoot, layout.ServiceTmpDir))
}

func (m *Manager) recoverTempLocked() error {
	tmpRoot := filepath.Join(m.paths.Uploads, layout.ServiceTmpDir)
	info, lstatErr := lstatFn(tmpRoot)
	if lstatErr != nil {
		if !errors.Is(lstatErr, os.ErrNotExist) {
			m.logger.Warn("extension staging directory unavailable", "path", tmpRoot, "error", lstatErr)
		}
		return nil
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		m.logger.Warn("extension staging path is not a directory", "path", tmpRoot)
		return nil
	}
	entries, err := readDirFn(tmpRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		txDir := filepath.Join(tmpRoot, entry.Name())
		info, lstatErr := lstatFn(txDir)
		if lstatErr != nil {
			if !errors.Is(lstatErr, os.ErrNotExist) {
				m.logger.Warn("extension staging entry skipped", "path", txDir, "error", lstatErr)
			}
			continue
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			_ = removeAllFn(txDir)
			continue
		}
		if err := m.recoverTxLocked(txDir); err != nil {
			return err
		}
		_ = removeAllFn(txDir)
	}
	cleanupTmpRoot(m.paths.Uploads)
	return nil
}

func (m *Manager) recoverTxLocked(txDir string) error {
	stateData, err := readFileFn(filepath.Join(txDir, stateFileName))
	if err != nil {
		return nil
	}
	var state txState
	if err := json.Unmarshal(stateData, &state); err != nil {
		return nil
	}
	targetRel := state.Target
	if state.TargetDir != "" {
		targetRel = state.TargetDir
	}
	if err := layout.ValidateUploadsPath(targetRel); err != nil {
		return nil
	}
	targetFull, err := ensureParentDirs(m.paths.Uploads, targetRel)
	if err != nil {
		return err
	}
	backup := filepath.Join(txDir, backupDirName)
	hasBackup, err := pathExists(backup)
	if err != nil {
		return err
	}
	hasActive, err := pathExists(targetFull)
	if err != nil {
		return err
	}
	meta, metaErr := readMeta(state.RevisionMeta)
	revCommitted := metaErr == nil && meta.Status == "committed"

	if hasBackup {
		backupInfo, backupErr := lstatFn(backup)
		if backupErr != nil || backupInfo.Mode()&os.ModeSymlink != 0 || !backupInfo.IsDir() {
			m.logger.Warn("ignoring invalid extension backup", "path", backup, "error", backupErr)
			return nil
		}
		if revCommitted {
			if !hasActive {
				if err := renameFn(backup, targetFull); err != nil {
					return err
				}
				if state.RevisionCreated {
					removeRevision(state.RevisionMeta)
				}
				return nil
			}
			if err := writeActiveRevisionFromMeta(m.paths.Extensions, state.Target, state.RevisionMeta); err != nil {
				return err
			}
			return nil
		}
		if hasActive {
			if err := removeAllFn(targetFull); err != nil {
				return err
			}
		}
		if err := renameFn(backup, targetFull); err != nil {
			return err
		}
		if state.RevisionCreated {
			removeRevision(state.RevisionMeta)
		}
		return nil
	}
	if state.RevisionCreated && !revCommitted {
		if state.TargetExisted {
			removeRevision(state.RevisionMeta)
			return nil
		}
		if !hasActive {
			removeRevision(state.RevisionMeta)
			return nil
		}
		if metaErr != nil {
			_ = removeAllFn(targetFull)
			removeRevision(state.RevisionMeta)
			removeActiveRevisionState(m.paths.Extensions, state.Target)
			return nil
		}
		t := nowFn()
		meta.Status = "committed"
		meta.CommittedAt = &t
		if err := writeMetaAtomic(state.RevisionMeta, meta); err != nil {
			return err
		}
		if err := writeActiveRevisionState(m.paths.Extensions, activeRevisionState{
			ModulePath:  state.Target,
			SourceKind:  meta.SourceKind,
			Source:      meta.Source,
			Location:    meta.Location,
			Pin:         meta.Pin,
			ContentHash: meta.ContentHash,
		}); err != nil {
			return err
		}
	}
	return nil
}

func removeRevision(metaPath string) {
	_ = removeAllFn(metaPayloadDir(metaPath))
	_ = removeFn(metaPath)
}

func readMeta(metaPath string) (revisionMeta, error) {
	data, err := readFileFn(metaPath)
	if err != nil {
		return revisionMeta{}, err
	}
	var meta revisionMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return revisionMeta{}, err
	}
	return meta, nil
}

func writeMetaAtomic(metaPath string, meta revisionMeta) error {
	data, _ := json.Marshal(meta)
	temp, err := createTempFn(filepath.Dir(metaPath), ".meta-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = removeFn(tempName)
		}
	}()
	if _, err := temp.Write(data); err != nil {
		_ = closeFileFn(temp)
		return err
	}
	if err := closeFileFn(temp); err != nil {
		return err
	}
	if err := renameFn(tempName, metaPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func copyTreeContents(srcRoot, dstRoot string, skipTopConfig bool) error {
	return copyDirLevel(srcRoot, dstRoot, skipTopConfig)
}

func copyDirLevel(srcDir, dstDir string, top bool) error {
	entries, err := readDirFn(srcDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if top && name == domain.ConfigFileYAML {
			continue
		}
		srcFull := filepath.Join(srcDir, name)
		info, err := lstatFn(srcFull)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlink in source %q", ext.ErrInvalidArgument, name)
		}
		dstFull := filepath.Join(dstDir, name)
		if info.IsDir() {
			if err := mkdirFn(dstFull, 0o755); err != nil {
				return err
			}
			if err := copyDirLevel(srcFull, dstFull, false); err != nil {
				return err
			}
			continue
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%w: irregular file in source %q", ext.ErrInvalidArgument, name)
		}
		data, err := readFileFn(srcFull)
		if err != nil {
			return err
		}
		if err := writeFileFn(dstFull, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

type hashTransformer func(rel string, data []byte) ([]byte, error)

func hashTree(root string, transform hashTransformer) (string, error) {
	h := sha256.New()
	var walk func(dir, prefix string) error
	walk = func(dir, prefix string) error {
		entries, err := readDirFn(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			name := entry.Name()
			rel := name
			if prefix != "" {
				rel = prefix + "/" + name
			}
			full := filepath.Join(dir, name)
			info, err := lstatFn(full)
			if err != nil {
				return err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return errors.New("symlink in tree")
			}
			if info.IsDir() {
				h.Write([]byte("d\x00" + rel + "\x00"))
				if err := walk(full, rel); err != nil {
					return err
				}
				continue
			}
			if !info.Mode().IsRegular() {
				return errors.New("irregular file in tree")
			}
			data, err := readFileFn(full)
			if err != nil {
				return err
			}
			if transform != nil {
				data, err = transform(rel, data)
				if err != nil {
					return err
				}
			}
			h.Write([]byte("f\x00" + rel + "\x00"))
			var size [8]byte
			binary.BigEndian.PutUint64(size[:], uint64(len(data)))
			h.Write(size[:])
			h.Write(data)
		}
		return nil
	}
	if err := walk(root, ""); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (m *Manager) newTx() (string, error) {
	tmpRoot, err := ensureServiceTmp(m.paths.Uploads)
	if err != nil {
		return "", err
	}
	return mkdirTempFn(tmpRoot, "op-")
}

func ensureServiceTmp(uploadsRoot string) (string, error) {
	tmpRoot := filepath.Join(uploadsRoot, layout.ServiceTmpDir)
	if info, err := lstatFn(tmpRoot); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return "", fmt.Errorf("staging path %q is not a directory", tmpRoot)
		}
	} else if errors.Is(err, os.ErrNotExist) {
		if err := mkdirFn(tmpRoot, 0o700); err != nil {
			return "", fmt.Errorf("create staging directory: %w", err)
		}
	} else {
		return "", fmt.Errorf("stat staging directory: %w", err)
	}
	return tmpRoot, nil
}

func writeTempAtomic(dstPath, tempDir string, data []byte, perm os.FileMode) error {
	temp, err := createTempFn(tempDir, ".config-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = removeFn(tempName)
		}
	}()
	_ = temp.Chmod(perm)
	if _, err := temp.Write(data); err != nil {
		_ = closeFileFn(temp)
		return err
	}
	if err := closeFileFn(temp); err != nil {
		return err
	}
	if err := renameFn(tempName, dstPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func readConfigFile(configPath string) ([]byte, error) {
	info, err := lstatFn(configPath)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("config.yaml must be a regular file")
	}
	return readFileFn(configPath)
}

func extensionConfigPath(rootFull string) (moduleDir, configPath string) {
	moduleDir = rootFull
	configPath = filepath.Join(rootFull, domain.ConfigFileYAML)
	metaConfig := filepath.Join(rootFull, ".meta", domain.ConfigFileYAML)
	if _, err := lstatFn(metaConfig); err == nil || !errors.Is(err, os.ErrNotExist) {
		moduleDir = filepath.Join(rootFull, ".meta")
		configPath = metaConfig
	}
	return moduleDir, configPath
}

func (m *Manager) buildStatusLocked(rel string) ext.Status {
	rootFull := filepath.Join(m.paths.Uploads, filepath.FromSlash(rel))
	moduleDir, configPath := extensionConfigPath(rootFull)
	status := ext.Status{Path: rel}
	data, err := readConfigFile(configPath)
	if err != nil {
		status.Error = err.Error()
		return status
	}
	parsed, err := ext.ParseConfig(data)
	if err != nil {
		status.Error = err.Error()
		return status
	}
	manifest := parsed.Manifest
	owner := parsed.Owner
	status.Name = manifest.Name
	status.Description = manifest.Description
	status.Type = manifest.Type
	status.Version = manifest.Version
	status.APIVersion = manifest.APIVersion
	status.Permissions = append([]string(nil), manifest.Permissions...)
	status.Events = append([]string(nil), manifest.Events...)
	status.Scope = manifest.Scope
	status.Enabled = owner.Enabled
	status.Trusted = owner.Trusted
	status.HTTPAllowlist = append([]string(nil), owner.HTTP.Allowlist...)
	status.Params = ext.ParamStatuses(manifest, owner)
	if err := ext.CheckExtensionMarker(m.paths.Uploads, rel, manifest.Type); err != nil {
		status.Error = err.Error()
	}
	if _, ownerErr := ext.ValidateOwner(manifest, owner); ownerErr != nil {
		status.Error = ownerErr.Error()
	}
	activeHash, hashErr := hashTree(moduleDir, func(configRel string, data []byte) ([]byte, error) {
		if configRel == domain.ConfigFileYAML {
			return ext.MarshalManifest(manifest), nil
		}
		return data, nil
	})
	if hashErr != nil {
		activeHash = ""
	}
	status.Revision = m.latestRevisionLocked(rel, activeHash)
	return status
}

func (m *Manager) latestRevisionLocked(modulePath, activeHash string) *ext.RevisionInfo {
	extRoot := m.paths.Extensions
	if activeHash != "" {
		if state, err := readActiveRevisionState(extRoot, modulePath); err == nil && state.ContentHash == activeHash {
			revDir, metaPath := revisionPaths(extRoot, state.Source, modulePath, state.ContentHash)
			if meta, metaErr := readMeta(metaPath); metaErr == nil && meta.Status == "committed" {
				if info, statErr := lstatFn(revDir); statErr == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
					return revisionInfoFromMeta(meta)
				}
			}
		}
	}
	sourceEntries, err := readDirFn(extRoot)
	if err != nil {
		return nil
	}
	moduleKey := sha256Hex(modulePath)
	var latest *revisionMeta
	var matched *revisionMeta
	for _, sourceEntry := range sourceEntries {
		if !sourceEntry.IsDir() || sourceEntry.Name() == activeStateDir {
			continue
		}
		moduleDir := filepath.Join(extRoot, sourceEntry.Name(), moduleKey)
		entries, err := readDirFn(moduleDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), metaSuffix) {
				continue
			}
			meta, err := readMeta(filepath.Join(moduleDir, entry.Name()))
			if err != nil || meta.Status != "committed" || meta.ModulePath != modulePath {
				continue
			}
			if exists, err := pathExists(metaPayloadDir(filepath.Join(moduleDir, entry.Name()))); err != nil || !exists {
				continue
			}
			newer := latest == nil || meta.InstalledAt.After(latest.InstalledAt) ||
				(meta.InstalledAt.Equal(latest.InstalledAt) && meta.CommittedAt != nil && (latest.CommittedAt == nil || meta.CommittedAt.After(*latest.CommittedAt)))
			if newer {
				metaCopy := meta
				latest = &metaCopy
			}
			if activeHash != "" && meta.ContentHash == activeHash && (matched == nil || newer) {
				metaCopy := meta
				matched = &metaCopy
			}
		}
	}
	if matched != nil {
		latest = matched
	}
	if latest == nil {
		return nil
	}
	return revisionInfoFromMeta(*latest)
}

// List scans uploads for extension directories and returns their statuses.
func (m *Manager) List() ([]ext.Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	statuses := make([]ext.Status, 0)
	if err := m.scanExtensionsLocked("", &statuses); err != nil {
		return nil, err
	}
	sort.Slice(statuses, func(i, j int) bool { return statuses[i].Path < statuses[j].Path })
	return statuses, nil
}

func (m *Manager) scanExtensionsLocked(relDir string, out *[]ext.Status) error {
	dirFull := filepath.Join(m.paths.Uploads, filepath.FromSlash(relDir))
	entries, err := readDirFn(dirFull)
	if err != nil {
		if relDir != "" {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		rel := name
		if relDir != "" {
			rel = relDir + "/" + name
		}
		full := filepath.Join(dirFull, name)
		info, err := lstatFn(full)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			continue
		}
		serverConfig := filepath.Join(full, ".meta", domain.ConfigFileYAML)
		if _, err := lstatFn(serverConfig); err == nil {
			*out = append(*out, m.buildStatusLocked(rel))
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		configPath := filepath.Join(full, domain.ConfigFileYAML)
		if _, err := lstatFn(configPath); err == nil {
			*out = append(*out, m.buildStatusLocked(rel))
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := m.scanExtensionsLocked(rel, out); err != nil {
			return err
		}
	}
	return nil
}

// Get returns the status of one extension from its uploads path.
func (m *Manager) Get(rel string) (ext.Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.getLocked(rel)
}

func (m *Manager) getLocked(rel string) (ext.Status, error) {
	targetFull, err := resolveNoSymlink(m.paths.Uploads, rel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ext.Status{}, fmt.Errorf("%w: extension %q", ext.ErrNotFound, rel)
		}
		return ext.Status{}, err
	}
	info, err := lstatFn(targetFull)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ext.Status{}, fmt.Errorf("%w: extension %q", ext.ErrNotFound, rel)
		}
		return ext.Status{}, fmt.Errorf("stat extension %q: %w", rel, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return ext.Status{}, fmt.Errorf("%w: extension %q", ext.ErrInvalidArgument, rel)
	}
	_, configPath := extensionConfigPath(targetFull)
	if _, err := lstatFn(configPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ext.Status{}, fmt.Errorf("%w: extension %q", ext.ErrNotFound, rel)
		}
		return ext.Status{}, fmt.Errorf("stat config %q: %w", rel, err)
	}
	return m.buildStatusLocked(rel), nil
}

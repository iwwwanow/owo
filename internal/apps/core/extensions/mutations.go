package extensions

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/iwwwanow/owo/internal/packages/domain"
	ext "github.com/iwwwanow/owo/internal/packages/extensions"
	"github.com/iwwwanow/owo/internal/packages/layout"
)

type preparedExtension struct {
	manifest    ext.Manifest
	owner       ext.OwnerConfig
	snapshotDir string
	activeDir   string
	sourceURL   string
	location    string
	pin         string
	payloadHash string
}

func resolveSource(uploadsRoot string, req ext.InstallRequest) (string, error) {
	sourceFull, err := resolveNoSymlink(uploadsRoot, req.Location)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%w: source %q not found", ext.ErrInvalidArgument, req.Location)
		}
		return "", err
	}
	info, err := lstatFn(sourceFull)
	if err != nil {
		return "", fmt.Errorf("stat source %q: %w", req.Location, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return "", fmt.Errorf("%w: source %q is not a directory", ext.ErrInvalidArgument, req.Location)
	}
	return sourceFull, nil
}

func ensureDirPath(root, rel string) (string, error) {
	if err := layout.ValidateUploadsPath(rel); err != nil {
		return "", fmt.Errorf("%w: %v", ext.ErrInvalidArgument, err)
	}
	current := root
	for _, segment := range strings.Split(rel, "/") {
		current = filepath.Join(current, segment)
		info, err := lstatFn(current)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return "", fmt.Errorf("%w: target %q is not a directory", ext.ErrInvalidArgument, rel)
			}
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if err := mkdirFn(current, 0o755); err != nil {
			return "", fmt.Errorf("create target %q: %w", rel, err)
		}
	}
	return current, nil
}

func checkSourceMarker(sourceFull, uploadsRoot, location string, manifestType ext.ManifestType) error {
	if manifestType != ext.TypeServer {
		return ext.CheckExtensionMarker(uploadsRoot, location, manifestType)
	}
	entryPath := filepath.Join(sourceFull, "index.lua")
	info, err := lstatFn(entryPath)
	if err != nil {
		return fmt.Errorf("%w: %v", ext.ErrInvalidMarker, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("%w: entry file must be a regular file", ext.ErrInvalidMarker)
	}
	data, err := readFileFn(entryPath)
	if err != nil {
		return fmt.Errorf("%w: read entry file: %v", ext.ErrInvalidMarker, err)
	}
	return ext.CheckMarker(data, manifestType)
}

func readSourceConfig(sourceFull string) (ext.ParsedConfig, error) {
	configPath := filepath.Join(sourceFull, domain.ConfigFileYAML)
	data, err := readConfigFile(configPath)
	if err != nil {
		return ext.ParsedConfig{}, fmt.Errorf("%w: source config.yaml: %v", ext.ErrInvalidArgument, err)
	}
	return ext.ParseConfig(data)
}

func checkSourceMarkerDir(sourceDir string, extType ext.ManifestType) error {
	entry, _ := ext.EntryFile(extType)
	entryPath := filepath.Join(sourceDir, entry)
	info, err := lstatFn(entryPath)
	if err != nil {
		return fmt.Errorf("%w: entry file not found", ext.ErrInvalidMarker)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("%w: entry file must be a regular file", ext.ErrInvalidMarker)
	}
	data, err := readFileFn(entryPath)
	if err != nil {
		return fmt.Errorf("%w: read entry file: %v", ext.ErrInvalidMarker, err)
	}
	return ext.CheckMarker(data, extType)
}

func (m *Manager) prepareSnapshotLocked(req ext.InstallRequest, existing *ext.OwnerConfig, txDir string, source resolvedSource) (preparedExtension, error) {
	var prepared preparedExtension
	parsed, err := readSourceConfig(source.sourceDir)
	if err != nil {
		return prepared, err
	}
	manifest := parsed.Manifest
	if req.SourceKind != ext.SourceLocal && manifest.Type != ext.TypeClient {
		return prepared, fmt.Errorf("%w: catalog source supports only client extensions, got %q", ext.ErrInvalidArgument, manifest.Type)
	}
	if req.SourceKind == ext.SourceLocal {
		if err := checkSourceMarker(source.sourceDir, m.paths.Uploads, req.Location, manifest.Type); err != nil {
			return prepared, err
		}
	} else if err := checkSourceMarkerDir(source.sourceDir, manifest.Type); err != nil {
		return prepared, err
	}
	owner, err := ext.MergeOwnerConfig(manifest, existing)
	if err != nil {
		return prepared, err
	}
	if existing == nil && req.SourceKind == ext.SourceNative {
		owner.Trusted = true
	}
	if err := m.buildSnapshotLocked(txDir, source.sourceDir, manifest, owner, &prepared); err != nil {
		return prepared, err
	}
	prepared.sourceURL = source.sourceURL
	prepared.location = source.location
	prepared.pin = source.pin
	prepared.manifest = manifest
	prepared.owner = owner
	return prepared, nil
}

func (m *Manager) buildSnapshotLocked(txDir, sourceFull string, manifest ext.Manifest, owner ext.OwnerConfig, prepared *preparedExtension) error {
	snapshotDir := filepath.Join(txDir, snapshotDir)
	if err := mkdirFn(snapshotDir, 0o755); err != nil {
		return fmt.Errorf("create snapshot directory: %w", err)
	}
	if err := copyTreeContents(sourceFull, snapshotDir, true); err != nil {
		return err
	}
	if err := writeFileFn(filepath.Join(snapshotDir, domain.ConfigFileYAML), ext.MarshalManifest(manifest), 0o644); err != nil {
		return fmt.Errorf("write normalized config: %w", err)
	}
	payloadHash, err := hashTree(snapshotDir, nil)
	if err != nil {
		return fmt.Errorf("hash snapshot: %w", err)
	}
	activeDir := filepath.Join(txDir, activeDirName)
	if err := mkdirFn(activeDir, 0o755); err != nil {
		return fmt.Errorf("create active staging: %w", err)
	}
	if err := copyTreeContents(snapshotDir, activeDir, false); err != nil {
		return err
	}
	combined, _ := ext.MarshalConfig(manifest, owner)
	if err := writeFileFn(filepath.Join(activeDir, domain.ConfigFileYAML), combined, 0o644); err != nil {
		return fmt.Errorf("write active config: %w", err)
	}
	prepared.snapshotDir = snapshotDir
	prepared.activeDir = activeDir
	prepared.payloadHash = payloadHash
	return nil
}

func writeState(txDir string, state txState) error {
	data, _ := json.Marshal(state)
	if err := writeFileFn(filepath.Join(txDir, stateFileName), data, 0o600); err != nil {
		return fmt.Errorf("write transaction state: %w", err)
	}
	return nil
}

func (m *Manager) stageRevisionLocked(req ext.InstallRequest, prepared preparedExtension) (string, string, bool, error) {
	revDir, metaPath := revisionPaths(m.paths.Extensions, prepared.sourceURL, req.Path, prepared.payloadHash)
	if meta, err := readMeta(metaPath); err == nil && meta.Status == "committed" {
		if info, statErr := lstatFn(revDir); statErr == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
			return revDir, metaPath, false, nil
		}
	}
	_ = removeAllFn(revDir)
	_ = removeFn(metaPath)
	if err := mkdirAllFn(filepath.Dir(revDir), 0o755); err != nil {
		return "", "", false, fmt.Errorf("create revision parent: %w", err)
	}
	if err := mkdirFn(revDir, 0o755); err != nil {
		return "", "", false, fmt.Errorf("create revision directory: %w", err)
	}
	meta := revisionMeta{
		Schema:      revisionSchema,
		SourceKind:  req.SourceKind,
		Source:      prepared.sourceURL,
		Location:    prepared.location,
		Pin:         prepared.pin,
		ModulePath:  req.Path,
		ContentHash: prepared.payloadHash,
		Status:      "staging",
		InstalledAt: nowFn(),
	}
	if err := writeMetaAtomic(metaPath, meta); err != nil {
		_ = removeAllFn(revDir)
		return "", "", false, fmt.Errorf("write revision metadata: %w", err)
	}
	if err := copyTreeContents(prepared.snapshotDir, revDir, false); err != nil {
		_ = removeAllFn(revDir)
		_ = removeFn(metaPath)
		return "", "", false, err
	}
	return revDir, metaPath, true, nil
}

func commitRevision(metaPath string) error {
	meta, err := readMeta(metaPath)
	if err != nil {
		return err
	}
	t := nowFn()
	meta.Status = "committed"
	meta.CommittedAt = &t
	return writeMetaAtomic(metaPath, meta)
}

func updateRevisionIdentity(metaPath, pin, location string) error {
	meta, err := readMeta(metaPath)
	if err != nil {
		return err
	}
	if meta.Pin == pin && meta.Location == location {
		return nil
	}
	meta.Pin = pin
	meta.Location = location
	return writeMetaAtomic(metaPath, meta)
}

// Install installs an extension from a source into a new uploads path.
func (m *Manager) Install(req ext.InstallRequest) (ext.Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.recoverLocked(); err != nil {
		return ext.Status{}, err
	}
	if err := validateTargetAndSource(req); err != nil {
		return ext.Status{}, err
	}
	txDir, err := m.newTx()
	if err != nil {
		return ext.Status{}, err
	}
	keepTx := false
	defer func() {
		if !keepTx {
			_ = removeAllFn(txDir)
			cleanupTmpRoot(m.paths.Uploads)
		}
	}()
	source, err := m.resolveExtensionSourceLocked(req, txDir)
	if err != nil {
		return ext.Status{}, err
	}
	parsedSource, err := readSourceConfig(source.sourceDir)
	if err != nil {
		return ext.Status{}, err
	}
	if req.SourceKind != ext.SourceLocal && parsedSource.Manifest.Type != ext.TypeClient {
		return ext.Status{}, fmt.Errorf("%w: catalog source supports only client extensions, got %q", ext.ErrInvalidArgument, parsedSource.Manifest.Type)
	}
	moduleRel := req.Path
	rootCreated := false
	var targetFull string
	if parsedSource.Manifest.Type == ext.TypeServer {
		moduleRel = req.Path + "/.meta"
		rootFull, resolveErr := resolveNoSymlink(m.paths.Uploads, req.Path)
		if resolveErr != nil && !errors.Is(resolveErr, os.ErrNotExist) {
			return ext.Status{}, fmt.Errorf("stat extension target %q: %w", req.Path, resolveErr)
		}
		if resolveErr != nil {
			rootCreated = true
		}
		if resolveErr == nil {
			info, statErr := lstatFn(rootFull)
			if statErr != nil {
				return ext.Status{}, statErr
			}
			if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
				return ext.Status{}, fmt.Errorf("%w: extension target %q is not a directory", ext.ErrInvalidArgument, req.Path)
			}
			targetFull = filepath.Join(rootFull, ".meta")
			if _, err := lstatFn(targetFull); err == nil {
				return ext.Status{}, fmt.Errorf("%w: extension target %q already exists", ext.ErrAlreadyExists, req.Path)
			} else if !errors.Is(err, os.ErrNotExist) {
				return ext.Status{}, fmt.Errorf("stat extension target %q: %w", req.Path, err)
			}
		} else {
			targetFull = filepath.Join(m.paths.Uploads, filepath.FromSlash(moduleRel))
		}
	} else {
		targetFull, err = ensureParentDirs(m.paths.Uploads, req.Path)
		if err != nil {
			return ext.Status{}, err
		}
		if _, err := lstatFn(targetFull); err == nil {
			return ext.Status{}, fmt.Errorf("%w: extension target %q already exists", ext.ErrAlreadyExists, req.Path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return ext.Status{}, fmt.Errorf("stat extension target %q: %w", req.Path, err)
		}
	}
	prepared, err := m.prepareSnapshotLocked(req, nil, txDir, source)
	if err != nil {
		return ext.Status{}, err
	}
	_, metaPath, created, err := m.stageRevisionLocked(req, prepared)
	if err != nil {
		return ext.Status{}, err
	}
	state := txState{
		Target: req.Path, TargetDir: moduleRel, RevisionDir: metaPayloadDir(metaPath), RevisionMeta: metaPath,
		RevisionCreated: created, TargetExisted: false,
	}
	if err := writeState(txDir, state); err != nil {
		if created {
			removeRevision(metaPath)
		}
		return ext.Status{}, err
	}
	if parsedSource.Manifest.Type == ext.TypeServer {
		createdRoot, dirErr := ensureDirPath(m.paths.Uploads, req.Path)
		if dirErr != nil {
			if created {
				removeRevision(metaPath)
			}
			return ext.Status{}, dirErr
		}
		targetFull = filepath.Join(createdRoot, ".meta")
	}
	if err := renameFn(prepared.activeDir, targetFull); err != nil {
		if created {
			removeRevision(metaPath)
		}
		return ext.Status{}, fmt.Errorf("activate extension %q: %w", req.Path, err)
	}
	if created {
		if err := commitRevision(metaPath); err != nil {
			if removeErr := removeAllFn(targetFull); removeErr != nil {
				keepTx = true
			}
			cleanupFailedInstallRoot(targetFull, rootCreated)
			removeRevision(metaPath)
			return ext.Status{}, fmt.Errorf("commit extension %q: %w", req.Path, err)
		}
	} else if err := updateRevisionIdentity(metaPath, prepared.pin, prepared.location); err != nil {
		if removeErr := removeAllFn(targetFull); removeErr != nil {
			keepTx = true
		}
		cleanupFailedInstallRoot(targetFull, rootCreated)
		return ext.Status{}, fmt.Errorf("update revision metadata for %q: %w", req.Path, err)
	}
	if err := writeActiveRevisionFromMeta(m.paths.Extensions, req.Path, metaPath); err != nil {
		rollbackErr := removeAllFn(targetFull)
		if rollbackErr != nil {
			keepTx = true
		} else {
			cleanupFailedInstallRoot(targetFull, rootCreated)
			removeRevision(metaPath)
		}
		return ext.Status{}, fmt.Errorf("record active revision for %q: %w", req.Path, err)
	}
	return m.buildStatusLocked(req.Path), nil
}

func cleanupFailedInstallRoot(targetFull string, rootCreated bool) {
	if rootCreated {
		_ = removeFn(filepath.Dir(targetFull))
	}
}

// Update replaces an existing extension active copy from a source while
// preserving the owner config.
func (m *Manager) Update(req ext.InstallRequest) (ext.Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.recoverLocked(); err != nil {
		return ext.Status{}, err
	}
	if err := validateTargetAndSource(req); err != nil {
		return ext.Status{}, err
	}
	rootFull, err := resolveNoSymlink(m.paths.Uploads, req.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ext.Status{}, fmt.Errorf("%w: extension %q", ext.ErrNotFound, req.Path)
		}
		return ext.Status{}, err
	}
	targetInfo, err := lstatFn(rootFull)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ext.Status{}, fmt.Errorf("%w: extension %q", ext.ErrNotFound, req.Path)
		}
		return ext.Status{}, fmt.Errorf("stat extension %q: %w", req.Path, err)
	}
	if targetInfo.Mode()&os.ModeSymlink != 0 || !targetInfo.IsDir() {
		return ext.Status{}, fmt.Errorf("%w: extension %q is not a directory", ext.ErrInvalidArgument, req.Path)
	}
	moduleDir, configPath := extensionConfigPath(rootFull)
	existingBytes, err := readConfigFile(configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ext.Status{}, fmt.Errorf("%w: extension %q has no config.yaml", ext.ErrNotFound, req.Path)
		}
		return ext.Status{}, fmt.Errorf("%w: extension %q config.yaml: %v", ext.ErrInvalidArgument, req.Path, err)
	}
	existing, err := ext.ParseConfig(existingBytes)
	if err != nil {
		return ext.Status{}, fmt.Errorf("%w: %v", ext.ErrInvalidArgument, err)
	}
	txDir, err := m.newTx()
	if err != nil {
		return ext.Status{}, err
	}
	keepTx := false
	defer func() {
		if !keepTx {
			_ = removeAllFn(txDir)
			cleanupTmpRoot(m.paths.Uploads)
		}
	}()
	source, err := m.resolveExtensionSourceLocked(req, txDir)
	if err != nil {
		return ext.Status{}, err
	}
	prepared, err := m.prepareSnapshotLocked(req, &existing.Owner, txDir, source)
	if err != nil {
		return ext.Status{}, err
	}
	if prepared.manifest.Type != existing.Manifest.Type {
		return ext.Status{}, fmt.Errorf("%w: extension type cannot change", ext.ErrInvalidArgument)
	}
	_, metaPath, created, err := m.stageRevisionLocked(req, prepared)
	if err != nil {
		return ext.Status{}, err
	}
	activeHash, hashErr := hashTree(moduleDir, func(rel string, data []byte) ([]byte, error) {
		if rel == domain.ConfigFileYAML {
			return ext.MarshalManifest(existing.Manifest), nil
		}
		return data, nil
	})
	if hashErr == nil && activeHash == prepared.payloadHash {
		if created {
			if err := commitRevision(metaPath); err != nil {
				removeRevision(metaPath)
				return ext.Status{}, fmt.Errorf("commit extension %q: %w", req.Path, err)
			}
		} else if err := updateRevisionIdentity(metaPath, prepared.pin, prepared.location); err != nil {
			return ext.Status{}, fmt.Errorf("update revision metadata for %q: %w", req.Path, err)
		}
		if err := writeActiveRevisionFromMeta(m.paths.Extensions, req.Path, metaPath); err != nil {
			return ext.Status{}, fmt.Errorf("record active revision for %q: %w", req.Path, err)
		}
		return m.buildStatusLocked(req.Path), nil
	}
	moduleRel, _ := filepath.Rel(m.paths.Uploads, moduleDir)
	moduleRel = filepath.ToSlash(moduleRel)
	state := txState{
		Target: req.Path, TargetDir: moduleRel, RevisionDir: metaPayloadDir(metaPath), RevisionMeta: metaPath,
		RevisionCreated: created, TargetExisted: true,
	}
	if err := writeState(txDir, state); err != nil {
		if created {
			removeRevision(metaPath)
		}
		return ext.Status{}, err
	}
	backup := filepath.Join(txDir, backupDirName)
	if err := renameFn(moduleDir, backup); err != nil {
		if created {
			removeRevision(metaPath)
		}
		return ext.Status{}, fmt.Errorf("prepare extension update %q: %w", req.Path, err)
	}
	if err := renameFn(prepared.activeDir, moduleDir); err != nil {
		if restoreErr := renameFn(backup, moduleDir); restoreErr != nil {
			keepTx = true
			return ext.Status{}, fmt.Errorf("activate extension %q: %w (restore failed: %v)", req.Path, err, restoreErr)
		}
		if created {
			removeRevision(metaPath)
		}
		return ext.Status{}, fmt.Errorf("activate extension %q: %w", req.Path, err)
	}
	if created {
		if err := commitRevision(metaPath); err != nil {
			rollbackErr := removeAllFn(moduleDir)
			if rollbackErr == nil {
				rollbackErr = renameFn(backup, moduleDir)
			}
			if rollbackErr != nil {
				keepTx = true
			} else {
				removeRevision(metaPath)
			}
			return ext.Status{}, fmt.Errorf("commit extension %q: %w", req.Path, err)
		}
	} else if err := updateRevisionIdentity(metaPath, prepared.pin, prepared.location); err != nil {
		rollbackErr := removeAllFn(moduleDir)
		if rollbackErr == nil {
			rollbackErr = renameFn(backup, moduleDir)
		}
		if rollbackErr != nil {
			keepTx = true
		}
		return ext.Status{}, fmt.Errorf("update revision metadata for %q: %w", req.Path, err)
	}
	if err := writeActiveRevisionFromMeta(m.paths.Extensions, req.Path, metaPath); err != nil {
		rollbackErr := removeAllFn(moduleDir)
		if rollbackErr == nil {
			rollbackErr = renameFn(backup, moduleDir)
		}
		if rollbackErr != nil {
			keepTx = true
		} else if created {
			removeRevision(metaPath)
		}
		return ext.Status{}, fmt.Errorf("record active revision for %q: %w", req.Path, err)
	}
	return m.buildStatusLocked(req.Path), nil
}

// SetConfig applies owner config patch fields atomically.
func (m *Manager) SetConfig(rel string, patch ext.ConfigPatch) (ext.Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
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
		return ext.Status{}, fmt.Errorf("%w: extension %q is not a directory", ext.ErrInvalidArgument, rel)
	}
	_, configPath := extensionConfigPath(targetFull)
	data, err := readConfigFile(configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ext.Status{}, fmt.Errorf("%w: extension %q", ext.ErrNotFound, rel)
		}
		return ext.Status{}, fmt.Errorf("%w: extension %q config.yaml: %v", ext.ErrInvalidArgument, rel, err)
	}
	parsed, err := ext.ParseConfig(data)
	if err != nil {
		return ext.Status{}, fmt.Errorf("%w: %v", ext.ErrInvalidArgument, err)
	}
	manifest := parsed.Manifest
	owner := parsed.Owner
	if patch.Enabled != nil {
		owner.Enabled = *patch.Enabled
	}
	if patch.Trusted != nil {
		owner.Trusted = *patch.Trusted
	}
	if patch.Allowlist != nil {
		allowlist := append([]string{}, (*patch.Allowlist)...)
		if err := ext.ValidateAllowlist(allowlist); err != nil {
			return ext.Status{}, fmt.Errorf("%w: http allowlist: %v", ext.ErrInvalidArgument, err)
		}
		owner.HTTP.Allowlist = allowlist
	}
	for name, paramPatch := range patch.Params {
		spec, ok := manifest.Params[name]
		if !ok {
			return ext.Status{}, fmt.Errorf("%w: unknown parameter %q", ext.ErrInvalidArgument, name)
		}
		if paramPatch.Reset {
			delete(owner.Params, name)
			continue
		}
		value, err := ext.CoerceValue(spec.Type, paramPatch.Value)
		if err != nil {
			return ext.Status{}, fmt.Errorf("%w: parameter %q: %v", ext.ErrInvalidArgument, name, err)
		}
		owner.Params[name] = value
	}
	newOwner, err := ext.ValidateOwner(manifest, owner)
	if err != nil {
		return ext.Status{}, fmt.Errorf("%w: %v", ext.ErrInvalidArgument, err)
	}
	configBytes, _ := ext.MarshalConfig(manifest, newOwner)
	tmpRoot, err := ensureServiceTmp(m.paths.Uploads)
	if err != nil {
		return ext.Status{}, err
	}
	if err := writeTempAtomic(configPath, tmpRoot, configBytes, 0o644); err != nil {
		cleanupTmpRoot(m.paths.Uploads)
		return ext.Status{}, fmt.Errorf("write extension config: %w", err)
	}
	cleanupTmpRoot(m.paths.Uploads)
	return m.buildStatusLocked(rel), nil
}

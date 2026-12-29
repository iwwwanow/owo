package extensions

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	ext "github.com/iwwwanow/owo/internal/packages/extensions"
)

const activeStateDir = "state"

type activeRevisionState struct {
	Schema      int    `json:"schema"`
	ModulePath  string `json:"modulePath"`
	SourceKind  string `json:"sourceKind"`
	Source      string `json:"source"`
	Location    string `json:"location"`
	Pin         string `json:"pin"`
	ContentHash string `json:"contentHash"`
}

func activeRevisionStatePath(extRoot, modulePath string) string {
	return filepath.Join(extRoot, activeStateDir, sha256Hex(modulePath)+".json")
}

func readActiveRevisionState(extRoot, modulePath string) (activeRevisionState, error) {
	data, err := readFileFn(activeRevisionStatePath(extRoot, modulePath))
	if err != nil {
		return activeRevisionState{}, err
	}
	var state activeRevisionState
	if err := json.Unmarshal(data, &state); err != nil {
		return activeRevisionState{}, err
	}
	if state.Schema != revisionSchema || state.ModulePath != modulePath {
		return activeRevisionState{}, errors.New("invalid active revision state")
	}
	return state, nil
}

func writeActiveRevisionState(extRoot string, state activeRevisionState) error {
	state.Schema = revisionSchema
	dir := filepath.Join(extRoot, activeStateDir)
	if err := mkdirAllFn(dir, 0o755); err != nil {
		return fmt.Errorf("create active revision state directory: %w", err)
	}
	data, _ := json.Marshal(state)
	temp, err := createTempFn(dir, ".active-*")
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
	if err := renameFn(tempName, activeRevisionStatePath(extRoot, state.ModulePath)); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func writeActiveRevisionFromMeta(extRoot, modulePath, metaPath string) error {
	meta, err := readMeta(metaPath)
	if err != nil {
		return err
	}
	return writeActiveRevisionState(extRoot, activeRevisionState{
		ModulePath:  modulePath,
		SourceKind:  meta.SourceKind,
		Source:      meta.Source,
		Location:    meta.Location,
		Pin:         meta.Pin,
		ContentHash: meta.ContentHash,
	})
}

func removeActiveRevisionState(extRoot, modulePath string) {
	_ = removeFn(activeRevisionStatePath(extRoot, modulePath))
}

func revisionInfoFromMeta(meta revisionMeta) *ext.RevisionInfo {
	info := &ext.RevisionInfo{
		SourceKind:  meta.SourceKind,
		Source:      meta.Source,
		Location:    meta.Location,
		Pin:         meta.Pin,
		ContentHash: meta.ContentHash,
		InstalledAt: meta.InstalledAt,
	}
	if meta.CommittedAt != nil {
		info.CommittedAt = *meta.CommittedAt
	}
	return info
}

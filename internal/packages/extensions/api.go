package extensions

import (
	"errors"
	"time"
)

// Management error kinds.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrNotFound        = errors.New("not found")
	ErrAlreadyExists   = errors.New("already exists")
	ErrLimitExceeded   = errors.New("limit exceeded")
)

// Extension source kinds supported by the manager.
const (
	SourceLocal     = "local"
	SourceNative    = "native"
	SourceCommunity = "community"
)

// CatalogEntry is one extension entry discovered in a remote catalog.
type CatalogEntry struct {
	Path        string       `json:"path"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Type        ManifestType `json:"type"`
	Version     string       `json:"version"`
	APIVersion  int          `json:"apiVersion"`
	Error       string       `json:"error"`
}

// InstallRequest describes installing or updating an extension from a source.
type InstallRequest struct {
	Path       string
	SourceKind string
	Location   string
	Pin        string
}

// ParamPatch changes one parameter owner value or resets it to the default.
type ParamPatch struct {
	Reset bool
	Value any
}

// ConfigPatch describes partial owner config changes. Nil fields are omitted;
// a non-nil pointer to an empty slice clears the allowlist.
type ConfigPatch struct {
	Enabled   *bool
	Trusted   *bool
	Allowlist *[]string
	Params    map[string]ParamPatch
}

// RevisionInfo describes the installed revision of an extension.
type RevisionInfo struct {
	SourceKind  string    `json:"sourceKind"`
	Source      string    `json:"source"`
	Location    string    `json:"location"`
	Pin         string    `json:"pin"`
	ContentHash string    `json:"contentHash"`
	InstalledAt time.Time `json:"installedAt"`
	CommittedAt time.Time `json:"committedAt"`
}

// Status is the management view of one extension.
type Status struct {
	Path          string        `json:"path"`
	Name          string        `json:"name"`
	Description   string        `json:"description"`
	Type          ManifestType  `json:"type"`
	Version       string        `json:"version"`
	APIVersion    int           `json:"apiVersion"`
	Permissions   []string      `json:"permissions"`
	Events        []string      `json:"events"`
	Scope         Scope         `json:"scope"`
	Enabled       bool          `json:"enabled"`
	Trusted       bool          `json:"trusted"`
	HTTPAllowlist []string      `json:"httpAllowlist"`
	Params        []ParamStatus `json:"params"`
	Revision      *RevisionInfo `json:"revision"`
	Error         string        `json:"error"`
}

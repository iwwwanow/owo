package content

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/iwwwanow/owo/internal/packages/domain"
	"gopkg.in/yaml.v3"
)

const (
	ConfigFileJSON = domain.ConfigFileJSON
	ConfigFileYAML = domain.ConfigFileYAML
	ConfigFileYML  = domain.ConfigFileYML
)

// ConfigFileNames lists the supported uploads root config files in priority
// order.
var ConfigFileNames = domain.ConfigFileNames

// ContentExtension controls optional per-page content extension files.
type ContentExtension struct {
	ExtendContent bool `json:"extend-content" yaml:"extend-content"`
}

// GitRepository is one declared git repository in the uploads root config.
type GitRepository struct {
	OriginURL string `json:"originUrl" yaml:"originUrl"`
}

// Config is the uploads root configuration.
type Config struct {
	HideItems bool                     `json:"hide-items" yaml:"hide-items"`
	Header    ContentExtension         `json:"header" yaml:"header"`
	Footer    ContentExtension         `json:"footer" yaml:"footer"`
	Git       map[string]GitRepository `json:"git" yaml:"git"`
}

// DefaultConfig returns the configuration used when no uploads config exists.
func DefaultConfig() Config {
	return Config{}
}

// IsConfigFile reports whether name is one of the reserved root config names.
var IsConfigFile = domain.IsConfigFile

// Config reads the uploads root config file. The first existing candidate in
// ConfigFileNames wins; a missing file returns DefaultConfig.
func (s *Store) Config() (Config, error) {
	for _, name := range ConfigFileNames {
		path := filepath.Join(s.root, name)
		if _, err := os.Stat(path); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return DefaultConfig(), fmt.Errorf("stat %s: %w", name, err)
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return DefaultConfig(), fmt.Errorf("read %s: %w", name, err)
		}

		cfg, err := parseConfig(name, data)
		if err != nil {
			return DefaultConfig(), fmt.Errorf("parse %s: %w", name, err)
		}
		return cfg, nil
	}

	return DefaultConfig(), nil
}

func parseConfig(filename string, data []byte) (Config, error) {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".json":
		return parseJSONConfig(data)
	case ".yaml", ".yml":
		return parseYAMLConfig(data)
	default:
		return DefaultConfig(), fmt.Errorf("unsupported config format %q", filename)
	}
}

func parseJSONConfig(data []byte) (Config, error) {
	cfg := DefaultConfig()
	dec := json.NewDecoder(bytes.NewReader(data))

	var raw map[string]json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		if errors.Is(err, io.EOF) {
			return DefaultConfig(), nil
		}
		return DefaultConfig(), err
	}

	for key, value := range raw {
		switch key {
		case "hide-items":
			if err := json.Unmarshal(value, &cfg.HideItems); err != nil {
				return DefaultConfig(), err
			}
		case "header":
			ext, err := parseJSONContentExtension(key, value)
			if err != nil {
				return DefaultConfig(), err
			}
			cfg.Header = ext
		case "footer":
			ext, err := parseJSONContentExtension(key, value)
			if err != nil {
				return DefaultConfig(), err
			}
			cfg.Footer = ext
		case "git":
			repos, err := parseJSONGit(value)
			if err != nil {
				return DefaultConfig(), err
			}
			cfg.Git = repos
		default:
			return DefaultConfig(), fmt.Errorf("unknown key %q", key)
		}
	}

	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return DefaultConfig(), errors.New("multiple JSON values")
		}
		return DefaultConfig(), err
	}
	if len(cfg.Git) == 0 {
		cfg.Git = nil
	}
	if err := validateConfig(cfg); err != nil {
		return DefaultConfig(), err
	}
	return cfg, nil
}

func parseJSONGit(value json.RawMessage) (map[string]GitRepository, error) {
	if string(bytes.TrimSpace(value)) == "null" {
		return nil, nil
	}
	var rawRepos map[string]json.RawMessage
	if err := json.Unmarshal(value, &rawRepos); err != nil {
		return nil, fmt.Errorf("git: %w", err)
	}
	repos := make(map[string]GitRepository, len(rawRepos))
	for path, rawRepo := range rawRepos {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(rawRepo, &fields); err != nil {
			return nil, fmt.Errorf("git %s: %w", path, err)
		}
		if fields == nil {
			return nil, fmt.Errorf("git %s: expected object", path)
		}
		repo := GitRepository{}
		for name, rawValue := range fields {
			if name != "originUrl" {
				return nil, fmt.Errorf("git %s: unknown key %q", path, name)
			}
			if err := json.Unmarshal(rawValue, &repo.OriginURL); err != nil {
				return nil, fmt.Errorf("git %s: %w", path, err)
			}
		}
		repos[path] = repo
	}
	return repos, nil
}

func parseJSONContentExtension(key string, value json.RawMessage) (ContentExtension, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(value, &raw); err != nil {
		return ContentExtension{}, fmt.Errorf("%s: %w", key, err)
	}
	if raw == nil {
		return ContentExtension{}, nil
	}

	ext := ContentExtension{}
	for name, rawValue := range raw {
		if name != "extend-content" {
			return ContentExtension{}, fmt.Errorf("%s: unknown key %q", key, name)
		}
		if err := json.Unmarshal(rawValue, &ext.ExtendContent); err != nil {
			return ContentExtension{}, fmt.Errorf("%s: %w", key, err)
		}
	}
	return ext, nil
}

func parseYAMLConfig(data []byte) (Config, error) {
	cfg := DefaultConfig()
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)

	if err := dec.Decode(&cfg); err != nil {
		if errors.Is(err, io.EOF) {
			return DefaultConfig(), nil
		}
		return DefaultConfig(), err
	}

	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return DefaultConfig(), errors.New("multiple YAML documents")
		}
		return DefaultConfig(), err
	}
	if len(cfg.Git) == 0 {
		cfg.Git = nil
	}
	if err := validateConfig(cfg); err != nil {
		return DefaultConfig(), err
	}
	return cfg, nil
}

func validateConfig(cfg Config) error {
	if len(cfg.Git) == 0 {
		return nil
	}
	paths := make([]string, 0, len(cfg.Git))
	for path := range cfg.Git {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for i, path := range paths {
		if !domain.ValidGitPath(path) {
			return fmt.Errorf("git: invalid path %q", path)
		}
		repo := cfg.Git[path]
		if !domain.ValidGitOriginURL(repo.OriginURL) {
			return fmt.Errorf("git %s: invalid originUrl", path)
		}
		for _, other := range paths[:i] {
			if strings.HasPrefix(path, other+"/") {
				return fmt.Errorf("git: nested repositories %q and %q", other, path)
			}
		}
	}
	return nil
}

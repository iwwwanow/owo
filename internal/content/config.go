package content

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	ConfigFileJSON = "config.json"
	ConfigFileYAML = "config.yaml"
	ConfigFileYML  = "config.yml"
)

// ConfigFileNames lists the supported uploads root config files in priority
// order.
var ConfigFileNames = []string{ConfigFileJSON, ConfigFileYAML, ConfigFileYML}

// Config is the uploads root configuration.
type Config struct {
	HideItems bool `json:"hide-items" yaml:"hide-items"`
}

// DefaultConfig returns the configuration used when no uploads config exists.
func DefaultConfig() Config {
	return Config{}
}

// IsConfigFile reports whether name is one of the reserved root config names.
func IsConfigFile(name string) bool {
	return slices.Contains(ConfigFileNames, name)
}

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
		if key != "hide-items" {
			return DefaultConfig(), fmt.Errorf("unknown key %q", key)
		}
		if err := json.Unmarshal(value, &cfg.HideItems); err != nil {
			return DefaultConfig(), err
		}
	}

	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return DefaultConfig(), errors.New("multiple JSON values")
		}
		return DefaultConfig(), err
	}
	return cfg, nil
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
	return cfg, nil
}

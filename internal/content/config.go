package content

import (
	corecontent "github.com/iwwwanow/owo/internal/core/content"
	"github.com/iwwwanow/owo/internal/domain"
)

const (
	ConfigFileJSON = domain.ConfigFileJSON
	ConfigFileYAML = domain.ConfigFileYAML
	ConfigFileYML  = domain.ConfigFileYML
)

// ConfigFileNames lists the supported uploads root config files in priority
// order.
var ConfigFileNames = domain.ConfigFileNames

type ContentExtension = corecontent.ContentExtension

type Config = corecontent.Config

func DefaultConfig() Config {
	return corecontent.DefaultConfig()
}

func IsConfigFile(name string) bool {
	return domain.IsConfigFile(name)
}

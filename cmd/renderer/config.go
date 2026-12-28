package main

import (
	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/domain"
)

const DefaultTemplatesDir = "/var/www/owo/templates"

// RendererConfig is the runtime configuration of the renderer service.
type RendererConfig struct {
	ListenAddr       string
	TemplatesDir     string
	CoreAddr         string
	DisabledFeatures map[string]bool
}

// LoadRenderer reads the runtime configuration of the renderer service. It
// reads only renderer environment variables; invalid values fail fast.
func LoadRenderer(getenv func(string) string) (RendererConfig, error) {
	disabled, err := config.ParseDisabledFeatures(domain.ServiceRenderer, getenv(config.EnvDisabledFeatures))
	if err != nil {
		return RendererConfig{}, err
	}
	return RendererConfig{
		ListenAddr:       config.ValueOrDefault(getenv("RENDERER_LISTEN_ADDR"), config.DefaultRendererListenAddr),
		TemplatesDir:     config.ValueOrDefault(getenv("TEMPLATES_DIR"), DefaultTemplatesDir),
		CoreAddr:         config.ValueOrDefault(getenv("CORE_ADDR"), config.DefaultCoreAddr),
		DisabledFeatures: disabled,
	}, nil
}

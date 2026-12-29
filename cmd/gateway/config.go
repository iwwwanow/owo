package main

import (
	"fmt"
	"strings"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/domain"
)

const (
	DefaultPort                  = 3000
	DefaultStaticDir             = "/var/www/owo/static"
	DefaultModuleMaxRequestBytes = 1 << 20
)

// GatewayConfig is the runtime configuration of the HTTP gateway service.
type GatewayConfig struct {
	Port                  int
	StaticDir             string
	PublicURL             string
	AdminToken            string
	CoreAddr              string
	RendererAddr          string
	ModuleMaxRequestBytes int64
	DisabledFeatures      map[string]bool
}

// LoadGateway reads the runtime configuration of the HTTP gateway service. It
// reads only gateway environment variables; invalid values fail fast.
func LoadGateway(getenv func(string) string) (GatewayConfig, error) {
	port, err := config.ParsePort(getenv("PORT"), DefaultPort)
	if err != nil {
		return GatewayConfig{}, err
	}
	publicURL := getenv("PUBLIC_URL")
	if publicURL == "" {
		publicURL = getenv("SITE_URL")
	}
	if publicURL != "" && !strings.HasPrefix(publicURL, "http://") && !strings.HasPrefix(publicURL, "https://") {
		return GatewayConfig{}, fmt.Errorf("invalid PUBLIC_URL/SITE_URL %q: must start with http:// or https://", publicURL)
	}
	disabled, err := config.ParseDisabledFeatures(domain.ServiceGateway, getenv(config.EnvDisabledFeatures))
	if err != nil {
		return GatewayConfig{}, err
	}
	moduleMaxRequestBytes, err := config.ParsePositiveInt("MODULE_MAX_REQUEST_BYTES", getenv("MODULE_MAX_REQUEST_BYTES"), DefaultModuleMaxRequestBytes)
	if err != nil {
		return GatewayConfig{}, err
	}
	return GatewayConfig{
		Port:                  port,
		StaticDir:             config.ValueOrDefault(getenv("STATIC_DIR"), DefaultStaticDir),
		PublicURL:             publicURL,
		AdminToken:            getenv("ADMIN_TOKEN"),
		CoreAddr:              config.ValueOrDefault(getenv("CORE_ADDR"), config.DefaultCoreAddr),
		RendererAddr:          config.ValueOrDefault(getenv("RENDERER_ADDR"), config.DefaultRendererAddr),
		ModuleMaxRequestBytes: moduleMaxRequestBytes,
		DisabledFeatures:      disabled,
	}, nil
}

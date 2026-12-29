package main

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/iwwwanow/owo/internal/packages/config"
	"github.com/iwwwanow/owo/internal/packages/domain"
)

const (
	DefaultAdminPort        = 3001
	DefaultAdminStaticDir   = "/app/web"
	DefaultGatewayURL       = "http://127.0.0.1:8080"
	DefaultSFTPUser         = "root"
	DefaultSFTPRoot         = "/var/www/owo/uploads"
	DefaultMaxEditBytes     = int64(2 << 20)
	DefaultMaxUploadBytes   = int64(1 << 30)
	DefaultAdminSFTPTimeout = 15 * time.Second
)

// AdminConfig is the runtime configuration of the optional admin sidecar.
type AdminConfig struct {
	Port             int
	PublicURL        string
	PreviewBaseURL   string
	GatewayURL       string
	CoreAddr         string
	AdminToken       string
	SFTPAddr         string
	SFTPUser         string
	SFTPKeyPath      string
	SFTPKnownHosts   string
	SFTPRoot         string
	SFTPTimeout      time.Duration
	MaxEditBytes     int64
	MaxUploadBytes   int64
	StaticDir        string
	DisabledFeatures map[string]bool
}

func parseAdminPort(raw string) (int, error) {
	if raw == "" {
		return DefaultAdminPort, nil
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid ADMIN_PORT %q: must be an integer between 1 and 65535", raw)
	}
	return port, nil
}

func parseOrigin(name, raw string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("%s is required", name)
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("invalid %s %q: must be an http(s) origin", name, raw)
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return "", fmt.Errorf("invalid %s %q: must be an origin without path or query", name, raw)
	}
	return parsed.Scheme + "://" + parsed.Host, nil
}

func parseGatewayURL(raw string) (string, error) {
	if raw == "" {
		raw = DefaultGatewayURL
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("invalid GATEWAY_URL %q: must be an http(s) URL", raw)
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return "", fmt.Errorf("invalid GATEWAY_URL %q: must be an origin without path or query", raw)
	}
	return parsed.Scheme + "://" + parsed.Host, nil
}

// LoadAdmin reads the admin configuration from environment variables only.
// Required or malformed values fail fast.
func LoadAdmin(getenv func(string) string) (AdminConfig, error) {
	port, err := parseAdminPort(getenv("ADMIN_PORT"))
	if err != nil {
		return AdminConfig{}, err
	}
	publicURL, err := parseOrigin("ADMIN_PUBLIC_URL", getenv("ADMIN_PUBLIC_URL"))
	if err != nil {
		return AdminConfig{}, err
	}
	previewURL, err := parseOrigin("PREVIEW_BASE_URL", getenv("PREVIEW_BASE_URL"))
	if err != nil {
		return AdminConfig{}, err
	}
	gatewayURL, err := parseGatewayURL(getenv("GATEWAY_URL"))
	if err != nil {
		return AdminConfig{}, err
	}
	sftpAddr := strings.TrimSpace(getenv("SFTP_ADDR"))
	if sftpAddr == "" {
		return AdminConfig{}, fmt.Errorf("SFTP_ADDR is required")
	}
	sftpKey := strings.TrimSpace(getenv("SFTP_KEY_PATH"))
	if sftpKey == "" {
		return AdminConfig{}, fmt.Errorf("SFTP_KEY_PATH is required")
	}
	sftpKnownHosts := strings.TrimSpace(getenv("SFTP_KNOWN_HOSTS"))
	if sftpKnownHosts == "" {
		return AdminConfig{}, fmt.Errorf("SFTP_KNOWN_HOSTS is required")
	}
	maxEditBytes, err := config.ParsePositiveInt("ADMIN_MAX_EDIT_BYTES", getenv("ADMIN_MAX_EDIT_BYTES"), DefaultMaxEditBytes)
	if err != nil {
		return AdminConfig{}, err
	}
	maxUploadBytes, err := config.ParsePositiveInt("ADMIN_MAX_UPLOAD_BYTES", getenv("ADMIN_MAX_UPLOAD_BYTES"), DefaultMaxUploadBytes)
	if err != nil {
		return AdminConfig{}, err
	}
	sftpTimeout, err := config.ParsePositiveDuration("ADMIN_SFTP_TIMEOUT", getenv("ADMIN_SFTP_TIMEOUT"), DefaultAdminSFTPTimeout)
	if err != nil {
		return AdminConfig{}, err
	}
	disabled, err := config.ParseDisabledFeatures(domain.ServiceAdmin, getenv(config.EnvDisabledFeatures))
	if err != nil {
		return AdminConfig{}, err
	}
	return AdminConfig{
		Port:             port,
		PublicURL:        publicURL,
		PreviewBaseURL:   previewURL,
		GatewayURL:       gatewayURL,
		CoreAddr:         config.ValueOrDefault(getenv("CORE_ADDR"), config.DefaultCoreAddr),
		AdminToken:       getenv("ADMIN_TOKEN"),
		SFTPAddr:         sftpAddr,
		SFTPUser:         config.ValueOrDefault(getenv("SFTP_USER"), DefaultSFTPUser),
		SFTPKeyPath:      sftpKey,
		SFTPKnownHosts:   sftpKnownHosts,
		SFTPRoot:         config.ValueOrDefault(getenv("SFTP_ROOT"), DefaultSFTPRoot),
		SFTPTimeout:      sftpTimeout,
		MaxEditBytes:     maxEditBytes,
		MaxUploadBytes:   maxUploadBytes,
		StaticDir:        config.ValueOrDefault(getenv("ADMIN_STATIC_DIR"), DefaultAdminStaticDir),
		DisabledFeatures: disabled,
	}, nil
}

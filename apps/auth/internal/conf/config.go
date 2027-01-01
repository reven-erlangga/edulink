// Package conf loads auth service configuration from YAML and environment.
package conf

import (
	"fmt"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Duration accepts YAML strings like "15s".
type Duration struct {
	time.Duration
}

// UnmarshalYAML parses a duration string.
func (d *Duration) UnmarshalYAML(value *yaml.Node) error {
	var raw string
	if err := value.Decode(&raw); err != nil {
		return err
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", raw, err)
	}
	d.Duration = parsed
	return nil
}

// Config is the root auth service configuration.
type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Hydra    HydraConfig    `yaml:"hydra"`
	Database DatabaseConfig `yaml:"database"`
}

// ServerConfig controls the Kratos HTTP transport.
type ServerConfig struct {
	HTTPAddr string   `yaml:"http_addr"`
	Timeout  Duration `yaml:"timeout"`
}

// HydraConfig controls the Ory Hydra OAuth2/OIDC integration.
type HydraConfig struct {
	PublicURL    string   `yaml:"public_url"`
	InternalURL  string   `yaml:"internal_url"`
	AdminURL     string   `yaml:"admin_url"`
	Issuer       string   `yaml:"issuer"`
	ClientID     string   `yaml:"client_id"`
	ClientSecret string   `yaml:"client_secret"`
	RedirectURI  string   `yaml:"redirect_uri"`
	Audience     string   `yaml:"audience"`
	Scopes       []string `yaml:"scopes"`
	Timeout      Duration `yaml:"timeout"`
}

// DatabaseConfig controls the auth service's own identity database.
type DatabaseConfig struct {
	UserStore string `yaml:"user_store"` // postgres | memory (memory is dev/test only)
	URL       string `yaml:"url"`
}

// Load reads YAML from path and applies environment overrides. Defaults match
// local development compose wiring. Secrets are expected to be injected by
// DopBase (or explicit environment in development).
func Load(path string) (*Config, error) {
	cfg := Default()
	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read config %s: %w", path, err)
		}
		if err := yaml.Unmarshal(raw, cfg); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
	}
	applyEnv(cfg)
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Default returns built-in development defaults before YAML/env overrides.
func Default() *Config {
	return &Config{
		Server: ServerConfig{
			HTTPAddr: ":8102",
			Timeout:  Duration{15 * time.Second},
		},
		Hydra: HydraConfig{
			PublicURL:    "http://localhost:4444",
			InternalURL:  "http://localhost:4444",
			AdminURL:     "http://127.0.0.1:4445",
			Issuer:       "http://localhost:4444/",
			ClientID:     "edulink-auth",
			ClientSecret: "dev-only-hydra-auth-secret",
			RedirectURI:  "http://localhost:8102/api/v1/auth/callback",
			Audience:     "https://api.edulink.id",
			Scopes:       []string{"openid", "offline_access"},
			Timeout:      Duration{5 * time.Second},
		},
		Database: DatabaseConfig{
			UserStore: "memory",
			URL:       "",
		},
	}
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("AUTH_HTTP_ADDR"); v != "" {
		cfg.Server.HTTPAddr = v
	}
	if v := os.Getenv("AUTH_HTTP_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Server.Timeout = Duration{d}
		}
	}
	if v := os.Getenv("AUTH_HYDRA_PUBLIC_URL"); v != "" {
		cfg.Hydra.PublicURL = v
	}
	if v := os.Getenv("AUTH_HYDRA_INTERNAL_URL"); v != "" {
		cfg.Hydra.InternalURL = v
	}
	if v := os.Getenv("AUTH_HYDRA_ADMIN_URL"); v != "" {
		cfg.Hydra.AdminURL = v
	}
	if v := os.Getenv("AUTH_HYDRA_ISSUER"); v != "" {
		cfg.Hydra.Issuer = v
	}
	if v := os.Getenv("AUTH_HYDRA_CLIENT_ID"); v != "" {
		cfg.Hydra.ClientID = v
	}
	if v := os.Getenv("AUTH_HYDRA_CLIENT_SECRET"); v != "" {
		cfg.Hydra.ClientSecret = v
	}
	if v := os.Getenv("AUTH_HYDRA_REDIRECT_URI"); v != "" {
		cfg.Hydra.RedirectURI = v
	}
	if v := os.Getenv("AUTH_HYDRA_AUDIENCE"); v != "" {
		cfg.Hydra.Audience = v
	}
	if v := os.Getenv("AUTH_HYDRA_SCOPES"); v != "" {
		cfg.Hydra.Scopes = splitCSV(v)
	}
	if v := os.Getenv("AUTH_HYDRA_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.Hydra.Timeout = Duration{d}
		}
	}
	if v := os.Getenv("AUTH_USER_STORE"); v != "" {
		cfg.Database.UserStore = strings.ToLower(strings.TrimSpace(v))
	}
	if v := os.Getenv("AUTH_DATABASE_URL"); v != "" {
		cfg.Database.URL = v
	}
}

func splitCSV(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Validate checks required fields before wiring the app.
func (c *Config) Validate() error {
	if strings.TrimSpace(c.Server.HTTPAddr) == "" {
		return fmt.Errorf("server.http_addr is required")
	}
	if c.Server.Timeout.Duration <= 0 || c.Hydra.Timeout.Duration <= 0 {
		return fmt.Errorf("timeouts must be positive")
	}
	if strings.TrimSpace(c.Hydra.PublicURL) == "" || strings.TrimSpace(c.Hydra.InternalURL) == "" || strings.TrimSpace(c.Hydra.AdminURL) == "" {
		return fmt.Errorf("hydra public/internal/admin URLs are required")
	}
	if strings.TrimSpace(c.Hydra.ClientID) == "" {
		return fmt.Errorf("hydra.client_id is required")
	}
	if strings.TrimSpace(c.Hydra.RedirectURI) == "" {
		return fmt.Errorf("hydra.redirect_uri is required")
	}
	if strings.TrimSpace(c.Hydra.Audience) == "" {
		return fmt.Errorf("hydra.audience is required")
	}
	if len(c.Hydra.Scopes) == 0 {
		return fmt.Errorf("hydra.scopes must not be empty")
	}
	switch c.Database.UserStore {
	case "memory", "postgres":
	default:
		return fmt.Errorf("database.user_store must be memory or postgres")
	}
	if c.Database.UserStore == "postgres" && strings.TrimSpace(c.Database.URL) == "" {
		return fmt.Errorf("database.url is required when user_store=postgres")
	}
	return nil
}
